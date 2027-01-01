// Package server is Dogear's HTTP layer: routes, handlers and the
// protections every request passes through.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TZdybel/dogear/internal/highlight"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/ingredient"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/nutrition"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/temperature"
	"github.com/TZdybel/dogear/web"
)

// maxBody limits what a form may send.
const maxBody = 64 << 10

// maxShare is for shares: Safari hands a Shortcut the text of the whole page next to
// its link, and a letter can take nine bytes in a form.
const maxShare = 2 << 20

// saveTime is how long storing something may take.
const saveTime = 30 * time.Second

// Store is what the server needs from the database.
type Store interface {
	AddImport(ctx context.Context, n store.NewImport, now time.Time) (id int64, existed bool, err error)
	ListImports(ctx context.Context, limit int) ([]store.Import, error)
	ListReview(ctx context.Context, shared int64, limit int) ([]store.Import, error)
	CountOpenImports(ctx context.Context) (int, error)
	GetImport(ctx context.Context, id int64) (*store.Import, error)
	StartImport(ctx context.Context, id int64, now time.Time) error
	StartImportFromText(ctx context.Context, id int64, text string, now time.Time) error
	StartVideo(ctx context.Context, id int64, now time.Time) error
	StartWaitingVideos(ctx context.Context, now time.Time) (int64, error)
	StartUpload(ctx context.Context, id int64, video string, now time.Time) error
	RemoveImport(ctx context.Context, id int64, now time.Time) error
	RestoreImport(ctx context.Context, id int64) error
	SaveDraft(ctx context.Context, importID int64, r *store.Recipe, now time.Time) (int64, error)

	ListCards(ctx context.Context) ([]store.Card, error)
	IngredientNames(ctx context.Context) (map[int64][]string, error)
	GetRecipe(ctx context.Context, id int64) (*store.Recipe, error)
	AllRecipes(ctx context.Context) ([]int64, error)
	OnlyNew(ctx context.Context, c *store.Copy) error
	AddCopy(ctx context.Context, c *store.Copy, now time.Time) error
	KnownRecipes(ctx context.Context, recipes []store.Recipe) ([]bool, error)
	AddRecipes(ctx context.Context, recipes []store.Recipe, now time.Time) (int, error)
	GetAnyRecipe(ctx context.Context, id int64) (*store.Recipe, error)
	CreateRecipe(ctx context.Context, r *store.Recipe, now time.Time) (int64, error)
	UpdateRecipe(ctx context.Context, r *store.Recipe, now time.Time) error
	SetRating(ctx context.Context, id int64, rating *int) error
	SetNotes(ctx context.Context, id int64, notes string) error
	TrashRecipe(ctx context.Context, id int64, now time.Time) error
	RestoreRecipe(ctx context.Context, id int64) error
	ListTrash(ctx context.Context) ([]store.Trashed, error)
	Foods(ctx context.Context) (map[store.FoodKey]store.Food, error)
	NameForms(ctx context.Context) (map[store.NameFormKey]store.NameForm, error)
}

// Pictures is what the server needs from the pictures folder.
type Pictures interface {
	http.Handler // serves the picture named by the path value "name"
	Save(data []byte) (name string, err error)
	SavePage(data []byte) (name string, err error) // for a photo of a recipe's text
	Prepare(name string) error                     // fails if the picture can't be used
	Read(name string) (io.ReadCloser, error)       // the whole photo
}

// Options configures the server.
type Options struct {
	Domain    string // "" for browser-only mode: opened at the computer's address
	HTTPS     bool   // built-in HTTPS is on: send HSTS
	Store     Store
	Settings  *settings.Settings
	Pictures  Pictures
	Videos    Videos
	Logger    *slog.Logger
	Version   string
	YTDLP     string // the version of yt-dlp, or ""
	Snapshots interface{ Last() time.Time }
	// Wake tells the import worker that there is something to do. It is nil
	// if imports are off because there is no key for the AI. Links are then
	// only saved. The worker also asks about foods in new recipes.
	Wake func()
	// CheckModel asks Google whether an AI model exists. It is nil like Wake.
	CheckModel func(ctx context.Context, name string) error
	Zone       *time.Location   // for displayed times; defaults to the system's
	Now        func() time.Time // for tests; defaults to time.Now
}

// server answers requests. Each request gets a copy of its own from now, with
// the settings as they were when it came.
type server struct {
	Options
	set          *settings.Values                // nil outside a request
	languages    []option                        // the interface languages, each in its own words
	tmpl         map[string]*template.Template   // by interface language
	ingredients  map[string]*ingredient.Language // by recipe language
	temperatures map[string]*temperature.Reader  // the same
	highlights   map[string]*highlight.Finder    // the same
	uploads      chan struct{}                   // videos that are arriving
	exporting    *sync.Mutex                     // one at a time is enough for the Pi
	loading      *sync.Mutex                     // the same for files that are loaded
}

