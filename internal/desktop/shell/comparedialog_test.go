package shell

import (
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/chart"
)

// compareDialogShell is a shell with one chart of X:A whose search finds ETH's results.
func compareDialogShell(t *testing.T) *testShell {
	t.Helper()
	ts := searchShellOn(t, `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]}`, image.Pt(1280, 800), 1, map[string][]Symbol{"ETH": ethResults, "BTC": btcResults})
	return ts
}

var btcResults = []Symbol{{ID: "BINANCE:BTCUSDT", Name: "Bitcoin / TetherUS", Type: "crypto", Exchange: "Binance"}}

// openCompareTyped opens the dialog with the header's button and types text in its field.
func (ts *testShell) openCompareTyped(t *testing.T, text string) {
	t.Helper()
	press(t, ts.w, "Compare symbols")
	if text == "" {
		ts.w.Frame()
		return
	}
	ts.w.Type(text)
	ts.awaitSearch(t)
}

// compareRowAt is where row i of the dialog's list is, in px of the window at 1×.
func (ts *testShell) compareRowAt(i int) image.Rectangle {
	card := ts.search.dialog.Rect()
	top := card.Min.Y + searchFieldTop + searchFieldH + searchFieldBottom + searchListGap + searchListTop + i*searchRowH
	return image.Rect(card.Min.X, top, card.Max.X, top+searchRowH)
}

// The button is after the symbol at 188, 38 × 38, and says what it is (section 2 and 31.1).
func TestTheCompareButton(t *testing.T) {
	ts := compareDialogShell(t)
	ts.w.Frame()
	if r := ts.headerItemRect("compare"); r != image.Rect(188, 0, 226, 38) {
		t.Errorf("the compare button is at %v, want 188, 0, 226, 38", r)
	}
	if r := button(t, ts.w, "Compare symbols"); r != image.Rect(188, 0, 226, 38) {
		t.Errorf("the labelled button is at %v", r)
	}
	if ts.searchOpen() {
		t.Fatal("the dialog is open before a click")
	}
	press(t, ts.w, "Compare symbols")
	if !ts.searchOpen() || !ts.search.compare {
		t.Errorf("a click opened the dialog %v, in Compare's mode %v", ts.searchOpen(), ts.search.compare)
	}
}

// The dialog is symbol search's card in Compare's mode: 840 × 565, in the middle, with the field first and no
// head, close button or foot (section 31.4).
func TestTheDialogHasNoTitle(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "")
	card := ts.search.dialog.Rect()
	if card.Dx() != 840 || card.Dy() != 565 {
		t.Errorf("the card is %v", card.Size())
	}
	if mid := image.Pt((card.Min.X+card.Max.X)/2, (card.Min.Y+card.Max.Y)/2); mid.X != 640 || mid.Y < 399 || mid.Y > 401 {
		t.Errorf("the card's middle is %v", mid)
	}
	if r, ok := ts.w.Find("Symbol, ISIN, or CUSIP"); !ok || r.Min.X != 272 || r.Min.Y < card.Min.Y || r.Max.Y > card.Min.Y+searchFieldTop+searchFieldH {
		t.Errorf("the placeholder is at %v (%v)", r, ok)
	}
	for _, name := range []string{"Close", "Cancel"} {
		if _, ok := ts.w.FindButton(name); ok {
			t.Errorf("the dialog has a %s button", name)
		}
	}
	if _, ok := ts.w.Find(searchHint[:20]); ok {
		t.Error("the dialog has symbol search's foot")
	}
	if !ts.typing() {
		t.Error("the field doesn't have the keyboard")
	}
}

// With the field empty the dialog shows "Recent symbols" over the compares added last and then the defaults.
func TestTheEmptyDialogOffersRecentsAndDefaults(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "")
	if _, ok := ts.w.Find("RECENT SYMBOLS"); !ok {
		t.Fatal("no Recent symbols")
	}
	for _, tk := range []string{"^GSPC", "^NDX", "^DJI", "^N225", "^GDAXI", "^FTSE"} {
		if _, ok := ts.w.Find(tk); !ok {
			t.Errorf("no default %s", tk)
		}
	}
	ts.addCompare(ts.cur(), "BINANCE:ETHUSDT", chart.ComparePercent)
	ts.w.Frame()
	first, ok1 := ts.w.Find("ETHUSDT")
	second, ok2 := ts.w.Find("^GSPC")
	if !ok1 || !ok2 || first.Min.Y >= second.Min.Y {
		t.Errorf("the last compare isn't first: %v %v", first, second)
	}
}

