package screener

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// scrFake is a market whose screens are rows in memory. It never reaches a network.
type scrFake struct {
	market.Source // nil: a page asks its market for screens only

	mu      sync.Mutex
	rows    map[string][]market.ScreenRow // by market
	fresh   series.Freshness
	missing map[string]*market.Missing
	err     error
	// answer, when set, answers in place of the rows.
	answer  func(q market.ScreenQuery) (market.ScreenPage, error)
	queries []market.ScreenQuery
}

// scrColumnOf is a column as the host's screener names it.
func scrColumnOf(id string) market.Column {
	kinds := map[string]string{"close": "price", "change": "percent", "volume": "number", "market_cap": "money", "sector": "text", "industry": "text", "rating": "rating"}
	kind := kinds[id]
	if kind == "" {
		kind = "number"
	}
	return market.Column{ID: id, Title: strings.ToUpper(id[:1]) + id[1:], Kind: kind}
}

func (f *scrFake) Screen(_ context.Context, q market.ScreenQuery) (market.ScreenPage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, q)
	if f.err != nil {
		return market.ScreenPage{}, f.err
	}
	if f.answer != nil {
		return f.answer(q)
	}
	rows := slices.Clone(f.rows[q.Market])
	for _, flt := range q.Filters {
		if flt.Column == "" {
			continue
		}
		rows = slices.DeleteFunc(rows, func(r market.ScreenRow) bool {
			v, ok := r.Values[flt.Column]
			switch flt.Op {
			case ">":
				return !ok || v <= flt.Value
			case ">=":
				return !ok || v < flt.Value
			case "<":
				return !ok || v >= flt.Value
			case "<=":
				return !ok || v > flt.Value
			case "between":
				return !ok || v < flt.Value || v > flt.Value2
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
	p := market.ScreenPage{Total: len(rows), Fresh: f.fresh, Missing: f.missing[q.Market]}
	for _, c := range q.Columns {
		p.Columns = append(p.Columns, scrColumnOf(c))
	}
	from := min(q.Offset, len(rows))
	p.Rows = rows[from:min(from+q.Limit, len(rows))]
	return p, nil
}

func (f *scrFake) asked() []market.ScreenQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.queries)
}

func (f *scrFake) last(t *testing.T) market.ScreenQuery {
	t.Helper()
	q := f.asked()
	if len(q) == 0 {
		t.Fatal("the market wasn't asked")
	}
	return q[len(q)-1]
}

// scrRow is a row with numbers and a sector.
func scrRow(symbol, name string, close, change, volume, cap float64, sector string) market.ScreenRow {
	r := market.ScreenRow{Symbol: symbol, Name: name, Values: map[string]float64{"close": close, "change": change, "volume": volume}, Texts: map[string]string{}}
	if cap > 0 {
		r.Values["market_cap"] = cap
	}
	if sector != "" {
		r.Texts["sector"] = sector
	}
	return r
}

// scrFewRows is a handful of US stocks.
func scrFewRows() []market.ScreenRow {
	return []market.ScreenRow{
		scrRow("US:NVDA", "NVIDIA Corporation", 131.2, 0, 2.1e8, 3.2e12, "Technology"),
		scrRow("US:AAPL", "Apple Inc.", 189.84, 1.234, 5.61e7, 1.2e12, "Technology"),
		scrRow("US:MSFT", "Microsoft Corporation", 1420.5, -0.5, 2.2e7, 3.4e11, "Technology"),
		scrRow("US:XOM", "Exxon Mobil Corporation", 104.1, 2.5, 1.5e7, 4.6e11, "Energy"),
		{Symbol: "US:NEWCO", Name: "A listing without numbers"},
	}
}

// scrManyRows is n rows with numbers that differ.
func scrManyRows(n int) []market.ScreenRow {
	rows := make([]market.ScreenRow, n)
	for i := range rows {
		sym := "US:S" + strings.Repeat("0", 4-len(itoa(i))) + itoa(i)
		rows[i] = scrRow(sym, "Company "+itoa(i), 10+float64(i%977)*1.37, float64((i*7919)%2001)/100-10, float64(1000+(i*104729)%9000000), float64(n-i)*1e7, []string{"Technology", "Energy", "Finance"}[i%3])
	}
	return rows
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for ; i > 0; i /= 10 {
		b = append([]byte{byte('0' + i%10)}, b...)
	}
	return string(b)
}

// scrHarness is a screener page in a test window.
type scrHarness struct {
	t        *testing.T
	w        *kittest.Window
	p        *page
	fake     *scrFake
	host     *kit.Host
	mem      *scrMemState
	opened   []string
	went     []string
	settings []string
	now      time.Time
	scale    float32
	took     []time.Duration
	edits    []pages.EditOp // the Edit menu's commands for the next frame, as the desktop's tab gives them
}

// scrOpen opens the page at addr on fake in a window of size dp. Its answers come in the frame that asks,
// so a test needs no waiting.
func scrOpen(t *testing.T, addr string, fake *scrFake, opt Options, size image.Point) *scrHarness {
	t.Helper()
	th := kit.NewTheme(theme.Dark, text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection())))
	h := &scrHarness{t: t, fake: fake, host: &kit.Host{}, mem: &scrMemState{}, scale: 1,
		now: time.Date(2026, 12, 16, 14, 32, 0, 0, time.Local)}
	th.Host = h.host
	env := pages.Env{
		Theme: th, Now: func() time.Time { return h.now }, Wake: func() {},
		Open: func(symbol string) { h.opened = append(h.opened, symbol) },
		Go:   func(addr string) { h.went = append(h.went, addr) },
		View: h.mem.view, Update: h.mem.update,
	}
	if fake != nil {
		env.Market = fake
	}
	if opt.Settings == nil {
		opt.Settings = func(provider string) { h.settings = append(h.settings, provider) }
	}
	pg := New(env, addr, opt)
	p, ok := pg.(*page)
	if !ok {
		t.Fatalf("%s opened %T", addr, pg)
	}
	p.spawn = func(fn func()) { fn() }
	h.p = p
	t.Cleanup(p.Close)
	h.w = kittest.New(t, size, 1, func(gtx layout.Context) {
		for _, op := range h.edits {
			if ed, ok := pages.Page(p).(pages.Editor); ok && ed.CanEdit(op) {
				ed.Edit(gtx, op)
			}
		}
		h.edits = nil
		// As the desktop's tab and the browser's page view lay a page out: without events under a dialog.
		content := gtx
		if h.host.Modal() {
			content = content.Disabled()
		}
		start := time.Now()
		p.Layout(content)
		h.took = append(h.took, time.Since(start))
		h.host.Layout(gtx, th)
	})
	return h
}

