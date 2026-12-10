package shell

import (
	"encoding/json"
	"image"
	"os"
	"regexp"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The design's exit checks for a drawing tool, which each tool's PR runs on its tools.

// toolCase is one tool's exit check.
type toolCase struct {
	ID      string
	Presses []f32.Point  // in the chart, dp
	Handles int          // how many are drawn when selected
	Squares int          // how many of them are square
	Drag    [2]f32.Point // a body drag, in the chart, dp
	Browser string       // "drawn" or "skipped": what today's browser version does with the tool's drawings
	// On is where a click selects it, in the chart, dp: the middle of its box when zero, which isn't on a
	// Crossline. Beside is from there to a click beside it: 60 dp down when zero, which is on a Vertical line.
	// Zero means "not set" for both, so the chart's corner (0, 0) can't be asked for; no tool needs it.
	On, Beside f32.Point
	Moves      moves // what a body drag changes
	// Saved checks more of the saved drawing after the move, when it isn't nil.
	Saved func(t *testing.T, d state.Drawing)
	// Text is what is typed in the text box that a tool's last press opens (drawings.AsksForText), which Esc
	// then closes: the fixture's text, so that the save matches it.
	Text string
}

// moves is what a drawing's body drag changes of its points.
type moves uint8

const (
	movesBoth      moves = iota // every point by whole bars and in price
	movesPriceOnly              // the price, keeping the time: a Horizontal line
	movesBarsOnly               // the bars, keeping the price: a Vertical line
)

// hasDrawToolbar is whether the selected drawing's toolbar is built, which the style check needs (PR 5).
var hasDrawToolbar = true

// exitState is the chart the checks place on: BINANCE:BTCUSDT on 1h without drawings.
const exitState = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0}`

// checkTool runs the design's exit checks on one tool: place, select, move, handles, style, save, reload, and
// the half of "opens in browser" a Go test can see.
func checkTool(t *testing.T, tc toolCase) {
	t.Helper()
	ts := openTestShell(t, exitState, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	at := func(p f32.Point) (float32, float32) {
		o := ts.regions.chart.Min
		return float32(o.X) + p.X, float32(o.Y) + p.Y
	}
	const sym = "BINANCE:BTCUSDT"

	// place
	ts.armTool(tc.ID)
	for _, p := range tc.Presses {
		ts.w.Click(at(p))
	}
	ts.w.Frame()
	if drawings.AsksForText(tc.ID) {
		if !ts.text.open {
			t.Fatal("place: the text box didn't open")
		}
		ts.w.Type(tc.Text)
		ts.w.Press(key.NameEscape, 0)
		ts.w.Frame()
	}
	ds := ts.savedDrawings(sym)
	if len(ds) != 1 || ds[0].Type == nil || *ds[0].Type != tc.ID || ds[0].ID == nil {
		t.Fatalf("place: the state has %v", drawingIDs(ds))
	}
	id := *ds[0].ID

	// select: beside it, then on it
	box, ok := ts.chart.DrawingBox(id)
	if !ok {
		t.Fatal("select: the drawing isn't drawn")
	}
	mid := f32.Pt(float32(box.Min.X+box.Max.X)/2, float32(box.Min.Y+box.Max.Y)/2)
	if tc.On != (f32.Point{}) {
		mid = tc.On
	}
	beside := f32.Pt(0, 60)
	if tc.Beside != (f32.Point{}) {
		beside = tc.Beside
	}
	ts.w.Click(at(mid.Add(beside)))
	if _, ok := ts.chart.Selected(); ok {
		t.Error("select: a click beside it selected it")
	}
	ts.w.Click(at(mid))
	if sel, _ := ts.chart.Selected(); sel != id {
		t.Errorf("select: a click on it selected %q", sel)
	}

	// handles
	ts.w.Frame()
	if n, sq := ts.chart.DrawingHandles(id); n != tc.Handles || sq != tc.Squares {
		t.Errorf("handles: %d, %d square; want %d, %d", n, sq, tc.Handles, tc.Squares)
	}

	// move: by whole bars
	before := ts.savedDrawings(sym)[0]
	x0, y0 := at(tc.Drag[0])
	x1, y1 := at(tc.Drag[1])
	ts.w.Drag(x0, y0, x1, y1, 8)
	ts.w.Frame()
	after := ts.savedDrawings(sym)[0]
	for i := range after.Points {
		d := *after.Points[i].Time - *before.Points[i].Time
		bars := d != 0 && d == float64(int64(d)/3600*3600) // by a whole number of 1h bars
		price := *after.Points[i].Price != *before.Points[i].Price
		var ok bool
		switch tc.Moves {
		case movesPriceOnly:
			ok = d == 0 && price
		case movesBarsOnly:
			ok = bars && !price
		default:
			ok = bars && price
		}
		if !ok {
			t.Errorf("move: point %d moved by %v s and from %v to %v; want it moved (%d: both, price only, bars only)",
				i, d, *before.Points[i].Price, *after.Points[i].Price, tc.Moves)
		}
	}

	if tc.Saved != nil {
		tc.Saved(t, after)
	}

	// style
	if hasDrawToolbar {
		checkStyle(t, ts, id)
	} else {
		t.Log("style: skipped until the selected drawing's toolbar is built (PR 5)")
	}

	// save: what the app writes, as the fixture has it, apart from the id, the times and the prices
	if got, want := withoutPlace(t, after), withoutPlace(t, fixtureEntry(t, tc.ID)); got != want {
		t.Errorf("save: the app wrote %s; the fixture has %s", got, want)
	}

	// reload: another window on the same state draws the same, with the same selection (a position's labels
	// show while it is selected)
	raw := ts.store.Raw()
	box, _ = ts.chart.DrawingBox(id)
	sel, _ := ts.chart.Selected()
	again := openTestShell(t, string(raw), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, again.Shell, again.w, again.data)
	again.w.Frame()
	if sel != "" {
		again.chart.Select(sel)
		again.w.Frame()
	}
	if b, ok := again.chart.DrawingBox(id); !ok || b != box {
		t.Errorf("reload: the drawing is at %v, %v; it was at %v", b, ok, box)
	}

	// opens in browser: the fixture's entry has the tool's type, and the browser draws it or skips it
	if info, ok := drawings.InfoOf(tc.ID); !ok || !info.Saved {
		t.Errorf("browser: %s isn't a saved tool of the catalogue", tc.ID)
	}
	js, err := os.ReadFile("../../../web/js/drawings.js")
	if err != nil {
		t.Fatal(err)
	}
	browser := "skipped"
	if regexp.MustCompile(`id: "` + regexp.QuoteMeta(tc.ID) + `"`).Match(js) {
		browser = "drawn"
	}
	if browser != tc.Browser {
		t.Errorf("browser: web/js/drawings.js has it %s, the case says %s", browser, tc.Browser)
	}
}

// checkStyle is the exit check's style: with the drawing selected, each of its toolbar's line colour, width
// and style controls is used once, and each is one write and one undo entry that the state then has.
func checkStyle(t *testing.T, ts *testShell, id string) {
	t.Helper()
	const sym = "BINANCE:BTCUSDT"
	_, b, ok := ts.toolbarDrawing(id)
	if !ok || !ts.tbar.shown {
		t.Fatalf("style: the toolbar doesn't show for %s", id)
	}
	undos := ts.undos.Len()
	used := 0
	for _, c := range b.Toolbar {
		switch c.Kind {
		case drawings.LineColor:
			ts.clickToolbar(t, c.Name)
			ts.clickButton(t, "#f23645")
			ts.w.Press(key.NameEscape, 0)
			ts.w.Frame()
		case drawings.WidthMenu, drawings.WidthMenuNarrow:
			ts.clickToolbar(t, c.Name)
			ts.clickText(t, "3px")
			ts.w.Frame()
		case drawings.StyleMenu:
			ts.clickToolbar(t, c.Name)
			ts.clickText(t, "Dashed line")
			ts.w.Frame()
		default:
			continue
		}
		used++
	}
	var got state.Drawing
	for _, s := range ts.savedDrawings(sym) {
		if s.ID != nil && *s.ID == id {
			got = s
		}
	}
	for _, c := range b.Toolbar {
		switch c.Kind {
		case drawings.LineColor:
			if got.Color == nil || *got.Color != "#f23645" {
				t.Errorf("style: the colour is %s", oneJSON(t, got))
			}
		case drawings.WidthMenu, drawings.WidthMenuNarrow:
			if got.Style == nil || got.Style.Width == nil || *got.Style.Width != 3 {
				t.Errorf("style: the width is %+v", got.Style)
			}
		case drawings.StyleMenu:
			if got.Style == nil || got.Style.Dash == nil || *got.Style.Dash != "dashed" {
				t.Errorf("style: the line style is %+v", got.Style)
			}
		}
	}
	if used == 0 {
		t.Error("style: the toolbar has none of a line's controls")
	}
	if n := ts.undos.Len() - undos; n != used {
		t.Errorf("style: %d controls used, %d undo entries", used, n)
	}
}

// fixtureEntry is the drawing of drawings-v2.json that is what the app writes for tool id: the first of the
// type whose id has the fixture's "v2" form.
func fixtureEntry(t *testing.T, id string) state.Drawing {
	t.Helper()
	b, err := os.ReadFile("../../state/testdata/drawings-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	st, err := state.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	ds, _ := st.Drawings.Get("BINANCE:BTCUSDT")
	for _, d := range ds {
		if d.Type != nil && *d.Type == id && d.ID != nil && strings.HasPrefix(*d.ID, "v2") {
			return d
		}
	}
	t.Fatalf("drawings-v2.json has no entry for %s", id)
	return state.Drawing{}
}

// withoutPlace is d's JSON with its id, times and prices taken out, a position's target among them.
func withoutPlace(t *testing.T, d state.Drawing) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(oneJSON(t, d)[1:len(oneJSON(t, d))-1]), &m); err != nil {
		t.Fatal(err)
	}
	delete(m, "id")
	delete(m, "target")
	if pts, ok := m["points"].([]any); ok {
		for _, p := range pts {
			pm := p.(map[string]any)
			delete(pm, "time")
			delete(pm, "price")
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}
