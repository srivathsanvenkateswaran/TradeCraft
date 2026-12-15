package providers

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/httpx"
)

// instrumentFiles has the instrument files wait for gate before they answer, and the rest answer as before.
func instrumentFiles(gate func(r *http.Request) error) {
	base := handler
	setHandler(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "/instruments/") {
			if err := gate(r); err != nil {
				return nil, err
			}
		}
		return base(r)
	})
}

// Switching to another symbol during the first download doesn't turn Upstox off.
func TestACancelledChartDoesNotSpoilTheCatalogue(t *testing.T) {
	withUpstox(t, true)
	asked, files := make(chan struct{}, 10), make(chan struct{})
	instrumentFiles(func(r *http.Request) error {
		asked <- struct{}{}
		select {
		case <-files:
			return nil
		case <-r.Context().Done():
			return r.Context().Err()
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { LoadCandles(ctx, "NSE:RELIANCE", "1D", 10); close(done) }()
	<-asked
	cancel()
	<-done
	close(files)
	ch := candles(t, "NSE:RELIANCE", "1D", 10)
	if ch.Provider != "Upstox" || hasNote(ch.Notes, "doesn't list") {
		t.Errorf("from %s, %q", ch.Provider, ch.Notes)
	}
}

// A list that is a day old serves while a new one is fetched, for charts, quotes and a key that changes.
func TestAnOldCatalogueServesWhileANewOneComes(t *testing.T) {
	withUpstox(t, true)
	c := catalogues["upstox"]
	var ahead atomic.Int64
	c.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
	defer func() { c.now = time.Now }()
	candles(t, "NSE:RELIANCE", "1D", 10)
	ahead.Store(int64(25 * time.Hour))
	files := make(chan struct{})
	instrumentFiles(func(*http.Request) error { <-files; return nil })
	httpx.Shared.ForgetPrefix("candles:")
	start := time.Now()
	done := make(chan string, 1)
	go func() {
		ch, _ := GetCandles(context.Background(), "NSE:RELIANCE", "1D", 10)
		GetQuotes(context.Background(), []string{"NSE:RELIANCE"})
		KeyChanged("upstox")
		done <- ch.Provider
	}()
	select {
	case p := <-done:
		if p != "Upstox" || time.Since(start) > time.Second {
			t.Errorf("from %s after %v", p, time.Since(start))
		}
	case <-time.After(3 * time.Second):
		t.Error("the chart waits for the new list")
	}
	close(files)
}

// The files are megabytes: they have longer than a chart's request.
func TestACatalogueHasTimeToLoad(t *testing.T) {
	withUpstox(t, true)
	old := httpx.Timeout
	httpx.Timeout = 100 * time.Millisecond
	defer func() { httpx.Timeout = old }()
	instrumentFiles(func(r *http.Request) error {
		select {
		case <-time.After(250 * time.Millisecond):
			return nil
		case <-r.Context().Done():
			return r.Context().Err()
		}
	})
	if ch := candles(t, "NSE:RELIANCE", "1D", 10); ch.Provider != "Upstox" {
		t.Errorf("from %s, %q", ch.Provider, ch.Notes)
	}
}

// A list that isn't there says so, and not that the symbol isn't on it.
func TestNoCatalogueIsNotAMissingSymbol(t *testing.T) {
	withUpstox(t, true)
	instrumentFiles(func(*http.Request) error { return errors.New("no route") })
	ch := candles(t, "NSE:RELIANCE", "1D", 10)
	if ch.Provider != "Yahoo" || hasNote(ch.Notes, "doesn't list") || !hasNote(ch.Notes, "list of symbols") {
		t.Errorf("from %s, %q", ch.Provider, ch.Notes)
	}
}

// As many requests as the limiter lets through in any window stay at the number each source publishes: a full
// bucket and what refills meanwhile count together.
func TestKeyedLimitsStayAtThePublishedNumbers(t *testing.T) {
	for _, c := range []struct {
		id   string
		keys testKeys
		per  time.Duration
		most int
	}{
		{"tiingo", testKeys{"tiingo/token": madeUpKey}, time.Hour, 50},
		{"finnhub", testKeys{"finnhub/key": madeUpKey}, time.Minute, 60},
		{"finnhub", testKeys{"finnhub/key": madeUpKey}, time.Second, 30},
		{"coingecko", testKeys{"coingecko/key": madeUpKey}, time.Minute, 100},
		{"fred", testKeys{"fred/key": madeUpKey}, time.Minute, 120},
		{"sec", testKeys{"sec/contact": "made-up"}, time.Second, 10},
		{"alpaca", testKeys{"alpaca/keyId": "a", "alpaca/secretKey": "b"}, time.Minute, 200},
		{"massive", testKeys{"massive/apiKey": "a", "massive/plan": "stocks-basic"}, time.Minute, 5},
		{"oanda", testKeys{"oanda/token": "a"}, time.Second, 100},
	} {
		withKeys(t, c.keys)
		KeyChanged(c.id)
		start := time.Unix(1765510200, 0)
		clk := &fakeClock{now: start}
		l := newLimiter(nil, clk)
		var sent []time.Time
		for clk.now.Before(start.Add(3 * c.per)) {
			for l.available(c.id) >= 1 {
				if err := l.Wait(context.Background(), c.id, 1); err != nil {
					t.Fatal(c.id, err)
				}
				sent = append(sent, clk.now)
			}
			clk.now = clk.now.Add(c.per / 500)
		}
		worst := 0
		for i := range sent {
			n := 0
			for _, at := range sent[i:] {
				if at.Sub(sent[i]) < c.per {
					n++
				}
			}
			worst = max(worst, n)
		}
		if worst > c.most || worst < c.most/2 {
			t.Errorf("%s: %d requests within %v, %d published", c.id, worst, c.per, c.most)
		}
	}
	for _, l := range Declared(Lookup("tiingo")).Limits {
		if l.Bytes && l.N > 1_000_000_000 {
			t.Errorf("Tiingo's month is %d bytes, over its gigabyte", l.N)
		}
	}
}

// Angel One says "too often" with a 403 or inside a 200: it rests, and the key isn't called wrong.
func TestAngelOnesRateLimitRestsIt(t *testing.T) {
	for _, a := range []struct {
		code int
		body string
	}{
		{403, "Access denied because of exceeding access rate"},
		{200, `{"status":false,"message":"Too many requests","errorcode":"AB1021","data":null}`},
		{403, `{"status":false,"message":"","errorcode":"AB1021","data":null}`},
		{403, "403 Rate limit exceeded"},
		{403, "Too Many Requests"},
	} {
		withAngel(t, angelKeys(true))
		KeyChanged("angelone")
		setHandler(func(r *http.Request) (*http.Response, error) { return status(r, a.code, a.body), nil })
		for range 3 {
			angelQuotes(context.Background(), []string{"NSE:2885"})
		}
		if st := KeyStateOf(Lookup("angelone")); len(callList()) != 1 || st.State != StateResting {
			t.Errorf("HTTP %d: %d requests, %+v", a.code, len(callList()), st)
		}
	}
	// A 403 that says something else is the plan's, as before.
	withAngel(t, angelKeys(true))
	KeyChanged("angelone")
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 403, "no"), nil })
	if _, err := angelQuotes(context.Background(), []string{"NSE:2885"}); errStatus(err) != 403 {
		t.Errorf("%v", err)
	}
}

