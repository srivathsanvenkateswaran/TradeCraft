package shell

import (
	"context"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// scrXMarket is a market for the screeners' tests: screens and heatmaps from memory, and an empty answer
// for everything else the shell may ask a market. It never reaches a network.
type scrXMarket struct {
	mu      sync.Mutex
	screens []market.ScreenQuery
	heats   []market.HeatmapQuery
}

func scrXRow(symbol, name string, close, change, volume, cap float64, sector string) market.ScreenRow {
	r := market.ScreenRow{Symbol: symbol, Name: name, Values: map[string]float64{"close": close, "change": change, "volume": volume}, Texts: map[string]string{}}
	if cap > 0 {
		r.Values["market_cap"] = cap
	}
	if sector != "" {
		r.Texts["sector"] = sector
	}
	return r
}

// scrXRows is each market's rows.
var scrXRows = map[string][]market.ScreenRow{
	"us": {
		scrXRow("US:NVDA", "NVIDIA Corporation", 131.2, 0, 2.1e8, 3.2e12, "Technology"),
		scrXRow("US:AAPL", "Apple Inc.", 349.46, 1.04, 5.61e7, 3.1e12, "Technology"),
		scrXRow("US:MSFT", "Microsoft Corporation", 420.5, -0.5, 2.2e7, 2.9e12, "Technology"),
		scrXRow("US:XOM", "Exxon Mobil Corporation", 104.1, 2.5, 1.5e7, 4.6e11, "Energy"),
		scrXRow("US:JPM", "JPMorgan Chase & Co.", 241.9, -1.31, 9.4e6, 6.8e11, "Finance"),
		scrXRow("US:TSLA", "Tesla, Inc.", 368.12, -10.36, 1.1e8, 1.1e12, "Consumer Discretionary"),
	},
	"us-etf": {
		scrXRow("US:SPY", "SPDR S&P 500 ETF Trust", 604.2, 0.41, 4.2e7, 0, ""),
		scrXRow("US:QQQ", "Invesco QQQ Trust", 521.7, 0.77, 3.1e7, 0, ""),
	},
	"crypto-pairs": {
		scrXRow("BINANCE:BTCUSDT", "Bitcoin", 47884.32, 3.14, 2.4e4, 0, ""),
		scrXRow("BINANCE:ETHUSDT", "Ethereum", 1457.9, 1.89, 3.1e5, 0, ""),
		scrXRow("BINANCE:DOGEUSDT", "Dogecoin", 0.3141, 7.34, 9.9e8, 0, ""),
		scrXRow("BINANCE:SHIBUSDT", "Shiba Inu", 0.00002314, -10.36, 4.4e12, 0, ""),
	},
}

func scrXColumn(id string) market.Column {
	kind := map[string]string{"close": "price", "change": "percent", "market_cap": "money", "sector": "text", "rating": "rating"}[id]
	if kind == "" {
		kind = "number"
	}
	return market.Column{ID: id, Title: id, Kind: kind}
}

func (m *scrXMarket) Screen(_ context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	m.mu.Lock()
	m.screens = append(m.screens, q)
	m.mu.Unlock()
	rows := slices.Clone(scrXRows[q.Market])
	for _, f := range q.Filters {
		rows = slices.DeleteFunc(rows, func(r market.ScreenRow) bool {
			v, ok := r.Values[f.Column]
			switch f.Op {
			case ">":
				return !ok || v <= f.Value
			case ">=":
				return !ok || v < f.Value
			case "<":
				return !ok || v >= f.Value
			case "<=":
				return !ok || v > f.Value
			case "between":
				return !ok || v < f.Value || v > f.Value2
			}
			return false
		})
	}
	if q.Sort != "" {
		slices.SortStableFunc(rows, func(a, b market.ScreenRow) int {
			x, y := a.Values[q.Sort], b.Values[q.Sort]
			if q.Desc {
				x, y = y, x
			}
			switch {
			case x < y:
				return -1
			case x > y:
				return 1
			}
			return 0
		})
	}
	p := market.ScreenPage{Total: len(rows), Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}}
	if q.Market == "crypto-pairs" {
		p.Fresh = series.Freshness{Kind: series.Live, Source: "Binance"}
	}
	for _, c := range q.Columns {
		p.Columns = append(p.Columns, scrXColumn(c))
	}
	from := min(q.Offset, len(rows))
	p.Rows = rows[from:min(from+q.Limit, len(rows))]
	return p, nil
}

