package providers

// Upstox: the NSE and BSE from an official API, for people with an Upstox account. The user registers an app
// there, which gives a key and a secret, and logs in on Upstox's page once a day; the token that gives ends at
// 03:30 the next morning, and the chain goes on with Yahoo until the next login.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
	"tradecraft/internal/version"
)

const (
	upstoxURL = "https://api.upstox.com"
	// UpstoxRedirect is the address the user registers with their Upstox app. Upstox compares it exactly, so it
	// is fixed; a listener answers there only while a login waits (the server's oauth.go).
	UpstoxRedirect = "http://127.0.0.1:3790/oauth/upstox"
)

func init() {
	Register(&source{
		id: "upstox",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Upstox",
				Serves: []Capability{
					{Class: INStock, Kind: Bars, Fresh: live},
					{Class: INStock, Kind: Quotes, Fresh: live},
					{Class: INStock, Kind: Catalogue},
					{Class: INStock, Kind: Screener, Fresh: live}, // the Nifty 500's quotes
				},
				// 50 a second, 500 a minute and 2,000 per half hour, and a request over any of them is rejected.
				// A window can see a burst and what comes after it, so the two together stay at the published number.
				Limits: []Limit{
					{Per: time.Second, N: 40, Burst: 10, PerKey: true},
					{Per: time.Minute, N: 450, Burst: 50, PerKey: true},
					{Per: 30 * time.Minute, N: 1800, Burst: 200, PerKey: true},
				},
				Terms:       Terms{PersonalOnly: true},
				Interactive: true,
				Rank:        10,
				Hosts:       []string{"api.upstox.com"},
				SignUp:      "https://account.upstox.com/developer/apps",
				Adds:        "Live NSE and BSE prices and bars since 2000, with an Upstox account and a login a day",
			}
		},
		// Upstox's app has the address to send the login back to; it is registered, not a key.
		fields: []KeyField{{Name: "api_key", Label: "API key"}, {Name: "api_secret", Label: "API secret", Secret: true}},
		keySet: func() bool { return loggedIn("upstox") },
		login: &dailyLogin{DailyLogin: DailyLogin{Kind: "browser", Redirect: UpstoxRedirect},
			expires: func() time.Time { return loginExpires("upstox") },
			ask:     "Today's Upstox login is missing or over: log in again"},
		probe: func(ctx context.Context) error {
			_, err := upstoxQuotes(ctx, []string{"NSE_INDEX|Nifty 50"})
			return err
		},
		bars: func(a barsAsk) []link {
			if a.class != INStock {
				return nil
			}
			id := indiaID(a.s)
			return []link{{name: "Upstox", fn: func() ([]series.Candle, error) {
				in, err := catalogues["upstox"].find(a.ctx, id, chartWait)
				if err != nil {
					return nil, err
				}
				if in == nil {
					return nil, fmt.Errorf("Upstox doesn't list %s", id)
				}
				return upstoxCandles(a.ctx, in.Key, a.tf, a.limit, a.end)
			}}}
		},
	})
}

// ---------- the login ----------

// upstoxLogin is the login that waits for its answer: the state sent with it, which the answer must bring
// back. Without it, any page could send the browser to the listener with a code of its own account.
var upstoxLogin struct {
	sync.Mutex
	state string
	until time.Time
}

// UpstoxLoginURL is Upstox's login page for the user's app, for the host's browser only: it has the app's key,
// which Upstox takes nowhere else. A login not finished in ten minutes starts again.
func UpstoxLoginURL() (string, error) {
	key := keyOf("upstox", "api_key")
	if key == "" || keyOf("upstox", "api_secret") == "" {
		return "", badInput("Upstox needs your app's API key and secret first: `tradecraft keys set upstox` adds them")
	}
	b := make([]byte, 24)
	rand.Read(b)
	state := base64.RawURLEncoding.EncodeToString(b)
	upstoxLogin.Lock()
	upstoxLogin.state, upstoxLogin.until = state, time.Now().Add(10*time.Minute)
	upstoxLogin.Unlock()
	return upstoxURL + "/v2/login/authorization/dialog?" + queryOf("response_type", "code", "client_id", key,
		"redirect_uri", UpstoxRedirect, "state", state), nil
}

