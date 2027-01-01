package server

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/video"
)

const (
	// listLimit is how many links the "To review" page shows.
	listLimit = 200
	// maxText limits a pasted recipe, in characters. It fits into maxBody
	// also when every letter needs several bytes.
	maxText = 10000
	// minText is the shortest text that could be a recipe.
	minText = 40
)

// handleReview shows the imports. htmx asks for the same address to refresh
// only the list.
func (s *server) handleReview(w http.ResponseWriter, r *http.Request) {
	t := s.tr()
	p := reviewPage{page: s.page(r, "review", t.T("nav_review")), ImportsOff: s.Wake == nil}
	q := r.URL.Query()
	for _, done := range []struct{ name, kind, text string }{
		{"added", "ok", "flash_added"}, {"existing", "warn", "flash_existing"}, {"started", "ok", "flash_started"}, {"highlight", "", ""},
	} {
		if q.Has(done.name) {
			p.Highlight, _ = strconv.ParseInt(q.Get(done.name), 10, 64)
			if done.text != "" {
				p.Flash = &flash{Kind: done.kind, Text: t.T(done.text)}
			}
		}
	}
	if q.Get("error") == "no-link" {
		p.Flash = &flash{Kind: "warn", Text: t.T("flash_no_link")}
	}
	if id, err := strconv.ParseInt(q.Get("removed"), 10, 64); err == nil {
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_removed"), Undo: importAddress(id) + "/restore"}
	}
	rows, err := s.Store.ListReview(r.Context(), p.Highlight, listLimit)
	if err != nil {
		s.fail(w, "loading links", err)
		return
	}
	for i := range rows {
		v := s.linkView(&rows[i])
		if st := rows[i].Status; v.CanWatch && (st == store.NeedsVideo || st == store.NoRecipe) {
			p.Waiting++
		}
		p.Links = append(p.Links, v)
	}
	// What is being read right now comes first, the rest stays newest first.
	slices.SortStableFunc(p.Links, func(a, b linkView) int {
		working := func(v linkView) int {
			if v.State == string(store.Working) {
				return 0
			}
			return 1
		}
		return working(a) - working(b)
	})
	showScene(p.Links, p.Highlight, q.Get("scene"))
	if fromHTMX(r) {
		s.render(w, http.StatusOK, "links", p)
		return
	}
	s.render(w, http.StatusOK, "review", p)
}