// scrXTiles is a market's tiles: the US in sectors, the coins without.
func scrXTiles(mkt string) []market.HeatTile {
	if mkt == "crypto" {
		names := []string{"BTC", "ETH", "XRP", "BNB", "SOL", "DOGE", "ADA", "TRX", "AVAX", "LINK", "SHIB", "DOT", "LTC", "UNI", "ATOM", "XLM", "NEAR", "APT", "ICP", "FIL"}
		tiles := make([]market.HeatTile, len(names))
		for i, n := range names {
			tiles[i] = market.HeatTile{Symbol: "BINANCE:" + n + "USDT", Name: n, Size: 1.9e12 / float64((i+1)*(i+1)), Change: float64((i*37)%31) - 15, Price: 97000 / float64(i*i*7+1)}
		}
		return tiles
	}
	sectors := []string{"Technology", "Finance", "Health Care", "Consumer Discretionary", "Energy", "Industrials", "Utilities"}
	tiles := make([]market.HeatTile, 140)
	for i := range tiles {
		sym := "US:" + string(rune('A'+i%26)) + string(rune('A'+(i*7)%26)) + string(rune('A'+(i/26)%26))
		tiles[i] = market.HeatTile{Symbol: sym, Name: "Company", Group: sectors[(i*i+i/3)%len(sectors)],
			Size: 3.2e12 / (1 + float64(i)*0.6), Change: float64((i*53)%71)/10 - 3.5, Price: 20 + float64((i*97)%400)}
	}
	return tiles
}

func (m *scrXMarket) Heatmap(_ context.Context, q market.HeatmapQuery) (market.HeatmapPage, error) {
	m.mu.Lock()
	m.heats = append(m.heats, q)
	m.mu.Unlock()
	p := market.HeatmapPage{Tiles: scrXTiles(q.Market), Fresh: series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}}
	switch q.Market {
	case "crypto":
		p.Attribution, p.Fresh = "Data from CoinGecko", series.Freshness{Kind: series.Delayed, DelayMin: 1, Source: "CoinGecko"}
	case "us":
		p.Missing = &market.Missing{What: "The S&P 500's own list",
			Why: "No free source gives the index's constituents, so the 500 largest US companies by market cap stand in for it."}
	}
	return p, nil
}

func (*scrXMarket) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, nil
}
func (*scrXMarket) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{}, nil
}
func (*scrXMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	return market.CalendarPage{}, nil
}
func (*scrXMarket) Metrics(context.Context, string) ([]market.Metric, error) { return nil, nil }
func (*scrXMarket) MetricSeries(context.Context, string, string, string) (market.MetricSeries, error) {
	return market.MetricSeries{}, nil
}
func (*scrXMarket) Financials(context.Context, string, string) (market.Financials, error) {
	return market.Financials{}, nil
}
func (*scrXMarket) Events(context.Context, string, int64, int64, []market.EventKind) ([]market.ChartEvent, error) {
	return nil, nil
}
func (*scrXMarket) Dividends(context.Context, string) ([]market.ChartEvent, error) { return nil, nil }

func (m *scrXMarket) asked() []market.ScreenQuery {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.screens)
}

// scrXShell is a shell with the screeners' market, and what its OpenPage was asked for.
func scrXShell(t *testing.T, stateJSON string) (*testShell, *scrXMarket, *[]string) {
	t.Helper()
	mk := &scrXMarket{}
	var opened []string
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Market = mk
		c.OpenPage = func(addr string) { opened = append(opened, addr) }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	return ts, mk, &opened
}