// upstoxCode is the code in what the user pasted or the listener got: a code, or the address Upstox sent the
// browser to, which must be this login's.
func upstoxCode(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", badInput("Paste the address that Upstox sent your browser to")
	}
	if !strings.Contains(s, "://") {
		return s, nil
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != UpstoxRedirect {
		return "", badInput("That isn't the address Upstox sends a login back to: it starts with %s", UpstoxRedirect)
	}
	q := u.Query()
	upstoxLogin.Lock()
	defer upstoxLogin.Unlock()
	if upstoxLogin.state == "" || !time.Now().Before(upstoxLogin.until) ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(upstoxLogin.state)) != 1 {
		return "", badInput("That address is from another login, or an old one: log in again")
	}
	if q.Get("code") == "" {
		return "", badInput("Upstox didn't let the login through: log in again")
	}
	upstoxLogin.state = "" // once
	return q.Get("code"), nil
}

// UpstoxExchange trades a login's code, or the pasted address that carries it, for the day's token, and keeps
// that in the key store. The caller holds the data folder's lock.
func UpstoxExchange(ctx context.Context, codeOrURL string) (expires time.Time, err error) {
	code, err := upstoxCode(codeOrURL)
	if err != nil {
		return time.Time{}, err
	}
	var j struct {
		AccessToken string `json:"access_token"`
	}
	form := url.Values{"code": {code}, "client_id": {keyOf("upstox", "api_key")}, "client_secret": {keyOf("upstox", "api_secret")},
		"redirect_uri": {UpstoxRedirect}, "grant_type": {"authorization_code"}}
	err = askNew(ctx, keyAsk{id: "upstox", name: "Upstox", what: "login", method: "POST", url: upstoxURL + "/v2/login/authorization/token",
		headers: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, body: []byte(form.Encode()), once: true}, &j)
	if err != nil {
		return time.Time{}, err
	}
	if j.AccessToken == "" {
		return time.Time{}, feedError(0, "Upstox sent no token")
	}
	expires = next0330(loginNow())
	if err := keepLogin("upstox", j.AccessToken, "", expires); err != nil {
		return time.Time{}, fmt.Errorf("the login worked, but it couldn't be kept: %w", err)
	}
	return expires, nil
}

// ---------- requests ----------

// upstox asks path with the day's token.
func upstox(ctx context.Context, out any, path string) error {
	if !loggedIn("upstox") {
		return feedError(401, "Upstox needs today's login")
	}
	return askNew(ctx, keyAsk{id: "upstox", name: "Upstox", what: "login", url: upstoxURL + path,
		headers: map[string]string{"Authorization": "Bearer " + keyOf("upstox", "token")}}, out)
}

// upstoxBases are the bars Upstox serves: its unit and interval, how many days one request may take, and where
// they start. It allows "1 month" up to 15 minutes and "1 quarter" above, and doesn't say how it counts them, so
// the days fit the shortest of each, with the first and the last day in them.
var upstoxBases = map[string]struct {
	path  string
	days  int
	floor time.Time
}{
	"1m":  {"minutes/1", 27, upstoxIntraday},
	"5m":  {"minutes/5", 27, upstoxIntraday},
	"15m": {"minutes/15", 27, upstoxIntraday},
	"30m": {"minutes/30", 88, upstoxIntraday},
	"1h":  {"hours/1", 88, upstoxIntraday},
	"1D":  {"days/1", 3650, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)},
}

var (
	upstoxIntraday = time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC)
	upstoxOrder    = []string{"1m", "5m", "15m", "30m", "1h", "1D"}
)

// upstoxPages is the most requests one chart makes: four years of minutes are 53.
const upstoxPages = 55

