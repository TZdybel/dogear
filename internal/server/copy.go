package server

import (
	"archive/zip"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/otherapps"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

const (
	// maxCopy is the largest ZIP that can be loaded.
	maxCopy = 1 << 30
	// maxCopyText limits dogear.json. It is read into memory.
	maxCopyText = 64 << 20
)

var (
	errCopyFile  = errors.New("not a copy made by Dogear")
	errCopyNewer = errors.New("copy made by a newer version")
)

// handleCopy loads a ZIP made by handleExport, or an export of another app. It
// adds what is not here yet.
func (s *server) handleCopy(w http.ResponseWriter, r *http.Request) {
	fail := func(message string, status int) {
		p := s.settingsPage(r)
		s.uploadError(w, r, "settings", message, status, func(text string) any { p.Error = text; return p })
	}
	if !s.loading.TryLock() {
		fail("error_copy_busy", http.StatusServiceUnavailable)
		return
	}
	defer s.loading.Unlock()

	var file *os.File
	var size int64
	err := s.receive(w, r, "copy", maxCopy, func(part io.Reader) (err error) {
		file, size, err = s.Videos.Temp(part, maxCopy)
		return err
	})
	var done loaded
	if err == nil {
		defer func() { _ = file.Close() }()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(uploadTime))
		// The file is here. A phone that goes to sleep now doesn't stop it.
		done, err = s.load(context.WithoutCancel(r.Context()), file, size)
	}
	var tooBig *http.MaxBytesError
	switch {
	case err == nil:
	case errors.As(err, &tooBig), errors.Is(err, video.ErrTooLarge):
		fail("error_copy_large", http.StatusRequestEntityTooLarge)
		return
	case errors.Is(err, video.ErrNoSpace):
		fail("error_copy_space", http.StatusInsufficientStorage)
		return
	case errors.Is(err, errCopyNewer):
		fail("error_copy_newer", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, otherapps.ErrMealieBackup):
		fail("error_copy_mealie", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, otherapps.ErrTooMuch), errors.Is(err, context.DeadlineExceeded):
		s.Logger.Warn("loading a file", "err", err)
		fail("error_copy_much", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, errCopyFile), errors.Is(err, otherapps.ErrUnknown):
		s.Logger.Warn("loading a file", "err", err)
		fail("error_copy_file", http.StatusUnprocessableEntity)
		return
	case errors.Is(err, io.EOF):
		fail("error_copy_none", http.StatusBadRequest)
		return
	case file == nil && r.Context().Err() != nil: // cancelled, or the phone went away
		s.Logger.Info("a file did not arrive whole")
		return
	default:
		s.Logger.Error("loading a file", "err", err)
		fail("error_copy_failed", http.StatusInternalServerError)
		return
	}
	s.wake() // for foods that are new here
	s.Logger.Info("file loaded", "app", cmp.Or(done.app, "dogear"), "recipes", done.recipes, "links", done.links, "known", done.known, "unread", done.unread, "broken_pictures", done.broken)
	q := url.Values{}
	for name, n := range map[string]int{"loaded": done.recipes, "links": done.links, "known": done.known, "unread": done.unread, "broken": done.broken} {
		q.Set(name, strconv.Itoa(n))
	}
	if done.app != "" {
		q.Set("app", done.app)
	}
	http.Redirect(w, r, "/settings?"+q.Encode(), http.StatusSeeOther)
}

// loaded counts what came out of a file. app is "" for a copy made by Dogear.
type loaded struct {
	app                                   string
	recipes, links, known, unread, broken int
}

func (s *server) load(ctx context.Context, file io.ReaderAt, size int64) (loaded, error) {
	timed, cancel := context.WithTimeout(ctx, loadTime)
	defer cancel()
	export, err := otherapps.Read(timed, file, size)
	if errors.Is(err, otherapps.ErrDogear) {
		return s.loadCopy(ctx, file, size)
	}
	if err != nil {
		return loaded{}, err
	}
	return s.loadRecipes(timed, export)
}

