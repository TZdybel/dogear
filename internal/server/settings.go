package server

import (
	"net/http"
	"strconv"
)

// handleSettings shows what is needed now and then: the export, and what
// Dogear does by itself.
func (s *server) handleSettings(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusOK, "settings", s.settingsPage(r))
}

func (s *server) settingsPage(r *http.Request) settingsPage {
	t := s.Translator
	p := settingsPage{page: s.page(r, "", t.T("settings_title")), uploadView: uploadView{Action: "/settings/copy", Limit: maxCopy}, YTDLP: s.YTDLP}
	if q := r.URL.Query(); q.Has("loaded") {
		n := func(name string) int { n, _ := strconv.Atoi(q.Get(name)); return n }
		p.Flash = &flash{Kind: "ok", Text: t.T("flash_copy", "Recipes", n("loaded"), "Links", n("links"))}
		if known := n("known"); known > 0 {
			p.Flash.Text += " " + t.T("flash_copy_known", "Count", known)
		}
		if broken := n("broken"); broken > 0 {
			p.Flash.Kind = "warn"
			p.Flash.Text += " " + t.T("flash_copy_pictures", "Count", broken)
		}
	}
	if s.Snapshots != nil {
		if last := s.Snapshots.Last(); !last.IsZero() {
			p.Snapshot = s.when(last)
		}
	}
	return p
}

// corgiLook returns the corgi drawn on pages: Tori, unless the person picked
// Dango in the settings.
func corgiLook(r *http.Request) string {
	if c, err := r.Cookie("corgi"); err == nil && c.Value == "dango" {
		return "dango"
	}
	return "tori"
}

// handleCorgi keeps the corgi picked in the settings in a cookie, as the
// theme is kept. A cookie, not a database setting, because each phone can
// pick its own.
func (s *server) handleCorgi(w http.ResponseWriter, r *http.Request) {
	look := r.FormValue("corgi")
	if look != "tori" && look != "dango" {
		http.Error(w, "unknown corgi", http.StatusBadRequest)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: "corgi", Value: look, Path: "/", MaxAge: 34560000, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil, HttpOnly: true}) //nolint:gosec // Dogear also runs over plain HTTP, and this is only a picture to show
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}
