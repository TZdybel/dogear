// Command icons draws Dogear's corgi, whose flopped ear looks like the
// folded corner of a page. Run from the repository root:
//
//	go run ./tools/icons
//
// It writes the app icons to web/static/icons, the Home Assistant icon to
// dogear/icon.png, the same drawing as web/static/corgi.svg for the pages,
// a sad corgi for searches that find nothing, happier ones for recipes
// rated 9 and 10, and a postman for sharing a shopping list. The output is committed, so this only needs to run again
// when the design changes.
//
// Installed phones fetch a new icon only when its file name changes: after
// changing the design, change iconName here and in the manifest.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

const iconName = "corgi"

var green = color.RGBA{0x56, 0x80, 0x0a, 0xff}

// shape is one filled area. The path uses absolute M, C, L and Z commands
// in a 200 × 200 square.
type shape struct {
	fill string
	path string
}

var corgi = []shape{
	// Upright ear.
	{"#d9853b", "M46 100 C35 66 32 38 41 20 C45 12 53 12 60 19 C77 36 93 54 99 72 Z"},
	{"#f6cfae", "M56 82 C48 61 45 43 49 32 C62 43 75 56 82 69 Z"},
	// Flopped ear: its base, behind the head.
	{"#d9853b", "M101 72 C108 59 117 49 128 42 L164 60 C164 74 159 88 154 100 Z"},
	// Head.
	{"#d9853b", "M100 59 C135 57 159 80 165 108 C169 130 153 144 140 154 C127 166 114 175 100 175 C86 175 73 166 60 154 C47 144 31 130 35 108 C41 80 65 57 100 59 Z"},
	// White blaze and cheeks.
	{"#fffaf0", "M100 60 C107 70 108 88 111 101 C116 113 139 116 148 136 C142 153 121 175 100 175 C79 175 58 153 52 136 C61 116 84 113 89 101 C92 88 93 70 100 60 Z"},
	// The fold: the ear's tip hangs over the front, lighter along the crease.
	{"#a9571f", "M125 43 C141 38 160 45 169 59 C178 74 179 93 171 110 C153 99 134 73 125 43 Z"},
	{"#c9702c", "M125 43 C141 38 160 45 169 59 C158 51 141 47 125 43 Z"},
	// Eyes.
	{"#2a1a10", circle(73, 108, 7.8)},
	{"#2a1a10", circle(127, 108, 7.8)},
	{"#ffffff", circle(75.6, 105.2, 2.5)},
	{"#ffffff", circle(129.6, 105.2, 2.5)},
	// Tongue, mouth, nose.
	{"#e8808a", "M92.500 152 C92.500 170 107.500 170 107.500 152 Z"},
	{"#2a1a10", "M98.200 139 L98.200 148 C95 154 86 154 83 148 C81.500 145.500 78 147 79 149.500 C82 159 96 160 100 152 C104 160 118 159 121 149.500 C122 147 118.500 145.500 117 148 C114 154 105 154 101.800 148 L101.800 139 Z"},
	{"#2a1a10", "M86.500 129 C86.500 120.500 113.500 120.500 113.500 129 C113.500 137.500 105 142.500 100 142.500 C95 142.500 86.500 137.500 86.500 129 Z"},
}

// sadCorgi has both ears down, worried brows and a tear.
var sadCorgi = []shape{
	{"#d9853b", "M99 72 C92 59 83 49 72 42 L36 60 C36 74 41 88 46 100 Z"},
	corgi[2], corgi[3], corgi[4],
	{"#a9571f", "M75 43 C59 38 40 45 31 59 C22 74 21 93 29 110 C47 99 66 73 75 43 Z"},
	{"#c9702c", "M75 43 C59 38 40 45 31 59 C42 51 59 47 75 43 Z"},
	corgi[5], corgi[6],
	// Brows, raised in the middle.
	{"#8a4516", "M59 97 C64 89 72 85 81 83.500 C85 83 86 87.500 82 88.500 C74 90.500 68 94 63 99.500 C60.500 102 57 100 59 97 Z"},
	{"#8a4516", "M141 97 C136 89 128 85 119 83.500 C115 83 114 87.500 118 88.500 C126 90.500 132 94 137 99.500 C139.500 102 143 100 141 97 Z"},
	// Eyes, looking up.
	{"#2a1a10", circle(74, 110, 8.6)},
	{"#2a1a10", circle(126, 110, 8.6)},
	{"#ffffff", circle(76.5, 106.4, 3.2)},
	{"#ffffff", circle(128.5, 106.4, 3.2)},
	{"#ffffff", circle(71.2, 112.6, 1.5)},
	{"#ffffff", circle(123.2, 112.6, 1.5)},
	{"#6cb8e0", "M69 121 C74 128 76 131 76 134.500 C76 138.500 73 141 69 141 C65 141 62 138.500 62 134.500 C62 131 64 128 69 121 Z"},
	// Mouth turned down, nose.
	{"#2a1a10", "M98.200 139 L98.200 147.500 C91 148 84.500 151 81.500 157 C80 160 83.500 161.500 85 159 C88 154 94 151.500 100 151.500 C106 151.500 112 154 115 159 C116.500 161.500 120 160 118.500 157 C115.500 151 109 148 101.800 147.500 L101.800 139 Z"},
	corgi[len(corgi)-1],
}