// "1 month" of minutes and "1 quarter" above that hold for the shortest of each: February, and the quarter
// that has it.
func TestUpstoxWindowsFitTheShortestMonth(t *testing.T) {
	for base, most := range map[string]int{"1m": 27, "5m": 27, "15m": 27, "30m": 88, "1h": 88} {
		if d := upstoxBases[base].days; d > most {
			t.Errorf("%s: %d days in one request, over %d", base, d, most)
		}
	}
}

// A key is never in a request without TLS: not after a redirect to the same host, not on a next page's link.
func TestAKeyNeverGoesOverPlainHTTP(t *testing.T) {
	plain := func(who string) {
		t.Helper()
		for _, c := range callList() {
			all := c.url
			for _, v := range c.headers {
				all += strings.Join(v, " ")
			}
			if strings.HasPrefix(c.url, "http://") && strings.Contains(all, madeUpKey) {
				t.Errorf("%s: the key went to %s", who, c.url)
			}
		}
	}
	for _, c := range keyCases {
		withKeys(t, c.keys)
		KeyChanged(c.id)
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.URL.Scheme == "http" {
				return status(r, 200, "{}"), nil
			}
			res := status(r, 302, "")
			res.Header.Set("Location", "http://"+r.URL.Host+r.URL.RequestURI())
			return res, nil
		})
		ProbeKey(context.Background(), c.id)
		if c.id == "coingecko" {
			coingeckoMarkets(context.Background(), 1)
		}
		plain(c.id)
	}
	withKeys(t, testKeys{"massive/apiKey": madeUpKey})
	KeyChanged("massive")
	setHandler(func(r *http.Request) (*http.Response, error) {
		return status(r, 200, `{"results":[{"t":1765510200000,"c":1}],"next_url":"http://api.massive.com/v2/next"}`), nil
	})
	polygonCandles(context.Background(), feedConfig().polygon, "AAPL", "1D", 500)
	plain("next_url")
	// And only to the provider's own hosts, whoever asks.
	resetCalls()
	ask(context.Background(), keyAsk{id: "massive", name: "Polygon", url: "https://elsewhere.example/x", headers: map[string]string{"Authorization": madeUpKey}}, nil)
	ask(context.Background(), keyAsk{id: "massive", name: "Polygon", url: "http://api.massive.com/x", headers: map[string]string{"Authorization": madeUpKey}}, nil)
	if n := len(callList()); n != 0 {
		t.Errorf("%d requests went out", n)
	}
}

