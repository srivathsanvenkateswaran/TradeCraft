// Package providers is market data from free, keyless public sources, each with fallbacks.
// Keys you add yourself (data/feeds.json, see feeds.go) go in front of them. Port of
// quant-terminal/lib/providers.js and lib/feeds.js.
//
//	Crypto  BINANCE:BTCUSDT   Binance -> Binance market-data mirror -> Binance.US -> Coinbase -> Kraken
//	Perps   BINANCE:BTCUSDT.P Binance USD-M futures -> Bybit linear perpetuals
//	        BYBIT:BTCUSDT.P   Bybit linear perpetuals only
//	        BLOFIN:BTCUSDT.P  BloFin perpetuals only
//	Stocks  US:AAPL           Your Alpaca / Polygon key -> Yahoo (when it isn't rate limiting you) -> Nasdaq
//	Forex   FX:EURUSD         Your OANDA key -> Yahoo -> Kraken
//	OANDA   OANDA:XAU_USD     Your OANDA key only (any instrument your account lists)
//	Futures CME:NQ1!          Your Polygon key (data/feeds.json) -> Yahoo, about 10 minutes delayed
//	Global  YAHOO:^FTSE       Yahoo only (indices, futures, non-US stocks)
//	Deriv   DERIV:R_75        Deriv's public feed (synthetic indices, its forex, metals and OTC indices)
//
// Symbols are "EXCHANGE:TICKER" strings, like TradingView's. Resolve turns what a person types
// ("btc", "aapl", "eurusd", "VOD.L") into one.
package providers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// yahooHeaders: Yahoo answers 429 to any full browser User-Agent (seen 15 Oct 2026) but 200 to a bare one.
var yahooHeaders = httpx.Headers{"User-Agent": "Mozilla/5.0"}

// NQ are the headers Nasdaq's API wants (market-info uses them too).
var NQ = httpx.Headers{"Origin": "https://www.nasdaq.com", "Referer": "https://www.nasdaq.com/"}

var fiat = []string{"USD", "EUR", "GBP", "JPY", "CHF", "CAD", "AUD", "NZD"}

func isFiat(s string) bool {
	for _, f := range fiat {
		if f == s {
			return true
		}
	}
	return false
}

// metal is a spot metal quoted like forex (XAUUSD). Yahoo's futures first; gold falls back to
// PAXG, a token backed one-to-one by gold, so the chart still loads when Yahoo is rate limiting.
type metal struct{ name, word, yahoo, token string }

var metals = map[string]metal{
	"XAUUSD": {"Gold / USD", "GOLD", "GC=F", "PAXG"},
	"XAGUSD": {"Silver / USD", "SILVER", "SI=F", ""},
}
var metalOrder = []string{"XAUUSD", "XAGUSD"}

// Future is a CME equity index future charted as a continuous front month (NQ1!). The public
// chart is Yahoo's, about 10 minutes behind; your own Polygon key charts the live contract.
type Future struct{ Name, Yahoo string }

// Futures lists the CME roots TradeCraft charts.
var Futures = map[string]Future{
	"NQ":  {"E-mini Nasdaq-100 futures", "NQ=F"},
	"MNQ": {"Micro E-mini Nasdaq-100 futures", "MNQ=F"},
	"ES":  {"E-mini S&P 500 futures", "ES=F"},
	"MES": {"Micro E-mini S&P 500 futures", "MES=F"},
}
var futureOrder = []string{"NQ", "MNQ", "ES", "MES"}

var majorCrypto = map[string]bool{}

func init() {
	for _, c := range []string{"BTC", "ETH", "SOL", "XRP", "BNB", "DOGE", "ADA", "AVAX", "LINK", "DOT", "LTC", "BCH", "TRX", "XLM", "ATOM", "UNI", "NEAR", "APT", "ARB", "OP", "SUI", "PEPE", "SHIB", "AAVE", "ETC", "FIL", "HBAR", "ICP", "INJ", "TON", "XMR", "ZEC", "HYPE"} {
		majorCrypto[c] = true
	}
}

// FixtureDir holds the offline fixtures (QT_OFFLINE=1). The server points it at the project
// root's copy; the default works from the project root.
var FixtureDir = filepath.Join("quant-terminal", "test", "fixtures")

// ---------- health ----------

// HealthEntry is one provider's last outcome, shown under /api/health "providers".
type HealthEntry struct {
	OK    bool   `json:"ok"`
	At    string `json:"at"`
	Error string `json:"error,omitempty"`
	// Resting is when a source that is resting comes back, and RestingWhy why it rests (limit.go).
	Resting    string `json:"resting,omitempty"`
	RestingWhy string `json:"restingWhy,omitempty"`
	// RestingHosts are the hosts that rest one by one, while the source itself doesn't (Binance's); nil for
	// none. A pointer, so that entries can be compared.
	RestingHosts *[]RestingHost `json:"restingHosts,omitempty"`
}

