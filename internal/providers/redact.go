package providers

import (
	"regexp"
	"slices"
	"strings"
	"sync/atomic"

	"tradecraft/internal/httpx"
)

// Keys in URLs (the data design's rule): FRED and FMP take the key as a query parameter, so a URL is
// redacted before it reaches a log, an error, Health, a 502 text or a cache key. A key sent in a header is
// left to the request; only text about the request is changed.

// keyParams are the query parameter names that carry a key whatever the provider. A registered provider's
// secret fields are added to them.
var keyParams = []string{"api_key", "apikey", "api-key", "token", "access_token", "key", "secret", "password", "apitoken"}

// redactRe matches a key parameter's name and value, and redactUser a URL's user:password.
var (
	redactRe   atomic.Pointer[regexp.Regexp]
	redactUser = regexp.MustCompile(`(://)[^/?#@\s"'<>]+@`)
)

func init() {
	httpx.Redactor = RedactText
}

// keyPattern is redactRe for the providers registered now.
func keyPattern() *regexp.Regexp {
	if re := redactRe.Load(); re != nil {
		return re
	}
	names := slices.Clone(keyParams)
	for _, p := range All() {
		for _, f := range p.Fields() {
			if f.Secret && !slices.Contains(names, strings.ToLower(f.Name)) {
				names = append(names, strings.ToLower(f.Name))
			}
		}
	}
	for i, n := range names {
		names[i] = regexp.QuoteMeta(n)
	}
	re := regexp.MustCompile(`(?i)([?&;](?:` + strings.Join(names, "|") + `)=)[^&#\s"'<>]*`)
	redactRe.Store(re)
	return re
}

// Redact replaces the value of every query parameter a registered provider names as a key field
// (api_key, apikey, token, key, …) and every user:password in rawURL with "REDACTED".
func Redact(rawURL string) string { return RedactText(rawURL) }

// RedactText redacts every URL inside a text (an error's message).
func RedactText(s string) string {
	if !strings.ContainsAny(s, "?&;@") {
		return s
	}
	s = keyPattern().ReplaceAllString(s, "${1}REDACTED")
	return redactUser.ReplaceAllString(s, "${1}REDACTED@")
}
