package providers

// Your own market data keys, optional. The free public sources stay the default; a key you add
// takes over the charts it covers, and the public sources stay behind it as the fallback.
//
// Keys are in the key store (internal/keys, which `tradecraft keys` and /api/sources write), set with SetKeys.
// data/feeds.json, where they were before, is read after it: the app copies it into the store once, and one
// written later keeps working. Each key is only ever sent to its own provider, in a request header, or in its
// URL where the provider takes it nowhere else (FRED, FMP; redact.go). The file:
//
//	{
//	  "alpaca":  { "keyId": "PK...", "secretKey": "...", "feed": "iex" },
//	  "polygon": { "apiKey": "..." },
//	  "oanda":   { "token": "...", "account": "practice" }
//	}
//
//	Alpaca   US stocks. A free Alpaca account gives live prices on the IEX feed ("feed": "sip" if
//	         you pay for Alpaca's full feed).
//	Polygon  US stocks, and CME futures (NQ, MNQ, ES, MES) on a Polygon futures plan. Polygon is
//	         now called Massive; same keys. Live or delayed depends on your Polygon plan: the free
//	         plan is end-of-day only.
//	OANDA    Forex and metals, plus anything your account lists as OANDA:XAU_USD or OANDA:NAS100_USD.
//	         These are OANDA's own prices, not exchange data. "account" is "practice" for a free
//	         demo account's token or "live" for a real account's; each only works on its own server.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

const (
	alpacaURL  = "https://data.alpaca.markets"
	polygonURL = "https://api.massive.com"
)

var oandaHosts = map[string]string{
	"practice": "https://api-fxpractice.oanda.com",
	"live":     "https://api-fxtrade.oanda.com",
}

// FeedsFile is data/feeds.json.
func FeedsFile() string { return filepath.Join(store.DataDir, "feeds.json") }

type alpacaKey struct {
	KeyID     string `json:"keyId"`
	SecretKey string `json:"secretKey"`
	Feed      string `json:"feed"`
}
type polygonKey struct {
	APIKey string `json:"apiKey"`
	// Plan is Massive's plan: "stocks-basic" (the free one) keeps it out of charts (declare_feeds.go); empty,
	// as in a file from before it was asked, charts use it as they always have.
	Plan string `json:"plan"`
}
type oandaKey struct {
	Token   string `json:"token"`
	Account string `json:"account"`
}

type feedCfg struct {
	alpaca  *alpacaKey
	polygon *polygonKey
	oanda   *oandaKey
}

var (
	feedMu   sync.Mutex
	feedMemo struct {
		path  string
		mtime time.Time
		value feedCfg
	}
)

// feedConfig is the keys of Alpaca, Massive and OANDA: the key store's, and data/feeds.json's for a provider
// the store has none of. A provider's key and its settings are taken from one of the two, never mixed.
func feedConfig() feedCfg {
	c := fileFeeds()
	if keySource.Load() == nil {
		return c
	}
	if id, secret := storeKey("alpaca", "keyId"), storeKey("alpaca", "secretKey"); id != "" && secret != "" {
		c.alpaca = &alpacaKey{KeyID: id, SecretKey: secret, Feed: storeKey("alpaca", "feed")}
	}
	if v := storeKey("massive", "apiKey"); v != "" {
		c.polygon = &polygonKey{APIKey: v, Plan: storeKey("massive", "plan")}
	}
	if v := storeKey("oanda", "token"); v != "" {
		c.oanda = &oandaKey{Token: v, Account: storeKey("oanda", "account")}
	}
	return c
}

