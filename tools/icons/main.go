// Command icons draws Dogear's two corgis, whose folded ear looks like the
// folded corner of a page: Dango, the first one, and Tori. Run from the
// repository root:
//
//	go run ./tools/icons
//
// For each corgi it writes a head for the pages, a sad one for searches that
// find nothing, happier ones for recipes rated 9 and 10, and a postman for
// sharing a shopping list. It also writes Tori as the app icons in
// web/static/icons and as the Home Assistant icon, dogear/icon.png. The
// output is committed, so this only needs to run again when a design changes.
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

const iconName = "corgi-v2"

var green = color.RGBA{0x56, 0x80, 0x0a, 0xff}

// shape is one filled area. The path uses absolute M, C, L and Z commands
// in a 200 × 200 square.
type shape struct {
	fill string
	path string
}

// corgi and the pictures made from it are Dango, the first corgi, as the
// app's first versions drew it.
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

// Tori is the second corgi, drawn after a real tricolour corgi: big,
// wide-set ears, black and pink inside (the photos show paler ears, but black
// ones look better on the icon); a broad head with fluffy cheeks; a dark band
// on each side that meets the narrow white blaze at the top of the head and
// comes down past the outer corner of the eye to the cheek; ginger round the
// eyes, fading to white; a big black nose with a little grey on the bridge;
// and a long tongue hanging out of an open smile. Like Dango, she has one ear
// folded over: the dog-ear of the name. All her pictures share the head; only
// the face changes, and the sad one lets the other ear droop too.
//
// Parts that come in pairs are drawn for her right side, on the left of the
// picture, and mirrored for the other.
const (
	toriDark     = "#3a3736"
	toriGinger   = "#d99a5b"
	toriBrow     = "#dfab76"
	toriWhite    = "#fffaf2"
	toriEar      = "#2e2b2a"
	toriEarPink  = "#e3a3a6"
	toriEarInner = "#f2c6c2"
	toriInk      = "#231610" // eyes
	toriNose     = "#1d1918"
)

// toriHead is the head and its markings: white, with ginger round the eyes
// that fades into it, and a dark band on each side. The band's outer edge is
// the head's own outline; at the top it reaches the blaze. The cheeks end in
// tufts of fur.
var (
	toriOutline = "M100 57 C101.7 57 103.4 57.05 105 57.15 C108 57.35 111 57.6 114 58 C140 62 158 84 163 106 C164.3 111.5 164.8 116.5 164.5 121 C164.4 125.5 164 130 163 134 C167 137 166 142 162 143 C164 147 160 150 155 149 C144 158 124 165 100 165 C76 165 56 158 45 149 C40 150 36 147 38 143 C34 142 33 137 37 134 C36 130 35.6 125.5 35.5 121 C35.2 116.5 35.7 111.5 37 106 C42 84 60 62 86 58 C89 57.6 92 57.35 95 57.15 C96.6 57.05 98.3 57 100 57 Z"
	toriBand    = "M95 57.15 C92 57.35 89 57.6 86 58 C60 62 42 84 37 106 C35.7 111.5 35.2 116.5 35.5 121 C35.6 125.5 36 130 37 134 C44 134 52 131 57 126 C61 122 62.5 118 63.5 114 C64.5 106 68 99 74 94 C80 89 88 85 92.5 79 C95.5 75 96.5 69 96.5 63 C96.5 60.5 95.8 58.5 95 57.15 Z"
	toriHead    = []shape{
		{toriWhite, toriOutline},
		// Ginger round the eyes, fading to white towards the top of the head,
		// the cheeks and the muzzle.
		{"url(#gingerL)", circle(72, 113, 27)},
		{"url(#gingerR)", circle(128, 113, 27)},
		// A little grey on the bridge of the nose.
		{"#ebe4dc", "M100 103 C103.6 103 106 111 108.5 124 L91.5 124 C94 111 96.4 103 100 103 Z"},
		{toriDark, toriBand},
		{toriDark, mirror(toriBand)},
		// The blaze, from the top of the head down between the eyes, widening
		// towards the muzzle.
		{toriWhite, "M100 57 C102 57 103 66 103.5 76 C104 86 106 96 110 104 C106 106 103 107 100 107 C97 107 94 106 90 104 C94 96 96 86 96.5 76 C97 66 98 57 100 57 Z"},
	}
)

