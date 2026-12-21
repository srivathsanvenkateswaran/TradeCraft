package providers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const madeUpPin = "4821-made-up"

// angelBodies are what Angel One was sent, by path.
type angelBodies struct {
	mu sync.Mutex
	m  map[string][]string
}

func (a *angelBodies) of(part string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []string
	for p, b := range a.m {
		if strings.Contains(p, part) {
			out = append(out, b...)
		}
	}
	return out
}

func withAngel(t *testing.T, ks testKeys) *angelBodies {
	t.Helper()
	withUpstox(t, true) // its handler serves Upstox and Yahoo
	base := handler
	SetKeys(ks)
	sent := &angelBodies{m: map[string][]string{}}
	setHandler(func(r *http.Request) (*http.Response, error) {
		name := map[string]string{
			"/rest/auth/angelbroking/user/v1/loginByPassword":       "login.json",
			"/rest/secure/angelbroking/historical/v1/getCandleData": "candles.json",
			"/rest/secure/angelbroking/market/v1/quote":             "quote.json",
			"/OpenAPI_File/files/OpenAPIScripMaster.json":           "scrips.json",
		}[r.URL.Path]
		if name == "" {
			return base(r)
		}
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			sent.mu.Lock()
			sent.m[r.URL.Path] = append(sent.m[r.URL.Path], string(b))
			sent.mu.Unlock()
		}
		b, err := os.ReadFile(filepath.Join("testdata", "angelone", name))
		if err != nil {
			t.Error(err)
		}
		return status(r, 200, string(b)), nil
	})
	return sent
}

func angelKeys(loggedIn bool) testKeys {
	ks := testKeys{"angelone/apiKey": madeUpKey, "angelone/clientCode": "A1234567", "angelone/pin": madeUpPin}
	if loggedIn {
		ks["angelone/token"], ks["angelone/token_expires"] = "eyMADEUPangelJWT0123456789", time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	}
	return ks
}

