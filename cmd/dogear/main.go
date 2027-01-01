// Command dogear runs the Dogear web app.
//
// What it needs to start, and its keys, come from environment variables (or the
// options file named by DOGEAR_OPTIONS_FILE); see the README. The rest is set on
// the Settings page.
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // time zones work even in a minimal image

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/config"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/hapanel"
	"github.com/TZdybel/dogear/internal/homeassistant"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/lang"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/server"
	"github.com/TZdybel/dogear/internal/settings"
	"github.com/TZdybel/dogear/internal/snapshot"
	"github.com/TZdybel/dogear/internal/social"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/tlsserve"
	"github.com/TZdybel/dogear/internal/video"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == picture.ReaderCommand {
		if err := picture.LimitMemory(); err != nil {
			fmt.Fprintln(os.Stderr, "limiting the memory:", err)
			os.Exit(1)
		}
		os.Exit(picture.RunReader(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Getenv, logger)
	stop()
	if err != nil {
		logger.Error("dogear stopped", "err", err)
		os.Exit(1)
	}
}

// run is Dogear from start to end. It ends well when ctx does.
func run(ctx context.Context, getenv func(string) string, logger *slog.Logger) error {
	cfg, err := config.Load(getenv, os.ReadFile)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	logger.Info("dogear starting", append([]any{"version", version, "time", time.Now().Format("15:04 MST")}, cfg.LogAttrs()...)...)

	ctx, stop := context.WithCancel(ctx)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("creating data folder: %w", err)
	}
	// In the image, yt-dlp runs as another user. The folder may have been made
	// by Docker or Home Assistant, readable for everyone.
	if os.Geteuid() == 0 {
		if err := os.Chmod(cfg.DataDir, 0o700); err != nil { //nolint:gosec // a folder needs the x
			return fmt.Errorf("closing the data folder to other users: %w", err)
		}
	}
	// After the data folder is closed: Home Assistant keeps the options there.
	for _, file := range cfg.KeyFiles {
		if err := checkKey(ctx, file); err != nil {
			return err
		}
	}
	copies := filepath.Join(cfg.DataDir, "snapshots")
	st, err := store.OpenWith(ctx, filepath.Join(cfg.DataDir, "dogear.db"), func(ctx context.Context, old *store.Store) error {
		folder, err := snapshot.Open(copies, old)
		if err != nil {
			return err
		}
		logger.Info("this version changes the database, so it is copied first", "folder", copies)
		return folder.BeforeUpdate(ctx)
	})
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	set, err := openSettings(ctx, cfg, st, logger)
	if err != nil {
		return err
	}
	logger.Info("settings of the app", set.Current().LogAttrs()...)
	pictures, err := picture.Open(filepath.Join(cfg.DataDir, "pictures"))
	if err != nil {
		return err
	}
	defer func() { _ = pictures.Close() }()
	videos, err := video.Open(filepath.Join(cfg.DataDir, "videos"))
	if err != nil {
		return err
	}
	defer func() { _ = videos.Close() }()

	snapshots, err := snapshot.Open(copies, st)
	if err != nil {
		return err
	}

	// The database closes only after all work on it has ended. An import that was
	// cut off goes back into the queue first.
	var running sync.WaitGroup
	defer running.Wait()
	defer stop()

	// Links are imported only with a key for the AI.
	var wake func()
	var checkModel func(context.Context, string) error
	sweepVideos := func(context.Context, time.Time) {}
	if cfg.GeminiKey != "" {
		model := func() string { return cmp.Or(set.Current().GeminiModel, ai.DefaultModel) }
		gemini, err := ai.NewGemini(ctx, cfg.GeminiKey.Reveal(), model, "")
		if err != nil {
			return err
		}
		worker := newWorker(gemini, st, set, pictures, videos, logger)
		wake, sweepVideos, checkModel = worker.Wake, worker.SweepVideos, gemini.CheckModel
		running.Go(func() { worker.Run(ctx) })
	}

	handler, err := server.New(server.Options{
		Domain:     cfg.Domain,
		HTTPS:      cfg.TLS,
		Store:      st,
		Settings:   set,
		Pictures:   pictures,
		Videos:     videos,
		Snapshots:  snapshots,
		YTDLP:      ytdlpVersion(),
		Logger:     logger,
		Version:    version,
		Wake:       wake,
		CheckModel: checkModel,
	})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    32 << 10,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelDebug),
	}

	if cfg.TLS {
		tlsCfg, err := newTLS(ctx, cfg, logger)
		if err != nil {
			return fmt.Errorf("setting up HTTPS: %w", err)
		}
		srv.TLSConfig = tlsCfg
	}

	var cleaned time.Time
	hourly := func() {
		// The copy comes before anything is deleted for good.
		if made, err := snapshots.Daily(ctx, time.Now()); ctx.Err() != nil {
			return // the app stops, and the next start makes the copy
		} else if err != nil {
			logger.Error("daily copy of the database", "err", err)
		} else if made {
			logger.Info("daily copy of the database made")
		}
		if time.Since(cleaned) < 24*time.Hour {
			return
		}
		server.CleanUp(context.WithoutCancel(ctx), st, pictures, time.Now(), logger) // it is quick
		if wake != nil {
			wake() // to ask again about the foods and names that were forgotten
		}
		if !cleaned.IsZero() { // at the start, the worker does it
			// Not those that someone is uploading right now.
			sweepVideos(ctx, time.Now().Add(-time.Hour))
		}
		cleaned = time.Now()
	}
	running.Go(func() { everyHour(ctx, logger, hourly) })

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", cfg.Listen, err)
	}
	scheme := "http"
	if cfg.TLS {
		scheme = "https"
		ln = tlsserve.RedirectPlain(ln, cfg.Domain)
	}
	if cfg.BrowserOnly() {
		logger.Info("dogear listening in browser-only mode, without HTTPS. Open it at http://, this computer's address and the published port, such as http://192.168.1.10:8080", "address", cfg.Listen)
	} else {
		logger.Info("dogear listening", "address", cfg.Listen, "url", scheme+"://"+cfg.Domain)
	}

	// Home Assistant gives a token to every app that it runs.
	if token := getenv("SUPERVISOR_TOKEN"); token != "" {
		closePanel := startPanel(ctx, cfg, set, token, logger)
		defer closePanel()
	}

	errc := make(chan error, 1)
	go func() {
		if cfg.TLS {
			errc <- srv.ServeTLS(ln, "", "")
		} else {
			errc <- srv.Serve(ln)
		}
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// An upload that is still running is cut off. Nothing of it stays.
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Warn("closing open connections", "err", err)
			_ = srv.Close()
		}
	}
	return nil
}