// The ears stand on the head, in front of its outline: black, and pink
// inside. The dark band of the head reaches up over the base of each.
var (
	toriEarBase  = shape{toriDark, "M37 108 C39 98 45 90 54 84 C64 78 76 70 84 61 L88 57.8 C84 70 76 84 66 93 C58 101 48 106 37 108 Z"}
	toriUpEarOut = "M39 105 C30 80 27 48 30.5 24 C32.5 12 41 6.5 50 11.5 C66.5 21.5 81 38 88 60 Z"
	// toriUpEar is her right ear, standing.
	toriUpEar = smallerEar([]shape{
		{toriEar, toriUpEarOut},
		{toriEarPink, "M43.5 97 C35 77 31.5 50 34 27 C35.5 19 41 16 47 19 C61.5 29 73.5 43 80.5 61 Z"},
		{toriEarInner, "M50.5 89 C44 73 40 53 40.5 35 C41 29 44.5 27.5 48.5 30 C58.5 38 67 52 72.5 65 Z"},
		toriEarBase,
	})
)

// smallerEar draws an ear a size smaller than its paths, shrunk towards the
// middle of its base, so it still stands in the same place on the head.
func smallerEar(ear []shape) []shape {
	out := make([]shape, len(ear))
	for i, s := range ear {
		if s == toriEarBase {
			out[i] = s
			continue
		}
		out[i] = shape{s.fill, scale(s.path, 63, 84, 0.84)}
	}
	return out
}

// A folded ear stands only half way up: the top folds forwards and hangs
// over the side of the head, showing the back of the ear with a lighter
// band along the fold. Her left ear is always folded; when she is sad, the
// right one folds too.
var (
	toriStandOut = "M39 105 C33 88 29 70 28.5 53 L74 39 C79 45 84 51 88 60 Z"
	toriFlapOut  = "M75 38 C60 37 42 43 30 52.5 C24.5 64 26 80 35 96 C37 98 39.5 97.5 41 95 C53 80 67 58 75 38 Z"
	toriFolded   = smallerEar([]shape{
		{toriEar, toriStandOut},
		{toriEarPink, "M43.5 97 C37 84 33 70 32.5 57.5 L69 45 C73.5 50.5 77 55.5 80 61 Z"},
		{toriEarInner, "M50.5 89 C44.5 78 41 67 40.5 58 L62.5 51.5 C67 56.5 70.5 61 73 66 Z"},
		toriEarBase,
		{toriEar, toriFlapOut},
		{"#5a524e", "M75 38 C60 37 42 43 30 52.5 C29.4 55.5 29 58 29 60.5 C41.5 51 57 45 72.5 43 Z"},
	})
)

// The parts of Tori's face.
var (
	// Big almond eyes, a little higher at the outer corner, each with a big
	// shine and a small one.
	toriEye  = "M64 112 C64 103 72 98.5 79 99.5 C84.5 100.5 87 105 86.5 110.5 C86 118 80 122.5 73.5 122 C67.5 121.5 64 117.5 64 112 Z"
	toriEyes = []shape{
		{toriInk, toriEye},
		{toriInk, mirror(toriEye)},
		{"#ffffff", circle(79, 106, 3.6)},
		{"#ffffff", circle(131, 106, 3.6)},
		{"#ffffff", circle(69.8, 115.6, 1.5)},
		{"#ffffff", circle(121.8, 115.6, 1.5)},
	}
	toriNoseParts = []shape{
		{toriNose, "M84.5 131 C84.5 122 115.5 122 115.5 131 C115.5 140.5 106 146 100 146 C94 146 84.5 140.5 84.5 131 Z"},
		{"#6a6361", ellipse(93, 127.4, 3.8, 1.9)},
	}
	// toriLips is the line from the nose that parts into a smile.
	toriLips = shape{toriNose, "M99.1 143 L100.9 143 L100.9 151.2 C105 155 114 154.6 119 146 C119.8 144.8 121.8 145.6 121.2 147 C116 157 105 157.6 100 153.4 C95 157.6 84 157 78.8 147 C78.2 145.6 80.2 144.8 81 146 C86 154.6 95 155 99.1 151.2 Z"}
	// An open smile under the nose, turned up at the corners, the black lip
	// line along its top edge. The long tongue starts inside it and hangs out
	// well past the chin, with a crease down the middle.
	toriSmile = []shape{
		{"#5e2a33", "M79.5 148 C84.5 156.5 95 157 100 153 C105 157 115.5 156.5 120.5 148 C120.5 157.5 111 163 100 163 C89 163 79.5 157.5 79.5 148 Z"},
		{"#d0687d", "M89 157 C89 153.5 111 153.5 111 157 L111 165.5 C111 172.5 106 176.6 100 176.6 C94 176.6 89 172.5 89 165.5 Z"},
		{"#ac4a64", "M99.3 158 L100.7 158 L100.7 170 C100.7 171 99.3 171 99.3 170 Z"},
		toriLips,
	}
	toriEars = join(toriUpEar, mirrored(toriFolded))
)

