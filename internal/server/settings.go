package server

import "net/http"

// handleSettings shows what is needed now and then: the export, and what
// Dogear does by itself.
func (s *server) handleSettings(w http.ResponseWriter, r *http.Request) {
	p := settingsPage{page: s.page(r, "", s.Translator.T("settings_title")), YTDLP: s.YTDLP}
	if s.Snapshots != nil {
		if last := s.Snapshots.Last(); !last.IsZero() {
			p.Snapshot = s.when(last)
		}
	}
	s.render(w, http.StatusOK, "settings", p)
}