func (s *server) loadCopy(ctx context.Context, file io.ReaderAt, size int64) (done loaded, err error) {
	z, err := zip.NewReader(file, size)
	if err != nil {
		return done, fmt.Errorf("%w: %w", errCopyFile, err)
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[f.Name] = f
	}
	c, err := s.readCopy(files["dogear.json"])
	if err != nil {
		return done, err
	}
	all := len(c.Recipes) + len(c.Imports)
	// First without the pictures, to store only those that are needed.
	if err := s.Store.OnlyNew(ctx, c); err != nil {
		return done, err
	}
	stored := map[string]string{} // file in the ZIP → name here, "" if it is broken
	take := func(cover *string, save func([]byte) (string, error)) error {
		if *cover == "" {
			return nil
		}
		name := "pictures/" + picture.Large(*cover)
		here, seen := stored[name]
		if !seen {
			if here, err = s.copyPicture(files[name], save); err != nil {
				return err
			}
			stored[name] = here
			if here == "" {
				done.broken++
			}
		}
		if here != "" {
			x, y := picture.Middle(*cover)
			here = picture.Place(here, x, y, picture.Square(*cover))
			if err := s.Pictures.Prepare(here); err != nil {
				return err
			}
		}
		*cover = here
		return nil
	}
	for i := range c.Recipes {
		if err := take(&c.Recipes[i].Cover, s.Pictures.Save); err != nil {
			return done, err
		}
	}
	for i := range c.Imports {
		if err := take(&c.Imports[i].Cover, s.Pictures.Save); err != nil {
			return done, err
		}
		for n := range c.Imports[i].Photos {
			if err := take(&c.Imports[i].Photos[n], s.Pictures.SavePage); err != nil {
				return done, err
			}
		}
		if slices.Contains(c.Imports[i].Photos, "") {
			lostPhotos(&c.Imports[i])
		}
	}
	if err := s.Store.AddCopy(ctx, c, s.Now()); err != nil {
		return done, err
	}
	done.recipes, done.links = len(c.Recipes), len(c.Imports)
	done.known = all - done.recipes - done.links
	return done, nil
}

// lostPhotos is for an import with photos that could not be read. One page less
// would make another recipe, so an import that still needs them fails.
func lostPhotos(i *store.Import) {
	i.Photos = nil
	if i.Status == store.Received && !i.Pasted {
		i.Status, i.Reason = store.Failed, importer.PhotoLost
	}
}

// copyPicture stores a picture from the ZIP like any other upload: decoded
// and written anew. The name is "" if it can't be read. A recipe without its
// picture is better than no recipe.
func (s *server) copyPicture(f *zip.File, save func([]byte) (string, error)) (string, error) {
	if f == nil || f.UncompressedSize64 > maxUpload {
		s.Logger.Warn("a picture is missing in the copy or too large")
		return "", nil
	}
	in, err := f.Open()
	var data []byte
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(in, maxUpload))
		_ = in.Close()
	}
	if err != nil {
		s.Logger.Warn("a picture in the copy is damaged", "err", err)
		return "", nil
	}
	name, err := save(data)
	if errors.Is(err, picture.ErrFormat) || errors.Is(err, picture.ErrTooLarge) {
		s.Logger.Warn("a picture in the copy cannot be read", "err", err)
		return "", nil
	}
	return name, err
}

