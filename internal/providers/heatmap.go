package providers

// The heatmap's markets (stage 4's PR 5, overview decision 18): US stocks, the 500 largest by market cap from
// the screener's universe, grouped by sector; India as its screener, sized by the day's traded value; crypto,
// CoinGecko's 100 largest coins (its markets list is kept ten minutes, so it is asked six times an hour at
// most) coloured by Binance's 24-hour change where Binance lists the coin, ungrouped.

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// Heatmap is a market's tiles, the largest first.
func Heatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	ctx = orPriority(detach(ctx), PriorityScreener)
	switch q.Market {
	case "us", "india":
	case "crypto":
		return cryptoHeatmap(ctx, q)
	default:
		return market.HeatmapPage{}, statusError(400, "There is no heatmap "+strconv.Quote(q.Market)+": us, india and crypto are.")
	}
	u, err := universeOf(ctx, q.Market)
	if err != nil {
		return market.HeatmapPage{}, err
	}
	page := market.HeatmapPage{Tiles: []market.HeatTile{}, Fresh: u.fresh, Missing: u.missing}
	byCap := q.SizeBy != "volume" && slices.Contains(u.columns, "market_cap")
	for _, r := range u.rows {
		t := market.HeatTile{Symbol: r.Symbol, Name: r.Name, Group: r.Texts["sector"], Change: r.Values["change"], Price: r.Values["close"]}
		if byCap {
			t.Size = r.Values["market_cap"]
		} else {
			t.Size = r.Values["close"] * r.Values["volume"]
		}
		if t.Size > 0 {
			page.Tiles = append(page.Tiles, t)
		}
	}
	slices.SortStableFunc(page.Tiles, func(a, b market.HeatTile) int { return cmp.Compare(b.Size, a.Size) })
	if q.Market == "us" {
		page.Tiles = page.Tiles[:min(500, len(page.Tiles))]
	}
	switch {
	case page.Missing != nil:
		// The universe's own: a source rests, or a key would widen it.
	case q.Market == "us" && byCap:
		page.Missing = &market.Missing{What: "The S&P 500's own list",
			Why: "No free source gives the index's constituents, so the 500 largest US companies by market cap stand in for it."}
	case q.SizeBy != "volume":
		page.Missing = &market.Missing{What: "Market caps", Why: "This market's source has none, so tiles are sized by the day's traded value."}
	}
	return page, nil
}

// cryptoHeatmap is CoinGecko's 100 largest coins.
func cryptoHeatmap(ctx context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	got := firstAnswer(ctx, ChainFor(Crypto, Fundamentals, true), map[string]func(context.Context) ([]CoinRow, error){
		"coingecko": func(ctx context.Context) ([]CoinRow, error) { return coingeckoMarkets(ctx, 1) },
	})
	page := market.HeatmapPage{Tiles: []market.HeatTile{}, Attribution: "Data from CoinGecko"}
	if got.by == "" {
		page.Missing = got.missing("Coins' market caps", "CoinGecko didn't answer.")
		return page, nil
	}
	page.Fresh = FreshnessOf("coingecko", Crypto, Fundamentals)
	pairs := map[string]market.ScreenRow{}
	u, _ := universeOf(ctx, "crypto-pairs")
	for _, r := range u.rows {
		if t, ok := strings.CutPrefix(r.Symbol, "BINANCE:"); ok {
			pairs[strings.TrimSuffix(t, "USDT")] = r
		}
	}
	coins := got.value[:min(100, len(got.value))]
	for _, c := range coins {
		t := market.HeatTile{Name: c.Name, Size: c.MarketCap, Change: c.ChangePct, Price: c.Price}
		if q.SizeBy == "volume" {
			t.Size = c.Volume
		}
		// Binance's pair of the same ticker, when its price says it is the same coin.
		if r, ok := pairs[c.Symbol]; ok && c.Price > 0 && math.Abs(r.Values["close"]/c.Price-1) <= 0.1 {
			t.Symbol = r.Symbol
			if v, ok := r.Values["change"]; ok {
				t.Change = v
			}
			if v, ok := r.Values["close"]; ok {
				t.Price = v // the pair's, which its change goes with
			}
		}
		if t.Size > 0 {
			page.Tiles = append(page.Tiles, t)
		}
	}
	if len(pairs) > 0 {
		page.Fresh = series.Worse(page.Fresh, u.fresh)
	}
	slices.SortStableFunc(page.Tiles, func(a, b market.HeatTile) int { return cmp.Compare(b.Size, a.Size) })
	return page, nil
}
