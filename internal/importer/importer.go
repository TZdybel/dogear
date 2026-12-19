// Package importer is the worker that turns shared links and pasted texts
// into drafts, one at a time. Its queue is in the database, so an import
// survives a restart.
package importer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/draft"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store"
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
	AIFailed    = "ai_failed"
	AIUnusable  = "ai_unusable"
	Internal    = "internal"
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
	}
	// AI finds the recipe in a text.
	AI interface {
		Extract(ctx context.Context, s ai.Source) (*ai.Answer, ai.Usage, error)
	}
	// Pictures stores covers.
	Pictures interface {
		Save(data []byte) (name string, err error)
	}
)

const (
	maxPage    = 5 << 20
	maxPicture = 15 << 20
	maxTime    = 6 * time.Minute // for one import
	maxWaiting = 24 * time.Hour  // for an AI that stays busy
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
	Words    draft.Words // in the language of drafts
	Logger   *slog.Logger
	Now      func() time.Time                          // for tests
	Sleep    func(context.Context, time.Duration) bool // for tests; false if ctx ended

	wake chan struct{}
	// paused: the AI takes no requests until then, for this reason.
	paused      time.Time
	pauseReason string
	limits      int // how often in a row the limit came without a time
	busy        int // how often in a row the AI stayed busy
}

// New fills in the defaults.
func New(w Worker) *Worker {
	if w.Now == nil {
		w.Now = time.Now
	}
	if w.Sleep == nil {
		w.Sleep = sleep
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
	if n, err := w.Store.RecoverImports(ctx); err != nil {
		w.Logger.Error("recovering imports", "err", err)
	} else if n > 0 {
		w.Logger.Warn("imports were interrupted and start again", "count", n)
	}
	for ctx.Err() == nil {
		worked, err := w.Step(ctx)
		if err != nil && ctx.Err() == nil {
			w.Logger.Error("import queue", "err", err)
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-w.wake:
		case <-time.After(w.idle(ctx, err)):
		}
	}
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
		return true, w.Store.RequeueImport(keep, i.ID, "", i.Attempts, time.Time{})
	}
	if problem != nil {
		return true, w.failed(keep, log, i, result, problem)
	}
	if result == nil {
		log.Info("import is a duplicate")
		return true, nil
	}
	w.limits, w.busy = 0, 0
	log.Info("import finished", "status", result.Status, "reason", result.Reason, "took", w.Now().Sub(started).Round(time.Millisecond),
		"tokens_in", result.TokensIn, "tokens_out", result.TokensOut)
	return true, w.Store.FinishImport(keep, i.ID, *result)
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
	if !i.Pasted && i.SourceText == "" {
		duplicate, problem := w.read(ctx, i)
		if problem != nil || duplicate {
			return nil, problem
		}
	}
	// Reading works without the AI, so people see what they shared.
	if w.Now().Before(w.paused) {
		return nil, &Problem{Reason: w.pauseReason, Err: errPaused}
	}
	return w.extract(ctx, i)
}

var errPaused = errors.New("the AI takes no requests for now")