// readCopy reads dogear.json. Like anything from outside it is checked: the
// file may have been changed by another program.
func (s *server) readCopy(f *zip.File) (*store.Copy, error) {
	if f == nil || f.UncompressedSize64 > maxCopyText {
		return nil, fmt.Errorf("%w: no dogear.json, or it is too large", errCopyFile)
	}
	in, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCopyFile, err)
	}
	defer func() { _ = in.Close() }()
	data, err := io.ReadAll(io.LimitReader(in, maxCopyText))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCopyFile, err)
	}
	// A newer format may not fit the types below, so its number comes first.
	var head struct {
		Version int `json:"format_version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("%w: %w", errCopyFile, err)
	}
	if head.Version < 1 {
		return nil, fmt.Errorf("%w: no format_version", errCopyFile)
	}
	if head.Version > exportVersion {
		return nil, errCopyNewer
	}
	var all struct {
		Recipes  []exportRecipe `json:"recipes"`
		ToReview []exportImport `json:"to_review"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("%w: %w", errCopyFile, err)
	}
	c := &store.Copy{}
	for i := range all.Recipes {
		e := &all.Recipes[i]
		r := s.copiedRecipe(e)
		if r.Title == "" || e.CreatedAt == nil {
			return nil, fmt.Errorf("%w: recipe %d has no title or date", errCopyFile, i)
		}
		r.CreatedAt = *e.CreatedAt
		if e.DeletedAt != nil {
			r.DeletedAt = *e.DeletedAt
		}
		c.Recipes = append(c.Recipes, r)
	}
	// The file has the newest first, and here the newest gets the last number.
	for _, e := range slices.Backward(all.ToReview) {
		if e.CreatedAt.IsZero() {
			return nil, fmt.Errorf("%w: a link has no date", errCopyFile)
		}
		if i, ok := s.copiedImport(&e); ok {
			c.Imports = append(c.Imports, i)
		}
	}
	return c, nil
}

// copiedRecipe is the way back from exportRecipe. Its cover is the name that
// the picture had where the copy was made.
func (s *server) copiedRecipe(e *exportRecipe) store.Recipe {
	r := store.Recipe{
		Title: cleanLine(e.Title, 200), Language: e.Language, Servings: within(e.Servings, 1, 999), PrepMinutes: within(e.PrepMinutes, 1, 9999),
		CookMinutes: within(e.CookMinutes, 1, 9999), Rating: within(e.Rating, 0, 10), Notes: e.Notes, Author: e.Author,
		SourceURL: address(e.SourceURL), Original: e.Original, Calories: e.Calories,
	}
	if s.ingredients[r.Language] == nil {
		r.Language = s.newLanguage()
	}
	for _, c := range store.Categories {
		if slices.Contains(e.Categories, c) {
			r.Categories = append(r.Categories, c)
		}
	}
	if len(e.Picture) > len("pictures/") {
		x, y, square := 50.0, 50.0, e.PictureSquare
		if e.PicturePlace != nil {
			x, y = e.PicturePlace[0], e.PicturePlace[1]
		}
		// Version 1.0.0 did not say how large the square was.
		if square == 0 && (x != 50 || y != 50) {
			square = 100
		}
		name := e.Picture[len("pictures/"):]
		if r.Cover = picture.Place(name, x, y, square); r.Cover == "" {
			r.Cover = picture.Place(name, 50, 50, 0)
		}
	}
	for _, sec := range e.Sections {
		out := store.Section{Name: sec.Name}
		for _, i := range sec.Ingredients {
			if ing, ok := s.copiedIngredient(r.Language, &i); ok {
				out.Ingredients = append(out.Ingredients, ing)
			}
		}
		r.Sections = append(r.Sections, out)
	}
	for _, st := range e.Steps {
		if st.Text != "" {
			r.Steps = append(r.Steps, store.Step{Text: st.Text, Guessed: st.Guessed, FromVideo: st.FromVideo && !st.Guessed})
		}
	}
	return r
}