// The bars before a split are divided by it also when the window ends before the split.
func TestTiingoAdjustsForALaterSplit(t *testing.T) {
	withTiingo(t)
	const rows = `[{"date":"2020-08-28T00:00:00.000Z","open":504,"high":505,"low":498,"close":499.23,"volume":100,"divCash":0,"splitFactor":1},
		{"date":"2020-08-31T00:00:00.000Z","open":127,"high":131,"low":126,"close":129,"volume":400,"divCash":0,"splitFactor":4}]`
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("endDate") != "" && r.URL.Query().Get("endDate") < "2020-08-31" {
			return status(r, 200, rows[:strings.Index(rows, ",\n")]+"]"), nil
		}
		return status(r, 200, rows), nil
	})
	bars, _, splits, err := tiingoDaily(context.Background(), "AAPL", ymd("2020-08-01"), ymd("2020-08-30"))
	if err != nil || len(bars) != 1 || bars[0].Close != 499.23/4 || bars[0].Volume != 400 || len(splits) != 0 {
		t.Errorf("%+v, %v, %v", bars, splits, err)
	}
}

// A host that doesn't answer is left alone for a minute, as it is for the requests without a key.
func TestAKeyedHostThatIsDownRests(t *testing.T) {
	withKeys(t, testKeys{"fred/key": madeUpKey})
	KeyChanged("fred")
	setHandler(func(*http.Request) (*http.Response, error) { return nil, errors.New("no route") })
	for _, q := range []string{"gdp", "cpi", "rates"} {
		fredLookup(context.Background(), q)
	}
	if n := len(callList()); n != 1 {
		t.Errorf("%d requests to a host that is down", n)
	}
	// A test asked for by hand goes out.
	ProbeKey(context.Background(), "fred")
	if n := len(callList()); n != 2 {
		t.Errorf("after the test %d requests", n)
	}
}

// slowKeys is a key store that waits for the user to unlock it.
type slowKeys struct{ wait chan struct{} }

func (k slowKeys) Get(provider, field string) (string, string, bool) {
	if provider == "finnhub" {
		<-k.wait
	}
	return "", "", false
}

// A key store that waits holds up its own provider only, not the limiter of all of them.
func TestASlowKeyStoreHoldsUpNoOtherSource(t *testing.T) {
	withKeys(t, nil)
	k := slowKeys{make(chan struct{})}
	Register(planned{})
	defer unregister("planned")
	SetKeys(k)
	l := newLimiter(nil, newFakeClock())
	first := make(chan struct{})
	go func() { l.Wait(context.Background(), "planned", 1); close(first) }()
	defer func() { close(k.wait); <-first }()
	time.Sleep(20 * time.Millisecond)
	done := make(chan error, 1)
	go func() { done <- l.Wait(context.Background(), "coinbase", 1) }()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("Coinbase waits for Finnhub's key")
	}
}

// planned is a provider whose limits are on a plan that its key says.
type planned struct{}

func (planned) ID() string { return "planned" }
func (planned) Declare(Plan) Declaration {
	KeyValue("finnhub", "key")
	return Declaration{Name: "Planned", Limits: []Limit{{N: 1, Per: time.Second}}}
}
func (planned) Fields() []KeyField          { return nil }
func (planned) Probe(context.Context) error { return nil }

// With the Demo key's month used up, or the key refused or limited, the service without a key answers.
func TestCoinGeckoGoesOnWithoutTheKey(t *testing.T) {
	for name, code := range map[string]int{"the month is used": 200, "refused": 401, "limited": 429} {
		withKeys(t, testKeys{"coingecko/key": madeUpKey})
		KeyChanged("coingecko")
		old := ActiveLimiter()
		u := memUsage()
		SetLimiter(NewLimiter(u))
		if code == 200 {
			u.Add("coingecko", 10000)
		}
		setHandler(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("X-Cg-Demo-Api-Key") != "" {
				return status(r, code, "[]"), nil
			}
			return status(r, 200, `[{"id":"bitcoin","symbol":"btc"}]`), nil
		})
		rows, err := coingeckoMarkets(context.Background(), 1)
		if err != nil || len(rows) != 1 {
			t.Errorf("%s: %d rows, %v", name, len(rows), err)
		}
		SetLimiter(old)
	}
}

