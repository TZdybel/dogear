// Package tlsserve gets and renews a trusted certificate with CertMagic,
// proving control of the domain through a TXT record written in Cloudflare
// (ACME DNS-01). The server never has to be reachable from the internet.
package tlsserve

import (
	"context"
	"crypto/tls"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/caddyserver/certmagic"
	"github.com/libdns/cloudflare"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Options configures certificate management.
type Options struct {
	Domain          string
	Email           string
	CloudflareToken string
	DataDir         string
	// CA is the ACME directory URL; empty means Let's Encrypt production.
	CA     string
	Logger *slog.Logger
}

// Config starts managing the certificate in the background and returns a
// tls.Config that serves it. If getting the certificate fails, CertMagic
// logs the error and keeps retrying with back-off; the app keeps running.
func Config(ctx context.Context, opts Options) (*tls.Config, error) {
	zl := zapLogger()
	ca := opts.CA
	if ca == "" {
		ca = certmagic.LetsEncryptProductionCA
	}

	var cfg *certmagic.Config
	cache := certmagic.NewCache(certmagic.CacheOptions{
		GetConfigForCert: func(certmagic.Certificate) (*certmagic.Config, error) { return cfg, nil },
		Logger:           zl,
	})
	cfg = certmagic.New(cache, certmagic.Config{
		Storage: &certmagic.FileStorage{Path: filepath.Join(opts.DataDir, "certmagic")},
		Logger:  zl,
		OnEvent: func(_ context.Context, event string, data map[string]any) error {
			switch event {
			case "cert_obtained":
				opts.Logger.Info("certificate obtained", "domain", opts.Domain)
			case "cert_failed":
				opts.Logger.Error("getting the certificate failed; retrying later. Check the Cloudflare token and the domain", "domain", opts.Domain)
			}
			return nil
		},
	})
	issuer := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
		CA:                      ca,
		Email:                   opts.Email,
		Agreed:                  true,
		DisableHTTPChallenge:    true,
		DisableTLSALPNChallenge: true,
		DNS01Solver: &certmagic.DNS01Solver{
			DNSManager: certmagic.DNSManager{
				DNSProvider: &cloudflare.Provider{APIToken: opts.CloudflareToken},
				Logger:      zl,
			},
		},
		Logger: zl,
	})
	cfg.Issuers = []certmagic.Issuer{issuer}

	if err := cfg.ManageAsync(ctx, []string{opts.Domain}); err != nil {
		return nil, err
	}
	tlsCfg := cfg.TLSConfig()
	tlsCfg.NextProtos = append([]string{"h2", "http/1.1"}, tlsCfg.NextProtos...)
	tlsCfg.MinVersion = tls.VersionTLS12
	return tlsCfg, nil
}

// zapLogger returns CertMagic's logger: readable console lines on stderr,
// Info and above.
func zapLogger() *zap.Logger {
	enc := zap.NewProductionEncoderConfig()
	enc.EncodeTime = zapcore.ISO8601TimeEncoder
	enc.EncodeLevel = zapcore.CapitalLevelEncoder
	core := zapcore.NewCore(zapcore.NewConsoleEncoder(enc), zapcore.Lock(os.Stderr), zap.InfoLevel)
	return zap.New(core).Named("certmagic")
}
