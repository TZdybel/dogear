// Package video keeps videos for as long as an import needs them. The files
// come from strangers: their names and types are never trusted, and nothing
// here looks further into them than the first bytes.
package video

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"
)

const (
	// Limit is the largest video, uploaded or downloaded.
	Limit = 200 << 20
	// reserve is the space that stays free for everything else on the disk.
	reserve = 500 << 20
)

var (
	// ErrTooLarge means that a video is larger than Limit.
	ErrTooLarge = errors.New("video too large")
	// ErrFormat means that a file is not a video the AI can watch.
	ErrFormat = errors.New("not a video in a known format")
	// ErrNoSpace means that the disk is too full.
	ErrNoSpace = errors.New("not enough free disk space")
)

// Folder is the folder with the videos.
type Folder struct {
	dir  string
	root *os.Root
	free func(dir string) (uint64, error)
}

// Open opens the folder and creates it if needed.
func Open(dir string) (*Folder, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating videos folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening videos folder: %w", err)
	}
	return &Folder{dir: dir, root: root, free: free}, nil
}

// Close closes the folder.
func (f *Folder) Close() error { return f.root.Close() }

func free(dir string) (uint64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return uint64(s.Bavail) * uint64(s.Bsize), nil //nolint:gosec,unconvert // the types differ between systems
}

// Room returns ErrNoSpace if the disk has no room for size more bytes.
func (f *Folder) Room(size int64) error {
	left, err := f.free(f.dir)
	if err != nil {
		return fmt.Errorf("checking free disk space: %w", err)
	}
	if left < uint64(max(size, 0))+reserve {
		return ErrNoSpace
	}
	return nil
}

// Names are ours. The ending tells the type.
var (
	names = regexp.MustCompile(`^[0-9a-f]{32}\.(mp4|mov|webm|3gp)$`)
	types = map[string]string{".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".3gp": "video/3gpp"}
)

// Type is the MIME type of a stored video.
func Type(name string) string { return types[filepath.Ext(name)] }

// kind finds out from the first bytes of a file which ending it gets, or "".
func kind(head []byte) string {
	if bytes.HasPrefix(head, []byte{0x1A, 0x45, 0xDF, 0xA3}) {
		// WebM and Matroska begin alike. Only WebM is known to the AI.
		if bytes.Contains(head[:min(len(head), 64)], []byte("webm")) {
			return ".webm"
		}
		return ""
	}
	if len(head) < 12 || string(head[4:8]) != "ftyp" {
		return ""
	}
	brand := string(head[8:12])
	switch {
	case brand == "qt  ":
		return ".mov"
	case brand[:3] == "3gp", brand[:3] == "3g2":
		return ".3gp"
	case slices.Contains([]string{"heic", "heix", "hevc", "hevx", "heim", "heis", "mif1", "msf1", "avif", "avis", "M4A ", "M4B ", "crx "}, brand):
		return "" // pictures and music in the same container
	}
	return ".mp4"
}

// Save stores what r delivers and returns its name. A video that doesn't
// arrive whole leaves nothing behind.
func (f *Folder) Save(r io.Reader) (name string, err error) {
	if err := f.Room(0); err != nil {
		return "", err
	}
	head := make([]byte, 64)
	n, err := io.ReadFull(r, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", err
	}
	head = head[:n]
	ending := kind(head)
	if ending == "" {
		return "", ErrFormat
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails
	name = hex.EncodeToString(id)
	part := name + ".part"
	name += ending

	file, err := f.root.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", full(err)
	}
	defer func() {
		_ = file.Close()
		if err != nil {
			_ = f.root.Remove(part)
			name, err = "", full(err)
		}
	}()
	size, err := io.Copy(file, io.LimitReader(io.MultiReader(bytes.NewReader(head), r), Limit+1))
	if err != nil {
		return name, err
	}
	if size > Limit {
		return name, ErrTooLarge
	}
	if err = file.Sync(); err != nil {
		return name, err
	}
	err = f.root.Rename(part, name)
	return name, err
}

// Temp stores what r delivers in a file without a name. It is gone as soon as
// it is closed, also if the app is cut off. More than limit bytes are
// ErrTooLarge.
func (f *Folder) Temp(r io.Reader, limit int64) (file *os.File, size int64, err error) {
	id := make([]byte, 16)
	_, _ = rand.Read(id) // never fails
	name := hex.EncodeToString(id) + ".part"
	if file, err = f.root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600); err != nil {
		return nil, 0, full(err)
	}
	if err = f.root.Remove(name); err == nil {
		size, err = io.Copy(file, io.LimitReader(r, limit+1))
	}
	if err == nil && size > limit {
		err = ErrTooLarge
	}
	if err != nil {
		_ = file.Close()
		return nil, 0, full(err)
	}
	return file, size, nil
}

func full(err error) error {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		return ErrNoSpace
	}
	return err
}

// Has reports whether there is such a video.
func (f *Folder) Has(name string) bool {
	if !names.MatchString(name) {
		return false
	}
	info, err := f.root.Lstat(name)
	return err == nil && info.Mode().IsRegular()
}

// Read opens a video.
func (f *Folder) Read(name string) (io.ReadCloser, int64, error) {
	if !f.Has(name) {
		return nil, 0, os.ErrNotExist
	}
	file, err := f.root.Open(name)
	if err != nil {
		return nil, 0, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, 0, err
	}
	return file, info.Size(), nil
}

// Remove deletes a video. One that is gone already is no error.
func (f *Folder) Remove(name string) error {
	if !names.MatchString(name) {
		return nil
	}
	if err := f.root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Sweep deletes everything that is not used and was last written before the
// given time. It returns the names of the videos it deleted.
func (f *Folder) Sweep(used []string, before time.Time) ([]string, error) {
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return nil, err
	}
	var gone []string
	var failed error
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || slices.Contains(used, e.Name()) || info.ModTime().After(before) {
			continue
		}
		if err := f.root.RemoveAll(e.Name()); err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		gone = append(gone, e.Name())
	}
	return gone, failed
}
