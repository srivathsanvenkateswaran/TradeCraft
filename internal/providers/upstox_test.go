package providers

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/series"
)

const (
	madeUpToken  = "eyMADEUPupstoxTOKEN0123456789abcdefghijklmnop"
	madeUpSecret = "Sx93kdUpstoxSecretMadeUp"
)

// Set has a login keep its token beside the key, as the app's store does.
func (k testKeys) Set(provider string, fields map[string]string) error {
	if k["refuse"] != "" {
		return errors.New("the store refused")
	}
	for f, v := range fields {
		if v == "" {
			delete(k, provider+"/"+f)
		} else {
			k[provider+"/"+f] = v
		}
	}
	return nil
}

// loginAt moves the logins' clock.
func loginAt(t *testing.T, now time.Time) {
	t.Helper()
	old := loginNow
	loginNow = func() time.Time { return now }
	t.Cleanup(func() { loginNow = old })
}

func ist(s string) time.Time {
	v, err := time.ParseInLocation("2006-01-02 15:04", s, istZone)
	if err != nil {
		panic(err)
	}
	return v
}

func gz(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	w.Write(b)
	w.Close()
	return out.String()
}

// withUpstox is an Upstox app's key, with today's login unless the keys are told otherwise.
func withUpstox(t *testing.T, loggedIn bool) testKeys {
	t.Helper()
	ks := testKeys{"upstox/api_key": madeUpKey, "upstox/api_secret": madeUpSecret}
	if loggedIn {
		ks["upstox/token"], ks["upstox/token_expires"] = madeUpToken, time.Now().Add(6*time.Hour).UTC().Format(time.RFC3339)
	}
	withKeys(t, ks)
	for _, c := range catalogues {
		c.forget()
	}
	t.Cleanup(func() {
		for _, c := range catalogues {
			c.forget()
		}
	})
	old := ActiveLimiter()
	SetLimiter(NewLimiter(nil))
	t.Cleanup(func() { SetLimiter(old) })
	nse, bse := gz(t, "upstox/nse.json"), gz(t, "upstox/bse.json")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(name)))
		if err != nil {
			t.Error(err)
		}
		return string(b)
	}
	setHandler(func(r *http.Request) (*http.Response, error) {
		p := r.URL.Path
		switch {
		case strings.HasSuffix(p, "/NSE.json.gz"):
			return status(r, 200, nse), nil
		case strings.HasSuffix(p, "/BSE.json.gz"):
			return status(r, 200, bse), nil
		case strings.HasPrefix(p, "/v3/historical-candle/intraday/"):
			return status(r, 200, `{"status":"success","data":{"candles":[]}}`), nil
		case strings.Contains(p, "/minutes/"), strings.Contains(p, "/hours/"):
			return status(r, 200, read("upstox/candles-1m.json")), nil
		case strings.Contains(p, "/days/"):
			return status(r, 200, read("upstox/candles-1d.json")), nil
		case p == "/v3/market-quote/ltp":
			return status(r, 200, read("upstox/ltp.json")), nil
		case p == "/v2/login/authorization/token":
			return status(r, 200, read("upstox/token.json")), nil
		case strings.HasPrefix(p, "/v8/finance/chart/"):
			return status(r, 200, `{"chart":{"result":[{"meta":{},"timestamp":[1765510200,1765769400],"indicators":{"quote":[{"open":[1,2],"high":[1,2],"low":[1,2],"close":[1,2],"volume":[1,2]}]}}]}}`), nil
		}
		return status(r, 404, "{}"), nil
	})
	return ks
}

func TestUpstoxLoginURL(t *testing.T) {
	withUpstox(t, false)
	u, err := UpstoxLoginURL()
	if err != nil {
		t.Fatal(err)
	}
	p, _ := url.Parse(u)
	q := p.Query()
	if p.Host != "api.upstox.com" || p.Path != "/v2/login/authorization/dialog" || q.Get("client_id") != madeUpKey ||
		q.Get("redirect_uri") != UpstoxRedirect || q.Get("response_type") != "code" || len(q.Get("state")) < 20 {
		t.Errorf("%s", u)
	}
	if strings.Contains(u, madeUpSecret) {
		t.Error("the secret is in the address")
	}
	again, _ := UpstoxLoginURL()
	if again == u {
		t.Error("two logins have one state")
	}
	withKeys(t, testKeys{})
	if _, err := UpstoxLoginURL(); err == nil {
		t.Error("a login without an app's key")
	}
}

func TestUpstoxExchangeTakesACode(t *testing.T) {
	ks := withUpstox(t, false)
	loginAt(t, ist("2025-12-15 10:00"))
	exp, err := UpstoxExchange(context.Background(), " the-code ")
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(ist("2025-12-16 03:30")) || ks["upstox/token"] != madeUpToken || ks["upstox/token_expires"] != "2025-12-15T22:00:00Z" {
		t.Errorf("until %v, %v", exp, ks["upstox/token_expires"])
	}
	c := callList()[0]
	if c.url != "https://api.upstox.com/v2/login/authorization/token" {
		t.Errorf("asked %s", c.url)
	}
}