// Under the pointer a row shows three pills, 24 high and 8 apart, in the order of the scales.
func TestTheRowsPillsUnderThePointer(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "eth")
	for _, name := range []string{"Same % scale", "New price scale", "New pane"} {
		if _, ok := ts.w.FindButton(name); ok {
			t.Errorf("%q is there without a pointer on the row", name)
		}
	}
	row := ts.compareRowAt(1)
	ts.w.Move(float32(row.Min.X+100), float32(row.Min.Y+20))
	ts.w.Frame()
	var rs []image.Rectangle
	for _, name := range []string{"Same % scale", "New price scale", "New pane"} {
		r, ok := ts.w.FindButton(name)
		if !ok {
			t.Fatalf("no %q under the pointer", name)
		}
		if r.Dy() != 24 || r.Min.Y < row.Min.Y || r.Max.Y > row.Max.Y {
			t.Errorf("%q is at %v in the row %v", name, r, row)
		}
		rs = append(rs, r)
	}
	if rs[0].Max.X+8 != rs[1].Min.X || rs[1].Max.X+8 != rs[2].Min.X || rs[2].Max.X != row.Max.X-searchRowPad {
		t.Errorf("the pills are at %v", rs)
	}
}

// A click on the row itself adds on Same % scale, and the dialog stays open for the next one.
func TestTheDialogStaysOpenForMore(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "eth")
	row := ts.compareRowAt(1)
	ts.w.Click(float32(row.Min.X+60), float32(row.Min.Y+20))
	ts.w.Frame()
	p := ts.paneNow(0)
	if !slices.Equal(p.Compare, []string{"COINBASE:ETHUSD"}) || optOf(t, p, "COINBASE:ETHUSD").Scale != nil {
		t.Errorf("compare %v, options %+v", p.Compare, optOf(t, p, "COINBASE:ETHUSD"))
	}
	if !ts.searchOpen() {
		t.Fatal("the dialog closed after the pick")
	}
	// What was added is marked, and a click on it again changes nothing.
	n := ts.changes(t)
	ts.w.Click(float32(row.Min.X+60), float32(row.Min.Y+20))
	ts.w.Frame()
	if *n != 0 {
		t.Errorf("a second click on the same row made %d updates", *n)
	}
	ts.w.Click(float32(ts.compareRowAt(0).Min.X+60), float32(ts.compareRowAt(0).Min.Y+20))
	ts.w.Frame()
	if got := ts.paneNow(0).Compare; !slices.Equal(got, []string{"COINBASE:ETHUSD", "BINANCE:ETHUSDT"}) {
		t.Errorf("compare %v", got)
	}
}

// Each pill adds on its own scale.
func TestThePillsAddOnTheirScales(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "eth")
	for i, tc := range []struct {
		pill  string
		scale string
	}{{"New price scale", "price"}, {"New pane", "pane"}, {"Same % scale", ""}} {
		row := ts.compareRowAt(i)
		ts.w.Move(float32(row.Min.X+100), float32(row.Min.Y+20))
		ts.w.Frame()
		r := button(t, ts.w, tc.pill)
		ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
		ts.w.Frame()
		sym := ethResults[i].ID
		o := optOf(t, ts.paneNow(0), sym)
		if got := str(o.Scale); (tc.scale == "" && o.Scale != nil) || (tc.scale != "" && got != tc.scale) {
			t.Errorf("%s on %q: scale %s", sym, tc.pill, got)
		}
		if !slices.Contains(ts.paneNow(0).Compare, sym) {
			t.Errorf("%s isn't in compare after %q", sym, tc.pill)
		}
	}
}

// The chart's own symbol is shown but takes no click.
func TestTheDialogsOwnSymbolRowDoesNothing(t *testing.T) {
	ts := compareDialogShell(t)
	ts.openCompareTyped(t, "btc")
	n := ts.changes(t)
	row := ts.compareRowAt(0)
	ts.w.Click(float32(row.Min.X+60), float32(row.Min.Y+20))
	ts.w.Frame()
	if len(ts.paneNow(0).Compare) != 0 || *n != 0 {
		t.Errorf("compare %v after %d updates", ts.paneNow(0).Compare, *n)
	}
	ts.w.Move(float32(row.Min.X+100), float32(row.Min.Y+20))
	ts.w.Frame()
	if _, ok := ts.w.FindButton("New pane"); ok {
		t.Error("the chart's own symbol has pills")
	}
}

// The dialog belongs to the chart it was opened for: it adds there after another chart became active.
func TestTheDialogAddsToItsOwnChart(t *testing.T) {
	ts := gridShell(t, `{"layout":"2h","panes":[{"symbol":"X:A","tf":"1h"},{"symbol":"X:B","tf":"1h"}]}`)
	ts.openCompare(nil)
	ts.search.pick("X:C")
	if got := ts.openLayoutNow().Panes; !slices.Equal(got[0].Compare, []string{"X:C"}) || len(got[1].Compare) != 0 {
		t.Errorf("compares %v and %v", got[0].Compare, got[1].Compare)
	}
}
