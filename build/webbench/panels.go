package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"

	"tradecraft/internal/market"
)

// Stage 4's panels: the screener's rows and the heatmap's tiles, made up and the same in every run, so that the
// page's screener and heatmap have what their own perf tests have (the screener's 6,000 rows, the heatmap's 500
// tiles) without the network.
const (
	benchRows  = 6000
	benchTiles = 500
)

var sectors = []string{"Technology", "Finance", "Health Care", "Consumer Services", "Energy", "Industrials",
	"Utilities", "Communications", "Retail Trade", "Transportation", "Non-Energy Minerals"}

// benchMarket is the made-up market, made once.
var benchMarket = sync.OnceValues(func() ([]market.ScreenRow, []market.HeatTile) {
	rows := make([]market.ScreenRow, benchRows)
	for i := range rows {
		rows[i] = market.ScreenRow{
			Symbol: fmt.Sprintf("BENCH:S%04d", i), Name: fmt.Sprintf("Company %d", i),
			Values: map[string]float64{
				"close": 10 + float64(i%977)*1.37, "change": float64((i*7919)%2001)/100 - 10,
				"volume": float64(1000 + (i*104729)%9000000), "market_cap": float64(benchRows-i) * 1e7,
			},
			Texts: map[string]string{"sector": sectors[i%len(sectors)]},
		}
	}
	tiles := make([]market.HeatTile, benchTiles)
	for i := range tiles {
		r := rows[i]
		tiles[i] = market.HeatTile{Symbol: r.Symbol, Name: r.Name, Group: r.Texts["sector"], Size: r.Values["market_cap"],
			Change: r.Values["change"] / 2, Price: r.Values["close"]}
	}
	return rows, tiles
})

// columnKinds is how the screener draws a column webbench has.
var columnKinds = map[string]string{"close": "price", "change": "percent", "volume": "number", "market_cap": "money", "sector": "text"}

// screen answers POST /api/screen: a page of the rows, sorted as asked, with the columns asked for that it has.
func screen(w http.ResponseWriter, r *http.Request) {
	var q market.ScreenQuery
	if err := readJSON(r, &q); err != nil {
		send(w, 400, map[string]string{"error": err.Error()})
		return
	}
	all, _ := benchMarket()
	rows := slices.Clone(all)
	if q.Sort != "" {
		slices.SortStableFunc(rows, func(a, b market.ScreenRow) int {
			if t, ok := a.Texts[q.Sort]; ok {
				c := strings.Compare(t, b.Texts[q.Sort])
				if q.Desc {
					return -c
				}
				return c
			}
			c := cmp.Compare(a.Values[q.Sort], b.Values[q.Sort])
			if q.Desc {
				return -c
			}
			return c
		})
	}
	cols := q.Columns
	if len(cols) == 0 {
		cols = []string{"close", "change", "volume", "market_cap", "sector"}
	}
	p := market.ScreenPage{Total: len(rows), Rows: []market.ScreenRow{}}
	for _, c := range cols {
		if kind, ok := columnKinds[c]; ok {
			p.Columns = append(p.Columns, market.Column{ID: c, Title: strings.ToUpper(c[:1]) + strings.ReplaceAll(c[1:], "_", " "), Kind: kind})
		}
	}
	limit := q.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	from := min(max(q.Offset, 0), len(rows))
	p.Rows = rows[from:min(from+limit, len(rows))]
	send(w, 200, p)
}

// heatmap answers GET /api/heatmap: the 500 tiles, the largest first.
func heatmap(w http.ResponseWriter, _ *http.Request) {
	_, tiles := benchMarket()
	send(w, 200, market.HeatmapPage{Tiles: tiles})
}

// readJSON reads a request's JSON body, up to 64 KB, into v.
func readJSON(r *http.Request, v any) error {
	return json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(v)
}