// upstoxCandles is up to limit bars of an instrument on tf, the latest, or those that opened before end (UTC
// seconds, 0 for none). It asks a window at a time, back from the newest.
func upstoxCandles(ctx context.Context, key, tf string, limit int, end int64) ([]series.Candle, error) {
	base := series.NativeBase(tf, upstoxOrder)
	if base == "" {
		return nil, fmt.Errorf("Upstox can't build a %s chart", tf)
	}
	b, ratio := upstoxBases[base], ratioFor(tf, base)
	want := min(limit*ratio+ratio, 60000)
	intraday := series.IsIntraday(base)
	var out []series.Candle
	get := func(path string) (int, error) {
		var j struct {
			Data struct{ Candles [][]json.RawMessage }
		}
		if err := upstox(ctx, &j, path); err != nil {
			return 0, err
		}
		n := 0
		for _, row := range j.Data.Candles {
			if c, ok := indiaCandle(row, intraday); ok && (end <= 0 || c.Time < end) {
				out = append(out, c)
				n++
			}
		}
		return n, nil
	}
	path := "/v3/historical-candle/"
	to := endOr(end).In(istZone)
	if end <= 0 {
		// The day that is trading is in an answer of its own.
		if _, err := get(path + "intraday/" + encodeURIComponent(key) + "/" + b.path); err != nil {
			return nil, err
		}
	}
	day := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	for page, empty := 0, 0; page < upstoxPages && len(out) < want; page++ {
		from := day.AddDate(0, 0, -b.days)
		if from.Before(b.floor) {
			from = b.floor
		}
		if day.Before(from) {
			ranOut(ctx)
			break
		}
		n, err := get(path + encodeURIComponent(key) + "/" + b.path + "/" + ymdOf(day) + "/" + ymdOf(from))
		if err != nil {
			return nil, err
		}
		if n == 0 {
			empty++
		} else {
			empty = 0
		}
		if empty == 3 || from.Equal(b.floor) { // before the listing, or before what Upstox keeps
			ranOut(ctx)
			break
		}
		day = from.AddDate(0, 0, -1)
	}
	return finish(ctx, out, base, tf, limit), nil
}

// indiaCandle is a row [time, open, high, low, close, volume, …], as Upstox and Angel One both send bars.
func indiaCandle(row []json.RawMessage, intraday bool) (series.Candle, bool) {
	if len(row) < 6 {
		return series.Candle{}, false
	}
	var at string
	var v [5]float64
	if json.Unmarshal(row[0], &at) != nil {
		return series.Candle{}, false
	}
	for i := range v {
		if json.Unmarshal(row[i+1], &v[i]) != nil {
			return series.Candle{}, false
		}
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return series.Candle{}, false
	}
	sec := t.Unix()
	if !intraday { // the trading date as UTC midnight, like every other source
		t = t.In(istZone)
		sec = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix()
	}
	return series.Candle{Time: sec, Open: v[0], High: v[1], Low: v[2], Close: v[3], Volume: v[4]}, true
}

// upstoxQuotes is the last prices of up to 500 instruments in one request, by their keys.
func upstoxQuotes(ctx context.Context, keys []string) (map[string]Quote, error) {
	out := map[string]Quote{}
	for len(keys) > 0 {
		n := min(500, len(keys))
		var j struct {
			Data map[string]struct {
				Last   float64 `json:"last_price"`
				Key    string  `json:"instrument_token"`
				Volume float64
				Close  float64 `json:"cp"` // the day before's
			}
		}
		if err := upstox(ctx, &j, "/v3/market-quote/ltp?"+queryOf("instrument_key", strings.Join(keys[:n], ","))); err != nil {
			return nil, err
		}
		keys = keys[n:]
		for _, r := range j.Data {
			q := Quote{Price: r.Last, Volume: r.Volume}
			if r.Close != 0 {
				q.ChangePct, q.PrevClose = (r.Last-r.Close)/r.Close*100, r.Close
			}
			out[r.Key] = q
		}
	}
	return out, nil
}

// indiaBatch is a quoteBatches entry of one of India's sources: its catalogue gives the instruments' keys.
func indiaBatch(id string, quotes func(ctx context.Context, keys []string) (map[string]Quote, error)) func(context.Context, []*Symbol, map[string]Quote) {
	return func(ctx context.Context, symbols []*Symbol, out map[string]Quote) {
		ids := map[string][]string{} // by the instrument's key
		var keys []string
		for _, s := range symbols {
			if s == nil || classOf(*s) != INStock {
				continue
			}
			if _, done := out[s.ID]; done {
				continue
			}
			if in, _ := catalogues[id].find(ctx, indiaID(*s), quotesWait); in != nil {
				if ids[in.Key] == nil {
					keys = append(keys, in.Key)
				}
				ids[in.Key] = append(ids[in.Key], s.ID)
			}
		}
		if len(keys) == 0 {
			return
		}
		got, err := quotes(ctx, keys)
		if err != nil {
			return // the next source, or each symbol's own chart
		}
		for k, q := range got {
			for _, sid := range ids[k] {
				out[sid] = q
			}
		}
	}
}

