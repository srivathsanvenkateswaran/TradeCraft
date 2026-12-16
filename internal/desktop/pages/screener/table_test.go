package screener

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// The header row is 50 high with the columns' short names, the rows 41 (32.5). A row has the ticker, the
// company's name, the price in its decimals, the change signed, and large numbers as 1.2T and 340B; what a
// row lacks is a dash.
func TestTheTablesHeaderAndRows(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	table := h.p.tableRect
	if table.Empty() || table.Max.Y != 800 || table.Dx() != 1280 {
		t.Fatalf("the table is at %v", table)
	}
	for _, title := range []string{"Symbol", "Price", "Chg %", "Vol", "Mkt cap", "Sector"} {
		r, ok := h.inTable(title)
		if !ok {
			t.Fatalf("the header has no %q", title)
		}
		if mid := (r.Min.Y + r.Max.Y) / 2; mid < table.Min.Y+20 || mid > table.Min.Y+30 {
			t.Errorf("%q is at %v in a header from %d, want in the middle of 50", title, r, table.Min.Y)
		}
	}
	nvda, ok := h.w.Find("NVDA")
	aapl, ok2 := h.w.Find("AAPL")
	msft, ok3 := h.w.Find("MSFT")
	if !ok || !ok2 || !ok3 {
		t.Fatal("the rows have no tickers")
	}
	if aapl.Min.Y-nvda.Min.Y != 41 || msft.Min.Y-aapl.Min.Y != 41 {
		t.Errorf("rows are %d and %d apart, want 41", aapl.Min.Y-nvda.Min.Y, msft.Min.Y-aapl.Min.Y)
	}
	if mid := (nvda.Min.Y + nvda.Max.Y) / 2; mid < table.Min.Y+50+17 || mid > table.Min.Y+50+24 {
		t.Errorf("the first row's ticker is at %v under a header of 50 from %d", nvda, table.Min.Y)
	}
	for _, s := range []string{"Apple Inc.", "189.84", "+1.23%", "−0.50%", "0.00%", "56.1 M", "1.2 T", "340 B", "1,420.50", "Technology", "Energy", "—"} {
		if !h.has(s) {
			t.Errorf("no cell says %q among %v", s, scrTexts(h.w))
		}
	}
	// Numbers are at their column's right, under its title's right end.
	price, _ := h.inTable("Price")
	cell, _ := h.w.Find("189.84")
	unit, _ := h.w.Find("USD")
	if unit.Max.X != price.Max.X || cell.Max.X >= unit.Min.X {
		t.Errorf("the price %v and its USD %v aren't under the title's right end %v", cell, unit, price)
	}
}

// How a cell reads and is coloured.
func TestCells(t *testing.T) {
	th := theme.Dark
	for _, c := range []struct {
		kind  string
		v     float64
		text  string
		color any
	}{
		{"price", 189.84, "189.84", th.Text}, {"price", 47884.32, "47,884.32", th.Text}, {"price", 0.00002314, "0.00002314", th.Text},
		{"price", 0.3141, "0.3141", th.Text}, {"price", 1.0865, "1.0865", th.Text}, {"price", 5.5, "5.50", th.Text}, {"price", 12, "12.00", th.Text},
		{"percent", 1.234, "+1.23%", th.Up}, {"percent", -10.356, "−10.36%", th.Down}, {"percent", 0, "0.00%", th.Text},
		{"money", 1.2e12, "1.2 T", th.Text}, {"money", 3.4e11, "340 B", th.Text}, {"number", 5.61e7, "56.1 M", th.Text},
		{"number", 8_890_000, "8.89 M", th.Text}, {"money", 4.74e12, "4.74 T", th.Text}, {"number", 430_430, "430.43 K", th.Text}, // tradingview.com's screener, 16 Dec 2026
		{"number", 54.321, "54.32", th.Text}, {"number", -0.5321, "−0.53", th.Text},
		{"rating", 0.7, "Strong buy", th.Up}, {"rating", 0.3, "Buy", th.Up}, {"rating", 0, "Neutral", th.Text},
		{"rating", -0.3, "Sell", th.Down}, {"rating", -0.9, "Strong sell", th.Down},
	} {
		text, col := scrCellText(th, market.Column{Kind: c.kind}, c.v)
		if text != c.text || col != c.color {
			t.Errorf("%s %v reads %q in %v, want %q in %v", c.kind, c.v, text, col, c.text, c.color)
		}
	}
}