// toriWith is Tori with a face: the head, the ears, then the face's parts in
// order.
func toriWith(ears []shape, face ...[]shape) []shape {
	return join(append([][]shape{toriHead, ears}, face...)...)
}

var (
	tori = toriWith(toriEars, toriEyes, toriSmile, toriNoseParts)

	// toriHappy, for a 9, squints with joy and blushes.
	toriHappy = toriWith(toriEars, []shape{
		{"#f39a9a", ellipse(58, 132, 8.5, 5.5)},
		{"#f39a9a", ellipse(142, 132, 8.5, 5.5)},
		{toriInk, squint(75, 110)},
		{toriInk, squint(125, 110)},
	}, toriSmile, toriNoseParts)

	// toriStarry, for a 10, has stars in her eyes.
	toriStarry = toriWith(toriEars, []shape{
		{toriInk, star(75.4, 110.7, 16)},
		{toriInk, star(124.6, 110.7, 16)},
		{"#ffc531", star(75.4, 111.4, 12)},
		{"#ffc531", star(124.6, 111.4, 12)},
		{"#ffffff", circle(72.6, 107.6, 2)},
		{"#ffffff", circle(121.8, 107.6, 2)},
	}, toriSmile, toriNoseParts)

	// toriSad lets both ears droop, raises her brows, looks up and cries.
	toriSad = toriWith(join(toriFolded, mirrored(toriFolded)), []shape{
		{toriBrow, "M64 96 C69 91 77 87 84 86 C87.5 85.6 88.4 89.6 85 90.4 C78 92 71 95 66.6 98.6 C64.4 100.4 62 98 64 96 Z"},
		{toriBrow, mirror("M64 96 C69 91 77 87 84 86 C87.5 85.6 88.4 89.6 85 90.4 C78 92 71 95 66.6 98.6 C64.4 100.4 62 98 64 96 Z")},
		{toriInk, circle(75, 112, 8.4)},
		{toriInk, circle(125, 112, 8.4)},
		{"#ffffff", circle(77.6, 108.6, 3)},
		{"#ffffff", circle(127.6, 108.6, 3)},
		{"#ffffff", circle(72.4, 114.8, 1.4)},
		{"#ffffff", circle(122.4, 114.8, 1.4)},
		{"#6cb8e0", "M68 124 C72.5 130 74.5 133 74.5 136.5 C74.5 140.2 71.6 142.6 68 142.6 C64.4 142.6 61.5 140.2 61.5 136.5 C61.5 133 63.5 130 68 124 Z"},
		// The mouth turned down.
		{toriNose, "M99.1 144 L99.1 152.8 C92 153.4 85.5 156.4 82.5 162 C81.2 164.6 84.3 165.9 85.6 163.7 C88.6 158.8 94.3 156.4 100 156.4 C105.7 156.4 111.4 158.8 114.4 163.7 C115.7 165.9 118.8 164.6 117.5 162 C114.5 156.4 108 153.4 100.9 152.8 L100.9 144 Z"},
	}, toriNoseParts)

	// toriPostman, for sharing a shopping list, wears a postman's cap and
	// carries a letter in her mouth, under her nose, the corners of her mouth
	// showing on each side.
	toriPostman = toriWith(toriEars, []shape{
		{"#2d4f9e", "M52 52 C66 33 134 33 148 52 L138 74 L62 74 Z"},
		{"#1d3570", "M61 66 L139 66 L137 79 L63 79 Z"},
		{"#ffc531", "M91 45 L109 45 L109 58 L91 58 Z"},
		{"#c98f00", "M91 45 L100 53 L109 45 L109 47.500 L100 55.500 L91 47.500 Z"},
		{"#1b1b24", "M60 77 C82 71 118 71 140 77 C135 89 65 89 60 77 Z"},
	}, toriEyes, []shape{
		{toriNose, "M99.1 143 L100.9 143 L100.9 152 L99.1 152 Z"},
		{"#5e2a33", "M76 147 C82 151 92 152 100 150 C108 152 118 151 124 147 C123 155 112 159 100 159 C88 159 77 155 76 147 Z"},
	}, []shape{
		{"#8a6a44", "M72 145 L127 141 L130 173 L75 177 Z"},
		{"#fffaf0", "M74.500 147.200 L125.200 143.600 L127.700 170.800 L77 174.400 Z"},
		{"#d8cbb2", "M74.500 147.200 L125.200 143.600 L101.500 161 Z"},
		{"#d2431c", "M112 147 L121.500 146.200 L122.300 155.200 L112.800 156 Z"},
		// The corners of her mouth, either side of the letter.
		{toriNose, "M66.5 144.5 C68 149 70.5 151.5 73.5 152.3 L73.3 154.6 C69.3 153.8 66 150.6 64.2 145.5 C63.7 144 66 143.2 66.5 144.5 Z"},
		{toriNose, mirror("M66.5 144.5 C68 149 70.5 151.5 73.5 152.3 L73.3 154.6 C69.3 153.8 66 150.6 64.2 145.5 C63.7 144 66 143.2 66.5 144.5 Z")},
	}, toriNoseParts)
)

