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

// redactRe matches a key parameter's name and value, and redactUser a URL's user:password.
var (
	redactRe   atomic.Pointer[regexp.Regexp]
	redactUser = regexp.MustCompile(`(://)[^/?#@\s"'<>]+@`)
)

func init() {
	httpx.Redactor = RedactText
}

// keyPattern is redactRe for the providers registered now (Register drops it, so a provider registered
// late has its fields in the next one). A name may be percent-encoded (api%5Fkey), and a parameter of a URL
// encoded inside another parameter (?next=https%3A...%3Fapi_key%3D...) is found by its encoded ? & and =.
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
		n = regexp.QuoteMeta(n)
		n = strings.ReplaceAll(n, "_", "(?:_|%5[Ff])")
		n = strings.ReplaceAll(n, "-", "(?:-|%2[Dd])")
		names[i] = n
	}
	// The value ends at the next parameter, plain or encoded (%26), a fragment, a space or a quote.
	re := regexp.MustCompile(`(?i)((?:[?&;]|%3F|%26|%3B)(` + strings.Join(names, "|") + `)(?:=|%3D))((?:[^&#\s"'<>%]|%(?:[013-9A-F][0-9A-F]|2[0-57-9A-F]))*)`)
	redactRe.Store(re)
	return re
}

// symbolLike is a value of a parameter named "key" that is a ticker, not a key (some sites name their
// symbol parameter so): short, upper case, no lower-case letter.
var symbolLike = regexp.MustCompile(`^[A-Z0-9.^=_-]{1,12}$`)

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
	s = re.ReplaceAllStringFunc(s, func(m string) string {
		g := re.FindStringSubmatch(m)
		if strings.EqualFold(g[2], "key") && symbolLike.MatchString(g[3]) {
			return m
		}
		return g[1] + "REDACTED"
	})
	return redactUser.ReplaceAllString(s, "${1}REDACTED@")
}
