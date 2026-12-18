// Package server is Dogear's HTTP layer: routes, handlers and the
// protections every request passes through.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/share"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/web"
)

// maxBody limits what a form or share may send.
const maxBody = 64 << 10

// listLimit is how many links the home page shows.
const listLimit = 200

// Store is what the server needs from the database.
type Store interface {
	AddImport(ctx context.Context, sourceURL string, now time.Time) (id int64, existed bool, err error)
	ListImports(ctx context.Context, limit int) ([]store.Import, error)
}

// Options configures the server.
type Options struct {
	Domain     string
	HTTPS      bool // built-in HTTPS is on: send HSTS
	Store      Store
	Translator *i18n.Translator
	Location   *time.Location
	Logger     *slog.Logger
	Version    string
	Now        func() time.Time // for tests; defaults to time.Now
}

type server struct {
	Options
	tmpl *template.Template
}

// New returns the app's root handler with all protections applied.
func New(opts Options) (http.Handler, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	s := &server{Options: opts}

	tmpl, err := template.New("").Funcs(template.FuncMap{
		"t": opts.Translator.T,
	}).ParseFS(web.Templates, "templates/*.html")
	if err != nil {
		return nil, err
	}
	s.tmpl = tmpl

	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /links", s.handleLinks)
	mux.HandleFunc("POST /links", s.handlePaste)
	mux.HandleFunc("POST /share", s.handleShare)
	mux.HandleFunc("GET /manifest.webmanifest", s.handleManifest)
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServerFS(static))))

	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Logger.Warn("blocked cross-origin request",
			"method", r.Method, "path", r.URL.Path,
			"sec_fetch_site", r.Header.Get("Sec-Fetch-Site"), "origin", r.Header.Get("Origin"))
		http.Error(w, s.Translator.T("error_forbidden"), http.StatusForbidden)
	}))

	var h http.Handler = mux
	h = cop.Handler(h)
	h = s.securityHeaders(h)
	h = s.hostCheck(h)
	return h, nil
}

// hostCheck rejects requests for any host name but the configured one.
// This stops DNS-rebinding attacks, where another website points its own
// name at this server's address.
func (s *server) hostCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.TrimSuffix(strings.ToLower(host), ".")
		if host != s.Domain {
			s.Logger.Warn("rejected request for unexpected host", "host", r.Host, "path", r.URL.Path)
			http.Error(w, s.Translator.T("error_wrong_host"), http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		if s.HTTPS {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Files change only with a new version; pages add ?v=<version>.
		w.Header().Set("Cache-Control", "public, max-age=86400")
		next.ServeHTTP(w, r)
	})
}

type flash struct {
	Kind string // "ok" or "warn"
	Text string
}

type linkView struct {
	ID             int64
	SourceURL      string
	CreatedAtISO   string
	CreatedAtLocal string
}

type pageData struct {
	Lang      string
	Version   string
	Flash     *flash
	Highlight int64
	Links     []linkView
}

func (s *server) pageData(r *http.Request) (pageData, error) {
	d := pageData{Lang: s.Translator.Lang(), Version: s.Version}
	q := r.URL.Query()
	switch {
	case q.Has("added"):
		d.Flash = &flash{"ok", s.Translator.T("flash_added")}
		d.Highlight, _ = strconv.ParseInt(q.Get("added"), 10, 64)
	case q.Has("existing"):
		d.Flash = &flash{"warn", s.Translator.T("flash_existing")}
		d.Highlight, _ = strconv.ParseInt(q.Get("existing"), 10, 64)
	case q.Get("error") == "no-link":
		d.Flash = &flash{"warn", s.Translator.T("flash_no_link")}
	case q.Has("highlight"):
		d.Highlight, _ = strconv.ParseInt(q.Get("highlight"), 10, 64)
	}
	rows, err := s.Store.ListImports(r.Context(), listLimit)
	if err != nil {
		return d, err
	}
	for _, row := range rows {
		d.Links = append(d.Links, linkView{
			ID:             row.ID,
			SourceURL:      row.SourceURL,
			CreatedAtISO:   row.CreatedAt.Format(time.RFC3339),
			CreatedAtLocal: row.CreatedAt.In(s.Location).Format("2006-01-02 15:04"),
		})
	}
	return d, nil
}

func (s *server) handleIndex(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "index")
}

func (s *server) handleLinks(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, "links")
}

func (s *server) render(w http.ResponseWriter, r *http.Request, name string) {
	d, err := s.pageData(r)
	if err != nil {
		s.fail(w, "loading links", err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.tmpl.ExecuteTemplate(w, name, d); err != nil {
		s.Logger.Error("rendering page", "template", name, "err", err)
	}
}

// handlePaste saves a link typed or pasted into the form.
func (s *server) handlePaste(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	s.save(w, r, "paste", r.PostForm.Get("link"))
}

// handleShare is the Web Share Target: Android posts what another app
// shared. The link is usually inside "text"; "url" is empty on Android.
func (s *server) handleShare(w http.ResponseWriter, r *http.Request) {
	if !s.parseForm(w, r) {
		return
	}
	f := r.PostForm
	s.save(w, r, "share", f.Get("url"), f.Get("text"), f.Get("title"))
}

func (s *server) parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := r.ParseForm(); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, s.Translator.T("error_too_large"), http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, s.Translator.T("error_generic"), http.StatusBadRequest)
		return false
	}
	return true
}

func (s *server) save(w http.ResponseWriter, r *http.Request, source string, fields ...string) {
	link, ok := share.ExtractURL(fields...)
	if !ok {
		s.Logger.Info("no link found", "source", source)
		http.Redirect(w, r, "/?error=no-link", http.StatusSeeOther)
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
	http.Redirect(w, r, "/?"+param+"="+strconv.FormatInt(id, 10), http.StatusSeeOther)
}

func (s *server) fail(w http.ResponseWriter, what string, err error) {
	s.Logger.Error(what, "err", err)
	http.Error(w, s.Translator.T("error_generic"), http.StatusInternalServerError)
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type shareTarget struct {
	Action  string            `json:"action"`
	Method  string            `json:"method"`
	Enctype string            `json:"enctype"`
	Params  map[string]string `json:"params"`
}

type manifest struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Description     string         `json:"description"`
	Lang            string         `json:"lang"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	BackgroundColor string         `json:"background_color"`
	ThemeColor      string         `json:"theme_color"`
	Icons           []manifestIcon `json:"icons"`
	ShareTarget     shareTarget    `json:"share_target"`
}

func (s *server) handleManifest(w http.ResponseWriter, _ *http.Request) {
	icon := func(kind, size, purpose string) manifestIcon {
		return manifestIcon{Src: "/static/icons/" + kind + "-" + size + ".png", Sizes: size + "x" + size, Type: "image/png", Purpose: purpose}
	}
	m := manifest{
		ID:              "/",
		Name:            "Dogear",
		ShortName:       "Dogear",
		Description:     s.Translator.T("app_description"),
		Lang:            s.Translator.Lang(),
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		BackgroundColor: "#f4ead5",
		ThemeColor:      "#f4ead5",
		Icons: []manifestIcon{
			icon("icon", "192", "any"),
			icon("icon", "512", "any"),
			icon("maskable", "192", "maskable"),
			icon("maskable", "512", "maskable"),
		},
		ShareTarget: shareTarget{
			Action:  "/share",
			Method:  "POST",
			Enctype: "application/x-www-form-urlencoded",
			Params:  map[string]string{"title": "title", "text": "text", "url": "url"},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	if err := json.NewEncoder(w).Encode(m); err != nil {
		s.Logger.Error("writing manifest", "err", err)
	}
}