func TestUpstoxExchangeTakesThePastedAddress(t *testing.T) {
	ks := withUpstox(t, false)
	loginAt(t, ist("2025-12-15 10:00"))
	u, _ := UpstoxLoginURL()
	p, _ := url.Parse(u)
	state := p.Query().Get("state")
	// Somebody else's login, as a page that sends the browser to the listener would start.
	if _, err := UpstoxExchange(context.Background(), UpstoxRedirect+"?code=abc&state=not-ours"); err == nil || len(callList()) != 0 {
		t.Fatalf("another login's address: %v, asked %v", err, callList())
	}
	if _, err := UpstoxExchange(context.Background(), UpstoxRedirect+"?code=abc"); err == nil {
		t.Error("an address without a state")
	}
	if _, err := UpstoxExchange(context.Background(), UpstoxRedirect+"?code=abc&state="+state); err != nil {
		t.Fatal(err)
	}
	if ks["upstox/token"] != madeUpToken {
		t.Error("no token")
	}
	// Once.
	if _, err := UpstoxExchange(context.Background(), UpstoxRedirect+"?code=abc&state="+state); err == nil {
		t.Error("the address worked twice")
	}
	for _, bad := range []string{"", "https://evil.example/?code=abc&state=" + state, UpstoxRedirect + "?error=access_denied&state=" + state} {
		if _, err := UpstoxExchange(context.Background(), bad); err == nil || strings.Contains(err.Error(), state) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// The code and the token are in no error and no log, and a store that refuses says that the login isn't kept.
func TestUpstoxExchangeSaysNoSecret(t *testing.T) {
	ks := withUpstox(t, false)
	ks["refuse"] = "yes"
	var err error
	out := logs(func() { _, err = UpstoxExchange(context.Background(), "the-secret-code") })
	if err == nil {
		t.Fatal("no error")
	}
	delete(ks, "refuse")
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 401, `{"errors":[{"message":"the-secret-code `+madeUpSecret+`"}]}`), nil
	})
	_, err2 := UpstoxExchange(context.Background(), "the-secret-code")
	if err2 == nil {
		t.Fatal("no error")
	}
	for _, s := range []string{"the-secret-code", madeUpSecret, madeUpToken, madeUpKey} {
		noKeyAnywhere(t, s, out, err, err2)
	}
	if _, resting := restOf("upstox", ""); resting {
		t.Error("a wrong code rests Upstox")
	}
}

func TestUpstoxTokenExpiresAt0330IST(t *testing.T) {
	for now, want := range map[string]string{
		"2025-12-15 10:00": "2025-12-16 03:30",
		"2025-12-15 03:29": "2025-12-15 03:30",
		"2025-12-15 03:30": "2025-12-16 03:30",
		"2025-12-15 23:59": "2025-12-16 03:30",
	} {
		if got := next0330(ist(now)); !got.Equal(ist(want)) {
			t.Errorf("at %s: %v, want %s", now, got, want)
		}
	}
	ks := withUpstox(t, true)
	if st := KeyStateOf(Lookup("upstox")); st.State != StateNotTested || st.Login.IsZero() {
		t.Errorf("logged in: %+v", st)
	}
	ks["upstox/token_expires"] = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	if st := KeyStateOf(Lookup("upstox")); st.State != StateExpired || st.Message == "" {
		t.Errorf("after 03:30: %+v", st)
	}
	if keyed(Lookup("upstox")) {
		t.Error("an expired login is asked")
	}
}

func TestAnExpiredUpstoxTokenFallsBack(t *testing.T) {
	ks := withUpstox(t, true)
	ch, err := GetCandles(context.Background(), "NSE:RELIANCE", "1D", 10)
	if err != nil || ch.Provider != "Upstox" || ch.Freshness.Kind != series.Live || len(ch.Candles) != 2 {
		t.Fatalf("%+v, %v", ch, err)
	}
	ks["upstox/token_expires"] = time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	KeyChanged("upstox")
	ch, err = GetCandles(context.Background(), "NSE:RELIANCE", "1D", 10)
	if err != nil || ch.Provider != "Yahoo" || ch.Freshness.Fix != "upstox" {
		t.Fatalf("%+v, %v", ch, err)
	}
	if !strings.Contains(strings.Join(ch.Notes, " "), "Upstox login") {
		t.Errorf("the notes are %q", ch.Notes)
	}
	last := callList()[len(callList())-1]
	if !strings.Contains(last.url, "/RELIANCE.NS?") {
		t.Errorf("Yahoo was asked %s", last.url)
	}
}