// FMP's key is in a header, so no URL has it.
func TestFMPsKeyIsInAHeader(t *testing.T) {
	withFMP(t)
	fmpStatements(context.Background(), "AAPL", "annual")
	c := callList()[0]
	if strings.Contains(c.url, madeUpKey) || c.headers.Get("apikey") != madeUpKey {
		t.Errorf("asked %s with %v", c.url, c.headers)
	}
}

// An answer to the old key says nothing of the new one.
func TestAnAnswerToTheOldKeyIsDropped(t *testing.T) {
	ks := testKeys{"finnhub/key": "old"}
	withKeys(t, ks)
	KeyChanged("finnhub")
	asked, answer := make(chan struct{}), make(chan struct{})
	setHandler(func(r *http.Request) (*http.Response, error) {
		close(asked)
		<-answer
		return status(r, 401, "{}"), nil
	})
	done := make(chan struct{})
	go func() { finnhubQuote(context.Background(), "AAPL"); close(done) }()
	<-asked
	KeyChanged("finnhub")
	close(answer)
	<-done
	if st := KeyStateOf(Lookup("finnhub")); st.State != StateNotTested {
		t.Errorf("the new key is %+v", st)
	}
}

// A pair is found without its separator, and Alpaca's funds are funds.
func TestCatalogueSearchNamesAndTypes(t *testing.T) {
	withUpstox(t, false)
	SetKeys(testKeys{"oanda/token": madeUpKey, "alpaca/keyId": madeUpKey, "alpaca/secretKey": madeUpKey})
	serve(t, map[string]string{
		"/v3/accounts": "oanda/accounts.json",
		"/v3/accounts/101-001-0000001-001/instruments": "oanda/instruments.json",
	})
	base := handler
	setHandler(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/v2/assets" {
			return status(r, 200, `[{"symbol":"SPY","name":"SPDR S&P 500 ETF Trust","tradable":true},{"symbol":"AAPL","name":"Apple Inc. Common Stock","tradable":true},{"symbol":"NFLX","name":"Netflix, Inc. Common Stock","tradable":true}]`), nil
		}
		return base(r)
	})
	if syms := symbolsOf(Search(context.Background(), "EURUSD")); !slices.Contains(syms, "OANDA:EUR_USD") {
		t.Errorf("%v", syms)
	}
	for sym, want := range map[string]string{"SPY": "etf", "AAPL": "stock", "NFLX": "stock"} {
		for _, r := range catalogues["alpaca"].search(context.Background(), sym) {
			if r.Symbol == "US:"+sym && r.Type != want {
				t.Errorf("%s is a %s", sym, r.Type)
			}
		}
	}
}

// The list on the disk is the old key's account's: the new key's own is fetched, though nothing had read it yet.
func TestAChangedKeyDropsTheListOnTheDisk(t *testing.T) {
	withUpstox(t, false)
	SetKeys(testKeys{"oanda/token": madeUpKey})
	serve(t, map[string]string{"/v3/accounts": "oanda/accounts.json", "/v3/accounts/101-001-0000001-001/instruments": "oanda/instruments.json"})
	dir := t.TempDir()
	SetRefCache(dir, true)
	defer SetRefCache("", false)
	c := catalogues["oanda"]
	c.forgetMemory()
	defer c.forgetMemory()
	if err := writeCatalogue(filepath.Join(dir, "oanda.json"), catalogueFile{time.Now(), []Instrument{{Symbol: "OANDA:OLD"}}}); err != nil {
		t.Fatal(err)
	}
	KeyChanged("oanda")
	if in, err := c.find(context.Background(), "OANDA:OLD", chartWait); in != nil || err != nil {
		t.Errorf("the old account's: %v, %v", in, err)
	}
	if in, _ := c.find(context.Background(), "OANDA:EUR_USD", chartWait); in == nil {
		t.Error("the new account's list isn't there")
	}
	c.saving.Lock()
	c.saving.Unlock()
	// A key that only arrived late from the store is the same one: its list stays.
	KeyArrived("oanda")
	if _, err := os.Stat(filepath.Join(dir, "oanda.json")); err != nil {
		t.Error(err)
	}
}
