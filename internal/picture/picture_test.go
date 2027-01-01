package picture

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var (
	red   = color.RGBA{255, 0, 0, 255}
	green = color.RGBA{0, 160, 0, 255}
	blue  = color.RGBA{0, 0, 255, 255}
	white = color.RGBA{255, 255, 255, 255}
)

// corners draws a 120 × 80 picture whose four corners have known colours.
func corners() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			c := red // top left
			switch {
			case x >= 60 && y < 40:
				c = green
			case x < 60 && y >= 40:
				c = blue
			case x >= 60:
				c = white
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func asJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withExif adds an EXIF block with an orientation and a fake position.
func withExif(data []byte, order binary.AppendByteOrder, orientation uint16) []byte {
	head := "II*\x00"
	if order == binary.AppendByteOrder(binary.BigEndian) {
		head = "MM\x00*"
	}
	tiff := order.AppendUint32([]byte(head), 8)
	tiff = order.AppendUint16(tiff, 1)
	tiff = order.AppendUint16(tiff, 0x0112)
	tiff = order.AppendUint16(tiff, 3)
	tiff = order.AppendUint32(tiff, 1)
	tiff = order.AppendUint16(tiff, orientation)
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	tiff = append(tiff, "GPS 52.2297N 21.0122E"...)
	body := append([]byte("Exif\x00\x00"), tiff...)
	segment := binary.BigEndian.AppendUint16([]byte{0xff, 0xe1}, uint16(len(body)+2))
	out := append([]byte{}, data[:2]...)
	out = append(append(out, segment...), body...)
	return append(out, data[2:]...)
}

func folder(t *testing.T) (*Folder, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "pictures")
	f, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f, dir
}

func near(a color.Color, b color.RGBA) bool {
	r, g, bl, _ := a.RGBA()
	d := func(x uint32, y uint8) bool { v := int(x>>8) - int(y); return v < 40 && v > -40 }
	return d(r, b.R) && d(g, b.G) && d(bl, b.B)
}

func load(t *testing.T, dir, name string) (image.Image, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img, data
}

// TestRotation stores a picture held in each of the eight ways. The corner
// colours say where the top left, top right, bottom left and bottom right
// of the upright picture must come from.
func TestRotation(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	plain := asJPEG(t, corners())
	want := map[uint16][4]color.RGBA{
		1: {red, green, blue, white}, 2: {green, red, white, blue},
		3: {white, blue, green, red}, 4: {blue, white, red, green},
		5: {red, blue, green, white}, 6: {blue, red, white, green},
		7: {white, green, blue, red}, 8: {green, white, red, blue},
	}
	for o, c := range want {
		for _, order := range []binary.AppendByteOrder{binary.LittleEndian, binary.BigEndian} {
			name, err := f.Save(withExif(plain, order, o))
			if err != nil {
				t.Fatal(err)
			}
			img, data := load(t, dir, name)
			b := img.Bounds()
			if tall := o >= 5; tall != (b.Dy() > b.Dx()) {
				t.Errorf("orientation %d: size %v", o, b)
			}
			r, l := b.Dx()-10, b.Dy()-10
			if !near(img.At(10, 10), c[0]) || !near(img.At(r, 10), c[1]) || !near(img.At(10, l), c[2]) || !near(img.At(r, l), c[3]) {
				t.Errorf("orientation %d is wrong", o)
			}
			if bytes.Contains(data, []byte("GPS")) || bytes.Contains(data, []byte("Exif")) {
				t.Errorf("orientation %d: the photo's own data was kept", o)
			}
		}
	}
}