// linkView says where an import stands and what can be done about it.
func (s *server) linkView(i *store.Import) linkView {
	t := s.tr()
	v := linkView{
		ID: i.ID, Title: i.Title, SourceURL: i.SourceURL, Cover: smallCover(i.Cover), State: string(i.Status), RecipeID: i.RecipeID, TrashedID: i.TrashedID,
		CreatedAtISO:   i.CreatedAt.Format(time.RFC3339),
		CreatedAtLocal: i.CreatedAt.In(s.zone()).Format("2006-01-02 15:04"),
		Watching:       i.Stage == store.StageWatch,
		CanPaste:       s.Wake != nil, CanWrite: true,
	}
	u, err := url.Parse(i.URL())
	switch {
	case err == nil && u.Hostname() != "":
		v.Place = strings.TrimPrefix(u.Hostname(), "www.")
	case i.Uploaded:
		v.Place = t.T("uploaded_video")
	case len(i.Photos) > 0:
		v.Place = t.T("photos_place")
		if v.Cover == "" {
			v.Cover = smallCover(i.Photos[0])
		}
	default:
		v.Place = t.T("pasted_text")
	}
	if i.Draft != nil && i.Draft.Recipe.Title != "" {
		v.Title = i.Draft.Recipe.Title
	}
	on := s.Wake != nil
	canWatch := on && i.Stage == store.StageWatch && share.Platform(i.URL()) != ""
	v.CanUpload = on && len(i.Photos) == 0
	switch i.Status {
	case store.Received:
		v.CanStart = on
	case store.Queued:
		v.Text = t.T("import_queued")
		if i.Reason != "" {
			v.Text = t.T("reason_" + i.Reason)
			if !i.NextAt.IsZero() {
				v.Hint = t.T("import_next_try", "Time", s.when(i.NextAt))
			}
		}
	case store.Working:
		v.Text = t.T("import_working")
		if i.Stage == store.StageWatch {
			v.Text = t.T("import_watching")
		}
		v.CanUpload, v.CanPaste, v.CanWrite = false, false, false
	case store.Ready:
		v.Text, v.CanReview = t.T("import_ready"), true
		v.CanUpload, v.CanPaste, v.CanWrite = false, false, false
		if i.Reason != "" { // only the text was read
			v.Hint = t.T("import_not_watched", "Reason", t.T("reason_"+i.Reason))
			v.CanWatch, v.CanUpload = canWatch, on && len(i.Photos) == 0
			break
		}
		guessed, heard := unchecked(i.Draft)
		if heard > 0 {
			v.Hint = t.Plural("import_heard", heard)
		}
		if guessed > 0 {
			v.Hint = strings.TrimSpace(v.Hint + " " + t.Plural("import_guesses", guessed))
		}
	case store.NeedsVideo:
		v.Text, v.CanWatch = t.T("import_needs_video"), canWatch
		if i.Draft != nil {
			v.Hint = t.T("import_needs_video_hint", "Missing", s.missing(i.Draft))
		}
	case store.NoRecipe:
		v.Text = t.T("import_no_recipe")
		v.CanIdea, v.CanWrite, v.CanRetry = true, false, on && i.CanChange()
		if i.Reason != "" {
			v.Text = t.T("reason_" + i.Reason)
		}
		if canWatch {
			v.CanWatch, v.CanIdea, v.CanWrite = true, false, true
		}
	case store.Failed:
		v.Text = t.T("reason_" + i.Reason)
		v.CanWatch = canWatch
		v.CanRetry = on && !canWatch && (i.SourceURL != "" || i.Pasted || len(i.Photos) > 0)
		if canWatch {
			v.Hint = t.T("import_text_not_enough")
		}
	case store.Duplicate:
		v.Text = t.T("import_duplicate")
		v.CanUpload, v.CanPaste, v.CanWrite = false, false, false
	}
	return v
}

// Mood is the end of the name of the corgi's picture for the state of an import: a
// postman while it runs, happy when it is ready, sad when there is no recipe.
func (v linkView) Mood() string {
	if v.RecipeID != 0 || v.TrashedID != 0 {
		return ""
	}
	switch store.Status(v.State) {
	case store.Working:
		return "-postman"
	case store.Ready:
		return "-happy"
	case store.Failed, store.NoRecipe:
		return "-sad"
	}
	return ""
}

// showScene picks the one link next to which the corgi fetches the recipe, and
// puts it first, so that nobody has to look for it. shown is the scene that the
// open page has now, see SceneNow. The first of these that fits wins:
//
//   - The link she ran for is done. She has to come back with it, also if the
//     next link is being read already: that one has its turn at the next refresh.
//   - The link that is being read.
//   - The link that the page shows now, so that she doesn't vanish.
//   - The link that someone just added.
func showScene(links []linkView, highlight int64, shown string) {
	id, before, _ := strings.Cut(shown, "-")
	at := func(fits func(v linkView) bool) int {
		return slices.IndexFunc(links, func(v linkView) bool { return v.scene() != "" && fits(v) })
	}
	isShown := func(v linkView) bool { return strconv.FormatInt(v.ID, 10) == id }
	over := func(scene string) bool { return scene == "ready" || scene == "failed" }
	for _, n := range []int{
		at(func(v linkView) bool { return isShown(v) && before != "" && !over(before) && over(v.scene()) }),
		at(func(v linkView) bool { return v.State == string(store.Working) }),
		at(isShown),
		at(func(v linkView) bool { return v.ID == highlight }),
	} {
		if n >= 0 {
			v := links[n]
			v.Scene = v.scene()
			copy(links[1:n+1], links[:n])
			links[0] = v
			return
		}
	}
}

// SceneNow names the scene on the page, such as "12-reading". The page sends it
// along when it loads the list again.
func (p reviewPage) SceneNow() string {
	if len(p.Links) == 0 || p.Links[0].Scene == "" {
		return ""
	}
	return strconv.FormatInt(p.Links[0].ID, 10) + "-" + p.Links[0].Scene
}

