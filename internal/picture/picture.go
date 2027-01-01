// Package picture turns uploaded photos into safe cover pictures and keeps
// them in one folder.
//
// An upload is never stored as it came: it is decoded, turned upright,
// shrunk and written again as a new JPEG. That drops everything else the
// file may hold, such as the place where the photo was taken.
package picture

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

// Limits for what a picture takes in memory. A file of a few kilobytes can hold
// a picture of any size.
const (
	// MaxPixels allows 50-megapixel phone photos.
	MaxPixels = 50_500_000
	// maxSide allows panoramas. Rows of any length would need much more memory
	// than their pixels.
	maxSide = 20_000
)

const (
	largeSide = 1600 // longest side of the picture on the recipe page
	pageSide  = 2400 // longest side of a photo of a recipe's text
	smallSide = 520  // shortest side of the picture in the cookbook
	bigUpload = 2 << 20
)

var (
	// ErrFormat means that the file is not a readable JPEG, PNG, WebP or HEIC.
	ErrFormat = errors.New("not a JPEG, PNG, WebP or HEIC picture")
	// ErrMissing means that there is no such picture.
	ErrMissing = errors.New("no such picture")
	// ErrTooLarge means that the picture has too many pixels.
	ErrTooLarge = errors.New("picture too large")
)

// A name is "<id>.jpg", or "<id>-<x>-<y>-<size>.jpg" once someone has placed
// the photo on its plate: the middle of the square to show, in thousandths
// of the width and height, and its side in thousandths of the shorter side.
var validName = regexp.MustCompile(`^([0-9a-f]{32})(?:-(\d{1,4})-(\d{1,4})-(\d{1,4}))?\.jpg$`)

// smallestCrop limits how far a photo can be enlarged.
const smallestCrop = 250

// Folder keeps the pictures. Each has a name such as "3f…a1.jpg" and a
// small version next to it.
type Folder struct {
	root *os.Root // no file outside the folder can be reached
	busy sync.Mutex
}

// Open opens the folder and creates it if needed.
func Open(dir string) (*Folder, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("creating pictures folder: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("opening pictures folder: %w", err)
	}
	return &Folder{root: root}, nil
}

// Close releases the folder.
func (f *Folder) Close() error { return f.root.Close() }

type crop struct{ x, y, size int }

// parse splits a name. ok is false for anything that is not a valid name.
func parse(name string) (id string, c *crop, ok bool) {
	m := validName.FindStringSubmatch(name)
	if m == nil {
		return "", nil, false
	}
	if m[2] == "" {
		return m[1], nil, true
	}
	var n [3]int
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+2]) // at most four digits
	}
	if n[0] > 1000 || n[1] > 1000 || n[2] > 1000 || n[2] < smallestCrop {
		return "", nil, false
	}
	return m[1], &crop{n[0], n[1], n[2]}, true
}

// Large returns the file with the whole photo.
func Large(name string) string {
	id, _, _ := parse(name)
	return id + ".jpg"
}

// Small returns the file for the cookbook: the chosen square, or the whole
// photo if nobody has placed it.
func Small(name string) string {
	id, c, _ := parse(name)
	if c != nil {
		return name
	}
	return id + "-small.jpg"
}

// Middle returns the middle of the chosen square, in percent of the width
// and height.
func Middle(name string) (x, y float64) {
	if _, c, _ := parse(name); c != nil {
		return float64(c.x) / 10, float64(c.y) / 10
	}
	return 50, 50
}

// Square returns the side of the chosen square in percent of the photo's
// shorter side, or 0 if nobody has placed the photo.
func Square(name string) float64 {
	if _, c, _ := parse(name); c != nil {
		return float64(c.size) / 10
	}
	return 0
}

