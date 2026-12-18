package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/TZdybel/dogear/internal/share"
)

// listLimit is how many links the "To review" page shows.
const listLimit = 200

// handleReview shows the saved links. htmx asks for the same address to
// refresh only the list.
func (s *server) handleReview(w http.ResponseWriter, r *http.Request) {
	p := reviewPage{page: s.page(r, "review", s.Translator.T("nav_review"))}
	q := r.URL.Query()
	switch {
	case q.Has("added"):
		p.Flash = &flash{Kind: "ok", Text: s.Translator.T("flash_added")}
		p.Highlight, _ = strconv.ParseInt(q.Get("added"), 10, 64)
	case q.Has("existing"):
		p.Flash = &flash{Kind: "warn", Text: s.Translator.T("flash_existing")}
		p.Highlight, _ = strconv.ParseInt(q.Get("existing"), 10, 64)
	case q.Get("error") == "no-link":
		p.Flash = &flash{Kind: "warn", Text: s.Translator.T("flash_no_link")}
	case q.Has("highlight"):
		p.Highlight, _ = strconv.ParseInt(q.Get("highlight"), 10, 64)
	}
	rows, err := s.Store.ListImports(r.Context(), listLimit)
	if err != nil {
		s.fail(w, "loading links", err)
		return
	}
	for _, row := range rows {
		p.Links = append(p.Links, linkView{
			ID:             row.ID,
			SourceURL:      row.SourceURL,
			CreatedAtISO:   row.CreatedAt.Format(time.RFC3339),
			CreatedAtLocal: row.CreatedAt.In(s.Location).Format("2006-01-02 15:04"),
			RecipeID:       row.RecipeID,
		})
	}
	if fromHTMX(r) {
		s.render(w, http.StatusOK, "links", p)
		return
	}
	s.render(w, http.StatusOK, "review", p)
}

// handlePaste saves a link typed or pasted into the form.
func (s *server) handlePaste(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	s.saveLink(w, r, "paste", r.PostForm.Get("link"))
}

// handleShare is the Web Share Target: Android posts what another app
// shared. The link is usually inside "text"; "url" is empty on Android.
func (s *server) handleShare(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	f := r.PostForm
	s.saveLink(w, r, "share", f.Get("url"), f.Get("text"), f.Get("title"))
}

func (s *server) saveLink(w http.ResponseWriter, r *http.Request, source string, fields ...string) {
	link, ok := share.ExtractURL(fields...)
	if !ok {
		s.Logger.Info("no link found", "source", source)
		http.Redirect(w, r, "/review?error=no-link", http.StatusSeeOther)
		return
	}
	id, existed, err := s.Store.AddImport(r.Context(), link, s.Now())
	if err != nil {
		s.fail(w, "saving link", err)
		return
	}
	s.Logger.Info("link saved", "source", source, "id", id, "existed", existed)
	param := "added"
	if existed {
		param = "existing"
	}
	http.Redirect(w, r, "/review?"+param+"="+strconv.FormatInt(id, 10), http.StatusSeeOther)
}
