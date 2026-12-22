// Package i18n holds the interface text. Every word the interface shows
// comes from the files in locales/, never from Go code or templates. The words
// of recipes are apart from it, in package lang.
package i18n

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.toml
var localeFiles embed.FS

// Files has one <language>.toml for each interface language. It is a variable
// only so that tests can add a language.
var Files fs.FS = localeFiles

// Languages lists the interface languages. Adding a file is enough.
func Languages() []string {
	names, _ := fs.Glob(Files, "locales/*.toml") // fails only for a bad pattern
	for i, name := range names {
		names[i] = strings.TrimSuffix(path.Base(name), ".toml")
	}
	return names
}

// Translator translates message IDs into one language.
type Translator struct {
	lang      string
	localizer *goi18n.Localizer
}

// New returns a Translator for lang, which must be one of Languages.
// Missing messages fall back to English.
func New(lang string) (*Translator, error) {
	if known := Languages(); !slices.Contains(known, lang) {
		return nil, fmt.Errorf("unsupported language %q, choose one of %v", lang, known)
	}
	bundle := goi18n.NewBundle(language.English)
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, l := range slices.Compact([]string{"en", lang}) {
		if _, err := bundle.LoadMessageFileFS(Files, "locales/"+l+".toml"); err != nil {
			return nil, fmt.Errorf("loading %s translations: %w", l, err)
		}
	}
	return &Translator{lang: lang, localizer: goi18n.NewLocalizer(bundle, lang, "en")}, nil
}

// Lang returns the language code, for the html lang attribute.
func (t *Translator) Lang() string { return t.lang }

// T translates id. Optional data is passed to the message template as
// key/value pairs: T("added_at", "Time", "12:00").
// An unknown id is returned as is, so a gap is visible but never fatal.
func (t *Translator) T(id string, kv ...any) string {
	return t.localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: pairs(kv)})
}

// Plural translates id in the form that fits count: an integer, or a
// decimal written as a string, such as "1.5". The message can use
// {{.Count}}.
func (t *Translator) Plural(id string, count any, kv ...any) string {
	data := pairs(kv)
	if data == nil {
		data = map[string]any{}
	}
	if _, ok := data["Count"]; !ok {
		data["Count"] = count
	}
	return t.localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data, PluralCount: count})
}

func (t *Translator) localize(c *goi18n.LocalizeConfig) string {
	// For a text that is missing in this language, s is the English one, and
	// err says so.
	s, err := t.localizer.Localize(c)
	if err != nil && s == "" {
		return c.MessageID
	}
	return s
}

func pairs(kv []any) map[string]any {
	if len(kv) == 0 {
		return nil
	}
	data := make(map[string]any, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			data[k] = kv[i+1]
		}
	}
	return data
}