// scale grows a path by k around cx, cy.
func scale(path string, cx, cy, k float64) string {
	f := strings.Fields(strings.NewReplacer("M", " M ", "C", " C ", "L", " L ", "Z", " Z ").Replace(path))
	n := 0
	for i, v := range f {
		x, err := strconv.ParseFloat(v, 64)
		if err != nil {
			continue
		}
		c := cx
		if n%2 == 1 {
			c = cy
		}
		f[i] = strconv.FormatFloat(c+(x-c)*k, 'f', 2, 64)
		n++
	}
	return strings.Join(f, " ")
}

// mirror flips a path from one side of the picture to the other. All its
// commands take whole points, so every other number is an x.
func mirror(path string) string {
	f := strings.Fields(strings.NewReplacer("M", " M ", "C", " C ", "L", " L ", "Z", " Z ").Replace(path))
	n := 0
	for i, v := range f {
		x, err := strconv.ParseFloat(v, 64)
		if err != nil {
			continue
		}
		if n%2 == 0 {
			f[i] = strconv.FormatFloat(200-x, 'f', -1, 64)
		}
		n++
	}
	return strings.Join(f, " ")
}

// mirrored is the shapes flipped to the other side.
func mirrored(shapes []shape) []shape {
	out := make([]shape, len(shapes))
	for i, s := range shapes {
		out[i] = shape{s.fill, mirror(s.path)}
	}
	return out
}

