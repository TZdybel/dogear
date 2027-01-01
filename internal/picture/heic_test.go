package picture

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gen2brain/h265/heic"
)

// TestMain is also the second Dogear that reads HEIC pictures: here the running
// program is the test.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == ReaderCommand {
		os.Exit(RunReader(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// sample reads a file that macOS wrote from the picture of corners.
func sample(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestHEIC(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	for name, c := range map[string]struct {
		size    image.Point
		corners [4]color.RGBA
	}{
		"plain.heic":    {image.Pt(120, 80), [4]color.RGBA{red, green, blue, white}},
		"deep.heic":     {image.Pt(120, 80), [4]color.RGBA{red, green, blue, white}},    // 10 bits a colour
		"tiles.heic":    {image.Pt(1500, 1000), [4]color.RGBA{red, green, blue, white}}, // in squares, as iPhones write it
		"turned.heic":   {image.Pt(80, 120), [4]color.RGBA{blue, red, white, green}},    // its EXIF data says so too
		"mirrored.heic": {image.Pt(80, 120), [4]color.RGBA{red, blue, green, white}},
	} {
		stored, err := f.Save(sample(t, name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		img, _ := load(t, dir, stored)
		size := img.Bounds().Size()
		r, l := size.X-10, size.Y-10
		if size != c.size || !near(img.At(10, 10), c.corners[0]) || !near(img.At(r, 10), c.corners[1]) ||
			!near(img.At(10, l), c.corners[2]) || !near(img.At(r, l), c.corners[3]) {
			t.Errorf("%s: wrong picture, size %v", name, size)
		}
	}
}

// TestPageStaysLarger: small print has to be readable.
func TestPageStaysLarger(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	data := asJPEG(t, image.NewRGBA(image.Rect(0, 0, 2600, 1300)))
	name, err := f.SavePage(data)
	if err != nil {
		t.Fatal(err)
	}
	large, _ := load(t, dir, name)
	small, _ := load(t, dir, Small(name))
	if large.Bounds().Dx() != pageSide || small.Bounds().Dy() != smallSide || !f.Exists(name) {
		t.Errorf("sizes %v and %v", large.Bounds(), small.Bounds())
	}
}

func TestHEICRejected(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	good := sample(t, "plain.heic")
	// The size that the file claims is in the box "ispe".
	sized := func(w, h uint32) []byte {
		data := bytes.Clone(good)
		at := bytes.Index(data, []byte("ispe")) + 8
		binary.BigEndian.PutUint32(data[at:], w)
		binary.BigEndian.PutUint32(data[at+4:], h)
		return data
	}
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"cut off":     {good[:len(good)-60], ErrFormat},
		"only a name": {good[:40], ErrFormat},
		"avif":        {sample(t, "plain.avif"), ErrFormat},
		"too large":   {sized(6000, 5000), ErrTooLarge},
		"too long":    {sized(30_000, 1), ErrTooLarge},
	} {
		if _, err := f.Save(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("rejected files were stored: %v", files)
	}
}

// TestReader runs the second Dogear's part in this process.
func TestReader(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args []string
		in   string
		want int
	}{
		"good":          {[]string{"60"}, string(sample(t, "plain.heic")), 0},
		"not a picture": {[]string{"60"}, "hello", exitFormat},
		"no size":       {nil, "", exitFailed},
		"bad size":      {[]string{"x"}, "", exitFailed},
	} {
		var out, said bytes.Buffer
		if got := RunReader(c.args, strings.NewReader(c.in), &out, &said); got != c.want {
			t.Errorf("%s: exit code %d, want %d (%s)", name, got, c.want, &said)
		}
		if c.want != 0 {
			continue
		}
		if img, err := unpack(out.Bytes(), 60); err != nil || img.Bounds().Size() != image.Pt(60, 40) {
			t.Errorf("%s: %v", name, err)
		}
		for _, bad := range [][]byte{nil, out.Bytes()[:100], append(make([]byte, 8), out.Bytes()...)} {
			if _, err := unpack(bad, 60); !errors.Is(err, ErrFormat) {
				t.Errorf("%d bytes that are no picture: %v", len(bad), err)
			}
		}
		if _, err := unpack(out.Bytes(), 59); !errors.Is(err, ErrFormat) {
			t.Errorf("larger than asked for: %v", err)
		}
	}
}

func FuzzHEIC(f *testing.F) {
	for _, name := range []string{"plain.heic", "deep.heic", "turned.heic"} {
		f.Add(sample(f, name))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		// A large picture takes long, and finds nothing that a small one doesn't.
		c, err := heic.DecodeConfig(bytes.NewReader(data))
		if err != nil || c.Width > 500 || c.Height > 500 {
			return
		}
		img, err := decodeHEIC(bytes.NewReader(data), 100)
		if err == nil && (img.Bounds().Empty() || max(img.Bounds().Dx(), img.Bounds().Dy()) > 100) {
			t.Errorf("size %v", img.Bounds())
		}
	})
}
