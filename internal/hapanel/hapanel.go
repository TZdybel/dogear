// Package hapanel is the door from Home Assistant to Dogear.
//
// Home Assistant's button for an app can open the app's own port only at the
// address that Home Assistant itself was opened at. That may be a proxy or a
// tunnel that knows nothing of Dogear. So the button opens this page instead,
// through Home Assistant ("ingress"), and the page leads to Dogear's address.
// Without a domain that is the address of Home Assistant itself with Dogear's
// port, which only the page's script can find out.
// Nothing else of Dogear can be reached this way.
package hapanel

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/TZdybel/dogear/internal/i18n"
)

const (
	// Address is where Home Assistant expects the page.
	Address = ":8099"
	// supervisor is the only one that may ask for it.
	supervisor = "172.30.32.2"
	// SupervisorAPI answers questions about the app itself.
	SupervisorAPI = "http://supervisor"
	// usualPort is the one that the app definition suggests.
	usualPort = 443
)

//go:embed panel.js
var script []byte

var page = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html lang="{{.Lang}}">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta name="color-scheme" content="light dark"><title>Dogear</title></head>
<body>{{if .Address}}<p><a href="{{.Address}}" target="_top">{{.Text}}</a></p>
{{else}}<p><a data-port="{{.Port}}" target="_top">{{.Text}}</a></p><p id="elsewhere" hidden>{{.Elsewhere}}</p>
{{end}}<script src="panel.js"></script></body>
</html>
`))

// Options configures the page.
type Options struct {
	Domain string // "" in browser-only mode
	HTTPS  bool   // built-in HTTPS is on: phones reach Dogear's own port
	Port   string // Dogear's port in the container, such as "8443"
	API    string // SupervisorAPI, or another one in tests
	Token  string // from Home Assistant, for its API
	// Translator returns the one for the language that counts now.
	Translator func() *i18n.Translator
	Logger     *slog.Logger
}

// Handler serves the page to Home Assistant and refuses everyone else.
func Handler(o Options) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		tr := o.Translator()
		data := map[string]string{
			"Lang": tr.Lang(),
			// The link, in case the page can't go on by itself.
			"Text": tr.T("panel_open"),
			// Shown without a domain, if Home Assistant was opened at a name
			// that doesn't lead to Dogear.
			"Elsewhere": tr.T("panel_elsewhere"),
		}
		if o.Domain != "" {
			data["Address"] = o.address(r.Context())
		} else {
			data["Port"] = strconv.Itoa(cmp.Or(o.hostPort(r.Context()), usualPort))
		}
		err := page.Execute(w, data)
		if err != nil {
			o.Logger.Warn("page for Home Assistant", "err", err)
		}
	})
	mux.HandleFunc("GET /panel.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		_, _ = w.Write(script)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if host, _, err := net.SplitHostPort(r.RemoteAddr); err != nil || host != supervisor {
			http.Error(w, "only for Home Assistant", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

// address is where people open Dogear. Which port that is, only Home
// Assistant knows. Without an answer it is the usual one. Behind a reverse
// proxy, Dogear's own port is of no use to anyone.
func (o Options) address(ctx context.Context) string {
	address := "https://" + o.Domain
	if o.HTTPS {
		if port := o.hostPort(ctx); port != 0 && port != usualPort {
			address += ":" + strconv.Itoa(port)
		}
	}
	return address + "/"
}

// hostPort asks Home Assistant which of the computer's ports leads to Dogear.
// It returns 0 if there is none, or no answer.
func (o Options) hostPort(ctx context.Context) int {
	port, err := o.askPort(ctx)
	if err != nil {
		o.Logger.Warn("asking Home Assistant for the port", "err", err)
	}
	return port
}

func (o Options) askPort(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, o.API+"/addons/self/info", nil)
	if err != nil {
		return 0, err
	}
	r.Header.Set("Authorization", "Bearer "+o.Token)
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return 0, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("status %d", res.StatusCode)
	}
	// The answer holds the settings too, with both keys. Only the ports are
	// taken out of it.
	var info struct {
		Data struct {
			Network map[string]*int `json:"network"`
		} `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&info); err != nil {
		return 0, fmt.Errorf("unexpected answer") //nolint:err113,perfsprint // the real error could quote the answer
	}
	if port := info.Data.Network[o.Port+"/tcp"]; port != nil {
		return *port, nil
	}
	return 0, nil
}