// join is the shapes of all the parts, in order.
func join(parts ...[]shape) []shape {
	var out []shape
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// radial is a colour that is solid up to solid × r from its centre and
// fades out to nothing at r.
type radial struct {
	cx, cy, r, solid float64
	color            string
}

// blends are the gradients a fill can name as url(#name).
var blends = map[string]radial{
	"gingerL": {cx: 72, cy: 113, r: 27, solid: 0.42, color: toriGinger},
	"gingerR": {cx: 128, cy: 113, r: 27, solid: 0.42, color: toriGinger},
}

// alpha is how opaque the gradient is at a point of the drawing.
func (g radial) alpha(x, y float64) float64 {
	d := math.Hypot(x-g.cx, y-g.cy) / g.r
	switch {
	case d <= g.solid:
		return 1
	case d >= 1:
		return 0
	}
	return 1 - (d-g.solid)/(1-g.solid)
}

func (g radial) svg(id string) string {
	return fmt.Sprintf("<radialGradient id=%q gradientUnits=\"userSpaceOnUse\" cx=\"%g\" cy=\"%g\" r=\"%g\"><stop offset=\"%g\" stop-color=%q/><stop offset=\"1\" stop-color=%q stop-opacity=\"0\"/></radialGradient>\n",
		id, g.cx, g.cy, g.r, g.solid, g.color, g.color)
}

// blend returns the gradient a fill names, if it names one.
func blend(fill string) (string, radial, bool) {
	id, ok := strings.CutPrefix(fill, "url(#")
	if !ok {
		return "", radial{}, false
	}
	id = strings.TrimSuffix(id, ")")
	g, known := blends[id]
	if !known {
		log.Fatalf("no gradient %q", id)
	}
	return id, g, true
}

func main() {
	static := filepath.Join("web", "static")
	icons := filepath.Join(static, "icons")
	if err := os.MkdirAll(icons, 0o755); err != nil {
		log.Fatal(err)
	}
	// The app icons show Tori, the corgi a new install starts with.
	for _, size := range []int{192, 512} {
		// "any": the head fills most of the square.
		write(filepath.Join(icons, fileName(iconName, size)), icon(tori, size, 0.92))
		// "maskable": content stays inside the central safe zone, so any
		// crop a phone applies keeps both ears.
		write(filepath.Join(icons, fileName(iconName+"-maskable", size)), icon(tori, size, 0.66))
	}
	write(filepath.Join("dogear", "icon.png"), icon(tori, 128, 0.92))

	// Dango's pictures are those of the app's first versions.
	writeSVG(filepath.Join(static, "dango.svg"), "26 6 152 172", corgi)
	writeSVG(filepath.Join(static, "dango-sad.svg"), "18 18 164 164", sadCorgi)
	writeSVG(filepath.Join(static, "dango-happy.svg"), "26 6 152 172", happyCorgi)
	writeSVG(filepath.Join(static, "dango-starry.svg"), "26 6 152 172", starryCorgi)
	writeSVG(filepath.Join(static, "dango-postman.svg"), "26 6 152 182", postmanCorgi)

	writeSVG(filepath.Join(static, "tori.svg"), "26 6 152 172", tori)
	writeSVG(filepath.Join(static, "tori-sad.svg"), "18 18 164 164", toriSad)
	writeSVG(filepath.Join(static, "tori-happy.svg"), "26 6 152 172", toriHappy)
	writeSVG(filepath.Join(static, "tori-starry.svg"), "26 6 152 172", toriStarry)
	writeSVG(filepath.Join(static, "tori-postman.svg"), "26 6 152 182", toriPostman)
}

func writeSVG(path, viewBox string, shapes []shape) {
	var svg strings.Builder
	fmt.Fprintf(&svg, "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=%q>\n", viewBox)
	var defs strings.Builder
	seen := map[string]bool{}
	for _, s := range shapes {
		if id, g, ok := blend(s.fill); ok && !seen[id] {
			seen[id] = true
			defs.WriteString(g.svg(id))
		}
	}
	if defs.Len() > 0 {
		svg.WriteString("<defs>\n" + defs.String() + "</defs>\n")
	}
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

// icon draws shapes on a green square, scaled around the centre.
func icon(shapes []shape, size int, scale float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(img, img.Bounds(), image.NewUniform(green), image.Point{}, draw.Src)
	// The drawing's own centre is (102, 93) in its 200 × 200 square.
	unit := float64(size) / 200 * scale * 200 / 172
	tx := func(x float64) float32 { return float32(float64(size)/2 + (x-102)*unit) }
	ty := func(y float64) float32 { return float32(float64(size)/2 + (y-93)*unit) }
	for _, s := range shapes {
		r := vector.NewRasterizer(size, size)
		trace(r, s.path, tx, ty)
		r.Draw(img, img.Bounds(), paint(s.fill, size, unit), image.Point{})
	}
	return img
}

// paint is what a fill draws with: one colour, or a gradient worked out for
// each pixel in the drawing's own units.
func paint(fill string, size int, unit float64) image.Image {
	_, g, ok := blend(fill)
	if !ok {
		return image.NewUniform(parseColor(fill))
	}
	c := parseColor(g.color)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			x := 102 + (float64(px)+0.5-float64(size)/2)/unit
			y := 93 + (float64(py)+0.5-float64(size)/2)/unit
			img.SetNRGBA(px, py, color.NRGBA{c.R, c.G, c.B, uint8(math.Round(255 * g.alpha(x, y)))})
		}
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
