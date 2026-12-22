package tlsserve

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"
)

// checkEvery is how often the certificate files are looked at, at most.
const checkEvery = time.Minute

// FileOptions names the user's own certificate.
type FileOptions struct {
	Domain   string
	CertFile string // the full chain
	KeyFile  string
	// Check may refuse the key file before it is read, or is nil.
	Check  func(keyFile string) error
	Logger *slog.Logger
}

// Files returns a tls.Config that serves the certificate from two files and
// loads them again after they change, so that a renewal needs no restart.
func Files(opts FileOptions) (*tls.Config, error) {
	f, err := openFiles(opts)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		GetCertificate: f.certificate,
		NextProtos:     []string{"h2", "http/1.1"},
		MinVersion:     tls.VersionTLS12,
	}, nil
}

type files struct {
	FileOptions
	now func() time.Time

	mu      sync.Mutex
	cert    *tls.Certificate
	loaded  [2]version // of the files that cert was read from
	checked time.Time
	said    string // the last warning, so that it isn't repeated every minute
}

// version tells whether a file is still the same one.
type version struct {
	changed time.Time
	size    int64
}

func openFiles(opts FileOptions) (*files, error) {
	f := &files{FileOptions: opts, now: time.Now}
	if err := f.load(); err != nil {
		return nil, err
	}
	f.report(nil)
	f.checked = f.now()
	return f, nil
}

// certificate is asked at the start of every connection.
func (f *files) certificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if now := f.now(); now.Sub(f.checked) >= checkEvery {
		f.checked = now
		// A renewal may write one file after the other. Until both fit
		// together, the old pair stays.
		f.report(f.load())
	}
	return f.cert, nil
}

// load reads both files, unless they are the ones that are in use.
func (f *files) load() error {
	var found [2]version
	for i, name := range []string{f.CertFile, f.KeyFile} {
		info, err := os.Stat(name)
		if err != nil {
			return err
		}
		found[i] = version{info.ModTime(), info.Size()}
	}
	if f.cert != nil && found == f.loaded {
		return nil
	}
	if f.Check != nil {
		if err := f.Check(f.KeyFile); err != nil {
			return err
		}
	}
	cert, err := tls.LoadX509KeyPair(f.CertFile, f.KeyFile)
	if err != nil {
		return fmt.Errorf("reading the certificate %s with the key %s: %w", f.CertFile, f.KeyFile, err)
	}
	f.cert, f.loaded = &cert, found
	f.Logger.Info("certificate loaded", "file", f.CertFile, "valid_until", cert.Leaf.NotAfter)
	return nil
}

// report warns about what is wrong: with loading the files, or with the
// certificate in use, which is served all the same.
func (f *files) report(loading error) {
	leaf, problem := f.cert.Leaf, ""
	if loading != nil {
		problem = "the certificate files have changed but can't be used, so the old certificate stays: " + loading.Error()
	} else if err := leaf.VerifyHostname(f.Domain); err != nil {
		problem = "the certificate is not for Dogear's domain, so browsers will refuse it: " + err.Error()
	} else if f.now().After(leaf.NotAfter) {
		problem = "the certificate expired on " + leaf.NotAfter.Format(time.DateOnly) + ", so browsers will refuse it"
	}
	if problem != "" && problem != f.said {
		f.Logger.Warn(problem, "file", f.CertFile)
	}
	f.said = problem
}
