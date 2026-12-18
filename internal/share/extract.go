// Package share finds the link in what another app shares with Dogear.
//
// On Android, apps such as TikTok put the link inside the shared text
// (often after a sentence) and leave the url field empty, so every field
// is searched.
package share

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// MaxURLLength is the longest link Dogear accepts.
const MaxURLLength = 2048

var linkPattern = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)

// trailing characters that end a sentence rather than a link.
const trailing = `.,;:!?)]}»”’'"`

// ExtractURL returns the first http or https link found in the fields,
// in the order given. ok is false if there is none.
func ExtractURL(fields ...string) (link string, ok bool) {
	for _, field := range fields {
		for _, candidate := range linkPattern.FindAllString(field, -1) {
			candidate = trimTrailing(candidate)
			if u, valid := parse(candidate); valid {
				return u, true
			}
		}
	}
	return "", false
}

func trimTrailing(s string) string {
	for s != "" {
		r, size := utf8.DecodeLastRuneInString(s)
		if !strings.ContainsRune(trailing, r) {
			break
		}
		// Keep a closing parenthesis that belongs to the link, as in
		// https://en.wikipedia.org/wiki/Pierogi_(dish).
		if r == ')' && strings.Count(s, "(") >= strings.Count(s, ")") {
			break
		}
		s = s[:len(s)-size]
	}
	return s
}

func parse(s string) (string, bool) {
	if len(s) > MaxURLLength {
		return "", false
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	return u.String(), true
}