// scene is what the corgi does for the state of an import: "" for a state
// without a scene.
func (v linkView) scene() string {
	if v.RecipeID != 0 || v.TrashedID != 0 {
		return ""
	}
	switch store.Status(v.State) {
	case store.Queued:
		return "queued"
	case store.Working:
		if v.Watching {
			return "watching"
		}
		return "reading"
	case store.Ready:
		return "ready"
	case store.Failed, store.NoRecipe:
		return "failed"
	}
	return ""
}

// when shows a time of today as "14:05" and any other with its date.
func (s *server) when(at time.Time) string {
	at = at.In(s.zone())
	if at.Format(time.DateOnly) == s.Now().In(s.zone()).Format(time.DateOnly) {
		return at.Format("15:04")
	}
	return at.Format("2006-01-02 15:04")
}

// missing names what a source does not tell, and what it is about:
// "Brakuje: kroki, czas (redukowanie sosu)."
func (s *server) missing(d *store.Draft) string {
	if len(d.Missing) == 0 {
		return ""
	}
	names := make([]string, len(d.Missing))
	for i, c := range d.Missing {
		names[i] = s.tr().T("missing_" + c)
		if about := d.Where[c]; len(about) > 0 {
			names[i] += " (" + strings.Join(about, ", ") + ")"
		}
	}
	return s.tr().T("import_missing", "What", strings.Join(names, ", "))
}

// unchecked counts the marked values of a draft.
func unchecked(d *store.Draft) (guessed, heard int) {
	if d == nil {
		return 0, 0
	}
	count := func(mark string) {
		switch mark {
		case markGuessed:
			guessed++
		case markVideo:
			heard++
		}
	}
	for _, sec := range d.Recipe.Sections {
		for _, i := range sec.Ingredients {
			count(amountMark(i.Source))
		}
	}
	for _, st := range d.Recipe.Steps {
		count(stepMark(st))
	}
	return guessed, heard
}

func importAddress(id int64) string { return "/review/" + strconv.FormatInt(id, 10) }