// happyCorgi, for a 9, squints with joy and blushes.
var happyCorgi = withEyes(
	// Cheeks, then eyes closed in an upward curve.
	shape{"#f3a3a0", ellipse(60, 127, 8, 5)},
	shape{"#f3a3a0", ellipse(140, 127, 8, 5)},
	shape{"#2a1a10", squint(73, 108)},
	shape{"#2a1a10", squint(127, 108)},
)

// starryCorgi, for a 10, has stars in its eyes.
var starryCorgi = withEyes(
	shape{"#2a1a10", star(73, 108, 16)},
	shape{"#2a1a10", star(127, 108, 16)},
	shape{"#ffc531", star(73, 108.7, 11.8)},
	shape{"#ffc531", star(127, 108.7, 11.8)},
)

// postmanCorgi, for sharing a shopping list, wears a postman's cap and
// carries a letter in its mouth instead of showing its tongue.
var postmanCorgi = func() []shape {
	tongue := len(corgi) - 3               // then the mouth and the nose
	out := append([]shape{}, corgi[:7]...) // ears, head, blaze and fold
	out = append(out,
		// Cap: the crown, wider at the top, its band and the black visor.
		shape{"#2d4f9e", "M52 52 C66 33 134 33 148 52 L138 74 L62 74 Z"},
		shape{"#1d3570", "M61 66 L139 66 L137 79 L63 79 Z"},
		shape{"#ffc531", "M91 45 L109 45 L109 58 L91 58 Z"},
		shape{"#c98f00", "M91 45 L100 53 L109 45 L109 47.500 L100 55.500 L91 47.500 Z"},
		shape{"#1b1b24", "M60 77 C82 71 118 71 140 77 C135 89 65 89 60 77 Z"},
	)
	out = append(out, corgi[7:tongue]...) // eyes
	out = append(out,
		// The mouth is busy: only the line under the nose shows.
		shape{"#2a1a10", "M98.200 139 L101.800 139 L101.800 152 L98.200 152 Z"},
		corgi[len(corgi)-1], // nose
	)
	return append(out,
		// The letter, a little tilted, with its flap and a stamp.
		shape{"#8a6a44", "M71 151 L127 146 L130 179 L74 184 Z"},
		shape{"#fffaf0", "M73.500 153.200 L125.200 148.600 L127.700 176.800 L76 181.400 Z"},
		shape{"#d8cbb2", "M73.500 153.200 L125.200 148.600 L101.500 167 Z"},
		shape{"#d2431c", "M112 152 L121.500 151.200 L122.300 160.200 L112.800 161 Z"},
	)
}()

// withEyes is the corgi with other eyes, drawn where its own were.
func withEyes(eyes ...shape) []shape {
	const first, count = 7, 4 // the eyes and their shine in corgi
	out := append([]shape{}, corgi[:first]...)
	out = append(out, eyes...)
	return append(out, corgi[first+count:]...)
}

// circle returns a circle as four curves.
func circle(x, y, r float64) string { return ellipse(x, y, r, r) }

func ellipse(x, y, rx, ry float64) string {
	kx, ky := rx*0.5523, ry*0.5523
	return fmt.Sprintf("M%[1]g %[2]g C%[1]g %[3]g %[4]g %[5]g %[6]g %[5]g C%[7]g %[5]g %[8]g %[3]g %[8]g %[2]g C%[8]g %[9]g %[7]g %[10]g %[6]g %[10]g C%[4]g %[10]g %[1]g %[9]g %[1]g %[2]g Z",
		x+rx, y, y+ky, x+kx, y+ry, x, x-kx, x-rx, y-ky, y-ry)
}

