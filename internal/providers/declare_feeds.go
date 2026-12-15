package providers

import (
	"context"
	"strings"
	"time"

	"tradecraft/internal/series"
)

// The first providers that took your own key (feeds.go): Alpaca, Massive (once Polygon) and
// OANDA. Each key only ever travels in its provider's own headers.

func init() {
	Register(&source{
		id:      "alpaca",
		declare: alpacaDeclare,
		fields: []KeyField{
			{Name: "keyId", Label: "API key ID"},
			{Name: "secretKey", Label: "Secret key", Secret: true},
			{Name: "feed", Label: "Feed (sip is Alpaca's paid plan)", Options: []string{"iex", "sip"}},
		},
		keySet: func() bool { return feedConfig().alpaca != nil },
		plan: func() Plan {
			if k := feedConfig().alpaca; k != nil && k.Feed != "" {
				return Plan{"feed": k.Feed}
			}
			return nil
		},
		probe: func(ctx context.Context) error { return probeFeed(ctx, "Alpaca (your key)") },
		bars: func(a barsAsk) []link {
			k := feedConfig().alpaca
			if a.class != USStock || k == nil {
				return nil
			}
			t := a.s.Ticker
			return []link{{name: alpacaName(k), fn: func() ([]series.Candle, error) {
				return alpacaCandles(a.ctx, k, t, a.tf, a.limit, a.end)
			}}}
		},
	})
	Register(&source{
		id:      "massive",
		declare: massiveDeclare,
		fields: []KeyField{
			{Name: "apiKey", Label: "API key", Secret: true},
			{Name: "plan", Label: "Plan (stocks-basic is the free one)", Options: []string{"", "stocks-basic", "stocks-starter", "stocks-developer", "stocks-advanced"}},
		},
		keySet: func() bool { return feedConfig().polygon != nil },
		plan: func() Plan {
			if k := feedConfig().polygon; k != nil && k.Plan != "" {
				return Plan{"plan": k.Plan}
			}
			return nil
		},
		probe: func(ctx context.Context) error { return probeFeed(ctx, "Polygon (your key)") },
		bars:  massiveBars,
	})
	Register(&source{
		id:      "oanda",
		declare: oandaDeclare,
		fields: []KeyField{
			{Name: "token", Label: "Personal access token", Secret: true},
			{Name: "account", Label: "Account (practice is a free demo account)", Options: []string{"practice", "live"}},
		},
		keySet: func() bool { return feedConfig().oanda != nil },
		probe:  func(ctx context.Context) error { return probeFeed(ctx, "OANDA (your key)") },
		bars:   oandaBars,
	})
}

func alpacaDeclare(p Plan) Declaration {
	fresh := series.Freshness{Kind: series.LivePartial, Venue: "IEX"}
	if f := strings.ToLower(p["feed"]); f != "" && f != "iex" {
		fresh = series.Freshness{Kind: series.Live, Venue: strings.ToUpper(f)}
	}
	return Declaration{
		Name: "Alpaca",
		Serves: []Capability{{Class: USStock, Kind: Bars, Fresh: fresh}, {Class: USStock, Kind: Catalogue},
			// Benzinga's headlines, after Finnhub's company news.
			{Class: USStock, Kind: News, Fresh: series.Freshness{Kind: series.Live}, Rank: 20}},
		Limits:      []Limit{{Per: time.Minute, N: 150, Burst: 50, PerKey: true}}, // 200 REST calls a minute
		Interactive: true,
		Rank:        10,
		Hosts:       []string{"data.alpaca.markets", "paper-api.alpaca.markets", "api.alpaca.markets"},
		SignUp:      "https://app.alpaca.markets/signup",
		Adds:        "Live US stock prices from the IEX exchange, and bars since 2016",
		Sockets:     30, // the free plan's symbols on one stream
	}
}

