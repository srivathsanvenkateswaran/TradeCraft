package providers

// Angel One's SmartAPI: the NSE and BSE for people with an Angel One account, after Upstox. It logs in with the
// account's client code and PIN and the code that the user's authenticator app shows, once a day. TradeCraft
// sends that code once and keeps it nowhere, and never asks for the seed it is made from.
//
// The limits are from forum posts, not from Angel One's documentation (the data design).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
	"tradecraft/internal/version"
)

const angelURL = "https://apiconnect.angelone.in"

func init() {
	Register(&source{
		id: "angelone",
		declare: func(Plan) Declaration {
			return Declaration{
				Name: "Angel One",
				Serves: []Capability{
					{Class: INStock, Kind: Bars, Fresh: live},
					{Class: INStock, Kind: Quotes, Fresh: live},
					{Class: INStock, Kind: Catalogue},
					{Class: INStock, Kind: Screener, Fresh: live}, // the Nifty 500's quotes
				},
				// Reported, not confirmed: 3 a second, 180 a minute, 5,000 an hour. A burst and what follows it
				// stay at those together, as for Upstox.
				Limits: []Limit{
					{Per: time.Second, N: 2, Burst: 1, PerKey: true},
					{Per: time.Minute, N: 150, Burst: 30, PerKey: true},
					{Per: time.Hour, N: 4500, Burst: 500, PerKey: true},
				},
				Terms:       Terms{PersonalOnly: true},
				Interactive: true,
				Rank:        20,
				Hosts:       []string{"apiconnect.angelone.in"},
				SignUp:      "https://smartapi.angelone.in/signup",
				Adds:        "Live NSE and BSE prices and bars, with an Angel One account and a code a day",
			}
		},
		fields: []KeyField{{Name: "apiKey", Label: "API key", Secret: true}, {Name: "clientCode", Label: "Client code"},
			{Name: "pin", Label: "PIN", Secret: true}},
		keySet: func() bool { return loggedIn("angelone") },
		login: &dailyLogin{DailyLogin: DailyLogin{Kind: "code"},
			expires: func() time.Time { return loginExpires("angelone") },
			ask:     "Today's Angel One login is missing or over: log in with today's code"},
		probe: func(ctx context.Context) error {
			return angel(ctx, nil, "/market/v1/quote", map[string]any{"mode": "LTP", "exchangeTokens": map[string][]string{"NSE": {"99926000"}}})
		},
		bars: func(a barsAsk) []link {
			if a.class != INStock {
				return nil
			}
			id := indiaID(a.s)
			return []link{{name: "Angel One", fn: func() ([]series.Candle, error) {
				in, err := catalogues["angelone"].find(a.ctx, id, chartWait)
				if err != nil {
					return nil, err
				}
				if in == nil {
					return nil, fmt.Errorf("Angel One doesn't list %s", id)
				}
				return angelCandles(a.ctx, in.Key, a.tf, a.limit, a.end)
			}}}
		},
	})
}

// angelHeaders are what SmartAPI asks of every request. It wants the client's addresses and its network card's
// number too: nothing of this machine is sent, so they say nothing.
func angelHeaders() map[string]string {
	return map[string]string{"Content-Type": "application/json", "X-UserType": "USER", "X-SourceID": "WEB",
		"X-ClientLocalIP": "127.0.0.1", "X-ClientPublicIP": "127.0.0.1", "X-MACAddress": "00:00:00:00:00:00",
		"X-PrivateKey": keyOf("angelone", "apiKey")}
}