// New returns the app's root handler with all protections applied.
func New(opts Options) (http.Handler, error) {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Zone == nil {
		opts.Zone = time.Local
	}
	s := &server{Options: opts, tmpl: map[string]*template.Template{}, ingredients: map[string]*ingredient.Language{}, temperatures: map[string]*temperature.Reader{}, highlights: map[string]*highlight.Finder{}, uploads: make(chan struct{}, maxUploads), exporting: &sync.Mutex{}, loading: &sync.Mutex{}}
	// The language can change while Dogear runs, and recipes may be written in
	// another one than the interface.
	for _, code := range i18n.Languages() {
		tr, err := i18n.New(code)
		if err != nil {
			return nil, err
		}
		if s.tmpl[code], err = parseTemplates(tr, opts.Version); err != nil {
			return nil, err
		}
		s.languages = append(s.languages, option{Value: code, Text: tr.T("language_name")})
	}
	for _, code := range lang.Codes() {
		s.ingredients[code] = ingredient.New(lang.Get(code), nutrition.TypedCup)
		s.temperatures[code] = temperature.New(lang.Get(code))
		s.highlights[code] = highlight.New(lang.Get(code), s.temperatures[code])
	}

	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	handle := func(pattern string, h func(*server, http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { h(s.now(), w, r) })
	}
	// Android may close the app as soon as something was shared or saved. What
	// these store must be there all the same.
	save := func(pattern string, h func(*server, http.ResponseWriter, *http.Request)) {
		handle(pattern, func(s *server, w http.ResponseWriter, r *http.Request) {
			r, done := storing(r)
			defer done()
			h(s, w, r)
		})
	}
	handle("GET /{$}", (*server).handleHome)
	handle("GET /add", (*server).handleAdd)
	handle("GET /photos", (*server).handlePhotosPage)
	handle("POST /photos", (*server).handlePhotos)
	handle("GET /review", (*server).handleReview)
	handle("GET /review/{id}", (*server).handleDraft)
	save("POST /review/{id}", (*server).handleSaveDraft)
	save("POST /review/{id}/import", (*server).handleStart)
	handle("GET /review/{id}/text", (*server).handleText)
	save("POST /review/{id}/text", (*server).handleSaveText)
	save("POST /review/{id}/watch", (*server).handleWatch)
	handle("GET /review/{id}/video", (*server).handleVideoPage)
	handle("POST /review/{id}/video", (*server).handleVideo)
	save("POST /review/videos", (*server).handleWatchAll)
	handle("POST /videos", (*server).handleNewVideo)
	save("POST /review/{id}/remove", (*server).handleRemove)
	save("POST /review/{id}/restore", (*server).handleRestoreImport)
	save("POST /links", (*server).handlePaste)
	handle("GET /recipes/new", (*server).handleNew)
	save("POST /recipes", (*server).handleCreate)
	handle("GET /recipes/{id}", (*server).handleRecipe)
	save("POST /recipes/{id}", (*server).handleUpdate)
	handle("GET /recipes/{id}/edit", (*server).handleEdit)
	handle("GET /recipes/{id}/shopping", (*server).handleShopping)
	handle("POST /recipes/{id}/shopping", (*server).handleSendShopping)
	save("POST /recipes/{id}/rating", (*server).handleRating)
	save("POST /recipes/{id}/notes", (*server).handleNotes)
	save("POST /recipes/{id}/trash", (*server).handleTrash)
	save("POST /recipes/{id}/restore", (*server).handleRestore)
	handle("GET /trash", (*server).handleTrashList)
	handle("GET /settings", (*server).handleSettings)
	handle("POST /settings", (*server).handleSaveSettings)
	handle("GET /export", (*server).handleExport)
	handle("GET /export/recipes", (*server).handleExportRecipes)
	handle("GET /recipes/{id}/export", (*server).handleExportRecipe)
	handle("POST /settings/copy", (*server).handleCopy)
	handle("POST /settings/corgi", (*server).handleCorgi)
	handle("POST /pictures", (*server).handleUpload)
	mux.Handle("GET /pictures/{name}", opts.Pictures)
	handle("POST /share", (*server).handleShare)
	// The address in a Shortcut is typed by hand, and "/share" is easily forgotten.
	handle("POST /{$}", (*server).handleShare)
	handle("GET /manifest.webmanifest", (*server).handleManifest)
	mux.HandleFunc("GET /sw.js", func(w http.ResponseWriter, r *http.Request) {
		// Not under /static/, because a service worker counts only for its own folder.
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, static, "sw.js")
	})
	mux.Handle("GET /static/", http.StripPrefix("/static/", cacheStatic(http.FileServerFS(static))))
	handle("GET /", (*server).handleUnknown)

	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Logger.Warn("blocked cross-origin request",
			"method", r.Method, "path", r.URL.Path,
			"sec_fetch_site", r.Header.Get("Sec-Fetch-Site"), "origin", r.Header.Get("Origin"))
		http.Error(w, s.now().tr().T("error_forbidden"), http.StatusForbidden)
	}))

	var h http.Handler = mux
	h = cop.Handler(h)
	h = s.securityHeaders(h)
	h = s.hostCheck(h)
	return h, nil
}