// A click on a column's title asks the source for the rows sorted by it, the largest first, and a second
// click for the reverse; the title shows which way.
func TestSortingByAColumn(t *testing.T) {
	fake := &scrFake{rows: map[string][]market.ScreenRow{mktUS: scrManyRows(300)}}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	if q := fake.last(t); q.Sort != "" || q.Offset != 0 || q.Limit != scrChunk {
		t.Fatalf("the first request is %+v", q)
	}
	h.pressHeader("Chg %")
	q := fake.last(t)
	if q.Sort != "change" || !q.Desc || q.Offset != 0 {
		t.Fatalf("a click on Chg %% asked %+v", q)
	}
	most, least := -100.0, 100.0
	for _, r := range fake.rows[mktUS] {
		most, least = max(most, r.Values["change"]), min(least, r.Values["change"])
	}
	if h.p.rows[0].Values["change"] != most || !h.has("↓") {
		t.Errorf("the largest change isn't first, or the title has no arrow: %v", scrTexts(h.w)[:40])
	}
	h.pressHeader("Chg %")
	if q = fake.last(t); q.Sort != "change" || q.Desc {
		t.Fatalf("a second click asked %+v", q)
	}
	if h.p.rows[0].Values["change"] != least || !h.has("↑") {
		t.Error("the smallest change isn't first after the second click")
	}
	// A text column starts at A.
	h.pressHeader("Sector")
	if q = fake.last(t); q.Sort != "sector" || q.Desc {
		t.Errorf("a click on Sector asked %+v", q)
	}
}

// With every row in memory a sort asks nothing: the rows are put in the source's order here.
func TestSortingInMemory(t *testing.T) {
	fake := scrUS()
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(2)
	n := len(fake.asked())
	h.pressHeader("Price")
	if len(fake.asked()) != n {
		t.Fatal("a sort of rows that are all here asked the source")
	}
	var got []string
	for _, r := range h.p.rows {
		got = append(got, r.Symbol)
	}
	if want := []string{"US:MSFT", "US:AAPL", "US:NVDA", "US:XOM", "US:NEWCO"}; !slices.Equal(got, want) {
		t.Errorf("by price, the largest first: %v, want %v (a row without a price last)", got, want)
	}
	h.pressHeader("Price")
	got = got[:0]
	for _, r := range h.p.rows {
		got = append(got, r.Symbol)
	}
	if want := []string{"US:XOM", "US:NVDA", "US:AAPL", "US:MSFT", "US:NEWCO"}; !slices.Equal(got, want) {
		t.Errorf("by price, the smallest first: %v, want %v", got, want)
	}
}

// The table asks for a page of rows at a time: the first when it is shown, the next as the table scrolls
// to it, each once.
func TestScrollingAsksTheNextRows(t *testing.T) {
	fake := &scrFake{rows: map[string][]market.ScreenRow{mktUS: scrManyRows(300)}}
	h := scrOpen(t, "/screener/", fake, Options{}, image.Pt(1280, 800))
	h.frames(3)
	offsets := func() []int {
		var out []int
		for _, q := range fake.asked() {
			out = append(out, q.Offset)
		}
		return out
	}
	if got := offsets(); !slices.Equal(got, []int{0}) {
		t.Fatalf("shown, the table asked for the rows at %v", got)
	}
	x, y := float32(600), float32(h.p.tableRect.Min.Y+200)
	h.w.Scroll(x, y, 0, 41*70)
	h.frames(3)
	if got := offsets(); !slices.Equal(got, []int{0, 100}) {
		t.Fatalf("scrolled to row 70, the table asked for the rows at %v", got)
	}
	h.w.Scroll(x, y, 0, 41*400)
	h.frames(3)
	if got := offsets(); !slices.Equal(got, []int{0, 100, 200}) {
		t.Fatalf("scrolled to the end, the table asked for the rows at %v", got)
	}
	if !h.has("S0299") {
		t.Error("the last row isn't shown at the end")
	}
	h.w.Scroll(x, y, 0, -41*400)
	h.frames(3)
	if got := offsets(); len(got) != 3 {
		t.Errorf("rows that are here were asked for again: %v", got)
	}
}

// A click on a row shows its symbol on the chart.
func TestARowClickOpensTheChart(t *testing.T) {
	h := scrOpen(t, "/screener/", scrUS(), Options{}, image.Pt(1280, 800))
	h.frames(2)
	r, _ := h.w.Find("MSFT")
	h.w.Click(float32(r.Max.X+300), float32(r.Min.Y+4))
	h.frames(2)
	if !slices.Equal(h.opened, []string{"US:MSFT"}) {
		t.Errorf("the click opened %v", h.opened)
	}
	// The overlay marks the row of the chart's symbol.
	o := scrOpen(t, "/screener/", scrUS(), Options{Compact: true, Current: func() string { return "US:AAPL" }}, image.Pt(640, 734))
	o.frames(2)
	if o.p.table.Selected != 1 {
		t.Errorf("the chart's symbol is row 1, and row %d is marked", o.p.table.Selected)
	}
}

// A window too narrow for every column leaves columns out from the right, and never draws one over another.
func TestANarrowTableDropsColumns(t *testing.T) {
	h := scrOpen(t, "/screener/", scrUS(), Options{Compact: true}, image.Pt(420, 600))
	h.frames(2)
	_, sym := h.inTable("Symbol")
	_, price := h.inTable("Price")
	if _, sector := h.inTable("Sector"); !sym || !price || sector {
		t.Errorf("a table 420 wide shows %v", scrTexts(h.w))
	}
	for _, tx := range h.w.Texts() {
		if tx.Bounds.Max.X > 420 {
			t.Errorf("%q is drawn to %d in a window of 420", tx.Text, tx.Bounds.Max.X)
		}
	}
}