// frames lays out n frames: a click is read in one and shown in the next.
func (h *scrHarness) frames(n int) {
	for range n {
		h.w.Frame()
	}
}

func scrMid(r image.Rectangle) (float32, float32) {
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// press clicks the button with the name.
func (h *scrHarness) press(name string) {
	h.t.Helper()
	r, ok := h.w.FindButton(name)
	if !ok {
		h.t.Fatalf("no button %q", name)
	}
	h.w.Click(scrMid(r))
	h.frames(3)
}

// pressText clicks the first text that is exactly s.
func (h *scrHarness) pressText(s string) {
	h.t.Helper()
	r, ok := h.w.Find(s)
	if !ok {
		h.t.Fatalf("no text %q", s)
	}
	h.w.Click(scrMid(r))
	h.frames(3)
}

// pressHeader clicks the title of a column of the table, which a pill may share its name with.
func (h *scrHarness) pressHeader(name string) {
	h.t.Helper()
	r, ok := h.w.FindButtonIn(name, h.p.tableRect)
	if !ok {
		h.t.Fatalf("the table has no column %q", name)
	}
	h.w.Click(scrMid(r))
	h.frames(3)
}

// inTable is where the first text that is exactly s is in the table.
func (h *scrHarness) inTable(s string) (image.Rectangle, bool) {
	for _, tx := range h.w.Texts() {
		if tx.Text == s && tx.Bounds.In(h.p.tableRect) {
			return tx.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

func (h *scrHarness) has(s string) bool {
	_, ok := h.w.Find(s)
	return ok
}

// hasPart is whether a text of the frame contains part.
func (h *scrHarness) hasPart(part string) bool {
	for _, tx := range h.w.Texts() {
		if strings.Contains(tx.Text, part) {
			return true
		}
	}
	return false
}

func scrUS() *scrFake {
	return &scrFake{rows: map[string][]market.ScreenRow{mktUS: scrFewRows()}}
}

// The page's head: which screener it is, with its menu; the screen's name with its menu; the market switch;
// the filter pills, 34 high; and the column sets as tabs. A page that wasn't laid out has asked nothing.
func TestThePagesHead(t *testing.T) {
	fake := scrUS()
	if pg := New(pages.Env{Market: fake}, "/screener", Options{}); pg == nil || len(fake.asked()) != 0 {
		t.Fatalf("a page that wasn't shown asked %d times", len(fake.asked()))
	}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	if h.p.Title() != "Stock Screener" || h.p.Addr() != "/screener/" {
		t.Errorf("the page is %q at %q", h.p.Title(), h.p.Addr())
	}
	h.frames(2)
	var ys []int
	for _, name := range []string{"Stock Screener", "All stocks"} {
		r, ok := h.w.Find(name)
		if !ok {
			t.Fatalf("the head has no %q", name)
		}
		ys = append(ys, r.Min.Y)
	}
	for _, name := range []string{"US", "Price", "Chg %", "Mkt cap", "Sector", "Vol", "RSI (14)", "Tech rating", customName} {
		r, ok := h.w.FindButton(name)
		if !ok {
			t.Fatalf("the head has no button %q", name)
		}
		if name != "US" && r.Dy() != 34 {
			t.Errorf("the pill %q is %d high, want 34 (32.9)", name, r.Dy())
		}
		if name == "Price" {
			ys = append(ys, r.Min.Y)
		}
	}
	over, ok := h.w.FindButton("Overview")
	tech, ok2 := h.w.FindButton("Technicals")
	if !ok || !ok2 || over.Dy() != 34 || tech.Min.X <= over.Max.X {
		t.Fatalf("the column sets' tabs are %v and %v", over, tech)
	}
	sym, _ := h.inTable("Symbol")
	ys = append(ys, over.Min.Y, sym.Min.Y)
	if !slices.IsSorted(ys) || ys[0] == ys[len(ys)-1] {
		t.Errorf("the head's rows are at %v: the screener's name, the screen's, the pills, the tabs, the table", ys)
	}
	// The screener's menu has the other screeners and the heatmaps, and a pick goes there.
	h.press("Stock Screener")
	for _, name := range []string{"ETF Screener", "Crypto Pairs Screener", "Stock Heatmap", "Crypto Coins Heatmap"} {
		if !h.has(name) {
			t.Errorf("the screener's menu has no %q", name)
		}
	}
	h.pressText("Crypto Pairs Screener")
	if !slices.Equal(h.went, []string{"/screener/crypto-pairs/"}) {
		t.Errorf("the pick went to %v", h.went)
	}

	// The crypto pairs' page has no market switch and no pill for what Binance doesn't fill.
	c := scrOpen(t, "/screener/crypto-pairs/", &scrFake{rows: map[string][]market.ScreenRow{mktCrypto: {scrRow("BINANCE:BTCUSDT", "Bitcoin", 47884.32, 3.14, 2e4, 0, "")}}}, Options{}, image.Pt(1280, 800))
	c.frames(2)
	if c.p.Title() != "Crypto Pairs Screener" || !c.has("All pairs") {
		t.Errorf("the crypto page is %q", c.p.Title())
	}
	for _, name := range []string{"US", "Mkt cap", "Sector"} {
		if _, ok := c.w.FindButton(name); ok {
			t.Errorf("the crypto page has %q", name)
		}
	}
	if e := scrOpen(t, "/screener/etf/", scrUS(), Options{}, image.Pt(1280, 800)); e.p.Title() != "ETF Screener" || e.p.scr.Market != mktETF {
		t.Errorf("the ETF page is %q on %q", e.p.Title(), e.p.scr.Market)
	}
	// An address under /screener/ that no screener has is no page of ours.
	if pg := New(pages.Env{}, "/screener/bonds/", Options{}); pg != nil {
		t.Errorf("/screener/bonds/ opened %T", pg)
	}

	// In the overlay the column sets are one dropdown (32.5).
	o := scrOpen(t, "/screener/", scrUS(), Options{Compact: true}, image.Pt(640, 734))
	o.frames(2)
	if _, ok := o.w.FindButton("Technicals"); ok {
		t.Error("the overlay has the column sets as tabs")
	}
	o.press("Overview")
	o.pressText("Technicals")
	if q := o.fake.last(t); !slices.Contains(q.Columns, "rsi") {
		t.Errorf("the dropdown's pick asked for %v", q.Columns)
	}
}

// The column sets' tabs switch the columns that are asked for and shown.
func TestATabAsksForItsColumns(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	h.press("Technicals")
	if q := fake.last(t); !slices.Equal(q.Columns, append([]string{"close"}, scrTechnical...)) || q.Offset != 0 {
		t.Errorf("Technicals asked %+v", q)
	}
	if _, ok := h.inTable("RSI (14)"); !ok {
		t.Error("the table has no RSI column")
	}
	if _, ok := h.inTable("Mkt cap"); ok {
		t.Error("the table kept a column of the other set")
	}
}

// A pill's menu has its presets as two-line rows, Manual setup and, with a filter, Reset; a pick filters,
// and the pill says what it keeps.
func TestAPillFilters(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	h.press("Mkt cap")
	if !h.has("Mega") || !h.has("200B USD and above") || !h.has(manualName) || h.has(resetName) {
		t.Fatal("the pill's menu lacks a preset, its hint or Manual setup, or has Reset without a filter")
	}
	h.pressText("Large")
	q := fake.last(t)
	if len(q.Filters) != 1 || q.Filters[0].Op != "between" || q.Filters[0].Value != 1e10 || q.Offset != 0 {
		t.Fatalf("the preset asked %+v", q)
	}
	if _, ok := h.w.FindButton("Mkt cap 10B to 200B"); !ok {
		t.Error("the pill doesn't say what it keeps")
	}
	// Manual setup: an operator and a number.
	h.press("Price")
	h.pressText(manualName)
	h.frames(1)
	h.w.Type("150")
	h.frames(1)
	h.press(applyName)
	q = fake.last(t)
	if len(q.Filters) != 2 || q.Filters[1].Column != "close" || q.Filters[1].Op != ">" || q.Filters[1].Value != 150 {
		t.Fatalf("Manual setup asked %+v", q.Filters)
	}
	// What can't be read stays in the dialog, said.
	h.press("Vol")
	h.pressText(manualName)
	h.frames(1)
	h.w.Type("lots")
	h.frames(1)
	n := len(fake.asked())
	h.press(applyName)
	if len(fake.asked()) != n || !h.hasPart("isn't a number") {
		t.Error("a number that can't be read was sent, or nothing said so")
	}
	h.press(cancelName)
	// Reset takes the filter away.
	h.press("Mkt cap 10B to 200B")
	h.pressText(resetName)
	if q = fake.last(t); len(q.Filters) != 1 || q.Filters[0].Column != "close" {
		t.Errorf("after Reset: %+v", q.Filters)
	}
	// The custom condition's preset is sent as rules.
	h.press(customName)
	h.pressText("RSI below 30")
	if q = fake.last(t); len(q.Filters) != 2 || len(q.Filters[1].Rules) == 0 {
		t.Errorf("the custom condition asked %+v", q.Filters)
	}
}

// A filter that leaves nothing: the table says that no symbol matches and offers to clear the filters.
func TestNoMatchSaysSo(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	h.press("Price")
	h.pressText("5 and below")
	if q := fake.last(t); len(q.Filters) != 1 {
		t.Fatalf("the filter wasn't asked: %+v", q)
	}
	if !h.has(noMatchText) || h.has("AAPL") {
		t.Fatal("a filter that leaves nothing doesn't say so")
	}
	h.press(clearName)
	if q := fake.last(t); len(q.Filters) != 0 {
		t.Errorf("Clear filters asked %+v", q.Filters)
	}
	if h.has(noMatchText) || !h.has("AAPL") {
		t.Error("the rows didn't come back")
	}
}

// India without an Upstox key: the Nifty 100's rows, and a line that says why and names Upstox, with a
// link to its key in Settings.
func TestAMissingMarketSaysWhy(t *testing.T) {
	india := make([]market.ScreenRow, 100)
	for i := range india {
		india[i] = scrRow("NSE:N"+itoa(i), "Nifty "+itoa(i), 100+float64(i), 0.1, 1e6, 0, "Financial Services")
	}
	fake := scrUS()
	fake.rows[mktIndia] = india
	fake.missing = map[string]*market.Missing{mktIndia: {What: "The Nifty 500", Why: "Without an Upstox key the India screener is the Nifty 100, priced from Yahoo.", Provider: "upstox"}}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	h.press("US")
	h.pressText("India")
	if q := fake.last(t); q.Market != mktIndia || slices.Contains(q.Columns, "market_cap") {
		t.Fatalf("India asked %+v", q)
	}
	if h.p.total != 100 || !h.has("N0") {
		t.Errorf("India has %d rows: %v", h.p.total, scrTexts(h.w))
	}
	if !h.hasPart("Without an Upstox key") || !h.hasPart("The Nifty 500") {
		t.Error("nothing says what is missing and why")
	}
	if _, ok := h.w.FindButton("Mkt cap"); ok {
		t.Error("India has a pill for the market cap, which its sources don't fill")
	}
	h.press("Add a key for Upstox in Settings")
	if !slices.Equal(h.settings, []string{"upstox"}) {
		t.Errorf("the link opened %v", h.settings)
	}

	// A market nothing answers for has the sentence in the table's place, never a blank page.
	down := &scrFake{answer: func(market.ScreenQuery) (market.ScreenPage, error) {
		return market.ScreenPage{Missing: &market.Missing{What: "US stocks", Why: "No source answered. Nasdaq: 503"}}, nil
	}}
	d := scrOpen(t, "/screener/", down, Options{}, image.Pt(1280, 800))
	d.frames(2)
	if !d.has("US stocks") || !d.hasPart("No source answered") || d.has(noMatchText) {
		t.Error("a market without an answer doesn't say what is missing")
	}
	// A request that fails says so, and can be tried again.
	bad := &scrFake{err: errors.New("the host didn't answer")}
	b := scrOpen(t, "/screener/", bad, Options{}, image.Pt(1280, 800))
	b.frames(2)
	if !b.hasPart("the host didn't answer") {
		t.Fatal("a failed request says nothing")
	}
	bad.mu.Lock()
	bad.err, bad.rows = nil, map[string][]market.ScreenRow{mktUS: scrFewRows()}
	bad.mu.Unlock()
	b.press(retryName)
	if !b.has("AAPL") {
		t.Error("Try again didn't ask again")
	}
	// A page without a market says so.
	none := scrOpen(t, "/screener/", nil, Options{}, image.Pt(1280, 800))
	none.frames(2)
	if !none.hasPart("no market data") {
		t.Error("a page without a market is blank")
	}
}

// The line over the table says how many symbols there are, whose data it is, how old, and when it came;
// a delayed market's rows carry TradingView's letter.
func TestTheFreshnessLine(t *testing.T) {
	fake := scrUS()
	fake.fresh = series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Nasdaq"}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	if want := "5 symbols · Nasdaq · 15 min delayed · as of 14:32"; !h.has(want) {
		t.Errorf("no line %q among %v", want, scrTexts(h.w))
	}
	if !h.has("D") {
		t.Error("a delayed market's rows have no letter")
	}
	// Live data has no letter and no word for its age.
	live := scrUS()
	live.fresh = series.Freshness{Kind: series.Live, Source: "Binance"}
	l := scrOpen(t, "/screener/", live, Options{}, image.Pt(1280, 800))
	l.frames(2)
	if !l.has("5 symbols · Binance · as of 14:32") || l.has("D") {
		t.Errorf("the live line is wrong: %v", scrTexts(l.w))
	}
	// A minute later the rows in view are asked again, and the line says the new time.
	n := len(live.asked())
	l.now = l.now.Add(61 * time.Second)
	l.frames(2)
	if len(live.asked()) != n+1 || !l.has("5 symbols · Binance · as of 14:33") {
		t.Errorf("after a minute: %d more requests, %v", len(live.asked())-n, scrTexts(l.w))
	}
	// The refresh button asks at once.
	l.press(refreshName)
	if len(live.asked()) != n+2 {
		t.Error("Refresh didn't ask")
	}
}

func scrTexts(w *kittest.Window) []string {
	var out []string
	for _, tx := range w.Texts() {
		out = append(out, tx.Text)
	}
	return out
}

// The screen's menu saves the screen under a name, in one update, and opens a saved one; Save shows once
// the screen differs from what was opened.
func TestTheScreensMenu(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	if _, ok := h.w.FindButton(saveName); ok {
		t.Error("Save shows on an unchanged screen")
	}
	h.press("Mkt cap")
	h.pressText("Large")
	h.press(saveName)
	h.frames(1)
	h.w.Type("Large caps")
	h.frames(1)
	h.w.Press(key.NameReturn, 0) // the page's own Save is under the dialog
	h.frames(2)
	if h.mem.updates != 1 || len(h.mem.st.Screens) != 1 || !h.has("Large caps") {
		t.Fatalf("%d updates, %d screens", h.mem.updates, len(h.mem.st.Screens))
	}
	if _, ok := h.w.FindButton(saveName); ok {
		t.Error("Save shows on a screen that was just saved")
	}
	// The default screen is in the menu, and so is the saved one.
	h.press("Large caps")
	h.pressText("All stocks")
	if q := fake.last(t); len(q.Filters) != 0 || !h.has("All stocks") {
		t.Fatalf("the default screen asked %+v", q)
	}
	h.press("All stocks")
	h.pressText("Large caps")
	if q := fake.last(t); len(q.Filters) != 1 || q.Filters[0].Column != "market_cap" {
		t.Fatalf("the saved screen asked %+v", q)
	}
	// Delete takes it away and shows the default.
	h.press("Large caps")
	h.pressText(deleteName)
	if len(h.mem.st.Screens) != 0 || h.mem.updates != 2 || !h.has("All stocks") {
		t.Errorf("after the delete: %d screens, %d updates", len(h.mem.st.Screens), h.mem.updates)
	}
}

// On the desktop the menu bar has ⌘C, ⌘V, ⌘A and ⌘Z, which then never reach the window: the page takes
// the Edit menu's commands for the field that has the keyboard, and has them off without one.
func TestThePageTakesTheEditMenu(t *testing.T) {
	h := scrOpen(t, "/screener/", scrUS(), Options{}, image.Pt(1280, 800))
	h.frames(2)
	ed, ok := pages.Page(h.p).(pages.Editor)
	if !ok {
		t.Fatal("the page takes no Edit commands")
	}
	for _, op := range pages.EditOps() {
		if ed.CanEdit(op) {
			t.Errorf("without a field the page takes the Edit command %d", op)
		}
	}
	h.press(customName)
	h.pressText(editName)
	h.frames(2)
	h.w.Type(`{"rules":[]}`)
	h.frames(2)
	if !ed.CanEdit(pages.EditPaste) || !ed.CanEdit(pages.EditSelectAll) || !ed.CanEdit(pages.EditUndo) {
		t.Fatal("with the dialog's field typed in, the page takes no Edit commands")
	}
	// Select All, then typing replaces all of it.
	h.edits = append(h.edits, pages.EditSelectAll)
	h.frames(2)
	h.w.Type("x")
	h.frames(2)
	if got := h.p.dlgText.Text(); got != "x" {
		t.Errorf("after Select All and a letter the field has %q", got)
	}
	// With the dialog closed there is no field, and the commands are off again.
	h.press(cancelName)
	h.frames(2)
	if ed.CanEdit(pages.EditPaste) {
		t.Error("the page takes Paste after its dialog closed")
	}
}

// In the overlay the filters are behind one Filters button, 96 × 34, which says how many are set (32.5);
// a click shows the pills under it, and another hides them.
func TestTheOverlaysFiltersButton(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{Compact: true}, image.Pt(640, 734))
	h.frames(2)
	b, ok := h.w.FindButton(filtersName)
	if !ok || b.Dx() != 96 || b.Dy() != 34 {
		t.Fatalf("the Filters button is at %v, want 96 × 34", b)
	}
	sel, _ := h.w.FindButton("Overview")
	if sel.Min.Y != b.Min.Y || sel.Min.X <= b.Max.X {
		t.Errorf("the column sets' dropdown at %v isn't beside Filters at %v", sel, b)
	}
	// Pills whose names no column of the table has.
	for _, pill := range []string{"RSI (14)", "Tech rating", customName, "US"} {
		if _, ok := h.w.FindButton(pill); ok {
			t.Errorf("the pill %q shows before Filters is pressed", pill)
		}
	}
	top := h.p.tableRect.Min.Y
	h.press(filtersName)
	if _, ok := h.w.FindButton("RSI (14)"); !ok || h.p.tableRect.Min.Y <= top {
		t.Fatal("Filters didn't show the pills over the table")
	}
	if _, ok := h.w.FindButton("US"); !ok {
		t.Error("the market switch isn't with the pills")
	}
	h.press("Mkt cap")
	h.pressText("Mega")
	h.press("Price")
	h.pressText("Above 100")
	if q := fake.last(t); len(q.Filters) != 2 {
		t.Fatalf("two pills asked %+v", q.Filters)
	}
	if _, ok := h.w.Find("2"); !ok {
		t.Error("the Filters button doesn't count the filters")
	}
	h.press(filtersName)
	if _, ok := h.w.FindButton("Mkt cap ≥ 200B"); ok || h.p.tableRect.Min.Y != top {
		t.Error("a second click on Filters left the pills")
	}
	if _, ok := h.w.Find("2"); !ok {
		t.Error("with the pills hidden the button lost its count")
	}
	// The page has its pills always, and no Filters button.
	p := scrOpen(t, "/screener/", scrUS(), Options{}, image.Pt(1280, 800))
	p.frames(2)
	if _, ok := p.w.FindButton(filtersName); ok {
		t.Error("the page has a Filters button")
	}
}