// fileFeeds re-reads data/feeds.json when it changes, so a key you add works without a restart.
func fileFeeds() feedCfg {
	file := FeedsFile()
	st, err := os.Stat(file)
	if err != nil {
		return feedCfg{}
	}
	feedMu.Lock()
	defer feedMu.Unlock()
	if feedMemo.path == file && st.ModTime().Equal(feedMemo.mtime) {
		return feedMemo.value
	}
	var value feedCfg
	b, err := os.ReadFile(file)
	if err == nil && !json.Valid(b) {
		// Without the decoder's words, which quote a character of the file.
		log.Print("data/feeds.json isn't valid JSON, so the keys in it are off")
	} else if err == nil {
		var top map[string]json.RawMessage
		if json.Unmarshal(b, &top) == nil {
			var a alpacaKey
			if json.Unmarshal(top["alpaca"], &a) == nil && a.KeyID != "" && a.SecretKey != "" {
				value.alpaca = &a
			}
			p := top["polygon"]
			if !truthy(p) {
				p = top["massive"]
			}
			var pk polygonKey
			if json.Unmarshal(p, &pk) == nil && pk.APIKey != "" {
				value.polygon = &pk
			}
			var o oandaKey
			if json.Unmarshal(top["oanda"], &o) == nil && o.Token != "" {
				value.oanda = &o
			}
		}
	}
	feedMemo.path, feedMemo.mtime, feedMemo.value = file, st.ModTime(), value
	return value
}

func oandaHost(k *oandaKey) string {
	if k != nil && k.Account == "live" {
		return oandaHosts["live"]
	}
	return oandaHosts["practice"]
}

func hasOanda() bool { return feedConfig().oanda != nil }

// FeedsConfigured names the keys you've added, never the keys themselves (for /api/health).
func FeedsConfigured() []string {
	c := feedConfig()
	out := []string{}
	if c.alpaca != nil {
		out = append(out, "alpaca")
	}
	if c.polygon != nil {
		out = append(out, "polygon")
	}
	if c.oanda != nil {
		out = append(out, "oanda")
	}
	for _, p := range All() {
		switch p.ID() {
		case "alpaca", "massive", "oanda":
		default:
			if keyPresent(p) {
				out = append(out, p.ID())
			}
		}
	}
	return out
}

func alpacaName(k *alpacaKey) string {
	feed := "iex"
	if k != nil && k.Feed != "" {
		feed = k.Feed
	}
	return "Alpaca (" + strings.ToUpper(feed) + ")"
}

var keyProviderRe = regexp.MustCompile(`^(Alpaca|Polygon|OANDA)\b`)

// isKeyProvider: every name a key provider can show on a chart, so fallback notes can say "your key".
func isKeyProvider(name string) bool { return keyProviderRe.MatchString(name) }

// ---------- requests ----------

type rest struct {
	until  time.Time
	why    string
	status int
}

// resting is every source's rest by provider id but Yahoo's (limit.go). A provider that rate limits or
// refuses the key rests a minute, so every chart on screen doesn't hit it again; the public sources carry
// the charts meanwhile.
var (
	restMu  sync.Mutex
	resting = map[string]rest{}
)

// feedIDs are the key providers' ids by the names their charts show.
var feedIDs = map[string]string{"Alpaca": "alpaca", "Polygon": "massive", "OANDA": "oanda"}

func feedError(status int, msg string) error {
	return &httpx.Error{Msg: RedactText(msg), Status: status, Upstream: true}
}