// angelSays reads a refusal out of a 200: SmartAPI answers {"status": false, "errorcode": "AG8001"}. Asked too
// often it says AB1021, in a 200 or a 403, or answers a 403 with a sentence about the rate.
func angelSays(status int, body []byte) int {
	var j struct {
		Status    *bool
		ErrorCode string
	}
	isJSON := json.Unmarshal(body, &j) == nil
	if isJSON && j.ErrorCode == "AB1021" {
		return 429
	}
	if status == 403 {
		text := strings.ToLower(string(body))
		for _, often := range []string{"access rate", "rate limit", "too many requests"} {
			if strings.Contains(text, often) {
				return 429
			}
		}
	}
	if status < 200 || status > 299 || !isJSON || j.Status == nil || *j.Status {
		return 0
	}
	switch {
	case strings.HasPrefix(j.ErrorCode, "AG8"), j.ErrorCode == "AB1010", j.ErrorCode == "AB8050": // the session's, and the API key's
		return 401
	}
	return 500
}

// AngelOneLogin logs in with the code that the user's authenticator app shows, and keeps the day's session in
// the key store. The code goes into this one request and nowhere else. The caller holds the data folder's lock.
func AngelOneLogin(ctx context.Context, totp string) (expires time.Time, err error) {
	totp = strings.ReplaceAll(strings.TrimSpace(totp), " ", "")
	if len(totp) != 6 || strings.Trim(totp, "0123456789") != "" {
		return time.Time{}, badInput("The code is the six digits your authenticator app shows now")
	}
	body, _ := json.Marshal(map[string]string{"clientcode": keyOf("angelone", "clientCode"), "password": keyOf("angelone", "pin"), "totp": totp})
	var j struct {
		Data struct{ JwtToken, FeedToken string }
	}
	err = askNew(ctx, keyAsk{id: "angelone", name: "Angel One", what: "login", method: "POST",
		url: angelURL + "/rest/auth/angelbroking/user/v1/loginByPassword", headers: angelHeaders(), body: body, once: true,
		says: func(status int, b []byte) int {
			if s := angelSays(status, b); s == 0 || s == 429 {
				return s
			}
			return 401
		}}, &j)
	if err != nil {
		return time.Time{}, err
	}
	token := strings.TrimPrefix(j.Data.JwtToken, "Bearer ")
	if token == "" {
		return time.Time{}, feedError(0, "Angel One sent no session")
	}
	// (P): a session lasts the day; when it ends sooner, a 401 says so.
	d := loginNow().In(istZone)
	expires = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, istZone)
	if err := keepLogin("angelone", token, j.Data.FeedToken, expires); err != nil {
		return time.Time{}, fmt.Errorf("the login worked, but it couldn't be kept: %w", err)
	}
	return expires, nil
}