// Place returns the name of a photo with another square, given as Middle and
// Square return it. It is "" if that is not possible.
func Place(name string, x, y, size float64) string {
	id, _, ok := parse(name)
	if !ok {
		return ""
	}
	if size == 0 {
		return id + ".jpg"
	}
	name = fmt.Sprintf("%s-%.0f-%.0f-%.0f.jpg", id, 10*x, 10*y, 10*size)
	if _, _, ok := parse(name); !ok {
		return ""
	}
	return name
}

// Prepare checks that a picture can be used under this name, and cuts out
// the chosen square if that has not been done yet.
func (f *Folder) Prepare(name string) error {
	_, c, ok := parse(name)
	if !ok || !f.has(Large(name)) {
		return ErrMissing
	}
	if c == nil || f.has(name) {
		return nil
	}
	file, err := f.root.Open(Large(name))
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	img, err := jpeg.Decode(file)
	if err != nil {
		return fmt.Errorf("reading picture: %w", err)
	}
	size := img.Bounds().Size()
	side := max(1, min(size.X, size.Y)*c.size/1000)
	left := min(max(size.X*c.x/1000-side/2, 0), size.X-side)
	top := min(max(size.Y*c.y/1000-side/2, 0), size.Y-side)
	part, ok := img.(interface {
		SubImage(r image.Rectangle) image.Image
	})
	if !ok {
		return errors.New("picture cannot be cut")
	}
	square := part.SubImage(image.Rect(left, top, left+side, top+side).Add(img.Bounds().Min))
	return f.write(name, shrink(square, float64(smallSide)/float64(side)))
}

// Save stores an uploaded file as a new picture and returns its name.
func (f *Folder) Save(data []byte) (string, error) { return f.save(data, largeSide) }

// SavePage is Save for a photo of a recipe's text, which stays larger so that
// small print can still be read.
func (f *Folder) SavePage(data []byte) (string, error) { return f.save(data, pageSide) }

func (f *Folder) save(data []byte, side int) (string, error) {
	f.busy.Lock() // one at a time: a large photo takes a lot of memory
	defer f.busy.Unlock()

	large, err := open(data, side)
	if err != nil {
		return "", err
	}
	size := large.Bounds().Size()
	small := shrink(large, float64(smallSide)/float64(min(size.X, size.Y)))

	if len(data) > bigUpload {
		// Give the memory back at once: Dogear may share a small computer.
		defer debug.FreeOSMemory()
	}

	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", err
	}
	name := hex.EncodeToString(id[:]) + ".jpg"
	if err := errors.Join(f.write(Small(name), small), f.write(name, large)); err != nil {
		return "", fmt.Errorf("storing picture: %w", err)
	}
	return name, nil
}

// open reads a picture, upright and with its longest side at most side. The
// full-size picture can be freed when it returns.
func open(data []byte, side int) (*image.RGBA, error) {
	if isHEIC(data) {
		return readHEIC(data, side)
	}
	img, err := decode(data)
	if err != nil {
		return nil, err
	}
	turn := 1
	if http.DetectContentType(data) == "image/jpeg" {
		turn = orientation(data)
	}
	size := img.Bounds().Size()
	return upright(shrink(img, float64(side)/float64(max(size.X, size.Y))), turn), nil
}

// decode reads the picture. The format is taken from the content, never
// from the file name or what the browser claims.
func decode(data []byte) (image.Image, error) {
	var config func(io.Reader) (image.Config, error)
	var read func(io.Reader) (image.Image, error)
	switch http.DetectContentType(data) {
	case "image/jpeg":
		config, read = jpeg.DecodeConfig, jpeg.Decode
	case "image/png":
		config, read = png.DecodeConfig, png.Decode
	case "image/webp":
		config, read = webp.DecodeConfig, webp.Decode
	default:
		return nil, ErrFormat
	}
	c, err := config(bytes.NewReader(data))
	if err != nil || c.Width < 1 || c.Height < 1 {
		return nil, ErrFormat
	}
	pixels := int64(c.Width) * int64(c.Height)
	if c.ColorModel == color.NRGBA64Model || c.ColorModel == color.RGBA64Model {
		pixels *= 2 // twice the memory of others
	}
	if max(c.Width, c.Height) > maxSide || pixels > MaxPixels {
		return nil, ErrTooLarge
	}
	img, err := read(bytes.NewReader(data))
	if err != nil || img.Bounds().Empty() {
		return nil, ErrFormat
	}
	return img, nil
}