// failed decides whether to try again later.
func (w *Worker) failed(ctx context.Context, log *slog.Logger, i *store.Import, r *store.Result, p *Problem) error {
	now := w.Now()
	var limit ai.LimitError
	switch {
	case errors.Is(p.Err, errPaused):
		return w.Store.RequeueImport(ctx, i.ID, w.pauseReason, i.Attempts, w.paused)
	case errors.As(p.Err, &limit):
		w.paused = limit.Until
		if w.paused.IsZero() {
			w.paused = now.Add([]time.Duration{time.Minute, 10 * time.Minute, time.Hour}[min(w.limits, 2)])
		}
		w.limits++
		w.pauseReason = AILimit
		log.Warn("limit of AI requests reached", "until", w.paused, "daily", limit.Daily)
		return w.Store.RequeueImport(ctx, i.ID, AILimit, i.Attempts, w.paused)
	case p.Reason == AIBusy && now.Sub(i.QueuedAt) < maxWaiting:
		// The others in the queue would only meet the same.
		w.paused, w.pauseReason = now.Add(min(busyPause<<min(w.busy, 8), longestPause)), AIBusy
		w.busy++
		log.Warn("the AI stays busy", "err", p.Err, "until", w.paused)
		// A moment after the others: if it is this text that the AI can't
		// cope with, it must not hold up the rest.
		return w.Store.RequeueImport(ctx, i.ID, AIBusy, i.Attempts, w.paused.Add(time.Second))
	case p.Retry && i.Attempts < len(retries):
		next := now.Add(retries[i.Attempts])
		log.Warn("import failed, trying again later", "reason", p.Reason, "err", p.Err, "next", next)
		return w.Store.RequeueImport(ctx, i.ID, p.Reason, i.Attempts+1, next)
	}
	log.Warn("import failed", "reason", p.Reason, "err", p.Err)
	if r == nil {
		r = &store.Result{}
	}
	r.Status, r.Reason = store.Failed, p.Reason
	return w.Store.FinishImport(ctx, i.ID, *r)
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
		if strings.TrimSpace(post.Text) == "" {
			return false, &Problem{Reason: NoText, Err: errors.New("empty description")}
		}
		i.SourceText = post.Text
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
	i.Attempts = 0
	return false, nil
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

func (w *Worker) extract(ctx context.Context, i *store.Import) (*store.Result, *Problem) {
	source := ai.Source{Kind: "page", Title: i.Title, Text: i.SourceText, Extra: i.SourceExtra}
	video := false // more of the recipe could be in a video
	switch {
	case i.Pasted:
		source = ai.Source{Kind: "text", Text: i.SourceText}
	case share.Platform(i.URL()) != "":
		source.Kind, video = "post", true
	}

	r := &store.Result{}
	var answer *ai.Answer
	var d *store.Draft
	var found bool
	for busy, unusable := 0, 0; answer == nil; {
		a, used, err := w.AI.Extract(ctx, source)
		r.Model, r.TokensIn, r.TokensOut = used.Model, r.TokensIn+used.In, r.TokensOut+used.Out
		if err == nil {
			// Kept in any case: a draft in the wrong language is still a
			// better start than an empty form.
			d, found = draft.Build(a, i.SourceText+"\n"+i.SourceExtra, w.Words)
			r.Draft = d
			if !draft.Polish(d) {
				err = fmt.Errorf("%w: not in Polish", ai.ErrUnusable)
			}
		}
		switch {
		case err == nil:
			answer = a
		case errors.Is(err, ai.ErrBusy):
			wait, again := ai.Wait(busy)
			if !again {
				return r, &Problem{Reason: AIBusy, Err: err}
			}
			busy++
			w.Logger.Info("the AI is busy, waiting", "import", i.ID, "err", err, "wait", wait)
			if !w.Sleep(ctx, wait) {
				return r, &Problem{Reason: AIBusy, Err: ctx.Err()}
			}
		case errors.Is(err, ai.ErrUnusable):
			if unusable++; unusable > 1 {
				return r, &Problem{Reason: AIUnusable, Err: err}
			}
		case errors.Is(err, ai.ErrKey):
			return r, &Problem{Reason: AIKey, Err: err}
		case errors.As(err, new(ai.LimitError)):
			return r, &Problem{Reason: AILimit, Err: err}
		default:
			return r, &Problem{Reason: AIFailed, Err: err}
		}
	}

	switch {
	case video && !answer.HasRecipe:
		r.Status, r.Reason = store.NoRecipe, NotInText
	case video && !draft.Complete(d):
		r.Status = store.NeedsVideo
	case !found:
		r.Status = store.NoRecipe
	default:
		r.Status = store.Ready
	}
	if r.Status == store.NoRecipe && d.Recipe.Title == "" {
		d.Recipe.Title = i.Title
	}
	return r, nil
}