// toReview sends the browser to the list. done names what happened.
func toReview(w http.ResponseWriter, r *http.Request, id int64, done string) {
	http.Redirect(w, r, "/review?"+done+"="+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

// ---- Adding ----

func (s *server) handleAdd(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "add", s.addPage(r))
}

func (s *server) addPage(r *http.Request) addPage {
	return addPage{page: s.page(r, "add", s.tr().T("nav_add")), uploadView: uploadView{Action: "/videos", Limit: video.Limit}, ImportsOff: s.Wake == nil}
}

// handlePaste saves what was pasted on the "Add" page: a link, perhaps with
// a few words around it, or the whole text of a recipe.
func (s *server) handlePaste(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	typed := cleanText(r.PostForm.Get("link"), maxBody)
	link, hasLink := share.ExtractURL(typed)
	n := store.NewImport{SourceURL: link}
	if !hasLink || isRecipeText(typed) {
		n.Text = typed
	}
	p := s.addPage(r)
	p.Text = typed
	switch {
	case utf8.RuneCountInString(n.Text) > maxText:
		p.Error = s.tr().T("error_text_long", "Limit", maxText)
	case !hasLink && utf8.RuneCountInString(n.Text) < minText:
		p.Error = s.tr().T("error_nothing_pasted")
	case n.Text != "" && s.Wake == nil:
		p.Error = s.tr().T("imports_off")
	default:
		if id, existed, ok := s.addImport(w, r, "paste", n); ok {
			toAdded(w, r, id, existed)
		}
		return
	}
	s.render(w, http.StatusUnprocessableEntity, "add", p)
}

// isRecipeText tells a recipe that mentions a link from a link that another
// app put into a sentence.
func isRecipeText(typed string) bool {
	link, _ := share.FindURL(typed)
	rest := strings.TrimSpace(strings.Replace(typed, link, "", 1))
	return utf8.RuneCountInString(rest) > 200 || strings.Count(rest, "\n") >= 3
}

// handleShare is the Web Share Target: Android posts what another app
// shared. The link is usually inside "text"; "url" is empty on Android.
//
// A Shortcut on an iPhone sends the same, and answer=text to get one sentence
// instead of a page. People have copies of it that can't be updated, so both
// addresses, "/share" and "/", and the fields "text" and "answer" must stay as they
// are. It sends its form URL-encoded, or as multipart/form-data: Apple calls both so.
//
// Android also shares photos of recipes. If there is a link too, it wins, because
// some apps add a small picture to a link.
func (s *server) handleShare(w http.ResponseWriter, r *http.Request) {
	findLink := func(form url.Values) (string, bool) {
		return share.ExtractURL(sharedField(form, "url"), sharedField(form, "text"), sharedField(form, "title"))
	}
	var form url.Values
	var photos []string
	var problem error
	offered := false // there were photos
	if isMultipart(r) {
		form, photos, problem = s.receivePhotos(w, r, func(before url.Values) bool {
			_, hasLink := findLink(before)
			offered = offered || !hasLink
			return hasLink || s.Wake == nil
		})
		if !offered && !s.formRead(w, problem) {
			return
		}
	} else {
		if !s.parseShare(w, r) {
			return
		}
		form = r.PostForm
	}
	r, done := storing(r)
	defer done()
	shared := sharedField(form, "text")
	sentence := strings.EqualFold(strings.TrimSpace(sharedField(form, "answer")), "text")
	link, ok := findLink(form)
	n := store.NewImport{SourceURL: link}
	if !ok && offered {
		message, status := "imports_off", http.StatusConflict
		if s.Wake != nil && problem != nil {
			message, status = s.photoProblem(problem)
		}
		if s.Wake == nil || problem != nil {
			if sentence {
				s.say(w, status, message, "Limit", store.MaxPhotos)
				return
			}
			p := s.addPage(r)
			p.Error = s.tr().T(message, "Limit", store.MaxPhotos)
			s.render(w, status, "add", p)
			return
		}
		n.Photos = photos
	} else if !ok {
		// Text marked in another app can be a recipe too.
		text := cleanText(shared, maxText)
		if utf8.RuneCountInString(text) < minText || s.Wake == nil {
			s.Logger.Info("no link found", "source", "share")
			if sentence {
				s.say(w, http.StatusUnprocessableEntity, "flash_no_link")
				return
			}
			http.Redirect(w, r, "/review?error=no-link", http.StatusSeeOther)
			return
		}
		n.Text = text
	}
	id, existed, ok := s.addImport(w, r, "share", n)
	switch {
	case !ok:
	case !sentence:
		toAdded(w, r, id, existed)
	case existed:
		s.say(w, http.StatusOK, s.whereKnown(r, id))
	default:
		s.say(w, http.StatusOK, "share_added")
	}
}

// sharedField reads a field of a share. People type the names into a Shortcut
// themselves, and the keyboard of a phone begins them with a capital or adds a
// space. The exact name, which Android sends, wins even if it is empty.
func sharedField(f url.Values, name string) string {
	if f.Has(name) {
		return f.Get(name)
	}
	for _, typed := range slices.Sorted(maps.Keys(f)) {
		if strings.EqualFold(strings.TrimSpace(typed), name) {
			return f.Get(typed)
		}
	}
	return ""
}

// whereKnown is the sentence for a link that was here before. A link with a
// recipe is not on the "To review" page, so it says where the recipe is.
func (s *server) whereKnown(r *http.Request, id int64) string {
	i, err := s.Store.GetImport(r.Context(), id)
	switch {
	case err != nil: // the link is saved all the same
		s.Logger.Error("looking up a known link", "err", err)
		return "flash_existing"
	case i.RecipeID != 0:
		return "share_in_cookbook"
	case i.TrashedID != 0:
		return "share_in_trash"
	}
	return "share_known"
}

// say answers with one sentence instead of a page. It never holds anything
// that the sender wrote.
func (s *server) say(w http.ResponseWriter, status int, key string, kv ...any) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, s.tr().T(key, kv...))
}

// addImport saves a link or a text and wakes the worker. If that fails, it
// answers the request, and ok is false.
func (s *server) addImport(w http.ResponseWriter, r *http.Request, source string, n store.NewImport) (id int64, existed, ok bool) {
	n.PageURL = share.Clean(n.SourceURL)
	n.Wait = s.Wake == nil
	id, existed, err := s.Store.AddImport(r.Context(), n, s.Now())
	if err != nil {
		s.fail(w, "saving link", err)
		return 0, false, false
	}
	s.Logger.Info("import saved", "source", source, "id", id, "existed", existed, "pasted_text", n.Text != "", "photos", len(n.Photos))
	s.wake()
	return id, existed, true
}

