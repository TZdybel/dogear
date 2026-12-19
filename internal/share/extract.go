// Package share finds the link in what another app shares with Dogear.
//
// On Android, apps such as TikTok put the link inside the shared text
// (often after a sentence) and leave the url field empty, so every field
// is searched.
package share

import (
	"net/url"
	"regexp"
	"slices"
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
		if _, link := FindURL(field); link != "" {
			return link, true
		}
	}
	return "", false
}

// FindURL returns the first link in a text, as it is written there and as it
// is stored. Both are "" if there is none.
func FindURL(text string) (written, link string) {
	for _, candidate := range linkPattern.FindAllString(text, -1) {
		candidate = trimTrailing(candidate)
		if u, valid := parse(candidate); valid {
			return candidate, u
		}
	}
	return "", ""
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

// tracking holds query parameters that only tell the website who shared the
// link and how.
var tracking = []string{"fbclid", "gclid", "igsh", "igshid", "mc_cid", "mc_eid", "msclkid", "srsltid"}

// Clean removes the parts of a link that make no difference to what it
// shows, so that the same page shared twice is recognised.
func Clean(link string) string {
	u, err := url.Parse(link)
	if err != nil || link == "" {
		return link
	}
	u.Fragment = ""
	if Platform(link) != "" {
		u.RawQuery = "" // the path alone names the post
		return u.String()
	}
	q := u.Query()
	changed := false
	for name := range q {
		if strings.HasPrefix(name, "utm_") || slices.Contains(tracking, name) {
			q.Del(name)
			changed = true
		}
	}
	if changed {
		u.RawQuery = q.Encode()
	}
	return u.String()
}

// Platform returns "tiktok" or "instagram" for links to these, or "".
func Platform(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	for _, name := range []string{"tiktok", "instagram"} {
		if host == name+".com" || strings.HasSuffix(host, "."+name+".com") {
			return name
		}
	}
	return ""
}