// openSettings loads what is set in the app. The token stays here: package
// settings only gets a way to use it.
func openSettings(ctx context.Context, cfg config.Config, st *store.Store, logger *slog.Logger) (*settings.Settings, error) {
	o := settings.Options{Start: cfg.Start, UsualHomeAssistant: cfg.UsualHomeAssistant, Logger: logger}
	if cfg.HomeAssistantToken != "" {
		o.Connect = func(address, entity string) (settings.HomeAssistant, error) {
			return homeassistant.New(address, cfg.HomeAssistantToken.Reveal(), entity)
		}
	}
	return settings.Open(ctx, st, o)
}

// checkKey returns an error if yt-dlp could read this file with a key in it.
func checkKey(ctx context.Context, file string) error {
	// Outside the image, yt-dlp runs as the same user anyway.
	if os.Geteuid() != 0 {
		return nil
	}
	return social.CheckKey(ctx, file)
}

// newTLS returns the built-in HTTPS with the certificate that the settings
// choose: the user's own files, or one through the domain's DNS service.
func newTLS(ctx context.Context, cfg config.Config, logger *slog.Logger) (*tls.Config, error) {
	if cfg.OwnCert() {
		return tlsserve.Files(tlsserve.FileOptions{
			Domain: cfg.Domain, CertFile: cfg.CertFile, KeyFile: cfg.KeyFile, Logger: logger,
			Check: func(keyFile string) error { return checkKey(ctx, keyFile) },
		})
	}
	dns := tlsserve.Cloudflare(cfg.CloudflareToken.Reveal())
	if cfg.DuckDNSToken != "" {
		dns = tlsserve.DuckDNS(cfg.DuckDNSToken.Reveal())
	}
	return tlsserve.Config(ctx, tlsserve.Options{
		Domain: cfg.Domain, Email: cfg.ACMEEmail, DNS: dns, DataDir: cfg.DataDir, Logger: logger,
	})
}

// startPanel serves the page behind the button in Home Assistant. Dogear works
// without it, so an error is only noted.
func startPanel(ctx context.Context, cfg config.Config, set *settings.Settings, token string, logger *slog.Logger) (stop func()) {
	_, port, _ := net.SplitHostPort(cfg.Listen)
	srv := &http.Server{
		Handler: hapanel.Handler(hapanel.Options{
			Domain: cfg.Domain, HTTPS: cfg.TLS, Port: port, API: hapanel.SupervisorAPI, Token: token,
			Translator: func() *i18n.Translator { return set.Current().Translator }, Logger: logger,
		}),
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		IdleTimeout:    time.Minute,
		MaxHeaderBytes: 32 << 10,
		ErrorLog:       slog.NewLogLogger(logger.Handler(), slog.LevelDebug),
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", hapanel.Address)
	if err != nil {
		logger.Warn("the button in Home Assistant will not work", "err", err)
		return func() {}
	}
	go func() { _ = srv.Serve(ln) }()
	return func() { _ = srv.Close() }
}

// everyHour does the work now and once an hour until ctx ends. A crash in it is
// noted and must not stop the app.
func everyHour(ctx context.Context, logger *slog.Logger, work func()) {
	guarded := func() {
		defer func() {
			if x := recover(); x != nil {
				logger.Error("the hourly work crashed", "panic", fmt.Sprint(x), "stack", string(debug.Stack()))
			}
		}()
		work()
	}
	for ctx.Err() == nil {
		guarded()
		select {
		case <-ctx.Done():
		case <-time.After(time.Hour):
		}
	}
}

// ytdlpVersion reads the version that the image notes next to yt-dlp.
// Asking the program itself would take seconds on a small computer.
func ytdlpVersion() string {
	path, err := exec.LookPath("yt-dlp")
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil {
		return ""
	}
	version, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "VERSION"))
	return strings.TrimSpace(string(version))
}

func newWorker(gemini *ai.Gemini, st *store.Store, set *settings.Settings, pictures *picture.Folder, videos *video.Folder, logger *slog.Logger) *importer.Worker {
	social.CleanTemp(logger)
	web := fetch.New()
	return importer.New(importer.Worker{
		Store: st, Web: web, Social: social.New(web, logger), AI: gemini, Pictures: pictures, Videos: videos, Logger: logger,
		Language: func() *lang.Pack { return lang.Of(set.Current().Language) },
	})
}
