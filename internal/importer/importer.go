// Package importer is the worker that turns shared links, pasted texts, photos
// and videos into drafts, one at a time. Its queue is in the database, so an import
// survives a restart.
package importer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/draft"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
	"github.com/TZdybel/dogear/internal/webpage"
)

// Why an import failed or waits. Each has a translation "reason_<code>".
const (
	Blocked     = "blocked"
	Unreachable = "unreachable"
	Refused     = "refused"
	Private     = "private"
	Gone        = "gone"
	Login       = "login"
	NotPage     = "not_page"
	Forbidden   = "forbidden_address"
	NoText      = "no_text"
	NotInText   = "not_in_text"
	AIBusy      = "ai_busy"
	AILimit     = "ai_limit"
	AIKey       = "ai_key"
	AIModel     = "ai_model"
	AIFailed    = "ai_failed"
	AIUnusable  = "ai_unusable"
	Internal    = "internal"

	// About the video.
	NoVideo         = "no_video"
	NotInVideo      = "not_in_video"
	VideoLong       = "video_long"
	VideoLarge      = "video_large"
	VideoUnreadable = "video_unreadable"
	VideoLost       = "video_lost"
	NoSpace         = "no_space"

	// About photos.
	PhotoNoText  = "photo_no_text"
	PhotoRefused = "photo_refused"
	PhotoLost    = "photo_lost"
)

// Problem is a failure with a reason that people can be told.
type Problem struct {
	Reason string
	Retry  bool // it may work a little later
	Err    error
}

func (p *Problem) Error() string { return fmt.Sprintf("%s: %v", p.Reason, p.Err) }
func (p *Problem) Unwrap() error { return p.Err }

// Post is what a platform tells about a post.
type Post struct {
	URL    string // the post's own address
	Title  string
	Author string
	Text   string // the description
	Image  string // address of the cover picture
}

// The parts the worker needs. Tests put others in their place.
type (
	// Web downloads from the public internet.
	Web interface {
		Get(ctx context.Context, link string, limit int64) (*fetch.File, error)
	}
	// Social reads posts on TikTok and Instagram. Errors are Problems.
	Social interface {
		// Resolve returns the post's own address for a short link.
		Resolve(ctx context.Context, link string) (string, error)
		Read(ctx context.Context, link string) (*Post, error)
		// Video downloads the post's video and hands it to save.
		Video(ctx context.Context, link string, save func(io.Reader) error) error
	}
	// AI finds the recipe in a text, a video or photos.
	AI interface {
		Extract(ctx context.Context, s ai.Source) (*ai.Answer, ai.Usage, error)
		Watch(ctx context.Context, s ai.Source, v ai.Video) (*ai.Answer, ai.Usage, error)
		// Transcribe copies the text from the photos of a recipe.
		Transcribe(ctx context.Context, photos [][]byte) (string, ai.Usage, error)
		Foods(ctx context.Context, words *lang.Pack, list []ai.FoodQuestion) ([]ai.FoodAnswer, ai.Usage, error)
		Forms(ctx context.Context, list []ai.FormQuestion) ([]ai.FormAnswer, ai.Usage, error)
		// Forget deletes the AI's copy of a video.
		Forget(ctx context.Context, name string) error
	}
	// Videos keeps videos while they are needed.
	Videos interface {
		Save(r io.Reader) (name string, err error)
		Has(name string) bool
		Read(name string) (io.ReadCloser, int64, error)
		Remove(name string) error
		Room(size int64) error
		Sweep(used []string, before time.Time) (gone []string, err error)
	}
	// Pictures stores covers, and has the photos of recipes.
	Pictures interface {
		Save(data []byte) (name string, err error)
		Read(name string) (io.ReadCloser, error)
	}
)

const (
	maxPage    = 5 << 20
	maxPicture = 15 << 20
	maxTime    = 30 * time.Minute // for one import
	maxWaiting = 24 * time.Hour   // for an AI that stays busy
	// maxLimited is for a video that meets the limit per minute every time:
	// it needs more than a whole minute's share.
	maxLimited = 30 * time.Minute
	// A busy AI gets a pause that doubles up to the longest one.
	busyPause    = 3 * time.Minute
	longestPause = 30 * time.Minute
)

// retries are the waits before a platform is asked again.
var retries = []time.Duration{time.Minute, 10 * time.Minute}