// getFeed asks a key provider. Keys only ever travel in headers.
func getFeed(ctx context.Context, name, rawURL string, headers map[string]string, out any) error {
	id := feedIDs[name]
	if r, ok := restOf(id, ""); ok {
		return feedError(r.status, r.why)
	}
	l := ActiveLimiter()
	if err := l.Wait(ctx, id, 1); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", name, ctx.Err())
		}
		return err
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, httpx.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return feedError(0, name+" couldn't be reached")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpx.Client.Do(req)
	if err != nil && parent.Err() != nil {
		return fmt.Errorf("%s: %w", name, parent.Err()) // the caller cancelled
	}
	if err != nil {
		return feedError(0, name+" couldn't be reached")
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	l.Observe(id, res.Header, res.StatusCode)
	l.Received(id, len(body))
	if res.StatusCode < 200 || res.StatusCode > 299 {
		if res.StatusCode == 401 {
			noteKey(id, StateRefused, name+" refused your key")
		}
		// Plain words for the chart; the provider's own message stays out of it.
		var why string
		switch res.StatusCode {
		case 401:
			why = name + " refused your key"
		case 403:
			why = "your " + name + " plan doesn't include this"
		case 429:
			why = name + " is rate limiting your key"
		default:
			why = name + " returned an error"
		}
		if res.StatusCode == 401 || res.StatusCode == 429 {
			// A minute, or longer when the provider says so.
			d, ok := retryAfter(res.Header.Get("Retry-After"), time.Now())
			if !ok || d < time.Minute {
				d = time.Minute
			}
			restFor(id, "", time.Now().Add(d), why, res.StatusCode)
		}
		return feedError(res.StatusCode, why)
	}
	if err != nil {
		return feedError(0, name+" couldn't be reached")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s sent a reply that isn't JSON", name)
	}
	noteKey(id, StateWorks, "")
	return nil
}

// ---------- shared ----------

// New York's UTC offset for each day, worked out once per day rather than once per bar.
var nyOffset sync.Map // day -> hours

func nyOffsetHours(sec int64) int64 {
	day := floorDiv(sec, 86400)
	if v, ok := nyOffset.Load(day); ok {
		return v.(int64)
	}
	h := int64(time.Unix(day*86400+12*3600, 0).In(newYork).Hour())
	nyOffset.Store(day, 12-h)
	return 12 - h
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// inUsSession: 09:30 to 16:00 New York, the same session the free sources chart.
func inUsSession(sec int64) bool {
	local := ((sec-nyOffsetHours(sec)*3600)%86400 + 86400) % 86400
	return local >= 34200 && local < 57600
}

// spanDays is how many days want bars of base span, with room for weekends, holidays and a stock's
// 6.5-hour day.
func spanDays(base string, want int) float64 {
	sec := float64(series.MustParseTf(base).Seconds)
	tradingDays := float64(want) * sec / 86400
	if series.IsIntraday(base) {
		tradingDays = float64(want) / (23400 / sec)
	}
	return math.Ceil(tradingDays*1.5) + 5
}

// startFor is the day to ask from for want bars of base that end at end, no earlier than earliest.
func startFor(base string, want int, earliest, end time.Time) string {
	t := end.Add(-time.Duration(spanDays(base, want) * 24 * float64(time.Hour)))
	if t.Before(earliest) {
		t = earliest
	}
	return t.UTC().Format("2006-01-02")
}

// endOr is end (UTC seconds) as a time, or now for 0.
func endOr(end int64) time.Time {
	if end > 0 {
		return time.Unix(end, 0)
	}
	return time.Now()
}

// dayOf: daily bars carry the trading date as UTC midnight, like every other source in the app.
func dayOf(sec int64) int64 { return floorDiv(sec, 86400) * 86400 }

func finish(bars []series.Candle, base, tf string, limit int) []series.Candle {
	sort.SliceStable(bars, func(i, j int) bool { return bars[i].Time < bars[j].Time })
	out := make([]series.Candle, 0, len(bars))
	for _, b := range bars {
		if len(out) == 0 || b.Time > out[len(out)-1].Time {
			out = append(out, b)
		}
	}
	return finishTf(out, base, tf, limit)
}

func parseISO(s string) (int64, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0, false
	}
	return int64(math.Floor(float64(t.UnixMilli()) / 1000)), true
}

// ---------- Alpaca (US stocks) ----------

var alpacaTF = map[string]string{"1m": "1Min", "5m": "5Min", "15m": "15Min", "30m": "30Min", "1D": "1Day"}
var alpacaOrder = []string{"1m", "5m", "15m", "30m", "1D"}

