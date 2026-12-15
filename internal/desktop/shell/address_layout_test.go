package shell

import (
	"slices"
	"strings"
	"testing"
)

// addressShell is a page's shell on stateJSON opened at /app/chart/<layout>/ with the symbol and interval of
// the query, and what it told the page: the addresses and the titles.
func addressShell(t *testing.T, stateJSON, layout, sym, tf string) (ts *testShell, addresses *[]string, titles *told) {
	t.Helper()
	addresses, titles = new([]string), &told{}
	ts, _ = bookShellWith(t, stateJSON, func(_ *fakeData, c *Config) {
		c.Web = true
		c.Initial.Layout, c.Initial.Symbol, c.Initial.TF = layout, sym, tf
		c.OnAddress = func(path string) { *addresses = append(*addresses, path) }
		c.OnTitle = titles.on
	})
	return ts, addresses, titles
}

func TestTheAddressOpensItsLayout(t *testing.T) {
	ts, addresses, _ := addressShell(t, twoLayouts, "B", "", "")
	if ts.layoutID != "B" || ts.openID() != "B" || !slices.Equal(ts.slotSymbols(), []string{"B:ONE", "B:TWO"}) {
		t.Errorf("the page at B is on %q, layoutId %q, showing %v", ts.layoutID, ts.openID(), ts.slotSymbols())
	}
	if len(*addresses) != 0 {
		t.Errorf("the page was told %q", *addresses)
	}
	// Its opened time was written in the one update.
	if b, _ := ts.layoutOf("B"); b.Opened == nil || *b.Opened == 5 {
		t.Errorf("B is %s", ts.layoutJSON(t, "B"))
	}
}

func TestAnUnknownLayoutInTheAddress(t *testing.T) {
	q := quiet(t)
	ts, addresses, _ := addressShell(t, twoLayouts, "Nope", "", "")
	if ts.layoutID != "A" || ts.openID() != "A" {
		t.Errorf("the page is on %q, layoutId %q", ts.layoutID, ts.openID())
	}
	if !slices.Equal(*addresses, []string{"/app/chart/A/"}) {
		t.Errorf("the page was told %q", *addresses)
	}
	found := false
	for _, x := range ts.w.Texts() {
		found = found || strings.Contains(x.Text, "isn't here")
	}
	if !found {
		t.Errorf("no toast says so; logged %q", *q)
	}
}

func TestOpeningALayoutTellsTheAddress(t *testing.T) {
	ts, addresses, _ := addressShell(t, twoLayouts, "A", "", "")
	ts.openLayout("B")
	ts.w.Frame()
	if !slices.Equal(*addresses, []string{"/app/chart/B/"}) {
		t.Errorf("the page was told %q", *addresses)
	}
	// A state without layouts is /app/, and its first edit makes the layout whose address it then has.
	ts, addresses, _ = addressShell(t, `{"panes":[{"symbol":"A:ONE"}]}`, "", "", "")
	if len(*addresses) != 0 {
		t.Errorf("without layouts the page was told %q", *addresses)
	}
	ts.setTf("4h")
	if !slices.Equal(*addresses, []string{"/app/chart/" + ts.layoutID + "/"}) {
		t.Errorf("after the first edit the page was told %q", *addresses)
	}
}

func TestSymbolAndIntervalStillApply(t *testing.T) {
	ts, _, _ := addressShell(t, twoLayouts, "B", "X:NEW", "1D")
	b, _ := ts.layoutOf("B")
	if *b.Panes[1].Symbol != "X:NEW" || *b.Panes[1].TF != "1D" || *b.Panes[0].Symbol != "B:ONE" {
		t.Errorf("B is %s", ts.layoutJSON(t, "B"))
	}
	if a, _ := ts.layoutOf("A"); *a.Panes[0].Symbol != "A:ONE" {
		t.Errorf("A is %s", ts.layoutJSON(t, "A"))
	}
}

// lastTitle is the last title told, after a frame.
func lastTitle(ts *testShell, o *told) string {
	ts.w.Frame()
	got := o.take()
	if len(got) == 0 {
		return ""
	}
	return got[len(got)-1]
}

func TestTheTitleHasTheLayoutsName(t *testing.T) {
	ts, _, o := addressShell(t, twoLayouts, "A", "", "")
	if got := lastTitle(ts, o); !strings.HasPrefix(got, "ONE ") || !strings.HasSuffix(got, " Alpha") {
		t.Errorf("Alpha's title is %q", got)
	}
	ts, _, o = addressShell(t, `{"panes":[{"symbol":"A:ONE"}]}`, "", "", "")
	if got := lastTitle(ts, o); !strings.HasSuffix(got, " TradeCraft") {
		t.Errorf("an Unnamed layout's title is %q", got)
	}
}

func TestRenamingChangesTheTitle(t *testing.T) {
	ts, _, o := addressShell(t, twoLayouts, "A", "", "")
	lastTitle(ts, o)
	ts.renameLayout("Gamma")
	if got := lastTitle(ts, o); !strings.HasSuffix(got, " Gamma") {
		t.Errorf("after the rename the title is %q", got)
	}
}
