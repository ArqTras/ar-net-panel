// Package i18n provides internationalization support for the Ar-Net Control Panel.
package i18n

import (
	"context"
	"net/http"
	"strings"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

// Context key for storing the localizer in request context.
type contextKey string

const (
	// LocalizerKey is the context key for the i18n localizer.
	LocalizerKey contextKey = "i18n.localizer"
	// LanguageKey is the context key for the detected language.
	LanguageKey contextKey = "i18n.language"
)

// Middleware returns an HTTP middleware that detects the user's language
// and adds a localizer to the request context.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := detectLanguage(r)
		localizer, err := NewLocalizer(lang)
		if err != nil {
			// Fallback to English if localizer creation fails
			localizer = MustNewLocalizer("en")
			lang = "en"
		}

		// Add localizer and language to context
		ctx := context.WithValue(r.Context(), LocalizerKey, localizer)
		ctx = context.WithValue(ctx, LanguageKey, lang)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// detectLanguage determines the user's preferred language from various sources.
// Priority order:
// 1. User preference from cookie (arnet_lang)
// 2. User preference from session (if available)
// 3. Tenant default (from context, if available)
// 4. Accept-Language header
// 5. Default fallback (en)
func detectLanguage(r *http.Request) string {
	// 1. Check cookie for user preference
	if cookie, err := r.Cookie("arnet_lang"); err == nil && cookie.Value != "" {
		if IsSupported(cookie.Value) {
			return cookie.Value
		}
	}

	// 2. Check session for user preference (if session middleware ran before)
	// This would require the session to be available in context
	// For now, we'll check if there's a language in the context from auth middleware
	if lang := getLanguageFromContext(r.Context()); lang != "" {
		if IsSupported(lang) {
			return lang
		}
	}

	// 3. Check tenant default (from context)
	// This would be set by tenant middleware if available
	if lang := getTenantLanguageFromContext(r.Context()); lang != "" {
		if IsSupported(lang) {
			return lang
		}
	}

	// 4. Parse Accept-Language header
	if acceptLang := r.Header.Get("Accept-Language"); acceptLang != "" {
		if lang := parseAcceptLanguage(acceptLang); lang != "" {
			return lang
		}
	}

	// 5. Default fallback
	return "en"
}

// getLanguageFromContext retrieves user language preference from context.
// This should be set by the session/auth middleware.
func getLanguageFromContext(ctx context.Context) string {
	if lang, ok := ctx.Value("user.language").(string); ok {
		return lang
	}
	return ""
}

// getTenantLanguageFromContext retrieves tenant default language from context.
// This should be set by the tenant middleware.
func getTenantLanguageFromContext(ctx context.Context) string {
	if lang, ok := ctx.Value("tenant.default_language").(string); ok {
		return lang
	}
	return ""
}

// parseAcceptLanguage parses the Accept-Language header and returns the best match.
func parseAcceptLanguage(header string) string {
	// Simple parsing of Accept-Language header
	// Format: "pl-PL,pl;q=0.9,en-US;q=0.8,en;q=0.7"
	parts := strings.Split(header, ",")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		// Remove quality factor
		if idx := strings.Index(part, ";"); idx >= 0 {
			part = part[:idx]
		}
		part = strings.TrimSpace(part)

		// Try to match language tag
		tag, err := language.Parse(part)
		if err != nil {
			continue
		}

		// Check if we support this language
		for _, supported := range SupportedLanguages() {
			supportedTag, _ := language.Parse(supported)
			if tag == supportedTag {
				return supported
			}
			// Compare base languages (e.g., pl-PL matches pl)
			tagBase, _ := tag.Base()
			supportedBase, _ := supportedTag.Base()
			if tagBase == supportedBase {
				return supported
			}
		}
	}
	return ""
}

// GetLocalizer retrieves the localizer from the request context.
func GetLocalizer(r *http.Request) Localizer {
	if l, ok := r.Context().Value(LocalizerKey).(Localizer); ok {
		return l
	}
	// Fallback to English
	return MustNewLocalizer("en")
}

// GetLanguage retrieves the detected language from the request context.
func GetLanguage(r *http.Request) string {
	if lang, ok := r.Context().Value(LanguageKey).(string); ok {
		return lang
	}
	return "en"
}

// SetLanguageCookie sets the language preference cookie.
func SetLanguageCookie(w http.ResponseWriter, lang string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     "arnet_lang",
		Value:    lang,
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60, // 1 year
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearLanguageCookie clears the language preference cookie.
func ClearLanguageCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     "arnet_lang",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
	})
}

// MustT translates and panics on error (for use in templates where errors should be visible).
func MustT(r *http.Request, messageID string, templateData map[string]any) string {
	localizer := GetLocalizer(r)
	return localizer.MustLocalize(&goi18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: templateData,
	})
}

// T is a convenience function for translating in handlers using the localizer from request context.
// Usage: i18n.T(r, "auth.login_failed")
func T(r *http.Request, messageID string, templateData map[string]any) string {
	localizer := GetLocalizer(r)
	msg, err := localizer.Localize(&goi18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: templateData,
	})
	if err != nil {
		return messageID
	}
	return msg
}

// WithLanguage returns a new request with the language set in context.
// Useful for testing or when you need to override the detected language.
func WithLanguage(r *http.Request, lang string) *http.Request {
	localizer, err := NewLocalizer(lang)
	if err != nil {
		localizer = MustNewLocalizer("en")
		lang = "en"
	}
	ctx := context.WithValue(r.Context(), LocalizerKey, localizer)
	ctx = context.WithValue(ctx, LanguageKey, lang)
	return r.WithContext(ctx)
}

// LanguageNegotiator is a middleware that only does language negotiation
// without setting up the localizer. Use this if you want to handle
// localizer creation elsewhere.
func LanguageNegotiator(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := detectLanguage(r)
		ctx := context.WithValue(r.Context(), LanguageKey, lang)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// EnsureLanguageHeader adds the detected language to response headers
// for debugging and client-side synchronization.
func EnsureLanguageHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lang := GetLanguage(r)
		w.Header().Set("Content-Language", lang)
		next.ServeHTTP(w, r)
	})
}

// Chain creates a middleware chain with i18n support.
// Usage: r.Use(i18n.Chain(s.securityHeaders, s.rateLimitAPI, s.withSession(true)))
func Chain(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		// Wrap with i18n middleware first
		h := Middleware(next)
		// Apply other middlewares in reverse order (last one wraps first)
		for i := len(middlewares) - 1; i >= 0; i-- {
			h = middlewares[i](h)
		}
		return h
	}
}