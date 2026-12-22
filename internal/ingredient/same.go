package ingredient

import "slices"

// size is what one of a unit holds in millilitres or weighs in grams.
type size struct {
	n      float64
	weight bool
}

var sizes = map[string]size{
	"g": {1, true}, "dag": {10, true}, "kg": {1000, true}, "oz": {28.35, true}, "lb": {453.6, true},
	"ml": {1, false}, "l": {1000, false}, "tsp": {5, false}, "tbsp": {15, false}, "fl_oz": {30, false},
	"cup_250": {250, false}, "cup_us": {240, false},
}

// Size returns what one of a unit weighs in grams or holds in millilitres, or
// 0 if that depends on the food, as with a can.
func Size(unit string) float64 { return sizes[unit].n }

// Weight reports whether unit is a weight.
func Weight(unit string) bool { return sizes[unit].weight }

// converted lists the units that no recipe is stored with, because amounts in
// them are converted. They still appear in typed lines and in remarks. The
// codes are those of the AI's answers.
var converted = []string{"cup_us", "oz", "lb", "fl_oz"}

// Measured reports whether unit is a weight, a volume, a cup or a spoon. Next
// to anything else, a measure in the remark is a size, as in "1 puszka
// pomidorów (400 g)".
func Measured(unit string) bool { return Size(unit) > 0 }

// Metric reports whether unit is a metric weight or volume.
func Metric(unit string) bool {
	return Measured(unit) && !Spoon(unit) && !Cup(unit) && !slices.Contains(converted, unit)
}

// Spoon reports whether unit is a spoon.
func Spoon(unit string) bool { return unit == "tsp" || unit == "tbsp" }

// Cup reports whether unit is a cup: a Polish one or one from the USA.
func Cup(unit string) bool { return unit == "cup_250" || unit == "cup_us" }

// Same reports whether other plausibly is the same amount as p in another
// unit: "2 szklanki" and "260 g" of flour. If not, it says something else,
// such as the size of the glass in "2 szklanki (250 ml)", the weight of each
// of three cups, or what is needed for dusting. gramsPerML is the weight of
// the food, or 0 if it isn't known.
func Same(p, other Parts, gramsPerML float64) bool {
	a, b := middle(p), middle(other)
	switch {
	case a == 0 || b == 0:
		return false
	case Weight(p.Unit) == Weight(other.Unit):
		// Glasses hold 200 to 260 ml, where we count 250 or 240, and a pound
		// can be 500 g.
		if Cup(p.Unit) && *p.Amount > 1 && glass(other) {
			return false
		}
		return within(b/a, 0.8, 1.25)
	case Weight(other.Unit):
		a, b = b, a
	}
	// a is the weight now. Tables and cooks differ by up to 40% about a cup of
	// flour, and the weight of one cup out of one and a half must not pass.
	if gramsPerML > 0 {
		return within(a/b/gramsPerML, 1/1.4, 1.4)
	}
	// From cocoa (0.36) to honey (1.43). Leaves are lighter, but so is the
	// weight of one cup out of three.
	return within(a/b, 0.31, 1.5)
}

// follows reports whether other, a weight or a volume in the remark, grows
// with the servings as p does. Of up to one cup, or of spoons, hardly anyone
// gives the weight of each. So there the weight can be that of anything, from
// leaves to salt. "2 szklanki rukoli (40 g)" could be either.
func follows(p, other Parts) bool {
	if Weight(other.Unit) && (Spoon(p.Unit) || Cup(p.Unit) && counted(p) <= 1) {
		return within(middle(other)/middle(p), 0.05, 2)
	}
	return Same(p, other, 0)
}

func within(n, low, high float64) bool { return n > low-1e-6 && n < high+1e-6 }

// middle is an amount in grams or millilitres, of a range the middle.
func middle(p Parts) float64 {
	if p.Amount == nil {
		return 0
	}
	return (*p.Amount + counted(p)) / 2 * Size(p.Unit)
}

// glass reports whether p can be what one cup or glass holds.
func glass(p Parts) bool {
	return Metric(p.Unit) && !Weight(p.Unit) && within(middle(p), 200, 260)
}
