package ingredient

import (
	"slices"
	"strings"
	"unicode"

	"github.com/TZdybel/dogear/internal/lang"
)

// The AI sometimes puts the state of a food into its name, as the source does:
// "30 g miękkiego masła". A shopping list needs the butter only, so that it adds up
// with the other butter. Everywhere else the name stays.

// readStates reads the list of a language: a phrase, and what stays of it. "" is
// nothing, as for "zimne". "soft butter=butter" is for a word that makes another
// product of most foods, and "cold cuts=cold cuts" is a product itself.
func readStates(list []string) map[string]string {
	out := map[string]string{}
	for _, item := range list {
		phrase, stays, _ := strings.Cut(item, "=")
		out[phrase] = stays
	}
	return out
}

// withoutState takes such words out of a name, with words of degree before them, as
// in "very cold butter". If they are joined to others, as in "melted and cooled
// butter", or denied, the name stays as it is.
func (l *Language) withoutState(name string) string {
	words, bare, found := strings.Fields(name), []string{}, false
	is := func(at int, lists ...lang.List) bool {
		return at >= 0 && at < len(words) && slices.ContainsFunc(lists, func(list lang.List) bool { return slices.Contains(list, strings.ToLower(words[at])) })
	}
next:
	for i := 0; i < len(words); i++ {
		for n := min(4, len(words)-i); n > 0; n-- {
			phrase := strings.TrimRight(strings.ToLower(strings.Join(words[i:i+n], " ")), ",;")
			stays, ok := l.states[phrase]
			before := i - 1
			for is(before, l.pack.HowMuch) {
				before--
			}
			switch {
			case !ok:
				continue
			case stays == phrase:
				bare = append(bare, words[i:i+n]...)
			case is(before, l.pack.Not), stays == "" && (is(before, l.pack.Ranges, l.pack.Joiners) || is(i+n, l.pack.Ranges, l.pack.Joiners)):
				return name
			default:
				bare = bare[:len(bare)-(i-1-before)]
				bare, found = append(bare, strings.Fields(stays)...), true
			}
			i += n - 1
			continue next
		}
		bare = append(bare, words[i])
	}
	rest := strings.TrimRight(strings.Join(bare, " "), " ,;")
	if !found || !strings.ContainsFunc(rest, unicode.IsLetter) {
		return name
	}
	return rest
}