// angel asks path with the day's session.
func angel(ctx context.Context, out any, path string, body any) error {
	if !loggedIn("angelone") {
		return feedError(401, "Angel One needs today's login")
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	h := angelHeaders()
	maps.Copy(h, map[string]string{"Authorization": "Bearer " + keyOf("angelone", "token")})
	return askNew(ctx, keyAsk{id: "angelone", name: "Angel One", what: "login", method: "POST", says: angelSays,
		url: angelURL + "/rest/secure/angelbroking" + path, headers: h, body: b}, out)
}

// angelBases are the bars SmartAPI serves and how many days one request may take.
var angelBases = map[string]struct {
	interval string
	days     int
}{
	"1m": {"ONE_MINUTE", 30}, "5m": {"FIVE_MINUTE", 90}, "15m": {"FIFTEEN_MINUTE", 180}, "30m": {"THIRTY_MINUTE", 180},
	"1h": {"ONE_HOUR", 365}, "1D": {"ONE_DAY", 1900},
}

const angelPages = 20 // the most requests one chart makes

// angelCandles is up to limit bars of an instrument ("NSE:2885") on tf, the latest, or those that opened before
// end (UTC seconds, 0 for none).
func angelCandles(ctx context.Context, token, tf string, limit int, end int64) ([]series.Candle, error) {
	base := series.NativeBase(tf, upstoxOrder)
	if base == "" {
		return nil, fmt.Errorf("Angel One can't build a %s chart", tf)
	}
	b, ratio := angelBases[base], ratioFor(tf, base)
	want := min(limit*ratio+ratio, 60000)
	exchange, number, _ := strings.Cut(token, ":")
	var out []series.Candle
	to := endOr(end).In(istZone)
	for page, empty := 0, 0; page < angelPages && len(out) < want; page++ {
		from := to.AddDate(0, 0, -b.days)
		var j struct{ Data [][]json.RawMessage }
		err := angel(ctx, &j, "/historical/v1/getCandleData", map[string]string{"exchange": exchange, "symboltoken": number, "interval": b.interval,
			"fromdate": from.Format("2006-01-02 15:04"), "todate": to.Format("2006-01-02 15:04")})
		if err != nil {
			return nil, err
		}
		n := 0
		for _, row := range j.Data {
			if c, ok := indiaCandle(row, series.IsIntraday(base)); ok && (end <= 0 || c.Time < end) {
				out = append(out, c)
				n++
			}
		}
		if n > 0 {
			empty = 0
		} else if empty++; empty == 2 { // before the listing, or before what Angel One keeps
			ranOut(ctx)
			break
		}
		to = from
	}
	return finish(ctx, out, base, tf, limit), nil
}

// angelQuotes is the last prices of instruments, 50 a request, by their keys ("NSE:2885").
func angelQuotes(ctx context.Context, tokens []string) (map[string]Quote, error) {
	out := map[string]Quote{}
	for len(tokens) > 0 {
		n := min(50, len(tokens))
		by := map[string][]string{}
		for _, t := range tokens[:n] {
			ex, number, _ := strings.Cut(t, ":")
			by[ex] = append(by[ex], number)
		}
		tokens = tokens[n:]
		var j struct {
			Data struct {
				Fetched []struct {
					Exchange, SymbolToken string
					Ltp                   float64
					PercentChange         float64
					Close                 float64 // the day before's, which the percent is of
					TradeVolume           float64
				}
			}
		}
		if err := angel(ctx, &j, "/market/v1/quote", map[string]any{"mode": "FULL", "exchangeTokens": by}); err != nil {
			return nil, err
		}
		for _, r := range j.Data.Fetched {
			q := Quote{Price: r.Ltp, ChangePct: r.PercentChange, Volume: r.TradeVolume}
			// The percent is rounded to 2 decimals and the close is exact, when they agree: a close that doesn't
			// (today's, say, after the session) leaves the percent as it is.
			if q.PrevClose = prevCloseOf(r.Ltp, r.Ltp-r.Close, r.PercentChange); q.PrevClose > 0 {
				q.ChangePct = (r.Ltp - q.PrevClose) / q.PrevClose * 100
			}
			out[r.Exchange+":"+r.SymbolToken] = q
		}
	}
	return out, nil
}

// angelInstruments is SmartAPI's file of instruments: the stocks and indices of both exchanges. It needs no key.
func angelInstruments(ctx context.Context) ([]Instrument, error) {
	b, err := httpx.Get(ctx, "https://margincalculator.angelone.in/OpenAPI_File/files/OpenAPIScripMaster.json", httpx.Headers{"User-Agent": version.UserAgent()})
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Token, Symbol, Name string
		Type                string `json:"instrumenttype"`
		Exchange            string `json:"exch_seg"`
	}
	if json.Unmarshal(b, &rows) != nil {
		return nil, errors.New("Angel One's instrument file isn't JSON")
	}
	var out []Instrument
	for _, r := range rows {
		if r.Exchange != "NSE" && r.Exchange != "BSE" {
			continue
		}
		in := Instrument{Name: r.Name, Type: "stock", Key: r.Exchange + ":" + r.Token}
		ticker, eq := strings.CutSuffix(r.Symbol, "-EQ")
		switch {
		case r.Type == "AMXIDX":
			ticker, in.Name, in.Type = r.Name, r.Symbol, "index"
		case r.Type != "" || r.Exchange == "NSE" && !eq:
			continue // derivatives, bonds and the other series
		}
		in.Symbol = r.Exchange + ":" + strings.ToUpper(strings.ReplaceAll(ticker, " ", ""))
		out = append(out, in)
	}
	return out, nil
}
