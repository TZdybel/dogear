package ingredient

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/textfold"
)

// A shopping list has no brackets, but it needs to say what to buy: "200 g
// śmietany (18%)" is not just any śmietana. So what names the kind of a food moves
// behind its name. That is a percentage, a type such as "typ 550", and the words
// that a language lists. New imports have all this in the name already.

// kind is a part of a remark that names the kind of a food, in the two forms that
// a name has. after is empty if it isn't known.
type kind struct {
	basic, after string
	number       string // "%", or the word before a number, as in "typ 550"
}

// kindForms are the forms of one kind, as in "gorzka=gorzkiej". "#" stands for a
// number.
type kindForms struct{ basic, after string }

var (
	percentage  = regexp.MustCompile(`^\d+(?:[.,]\d+)?(?:%?[-–/]\d+(?:[.,]\d+)?)?%$`)
	plainNumber = regexp.MustCompile(`^\d+(?:[.,]\d+)?$`)
	typeNumber  = regexp.MustCompile(`^\d+(?:[-–/]\d+)?$`)
)

// readKinds reads the list of a language. The same basic form can be there with
// several others, as "wędzone" with "wędzonego" and "wędzonych". Then nobody
// knows which one fits.
func readKinds(list []string) map[string]kindForms {
	out := map[string]kindForms{}
	for _, item := range list {
		basic, after, changes := strings.Cut(item, "=")
		if !changes {
			after = basic
		}
		if _, again := out[basic]; again {
			out[basic] = kindForms{basic, ""}
		} else {
			out[basic] = kindForms{basic, after}
		}
		if changes {
			out[after] = kindForms{basic, after}
		}
	}
	return out
}

// kindWord is what a part of a remark consists of.
type kindWord struct {
	forms  kindForms
	number string // see kind
	joins  bool   // "lub"
	other  bool   // says something else
}

// kindOf finds the kind in a part of a remark: in "gorzka", "typ 650 lub 550" and
// "5% fat" it is all of it. Among other words, only a number is safe, as in
// "najlepiej typ 550": "not smoked" is no kind. An alternative isn't one either.
func (l *Language) kindOf(part string) (k kind, ok bool) {
	words := l.kindWords(part)
	if first := slices.IndexFunc(words, func(w kindWord) bool { return w.other || w.joins }); first != 0 &&
		!slices.ContainsFunc(words, func(w kindWord) bool { return w.other }) && len(words) > 0 && !words[len(words)-1].joins {
		return together(words), true
	}
	at := slices.IndexFunc(words, func(w kindWord) bool { return w.number != "" || w.joins })
	if at < 0 || words[at].joins {
		return k, false // "lub 18%"
	}
	end := at + 1
	if words[at].number == "%" && end < len(words) && words[end].other {
		return k, false // "65% hydracji", "50% więcej"
	}
	for end < len(words) && !words[end].other && !words[end].joins || end+1 < len(words) && words[end].joins && words[end+1].number != "" {
		end++
	}
	return together(words[at:end]), true
}

func together(words []kindWord) (k kind) {
	var basic, after []string
	known := true
	for _, w := range words {
		basic, after, known = append(basic, w.forms.basic), append(after, w.forms.after), known && w.forms.after != ""
		if k.number == "" {
			k.number = w.number
		}
	}
	k.basic = strings.Join(basic, " ")
	if known {
		k.after = strings.Join(after, " ")
	}
	return k
}