// massiveDeclare is Massive on plan. On its free plan ("stocks-basic": end of day, 5 calls a minute) it only
// fills the store in the background, as the data design asks. A key without a plan, from before
// plans were asked, keeps serving charts as it did, futures included.
func massiveDeclare(p Plan) Declaration {
	d := Declaration{
		Name:   "Massive",
		Rank:   20,
		Hosts:  []string{"api.massive.com"},
		SignUp: "https://massive.com/dashboard/signup",
		Adds:   "End-of-day bars for every US stock, two years back",
	}
	eod := series.Freshness{Kind: series.EndOfDay}
	if p["plan"] == "stocks-basic" {
		// Its grouped daily bars are the US screener's when Nasdaq's isn't there.
		d.Serves = []Capability{{Class: USStock, Kind: Bars, Fresh: eod}, {Class: USStock, Kind: Screener, Fresh: eod, Rank: 40}}
		d.Limits = []Limit{{Per: time.Minute, N: 3, Burst: 2, PerKey: true}}
		return d
	}
	unknown := series.Freshness{Kind: series.UnknownDelay, Reason: "Massive's delay depends on your plan"}
	d.Serves = []Capability{{Class: USStock, Kind: Bars, Fresh: unknown}, {Class: CMEFutures, Kind: Bars, Fresh: unknown},
		{Class: USStock, Kind: Screener, Fresh: unknown, Rank: 40}}
	d.Limits = []Limit{{Per: time.Second, N: 10, PerKey: true}} // (P): paid plans publish no limit
	d.Interactive = true
	return d
}

func massiveBars(a barsAsk) []link {
	k := feedConfig().polygon
	if k == nil {
		return nil
	}
	t := a.s.Ticker
	switch a.class {
	case USStock:
		// Never for bars before a time: the free plan's 5 requests a minute would run out after a few pages of
		// replay or compare, and the data design keeps Massive out of interactive loads.
		return []link{{name: "Polygon", noEnd: true, fn: func() ([]series.Candle, error) {
			return polygonCandles(a.ctx, k, t, a.tf, a.limit)
		}}}
	case CMEFutures:
		// Polygon's front contract isn't TradingView's back-adjusted 1!.
		links := futuresChain(a.ctx, strings.TrimSuffix(t, "1!"), a.tf, a.limit)
		for i := range links {
			links[i].standIn = true
		}
		return links
	}
	return nil
}

func oandaDeclare(Plan) Declaration {
	broker := series.Freshness{Kind: series.NotExchange, Reason: "OANDA's own prices, not an exchange's"}
	return Declaration{
		Name:   "OANDA",
		Serves: []Capability{{Class: Forex, Kind: Bars, Fresh: broker, Rank: 5}, {Class: Forex, Kind: Catalogue}},
		// 100 requests a second on an open connection. The other published limit, 2 new connections a second,
		// is for the price stream, which a later pull request opens.
		Limits:      []Limit{{Per: time.Second, N: 70, Burst: 30, PerKey: true}},
		Interactive: true,
		Rank:        5,
		Hosts:       []string{"api-fxpractice.oanda.com", "api-fxtrade.oanda.com"},
		SignUp:      "https://www.oanda.com/demo-account/",
		Adds:        "Forex and metals from OANDA's own prices, since 2005",
	}
}

func oandaBars(a barsAsk) []link {
	t := a.s.Ticker
	switch a.s.Exchange {
	case "FX":
		return fxChain(a.ctx, t, a.tf, a.limit, a.end)
	case "OANDA":
		return []link{{name: "OANDA", store: oandaStore(t), fn: func() ([]series.Candle, error) {
			return oandaCandles(a.ctx, t, a.tf, a.limit, a.end)
		}}}
	}
	return nil
}

// probeFeed runs the probe feedProbes has under name, nil when that key isn't set.
func probeFeed(ctx context.Context, name string) error {
	if fn, ok := feedProbes(ctx)[name]; ok {
		return fn()
	}
	return nil
}
