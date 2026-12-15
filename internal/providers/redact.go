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
var keyParams = []string{"api_key", "apikey", "api-key", "token", "access_token", "access-token", "key", "secret",
	"client_secret", "password", "apitoken", "auth"}

// keyPatterns match a key parameter's name and value.
type keyPatterns struct{ plain, encoded *regexp.Regexp }

// redactRe holds the key parameters' patterns, and redactUser matches a URL's user:password.
var (
	redactRe   atomic.Pointer[keyPatterns]
	redactUser = regexp.MustCompile(`(://)[^/?#@\s"'<>]+@`)
)

func init() {
	httpx.Redactor = RedactText
}

// keyPattern is redactRe for the providers registered now (Register drops it, so a provider registered
// late has its fields in the next one). A name may be percent-encoded (api%5Fkey), and a parameter of a URL
// encoded inside another parameter (?next=https%3A...%3Fapi_key%3D...) is found by its encoded ? & and =.
func keyPattern() *keyPatterns {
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
		n = regexp.QuoteMeta(n)
		n = strings.ReplaceAll(n, "_", "(?:_|%5[Ff])")
		n = strings.ReplaceAll(n, "-", "(?:-|%2[Dd])")
		names[i] = n
	}
	name := "(?:" + strings.Join(names, "|") + ")(?:=|%3D)"
	res := &keyPatterns{
		// A parameter of the URL itself: its value ends at a plain separator, a space or a quote, whatever is
		// percent-encoded (or fails to be) inside it.
		plain: regexp.MustCompile(`(?i)([?&;]` + name + `)[^&#\s"'<>]*`),
		// A parameter of an encoded URL: its value ends at the encoded & (%26) as well.
		encoded: regexp.MustCompile(`(?i)((?:%3F|%26|%3B)` + name + `)(?:[^&#\s"'<>%]|%[^2&#\s"'<>]|%2[^6&#\s"'<>])*`),
	}
	redactRe.Store(res)
	return res
}

// pathToken is a key that is a segment of the path: Telegram's /bot<id>:<token>/.
var pathToken = regexp.MustCompile(`(/bot)\d+:[A-Za-z0-9_-]+`)

// Redact replaces the value of every query parameter a registered provider names as a key field
// (api_key, apikey, token, key, …) and every user:password in rawURL with "REDACTED".
func Redact(rawURL string) string { return RedactText(rawURL) }

// RedactText redacts every URL inside a text (an error's message).
func RedactText(s string) string {
	if strings.Contains(s, "/bot") {
		s = pathToken.ReplaceAllString(s, "${1}REDACTED")
	}
	if !strings.ContainsAny(s, "?&;@%") {
		return s
	}
	re := keyPattern()
	s = re.plain.ReplaceAllString(s, "${1}REDACTED")
	s = re.encoded.ReplaceAllString(s, "${1}REDACTED")
	return redactUser.ReplaceAllString(s, "${1}REDACTED@")
}
