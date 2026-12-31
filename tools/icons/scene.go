package main

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
)

// The whole corgi, from the side, for the scene on "To review" in which she
// fetches a recipe. She is drawn after photos and a film of the real Tori: long
// and low with a straight back, a black saddle, thighs and shoulders that fade
// from grey to cream, white paws, a white band round the neck, and a bushy tail
// held high, white behind and at its tip. The black ears and the folded one are
// those of the icon.
//
// She faces right in a 310 × 190 picture and stands on y = 182. The head, the
// tail and each leg are groups of their own, so web/static/app.css can move
// them. It has the points they turn around: whoever moves a part here changes
// them there.
const (
	toriSable = "#a98a6c" // between black and cream on the legs
	toriCream = "#f3dfc4"
	toriShade = "#e6dacb" // the legs on the far side
	toriToes  = "#cbbba7"
	toriBlush = "#f39a9a"
)

// dangoSide are Dango's colours for what only this picture has.
var dangoSide = map[string]string{
	toriDark:   dangoRed,
	toriEar:    dangoEar,
	toriCrease: dangoCrease,
	toriBrow:   dangoBrow,
	toriGinger: "#e29a55",
	toriSable:  "#e6a565",
	toriCream:  "#f8e3c6",
}

// smooth is a closed curve through points such as "12,30 14.5,8 20,2!". One
// with an exclamation mark is a sharp corner, such as the tip of a tuft of fur.
func smooth(points string) string {
	type point struct {
		x, y  float64
		sharp bool
	}
	var p []point
	for _, f := range strings.Fields(points) {
		f, sharp := strings.CutSuffix(f, "!")
		x, y, _ := strings.Cut(f, ",")
		px, errX := strconv.ParseFloat(x, 64)
		py, errY := strconv.ParseFloat(y, 64)
		if errX != nil || errY != nil {
			log.Fatalf("point %q in %q", f, points)
		}
		p = append(p, point{px, py, sharp})
	}
	n := len(p)
	var b strings.Builder
	fmt.Fprintf(&b, "M%s %s", short(p[0].x), short(p[0].y))
	for i := range n {
		before, from, to, after := p[(i+n-1)%n], p[i], p[(i+1)%n], p[(i+2)%n]
		// A smooth point heads the way from its one neighbour to the other,
		// a corner straight along the line.
		x1, y1 := from.x+(to.x-before.x)/6, from.y+(to.y-before.y)/6
		if from.sharp {
			x1, y1 = from.x+(to.x-from.x)/3, from.y+(to.y-from.y)/3
		}
		x2, y2 := to.x-(after.x-from.x)/6, to.y-(after.y-from.y)/6
		if to.sharp {
			x2, y2 = to.x-(to.x-from.x)/3, to.y-(to.y-from.y)/3
		}
		fmt.Fprintf(&b, "C%s %s %s %s %s %s", short(x1), short(y1), short(x2), short(y2), short(to.x), short(to.y))
	}
	return b.String() + "Z"
}

// short writes a number with at most one decimal.
func short(v float64) string {
	return strings.TrimSuffix(strconv.FormatFloat(v, 'f', 1, 64), ".0")
}

func area(fill, points string) string {
	return fmt.Sprintf("<path fill=%q d=%q/>\n", fill, smooth(points))
}

func oval(fill string, x, y, rx, ry float64) string {
	return fmt.Sprintf("<ellipse fill=%q cx=\"%g\" cy=\"%g\" rx=\"%g\" ry=\"%g\"/>\n", fill, x, y, rx, ry)
}

// line is an open line with round ends.
func line(colour string, width float64, path string) string {
	return fmt.Sprintf("<path fill=\"none\" stroke=%q stroke-width=\"%g\" stroke-linecap=\"round\" d=%q/>\n", colour, width, path)
}

func group(attributes string, parts ...string) string {
	return "<g " + attributes + ">\n" + strings.Join(parts, "") + "</g>\n"
}

// legFade colours a leg from the black of the back to a white paw.
func legFade(id string, y1, y2 float64) string {
	return fmt.Sprintf("<linearGradient id=%q gradientUnits=\"userSpaceOnUse\" x1=\"0\" y1=\"%g\" x2=\"0\" y2=\"%g\">", id, y1, y2) +
		fmt.Sprintf("<stop stop-color=%q/><stop offset=\".3\" stop-color=%q/><stop offset=\".6\" stop-color=%q/><stop offset=\".87\" stop-color=%q/></linearGradient>\n", toriDark, toriSable, toriCream, toriWhite)
}