// alpacaCandles is up to limit bars of ticker on tf; with end (UTC seconds, 0 for none), the bars that opened
// before it.
func alpacaCandles(ctx context.Context, k *alpacaKey, ticker, tf string, limit int, end int64) ([]series.Candle, error) {
	if k == nil {
		return nil, errors.New("No Alpaca key is set")
	}
	base := series.NativeBase(tf, alpacaOrder)
	if base == "" {
		return nil, fmt.Errorf("Alpaca can't build a %s chart", tf)
	}
	intraday := series.IsIntraday(base)
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, 60000)
	headers := map[string]string{"APCA-API-KEY-ID": k.KeyID, "APCA-API-SECRET-KEY": k.SecretKey}
	feed := k.Feed
	if feed == "" {
		feed = "iex"
	}
	// Alpaca's bars start in 2016: before that, and from a window that starts there, it has run out. That is
	// the symbol's start only when no other source follows it (loadCandles): a US stock goes on from Yahoo.
	floor := time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC)
	if end > 0 && end <= floor.Unix() {
		ranOut(ctx)
		return nil, nil
	}
	atFloor := end > 0 && startFor(base, want, floor, endOr(end)) == floor.Format("2006-01-02")
	var out []series.Candle
	token := ""
	for page := 0; page < 12 && len(out) < want; page++ {
		q := url.Values{}
		q.Set("symbols", ticker)
		q.Set("timeframe", alpacaTF[base])
		q.Set("start", startFor(base, want, time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC), endOr(end)))
		if end > 0 {
			q.Set("end", time.Unix(end-1, 0).UTC().Format(time.RFC3339)) // Alpaca's end takes a bar that opens at it
		}
		q.Set("limit", "10000")
		q.Set("feed", feed)
		q.Set("adjustment", "split")
		q.Set("sort", "desc")
		if token != "" {
			q.Set("page_token", token)
		}
		var j struct {
			Bars map[string][]struct {
				T string  `json:"t"`
				O float64 `json:"o"`
				H float64 `json:"h"`
				L float64 `json:"l"`
				C float64 `json:"c"`
				V float64 `json:"v"`
			} `json:"bars"`
			NextPageToken string `json:"next_page_token"`
		}
		if err := getFeed(ctx, "Alpaca", alpacaURL+"/v2/stocks/bars?"+q.Encode(), headers, &j); err != nil {
			return nil, err
		}
		for _, b := range j.Bars[ticker] {
			t, _ := parseISO(b.T)
			if intraday && !inUsSession(t) {
				continue
			}
			time := t
			if !intraday {
				time = dayOf(t)
			}
			out = append(out, series.Candle{Time: time, Open: b.O, High: b.H, Low: b.L, Close: b.C, Volume: b.V})
		}
		token = j.NextPageToken
		if token == "" {
			if atFloor {
				ranOut(ctx)
			}
			break
		}
	}
	return finish(out, base, tf, limit), nil
}

// ---------- Polygon / Massive (US stocks) ----------

var polygonTF = map[string]struct {
	mult int
	span string
}{"1m": {1, "minute"}, "5m": {5, "minute"}, "15m": {15, "minute"}, "30m": {30, "minute"}, "1D": {1, "day"}}
var polygonOrder = []string{"1m", "5m", "15m", "30m", "1D"}

// polygonPages follows Polygon's next_url (its own link to the next page; the key goes in the
// header, never the URL). eachRow reports whether it kept the row.
func polygonPages(ctx context.Context, k *polygonKey, firstURL string, want int, eachRow func(json.RawMessage) bool) error {
	headers := map[string]string{"Authorization": "Bearer " + k.APIKey}
	u, n := firstURL, 0
	pu, _ := url.Parse(polygonURL)
	for page := 0; u != "" && page < 6 && n < want; page++ {
		var j struct {
			Results []json.RawMessage `json:"results"`
			NextURL string            `json:"next_url"`
		}
		if err := getFeed(ctx, "Polygon", u, headers, &j); err != nil {
			return err
		}
		for _, r := range j.Results {
			if eachRow(r) {
				n++
			}
		}
		u = ""
		if j.NextURL != "" {
			if nu, err := url.Parse(j.NextURL); err == nil && nu.Host == pu.Host {
				u = j.NextURL
			}
		}
	}
	return nil
}