// kindWords reads a part of a remark word by word, also in the words of the source.
func (l *Language) kindWords(part string) (out []kindWord) {
	said := strings.Fields(closeUp(part))
	for i := range said {
		said[i] = strings.Trim(said[i], ".;:!()")
	}
	said = slices.DeleteFunc(said, func(word string) bool { return word == "" })
	words := strings.Split(strings.ReplaceAll(strings.ToLower(strings.Join(said, " ")), "’", "'"), " ")
	all := append([]*Language{l}, l.others()...)
	joins := func(word string) bool {
		return slices.ContainsFunc(all, func(in *Language) bool {
			return slices.Contains(in.pack.Ranges, word) || slices.Contains(in.pack.Joiners, word)
		})
	}
next:
	for i := 0; i < len(words); i++ {
		// "36%", and the first number of "30 lub 36%"
		if percentage.MatchString(words[i]) || i+2 < len(words) && plainNumber.MatchString(words[i]) && joins(words[i+1]) && percentage.MatchString(words[i+2]) {
			out = append(out, kindWord{forms: kindForms{words[i], words[i]}, number: "%"})
			continue
		}
		// "typ 650 lub 550"
		if n := len(out); typeNumber.MatchString(words[i]) && n > 1 && out[n-1].joins && out[n-2].number != "" {
			out = append(out, kindWord{forms: kindForms{words[i], words[i]}, number: out[n-2].number})
			continue
		}
		for _, in := range all {
			for n := min(len(words)-i, 3); n > 0; n-- {
				text := words[i : i+n]
				w := kindWord{}
				if n > 1 && typeNumber.MatchString(text[n-1]) {
					if _, ok := in.kinds[strings.Join(text[:n-1], " ")+" #"]; !ok {
						continue
					}
					w.number = text[0]
					w.forms = kindForms{strings.Join(text, " "), strings.Join(text, " ")}
				} else if forms, ok := in.kinds[strings.Join(text, " ")]; ok {
					w.forms = forms
				} else {
					continue
				}
				if in != l {
					w.forms.after = w.forms.basic // nobody inflects it here
				}
				if w.forms.basic == w.forms.after {
					as := strings.Join(said[i:i+n], " ") // "Greek"
					w.forms = kindForms{as, as}
				}
				out = append(out, w)
				i += n - 1
				continue next
			}
		}
		out = append(out, kindWord{forms: kindForms{words[i], words[i]}, joins: joins(words[i]), other: !joins(words[i])})
	}
	return out
}

// withKinds puts the kinds that the brackets of a line name behind its name.
func (l *Language) withKinds(p Parts, brackets string) Parts {
	for _, part := range splitRemark(brackets) {
		k, ok := l.kindOf(part)
		if name := p.Name + " " + p.NameAfterAmount; !ok || k.number == "%" && strings.Contains(name, "%") || k.number != "" && saysAll(name, k.number) || saysAll(name, k.basic) {
			continue // "śmietana 30% (może być też 18%)", "czekolada gorzka (gorzka)"
		}
		if words := strings.Fields(k.basic); len(words) == 2 && p.Unit != "" && l.units[unitKey(words[1])] == p.Unit {
			continue // "1 puszka ciecierzycy (z puszki)"
		}
		// "2 cebule, czerwone": what is counted has other forms, which nobody knows.
		several := p.Unit == "" && k.basic != k.after && p.NameAfterAmount != "" && p.NameAfterAmount != p.Name
		between := ", " // "chocolate, dark"
		if l.pack.KindAfterName && !several {
			between = " "
		}
		switch {
		case p.NameAfterAmount == "":
		case p.Unit == "":
			p.NameAfterAmount += between + k.basic
		case k.after != "":
			p.NameAfterAmount += between + k.after
		case p.Name != "":
			p.NameAfterAmount = "" // "mięso wędzone 200 g": the basic form is right there
		default:
			p.NameAfterAmount += ", " + k.basic
		}
		if p.Name != "" {
			p.Name += between + k.basic
		}
	}
	return p
}

// saysAll reports whether all words are in a name, perhaps with other endings.
func saysAll(name, words string) bool {
	letters := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '%' }
	have := strings.FieldsFunc(textfold.Fold(name), letters)
	return !slices.ContainsFunc(strings.FieldsFunc(textfold.Fold(words), letters), func(word string) bool {
		return !slices.ContainsFunc(have, func(h string) bool { return strings.HasPrefix(h, word[:min(len(word), 5)]) })
	})
}
