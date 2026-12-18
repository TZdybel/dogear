// Command icons draws Dogear's app icons: a page with a folded corner
// (a dog-ear) on a warm background. Run from the repository root:
//
//	go run ./tools/icons
//
// It writes PNG files to web/static/icons and dogear/icon.png. The output is committed, so
// this only needs to run again when the design changes.
package main

import (
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
)

type point struct{ x, y float64 }

var (
	background = color.RGBA{0xb8, 0x5c, 0x38, 0xff} // terracotta
	page       = color.RGBA{0xfb, 0xf4, 0xe4, 0xff} // paper
	fold       = color.RGBA{0xe3, 0xcf, 0xa6, 0xff} // folded corner
	line       = color.RGBA{0xcf, 0xb9, 0x8e, 0xff} // text lines
)

// Shapes in a unit square, (0,0) top left.
var (
	pageShape = []point{{0.22, 0.14}, {0.60, 0.14}, {0.78, 0.32}, {0.78, 0.86}, {0.22, 0.86}}
	foldShape = []point{{0.60, 0.14}, {0.60, 0.32}, {0.78, 0.32}}
	lines     = [][2]point{
		{{0.31, 0.27}, {0.52, 0.31}},
		{{0.31, 0.43}, {0.69, 0.47}},
		{{0.31, 0.55}, {0.69, 0.59}},
		{{0.31, 0.67}, {0.69, 0.71}},
	}
)

func main() {
	out := filepath.Join("web", "static", "icons")
	if err := os.MkdirAll(out, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, size := range []int{192, 512} {
		// "any": the page fills most of the square.
		write(filepath.Join(out, name("icon", size)), draw(size, 1.0))
		// "maskable": content shrunk into the central safe zone (80 %).
		write(filepath.Join(out, name("maskable", size)), draw(size, 0.78))
	}
	// Home Assistant app store icon.
	write(filepath.Join("dogear", "icon.png"), draw(128, 1.0))
}

func name(kind string, size int) string {
	return kind + "-" + strconv.Itoa(size) + ".png"
}

// draw renders the icon at size×size, with the content scaled around the
// centre by scale. Each pixel is supersampled 4×4 for smooth edges.
func draw(size int, scale float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	for py := range size {
		for px := range size {
			var r, g, b float64
			for sy := range ss {
				for sx := range ss {
					x := (float64(px) + (float64(sx)+0.5)/ss) / float64(size)
					y := (float64(py) + (float64(sy)+0.5)/ss) / float64(size)
					// Undo the scaling to look up the unscaled design.
					ux := 0.5 + (x-0.5)/scale
					uy := 0.5 + (y-0.5)/scale
					c := colorAt(ux, uy)
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
				}
			}
			n := float64(ss * ss)
			img.SetRGBA(px, py, color.RGBA{uint8(r/n + 0.5), uint8(g/n + 0.5), uint8(b/n + 0.5), 0xff})
		}
	}
	return img
}

func colorAt(x, y float64) color.RGBA {
	p := point{x, y}
	switch {
	case inside(p, foldShape):
		return fold
	case inside(p, pageShape):
		for _, l := range lines {
			if x >= l[0].x && x <= l[1].x && y >= l[0].y && y <= l[1].y {
				return line
			}
		}
		return page
	default:
		return background
	}
}

// inside reports whether p is inside the polygon (even-odd rule).
func inside(p point, poly []point) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			in = !in
		}
	}
	return in
}

func write(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Println("wrote", path)
}