// now is the server for one request. Someone may change the settings while a
// page is put together, and it must not come out in two languages.
func (s *server) now() *server {
	one := *s
	one.set = s.Settings.Current()
	return &one
}

// tr writes in the language of this request.
func (s *server) tr() *i18n.Translator { return s.set.Translator }

// newLanguage is the language of a new recipe, unless its lines tell another.
func (s *server) newLanguage() string { return lang.Of(s.set.Language).Code }

// zone is the time zone for the times that people see.
func (s *server) zone() *time.Location { return s.Zone }

// parseTemplates loads all templates. "t" translates, "asset" gives the
// address of a static file, which changes with every version.
func parseTemplates(tr *i18n.Translator, version string) (*template.Template, error) {
	return template.New("").Funcs(template.FuncMap{
		"t":     tr.T,
		"dict":  dict,
		"asset": func(name string) string { return "/static/" + name + "?v=" + url.QueryEscape(version) },
	}).ParseFS(web.Templates, "templates/*.html")
}

// browserOnly reports whether Dogear has no domain and no HTTPS.
func (s *server) browserOnly() bool { return s.Domain == "" }

// scheme is how people reach Dogear, which behind a reverse proxy is not how
// the request arrived. Nobody has a certificate for a home address.
func (s *server) scheme() string {
	if !s.HTTPS && (s.browserOnly() || net.ParseIP(s.Domain) != nil) {
		return "http"
	}
	return "https"
}

// homeHost reports whether a Host header can only mean a device at home: an
// IP address, localhost, or a name ending in .local. A DNS-rebinding attack
// needs a name that the attacker owns, and none of these can be owned.
func homeHost(host string) bool {
	if _, err := netip.ParseAddrPort(host); err == nil {
		return true
	}
	if ip, ok := strings.CutPrefix(host, "["); ok {
		addr, err := netip.ParseAddr(strings.TrimSuffix(ip, "]"))
		return err == nil && addr.Is6() && strings.HasSuffix(ip, "]")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Is4() // IPv6 only in brackets, as browsers write it
	}
	name := host
	if h, port, err := net.SplitHostPort(host); err == nil {
		if _, err := strconv.ParseUint(port, 10, 16); err != nil {
			return false
		}
		name = h
	}
	name = strings.TrimSuffix(strings.ToLower(name), ".")
	return name == "localhost" || len(name) > len(".local") && strings.HasSuffix(name, ".local")
}