// squint is a closed eye: a thick arc around x, y with round ends.
func squint(x, y float64) string {
	return fmt.Sprintf("M%g %g C%g %g %g %g %g %g C%g %g %g %g %g %g C%g %g %g %g %g %g C%g %g %g %g %g %g Z",
		x-10, y+3,
		x-8, y-11, x+8, y-11, x+10, y+3, // the outer curve
		x+10.4, y+6, x+6.4, y+6.6, x+5.8, y+3.6, // round end
		x+4.2, y-3.6, x-4.2, y-3.6, x-5.8, y+3.6, // the inner curve
		x-6.4, y+6.6, x-10.4, y+6, x-10, y+3) // round end
}

// star is a five-pointed star with its outer points at radius r.
func star(x, y, r float64) string {
	var b strings.Builder
	for i := range 10 {
		radius := r
		if i%2 == 1 {
			radius = r * 0.45
		}
		a := math.Pi * (float64(i)/5 - 0.5)
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&b, "%s%.2f %.2f ", cmd, x+radius*math.Cos(a), y+radius*math.Sin(a))
	}
	b.WriteString("Z")
	return b.String()
}

func main() {
	static := filepath.Join("web", "static")
	icons := filepath.Join(static, "icons")
	if err := os.MkdirAll(icons, 0o755); err != nil {
		log.Fatal(err)
	}
	for _, size := range []int{192, 512} {
		// "any": the head fills most of the square.
		write(filepath.Join(icons, fileName(iconName, size)), icon(size, 0.86))
		// "maskable": content stays inside the central safe zone, so any
		// crop a phone applies keeps both ears.
		write(filepath.Join(icons, fileName(iconName+"-maskable", size)), icon(size, 0.66))
	}
	write(filepath.Join("dogear", "icon.png"), icon(128, 0.86))

	writeSVG(filepath.Join(static, "corgi.svg"), "26 6 152 172", corgi)
	writeSVG(filepath.Join(static, "corgi-sad.svg"), "18 18 164 164", sadCorgi)
	writeSVG(filepath.Join(static, "corgi-happy.svg"), "26 6 152 172", happyCorgi)
	writeSVG(filepath.Join(static, "corgi-starry.svg"), "26 6 152 172", starryCorgi)
	writeSVG(filepath.Join(static, "corgi-postman.svg"), "26 6 152 182", postmanCorgi)
}

func writeSVG(path, viewBox string, shapes []shape) {
	var svg strings.Builder
	fmt.Fprintf(&svg, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=%q>\n", viewBox)
	for _, s := range shapes {
		fmt.Fprintf(&svg, "<path fill=%q d=%q/>\n", s.fill, s.path)
	}
	svg.WriteString("</svg>\n")
	if err := os.WriteFile(path, []byte(svg.String()), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Println("wrote", path)
}

func fileName(kind string, size int) string {
	return kind + "-" + strconv.Itoa(size) + ".png"
}

// icon draws the corgi on a green square, scaled around the centre.
func icon(size int, scale float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(green), image.Point{}, draw.Src)
	// The drawing's own centre is (102, 93) in its 200 × 200 square.
	unit := float64(size) / 200 * scale * 200 / 172
	tx := func(x float64) float32 { return float32(float64(size)/2 + (x-102)*unit) }
	ty := func(y float64) float32 { return float32(float64(size)/2 + (y-93)*unit) }
	for _, s := range corgi {
		r := vector.NewRasterizer(size, size)
		trace(r, s.path, tx, ty)
		r.Draw(img, img.Bounds(), image.NewUniform(parseColor(s.fill)), image.Point{})
	}
	return img
}

// trace feeds a path to the rasterizer.
func trace(r *vector.Rasterizer, path string, tx, ty func(float64) float32) {
	f := strings.Fields(strings.NewReplacer("M", " M ", "C", " C ", "L", " L ", "Z", " Z ").Replace(path))
	num := func(i int) float64 {
		v, err := strconv.ParseFloat(f[i], 64)
		if err != nil {
			log.Fatalf("path %q: %v", path, err)
		}
		return v
	}
	for i := 0; i < len(f); {
		switch f[i] {
		case "M":
			r.MoveTo(tx(num(i+1)), ty(num(i+2)))
			i += 3
		case "L":
			r.LineTo(tx(num(i+1)), ty(num(i+2)))
			i += 3
		case "C":
			r.CubeTo(tx(num(i+1)), ty(num(i+2)), tx(num(i+3)), ty(num(i+4)), tx(num(i+5)), ty(num(i+6)))
			i += 7
		case "Z":
			r.ClosePath()
			i++
		default:
			log.Fatalf("path %q: unexpected %q", path, f[i])
		}
	}
}

func parseColor(hex string) color.RGBA {
	v, err := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 32)
	if err != nil {
		log.Fatal(err)
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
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