// toAdded shows a link that was just saved in the list.
func toAdded(w http.ResponseWriter, r *http.Request, id int64, existed bool) {
	if existed {
		toReview(w, r, id, "existing")
		return
	}
	toReview(w, r, id, "added")
}

func (s *server) wake() {
	if s.Wake != nil {
		s.Wake()
	}
}

// ---- One import ----

// getImport loads the import named in the address, or answers the request
// and returns nil.
func (s *server) getImport(w http.ResponseWriter, r *http.Request) *store.Import {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return nil
	}
	i, err := s.Store.GetImport(r.Context(), id)
	if err != nil {
		s.failRecipe(w, r, "loading import", err)
		return nil
	}
	return i
}

// closed answers a request for an import that has a recipe already.
func closed(w http.ResponseWriter, r *http.Request, i *store.Import) bool {
	switch {
	case i.RecipeID != 0:
		toRecipe(w, r, i.RecipeID, "")
	case i.TrashedID != 0: // the list offers to restore it
		toReview(w, r, i.ID, "existing")
	default:
		return false
	}
	return true
}

// changeImport does something to the import named in the address and goes
// back to the list.
func (s *server) changeImport(w http.ResponseWriter, r *http.Request, done string, change func(id int64) error) {
	id, ok := recipeID(r)
	if !ok {
		s.notFound(w, r)
		return
	}
	if err := change(id); err != nil && !errors.Is(err, store.ErrNotFound) { // not found: it is already done
		s.fail(w, "changing import", err)
		return
	}
	s.Logger.Info("import changed", "id", id, "to", done)
	toReview(w, r, id, done)
}

func (s *server) handleStart(w http.ResponseWriter, r *http.Request) {
	if s.Wake == nil {
		http.Redirect(w, r, "/review", http.StatusSeeOther)
		return
	}
	s.changeImport(w, r, "started", func(id int64) error { return s.Store.StartImport(r.Context(), id, s.Now()) })
	s.wake()
}

// handleWatch lets the worker watch the video of a post whose text was read
// before.
func (s *server) handleWatch(w http.ResponseWriter, r *http.Request) {
	if s.Wake == nil {
		http.Redirect(w, r, "/review", http.StatusSeeOther)
		return
	}
	s.changeImport(w, r, "started", func(id int64) error { return s.Store.StartVideo(r.Context(), id, s.Now()) })
	s.wake()
}

// handleWatchAll does the same for every post that waits for it.
func (s *server) handleWatchAll(w http.ResponseWriter, r *http.Request) {
	if s.Wake != nil {
		n, err := s.Store.StartWaitingVideos(r.Context(), s.Now())
		if err != nil {
			s.fail(w, "starting videos", err)
			return
		}
		s.Logger.Info("waiting videos started", "count", n)
		s.wake()
	}
	http.Redirect(w, r, "/review?started=0", http.StatusSeeOther)
}

func (s *server) handleRemove(w http.ResponseWriter, r *http.Request) {
	s.changeImport(w, r, "removed", func(id int64) error { return s.Store.RemoveImport(r.Context(), id, s.Now()) })
}

func (s *server) handleRestoreImport(w http.ResponseWriter, r *http.Request) {
	s.changeImport(w, r, "highlight", func(id int64) error { return s.Store.RestoreImport(r.Context(), id) })
	s.wake()
}

// handleText offers to paste the recipe's text for a link. What the app
// could read itself is already there.
func (s *server) handleText(w http.ResponseWriter, r *http.Request) {
	i := s.getImport(w, r)
	if i == nil || closed(w, r, i) {
		return
	}
	p := s.textPage(r, i)
	p.Text = cleanText(i.SourceText, maxText)
	s.render(w, http.StatusOK, "text", p)
}

func (s *server) textPage(r *http.Request, i *store.Import) textPage {
	p := textPage{page: s.page(r, "review", s.tr().T("text_title")), ID: i.ID, Title: i.Title, SourceURL: i.SourceURL, ImportsOff: s.Wake == nil}
	if i.Status == store.NeedsVideo && i.Draft != nil {
		p.Hint = s.missing(i.Draft)
	}
	p.Photos = photoViews(i.Photos)
	return p
}