// hostCheck rejects requests for any host name but the configured one, or in
// browser-only mode for any that isn't surely at home. This stops
// DNS-rebinding attacks, where another website points its own name at this
// server's address.
func (s *server) hostCheck(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.browserOnly() {
			if !homeHost(r.Host) {
				s.Logger.Warn("rejected request for unexpected host. To use a name, set DOGEAR_DOMAIN", "host", r.Host, "path", r.URL.Path)
				http.Error(w, s.now().tr().T("error_wrong_host_browser_only"), http.StatusMisdirectedRequest)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		host = strings.TrimSuffix(strings.ToLower(host), ".")
		if host != s.Domain && s.toOwnAddress(r) {
			// Once is normal. Behind a proxy that hides the name, it never ends.
			s.Logger.Warn("sent a browser on to the domain. If pages never open, the reverse proxy must pass on the original host name in the Host header", "host", r.Host, "domain", s.Domain)
			http.Redirect(w, r, "https://"+s.Domain+"/", http.StatusFound)
			return
		}
		if host != s.Domain {
			s.Logger.Warn("rejected request for unexpected host", "host", r.Host, "path", r.URL.Path)
			http.Error(w, s.now().tr().T("error_wrong_host"), http.StatusMisdirectedRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// toOwnAddress reports whether someone opened Dogear by the address of the
// computer, as the button in Home Assistant does. Behind a reverse proxy that
// handles HTTPS, Dogear can only point to its own name. With built-in HTTPS,
// package tlsserve does the same.
func (s *server) toOwnAddress(r *http.Request) bool {
	return !s.HTTPS && r.Method == http.MethodGet && r.URL.Path == "/" && net.ParseIP(s.Domain) == nil && strings.Contains(s.Domain, ".")
}

func (s *server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		// Other websites learn nothing. Not "no-referrer": without HTTPS
		// browsers would then hide the origin of our own forms as well, and
		// the cross-origin check would block them.
		h.Set("Referrer-Policy", "same-origin")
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

// page fills in what every page needs. An error counting links is not worth
// failing the page for.
func (s *server) page(r *http.Request, tab, title string) page {
	p := page{Lang: s.tr().Lang(), Version: s.Version, BrowserOnly: s.browserOnly(), Tab: tab, PageTitle: title}
	if c, err := r.Cookie("theme"); err == nil && (c.Value == "light" || c.Value == "dark") {
		p.Theme = c.Value
	}
	p.Look = corgiLook(r)
	n, err := s.Store.CountOpenImports(r.Context())
	if err != nil {
		s.Logger.Error("counting links", "err", err)
	}
	p.ReviewCount = n
	return p
}

// fromHTMX reports whether htmx asks for a part of a page.
func fromHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") != "" }

// render writes one template as the response.
func (s *server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := s.tmpl[s.tr().Lang()].ExecuteTemplate(w, name, data); err != nil {
		s.Logger.Error("rendering page", "template", name, "err", err)
	}
}

func (s *server) parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	return s.formRead(w, r.ParseForm())
}

// parseShare reads a share without files.
func (s *server) parseShare(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxShare)
	return s.formRead(w, r.ParseForm())
}

// formRead answers the request if its form could not be read.
func (s *server) formRead(w http.ResponseWriter, err error) bool {
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, s.tr().T("error_too_large"), http.StatusRequestEntityTooLarge)
			return false
		}
		http.Error(w, s.tr().T("error_generic"), http.StatusBadRequest)
		return false
	}
	return true
}

// handleUnknown answers for addresses that do not exist.
func (s *server) handleUnknown(w http.ResponseWriter, r *http.Request) { s.notFound(w, r) }

func (s *server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, http.StatusNotFound, "message", messagePage{page: s.page(r, "", ""), Text: s.tr().T("error_not_found")})
}

func (s *server) fail(w http.ResponseWriter, what string, err error) {
	s.Logger.Error(what, "err", err)
	http.Error(w, s.tr().T("error_generic"), http.StatusInternalServerError)
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose"`
}

type shareTarget struct {
	Action  string      `json:"action"`
	Method  string      `json:"method"`
	Enctype string      `json:"enctype"`
	Params  shareParams `json:"params"`
}

type shareParams struct {
	Title string       `json:"title"`
	Text  string       `json:"text"`
	URL   string       `json:"url"`
	Files []shareFiles `json:"files"`
}

type shareFiles struct {
	Name   string   `json:"name"`
	Accept []string `json:"accept"`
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
		Description:     s.tr().T("app_description"),
		Lang:            s.tr().Lang(),
		StartURL:        "/",
		Scope:           "/",
		Display:         "standalone",
		BackgroundColor: "#f6f4f4",
		ThemeColor:      "#f6f4f4",
		Icons: []manifestIcon{
			icon("corgi-v3", "192", "any"),
			icon("corgi-v3", "512", "any"),
			icon("corgi-v3-maskable", "192", "maskable"),
			icon("corgi-v3-maskable", "512", "maskable"),
		},
		ShareTarget: shareTarget{
			Action: "/share",
			Method: "POST",
			// Until version 1.7.0 it was URL-encoded. Installed apps send that until
			// the phone has read this file again, which can take days.
			Enctype: "multipart/form-data",
			Params:  shareParams{Title: "title", Text: "text", URL: "url", Files: []shareFiles{{Name: "photos", Accept: []string{"image/*"}}}},
		},
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	if err := json.NewEncoder(w).Encode(m); err != nil {
		s.Logger.Error("writing manifest", "err", err)
	}
}

// dict makes a map from name and value pairs, so that a template can pass
// several values to another template.
func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, errors.New("dict needs name and value pairs")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		name, ok := pairs[i].(string)
		if !ok {
			return nil, errors.New("dict names must be text")
		}
		m[name] = pairs[i+1]
	}
	return m, nil
}