// shrink returns a copy scaled by factor, or of the same size if factor is
// above 1. Transparent parts become white.
//
// It works in two passes to need little memory even for a 50-megapixel
// photo: blocks of whole pixels are averaged first, strip by strip, and
// only the rest (less than a factor of two) is interpolated.
func shrink(img image.Image, factor float64) *image.RGBA {
	factor = min(factor, 1)
	b := img.Bounds()
	w, h := max(1, int(float64(b.Dx())*factor+0.5)), max(1, int(float64(b.Dy())*factor+0.5))
	half := average(img, max(1, min(b.Dx()/w, b.Dy()/h)))
	if half.Bounds().Dx() == w && half.Bounds().Dy() == h {
		return half
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.ApproxBiLinear.Scale(out, out.Bounds(), half, half.Bounds(), draw.Src, nil)
	return out
}

// average makes one pixel of every block of n × n pixels, on white.
func average(img image.Image, n int) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx()/n, b.Dy()/n))
	strip := image.NewRGBA(image.Rect(0, 0, b.Dx(), n))
	size := uint32(n * n) //nolint:gosec // n is at most the side of a picture
	for y := range out.Rect.Dy() {
		draw.Draw(strip, strip.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(strip, strip.Bounds(), img, image.Pt(b.Min.X, b.Min.Y+y*n), draw.Over)
		line := out.Pix[y*out.Stride:]
		for x := range out.Rect.Dx() {
			var sum [4]uint32
			for dy := range n {
				row := strip.Pix[dy*strip.Stride+x*n*4:][:n*4]
				for i, v := range row {
					sum[i&3] += uint32(v)
				}
			}
			for c := range sum {
				line[x*4+c] = uint8((sum[c] + size/2) / size) //nolint:gosec // an average of bytes
			}
		}
	}
	return out
}

func (f *Folder) write(name string, img image.Image) error {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
		return err
	}
	// Written under another name first, so that a half-written file is
	// never served.
	temp := name + ".tmp"
	if err := f.root.WriteFile(temp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return f.root.Rename(temp, name)
}

// Exists reports whether a picture with this name is stored.
func (f *Folder) Exists(name string) bool {
	_, _, ok := parse(name)
	return ok && f.has(Large(name)) && f.has(Small(name))
}

// Read opens the whole photo of a picture.
func (f *Folder) Read(name string) (io.ReadCloser, error) {
	if _, _, ok := parse(name); !ok {
		return nil, os.ErrNotExist
	}
	return f.root.Open(Large(name))
}

func (f *Folder) has(file string) bool {
	_, err := f.root.Stat(file)
	return err == nil
}

// ServeHTTP sends the picture named by the path value "name".
func (f *Folder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, _, ok := parse(strings.Replace(name, "-small.jpg", ".jpg", 1)); !ok {
		http.NotFound(w, r)
		return
	}
	file, err := f.root.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	// A picture never changes: a new one gets a new name.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

// Sweep deletes pictures that no recipe uses and that are older than the
// given time. Newer ones may belong to a form that is still open.
func (f *Folder) Sweep(used []string, before time.Time) (int, error) {
	keep := make(map[string]bool, 2*len(used))
	for _, name := range used {
		keep[Large(name)], keep[Small(name)] = true, true
	}
	dir, err := f.root.Open(".")
	if err != nil {
		return 0, err
	}
	defer func() { _ = dir.Close() }()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() || keep[e.Name()] || !info.ModTime().Before(before) {
			continue
		}
		if err := f.root.Remove(e.Name()); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