// Worker does the imports.
type Worker struct {
	Store    *store.Store
	Web      Web
	Social   Social
	AI       AI
	Pictures Pictures
	Videos   Videos
	// Language is the language of new recipes. It is asked once for each
	// import, because it can change meanwhile.
	Language func() *lang.Pack
	// Lines reads ingredients in each language that recipes can have.
	Lines  map[string]*ingredient.Language
	Logger *slog.Logger
	Now    func() time.Time                          // for tests
	Sleep  func(context.Context, time.Duration) bool // for tests; false if ctx ended

	wake chan struct{}
	// paused: the AI takes no requests until then, for this reason.
	paused      time.Time
	pauseReason string
	limits      int // how often in a row the limit came without a time
	busy        int // how often in a row the AI stayed busy

	foodsDue  bool      // there may be foods to ask about
	foodsNext time.Time // not before
	formsDue  bool      // there may be names to ask about
	formsNext time.Time // not before
}

// New fills in the defaults.
func New(w Worker) *Worker {
	if w.Now == nil {
		w.Now = time.Now
	}
	if w.Sleep == nil {
		w.Sleep = sleep
	}
	if w.Language == nil {
		w.Language = func() *lang.Pack { return lang.Of("") }
	}
	if w.Lines == nil {
		w.Lines = map[string]*ingredient.Language{}
		for _, code := range lang.Codes() {
			w.Lines[code] = ingredient.New(lang.Get(code), nutrition.TypedCup)
		}
	}
	w.wake = make(chan struct{}, 1)
	return &w
}

