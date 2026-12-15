package providers

// CoinGecko: coins' market figures. It answers without a key; a free Demo key gives a higher limit that doesn't
// depend on the address.

import (
	"context"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/series"
)

const coingeckoURL = "https://api.coingecko.com/api/v3"

// coingeckoHeader carries the Demo key.
const coingeckoHeader = "x-cg-demo-api-key"

func init() {
	minutes := series.Freshness{Kind: series.UnknownDelay, Reason: "updated every few minutes"}
	Register(&source{
		id: "coingecko",
		declare: func(p Plan) Declaration {
			d := Declaration{
				Name:   "CoinGecko",
				Serves: []Capability{{Class: Crypto, Kind: Fundamentals, Fresh: minutes}},
				// (P): counted per IP, no published number without a key.
				Limits:      []Limit{{Per: time.Minute, N: 10}},
				Terms:       Terms{Attribution: "Data provided by CoinGecko"},
				Interactive: true,
				Rank:        50,
				Hosts:       []string{"api.coingecko.com"},
				SignUp:      "https://www.coingecko.com/en/developers/dashboard",
				Adds:        "Coin figures at a steadier, higher limit than without a key",
			}
			if p["plan"] == "demo" {
				d.Limits = []Limit{{Per: time.Minute, N: 70, Burst: 30, PerKey: true}, {Per: 30 * 24 * time.Hour, N: 10000, PerKey: true, Budget: true}}
			}
			return d
		},
		fields: []KeyField{{Name: "key", Label: "Demo API key", Secret: true}},
		keySet: func() bool { return true }, // without a key too
		plan: func() Plan {
			if coingeckoKey() != "" {
				return Plan{"plan": "demo"}
			}
			return nil
		},
		probe: func(ctx context.Context) error {
			return coingeckoKeyed(ctx, nil, coingeckoURL+"/ping")
		},
	})
}

// coingeckoKey is the Demo key to send, "" when there is none, CoinGecko refused it or it rests (its month is used
// up): the data is there without one too.
func coingeckoKey() string {
	keyOutcomeMu.Lock()
	refused := keyOutcomes["coingecko"].state == StateRefused
	keyOutcomeMu.Unlock()
	if _, resting := restOf("coingecko", keyRest); refused || resting {
		return ""
	}
	return keyOf("coingecko", "key")
}

func coingeckoKeyed(ctx context.Context, out any, u string) error {
	return askNew(ctx, keyAsk{id: "coingecko", name: "CoinGecko", url: u, keyOnly: true,
		headers: map[string]string{coingeckoHeader: keyOf("coingecko", "key")}}, out)
}

// CoinGecko fetches u, one of CoinGecko's, into out: with the user's Demo key when there is one that works, and
// without it when there isn't or CoinGecko turns the key away.
func CoinGecko(ctx context.Context, u string, out any) error {
	if coingeckoKey() != "" {
		switch err := coingeckoKeyed(ctx, out, u); errStatus(err) {
		case 401, 403, 429:
		default:
			return err
		}
	}
	return getJSON(ctx, u, nil, out)
}

// coingeckoMarkets is a page of 250 coins, the largest first; kept ten minutes, as the data design asks.
func coingeckoMarkets(ctx context.Context, page int) ([]CoinRow, error) {
	n := strconv.Itoa(max(1, page))
	return cached("coingecko:markets:"+n, 10*time.Minute, func() ([]CoinRow, error) {
		var rows []struct {
			ID, Symbol, Name string
			Price            float64 `json:"current_price"`
			MarketCap        float64 `json:"market_cap"`
			Rank             int     `json:"market_cap_rank"`
			Volume           float64 `json:"total_volume"`
			Change           float64 `json:"price_change_percentage_24h"`
			Supply           float64 `json:"circulating_supply"`
		}
		err := CoinGecko(ctx, coingeckoURL+"/coins/markets?vs_currency=usd&order=market_cap_desc&per_page=250&page="+n, &rows)
		if err != nil {
			return nil, err
		}
		out := make([]CoinRow, len(rows))
		for i, r := range rows {
			out[i] = CoinRow{ID: r.ID, Symbol: strings.ToUpper(r.Symbol), Name: r.Name, Price: r.Price, MarketCap: r.MarketCap,
				Volume: r.Volume, ChangePct: r.Change, Supply: r.Supply, Rank: r.Rank}
		}
		return out, nil
	})
}
