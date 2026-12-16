package shell

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
)

// wlSectioned is a list with a row before its sections, a section of two and one of two.
const wlSectioned = `{"watchlists":{"Main":["US:SPY","###TECH","US:AAPL","US:NVDA","###CRYPTO","BINANCE:BTCUSDT","BINANCE:ETHUSDT"],` +
	`"Swing":["US:MSFT"]},"activeWatchlist":"Main","panes":[{"symbol":"US:SPY"}]}`

// wlHeadingRow is where the heading of the section called name is, which the test fails without.
func (ts *testShell) wlHeadingRow(t *testing.T, name string) image.Rectangle {
	t.Helper()
	r, ok := findIn(ts.w, ts.rowsRect(), strings.ToUpper(name))
	if !ok {
		t.Fatalf("there is no heading %s: %q", name, ts.tickers())
	}
	// The name's line of 16 is in the middle of the heading's lower 30, 14 under its top (6.4).
	rows := ts.rowsRect()
	top := r.Min.Y - int(14*ts.scale())
	return image.Rect(rows.Min.X, top, rows.Max.X, top+int(wlSectionHeight*ts.scale()))
}

// A section is asked its name, and goes after the row its menu was opened on, in one change.
func TestAddSectionAsksItsName(t *testing.T) {
	ts := watchShell(t, twoLists, 1)
	n := wlCountUpdates(t, ts, "watchlists")
	ts.rightClickWatchRow(1) // ETHUSDT
	ts.wlPickRowMenu(t, "Add section…", "")
	ts.w.Frame()
	if _, ok := ts.w.Find("Add section"); !ok {
		t.Fatal("no dialog asks the section's name")
	}
	ts.w.Type("Majors")
	ts.w.Frame()
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	want := []string{"BINANCE:BTCUSDT", "BINANCE:ETHUSDT", "###Majors", "US:AAPL"}
	if got := ts.listOf("Main"); !slices.Equal(got, want) {
		t.Errorf("Main is %q, want %q", got, want)
	}
	if *n != 1 {
		t.Errorf("%d changes, want 1", *n)
	}
	// The list menu's Add section puts one at the list's end.
	ts.toggleWatchMenu()
	ts.w.Frame()
	i := slices.Index(ts.menuLabels(), "Add section…")
	if i < 0 {
		t.Fatalf("the list menu is %q", ts.menuLabels())
	}
	ts.watchlist.menu.Close(&ts.host)
	ts.watchlist.woven.pick(i)
	ts.w.Frame()
	ts.w.Type("End")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if got := ts.listOf("Main"); got[len(got)-1] != "###End" {
		t.Errorf("Main is %q", got)
	}
}