func sleep(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Wake tells the worker that something was added. It never waits.
func (w *Worker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run does imports until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	w.SweepVideos(ctx, w.Now())
	w.foodsDue, w.formsDue = true, true
	interrupted := true // there may be imports that nobody works on any more
	for ctx.Err() == nil {
		if interrupted {
			interrupted = !w.recoverImports(ctx)
		}
		worked, err := w.Step(ctx)
		// If a result could not be stored, its import still counts as running.
		interrupted = interrupted || err != nil
		if err != nil && ctx.Err() == nil {
			w.Logger.Error("import queue", "err", err)
		}
		if err == nil && (worked || w.Foods(ctx) || w.Forms(ctx)) {
			continue
		}
		select {
		case <-ctx.Done():
		case <-w.wake:
			w.foodsDue, w.formsDue = true, true
		case <-time.After(w.idle(ctx, err)):
		}
	}
}

// recoverImports puts imports back in the queue that count as running, although
// this worker, the only one, is not at work on any.
func (w *Worker) recoverImports(ctx context.Context) (ok bool) {
	n, err := w.Store.RecoverImports(ctx)
	if err != nil {
		if ctx.Err() == nil {
			w.Logger.Error("recovering imports", "err", err)
		}
		return false
	}
	if n > 0 {
		w.Logger.Warn("imports were interrupted and start again", "count", n)
	}
	return true
}

// idle is how long there is nothing to do. It is never long: timers stand
// still while a computer sleeps, and its clock can be corrected.
func (w *Worker) idle(ctx context.Context, failed error) time.Duration {
	const longest, shortest = time.Minute, time.Second
	if failed != nil {
		return longest
	}
	next, err := w.Store.NextImportAt(ctx)
	if err != nil || next.IsZero() {
		next = w.Now().Add(longest)
	}
	return min(max(next.Sub(w.Now()), shortest), longest)
}

// Step does the next import. worked is false if none is due.
func (w *Worker) Step(ctx context.Context) (worked bool, err error) {
	i, err := w.Store.ClaimImport(ctx, w.Now())
	if err != nil || i == nil {
		return false, err
	}
	started := w.Now()
	log := w.Logger.With("import", i.ID)

	one, cancel := context.WithTimeout(ctx, maxTime)
	result, problem := w.try(one, i)
	cancel()

	// The result is written even if the app is being stopped.
	keep, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if ctx.Err() != nil {
		log.Info("import stopped, it will start again")
		return true, gone(w.Store.RequeueImport(keep, i.ID, "", i.Attempts, time.Time{}, i.BusySince))
	}
	if problem != nil {
		waits, err := w.failed(keep, log, i, result, problem)
		if !waits && err == nil || errors.Is(err, store.ErrNotFound) {
			w.forget(keep, i.Video)
		}
		return true, gone(err)
	}
	if result == nil {
		log.Info("import is a duplicate")
		return true, nil
	}
	w.limits, w.busy = 0, 0
	log.Info("import finished", "status", result.Status, "reason", result.Reason, "took", w.Now().Sub(started).Round(time.Millisecond),
		"tokens_in", result.TokensIn, "tokens_out", result.TokensOut)
	if err = gone(w.Store.FinishImport(keep, i.ID, *result)); err == nil {
		w.forget(keep, i.Video) // else it is needed once more
	}
	return true, err
}

// gone is no error: someone saved the draft as a recipe while the import ran,
// so nobody waits for the result.
func gone(err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	return err
}

// try runs one import. Pages are made by strangers, so a crash while reading
// one must not stop the app.
func (w *Worker) try(ctx context.Context, i *store.Import) (r *store.Result, p *Problem) {
	defer func() {
		if x := recover(); x != nil {
			w.Logger.Error("import crashed", "import", i.ID, "panic", fmt.Sprint(x), "stack", string(debug.Stack()))
			r, p = nil, &Problem{Reason: Internal, Err: errors.New("crash")}
		}
	}()
	photos := len(i.Photos) > 0 && !i.Pasted && i.Stage == "" // not read yet
	if !i.Pasted && i.Stage == "" && !photos {
		duplicate, problem := w.read(ctx, i)
		if problem != nil || duplicate {
			return nil, problem
		}
	}
	// Reading works without the AI, so people see what they shared.
	if w.Now().Before(w.paused) {
		return nil, &Problem{Reason: w.pauseReason, Err: errPaused}
	}
	words := w.language(i)
	if photos {
		if r, p := w.transcribe(ctx, i, words); r != nil || p != nil {
			return r, p
		}
	}
	if i.Stage != store.StageWatch {
		if r, p := w.extract(ctx, i, words); r == nil || p != nil || r.Status != store.NeedsVideo {
			return r, p
		}
	}
	return w.watch(ctx, i, words)
}

// language is the one that an import gets its draft in. What was read from the
// text stays in its language, and the video must add to it in the same, also
// if the setting was changed in between.
func (w *Worker) language(i *store.Import) *lang.Pack {
	if i.Stage == store.StageWatch && i.Draft != nil && i.Draft.Recipe.Language != "" {
		return lang.Of(i.Draft.Recipe.Language)
	}
	return w.Language()
}

var errPaused = errors.New("the AI takes no requests for now")

// failed decides whether to try again later. waits is true if so.
func (w *Worker) failed(ctx context.Context, log *slog.Logger, i *store.Import, r *store.Result, p *Problem) (waits bool, err error) {
	now := w.Now()
	since := i.BusySince // when the AI first had no time for this import
	if since.IsZero() {
		since = now
	}
	var limit ai.LimitError
	switch {
	case errors.Is(p.Err, errPaused):
		return true, w.Store.RequeueImport(ctx, i.ID, w.pauseReason, i.Attempts, w.paused, i.BusySince)
	case errors.As(p.Err, &limit) && (limit.Daily || i.Stage != store.StageWatch || now.Sub(since) < maxLimited):
		w.limited(log, limit)
		if limit.Daily {
			since = time.Time{} // this says nothing about the import
		}
		return true, w.Store.RequeueImport(ctx, i.ID, AILimit, i.Attempts, w.paused.Add(time.Second), since)
	case p.Reason == AIBusy && now.Sub(since) < maxWaiting:
		// The others in the queue would only meet the same.
		w.paused, w.pauseReason = now.Add(min(busyPause<<min(w.busy, 8), longestPause)), AIBusy
		w.busy++
		log.Warn("the AI stays busy", "err", p.Err, "until", w.paused)
		// A moment after the others: if it is this text that the AI can't
		// cope with, it must not hold up the rest.
		return true, w.Store.RequeueImport(ctx, i.ID, AIBusy, i.Attempts, w.paused.Add(time.Second), since)
	case p.Retry && i.Attempts < len(retries):
		next := now.Add(retries[i.Attempts])
		log.Warn("import failed, trying again later", "reason", p.Reason, "err", p.Err, "next", next)
		return true, w.Store.RequeueImport(ctx, i.ID, p.Reason, i.Attempts+1, next, time.Time{})
	}
	if p.Reason == AILimit {
		p = &Problem{Reason: VideoLong, Err: p.Err}
	}
	log.Warn("import failed", "reason", p.Reason, "err", p.Err)
	if r == nil {
		r = &store.Result{}
	}
	r.Status, r.Reason = store.Failed, p.Reason
	if i.Stage == store.StageWatch {
		// Without the video, what the text told is still worth a look. The
		// reason says why the video was not seen.
		r.Stage, r.Draft = i.Stage, i.Draft
		if draft.Useful(i.Draft) {
			r.Status = store.Ready
		}
	}
	return false, w.Store.FinishImport(ctx, i.ID, *r)
}

// limited stops all requests to the AI until the limit allows them again.
func (w *Worker) limited(log *slog.Logger, limit ai.LimitError) {
	w.paused = limit.Until
	if w.paused.IsZero() {
		w.paused = w.Now().Add([]time.Duration{time.Minute, 10 * time.Minute, time.Hour}[min(w.limits, 2)])
	}
	w.limits++
	w.pauseReason = AILimit
	log.Warn("limit of AI requests reached", "until", w.paused, "daily", limit.Daily)
}

// ---- Videos ----

// remote is what the AI calls its copy of a video.
func remote(name string) string {
	id, _, _ := strings.Cut(name, ".")
	return "dogear-" + id
}

// forget deletes a video here and at the AI's.
func (w *Worker) forget(ctx context.Context, name string) {
	if name == "" {
		return
	}
	if err := w.Videos.Remove(name); err != nil {
		w.Logger.Error("deleting a video", "err", err)
	}
	if err := w.AI.Forget(ctx, remote(name)); err != nil {
		w.Logger.Warn("the AI's copy of a video is not deleted, it disappears within two days", "err", err)
	}
}

// SweepVideos deletes videos that no import needs any more and that were last
// written before the given time.
func (w *Worker) SweepVideos(ctx context.Context, before time.Time) {
	used, err := w.Store.Videos(ctx)
	if err != nil {
		w.Logger.Error("cleaning up videos", "err", err)
		return
	}
	gone, err := w.Videos.Sweep(used, before)
	if err != nil {
		w.Logger.Error("cleaning up videos", "err", err)
	}
	for _, name := range gone {
		if strings.HasSuffix(name, ".part") {
			continue // never sent anywhere
		}
		if err := w.AI.Forget(ctx, remote(name)); err != nil {
			w.Logger.Warn("the AI's copy of a video is not deleted, it disappears within two days", "err", err)
		}
	}
	if len(gone) > 0 {
		w.Logger.Info("deleted leftover videos", "count", len(gone))
	}
}

// film makes sure that the video is here.
func (w *Worker) film(ctx context.Context, i *store.Import) *Problem {
	if i.Video != "" && w.Videos.Has(i.Video) {
		return nil
	}
	if i.Uploaded {
		return &Problem{Reason: VideoLost, Err: errors.New("the uploaded video is gone")}
	}
	if err := w.Videos.Room(video.Limit); err != nil {
		return problem(err)
	}
	started := w.Now()
	name, size := "", int64(0)
	err := w.Social.Video(ctx, i.URL(), func(r io.Reader) error {
		var err error
		if name, err = w.Videos.Save(r); err != nil {
			return problem(err)
		}
		return nil
	})
	if err != nil {
		return problem(err)
	}
	if r, n, err := w.Videos.Read(name); err == nil {
		size = n
		_ = r.Close()
	}
	w.Logger.Info("video downloaded", "import", i.ID, "took", w.Now().Sub(started).Round(time.Millisecond), "size_mb", size>>20)
	if err := w.Store.SaveImportVideo(ctx, i.ID, name); err != nil {
		_ = w.Videos.Remove(name)
		return &Problem{Reason: Internal, Err: err}
	}
	i.Video, i.Attempts = name, 0
	return nil
}

// watch asks the AI about the video and puts the answer together with what
// the text told.
func (w *Worker) watch(ctx context.Context, i *store.Import, words *lang.Pack) (*store.Result, *Problem) {
	if p := w.film(ctx, i); p != nil {
		return nil, p
	}
	source := ai.Source{Language: words, Text: i.SourceText, Extra: i.SourceExtra}
	if i.Draft != nil {
		lines := ingredient.New(words, nutrition.TypedCup)
		for _, sec := range i.Draft.Recipe.Sections {
			for _, ing := range sec.Ingredients {
				source.Known = append(source.Known, ai.Known{ID: ing.ID, Line: lines.String(ing.Parts)})
			}
		}
	}
	film := ai.Video{Name: remote(i.Video), Type: video.Type(i.Video), Open: func() (io.ReadCloser, int64, error) { return w.Videos.Read(i.Video) }}

	r := &store.Result{Stage: store.StageWatched}
	found, p := w.ask(ctx, i, r, words, func() (*ai.Answer, ai.Usage, error) { return w.AI.Watch(ctx, source, film) },
		func(a *ai.Answer) (*store.Draft, bool) {
			return draft.Watched(i.Draft, a, i.SourceText+"\n"+i.SourceExtra, words)
		})
	if p != nil {
		return r, p
	}
	r.Status = store.Ready
	if !found {
		r.Status, r.Reason = store.NoRecipe, NotInVideo
	}
	w.name(i, r)
	return r, nil
}

// name gives a draft without a title the one of its post.
func (w *Worker) name(i *store.Import, r *store.Result) {
	if r.Draft.Recipe.Title == "" {
		r.Draft.Recipe.Title = i.Title
	}
}

// ---- Reading ----

// read downloads what a link points to. duplicate is true if the same post
// or page is already here; its import has ended then.
func (w *Worker) read(ctx context.Context, i *store.Import) (duplicate bool, p *Problem) {
	var post *Post
	if share.Platform(i.SourceURL) != "" {
		at, err := w.Social.Resolve(ctx, i.SourceURL)
		if err != nil {
			return false, problem(err)
		}
		if duplicate, p = w.known(ctx, i, at); duplicate || p != nil {
			return duplicate, p
		}
		if post, err = w.Social.Read(ctx, at); err != nil {
			return false, problem(err)
		}
		post.URL = at
		i.SourceText = strings.TrimSpace(post.Text) // may be empty: then the video is all there is
	} else {
		file, err := w.Web.Get(ctx, share.Clean(i.SourceURL), maxPage)
		if err != nil {
			return false, problem(err)
		}
		at := share.Clean(file.URL)
		if share.Platform(at) != "" { // a short link of another service
			return false, &Problem{Reason: NotPage, Err: errors.New("leads to a platform")}
		}
		if duplicate, p = w.known(ctx, i, at); duplicate || p != nil {
			return duplicate, p
		}
		if t := strings.ToLower(file.Type); t != "" && !strings.Contains(t, "html") {
			return false, &Problem{Reason: NotPage, Err: errors.New("not a web page")}
		}
		page, err := webpage.Read(file.Data, file.Type, at)
		if err != nil {
			return false, &Problem{Reason: NotPage, Err: err}
		}
		post = &Post{URL: at, Title: page.Title, Author: page.Author, Image: page.Image}
		i.SourceText, i.SourceExtra = page.Text, page.Extra
	}
	i.PageURL, i.Title, i.Author = post.URL, short(post.Title), short(post.Author)
	i.Cover = w.cover(ctx, i, post.Image)
	if err := w.Store.SaveImportSource(ctx, i); err != nil {
		return false, &Problem{Reason: Internal, Err: err}
	}
	i.Attempts, i.Stage = 0, store.StageRead
	return false, nil
}

// transcribe has the AI copy the text from the photos. From there on it is an
// import like that of a pasted text. There is a result only if that is the end.
func (w *Worker) transcribe(ctx context.Context, i *store.Import, words *lang.Pack) (*store.Result, *Problem) {
	var photos [][]byte
	for _, name := range i.Photos {
		data, err := w.photo(name)
		if err != nil {
			return nil, &Problem{Reason: PhotoLost, Err: err}
		}
		photos = append(photos, data)
	}
	r := &store.Result{}
	text := ""
	p := w.send(ctx, i, r, func() (used ai.Usage, err error) {
		text, used, err = w.AI.Transcribe(ctx, photos)
		return used, err
	})
	if p != nil && errors.Is(p.Err, ai.ErrRefused) {
		w.Logger.Info("the AI refused to copy the text, asking for the recipe", "import", i.ID, "err", p.Err)
		return w.fromPhotos(ctx, i, r, words, photos)
	}
	if p != nil {
		return nil, p
	}
	if strings.Trim(text, "[…] \n") == "" {
		r.Status, r.Reason, r.Draft = store.NoRecipe, PhotoNoText, &store.Draft{}
		return r, nil
	}
	if err := w.Store.SaveImportText(ctx, i.ID, text, *r); err != nil {
		return nil, &Problem{Reason: Internal, Err: err}
	}
	i.SourceText, i.Attempts, i.Stage = text, 0, store.StageRead
	return nil, nil
}

// fromPhotos asks for the recipe itself. The AI must not always copy a page of a
// printed book word for word, but it may tell the recipe. Then there is no
// original text, and our code can look amounts up only in the words that the AI
// gives for each ingredient.
func (w *Worker) fromPhotos(ctx context.Context, i *store.Import, r *store.Result, words *lang.Pack, photos [][]byte) (*store.Result, *Problem) {
	source := ai.Source{Language: words, Photos: photos}
	r.Draft = &store.Draft{}
	found, p := w.ask(ctx, i, r, words, func() (*ai.Answer, ai.Usage, error) { return w.AI.Extract(ctx, source) },
		func(a *ai.Answer) (*store.Draft, bool) {
			var quotes []string
			for _, s := range a.Sections {
				for _, one := range s.Ingredients {
					quotes = append(quotes, one.Original)
				}
			}
			return draft.Build(a, strings.Join(quotes, "\n"), words)
		})
	if p != nil && errors.Is(p.Err, ai.ErrRefused) {
		p.Reason = PhotoRefused
	}
	if p != nil {
		return r, p
	}
	r.Status = store.Ready
	if !found {
		r.Status = store.NoRecipe
	}
	return r, nil
}

func (w *Worker) photo(name string) ([]byte, error) {
	in, err := w.Pictures.Read(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = in.Close() }()
	return io.ReadAll(in)
}

// known ends the import if the same address is already here.
func (w *Worker) known(ctx context.Context, i *store.Import, at string) (bool, *Problem) {
	other, recipe, err := w.Store.FindOther(ctx, i.ID, at)
	if err != nil {
		return false, &Problem{Reason: Internal, Err: err}
	}
	if other == 0 && recipe == 0 {
		return false, nil
	}
	if err := w.Store.MarkDuplicate(ctx, i.ID, recipe); err != nil {
		return false, &Problem{Reason: Internal, Err: err}
	}
	return true, nil
}

// cover downloads the picture. A draft without one is still a good draft.
func (w *Worker) cover(ctx context.Context, i *store.Import, link string) string {
	if link == "" {
		return ""
	}
	file, err := w.Web.Get(ctx, link, maxPicture)
	if err == nil {
		var name string
		if name, err = w.Pictures.Save(file.Data); err == nil {
			return name
		}
	}
	w.Logger.Warn("no cover", "import", i.ID, "err", err)
	return ""
}

func short(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

// problem finds the reason for a failed download.
func problem(err error) *Problem {
	var p *Problem
	if errors.As(err, &p) {
		return p
	}
	var status fetch.StatusError
	switch {
	case errors.Is(err, video.ErrNoSpace):
		return &Problem{Reason: NoSpace, Err: err}
	case errors.Is(err, video.ErrTooLarge):
		return &Problem{Reason: VideoLarge, Err: err}
	case errors.Is(err, video.ErrFormat):
		return &Problem{Reason: VideoUnreadable, Err: err}
	case errors.Is(err, fetch.ErrForbiddenAddress):
		return &Problem{Reason: Forbidden, Err: err}
	case errors.Is(err, fetch.ErrTooLarge):
		return &Problem{Reason: NotPage, Err: err}
	case errors.As(err, &status):
		switch {
		case status.Code == http.StatusNotFound || status.Code == http.StatusGone:
			return &Problem{Reason: Gone, Err: err}
		case status.Code >= 500:
			return &Problem{Reason: Unreachable, Retry: true, Err: err}
		}
		return &Problem{Reason: Refused, Err: err}
	}
	return &Problem{Reason: Unreachable, Retry: true, Err: err}
}

// ---- The AI ----

// extract looks for the recipe in the text. If that is not all and there is a
// video, the status is NeedsVideo and what was found is kept for later.
func (w *Worker) extract(ctx context.Context, i *store.Import, words *lang.Pack) (*store.Result, *Problem) {
	source := ai.Source{Language: words, Kind: "page", Title: i.Title, Text: i.SourceText, Extra: i.SourceExtra}
	hasVideo := i.Uploaded
	switch {
	case i.Pasted:
		source = ai.Source{Language: words, Kind: "text", Text: i.SourceText}
	case len(i.Photos) > 0:
		source.Kind = "photo"
	case share.Platform(i.URL()) != "":
		source.Kind, hasVideo = "post", true
	}

	r := &store.Result{Draft: &store.Draft{}}
	found := false
	if strings.TrimSpace(i.SourceText) != "" {
		var p *Problem
		found, p = w.ask(ctx, i, r, words, func() (*ai.Answer, ai.Usage, error) { return w.AI.Extract(ctx, source) },
			func(a *ai.Answer) (*store.Draft, bool) {
				return draft.Build(a, i.SourceText+"\n"+i.SourceExtra, words)
			})
		if p != nil {
			return r, p
		}
	}
	// Someone who uploads a video wants it to be watched.
	if hasVideo && (i.Uploaded || !found || !draft.Complete(r.Draft)) {
		w.name(i, r)
		if err := w.Store.SaveTextDraft(ctx, i.ID, *r); err != nil {
			return nil, &Problem{Reason: Internal, Err: err}
		}
		i.Draft, i.Stage, i.Attempts = r.Draft, store.StageWatch, 0
		r.Status = store.NeedsVideo
		return r, nil
	}
	r.Status = store.Ready
	if !found {
		r.Status = store.NoRecipe
		w.name(i, r)
	}
	return r, nil
}

// ask asks for a recipe until there is an answer that can be used, and lets
// build make a draft from it. The draft is kept in r in any case: one in the
// wrong language is still a better start than an empty form.
func (w *Worker) ask(ctx context.Context, i *store.Import, r *store.Result, words *lang.Pack, request func() (*ai.Answer, ai.Usage, error),
	build func(*ai.Answer) (*store.Draft, bool),
) (found bool, p *Problem) {
	p = w.send(ctx, i, r, func() (ai.Usage, error) {
		a, used, err := request()
		if err != nil {
			return used, err
		}
		r.Draft, found = build(a)
		if !draft.Written(r.Draft, words) {
			return used, fmt.Errorf("%w: the steps are not in the language %s", ai.ErrUnusable, words.Code)
		}
		return used, nil
	})
	return found && p == nil, p
}

// send makes a request until it succeeds or there is no point in trying again
// now. What it used up is added to r.
func (w *Worker) send(ctx context.Context, i *store.Import, r *store.Result, request func() (ai.Usage, error)) *Problem {
	for busy, unusable := 0, 0; ; {
		used, err := request()
		r.Model, r.TokensIn, r.TokensOut = used.Model, r.TokensIn+used.In, r.TokensOut+used.Out
		switch {
		case err == nil:
			return nil
		case ctx.Err() != nil: // our own time is up, or the app stops
			return &Problem{Reason: AIBusy, Err: ctx.Err()}
		case errors.Is(err, ai.ErrBusy):
			wait, again := ai.Wait(busy)
			if !again {
				return &Problem{Reason: AIBusy, Err: err}
			}
			busy++
			w.Logger.Info("the AI is busy, waiting", "import", i.ID, "err", err, "wait", wait)
			if !w.Sleep(ctx, wait) {
				return &Problem{Reason: AIBusy, Err: ctx.Err()}
			}
		case errors.Is(err, ai.ErrUnusable):
			if unusable++; unusable > 1 {
				return &Problem{Reason: AIUnusable, Err: err}
			}
		case errors.Is(err, ai.ErrVideo):
			return &Problem{Reason: VideoUnreadable, Err: err}
		case errors.Is(err, ai.ErrKey):
			return &Problem{Reason: AIKey, Err: err}
		case errors.Is(err, ai.ErrModel):
			return &Problem{Reason: AIModel, Err: err}
		case errors.As(err, new(ai.LimitError)):
			return &Problem{Reason: AILimit, Err: err}
		default:
			return &Problem{Reason: AIFailed, Err: err}
		}
	}
}
