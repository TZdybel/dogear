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
