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
	// A key= that is a symbol, as some sites name their ticker parameter, stays: cache keys that differ only
	// by it stay apart.
	for _, u := range []string{"https://x.example/quote?key=AAPL", "https://x.example/quote?key=BTCUSDT&tf=1D"} {
		if r := Redact(u); r != u {
			t.Errorf("Redact(%s) = %s", u, r)
		}
	}
	if r := Redact("https://x.example/a?key=aB3dE5fG7hJ9kL1m"); strings.Contains(r, "aB3dE5fG7hJ9kL1m") {
		t.Errorf("a real key= went through: %s", r)
	}
}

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