func polygonCandles(ctx context.Context, k *polygonKey, ticker, tf string, limit int) ([]series.Candle, error) {
	if k == nil {
		return nil, errors.New("No Polygon key is set")
	}
	base := series.NativeBase(tf, polygonOrder)
	if base == "" {
		return nil, fmt.Errorf("Polygon can't build a %s chart", tf)
	}
	intraday := series.IsIntraday(base)
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, 60000)
	p := polygonTF[base]
	from := startFor(base, want, time.Date(2003, 1, 1, 0, 0, 0, 0, time.UTC), time.Now())
	to := time.Now().Add(24 * time.Hour).UTC().Format("2006-01-02")
	var out []series.Candle
	err := polygonPages(ctx, k, fmt.Sprintf("%s/v2/aggs/ticker/%s/range/%d/%s/%s/%s?adjusted=true&sort=desc&limit=50000",
		polygonURL, encodeURIComponent(ticker), p.mult, p.span, from, to), want, func(raw json.RawMessage) bool {
		var r struct {
			T float64 `json:"t"`
			O float64 `json:"o"`
			H float64 `json:"h"`
			L float64 `json:"l"`
			C float64 `json:"c"`
			V float64 `json:"v"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return false
		}
		t := int64(math.Floor(r.T / 1000))
		if intraday && !inUsSession(t) {
			return false
		}
		time := t
		if !intraday {
			time = dayOf(t)
		}
		out = append(out, series.Candle{Time: time, Open: r.O, High: r.H, Low: r.L, Close: r.C, Volume: r.V})
		return true
	})
	if err != nil {
		return nil, err
	}
	return finish(out, base, tf, limit), nil
}

// stockChain is the sources to try before the public ones for a US stock, in this order: the links of the
// US stock chain (chain.go) that ask your own keys.
func stockChain(ctx context.Context, ticker, tf string, limit int, end int64) []link {
	chain := barsChain(barsAsk{ctx: ctx, s: sym("US", ticker), class: USStock, tf: tf, limit: limit, end: end})
	return slices.DeleteFunc(chain, func(l link) bool { return !isKeyProvider(l.name) })
}

// ---------- Polygon / Massive (CME futures) ----------
// Equity index futures expire on the third Friday of March, June, September and December. Trading
// moves to the next contract 8 days before expiry (CME's roll date), so that's when the front contract changes.

const monthCodes = "FGHJKMNQUVXZ"

func thirdFriday(y, m int) time.Time {
	first := int(time.Date(y, time.Month(m+1), 1, 0, 0, 0, 0, time.UTC).Weekday())
	return time.Date(y, time.Month(m+1), 1+((12-first)%7)+14, 13, 30, 0, 0, time.UTC)
}

// frontContract is the CME contract trading as the front month at now ("NQZ6"), "" if none.
func frontContract(root string, now time.Time) string {
	y := now.UTC().Year()
	for k := 0; k < 12; k++ {
		m := 2 + 3*(k%4)
		if k != 0 && k%4 == 0 {
			y++
		}
		if now.Before(thirdFriday(y, m).Add(-8 * 24 * time.Hour)) {
			return root + string(monthCodes[m]) + strconv.Itoa(y%10)
		}
	}
	return ""
}

var futRes = map[string]string{"1m": "1min", "5m": "5min", "15m": "15min", "30m": "30min", "1h": "1hour", "1D": "1session"}
var futResOrder = []string{"1m", "5m", "15m", "30m", "1h", "1D"}

func polygonFuturesCandles(ctx context.Context, k *polygonKey, contract, tf string, limit int) ([]series.Candle, error) {
	if k == nil {
		return nil, errors.New("No Polygon key is set")
	}
	base := series.NativeBase(tf, futResOrder)
	if base == "" {
		return nil, fmt.Errorf("Polygon can't build a %s futures chart", tf)
	}
	intraday := series.IsIntraday(base)
	sec := series.MustParseTf(base).Seconds
	ratio := ratioFor(tf, base)
	want := min(limit*ratio+ratio, 60000)
	// Futures trade about 23 hours a day, 5 days a week.
	var days float64
	if intraday {
		days = math.Ceil(float64(int64(want)*sec)/82800*1.5) + 4
	} else {
		days = math.Ceil(float64(want)*1.5) + 5
	}
	since := time.Now().Add(-time.Duration(days * 24 * float64(time.Hour))).UTC().Format("2006-01-02")
	var out []series.Candle
	err := polygonPages(ctx, k, polygonURL+"/futures/v1/aggs/"+encodeURIComponent(contract)+"?resolution="+futRes[base]+
		"&window_start.gte="+since+"&sort=window_start.desc&limit=50000", want, func(raw json.RawMessage) bool {
		var r struct {
			WindowStart    jnum     `json:"window_start"`
			SessionEndDate string   `json:"session_end_date"`
			Open           float64  `json:"open"`
			High           float64  `json:"high"`
			Low            float64  `json:"low"`
			Close          *float64 `json:"close"`
			Volume         float64  `json:"volume"`
		}
		if json.Unmarshal(raw, &r) != nil {
			return false
		}
		var t int64
		if intraday {
			v := math.Floor(float64(r.WindowStart) / 1e9)
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return false
			}
			t = int64(v)
		} else {
			d, err := time.Parse(time.RFC3339, r.SessionEndDate+"T00:00:00Z")
			if err != nil {
				return false
			}
			t = d.Unix()
		}
		if r.Close == nil {
			return false
		}
		out = append(out, series.Candle{Time: t, Open: r.Open, High: r.High, Low: r.Low, Close: *r.Close, Volume: r.Volume})
		return true
	})
	if err != nil {
		return nil, err
	}
	return finish(out, base, tf, limit), nil
}

// futuresChain is the sources to try before Yahoo's delayed chart for a CME future. The provider
// name carries the contract, so the chart's legend shows which one it is.
func futuresChain(ctx context.Context, root, tf string, limit int) []link {
	k := feedConfig().polygon
	if k == nil {
		return nil
	}
	contract := frontContract(root, time.Now())
	name := contract
	if name == "" {
		name = "null"
	}
	// Only the front contract: its bars before a time aren't the continuous series'.
	return []link{{name: "Polygon " + name, noEnd: true, fn: func() ([]series.Candle, error) { return polygonFuturesCandles(ctx, k, name, tf, limit) }}}
}

// ---------- OANDA (forex, metals, your account's other instruments) ----------

var oandaTF = map[string]string{"1m": "M1", "5m": "M5", "15m": "M15", "30m": "M30", "1h": "H1", "4h": "H4", "1D": "D"}
var oandaOrder = []string{"1m", "5m", "15m", "30m", "1h", "4h", "1D"}

// oandaFloor is 1 Jan 2005, where OANDA's history starts: a forex pair goes on from Yahoo before it
// (loadCandles), an OANDA: symbol stops there.
const oandaFloor = 1104537600

// oandaCandles is up to limit bars of instrument on tf; with end (UTC seconds, 0 for none), the bars that
// opened before it.
func oandaCandles(ctx context.Context, instrument, tf string, limit int, end int64) ([]series.Candle, error) {
	k := feedConfig().oanda
	if k == nil {
		return nil, errors.New("No OANDA token is set")
	}
	base := series.NativeBase(tf, oandaOrder)
	if base == "" {
		return nil, fmt.Errorf("OANDA can't build a %s chart", tf)
	}
	ratio := ratioFor(tf, base)
	if end > 0 && end <= oandaFloor {
		ranOut(ctx)
		return nil, nil
	}
	count := min(limit*ratio+ratio, 5000) // OANDA's most per request
	q := url.Values{}
	q.Set("price", "M")
	q.Set("granularity", oandaTF[base])
	q.Set("count", strconv.Itoa(count))
	if end > 0 {
		q.Set("to", time.Unix(end-1, 0).UTC().Format(time.RFC3339)) // a second before, whether OANDA's to takes a bar at it or not
	}
	// Daily bars start at UTC midnight, like every other source, rather than OANDA's 5pm New York.
	if base == "1D" {
		q.Set("dailyAlignment", "0")
		q.Set("alignmentTimezone", "UTC")
	}
	var j struct {
		Candles []struct {
			Time   string  `json:"time"`
			Volume float64 `json:"volume"`
			Mid    *struct {
				O jnum `json:"o"`
				H jnum `json:"h"`
				L jnum `json:"l"`
				C jnum `json:"c"`
			} `json:"mid"`
		} `json:"candles"`
	}
	if err := getFeed(ctx, "OANDA", oandaHost(k)+"/v3/instruments/"+encodeURIComponent(instrument)+"/candles?"+q.Encode(),
		map[string]string{"Authorization": "Bearer " + k.Token}, &j); err != nil {
		return nil, err
	}
	if end > 0 && len(j.Candles) < count {
		ranOut(ctx) // fewer than asked for before the end: OANDA has no older ones
	}
	out := make([]series.Candle, 0, len(j.Candles))
	for _, c := range j.Candles {
		t, ok := parseISO(c.Time)
		if !ok || c.Mid == nil {
			continue
		}
		out = append(out, series.Candle{Time: t, Open: float64(c.Mid.O), High: float64(c.Mid.H), Low: float64(c.Mid.L), Close: float64(c.Mid.C), Volume: c.Volume})
	}
	return finish(out, base, tf, limit), nil
}

// fxChain puts your OANDA key in front of the public sources for a forex pair or metal: EURUSD is
// EUR_USD there.
func fxChain(ctx context.Context, pair, tf string, limit int, end int64) []link {
	if !hasOanda() {
		return nil
	}
	instrument := pair[:3] + "_" + pair[3:]
	return []link{{name: "OANDA", fn: func() ([]series.Candle, error) { return oandaCandles(ctx, instrument, tf, limit, end) }}}
}

// feedProbes checks each key you added works (for /api/probe).
func feedProbes(ctx context.Context) map[string]func() error {
	out := map[string]func() error{}
	since := time.Now().Add(-10 * 24 * time.Hour).UTC().Format("2006-01-02")
	c := feedConfig()
	if k := c.alpaca; k != nil {
		feed := k.Feed
		if feed == "" {
			feed = "iex"
		}
		out["Alpaca (your key)"] = func() error {
			var v json.RawMessage
			return getFeed(ctx, "Alpaca", alpacaURL+"/v2/stocks/bars?symbols=SPY&timeframe=1Day&limit=1&start="+since+"&feed="+encodeURIComponent(feed),
				map[string]string{"APCA-API-KEY-ID": k.KeyID, "APCA-API-SECRET-KEY": k.SecretKey}, &v)
		}
	}
	if k := c.polygon; k != nil {
		out["Polygon (your key)"] = func() error {
			var v json.RawMessage
			return getFeed(ctx, "Polygon", polygonURL+"/v2/aggs/ticker/SPY/range/1/day/"+since+"/"+time.Now().UTC().Format("2006-01-02")+"?limit=1",
				map[string]string{"Authorization": "Bearer " + k.APIKey}, &v)
		}
	}
	if k := c.oanda; k != nil {
		out["OANDA (your key)"] = func() error {
			var v json.RawMessage
			return getFeed(ctx, "OANDA", oandaHost(k)+"/v3/instruments/EUR_USD/candles?granularity=D&count=1",
				map[string]string{"Authorization": "Bearer " + k.Token}, &v)
		}
	}
	return out
}