// scrXWait lays frames out until the overlay shows text: the page's answers come on goroutines of their own.
// The text is one that only the screener shows, a company's name: the watchlist under the panel has tickers.
func (ts *testShell) scrXWait(t *testing.T, text string) image.Rectangle {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if r, ok := findIn(ts.w, ts.over.rect, text); ok {
			return r
		}
		if time.Now().After(deadline) {
			t.Fatalf("the overlay never showed %q", text)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// The rail's Screeners button is at the rail's foot and opens the stock screener in the overlay panel,
// the right half of the window, over the rail (measurements 32.4); the panel's Close shuts it. The screener's own menu
// switches to the ETF and the crypto-pair screeners in the panel, and its heatmaps open as pages. A
// shell without a market has no button.
func TestTheScreenersButtonOpensTheOverlay(t *testing.T) {
	ts, mk, opened := scrXShell(t, "")
	if n := len(mk.asked()); n != 0 {
		t.Fatalf("with the panel closed the screener was asked for %d times", n)
	}
	// The rail's foot has the pages from Screeners on in their order: Screeners, then Calendars under it.
	b, cal := button(t, ts.w, screenersName), button(t, ts.w, calendarsName)
	if rail := ts.regions.rail; !b.In(rail) || rail.Max.Y-cal.Max.Y > 8 || cal.Min.Y-b.Min.Y != railStep {
		t.Errorf("the button is at %v and Calendars at %v in the rail %v, want them at its foot", b, cal, rail)
	}
	press(t, ts.w, screenersName)
	ts.w.Frame()
	if ts.over.rect != image.Rect(640, 0, 1280, 800) {
		t.Fatalf("the overlay is at %v", ts.over.rect)
	}
	ts.scrXWait(t, "Apple Inc.")
	for _, s := range []string{"Stock Screener", "All stocks", "Price", "NVIDIA Corporation", "+1.04%"} {
		if _, ok := findIn(ts.w, ts.over.rect, s); !ok {
			t.Errorf("the overlay has no %q", s)
		}
	}
	if q := mk.asked(); len(q) != 1 || q[0].Market != "us" {
		t.Errorf("the overlay asked %+v", q)
	}
	// In the overlay the column sets are one dropdown.
	if _, ok := ts.w.FindButtonIn("Technicals", ts.over.rect); ok {
		t.Error("the overlay has the column sets as tabs")
	}
	// The screener's menu: the ETF screener in the panel, a heatmap as a page.
	press(t, ts.w, "Stock Screener")
	ts.w.Frame()
	r, ok := ts.w.Find("ETF Screener")
	if !ok {
		t.Fatal("the screener's menu has no ETF Screener")
	}
	ts.w.Click(centre(r))
	ts.scrXWait(t, "SPDR S&P 500 ETF Trust")
	if q := mk.asked(); q[len(q)-1].Market != "us-etf" || len(*opened) != 0 || ts.over.page != screenersID {
		t.Errorf("ETF Screener asked %+v and opened %v", q[len(q)-1], *opened)
	}
	press(t, ts.w, "ETF Screener")
	ts.w.Frame()
	r, _ = ts.w.Find("Stock Heatmap")
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Frame()
	if !slices.Equal(*opened, []string{"/heatmap/stock/"}) {
		t.Errorf("Stock Heatmap opened %v", *opened)
	}
	// The panel's Close shuts it (the rail is under the panel), and its page ends with it.
	press(t, ts.w, overlayCloseName)
	ts.w.Frame()
	ts.w.Frame() // the page ends in the frame after the one that closed the panel
	if !ts.over.rect.Empty() || ts.scrState().pg != nil {
		t.Error("the panel, or its page, stayed after Close")
	}
	n := len(mk.asked())
	ts.w.Frame()
	if len(mk.asked()) != n {
		t.Error("a closed panel asked for rows")
	}
	// Opened again it is the stock screener, as the button's.
	press(t, ts.w, screenersName)
	ts.scrXWait(t, "Apple Inc.")

	bare := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, bare.Shell, bare.w, bare.data)
	if _, ok := bare.w.FindButton(screenersName); ok {
		t.Error("a shell without a market has the Screeners button")
	}
}

// A click on a row of the overlay's screener makes its symbol the active chart's and leaves the panel
// open (32.5); the chart's symbol's row is marked.
func TestAnOverlayRowSetsTheChartsSymbol(t *testing.T) {
	ts, _, opened := scrXShell(t, "")
	press(t, ts.w, screenersName)
	r := ts.scrXWait(t, "Microsoft Corporation")
	ts.w.Click(float32(r.Max.X+120), float32(r.Min.Y+4))
	ts.w.Frame()
	ts.w.Frame()
	if ts.shown.Symbol != "US:MSFT" {
		t.Fatalf("the chart shows %q", ts.shown.Symbol)
	}
	if ts.over.page != screenersID || ts.over.rect.Empty() || len(*opened) != 0 {
		t.Errorf("the panel went, or a page opened: %v", *opened)
	}
	ts.scrXWait(t, "Microsoft Corporation")
	if got := ts.scrState().current(); got != "US:MSFT" {
		t.Errorf("the marked row is %q's", got)
	}
}

// The main menu has Screeners and Heatmaps, each with its pages; a pick opens the page by its address,
// which is a tab with the page's title on the desktop and the address under /app in the browser.
func TestAMenuRowOpensItsPage(t *testing.T) {
	ts, _, opened := scrXShell(t, "")
	for id, want := range map[string][]string{"screeners": {"Stock Screener", "ETF Screener", "Crypto Pairs Screener"}, "heatmaps": {"Stock Heatmap", "Crypto Coins Heatmap"}} {
		row, ok := menuRowsOf(MenuMain).find(id)
		if !ok {
			t.Fatalf("the main menu has no row %s", id)
		}
		it, shown := row.Row(ts.Shell, ts.chartCtx())
		if !shown || !slices.Equal(labelsOf(it.Sub), want) {
			t.Fatalf("%s is %+v (shown %v), want %v", id, it, shown, want)
		}
		for i, title := range want {
			*opened = (*opened)[:0]
			row.SubAct(ts.Shell, ts.chartCtx(), i)
			if len(*opened) != 1 {
				t.Fatalf("%s opened %v", title, *opened)
			}
			// The address is a registered page's, and the page has the row's name.
			if !pages.Known((*opened)[0]) {
				t.Errorf("%s opens %s, which is no page", title, (*opened)[0])
			}
			pg := pages.Open(pages.Env{Theme: ts.th}, (*opened)[0])
			if pg.Title() != title || pg.Addr() != (*opened)[0] {
				t.Errorf("%s opens the page %q at %s", title, pg.Title(), pg.Addr())
			}
			pg.Close()
		}
	}
	// The rows are in the menu as it opens.
	press(t, ts.w, "Main menu")
	ts.w.Frame()
	for _, name := range []string{"Screeners", "Heatmaps"} {
		if _, ok := ts.w.Find(name); !ok {
			t.Errorf("the main menu doesn't show %q", name)
		}
	}
	// Without a market, or without a way to open a page, the rows aren't there.
	bare := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	row, _ := menuRowsOf(MenuMain).find("heatmaps")
	if _, shown := row.Row(bare.Shell, bare.chartCtx()); shown {
		t.Error("a shell without a market has Heatmaps in its main menu")
	}
}