const (
	sideBody  = "204,62 190,74 174,90 150,97 118,96 92,92 72,95 60,106 54,122 56,138 66,150 90,155 122,158 156,162 186,164 206,158 219,146 226,128 230,108 226,86"
	sideFore  = "183,116 198,108 213,118 214,136 208,152 207,170 213,175 215,181 207,182 193,182 189,178 189,164 185,144"
	sideHind  = "57,118 70,103 88,104 98,120 95,138 86,149 82,168 87,174 91,180 84,182 71,182 66,178 67,168 61,158! 62,143 54,141! 56,129"
	sideSkull = "50,8 44,2.5 35,-0.5 29,-4 24,-14 12,-25 -4,-28 -20,-22 -29,-8 -32,6 -32,18 -27,22 -27,31! -19,30 -15,38! -7,34 2,36 14,31 26,27 39,25 47,21 52,15"
)

// sidePaint is the colours and outlines that sideDog refers to by their ids.
func sidePaint() string {
	return "<defs>\n" +
		legFade("dog-fore", 110, 174) + legFade("dog-hind", 102, 172) +
		// Black at the back and white at the belly, so no light edge shows
		// where the saddle ends at the outline.
		fmt.Sprintf("<linearGradient id=\"dog-coat\" gradientUnits=\"userSpaceOnUse\" x1=\"0\" y1=\"0\" x2=\"0\" y2=\"200\"><stop offset=\".5\" stop-color=%q/><stop offset=\".5\" stop-color=%q/></linearGradient>\n", toriDark, toriWhite) +
		radial{cx: -17, cy: 3, r: 30, solid: 0.35, color: toriGinger}.svg("dog-cheek") +
		radial{cx: 20, cy: 2, r: 16, solid: 0.2, color: toriGinger}.svg("dog-eye") +
		fmt.Sprintf("<clipPath id=\"dog-body\"><path d=%q/></clipPath>\n", smooth(sideBody)) +
		fmt.Sprintf("<clipPath id=\"dog-skull\"><path d=%q/></clipPath>\n", smooth(sideSkull)) +
		"<clipPath id=\"dog-dish\"><path d=\"M-21 5H9L21 18V40H-21Z\"/></clipPath>\n" +
		"</defs>\n"
}