func (s *server) copiedIngredient(lang string, e *exportIngredient) (i store.Ingredient, ok bool) {
	i = store.Ingredient{Source: store.AmountSource(e.Source), Quote: e.Quote, Parts: ingredient.Parts{
		Amount: e.Amount, AmountMax: e.AmountMax, Unit: e.Unit, Name: e.Name, NameAfterAmount: e.NameAfterAmount, Remark: e.Remark, Original: e.Original,
	}}
	if !slices.Contains([]store.AmountSource{"", store.Stated, store.FromVideo, store.Guessed, store.Confirmed}, i.Source) {
		i.Source = store.Guessed // to be checked by a person
	}
	// Parts that don't fit together are read again from the whole line.
	if !ingredient.Known(e.Unit) || e.Name == "" && e.NameAfterAmount == "" || e.Amount == nil && e.AmountMax != nil {
		if e.Text == "" {
			return i, false
		}
		i.Parts = s.lines(lang).Parse(e.Text)
	}
	return i, true
}

// copiedImport is the way back from exportImport. ok is false for one that is
// of no use here.
func (s *server) copiedImport(e *exportImport) (i store.Import, ok bool) {
	i = store.Import{
		SourceURL: address(e.SourceURL), PageURL: address(e.PageURL), Pasted: e.Pasted, Uploaded: e.Uploaded, Status: store.Status(e.Status), Reason: e.Reason,
		Stage: store.Stage(e.Stage), Title: e.Title, SourceText: e.Text, CreatedAt: e.CreatedAt,
	}
	for _, file := range e.Photos {
		if name := picture.Place(strings.TrimPrefix(file, "pictures/"), 50, 50, 0); name != "" && len(i.Photos) < store.MaxPhotos {
			i.Photos = append(i.Photos, name)
		}
	}
	if e.Draft != nil {
		r := s.copiedRecipe(e.Draft)
		i.Cover, i.Author = r.Cover, r.Author
		if i.PageURL == "" {
			i.PageURL = r.SourceURL
		}
		// These belong to the import.
		r.Cover, r.Author, r.SourceURL, r.Original = "", "", "", ""
		i.Draft = &store.Draft{Recipe: r}
		for _, code := range e.Missing {
			if s.translated("missing_" + code) {
				i.Draft.Missing = append(i.Draft.Missing, code)
			}
		}
		i.Draft.Where = e.About
	}
	if i.SourceURL == "" && !i.Uploaded && len(i.Photos) == 0 { // version 1.0.0 did not say which
		i.Pasted, i.Uploaded = i.SourceText != "", i.SourceText == ""
	}
	if i.Reason != "" && !s.translated("reason_"+i.Reason) {
		i.Reason = ""
	}
	// Version 1.0.0 did not write down the stage. These wait for their video.
	if i.Stage == "" && !i.Pasted && len(i.Photos) == 0 && i.Draft != nil &&
		(i.Status == store.NeedsVideo || i.Status == store.Failed || i.Status == store.Ready && i.Reason != "" || i.Status == store.NoRecipe && i.Reason == "not_in_text") {
		i.Stage = store.StageWatch
	}
	switch i.Status {
	case store.Ready, store.NeedsVideo:
		if i.Draft == nil {
			i.Status = store.Received
		}
	case store.NoRecipe, store.Saved:
	case store.Failed:
		if i.Reason == "" {
			i.Status = store.Received
		}
	case store.Duplicate:
		return i, false // what it repeats is in the copy too
	default:
		// It was in the queue. Here it waits for a tap, so that loading a
		// copy starts no imports.
		i.Status = store.Received
	}
	if i.Stage != store.StageWatch && i.Stage != store.StageWatched || i.Draft == nil {
		i.Stage = ""
	}
	if i.Status == store.Received {
		i.Reason, i.Stage, i.Draft = "", "", nil
		if i.SourceURL == "" && i.SourceText == "" && len(i.Photos) == 0 {
			// Only its video is missing, and a person can upload it again.
			i.Status, i.Reason, i.Uploaded = store.Failed, "video_lost", true
		}
	}
	return i, true
}

func (s *server) translated(id string) bool { return s.tr().T(id) != id }

func within(n *int, low, high int) *int {
	if n == nil || *n < low || *n > high {
		return nil
	}
	return n
}

func address(s string) string {
	if !webAddress(s) {
		return ""
	}
	return s
}