// Yahoo serves NSE: and BSE: symbols under its own names, without a key too; the old YAHOO: names go to Upstox
// when it is there.
func TestIndiasSymbols(t *testing.T) {
	for id, want := range map[string]string{"NSE:RELIANCE": "RELIANCE.NS", "BSE:RELIANCE": "RELIANCE.BO", "NSE:NIFTY": "^NSEI",
		"NSE:BANKNIFTY": "^NSEBANK", "BSE:SENSEX": "^BSESN", "NSE:M&M": "M&M.NS", "YAHOO:TCS.NS": "TCS.NS"} {
		s, err := Resolve(context.Background(), id)
		if err != nil || classOf(s) != INStock {
			t.Errorf("%s: %+v, %v", id, s, err)
		} else if got := yahooIndia(s); got != want {
			t.Errorf("%s is %s on Yahoo, want %s", id, got, want)
		}
	}
	withUpstox(t, true)
	if ch, err := GetCandles(context.Background(), "YAHOO:RELIANCE.NS", "1D", 10); err != nil || ch.Provider != "Upstox" {
		t.Errorf("%+v, %v", ch, err)
	}
	if got := ids(ChainFor(INStock, Bars, true)); !slices.Equal(got, []string{"upstox", "yahoo"}) {
		t.Errorf("the chain is %v", got)
	}
}

func TestUpstoxCandlesPageByItsWindows(t *testing.T) {
	withUpstox(t, true)
	upstoxCandles(context.Background(), "NSE_EQ|INE002A01018", "1m", 50000, 0)
	upstoxCandles(context.Background(), "NSE_EQ|INE002A01018", "1h", 5000, 0)
	upstoxCandles(context.Background(), "NSE_EQ|INE002A01018", "1D", 6000, 0)
	seen := map[string]int{}
	for _, c := range callList() {
		u, _ := url.Parse(c.url)
		parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
		if strings.Contains(c.url, "/intraday/") {
			continue
		}
		// v3/historical-candle/{key}/{unit}/{interval}/{to}/{from}
		unit, to, from := parts[3], ymd(parts[5]), ymd(parts[6])
		most := map[string]time.Duration{"minutes": 31, "hours": 92, "days": 3660}[unit] * 24 * time.Hour
		if d := to.Sub(from); d < 0 || d > most {
			t.Errorf("%s: %v in one request", unit, d)
		}
		if floor := map[string]string{"minutes": "2022-01-01", "hours": "2022-01-01", "days": "2000-01-01"}[unit]; from.Before(ymd(floor)) {
			t.Errorf("%s: asked from %s", unit, parts[6])
		}
		if parts[2] != "NSE_EQ%7CINE002A01018" {
			t.Errorf("the instrument is %s", parts[2])
		}
		if c.headers.Get("Authorization") != "Bearer "+madeUpToken || strings.Contains(c.url, madeUpToken) {
			t.Errorf("asked %s", c.url)
		}
		seen[unit]++
	}
	if seen["minutes"] < 3 || seen["hours"] < 3 || seen["days"] < 2 {
		t.Errorf("requests by unit: %v", seen)
	}
	// Bars before a time, and the trading day as UTC midnight, as every other source has it.
	bars, err := upstoxCandles(context.Background(), "NSE_EQ|INE002A01018", "1D", 1, ymd("2025-12-12").Unix())
	if err != nil || len(bars) != 1 || bars[0].Time != ymd("2025-12-11").Unix() || bars[0].Close != 1541 {
		t.Errorf("%+v, %v", bars, err)
	}
}

func TestUpstoxLimitsAllWindows(t *testing.T) {
	withUpstox(t, true)
	published := map[time.Duration]int{time.Second: 50, time.Minute: 500, 30 * time.Minute: 2000}
	d := Declared(Lookup("upstox"))
	if len(d.Limits) != 3 {
		t.Fatalf("%+v", d.Limits)
	}
	// As many as the limiter lets through in any window is never over the published number: Upstox rejects a
	// request over any of the three.
	c := &fakeClock{now: time.Unix(1765510200, 0)}
	l := newLimiter(nil, c)
	var sent []time.Time
	for c.now.Before(time.Unix(1765510200, 0).Add(40 * time.Minute)) {
		for l.available("upstox") >= 1 {
			if err := l.Wait(context.Background(), "upstox", 1); err != nil {
				t.Fatal(err)
			}
			sent = append(sent, c.now)
		}
		c.now = c.now.Add(50 * time.Millisecond)
	}
	for per, most := range published {
		for i := range sent {
			n := 0
			for _, at := range sent[i:] {
				if at.Sub(sent[i]) >= per {
					break
				}
				n++
			}
			if n > most {
				t.Fatalf("%d requests within %v, %d allowed", n, per, most)
			}
		}
	}
	if len(sent) < 2000 {
		t.Errorf("only %d requests in 40 minutes", len(sent))
	}
}

func TestUpstoxQuotes(t *testing.T) {
	withUpstox(t, true)
	q := GetQuotes(context.Background(), []string{"NSE:RELIANCE", "NSE:NIFTY"})
	if r := q["NSE:RELIANCE"]; r.Price != 1555.5 || r.Volume != 9000000 || r.ChangePct < 0.94 || r.ChangePct > 0.95 {
		t.Errorf("%+v", r)
	}
	if r := q["NSE:NIFTY"]; r.Price != 26046.95 {
		t.Errorf("%+v", r)
	}
	n := 0
	for _, c := range callList() {
		if strings.Contains(c.url, "market-quote/ltp") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d quote requests for two symbols", n)
	}
}