// ---------- India's symbols ----------

// indiaIndices are the indices that have a name of their own on Yahoo.
var indiaIndices = map[string]string{"NSE:NIFTY": "^NSEI", "NSE:BANKNIFTY": "^NSEBANK", "BSE:SENSEX": "^BSESN"}

// yahooThousands is whether Yahoo counts the volume of its symbol y in thousands of shares, as it does for
// India's indices: ^NSEI's day of 15 Dec 2026 came as 267900 where tradingview.com has 267.88 M, ^BSESN's as
// 12200 against 12.17 M and ^NSEBANK's as 241500 against 241.49 M, and likewise on each day of 2 to 15 Dec,
// on the weeks and on the months. Its stocks' volume is in shares.
func yahooThousands(y string) bool {
	for _, index := range indiaIndices {
		if y == index {
			return true
		}
	}
	return false
}

// isIndia is whether s is listed on the NSE or the BSE, by its own name or by Yahoo's.
func isIndia(s Symbol) bool {
	return s.Exchange == "NSE" || s.Exchange == "BSE" || s.Exchange == "YAHOO" && indiaID(s) != s.ID
}

// indiaID is s as NSE:X or BSE:X: YAHOO:TCS.NS is NSE:TCS. Another exchange's symbol is returned as it is.
func indiaID(s Symbol) string {
	if s.Exchange != "YAHOO" {
		return s.ID
	}
	if t, ok := strings.CutSuffix(s.Ticker, ".NS"); ok {
		return "NSE:" + t
	}
	if t, ok := strings.CutSuffix(s.Ticker, ".BO"); ok {
		return "BSE:" + t
	}
	for id, y := range indiaIndices {
		if y == s.Ticker {
			return id
		}
	}
	return s.ID
}

// yahooIndia is Yahoo's ticker for one of India's symbols.
func yahooIndia(s Symbol) string {
	switch y, index := indiaIndices[s.ID]; {
	case index:
		return y
	case s.Exchange == "NSE":
		return s.Ticker + ".NS"
	case s.Exchange == "BSE":
		return s.Ticker + ".BO"
	}
	return s.Ticker
}

// upstoxInstruments is Upstox's instrument files, refreshed by it every morning: the stocks and the indices of
// both exchanges. They need no key.
func upstoxInstruments(ctx context.Context) ([]Instrument, error) {
	var out []Instrument
	for _, ex := range []string{"NSE", "BSE"} {
		b, err := httpx.Get(ctx, "https://assets.upstox.com/market-quote/instruments/exchange/"+ex+".json.gz", httpx.Headers{"User-Agent": version.UserAgent()})
		if err != nil {
			return nil, err
		}
		if b, err = gunzip(b); err != nil {
			return nil, err
		}
		var rows []struct {
			Segment, Name string
			Type          string `json:"instrument_type"`
			Key           string `json:"instrument_key"`
			Ticker        string `json:"trading_symbol"`
		}
		if json.Unmarshal(b, &rows) != nil {
			return nil, errors.New("Upstox's instrument file isn't JSON")
		}
		for _, r := range rows {
			typ := ""
			switch {
			case r.Segment == ex+"_INDEX":
				typ = "index"
			case r.Segment == ex+"_EQ" && (r.Type == "EQ" || r.Type == "BE" || ex == "BSE" && len(r.Type) <= 2 && r.Type != "F" && r.Type != "G"):
				typ = "stock" // the rest of the segment is bonds
			default:
				continue
			}
			out = append(out, Instrument{Symbol: ex + ":" + strings.ToUpper(strings.ReplaceAll(r.Ticker, " ", "")), Name: r.Name, Type: typ, Key: r.Key})
		}
	}
	return out, nil
}