func TestAngelOneLoginTakesTheDaysCode(t *testing.T) {
	ks := angelKeys(false)
	sent := withAngel(t, ks)
	loginAt(t, ist("2025-12-15 10:00"))
	const code = "739215"
	var exp time.Time
	var err error
	out := logs(func() { exp, err = AngelOneLogin(context.Background(), " 739 215 ") })
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(ist("2025-12-16 00:00")) || ks["angelone/token"] != "eyMADEUPangelJWT0123456789" {
		t.Errorf("until %v: %v", exp, ks["angelone/token_expires"])
	}
	bodies := sent.of("loginByPassword")
	if len(bodies) != 1 || strings.Count(bodies[0], code) != 1 {
		t.Errorf("%d logins", len(bodies))
	}
	kept, _ := json.Marshal(ks)
	if strings.Contains(string(kept), code) {
		t.Error("the code is in the store")
	}
	c := callList()[0]
	if strings.Contains(c.url, code) || strings.Contains(c.url, madeUpPin) || c.headers.Get("X-PrivateKey") != madeUpKey {
		t.Errorf("asked %s", c.url)
	}
	// Nothing of this machine goes along.
	if c.headers.Get("X-MACAddress") != "00:00:00:00:00:00" || c.headers.Get("X-ClientPublicIP") != "127.0.0.1" {
		t.Errorf("sent %v", c.headers)
	}
	// Refused: a 200 that says no, repeating what it was sent.
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 200, `{"status":false,"message":"Invalid totp `+code+` `+madeUpPin+`","errorcode":"AB1050","data":null}`), nil
	})
	var err2 error
	out += logs(func() { _, err2 = AngelOneLogin(context.Background(), code) })
	if err2 == nil {
		t.Error("no error")
	}
	for _, s := range []string{code, madeUpPin, madeUpKey, "eyMADEUP"} {
		noKeyAnywhere(t, s, out, err2)
	}
	for _, bad := range []string{"", "12345", "abcdef", "1234567"} {
		n := len(callList())
		if _, err := AngelOneLogin(context.Background(), bad); err == nil || len(callList()) != n {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestAngelOneComesAfterUpstox(t *testing.T) {
	ks := angelKeys(true)
	ks["upstox/api_key"], ks["upstox/api_secret"] = madeUpKey, madeUpSecret
	ks["upstox/token"], ks["upstox/token_expires"] = madeUpToken, time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	withAngel(t, ks)
	served := func() string {
		t.Helper()
		KeyChanged("upstox")
		ch, err := GetCandles(context.Background(), "NSE:RELIANCE", "1D", 10)
		if err != nil {
			t.Fatal(err)
		}
		if ch.Provider == "Yahoo" && ch.Freshness.Fix == "" {
			t.Error("Yahoo's chart doesn't say what would be better")
		}
		return ch.Provider
	}
	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if got := served(); got != "Upstox" {
		t.Errorf("with both: %s", got)
	}
	if got := ids(ChainFor(INStock, Bars, true)); !slices.Equal(got, []string{"upstox", "angelone", "yahoo"}) {
		t.Errorf("the chain is %v", got)
	}
	ks["upstox/token_expires"] = past
	if got := served(); got != "Angel One" {
		t.Errorf("Upstox's login over: %s", got)
	}
	ks["angelone/token_expires"] = past
	if got := served(); got != "Yahoo" {
		t.Errorf("both over: %s", got)
	}
}

func TestAngelOneCandles(t *testing.T) {
	sent := withAngel(t, angelKeys(true))
	bars, err := angelCandles(context.Background(), "NSE:2885", "1D", 10, 0)
	if err != nil || len(bars) != 2 || bars[1].Time != ymd("2025-12-12").Unix() || bars[1].Close != 1555.5 || bars[1].Volume != 9000000 {
		t.Fatalf("%+v, %v", bars, err)
	}
	var b struct{ Exchange, SymbolToken, Interval, FromDate, ToDate string }
	if json.Unmarshal([]byte(sent.of("getCandleData")[0]), &b); b.Exchange != "NSE" || b.SymbolToken != "2885" || b.Interval != "ONE_DAY" || len(b.FromDate) != 16 {
		t.Errorf("asked %+v", b)
	}
	for _, c := range callList() {
		if c.headers.Get("Authorization") != "Bearer eyMADEUPangelJWT0123456789" || strings.Contains(c.url, "eyMADEUP") {
			t.Errorf("asked %s", c.url)
		}
	}
	q, err := angelQuotes(context.Background(), []string{"NSE:2885"})
	// The change is from the close it sends, exact where its percent (0.94) is rounded.
	if r := q["NSE:2885"]; err != nil || r.Price != 1555.5 || r.PrevClose != 1541 || r.ChangePct != (1555.5-1541)/1541*100 {
		t.Errorf("%+v, %v", q, err)
	}
	// A close that disagrees with the percent (here the day's own, as after the session) isn't taken.
	if r := q["NSE:1594"]; r.Price != 1612.4 || r.PrevClose != 0 || r.ChangePct != 1.2 {
		t.Errorf("a close that disagrees with the percent: %+v", r)
	}
	if syms := symbolsOf(Search(context.Background(), "RELIANCE")); !slices.Contains(syms, "NSE:RELIANCE") || slices.ContainsFunc(syms, func(s string) bool { return strings.Contains(s, "FUT") }) {
		t.Errorf("%v", syms)
	}
	// A session it doesn't know any more is a 200 that says so.
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 200, `{"status":false,"message":"Invalid Token","errorcode":"AG8001","data":""}`), nil
	})
	if _, err := angelCandles(context.Background(), "NSE:2885", "1D", 10, 0); err == nil {
		t.Error("no error")
	}
	if st := KeyStateOf(Lookup("angelone")); st.State != StateRefused {
		t.Errorf("%+v", st)
	}
}
