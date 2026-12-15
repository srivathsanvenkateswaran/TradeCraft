package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tradecraft/internal/httpx"
)

// What the new key providers' tests share. Every key here is made up.

const madeUpKey = "Hx62mTqWz81LcVbNp04RsYdKf93GjEuAo57iQvXt" // 40 characters

// serve answers the paths of pages with testdata files, and everything else with a 404.
func serve(t *testing.T, pages map[string]string) {
	t.Helper()
	setHandler(func(r *http.Request) (*http.Response, error) {
		name, ok := pages[r.URL.Path]
		if !ok {
			return status(r, 404, `{"error":"no such page"}`), nil
		}
		b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
		}
		return status(r, 200, string(b)), nil
	})
}

// noKeyAnywhere fails when key is in what the app remembers or says: the cache's keys, the health, the state of
// the key, or logged.
func noKeyAnywhere(t *testing.T, key, logged string, errs ...error) {
	t.Helper()
	said := logged + strings.Join(httpx.Shared.Keys(), "\n")
	h, _ := json.Marshal(Health())
	said += string(h)
	for _, p := range All() {
		b, _ := json.Marshal(KeyStateOf(p))
		said += string(b)
	}
	for _, err := range errs {
		if err != nil {
			said += err.Error()
		}
	}
	if strings.Contains(said, key) {
		t.Errorf("the key is in what the app says:\n%s", said)
	}
}

// logs is what fn logged.
func logs(fn func()) string {
	var b bytes.Buffer
	log.SetOutput(&b)
	defer log.SetOutput(os.Stderr)
	fn()
	return b.String()
}

// keyCases are the key providers with every field of their key set to madeUpKey.
var keyCases = []struct {
	id   string
	keys testKeys
}{
	{"finnhub", testKeys{"finnhub/key": madeUpKey}},
	{"tiingo", testKeys{"tiingo/token": madeUpKey}},
	{"coingecko", testKeys{"coingecko/key": madeUpKey}},
	{"fred", testKeys{"fred/key": madeUpKey}},
	{"fmp", testKeys{"fmp/apiKey": madeUpKey}},
	{"sec", testKeys{"sec/contact": madeUpKey}},
	{"alpaca", testKeys{"alpaca/keyId": madeUpKey, "alpaca/secretKey": madeUpKey}},
	{"massive", testKeys{"massive/apiKey": madeUpKey}},
	{"oanda", testKeys{"oanda/token": madeUpKey}},
}

func TestEachProbe(t *testing.T) {
	for _, c := range keyCases {
		for _, a := range []struct {
			code int
			want string
		}{{200, StateWorks}, {401, StateRefused}, {403, StateRefused}, {429, StateResting}} {
			withKeys(t, c.keys)
			KeyChanged(c.id)
			setHandler(func(r *http.Request) (*http.Response, error) {
				return status(r, a.code, `{"error":"`+madeUpKey+`","message":"`+madeUpKey+`"}`), nil
			})
			var err error
			out := logs(func() { err = ProbeKey(context.Background(), c.id) })
			if st := KeyStateOf(Lookup(c.id)); st.State != a.want {
				t.Errorf("%s, HTTP %d: %+v (%v), want %s", c.id, a.code, st, err, a.want)
			}
			if (err == nil) != (a.code == 200) {
				t.Errorf("%s, HTTP %d: %v", c.id, a.code, err)
			}
			if len(callList()) != 1 {
				t.Errorf("%s: the probe made %d requests", c.id, len(callList()))
			}
			noKeyAnywhere(t, madeUpKey, out, err)
		}
	}
}

// A provider that answers with a redirect elsewhere doesn't get its key carried there.
func TestAKeyDoesNotFollowARedirect(t *testing.T) {
	for _, c := range keyCases {
		withKeys(t, c.keys)
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "elsewhere.example" {
				return status(r, 200, "{}"), nil
			}
			res := status(r, 302, "")
			res.Header.Set("Location", "https://elsewhere.example/")
			return res, nil
		})
		ProbeKey(context.Background(), c.id)
		if c.id == "coingecko" {
			httpx.Get(context.Background(), "https://api.coingecko.com/api/v3/x", CoinGeckoHeaders())
		}
		for _, call := range callList() {
			if call.host != "elsewhere.example" {
				continue
			}
			b, _ := json.Marshal(call.headers)
			if strings.Contains(string(b)+call.url, madeUpKey) {
				t.Errorf("%s: the key went to another host: %s %s", c.id, call.url, b)
			}
		}
	}
}

// setHandlerFile answers every path under prefix with a testdata file.
func setHandlerFile(t *testing.T, prefix, name string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	setHandler(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.URL.Path, prefix) {
			return status(r, 404, "{}"), nil
		}
		return status(r, 200, string(b)), nil
	})
}