// A section's heading has a chevron at 16 and its name in capitals at 42, and stays at the top while its rows
// scroll under it (6.4). It is 36 high where a row is 30, as measured on tradingview.com (6.4) and on TradingView
// Desktop (47.4): a line, 6 of room, then the chevron and the name in the middle of 30, whose last pixel is the
// next row's line.
func TestTheSectionHeading(t *testing.T) {
	var syms []string
	for i := range 30 {
		syms = append(syms, fmt.Sprintf(`"X:S%02d"`, i))
	}
	ts := openTestShell(t, `{"watchlists":{"Main":["US:SPY","###MANY",`+strings.Join(syms, ",")+`]},"activeWatchlist":"Main"}`,
		&memPrefs{}, image.Pt(1280, 600), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	h := ts.wlHeadingRow(t, "MANY")
	name, _ := findIn(ts.w, h, "MANY")
	if name.Min.X-h.Min.X != wlSectionName {
		t.Errorf("the name is at %d, measured 42", name.Min.X-h.Min.X)
	}
	if _, ok := ts.w.FindButtonIn("Collapse MANY", h); !ok {
		t.Error("the heading has no chevron that collapses it")
	}
	if got := ts.tickers(); got[0] != "SPY" || got[1] != "S00" {
		t.Errorf("the rows are %q", got)
	}
	if above, below := ts.rowOf(t, "SPY"), ts.rowOf(t, "S00"); h.Min.Y != above.Max.Y || below.Min.Y != h.Min.Y+36 || below.Dy() != 30 {
		t.Errorf("the heading is at %v, the row above it at %v and the one below at %v: want the heading 36 high between them", h, above, below)
	}
	if b, ok := ts.w.FindButtonIn("Collapse MANY", h); !ok || b.Dy() != 36 {
		t.Errorf("the heading's button is %v (%v), want it 36 high", b, ok)
	}
	rows := ts.rowsRect()
	ts.w.Scroll(float32(rows.Min.X+50), float32(rows.Min.Y+100), 0, 300)
	ts.w.Frame()
	k, at := ts.watchlist.table.Stuck()
	if k < 0 || ts.watchlist.secs[k].section != "###MANY" || at.Min.Y != 0 || at.Dy() != 36 {
		t.Errorf("the heading at the top is section %d at %v, want it 36 high at the top", k, at)
	}
}

// A click on a section's heading collapses it, and another opens it; nothing is saved (P).
func TestCollapsingASection(t *testing.T) {
	ts := watchShell(t, wlSectioned, 1)
	n := wlCountUpdates(t, ts, "watchlists")
	h := ts.wlHeadingRow(t, "TECH")
	ts.w.Click(float32(h.Min.X+60), float32(h.Min.Y+10))
	ts.w.Frame()
	if got := ts.tickers(); !slices.Equal(got, []string{"SPY", "BTCUSDT", "ETHUSDT"}) {
		t.Errorf("collapsed, the rows are %q", got)
	}
	h = ts.wlHeadingRow(t, "TECH")
	ts.w.Click(float32(h.Min.X+60), float32(h.Min.Y+10))
	ts.w.Frame()
	if got := ts.tickers(); !slices.Equal(got, []string{"SPY", "AAPL", "NVDA", "BTCUSDT", "ETHUSDT"}) {
		t.Errorf("opened, the rows are %q", got)
	}
	if *n != 0 {
		t.Errorf("collapsing changed the state %d times", *n)
	}
}

// A row dragged into a section goes there: below a row of it, or to its top over its heading's lower half.
func TestDraggingIntoASection(t *testing.T) {
	ts := watchShell(t, wlSectioned, 1)
	from := ts.rowOf(t, "SPY")
	to := ts.rowOf(t, "NVDA")
	ts.w.Drag(float32(from.Min.X+40), float32(from.Min.Y+15), float32(to.Min.X+40), float32(to.Max.Y-5), 8)
	ts.w.Frame()
	want := []string{"###TECH", "US:AAPL", "US:NVDA", "US:SPY", "###CRYPTO", "BINANCE:BTCUSDT", "BINANCE:ETHUSDT"}
	if got := ts.listOf("Main"); !slices.Equal(got, want) {
		t.Fatalf("Main is %q, want %q", got, want)
	}
	from = ts.rowOf(t, "ETHUSDT")
	h := ts.wlHeadingRow(t, "TECH")
	ts.w.Drag(float32(from.Min.X+40), float32(from.Min.Y+15), float32(h.Min.X+40), float32(h.Max.Y-5), 8)
	ts.w.Frame()
	want = []string{"###TECH", "BINANCE:ETHUSDT", "US:AAPL", "US:NVDA", "US:SPY", "###CRYPTO", "BINANCE:BTCUSDT"}
	if got := ts.listOf("Main"); !slices.Equal(got, want) {
		t.Errorf("Main is %q, want %q", got, want)
	}
}

// A symbol is once in a list: adding it again, in a section or not, changes nothing.
func TestASymbolIsOncePerList(t *testing.T) {
	ts := watchShell(t, wlSectioned, 1)
	before := ts.listOf("Main")
	ts.addSymbol("US:NVDA")
	ts.addSymbolsTo("Main", []string{"BINANCE:BTCUSDT"})
	ts.w.Frame()
	if got := ts.listOf("Main"); !slices.Equal(got, before) {
		t.Errorf("Main is %q", got)
	}
}

// An empty section's heading stays, and a row dropped on it goes into it.
func TestAnEmptySectionStays(t *testing.T) {
	ts := watchShell(t, `{"watchlists":{"Main":["US:SPY","US:AAPL","###LATER"]},"activeWatchlist":"Main"}`, 1)
	h := ts.wlHeadingRow(t, "LATER")
	from := ts.rowOf(t, "SPY")
	ts.w.Drag(float32(from.Min.X+40), float32(from.Min.Y+15), float32(h.Min.X+40), float32(h.Max.Y-5), 8)
	ts.w.Frame()
	if got := ts.listOf("Main"); !slices.Equal(got, []string{"US:AAPL", "###LATER", "US:SPY"}) {
		t.Errorf("Main is %q", got)
	}
}

// Sorted by a column, a list shows no sections (P); the quotes are asked for symbols, never for a section.
func TestSortedListsShowNoSections(t *testing.T) {
	ts := watchShell(t, wlSectioned, 1)
	if slices.ContainsFunc(ts.watchlist.syms, func(s string) bool { return strings.HasPrefix(s, "###") }) {
		t.Errorf("the quotes are asked for %q", ts.watchlist.syms)
	}
	press(t, ts.w, "Symbol")
	ts.w.Frame()
	if _, ok := findIn(ts.w, ts.rowsRect(), "TECH"); ok {
		t.Error("a sorted list shows its sections")
	}
	if got := ts.tickers(); !slices.Equal(got, []string{"AAPL", "BTCUSDT", "ETHUSDT", "NVDA", "SPY"}) {
		t.Errorf("sorted, the rows are %q", got)
	}
}

// The list menu has Add section, Upload list… and Export list…, in TradingView's places (6.4).
func TestTheListMenusNewRows(t *testing.T) {
	ts := openTestShellWith(t, wlSectioned, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, cfg *Config) {
		cfg.Files = &fakeFiles{}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.toggleWatchMenu()
	ts.w.Frame()
	want := []string{"Make a copy…", "Rename", "Add section…", "Clear list", "Delete list", "-", "Create new list…", "Upload list…", "Export list…", "-", "[Main]", "Swing", "All lists"}
	if got := ts.menuLabels(); !slices.Equal(got, want) {
		t.Errorf("the menu is %q, want %q", got, want)
	}
}
