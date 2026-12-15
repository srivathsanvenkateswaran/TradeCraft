package providers

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

func TestRedactQuery(t *testing.T) {
	got := Redact("https://api.stlouisfed.org/fred/series?series_id=GDP&api_key=abc123&file_type=json")
	want := "https://api.stlouisfed.org/fred/series?series_id=GDP&api_key=REDACTED&file_type=json"
	if got != want {
		t.Fatalf("Redact = %s, want %s", got, want)
	}
	for _, u := range []string{
		"https://financialmodelingprep.com/api/v3/profile/AAPL?apikey=abc123",
		"https://x.example/a?token=abc123&b=1",
		"https://x.example/a?b=1&API_KEY=abc123",
		"https://x.example/a?key=abc123#frag",
	} {
		if r := Redact(u); strings.Contains(r, "abc123") || !strings.Contains(r, "REDACTED") {
			t.Errorf("Redact(%s) = %s", u, r)
		}
	}
	if u := "https://api.nasdaq.com/api/quote/AAPL/info?assetclass=stocks&monkey=1"; Redact(u) != u {
		t.Errorf("a URL without a key changed: %s", Redact(u))
	}
}

func TestRedactUserInfo(t *testing.T) {
	got := Redact("http://alice:s3cret@proxy.example:8080/path?x=1")
	if strings.Contains(got, "alice") || strings.Contains(got, "s3cret") || got != "http://REDACTED@proxy.example:8080/path?x=1" {
		t.Fatalf("Redact = %s", got)
	}
}

func TestRedactTextInsideAnError(t *testing.T) {
	msg := `Get "https://api.stlouisfed.org/fred/series/observations?series_id=GDP&api_key=abc123": dial tcp: i/o timeout`
	got := RedactText(msg)
	if strings.Contains(got, "abc123") || !strings.Contains(got, "api_key=REDACTED") || !strings.HasSuffix(got, `": dial tcp: i/o timeout`) {
		t.Fatalf("RedactText = %s", got)
	}
	if plain := "Binance isn't answering right now"; RedactText(plain) != plain {
		t.Fatalf("plain text changed: %s", RedactText(plain))
	}
}

// keyInURL is a provider like FRED that takes its key in the URL, under a field name no other provider has.
type keyInURL struct{}

func (keyInURL) ID() string { return "keyinurl" }
func (keyInURL) Declare(Plan) Declaration {
	return Declaration{Name: "Key in URL", Serves: []Capability{{Class: Economic, Kind: Bars}}, Limits: []Limit{{Per: time.Second, N: 100}}}
}
func (keyInURL) Fields() []KeyField {
	return []KeyField{{Name: "fred_secret", Label: "Key", Secret: true}}
}
func (keyInURL) Probe(ctx context.Context) error { return nil }

func TestRedactedEverywhere(t *testing.T) {
	resetState()
	Register(keyInURL{})
	defer unregister("keyinurl")
	const secret = "TOPSECRET42"
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 500, "down"), nil })
	u := "https://fred.example/series?series_id=GDP&fred_secret=" + secret
	_, err := tryChain([]link{{name: "Key in URL", source: "keyinurl", fn: func() ([]series.Candle, error) {
		return cached("fred:"+u, time.Minute, func() ([]series.Candle, error) {
			var v json.RawMessage
			if err := getJSON(context.Background(), u, nil, &v); err != nil {
				err = httpx.Upstream(httpx.StatusOf(err), "%s failed: %v", u, err)
				mark("keyinurl", false, err)
				return nil, err
			}
			return nil, nil
		})
	}}}, nil)
	if err == nil {
		t.Fatal("no error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("the error carries the key: %s", err)
	}
	h, _ := json.Marshal(Health())
	if strings.Contains(string(h), secret) || !strings.Contains(string(h), "REDACTED") {
		t.Errorf("Health carries the key: %s", h)
	}
	if err := httpx.Upstream(500, "asked %s", u); strings.Contains(err.Error(), secret) {
		t.Errorf("an upstream error carries the key: %s", err)
	}
	// A cache key that holds the URL, from an answer that was kept.
	cached("fred:"+u, time.Minute, func() (int, error) { return 1, nil })
	for _, k := range httpx.Shared.Keys() {
		if strings.Contains(k, secret) {
			t.Errorf("a cache key carries the key: %s", k)
		}
	}
	if len(httpx.Shared.Keys()) == 0 {
		t.Error("nothing was cached")
	}
}

func TestHeadersAreNotTouched(t *testing.T) {
	resetState()
	setHandler(func(r *http.Request) (*http.Response, error) { return jsonResp(r, 200, map[string]any{}), nil })
	var v json.RawMessage
	if err := getJSON(context.Background(), "https://api.example/x?a=1", httpx.Headers{"X-Api-Key": "HEADERKEY"}, &v); err != nil {
		t.Fatal(err)
	}
	calls := callList()
	if len(calls) != 1 || calls[0].headers.Get("X-Api-Key") != "HEADERKEY" {
		t.Fatalf("the header key didn't reach the provider: %+v", calls)
	}
}
