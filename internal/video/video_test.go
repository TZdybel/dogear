package video

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t *testing.T) *Folder {
	t.Helper()
	f, err := Open(filepath.Join(t.TempDir(), "videos"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	f.free = func(string) (uint64, error) { return 1 << 40, nil }
	return f
}

func files(t *testing.T, f *Folder) []string {
	t.Helper()
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func mp4(rest string) io.Reader { return strings.NewReader("\x00\x00\x00\x18ftypisom" + rest) }

func TestTypeByContent(t *testing.T) {
	for head, want := range map[string]string{
		"\x00\x00\x00\x18ftypisom": "video/mp4", "\x00\x00\x00\x18ftypmp42": "video/mp4", "\x00\x00\x00\x14ftypqt  ": "video/quicktime",
		"\x00\x00\x00\x18ftyp3gp5": "video/3gpp", "\x1aE\xdf\xa3\x9fB\x86\x81\x01B\xf7\x81\x01B\x82\x84webm": "video/webm",
		"\x1aE\xdf\xa3\x9fB\x86\x81\x01B\x82\x88matroska": "", "\x00\x00\x00\x18ftypheic": "", "\x00\x00\x00\x18ftypM4A ": "",
		"\xff\xd8\xff\xe0 a photo": "", "<html>video.mp4": "", "#!/bin/sh\n": "", "": "", "\x00\x00\x00\x18ft": "",
	} {
		f := open(t)
		name, err := f.Save(strings.NewReader(head))
		if want == "" {
			if !errors.Is(err, ErrFormat) || len(files(t, f)) != 0 {
				t.Errorf("%q: %v, files %v", head, err, files(t, f))
			}
			continue
		}
		if err != nil || Type(name) != want {
			t.Errorf("%q: %s %v, want %s", head, name, err, want)
		}
	}
}

// broken delivers a few bytes and then fails, like a phone that leaves the
// Wi-Fi.
type broken struct{ first io.Reader }

func (b broken) Read(p []byte) (int, error) {
	if n, err := b.first.Read(p); err == nil {
		return n, nil
	}
	return 0, errors.New("connection lost")
}

func TestSave(t *testing.T) {
	f := open(t)
	name, err := f.Save(mp4("hello"))
	if err != nil || !f.Has(name) {
		t.Fatalf("%s %v", name, err)
	}
	r, size, err := f.Read(name)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(r)
	_ = r.Close()
	if int64(len(data)) != size || !bytes.HasSuffix(data, []byte("ftypisomhello")) {
		t.Errorf("read back %q", data)
	}
	if _, err := f.Save(broken{mp4(strings.Repeat("x", 100))}); err == nil || len(files(t, f)) != 1 {
		t.Errorf("cut off: %v, files %v", err, files(t, f))
	}
	if _, err := f.Save(io.MultiReader(mp4(""), io.LimitReader(zeros{}, Limit))); !errors.Is(err, ErrTooLarge) || len(files(t, f)) != 1 {
		t.Errorf("too large: %v, files %v", err, files(t, f))
	}
	f.free = func(string) (uint64, error) { return reserve - 1, nil }
	if _, err := f.Save(mp4("")); !errors.Is(err, ErrNoSpace) {
		t.Errorf("full disk: %v", err)
	}
	if err := f.Remove(name); err != nil || f.Has(name) {
		t.Errorf("remove: %v", err)
	}
	if err := f.Remove(name); err != nil {
		t.Errorf("remove twice: %v", err)
	}
	for _, bad := range []string{"", "../dogear.db", "a.mp4", strings.Repeat("a", 32) + ".part", "/etc/passwd"} {
		if f.Has(bad) {
			t.Errorf("has %q", bad)
		}
		if _, _, err := f.Read(bad); err == nil {
			t.Errorf("read %q", bad)
		}
	}
	if left, err := free(f.dir); err != nil || left == 0 {
		t.Errorf("free space: %d %v", left, err)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { return len(p), nil }

func TestSweep(t *testing.T) {
	f := open(t)
	keep, _ := f.Save(mp4(""))
	drop, _ := f.Save(mp4(""))
	for _, name := range []string{"0123.part", "strange"} {
		if err := os.WriteFile(filepath.Join(f.dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if gone, err := f.Sweep([]string{keep}, time.Now().Add(-time.Hour)); len(gone) != 0 || err != nil {
		t.Errorf("deleted new files: %v %v", gone, err)
	}
	gone, err := f.Sweep([]string{keep}, time.Now().Add(time.Second))
	if err != nil || len(gone) != 3 || f.Has(drop) || !f.Has(keep) || len(files(t, f)) != 1 {
		t.Errorf("gone %v, left %v, %v", gone, files(t, f), err)
	}
}

func TestTemp(t *testing.T) {
	dir := t.TempDir()
	f, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	file, size, err := f.Temp(strings.NewReader("12345"), 5)
	if err != nil || size != 5 {
		t.Fatal(size, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("the file has a name: %v", left)
	}
	var b [3]byte
	if _, err := file.ReadAt(b[:], 1); err != nil || string(b[:]) != "234" {
		t.Errorf("%q %v", b, err)
	}
	_ = file.Close()
	if _, _, err := f.Temp(strings.NewReader("123456"), 5); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
}