func TestSizesAndFormats(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	big := image.NewRGBA(image.Rect(0, 0, 4000, 3000))
	var asPNG bytes.Buffer
	if err := png.Encode(&asPNG, big); err != nil { // fully transparent
		t.Fatal(err)
	}
	name, err := f.Save(asPNG.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	large, _ := load(t, dir, name)
	small, _ := load(t, dir, Small(name))
	if large.Bounds().Size() != image.Pt(1600, 1200) || small.Bounds().Size() != image.Pt(693, 520) {
		t.Errorf("sizes %v and %v", large.Bounds(), small.Bounds())
	}
	if !near(large.At(5, 5), white) {
		t.Error("transparent parts should become white")
	}

	// A 1 × 1 WebP.
	webp, _ := base64.StdEncoding.DecodeString("UklGRiIAAABXRUJQVlA4IBYAAAAwAQCdASoBAAEADsD+JaQAA3AAAAAA")
	if _, err := f.Save(webp); err != nil {
		t.Errorf("WebP: %v", err)
	}
}

func asPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// claims changes the size in the header of a PNG.
func claims(data []byte, w, h uint32) []byte {
	binary.BigEndian.PutUint32(data[16:], w)
	binary.BigEndian.PutUint32(data[20:], h)
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func TestRejected(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	good := asJPEG(t, corners())
	huge := append([]byte{}, good...)
	// Claim 60000 × 60000 pixels in the frame header.
	at := bytes.Index(huge, []byte{0xff, 0xc0})
	copy(huge[at+5:], []byte{0xea, 0x60, 0xea, 0x60})
	for name, c := range map[string]struct {
		data []byte
		want error
	}{
		"empty":       {nil, ErrFormat},
		"text":        {[]byte("hello"), ErrFormat},
		"svg":         {[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), ErrFormat},
		"gif":         {[]byte("GIF89a\x01\x00\x01\x00"), ErrFormat},
		"heic":        {[]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), ErrFormat},
		"broken jpeg": {good[:200], ErrFormat},
		"huge jpeg":   {huge, ErrTooLarge},
		// Small files that would need hundreds of megabytes.
		"long line":   {asPNG(t, image.NewGray(image.Rect(0, 0, 30_000, 1))), ErrTooLarge},
		"tall line":   {asPNG(t, image.NewGray(image.Rect(0, 0, 1, 30_000))), ErrTooLarge},
		"deep colour": {claims(asPNG(t, image.NewNRGBA64(image.Rect(0, 0, 1, 1))), 6000, 5000), ErrTooLarge},
	} {
		if _, err := f.Save(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Errorf("rejected files were stored: %v", files)
	}
}

func TestServeAndSweep(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "dogear.db"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	name, err := f.Save(asJPEG(t, corners()))
	if err != nil {
		t.Fatal(err)
	}
	get := func(name string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/", nil)
		r.SetPathValue("name", name)
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		return w
	}
	for _, n := range []string{name, Small(name)} {
		if w := get(n); w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/jpeg" {
			t.Errorf("%s: %d %s", n, w.Code, w.Header().Get("Content-Type"))
		}
	}
	for _, bad := range []string{"", ".", "..", "../dogear.db", "..%2fdogear.db", "x.jpg", name + ".tmp", "-small.jpg", "/etc/passwd"} {
		if w := get(bad); w.Code != http.StatusNotFound {
			t.Errorf("%q: %d", bad, w.Code)
		}
		if f.Exists(bad) {
			t.Errorf("%q should not exist", bad)
		}
	}
	other, err := f.Save(asJPEG(t, corners()))
	if err != nil {
		t.Fatal(err)
	}
	if n, err := f.Sweep([]string{name}, time.Now().Add(-time.Hour)); n != 0 || err != nil {
		t.Errorf("new pictures must stay: %d %v", n, err)
	}
	if n, err := f.Sweep([]string{name}, time.Now().Add(time.Hour)); n != 2 || err != nil {
		t.Errorf("sweep: %d %v", n, err)
	}
	if !f.Exists(name) || f.Exists(other) {
		t.Error("the wrong picture was deleted")
	}
}

// TestPlacing cuts squares out of a picture whose corners have known colours.
func TestPlacing(t *testing.T) {
	t.Parallel()
	f, dir := folder(t)
	name, err := f.Save(asJPEG(t, corners())) // 120 × 80
	if err != nil {
		t.Fatal(err)
	}
	id := name[:32]
	for crop, want := range map[string]color.RGBA{
		"-167-250-500": red, "-833-250-500": green, "-167-750-500": blue, "-833-750-500": white,
		"-0-0-250": red, "-1000-1000-250": white, // pushed back inside the photo
	} {
		placed := id + crop + ".jpg"
		if f.Exists(placed) {
			t.Errorf("%s exists too early", crop)
		}
		if err := f.Prepare(placed); err != nil {
			t.Fatalf("%s: %v", crop, err)
		}
		img, _ := load(t, dir, Small(placed))
		b := img.Bounds()
		if b.Dx() != b.Dy() || !near(img.At(b.Dx()/2, b.Dy()/2), want) || !f.Exists(placed) || Large(placed) != name {
			t.Errorf("%s: %v, middle %v", crop, b, img.At(b.Dx()/2, b.Dy()/2))
		}
	}
	for _, bad := range []string{id + "-1-1-249.jpg", id + "-1001-1-500.jpg", id + "-1-1-1001.jpg", id + "-1-1.jpg",
		id + "--1-1-500.jpg", "0" + id[1:] + "x.jpg", "../" + name, strings.Repeat("0", 32) + ".jpg", ""} {
		if err := f.Prepare(bad); !errors.Is(err, ErrMissing) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	placed := id + "-167-250-500.jpg"
	if x, y := Middle(placed); x != 16.7 || y != 25 {
		t.Errorf("middle %v %v", x, y)
	}
	// Only the photo and the square in use stay.
	if _, err := f.Sweep([]string{placed}, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 2 || !f.Exists(placed) {
		t.Errorf("left after the clean-up: %v", files)
	}
}

func FuzzOrientation(f *testing.F) {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, corners(), nil)
	f.Add(withExif(b.Bytes(), binary.LittleEndian, 6))
	f.Add(withExif(b.Bytes(), binary.BigEndian, 3))
	f.Fuzz(func(t *testing.T, data []byte) {
		if o := orientation(data); o < 1 || o > 8 {
			t.Errorf("orientation %d", o)
		}
	})
}
