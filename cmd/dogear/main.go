// Command dogear runs the Dogear web app.
//
// All settings come from environment variables (or the options file named
// by DOGEAR_OPTIONS_FILE); see the README.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	_ "time/tzdata" // time zones work even in a minimal image

	"github.com/TZdybel/dogear/internal/ai"
	"github.com/TZdybel/dogear/internal/config"
	"github.com/TZdybel/dogear/internal/draft"
	"github.com/TZdybel/dogear/internal/fetch"
	"github.com/TZdybel/dogear/internal/i18n"
	"github.com/TZdybel/dogear/internal/importer"
	"github.com/TZdybel/dogear/internal/picture"
	"github.com/TZdybel/dogear/internal/server"
	"github.com/TZdybel/dogear/internal/social"
	"github.com/TZdybel/dogear/internal/store"
	"github.com/TZdybel/dogear/internal/tlsserve"
)

// version is set at build time with -ldflags "-X main.version=…".
var version = "dev"

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	if err := run(logger); err != nil {
		logger.Error("dogear stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv, os.ReadFile)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	logger.Info("dogear starting", append([]any{"version", version}, cfg.LogAttrs()...)...)

	tr, err := i18n.New(cfg.Language)
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return fmt.Errorf("creating data folder: %w", err)
	}
	st, err := store.Open(ctx, filepath.Join(cfg.DataDir, "dogear.db"))
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	pictures, err := picture.Open(filepath.Join(cfg.DataDir, "pictures"))
	if err != nil {
		return err
	}
	defer func() { _ = pictures.Close() }()

	// Links are imported only with a key for the AI.
	var wake func()
	if cfg.GeminiKey != "" {
		worker, err := newWorker(ctx, cfg, st, pictures, logger)
		if err != nil {
			return err
		}
		wake = worker.Wake
		var running sync.WaitGroup
		running.Go(func() { worker.Run(ctx) })
		// Before the database closes, an import that was cut off goes back
		// into the queue.
		defer running.Wait()
		defer stop()
	}

	handler, err := server.New(server.Options{
		Domain:     cfg.Domain,
		HTTPS:      cfg.TLS,
		Store:      st,
		Pictures:   pictures,
		Translator: tr,
		Location:   cfg.Location,
		Logger:     logger,
		Version:    version,
		Wake:       wake,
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
		tlsCfg, err := tlsserve.Config(ctx, tlsserve.Options{
			Domain:          cfg.Domain,
			Email:           cfg.ACMEEmail,
			CloudflareToken: cfg.CloudflareToken.Reveal(),
			DataDir:         cfg.DataDir,
			Logger:          logger,
		})
		if err != nil {
			return fmt.Errorf("setting up HTTPS: %w", err)
		}
		srv.TLSConfig = tlsCfg
	}

	go func() {
		for {
			server.CleanUp(ctx, st, pictures, time.Now(), logger)
			select {
			case <-ctx.Done():
				return
			case <-time.After(24 * time.Hour):
			}
		}
	}()

	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listening on %s: %w", cfg.Listen, err)
	}
	scheme := "http"
	if cfg.TLS {
		scheme = "https"
	}
	logger.Info("dogear listening", "address", cfg.Listen, "url", scheme+"://"+cfg.Domain)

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
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}

func newWorker(ctx context.Context, cfg config.Config, st *store.Store, pictures *picture.Folder, logger *slog.Logger) (*importer.Worker, error) {
	gemini, err := ai.NewGemini(ctx, cfg.GeminiKey.Reveal(), cmp.Or(cfg.GeminiModel, ai.DefaultModel), "")
	if err != nil {
		return nil, err
	}
	words, err := i18n.New(draft.Language)
	if err != nil {
		return nil, err
	}
	web := fetch.New()
	return importer.New(importer.Worker{
		Store: st, Web: web, Social: social.New(web), AI: gemini, Pictures: pictures, Words: words, Logger: logger,
	}), nil
}
