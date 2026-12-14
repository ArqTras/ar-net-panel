// Package i18n provides internationalization support for the Ar-Net Control Panel.
package i18n

import (
	"embed"
	"fmt"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

//go:embed active.*.json
var translationFiles embed.FS

// Localizer interface for translating messages.
type Localizer interface {
	Localize(config *goi18n.LocalizeConfig) (string, error)
	MustLocalize(config *goi18n.LocalizeConfig) string
}

var (
	bundleOnce sync.Once
	bundle     *goi18n.Bundle
	bundleErr  error
)

// LoadBundle loads and returns the i18n bundle with all translations.
func LoadBundle() (*goi18n.Bundle, error) {
	bundleOnce.Do(func() {
		bundle = goi18n.NewBundle(language.English)

		// Load English (default/fallback)
		enData, err := translationFiles.ReadFile("active.en.json")
		if err != nil {
			bundleErr = fmt.Errorf("failed to read active.en.json: %w", err)
			return
		}
		if _, err := bundle.ParseMessageFileBytes(enData, "active.en.json"); err != nil {
			bundleErr = fmt.Errorf("failed to parse active.en.json: %w", err)
			return
		}

		// Load Polish
		plData, err := translationFiles.ReadFile("active.pl.json")
		if err != nil {
			bundleErr = fmt.Errorf("failed to read active.pl.json: %w", err)
			return
		}
		if _, err := bundle.ParseMessageFileBytes(plData, "active.pl.json"); err != nil {
			bundleErr = fmt.Errorf("failed to parse active.pl.json: %w", err)
			return
		}
	})
	return bundle, bundleErr
}

// NewLocalizer creates a new localizer for the given language.
// Fallback chain: requested lang → en → pl
func NewLocalizer(lang string) (Localizer, error) {
	b, err := LoadBundle()
	if err != nil {
		return nil, err
	}

	// Parse the language tag
	tag, err := language.Parse(lang)
	if err != nil {
		// If parsing fails, default to English
		tag = language.English
	}

	// Create localizer with fallback chain
	// The matcher will try: requested language → English → Polish
	matcher := language.NewMatcher([]language.Tag{
		language.English,
		language.Polish,
	})
	_, _, _ = matcher.Match(tag) // We just use the bundle's built-in fallback

	localizer := goi18n.NewLocalizer(b, lang, "en", "pl")
	return localizer, nil
}

// MustNewLocalizer creates a localizer, panicking on error.
func MustNewLocalizer(lang string) Localizer {
	l, err := NewLocalizer(lang)
	if err != nil {
		panic(err)
	}
	return l
}

// SupportedLanguages returns the list of supported language codes.
func SupportedLanguages() []string {
	return []string{"en", "pl"}
}

// IsSupported checks if a language code is supported.
func IsSupported(lang string) bool {
	for _, l := range SupportedLanguages() {
		if l == lang {
			return true
		}
	}
	return false
}