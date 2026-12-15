package providers

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tradecraft/internal/httpx"
)

func TestRedactTheOtherSpellings(t *testing.T) {
	const secret = "abc123secret"
	for _, u := range []string{
		"https://x.example/a?api%5Fkey=" + secret + "&b=1",
		"https://x.example/a?API%5fKEY=" + secret,
		"https://x.example/a?next=" + "https%3A%2F%2Fy.example%2Fb%3Fapi_key%3D" + secret + "%26c%3D1",
		"https://api.telegram.org/bot123456:" + secret + "/sendMessage",
		"https://x.example/oauth?client_secret=" + secret,
		"https://x.example/a?access-token=" + secret,
		"https://x.example/a?auth=" + secret,
	} {
		if r := Redact(u); strings.Contains(r, secret) || !strings.Contains(r, "REDACTED") {
			t.Errorf("Redact(%s) = %s", u, r)
		}
	}
	// The rest of an encoded URL stays readable.
	if r := Redact("https://x.example/a?next=https%3A%2F%2Fy.example%2Fb%3Fapi_key%3D" + secret + "%26c%3D1"); !strings.HasSuffix(r, "%26c%3D1") {
		t.Errorf("the parameter after the key went too: %s", r)
	}
}

// A plain parameter's value ends at a plain separator only: an encoded & inside it, or a % that starts no
// escape, is part of the key. Only a parameter of an encoded URL ends at an encoded &. A key= is redacted
// whatever its value looks like.
func TestRedactTakesTheWholeValue(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"https://x/a?token=t%26SECRETTAIL&k=1", "https://x/a?token=REDACTED&k=1"},
		{"https://x/a?password=p%26SECRETTAIL", "https://x/a?password=REDACTED"},
		{"https://x/a?apikey=ab%zzSECRETTAIL", "https://x/a?apikey=REDACTED"},
		{"https://x/a?key=ABC%26SECRETTAIL", "https://x/a?key=REDACTED"},
		{"https://x/a?key=DEMO12345678", "https://x/a?key=REDACTED"},
		{"https://x/a?key=AAPL&tf=1D", "https://x/a?key=REDACTED&tf=1D"},
		{"https://x/a?u=https%3A%2F%2Fy%3Ftoken%3Dab%zzSECRETTAIL%26c%3D1&d=2", "https://x/a?u=https%3A%2F%2Fy%3Ftoken%3DREDACTED%26c%3D1&d=2"},
		{"https://x/a?u=%3Fa%3D1%26token%3Dab%2BSECRETTAIL%26c%3D1", "https://x/a?u=%3Fa%3D1%26token%3DREDACTED%26c%3D1"},
	} {
		if r := Redact(c.in); r != c.want {
			t.Errorf("Redact(%s) = %s, want %s", c.in, r, c.want)
		}
	}
	// The same with a provider whose own secret field is named key.
	Register(limitedKey{limited{id: "keyed"}})
	defer unregister("keyed")
	if r := Redact("https://x/a?key=DEMO1234"); r != "https://x/a?key=REDACTED" {
		t.Errorf("with a secret field named key: %s", r)
	}
}

type limitedKey struct{ limited }

func (limitedKey) Fields() []KeyField { return []KeyField{{Name: "key", Secret: true}} }

// A quote's error is redacted as the chart's are: a URL that doesn't parse comes back from httpx in full.
func TestAQuotesErrorIsRedacted(t *testing.T) {
	resetState()
	Register(keyInURL{})
	defer unregister("keyinurl")
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "{}"), nil })
	_, err := httpx.Get(context.Background(), "https://x.example/%zz?fred_secret=TOPSECRET42", nil)
	if err == nil || !strings.Contains(err.Error(), "TOPSECRET42") {
		t.Skipf("httpx no longer prints the raw URL (%v): nothing to redact", err)
	}
	q := quoteError(err)
	if strings.Contains(q.Error, "TOPSECRET42") {
		t.Fatalf("the quote's error carries the key: %s", q.Error)
	}
}