// RestingHost is one host of a source that rests, until when and why.
type RestingHost struct {
	Host  string `json:"host"`
	Until string `json:"until"`
	Why   string `json:"why"`
}

var (
	healthMu sync.Mutex
	health   = map[string]HealthEntry{}
)

func isoNow() string { return isoTime(time.Now()) }

func isoTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

func mark(name string, ok bool, err error) {
	if err != nil && isCancel(err) {
		return // the caller cancelled; that says nothing about the provider
	}
	e := HealthEntry{OK: ok, At: isoNow()}
	if err != nil {
		e.Error = jsSlice(RedactText(err.Error()), 200)
	}
	healthMu.Lock()
	health[name] = e
	healthMu.Unlock()
}

// Health is a copy of every provider's last outcome.
func Health() map[string]HealthEntry {
	healthMu.Lock()
	defer healthMu.Unlock()
	out := make(map[string]HealthEntry, len(health))
	for k, v := range health {
		out[k] = v
	}
	// A resting source says until when, whether or not it was asked since.
	for _, r := range Resting() {
		e, ok := out[r.Source]
		if !ok {
			// Nothing it was asked for has failed, as far as anybody recorded. A host alone, or a source that is
			// only part of another's link (Binance.US), isn't a source failing: the link's own entry says that.
			p := lookup(r.Source)
			e = HealthEntry{OK: r.Host != "" || p != nil && declared(p).Within != "", At: isoNow()}
		}
		if r.Host != "" {
			if e.RestingHosts == nil {
				e.RestingHosts = new([]RestingHost)
			}
			*e.RestingHosts = append(*e.RestingHosts, RestingHost{r.Host, isoTime(r.Until), r.Why})
		} else {
			e.Resting, e.RestingWhy = isoTime(r.Until), r.Why
		}
		out[r.Source] = e
	}
	return out
}

// ---------- errors ----------

// badInput is a 400: the request itself is wrong.
func badInput(format string, a ...any) error {
	return &httpx.Error{Msg: fmt.Sprintf(format, a...), Status: 400}
}

// statusError is a non-upstream error with an HTTP status the server passes on.
func statusError(status int, msg string) error { return &httpx.Error{Msg: msg, Status: status} }

func errStatus(err error) int { return httpx.StatusOf(err) }

func isUpstream(err error) bool {
	var e *httpx.Error
	return errors.As(err, &e) && e.Upstream
}

// ---------- plumbing ----------

// detach keeps upstream work going when the browser that asked goes away: the result is shared
// through the cache, and a cancelled request must not mark a host as down.
func detach(ctx context.Context) context.Context { return context.WithoutCancel(ctx) }

func getJSON(ctx context.Context, url string, headers httpx.Headers, out any) error {
	return httpx.GetJSON(ctx, url, headers, out)
}

func cached[T any](key string, ttl time.Duration, fn func() (T, error)) (T, error) {
	return httpx.Cached(httpx.Shared, key, ttl, fn)
}

func fixture(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(FixtureDir, name))
}

func ttlFor(tf string) time.Duration {
	s := series.MustParseTf(tf).Seconds
	switch {
	case s < 60:
		return 1500 * time.Millisecond
	case s < 3600:
		return 4 * time.Second
	case s < 86400:
		return 15 * time.Second
	}
	return time.Minute
}

// dedupe keeps ascending bars, a repeated time replacing the bar before it.
func dedupe(bars []series.Candle) []series.Candle {
	out := bars[:0:0]
	if len(bars) > 0 {
		out = make([]series.Candle, 0, len(bars))
	}
	for _, b := range bars {
		if n := len(out); n > 0 && b.Time <= out[n-1].Time {
			if b.Time == out[n-1].Time {
				out[n-1] = b
			}
			continue
		}
		out = append(out, b)
	}
	return out
}

// last returns the final n bars (slice(-n)).
func last(bars []series.Candle, n int) []series.Candle {
	if n <= 0 {
		return bars[:0]
	}
	if len(bars) > n {
		return bars[len(bars)-n:]
	}
	return bars
}

// finishTf is `base === tf ? out.slice(-limit) : resample(out, tf).slice(-limit)`.
func finishTf(out []series.Candle, base, tf string, limit int) []series.Candle {
	if base == tf {
		return last(out, limit)
	}
	return last(series.Resample(out, series.MustParseTf(tf)), limit)
}

// ratioFor is max(1, round(tf seconds / base seconds)).
func ratioFor(tf, base string) int {
	r := int(float64(series.MustParseTf(tf).Seconds)/float64(series.MustParseTf(base).Seconds) + 0.5)
	if r < 1 {
		return 1
	}
	return r
}

// joinPages joins pages fetched newest first into one ascending slice.
func joinPages(pages [][]series.Candle) []series.Candle {
	n := 0
	for _, p := range pages {
		n += len(p)
	}
	out := make([]series.Candle, 0, n)
	for i := len(pages) - 1; i >= 0; i-- {
		out = append(out, pages[i]...)
	}
	return out
}
