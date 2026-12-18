// Package i18n holds the interface text. Every word the interface shows
// comes from the files in locales/, never from Go code or templates.
package i18n

import (
	"embed"
	"fmt"
	"slices"

	"github.com/BurntSushi/toml"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed locales/*.toml
var localeFiles embed.FS

// Supported lists the interface languages that ship with Dogear.
var Supported = []string{"en", "pl"}

// Translator translates message IDs into one language.
type Translator struct {
	lang      string
	localizer *goi18n.Localizer
}

// New returns a Translator for lang, which must be one of Supported.
// Missing messages fall back to English.
func New(lang string) (*Translator, error) {
	if !slices.Contains(Supported, lang) {
		return nil, fmt.Errorf("unsupported language %q, choose one of %v", lang, Supported)
	}
	bundle := goi18n.NewBundle(language.English)
	bundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	for _, l := range Supported {
		if _, err := bundle.LoadMessageFileFS(localeFiles, "locales/"+l+".toml"); err != nil {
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
	var data map[string]any
	if len(kv) > 0 {
		data = make(map[string]any, len(kv)/2)
		for i := 0; i+1 < len(kv); i += 2 {
			if k, ok := kv[i].(string); ok {
				data[k] = kv[i+1]
			}
		}
	}
	s, err := t.localizer.Localize(&goi18n.LocalizeConfig{MessageID: id, TemplateData: data})
	if err != nil {
		return id
	}
	return s
}