func (s *server) handleSaveText(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	i := s.getImport(w, r)
	if i == nil || closed(w, r, i) {
		return
	}
	text := cleanText(r.PostForm.Get("text"), maxBody)
	message := ""
	switch n := utf8.RuneCountInString(text); {
	case s.Wake == nil:
		message = s.tr().T("imports_off")
	case n > maxText:
		message = s.tr().T("error_text_long", "Limit", maxText)
	case n < minText:
		message = s.tr().T("error_text_short")
	}
	if message != "" {
		p := s.textPage(r, i)
		p.Text, p.Error = text, message
		s.render(w, http.StatusUnprocessableEntity, "text", p)
		return
	}
	s.changeImport(w, r, "started", func(id int64) error {
		return s.Store.StartImportFromText(r.Context(), id, text, s.Now())
	})
	s.wake()
}

// ---- The draft ----

// draftRecipe is what the form starts with: the draft, or what little is
// known about the link.
func draftRecipe(i *store.Import) *store.Recipe {
	r := store.Recipe{Title: i.Title}
	if i.Draft != nil {
		r = i.Draft.Recipe
	}
	r.Cover, r.Author, r.SourceURL, r.Original = i.Cover, i.Author, i.URL(), i.SourceText
	r.Revision = i.Revision
	return &r
}

func (s *server) draftPage(r *http.Request, i *store.Import, recipe *store.Recipe) formPage {
	p := s.formPage(r, recipe)
	p.PageTitle, p.Tab = s.tr().T("form_review"), "review"
	p.Action, p.Cancel = importAddress(i.ID), "/review?highlight="+strconv.FormatInt(i.ID, 10)
	if i.Draft != nil && i.Status != store.NoRecipe {
		p.Note = s.missing(i.Draft)
	}
	if i.Status == store.Ready && i.Reason != "" {
		p.Note = strings.TrimSpace(s.tr().T("import_not_watched", "Reason", s.tr().T("reason_"+i.Reason)) + " " + p.Note)
	}
	if p.Photos = photoViews(i.Photos); len(p.Photos) > 0 && i.Draft != nil && i.Status == store.Ready {
		// Our code can check amounts against a text, but not a text against a photo.
		p.Note = strings.TrimSpace(s.tr().T("photos_compare") + " " + p.Note)
	}
	p.Whole = i.Status == store.Ready && i.Draft != nil && p.Note == ""
	p.Ratings = ratingOptions(recipe.Rating)
	return p
}

// handleDraft shows a draft in the recipe form. Without one, it is the way
// to write a recipe for a link by hand or to keep it as an idea.
func (s *server) handleDraft(w http.ResponseWriter, r *http.Request) {
	i := s.getImport(w, r)
	if i == nil || closed(w, r, i) {
		return
	}
	s.renderBlank(w, s.draftPage(r, i, draftRecipe(i)))
}

func (s *server) handleSaveDraft(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	i := s.getImport(w, r)
	if i == nil {
		return
	}
	if i.RecipeID == 0 && i.TrashedID == 0 && r.PostForm.Get("revision") != strconv.FormatInt(i.Revision, 10) {
		// The video was watched while the form was open. The lines have other
		// numbers now, so the marks of what was sent can't be trusted.
		recipe := draftRecipe(i)
		recipe.Rating, _ = readRating(r.PostForm.Get("rating"))
		p := s.draftPage(r, i, recipe)
		p.Error = s.tr().T("error_draft_changed")
		s.render(w, http.StatusConflict, "form", p)
		return
	}
	recipe, message := s.readRecipe(r.PostForm, draftRecipe(i))
	recipe.Revision = i.Revision
	recipe.Rating, _ = readRating(r.PostForm.Get("rating")) // the form offers only good values
	if message == "" {
		id, err := s.Store.SaveDraft(r.Context(), i.ID, recipe, s.Now())
		switch {
		case err == nil:
			s.Logger.Info("draft saved as recipe", "import", i.ID, "id", id)
			s.wake()
			toRecipe(w, r, id, "saved")
			return
		case errors.Is(err, store.ErrKnown):
			message = "error_link_known"
		case errors.Is(err, store.ErrChanged):
			message = "error_draft_saved"
		default:
			s.failRecipe(w, r, "saving draft", err)
			return
		}
	}
	s.renderError(w, r, s.draftPage(r, i, recipe), message)
}