// sideDog is the template of the whole corgi. Its data names the scene, which
// decides about her face, and the picture for the recipe in her mouth.
func sideDog() string {
	tail := group(`class="dog-tail"`,
		area(toriWhite, "72,113 56,115 40,109 28,93 23,75 25,61! 27,64 28,45! 33,49 39,31! 44,38 54,23! 56,33 66,30! 63,41 61,57 60,73 64,91 72,103"),
		area(toriDark, "72,111 58,108 45,99 36,84 32,67 35,53 40,57! 42,42 48,46! 55,34 60,41 62,55 61,71 64,89 72,102"))

	body := group(`clip-path="url(#dog-body)"`,
		area("url(#dog-coat)", sideBody),
		fmt.Sprintf("<path fill=%q stroke=\"#ecc496\" stroke-width=\"5\" paint-order=\"stroke\" d=%q/>\n", toriDark,
			smooth("216,66 188,70 150,88 90,84 50,96 44,116 54,128 66,134 80,133 94,141! 101,140 116,149! 124,146 133,150! 143,148 161,154! 168,148 184,142 198,134 205,116 206,98 214,82")),
		area(toriWhite, "176,82 192,76 204,58 208,88 218,108 240,126 216,126 200,104 190,87"))

	// The legs on the far side stand a little in front of the near ones.
	far := func(name, points string) string {
		return group(`transform="translate(13 -1)"`, group(`class="dog-`+name+` dog-far"`, area(toriShade, points)))
	}
	near := func(name, points string, toes int) string {
		return group(`class="dog-`+name+`"`, area("url(#dog-"+name+")", points),
			line(toriToes, 1.4, fmt.Sprintf("M%d 177v4M%d 177v4", toes, toes+5)))
	}

	farEar := group(`transform="translate(8) rotate(8) scale(.88)"`,
		area(toriEar, "-14,-18! -12,-36 -5,-52 6,-45 12,-30 12,-16!"),
		area(toriEarPink, "-8,-20! -7,-34 -3,-44 4,-38 7,-20!"),
		area(toriEar, "-8,-50 4,-52 18,-44 27,-30 26,-24 16,-29 4,-38"),
		area(toriCrease, "-8,-50 4,-52.5 18,-45 24,-36 14,-43 2,-47"))
	upEar := group(`transform="translate(-14 -14) scale(.86)"`,
		area(toriEar, "-11,10 -16,-10 -13,-34 -7,-50 0,-47 9,-30 14,-10 11,8 0,14"),
		area(toriEarPink, "-6,5 -9.5,-12 -7.5,-32 -4,-41 3,-31 8,-12 6,4 0,8"),
		area(toriEarInner, "-2,1 -4.5,-13 -3,-28 1,-22 4,-10 3,1"))
	sadEar := group(`transform="translate(-14 -14)"`,
		area(toriEar, "-11,6 -15,-14 -9,-26 4,-24 11,0 0,9"),
		area(toriEar, "3,-26 -10,-29 -22,-18 -28,0 -23,5 -12,-9"),
		area(toriCrease, "3,-26 -10,-29.5 -21,-20 -8,-24"))

	skull := group(`clip-path="url(#dog-skull)"`,
		area(toriWhite, sideSkull),
		oval("url(#dog-cheek)", -17, 3, 30, 30),
		oval("url(#dog-eye)", 20, 2, 16, 16),
		area(toriDark, "27,-10! 22,-26 0,-36 -26,-30 -22,-18 -8,-12 -2,-2 4,5 9,3 12,-5 21,-9"),
		area(toriWhite, "36,-4! 27,-7 21,-17 10,-24.5 -2,-27 -2,-32 14,-32 32,-16"))
	eye := area(toriInk, "13.6,0 16.3,-5.4 21.7,-5.4 23.6,-1 21.7,4.6 16.6,4.9") + oval("#ffffff", 20.4, -2.2, 2, 2) + oval("#ffffff", 17.1, 2.2, 0.8, 0.8)
	smile := line(toriNose, 2.2, "M48 16Q40 25 29 22Q24 20 22 15")
	nose := area(toriNose, "44,3 49,0.5 54.5,3 55.5,8 52,12.5 47,10") + oval("#6a6361", 50, 4, 2.6, 1.3)

	// The recipe hangs from her teeth, so its top is behind her lip. The
	// picture is that of the post; without one there is a bowl of soup.
	recipe := group(`class="dog-recipe" transform="translate(36 15) rotate(-5)"`,
		"<path fill=\"#fff\" stroke=\"#231610\" stroke-opacity=\".25\" d=\"M-26 4Q-26 0 -22 0H10L26 16V60Q26 64 22 64H-22Q-26 64 -26 60Z\"/>\n",
		"{{if .Cover}}<image href=\"{{.Cover}}\" x=\"-21\" y=\"1\" width=\"42\" height=\"42\" preserveAspectRatio=\"xMidYMid slice\" clip-path=\"url(#dog-dish)\"/>\n",
		"{{else}}<g clip-path=\"url(#dog-dish)\"><path fill=\"#c04f0a\" d=\"M-26 0H26V44H-26Z\"/>\n"+oval("#fff3e0", 0, 25, 15, 10)+oval("#ff9a55", 0, 24.5, 11.5, 7)+"</g>\n{{end}}",
		"<path fill=\"#ff8a3c\" d=\"M10 0L26 16H14Q10 16 10 12Z\"/>\n",
		line("#cdc3c1", 2.8, "M-18 48H16M-18 56H4"))

	head := group(`class="dog-head"`, group(`transform="translate(226 72) scale(1.02)"`,
		farEar,
		"{{if eq .Scene \"ready\"}}", recipe, skull, upEar,
		line(toriInk, 3.6, "M12 0C14 -8 24 -8 26 0"), oval(toriBlush, 12, 13, 6.5, 4), smile,
		"{{else if eq .Scene \"failed\"}}", skull, sadEar, eye,
		line(toriBrow, 3, "M10 -10Q17 -16 25 -15"), area("#6cb8e0", "16,9! 20,17 16,21 12,17"), line(toriNose, 2.2, "M47 17Q39 18 31 25"),
		"{{else}}", area(toriWhite, "8,22 37,20 43,25 39,33 27,38 8,35"), skull, upEar, eye,
		area("#5e2a33", "22,16! 27,21 39,22 47,17! 42,27 33,29 25,25"), area("#d0687d", "29,22 41,21.5 44,30 43,40 36,43.5 30,40 28,30"), area("#ac4a64", "35,26 36.4,26 37,36 36,36"), smile,
		"{{end}}", nose))

	return tail + far("hind", sideHind) + far("fore", sideFore) + body + near("hind", sideHind, 81) + near("fore", sideFore, 205) + head
}

// writeSideDogs writes both corgis as templates, because only a drawing that is
// a part of the page can be moved by its styles. The paint is a template of its
// own: htmx breaks drawings with ids when it updates a list (see scene.html).
func writeSideDogs(path string) {
	tori := "{{define \"dog-tori-paint\"}}" + sidePaint() + "{{end}}\n{{define \"dog-tori\"}}" + sideDog() + "{{end}}\n"
	var pairs []string
	for from, to := range dangoSide {
		pairs = append(pairs, from, to)
	}
	text := "{{/* Written by tools/icons. Change the drawing there. */}}\n" +
		tori + strings.NewReplacer(append(pairs, "\"dog-tori", "\"dog-dango")...).Replace(tori)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Println("wrote", path)
}
