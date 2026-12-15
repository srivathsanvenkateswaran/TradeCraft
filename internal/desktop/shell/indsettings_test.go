package shell

import (
	"context"
	"encoding/json"
	"image"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// settingsOf opens the settings of indicator uid as the legend's Settings button does, and returns the
// dialog's card.
func settingsOf(t *testing.T, ts *testShell, uid string) image.Rectangle {
	t.Helper()
	ts.openSettings(uid)
	ts.w.Frame()
	ts.w.Frame()
	if !ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatalf("the settings of %s didn't open", uid)
	}
	return ts.settings.dialog.Rect()
}

// pressButton clicks the middle of the button called name.
func pressButton(t *testing.T, ts *testShell, name string) {
	t.Helper()
	// In the open dialog first: the bottom bar has buttons called 1D and 1M too.
	r, ok := image.Rectangle{}, false
	if d := &ts.settings.dialog; d.IsOpen(&ts.host) {
		r, ok = ts.w.FindButtonIn(name, d.Rect())
	}
	if !ok {
		r, ok = ts.w.FindButton(name)
	}
	if !ok {
		t.Fatalf("no button %q", name)
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
}

// pressText clicks the text.
func pressText(t *testing.T, ts *testShell, text string) {
	t.Helper()
	// The last one drawn: an open list's row over the bottom bar's tab of the same name.
	r, ok := findLast(ts.w, text)
	if !ok {
		t.Fatalf("no text %q among %v", text, ts.w.Texts())
	}
	ts.w.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Frame()
}

// fieldOf is a point in the text field of the row called label: in the row's middle, 20 dp inside the
// controls' column, which ends 20 dp before the card's right edge.
func fieldOf(t *testing.T, ts *testShell, label string) (x, y float32) {
	t.Helper()
	r, ok := ts.w.Find(label)
	if !ok {
		t.Fatalf("no row %q among %v", label, ts.w.Texts())
	}
	tf, ok := ts.w.FindButton(ts.settings.tf.Options[ts.settings.tf.Value])
	if !ok {
		t.Fatal("no timeframe select to tell the column by")
	}
	return float32(tf.Min.X + 20), float32(r.Min.Y+r.Max.Y) / 2
}

// typeIn clicks the field of the row called label and types text in the place of what it has.
func typeIn(t *testing.T, ts *testShell, label, text string) {
	t.Helper()
	x, y := fieldOf(t, ts, label)
	ts.w.Click(x, y)
	ts.w.Frame()
	ts.w.Press("A", key.ModShortcut)
	ts.w.Type(text)
	ts.w.Frame()
}

// params is the state's params of indicator i of the first pane.
func paramsOf(t *testing.T, ts *testShell, i int) map[string]any {
	t.Helper()
	m, _ := paneIndicators(t, ts)[i].(map[string]any)["params"].(map[string]any)
	return m
}

// stateBytes is the state as it is written now.
func stateBytes(t *testing.T, ts *testShell) string {
	t.Helper()
	if err := ts.store.Flush(); err != nil {
		t.Fatal(err)
	}
	return string(ts.store.Raw())
}

func TestSettingsOpenFromTheLegend(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActSettings))
	ts.w.Frame()
	ts.w.Frame()
	if !ts.settings.dialog.IsOpen(&ts.host) || ts.settings.uid != "e1" {
		t.Fatalf("the legend's Settings on the EMA's row: open %v for %q", ts.settings.dialog.IsOpen(&ts.host), ts.settings.uid)
	}
	// The title is the short name, as TradingView's.
	if _, ok := ts.w.Find("EMA"); !ok {
		t.Errorf("no title EMA among %v", ts.w.Texts())
	}
}

// The pointer that opened the dialog from a legend row leaves the row under it: the row's box, its tooltip and the
// crosshair don't stay when the dialog closes with the pointer elsewhere.
func TestADialogTakesThePointerFromTheLegend(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	ts.w.Click(legendButton(t, ts, firstRow, chart.ActSettings))
	ts.w.Frame()
	ok, found := ts.w.FindButton("Ok")
	if !found {
		t.Fatal("the dialog has no Ok")
	}
	if act, _, ok := ts.chart.LegendHover(); ok {
		t.Errorf("under the dialog the legend's button %d has the pointer", act)
	}
	ts.w.Click(float32(ok.Min.X+ok.Max.X)/2, float32(ok.Min.Y+ok.Max.Y)/2)
	side := ts.regions.side
	ts.w.Move(float32(side.Min.X+side.Max.X)/2, float32(side.Max.Y-20))
	ts.w.Frame()
	if ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog is open")
	}
	if act, _, ok := ts.chart.LegendHover(); ok {
		t.Errorf("with the pointer on the side panel the legend's button %d has it", act)
	}
}

func TestSettingsFieldsFollowTheDef(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	st := &ts.settings
	if len(st.inputs) != 2 {
		t.Fatalf("the EMA has %d fields", len(st.inputs))
	}
	length, source := st.inputs[0], st.inputs[1]
	if !length.text.Numeric || !length.text.Stepper || length.text.Text() != "21" {
		t.Errorf("Length: numeric %v, stepper %v, text %q", length.text.Numeric, length.text.Stepper, length.text.Text())
	}
	if got := source.sel.Options[source.sel.Value]; got != "close" || source.sel.Heads[0] != "Price" {
		t.Errorf("Source shows %q under %q", got, source.sel.Heads[0])
	}
	for _, text := range []string{"Inputs", "Style", "Length", "Source", "Timeframe", "close", "Same as chart (1h)", "Defaults", "Cancel", "Ok", settingsHint} {
		if _, ok := ts.w.Find(text); !ok {
			t.Errorf("the dialog has no %q: %v", text, ts.w.Texts())
		}
	}
	if got := st.tf.Options; strings.Join(got, ",") != "Same as chart (1h),5m,15m,1h,4h,1D,1W,1M" {
		t.Errorf("the timeframes are %v", got)
	}
	// TradingView's third tab isn't there.
	if _, ok := ts.w.FindButton("Visibility"); ok {
		t.Error("the dialog has a Visibility tab")
	}
}

// plainDef has no inputs and floorDef one whose own value is its least. The data computes both as zeros.
var (
	plainDef = ta.Def{ID: "plain", Name: "Plain", Overlay: true,
		Outputs: []ta.Output{{Key: "value", Label: "Plain", Kind: "line", Color: "#ff0000"}}}
	floorLeast = 1.0
	floorDef   = ta.Def{ID: "floor", Name: "Floor", Overlay: true,
		Inputs:  []ta.Input{{Key: "n", Label: "N", Type: "int", Default: 1.0, Min: &floorLeast}},
		Outputs: []ta.Output{{Key: "value", Label: "Floor", Kind: "line", Color: "#00ff00"}}}
)

// withTestDefs adds plainDef and floorDef to what the data has.
func withTestDefs(f *fakeData) {
	f.defs = func() []ta.Def { return append(ta.All(), plainDef, floorDef) }
	f.compute = func(_ context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
		if id == plainDef.ID || id == floorDef.ID {
			return ta.NewResult().Set("value", make([]float64, len(bars))), nil
		}
		return ta.Compute(id, bars, params)
	}
}

// An indicator without inputs says so over the timeframe.
func TestSettingsWithoutInputs(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"p1","id":"plain","params":{}}]}],"settings":{"volume":false}}`, withTestDefs)
	settingsOf(t, ts, "p1")
	if _, ok := ts.w.Find(settingsNoInput); !ok {
		t.Errorf("no %q: %v", settingsNoInput, ts.w.Texts())
	}
	if _, ok := ts.w.Find("Timeframe"); !ok {
		t.Error("no Timeframe")
	}
}

// A long label has its line beside controls of 100, and a select's text that has no room is cut off.
func TestSettingsColumnIs100(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	card := settingsOf(t, ts, "r1")
	label, ok := ts.w.Find("Smoothing (SMA, 0 = off)")
	if !ok || label.Dy() > 24 || label.Max.X > card.Min.X+240 {
		t.Errorf("the label of the RSI's third input is at %v, %v: %v", label, ok, ts.w.Texts())
	}
	for _, name := range []string{"close", "Same as chart (1h)"} {
		if r, ok := ts.w.FindButton(name); !ok || r.Dx() != 100 || r.Max.X != card.Max.X-20 {
			t.Errorf("the select %q is at %v, %v", name, r, ok)
		}
	}
}

// The sizes are tradingview.com's (measurements file, 8.3): the card 380 wide, the tabs 68 under its top,
// rows of 50 with controls of 34 that start 124 under it, in a column that ends 20 before its right edge,
// and the foot 16 above its bottom.
func TestSettingsSizes(t *testing.T) {
	for _, n := range []int{1, 2} {
		ts := openTestShell(t, emaAndRSI, &memPrefs{}, image.Pt(1280, 800).Mul(n), float32(n))
		waitForStudies(t, ts)
		card := settingsOf(t, ts, "e1")
		dp := func(v int) int { return v * n }
		rel := func(r image.Rectangle) image.Rectangle { return r.Sub(card.Min) }
		if card.Dx() != dp(380) || card.Min.X != dp(450) {
			t.Errorf("at %d×: the card is at %v", n, card)
		}
		// It is in the window's middle.
		if top, bottom := card.Min.Y, dp(800)-card.Max.Y; top-bottom > 1 || bottom-top > 1 {
			t.Errorf("at %d×: the card is at %v, not in the middle", n, card)
		}
		inputs, _ := ts.w.FindButton("Inputs")
		style, _ := ts.w.FindButton("Style")
		if r := rel(inputs); r.Min != image.Pt(dp(20), dp(68)) || r.Dy() != dp(32) {
			t.Errorf("at %d×: the Inputs tab is at %v", n, r)
		}
		if style.Min.X != inputs.Max.X+dp(24) {
			t.Errorf("at %d×: Style is %d after Inputs", n, style.Min.X-inputs.Max.X)
		}
		source, _ := ts.w.FindButton("close")
		tf, _ := ts.w.FindButton("Same as chart (1h)")
		// The controls' column is 100 wide whatever is in it, as TradingView's grid of 240 and 100.
		if r := rel(source); r.Min.Y != dp(174) || r.Dy() != dp(34) || r.Max.X != dp(360) || r.Dx() != dp(100) {
			t.Errorf("at %d×: the Source select is at %v", n, r)
		}
		if r := rel(tf); r != image.Rect(dp(260), dp(224), dp(360), dp(258)) {
			t.Errorf("at %d×: the Timeframe select is at %v, Source at %v", n, r, rel(source))
		}
		// The Length field is the first row's: its step buttons, which show under the pointer, are in a slot
		// 3 inside its right, top and bottom.
		x, y := fieldOf(t, ts, "Length")
		ts.w.Move(x, y)
		ts.w.Frame()
		up, ok := ts.w.FindButton("Increase")
		if r := rel(up); !ok || r != image.Rect(dp(360-3-22), dp(124+3), dp(360-3), dp(124+3+14)) {
			t.Errorf("at %d×: Increase is at %v, %v", n, r, ok)
		}
		length, _ := ts.w.Find("Length")
		if r := rel(length); r.Min.X != dp(20) || (r.Min.Y+r.Max.Y)/2 < dp(140) || (r.Min.Y+r.Max.Y)/2 > dp(142) {
			t.Errorf("at %d×: the label Length is at %v", n, r)
		}
		defaults, _ := ts.w.FindButton("Defaults")
		cancel, _ := ts.w.FindButton("Cancel")
		ok2, _ := ts.w.FindButton("Ok")
		bottom := card.Dy() - dp(16)
		if r := rel(defaults); r != image.Rect(dp(20), bottom-dp(34), dp(120), bottom) {
			t.Errorf("at %d×: Defaults is at %v in a card %d high", n, r, card.Dy())
		}
		if r := rel(ok2); r.Max != image.Pt(dp(360), bottom) || r.Dy() != dp(34) || rel(cancel).Max.X != r.Min.X-dp(12) {
			t.Errorf("at %d×: Ok is at %v and Cancel at %v in a card %d high", n, r, rel(cancel), card.Dy())
		}
		// The hint ends 16 over the foot's padding of 16.
		hint, _ := ts.w.Find(settingsHint)
		if got := rel(defaults).Min.Y - rel(hint).Max.Y; got < dp(32)-1 || got > dp(32)+dp(4) {
			t.Errorf("at %d×: the hint ends %d over the foot's buttons", n, got)
		}

		// Style: a row of 50 for the output, its colour button 75 × 34 after its name.
		pressButton(t, ts, "Style")
		ts.w.Frame()
		grown := ts.settings.dialog.Rect()
		if grown.Min != card.Min {
			t.Errorf("at %d×: on Style the card's corner is at %v, was %v", n, grown.Min, card.Min)
		}
		// One row: the form is at its least height of 145.
		if got, want := grown.Dy(), dp(68+32+145+66); got != want {
			t.Errorf("at %d×: on Style the card is %d high, want %d", n, got, want)
		}
		swatch, ok := ts.w.FindButton("Exponential Moving Average (EMA) colour")
		if r := swatch.Sub(grown.Min); !ok || r.Size() != image.Pt(dp(75), dp(34)) || r.Min.Y != dp(124) {
			t.Errorf("at %d×: the colour button is at %v, %v", n, r, ok)
		}
	}
}

// A number is taken when its field is left or Enter is pressed, and the chart follows then, before
// anything is written. Ok writes it as a number.
func TestChangeLength(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	before := stateBytes(t, ts)
	typeIn(t, ts, "Length", "50")
	ts.w.Frame()
	if got := studyByID(t, ts.chart, "e1").Args; got != "21 close" {
		t.Errorf("while 50 is typed the legend says EMA %s", got)
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("Enter in the field closed the dialog")
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "50 close" {
		t.Errorf("after Enter the legend says EMA %s, want 50 close", got)
	}
	if got := stateBytes(t, ts); got != before {
		t.Errorf("the state was written while the dialog is open:\n%s", got)
	}
	runs := len(ts.data.computes())
	pressButton(t, ts, "Ok")
	if ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("Ok left the dialog open")
	}
	if p := paramsOf(t, ts, 0); !isJSON(t, p, `{"length":50,"source":"close"}`) {
		t.Errorf("after Ok the EMA's params are %v", p)
	}
	if !strings.Contains(stateBytes(t, ts), `"length":50`) {
		t.Errorf("the length isn't written as a number: %s", stateBytes(t, ts))
	}
	// Every output's colour is written too, and no timeframe for the chart's.
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":50,"source":"close"},"colors":{"value":"#2962ff"}}`) {
		t.Errorf("after Ok the EMA is %v", in)
	}
	waitForStudies(t, ts)
	if got := studyNames(ts.chart); got[0] != "EMA 50 close@0" {
		t.Errorf("the studies are %v", got)
	}
	// What the chart shows was computed for the preview: Ok needs no other run.
	if got := len(ts.data.computes()); got != runs {
		t.Errorf("Ok computed %d more times", got-runs)
	}
}

// A click on Ok while a number is being typed takes the number first, as leaving the field does.
func TestOkTakesWhatIsTyped(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	typeIn(t, ts, "Length", "34")
	runs := len(ts.data.computes())
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 0); p["length"] != 34.0 {
		t.Errorf("after Ok the EMA's params are %v", p)
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "34 close" || len(ts.data.computes()) == runs {
		t.Errorf("the legend says EMA %s; computed again: %v", got, len(ts.data.computes()) != runs)
	}
}

// A number under the input's least puts the old one back when the field is left; one over its most
// becomes the most; a fraction in a whole-number field is rounded; an empty field is the old value.
func TestMinAndMax(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	f := ts.settings.inputs[0]
	most := 200.0
	f.in.Max = &most
	for _, c := range []struct{ typed, shown, want string }{
		{"0", "0", "21"}, {"-3", "-3", "21"}, {"", "", "21"}, {"5000", "5000", "200"}, {"12.6", "126", "126"}, {"7", "7", "7"},
	} {
		typeIn(t, ts, "Length", c.typed)
		if f.text.Text() != c.shown {
			t.Errorf("typed %q, the field has %q, want %q", c.typed, f.text.Text(), c.shown)
		}
		// Enter leaves what isn't taken in the field, as TradingView does; leaving the field puts the old
		// value back.
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		if c.want == "21" && f.text.Text() != c.shown {
			t.Errorf("typed %q and Enter: the field has %q, want it left as %q", c.typed, f.text.Text(), c.shown)
		}
		ts.w.Press(key.NameTab, 0) // to the next control
		ts.w.Frame()
		if f.text.Text() != c.want {
			t.Errorf("typed %q and left the field: it has %q, want %q", c.typed, f.text.Text(), c.want)
		}
		typeIn(t, ts, "Length", "21")
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
	}
	// A letter can't be typed.
	typeIn(t, ts, "Length", "4x2")
	if f.text.Text() != "42" {
		t.Errorf("typed 4x2, the field has %q", f.text.Text())
	}
}

// The step buttons and the arrows change the number by 1 and the chart at once.
func TestSteps(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	f := ts.settings.inputs[0]
	x, y := fieldOf(t, ts, "Length")
	ts.w.Move(x, y)
	ts.w.Frame()
	pressButton(t, ts, "Increase")
	ts.w.Frame()
	if f.text.Text() != "22" || f.number != 22 {
		t.Fatalf("after Increase the field has %q", f.text.Text())
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "22 close" {
		t.Errorf("after Increase the legend says EMA %s", got)
	}
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Frame()
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Frame()
	if f.text.Text() != "20" {
		t.Errorf("after two arrows down the field has %q", f.text.Text())
	}
	// Down stops at the least.
	typeIn(t, ts, "Length", "1")
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Frame()
	if f.text.Text() != "1" {
		t.Errorf("a step under the least: the field has %q", f.text.Text())
	}
	if (&settingsInput{in: ts.settings.def.Inputs[0]}).step() != 1 {
		t.Error("a whole number's step isn't 1")
	}
}

func TestSourceListsOtherIndicators(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"r1","id":"rsi","params":{}},{"uid":"e1","id":"ema","params":{"length":21}},`+
		`{"uid":"s1","id":"sma","params":{"source":"ind:e1:value","length":5}},`+
		`{"uid":"x1","id":"custom:gone","params":{}}]}],"settings":{"volume":false}}`, nil)
	settingsOf(t, ts, "e1")
	source := ts.settings.inputs[1]
	// The prices, then the RSI's two outputs: not the EMA itself, the SMA built on it, or the unknown one.
	want := "close,open,high,low,hl2,hlc3,ohlc4,hlcc4,RSI 14 14: RSI,RSI 14 14: RSI-based MA"
	if got := strings.Join(source.sel.Options, ","); got != want {
		t.Errorf("the EMA's sources are %s", got)
	}
	if source.sel.Heads[0] != "Price" || source.sel.Heads[8] != "Another indicator" {
		t.Errorf("the sections are %v", source.sel.Heads)
	}
	pressButton(t, ts, "close")
	pressText(t, ts, "RSI 14 14: RSI")
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 1); p["source"] != "ind:r1:value" {
		t.Errorf("after Ok the EMA's params are %v", p)
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "21 on RSI 14 close 14" {
		t.Errorf("the EMA's label is %q", got)
	}
	// The RSI's own dialog offers neither the EMA built on it nor the SMA built on that.
	settingsOf(t, ts, "r1")
	if got := strings.Join(ts.settings.inputs[1].sel.Options, ","); got != "close,open,high,low,hl2,hlc3,ohlc4,hlcc4" {
		t.Errorf("the RSI's sources are %s", got)
	}
	pressButton(t, ts, "Cancel")
	// The SMA's shows what it is built on, and keeps it.
	settingsOf(t, ts, "s1")
	sma := ts.settings.inputs
	i := 0
	for i < len(sma) && sma[i].in.Type != "source" {
		i++
	}
	if got := sma[i].sel.Options[sma[i].sel.Value]; got != "EMA 21 on RSI 14 14: Exponential Moving Average (EMA)" {
		t.Errorf("the SMA's source shows %q", got)
	}
}

// A source that is gone is shown as missing and kept.
func TestMissingSourceIsKept(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"s1","id":"sma","params":{"source":"ind:gone:value","length":5}}]}],"settings":{"volume":false}}`, nil)
	settingsOf(t, ts, "s1")
	typeIn(t, ts, "Length", "6")
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 0); p["source"] != "ind:gone:value" || p["length"] != 6.0 {
		t.Errorf("after Ok the SMA's params are %v", p)
	}
}

func TestTimeframe(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Same as chart (1h)")
	pressText(t, ts, "1D")
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0].(map[string]any); in["tf"] != "1D" {
		t.Errorf("after 1D the EMA is %v", in)
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "21 close (1D)" {
		t.Errorf("the EMA's label is %q", got)
	}
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "1D")
	pressText(t, ts, "Same as chart (1h)")
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0].(map[string]any); in["tf"] != nil {
		t.Errorf("after \"Same as chart\" the EMA has tf %v", in["tf"])
	}
	if _, has := paneIndicators(t, ts)[0].(map[string]any)["tf"]; has {
		t.Error("the tf key is still there")
	}
}

// A timeframe that was written by hand is an option, and stays.
func TestAnotherTimeframeStays(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21},"tf":"2h"}]}],"settings":{"volume":false}}`, nil)
	settingsOf(t, ts, "e1")
	if _, ok := ts.w.FindButton("2h"); !ok {
		t.Fatalf("the timeframe select doesn't show 2h: %v", ts.w.Texts())
	}
	typeIn(t, ts, "Length", "22")
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0].(map[string]any); in["tf"] != "2h" {
		t.Errorf("after Ok the EMA is %v", in)
	}
}

// A swatch of the palette is the output's colour at once, on the chart too, and Ok writes its hex.
func TestColours(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Style")
	if _, ok := ts.w.Find("Exponential Moving Average (EMA)"); !ok {
		t.Fatalf("no row for the output: %v", ts.w.Texts())
	}
	pressButton(t, ts, "Exponential Moving Average (EMA) colour")
	ts.w.Frame()
	if !ts.settings.palette.IsOpen(&ts.host) {
		t.Fatal("the colour button doesn't open the palette")
	}
	// The palette is right under its button, and the current colour, TradingView's blue, is ringed. A line's has
	// its width and style under the colours (PR 9), 436 dp high, which a window of 800 has no room for under the
	// button: it ends at the window's bottom instead.
	button, _ := ts.w.FindButton("Exponential Moving Average (EMA) colour")
	if got := ts.settings.palette.Rect(); got.Min.X != button.Min.X || got.Min.Y > button.Max.Y || got.Max.Y > 800 || got.Dy() != 436 {
		t.Errorf("the palette is at %v under a button at %v", got, button)
	}
	if ts.settings.palette.Value != theme.Hex("#2962ff") {
		t.Errorf("the palette's current colour is %v", ts.settings.palette.Value)
	}
	pressButton(t, ts, "#ff9800")
	ts.w.Frame()
	if !ts.settings.palette.IsOpen(&ts.host) || !ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("a pick closed the palette or the dialog")
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Series[0].Color; got != theme.Hex("#ff9800") {
		t.Errorf("after the pick the line is %v", got)
	}
	if strings.Contains(stateBytes(t, ts), "ff9800") {
		t.Error("the colour was written before Ok")
	}
	// Esc closes the palette only; Ok then writes.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.settings.palette.IsOpen(&ts.host) || !ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatalf("after Esc: palette open %v, dialog open %v", ts.settings.palette.IsOpen(&ts.host), ts.settings.dialog.IsOpen(&ts.host))
	}
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":21,"source":"close"},"colors":{"value":"#ff9800"}}`) {
		t.Errorf("after Ok the EMA is %v", in)
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Series[0].Color; got != theme.Hex("#ff9800") {
		t.Errorf("the line is %v", got)
	}
}

// A histogram's colour button has no line, and an output's own colour with an opacity isn't written as
// "#rrggbb", which would lose the opacity.
func TestColourOfAHistogram(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"m1","id":"macd","params":{}}]}],"settings":{"volume":false}}`, nil)
	card := settingsOf(t, ts, "m1")
	pressButton(t, ts, "Style")
	hist, ok := ts.w.FindButton("Histogram colour")
	line, ok2 := ts.w.FindButton("MACD colour")
	if !ok || !ok2 || hist.Size() != image.Pt(34, 34) || line.Size() != image.Pt(75, 34) {
		t.Fatalf("the colour buttons are %v (%v) and %v (%v)", hist, ok, line, ok2)
	}
	// The colours are in a column 20 after the longest name, a row of 50 each.
	name, _ := ts.w.Find("Histogram")
	if hist.Min.X != name.Max.X+20 || line.Min.X != hist.Min.X || line.Min.Y != hist.Min.Y+50 || name.Min.X != card.Min.X+20 {
		t.Errorf("Histogram is at %v, its colour at %v, the MACD's at %v", name, hist, line)
	}
	semi := newSettingsOutput(ts.settings.def.Outputs[0], "", indicators.LineStyle{})
	semi.out.Color = "rgba(38,166,154,0.6)"
	semi = newSettingsOutput(semi.out, "", indicators.LineStyle{})
	if _, write := semi.written(); write || kit.HexColor(semi.color) != "#26a69a" {
		t.Errorf("an output of rgba(38,166,154,0.6): written %v, shown %s", write, kit.HexColor(semi.color))
	}
}

// "Reset settings" puts the indicator's own values into the fields and on the chart and leaves the dialog
// open; Ok then writes empty params and colours, as the browser's Defaults.
func TestDefaults(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"e1","id":"ema","params":{"length":21,"source":"high"},"colors":{"value":"#ff0000"},"tf":"4h","note":"x"}]}],"settings":{"volume":false}}`, nil)
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Defaults")
	pressText(t, ts, resetSettings)
	ts.w.Frame()
	st := &ts.settings
	if !st.dialog.IsOpen(&ts.host) {
		t.Fatal("\"Reset settings\" closed the dialog")
	}
	if st.inputs[0].text.Text() != "9" || st.inputs[1].value() != "close" || st.tf.Value != 0 || st.outputs[0].color != theme.Hex("#2962ff") {
		t.Errorf("after the reset: length %q, source %v, tf %d, colour %v", st.inputs[0].text.Text(), st.inputs[1].value(), st.tf.Value, st.outputs[0].color)
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1"); got.Args != "9 close" || got.Series[0].Color != theme.Hex("#2962ff") {
		t.Errorf("after the reset the chart has EMA %s in %v", got.Args, got.Series[0].Color)
	}
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"e1","id":"ema","params":{},"colors":{},"note":"x"}`) {
		t.Errorf("after Defaults and Ok the EMA is %v", in)
	}
}

// A change after "Reset settings" is written with every input, as any Ok.
func TestDefaultsThenAChange(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Defaults")
	pressText(t, ts, resetSettings)
	typeIn(t, ts, "Length", "30")
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 0); !isJSON(t, p, `{"length":30,"source":"close"}`) {
		t.Errorf("the EMA's params are %v", p)
	}
}

// Cancel puts back what the indicator had: nothing is written and the chart shows it again.
func TestCancelChangesNothing(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	before := stateBytes(t, ts)
	settingsOf(t, ts, "e1")
	typeIn(t, ts, "Length", "77")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "77 close" {
		t.Fatalf("the preview says EMA %s", got)
	}
	pressButton(t, ts, "Cancel")
	if ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("Cancel left the dialog open")
	}
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; got != "21 close" {
		t.Errorf("after Cancel the legend says EMA %s", got)
	}
	if got := stateBytes(t, ts); got != before {
		t.Errorf("Cancel wrote the state:\n%s\nwas\n%s", got, before)
	}
}

// As on TradingView, everything else that closes the dialog keeps the changes: the close button, Esc and
// a press beside the card.
func TestClosingKeepsTheChanges(t *testing.T) {
	for name, closeIt := range map[string]func(t *testing.T, ts *testShell, card image.Rectangle){
		"the close button": func(t *testing.T, ts *testShell, _ image.Rectangle) { pressButton(t, ts, "Close") },
		"Esc": func(t *testing.T, ts *testShell, _ image.Rectangle) {
			// The first takes the keyboard from the field, which takes its number; the second closes.
			ts.w.Press(key.NameEscape, 0)
			ts.w.Frame()
			if !ts.settings.dialog.IsOpen(&ts.host) {
				t.Fatal("the first Esc closed the dialog with the keyboard in a field")
			}
			ts.w.Press(key.NameEscape, 0)
			ts.w.Frame()
		},
		"a press beside it": func(t *testing.T, ts *testShell, card image.Rectangle) {
			ts.w.Click(float32(card.Min.X-100), float32(card.Min.Y+50))
			ts.w.Frame()
		},
	} {
		ts := openStudies(t, emaAndRSI, nil)
		card := settingsOf(t, ts, "e1")
		typeIn(t, ts, "Length", "33")
		closeIt(t, ts, card)
		ts.w.Frame()
		if ts.settings.dialog.IsOpen(&ts.host) {
			t.Fatalf("%s left the dialog open", name)
		}
		if p := paramsOf(t, ts, 0); p["length"] != 33.0 {
			t.Errorf("after %s the EMA's params are %v", name, p)
		}
	}
}

// A dialog in which nothing was changed writes nothing, however it is closed.
func TestNothingChangedWritesNothing(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	before := stateBytes(t, ts)
	runs := len(ts.data.computes())
	for _, button := range []string{"Ok", "Close", "Cancel"} {
		settingsOf(t, ts, "e1")
		pressButton(t, ts, "Style")
		pressButton(t, ts, "Inputs")
		typeIn(t, ts, "Length", "21")
		pressButton(t, ts, button)
		if got := stateBytes(t, ts); got != before {
			t.Fatalf("%s without a change wrote the state:\n%s", button, got)
		}
	}
	waitForStudies(t, ts)
	if got := len(ts.data.computes()); got != runs {
		t.Errorf("the indicators were computed %d more times", got-runs)
	}
}

func TestOpensOnTheLastTab(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	if ts.settings.tabs.Selected != 0 {
		t.Fatalf("the first dialog opens on tab %d", ts.settings.tabs.Selected)
	}
	pressButton(t, ts, "Style")
	pressButton(t, ts, "Cancel")
	settingsOf(t, ts, "r1")
	if ts.settings.tabs.Selected != 1 {
		t.Errorf("after Style the next dialog opens on tab %d", ts.settings.tabs.Selected)
	}
	if _, ok := ts.w.FindButton("RSI-based MA colour"); !ok {
		t.Errorf("the RSI's Style tab isn't shown: %v", ts.w.Texts())
	}
}

// No shortcut fires while the dialog is open: ⌥L leaves the scale, a letter opens no symbol search, and
// Enter doesn't press Ok.
func TestNoShortcutWhileTheDialogIsOpen(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	ts.w.Press("L", key.ModAlt)
	ts.w.Frame()
	ts.w.Press("E", 0)
	ts.w.Frame()
	if ts.chart.Mode() == scale.Log || ts.search.dialog.IsOpen(&ts.host) || !ts.settings.dialog.IsOpen(&ts.host) {
		t.Errorf("with the dialog open: log %v, symbol search %v, the dialog %v", ts.chart.Mode() == scale.Log, ts.search.dialog.IsOpen(&ts.host), ts.settings.dialog.IsOpen(&ts.host))
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !ts.settings.dialog.IsOpen(&ts.host) {
		t.Error("Enter closed the dialog")
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.w.Frame()
	if ts.settings.dialog.IsOpen(&ts.host) {
		t.Error("Esc left the dialog open")
	}
	// The shortcuts are back.
	ts.w.Press("L", key.ModAlt)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Log {
		t.Error("⌥L does nothing after the dialog has closed")
	}
}

// avwapState is a chart with an Anchored VWAP.
const avwapState = `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"a1","id":"avwap","params":{"anchor":1767600000}}]}],"settings":{"volume":false}}`

// barAt is a point of the plot over the display bar i, in the window, 1 px inside the first column that
// picks it, and that bar's time. The chart picks the bar whose index is the ceiling of the pointer's
// (scale.View.IndexAt).
func barAt(t *testing.T, ts *testShell, i int) (x, y float32, at int64) {
	t.Helper()
	r := ts.regions.chart
	for px := r.Min.X + 2; px < r.Max.X-80; px++ {
		if int(math.Ceil(ts.chart.IndexAt(float32(px-r.Min.X)))) == i {
			return float32(px + 1), float32(r.Min.Y + 200), ts.chart.Data().Bars[i].Time
		}
	}
	t.Fatalf("bar %d isn't on screen", i)
	return 0, 0, 0
}

func TestPickOnChart(t *testing.T) {
	ts := openStudies(t, avwapState, nil)
	settingsOf(t, ts, "a1")
	// The field shows the anchor in local time.
	if got, want := ts.settings.inputs[0].text.Text(), time.Unix(1767600000, 0).Format(timeLayout); got != want {
		t.Errorf("the Anchor field has %q, want %q", got, want)
	}
	pressButton(t, ts, pickOnChart)
	ts.w.Frame()
	if ts.settings.dialog.IsOpen(&ts.host) || !ts.chart.PickingBar() {
		t.Fatalf("after \"Pick on chart\": dialog open %v, the chart waits %v", ts.settings.dialog.IsOpen(&ts.host), ts.chart.PickingBar())
	}
	if _, ok := ts.w.Find(anchorToast); !ok {
		t.Errorf("no toast %q: %v", anchorToast, ts.w.Texts())
	}
	// Esc keeps the anchor it had.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.chart.PickingBar() || ts.settings.anchor.on {
		t.Fatal("Esc didn't end the wait")
	}
	x, y, at := barAt(t, ts, 450)
	ts.w.Click(x, y)
	ts.w.Frame()
	if p := paramsOf(t, ts, 0); p["anchor"] != 1767600000.0 {
		t.Errorf("after Esc a click anchored it: %v", p)
	}
	// The next pick writes the clicked bar's time.
	settingsOf(t, ts, "a1")
	pressButton(t, ts, pickOnChart)
	ts.w.Frame()
	view := ts.chart.Spacing()
	ts.w.Click(x, y)
	ts.w.Frame()
	if p := paramsOf(t, ts, 0); p["anchor"] != float64(at) {
		t.Errorf("after the click on bar 450 the anchor is %v, want %d", p["anchor"], at)
	}
	if ts.chart.PickingBar() || ts.chart.Spacing() != view {
		t.Error("the chart still waits, or the click moved it")
	}
	if _, ok := ts.w.Find(anchoredToast); !ok {
		t.Errorf("no toast %q", anchoredToast)
	}
	waitForStudies(t, ts)
	if got, want := studyByID(t, ts.chart, "a1").Args, time.Unix(at, 0).Format("2 Jan 2006"); !strings.HasPrefix(got, want) {
		t.Errorf("the legend says %q, want it to start with %q", got, want)
	}
}

// A time typed into the field is written in Unix seconds, and an empty field as 0.
func TestTimeField(t *testing.T) {
	ts := openStudies(t, avwapState, nil)
	settingsOf(t, ts, "a1")
	want := time.Date(2025, 12, 24, 9, 30, 0, 0, time.Local)
	typeIn(t, ts, "Anchor", want.Format(timeLayout))
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 0); p["anchor"] != float64(want.Unix()) {
		t.Errorf("the anchor is %v, want %d", p["anchor"], want.Unix())
	}
	settingsOf(t, ts, "a1")
	typeIn(t, ts, "Anchor", "yesterday")
	ts.w.Press(key.NameTab, 0) // leaving the field puts back the time it had
	ts.w.Frame()
	if got := ts.settings.inputs[0].text.Text(); got != want.Format(timeLayout) {
		t.Errorf("after a text that is no time the field has %q", got)
	}
	x, y := fieldOf(t, ts, "Anchor")
	ts.w.Click(x, y)
	ts.w.Frame()
	ts.w.Press("A", key.ModShortcut)
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	pressButton(t, ts, "Ok")
	if p := paramsOf(t, ts, 0); p["anchor"] != 0.0 {
		t.Errorf("after an empty field the anchor is %v", p["anchor"])
	}
}

// The Indicators dialog asks for an anchor after it has added an indicator with a time input.
func TestAddingAnAnchoredIndicatorPicksItsBar(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	uid := ts.addIndicator("avwap")
	if ts.picker.pickAnchor == nil {
		t.Fatal("the Indicators dialog has nothing to ask for an anchor with")
	}
	ts.picker.pickAnchor(uid)
	ts.w.Frame()
	if !ts.chart.PickingBar() || ts.settings.anchor.uid != uid || ts.settings.anchor.key != "anchor" {
		t.Fatalf("the chart waits %v for %+v", ts.chart.PickingBar(), ts.settings.anchor)
	}
	waitForStudies(t, ts)
	x, y, at := barAt(t, ts, 440)
	ts.w.Click(x, y)
	ts.w.Frame()
	if p := paramsOf(t, ts, 2); p["anchor"] != float64(at) {
		t.Errorf("the new indicator's params are %v, want the anchor %d", p, at)
	}
}

// An indicator that is removed elsewhere while its dialog is open closes the dialog, and nothing of the
// form is written.
func TestTheIndicatorGoesWhileItsDialogIsOpen(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	typeIn(t, ts, "Length", "44")
	ts.removeIndicator("e1")
	ts.w.Frame()
	ts.w.Frame()
	if ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog of a removed indicator stays open")
	}
	if inds := paneIndicators(t, ts); !isJSON(t, inds, `[{"uid":"r1","id":"rsi","params":{}}]`) {
		t.Errorf("the state's indicators are %v", inds)
	}
}

// An indicator that is added to a chart with nothing saved can be changed: the pane is written with it.
func TestSettingsOfANewChartsIndicator(t *testing.T) {
	ts := openStudies(t, `{}`, nil)
	ts.addIndicator("ema")
	waitForStudies(t, ts)
	settingsOf(t, ts, *ts.shown.Indicators[0].UID)
	typeIn(t, ts, "Length", "55")
	pressButton(t, ts, "Ok")
	if inds := paneIndicators(t, ts); len(inds) != 1 {
		t.Fatalf("the state's indicators are %v", inds)
	}
	if p := paramsOf(t, ts, 0); p["length"] != 55.0 {
		t.Errorf("the EMA's params are %v", p)
	}
}

// settingsFile is the state after the changes TestTheBrowserReadsWhatTheSettingsWrite makes in the dialog,
// with the legend's labels: web/test/indsettings.test.mjs reads it with the browser's own code.
const settingsFile = "testdata/settings-written.json"

// The browser reads back what the dialog writes: params with every input in the type its own Apply writes,
// colours as "#rrggbb", the timeframe, and the keys the shell doesn't know. With -write-browser-file the
// file is written instead of compared.
func TestTheBrowserReadsWhatTheSettingsWrite(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
		`{"uid":"r1","id":"rsi","params":{},"note":"kept"},`+
		`{"uid":"e1","id":"ema","params":{"length":21}},`+
		`{"uid":"b1","id":"bb","params":{"length":30,"mult":3},"colors":{"basis":"#ff0000"},"tf":"4h"},`+
		`{"uid":"a1","id":"avwap","params":{}},`+
		`{"uid":"x1","id":"custom:gone","params":{"x":1}}]}],"settings":{"theme":"dark","volume":false}}`, nil)
	// The EMA: another length, the RSI as its source, the daily timeframe and an orange line.
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Inputs")
	typeIn(t, ts, "Length", "50")
	pressButton(t, ts, "close")
	pressText(t, ts, "RSI 14 14: RSI")
	pressButton(t, ts, "Same as chart (1h)")
	pressText(t, ts, "1D")
	pressButton(t, ts, "Style")
	pressButton(t, ts, "Exponential Moving Average (EMA) colour")
	ts.w.Frame()
	pressButton(t, ts, "#ff9800")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	pressButton(t, ts, "Ok")
	// The Bollinger Bands: back to their own.
	settingsOf(t, ts, "b1")
	pressButton(t, ts, "Defaults")
	pressText(t, ts, resetSettings)
	pressButton(t, ts, "Ok")
	// The Anchored VWAP: a band of 1.5 and an anchor.
	settingsOf(t, ts, "a1")
	pressButton(t, ts, "Inputs")
	typeIn(t, ts, "Band 1 (StdDev, 0 = off)", "1.5")
	typeIn(t, ts, "Anchor", time.Unix(1767614400, 0).Format(timeLayout))
	pressButton(t, ts, "Ok")
	waitForStudies(t, ts)

	var st any
	if err := json.Unmarshal([]byte(stateBytes(t, ts)), &st); err != nil {
		t.Fatal(err)
	}
	dropLayouts(st)
	labels := map[string]string{}
	for _, s := range ts.chart.Studies() {
		labels[s.ID] = browserLabel(ts, s.ID)
	}
	got, err := json.MarshalIndent(map[string]any{"state": st, "labels": labels}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *writeBrowserFile {
		if err := os.WriteFile(settingsFile, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("the dialog writes\n%s\nand %s has\n%s", got, settingsFile, want)
	}
}

// Cancel puts back whatever was changed: a colour, a select's option, the timeframe, and all of them after
// "Reset settings".
func TestCancelAfterEveryKindOfChange(t *testing.T) {
	const js = `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[` +
		`{"uid":"e1","id":"ema","params":{"length":21,"source":"high"},"colors":{"value":"#ff0000"}}]}],"settings":{"volume":false}}`
	for name, change := range map[string]func(t *testing.T, ts *testShell){
		"a colour": func(t *testing.T, ts *testShell) {
			pressButton(t, ts, "Style")
			pressButton(t, ts, "Exponential Moving Average (EMA) colour")
			ts.w.Frame()
			pressButton(t, ts, "#ff9800")
			ts.w.Press(key.NameEscape, 0)
			ts.w.Frame()
		},
		"a source": func(t *testing.T, ts *testShell) {
			pressButton(t, ts, "high")
			pressText(t, ts, "low")
		},
		"a timeframe": func(t *testing.T, ts *testShell) {
			pressButton(t, ts, "Same as chart (1h)")
			pressText(t, ts, "1M")
		},
		"Reset settings": func(t *testing.T, ts *testShell) {
			pressButton(t, ts, "Defaults")
			pressText(t, ts, resetSettings)
		},
	} {
		ts := openStudies(t, js, nil)
		before := stateBytes(t, ts)
		was := studyByID(t, ts.chart, "e1")
		settingsOf(t, ts, "e1")
		pressButton(t, ts, "Inputs")
		change(t, ts)
		ts.w.Frame()
		waitForStudies(t, ts)
		last := func(st chart.Study) float64 { return st.Series[0].Values[len(st.Series[0].Values)-1] }
		if got := studyByID(t, ts.chart, "e1"); got.Args == was.Args && got.Series[0].Color == was.Series[0].Color && last(got) == last(was) {
			t.Errorf("%s: the chart doesn't show the change: EMA %s in %v", name, got.Args, got.Series[0].Color)
		}
		pressButton(t, ts, "Cancel")
		waitForStudies(t, ts)
		if got := studyByID(t, ts.chart, "e1"); got.Args != was.Args || got.Series[0].Color != was.Series[0].Color || last(got) != last(was) {
			t.Errorf("%s, then Cancel: the chart has EMA %s in %v, had %s in %v", name, got.Args, got.Series[0].Color, was.Args, was.Series[0].Color)
		}
		if got := stateBytes(t, ts); got != before {
			t.Errorf("%s, then Cancel, wrote the state:\n%s", name, got)
		}
		ts.Close()
	}
}

// A change of the state from elsewhere while the dialog shows a preview keeps the preview and the other
// change, writes nothing of the form, and Ok then writes the form beside it.
func TestTheStateChangesDuringAPreview(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	typeIn(t, ts, "Length", "77")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	waitForStudies(t, ts)
	ts.toggleIndicator("r1") // as a browser tab would: the state changes and the view follows it
	ts.w.Frame()
	waitForStudies(t, ts)
	if !ts.settings.dialog.IsOpen(&ts.host) {
		t.Fatal("the dialog closed")
	}
	if got := studyByID(t, ts.chart, "e1").Args; got != "77 close" || !studyByID(t, ts.chart, "r1").Hidden {
		t.Errorf("after the other change the chart has EMA %s, the RSI hidden %v", got, studyByID(t, ts.chart, "r1").Hidden)
	}
	if p := paramsOf(t, ts, 0); p["length"] != 21.0 {
		t.Errorf("the form was written with the other change: %v", p)
	}
	// Nothing more is computed while nothing changes.
	runs := len(ts.data.computes())
	for range 5 {
		ts.w.Frame()
	}
	waitForStudies(t, ts)
	if got := len(ts.data.computes()); got != runs {
		t.Errorf("idle frames with a preview computed %d more times", got-runs)
	}
	pressButton(t, ts, "Ok")
	inds := paneIndicators(t, ts)
	if p := paramsOf(t, ts, 0); p["length"] != 77.0 || inds[1].(map[string]any)["hidden"] != true {
		t.Errorf("after Ok the state's indicators are %v", inds)
	}
}

// A step that doesn't move the value isn't a change: after "Reset settings" an arrow down at the input's
// least leaves Ok writing empty params.
func TestAStepThatMovesNothingIsNoChange(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"f1","id":"floor","params":{"n":5}}]}],"settings":{"volume":false}}`, withTestDefs)
	settingsOf(t, ts, "f1")
	pressButton(t, ts, "Defaults")
	pressText(t, ts, resetSettings)
	x, y := fieldOf(t, ts, "N")
	ts.w.Click(x, y)
	ts.w.Frame()
	ts.w.Press(key.NameDownArrow, 0)
	ts.w.Frame()
	if got := ts.settings.inputs[0].text.Text(); got != "1" {
		t.Fatalf("after the reset and a step down the field has %q", got)
	}
	pressButton(t, ts, "Ok")
	if in := paneIndicators(t, ts)[0]; !isJSON(t, in, `{"uid":"f1","id":"floor","params":{},"colors":{}}`) {
		t.Errorf("after Ok the indicator is %v", in)
	}
}

// Settings asked for while another indicator's are open, with a view that is older than the state: the
// open dialog closes first, and the indicator is looked up in the view as it is after that.
func TestSettingsOverAStaleView(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	ts.store.Update("test", func(st *state.State) { st.Panes[0].Indicators = st.Panes[0].Indicators[1:] })
	ts.openSettings("r1")
	ts.w.Frame()
	ts.w.Frame()
	if !ts.settings.dialog.IsOpen(&ts.host) || ts.settings.uid != "r1" {
		t.Errorf("the dialog is open %v for %q", ts.settings.dialog.IsOpen(&ts.host), ts.settings.uid)
	}
}

// The anchor is the last raw bar that isn't after the clicked time; before the first bar it is the first.
func TestAnchorBar(t *testing.T) {
	bars := []series.Candle{{Time: 100}, {Time: 200}, {Time: 300}}
	for at, want := range map[int64]int{50: 0, 100: 0, 150: 0, 200: 1, 299: 1, 300: 2, 900: 2} {
		if got := anchorBar(bars, at); got != want {
			t.Errorf("a click at %d anchors to bar %d, want %d", at, got, want)
		}
	}
}

// Removing the indicator that waits for its anchor ends the wait.
func TestRemovingTheIndicatorEndsThePick(t *testing.T) {
	ts := openStudies(t, avwapState, nil)
	ts.pickAnchor("a1", "anchor")
	ts.w.Frame()
	if !ts.chart.PickingBar() {
		t.Fatal("the chart doesn't wait")
	}
	ts.removeIndicator("a1")
	ts.w.Frame()
	if ts.chart.PickingBar() || ts.settings.anchor.on {
		t.Errorf("after the removal the chart waits %v, the shell %v", ts.chart.PickingBar(), ts.settings.anchor.on)
	}
}

// A colour that was saved with an opacity, which only a hand-edited file has, stays as it is unless that
// output's colour is picked.
func TestASavedOpacityIsKept(t *testing.T) {
	for _, saved := range []string{"rgba(255,0,0,0.5)", "#ff000080"} {
		ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[`+
			`{"uid":"e1","id":"ema","params":{"length":21},"colors":{"value":"`+saved+`"}}]}],"settings":{"volume":false}}`, nil)
		settingsOf(t, ts, "e1")
		pressButton(t, ts, "Inputs")
		typeIn(t, ts, "Length", "30")
		pressButton(t, ts, "Ok")
		if in := paneIndicators(t, ts)[0].(map[string]any); !isJSON(t, in["colors"], `{"value":"`+saved+`"}`) || paramsOf(t, ts, 0)["length"] != 30.0 {
			t.Errorf("%s: after a change of the length the EMA is %v", saved, in)
		}
		settingsOf(t, ts, "e1")
		pressButton(t, ts, "Style")
		pressButton(t, ts, "Exponential Moving Average (EMA) colour")
		ts.w.Frame()
		pressButton(t, ts, "#ff9800")
		ts.w.Press(key.NameEscape, 0)
		ts.w.Frame()
		pressButton(t, ts, "Ok")
		if in := paneIndicators(t, ts)[0].(map[string]any); !isJSON(t, in["colors"], `{"value":"#ff9800"}`) {
			t.Errorf("%s: after a pick the EMA's colours are %v", saved, in["colors"])
		}
		ts.Close()
	}
}

// Adding an indicator with a time input from the Indicators dialog says one thing, as the browser version:
// where to click.
func TestOneToastForAnAnchoredIndicator(t *testing.T) {
	ts := openPicker(t, image.Pt(1280, 800), 1, nil)
	ts.w.Type("anchored vwap")
	ts.w.Frame()
	ts.clickText(t, "Anchored VWAP")
	ts.w.Frame()
	if _, ok := ts.w.Find(anchorToast); !ok || !ts.chart.PickingBar() {
		t.Errorf("no %q, or the chart doesn't wait (%v): %v", anchorToast, ts.chart.PickingBar(), ts.w.Texts())
	}
	if _, ok := ts.w.Find("Added Anchored VWAP"); ok {
		t.Error("it also says \"Added Anchored VWAP\"")
	}
}

// The bar-close countdown goes on under the settings dialog, which previews on the chart: the chart is laid
// out disabled under a modal popup, and its frame requests are made by the shell then.
func TestTheCountdownGoesOnUnderTheDialog(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	if !ts.host.Modal() {
		t.Fatal("the settings dialog isn't modal; the test proves nothing")
	}
	ts.w.Frame()
	at, ok := ts.w.Wakeup()
	if next := ts.w.Now().Truncate(time.Second).Add(time.Second); !ok || at.After(next) {
		t.Errorf("under the dialog the next frame is at %v (%v), want by %v for the countdown", at, ok, next)
	}
}

// A frame of the dialog in which nothing changed doesn't build the form's result again (two JSON texts
// and a clone of the indicator); a change, and a sync that put the state's entry back, do.
func TestPreviewOnlyAfterAChange(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	settingsOf(t, ts, "e1")
	built := ts.settings.previews
	for range 5 {
		ts.w.Frame()
	}
	if n := ts.settings.previews - built; n != 0 {
		t.Errorf("5 frames without a change previewed %d times", n)
	}
	typeIn(t, ts, "Length", "50")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; ts.settings.previews == built || got != "50 close" {
		t.Errorf("after a change the preview shows EMA %s, previewed %d times", got, ts.settings.previews-built)
	}
	built = ts.settings.previews
	ts.sync() // the state's entry is shown again
	ts.w.Frame()
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Args; ts.settings.previews == built || got != "50 close" {
		t.Errorf("after a sync the preview shows EMA %s, previewed %d times", got, ts.settings.previews-built)
	}
}

// A time input's field is wider than a number's, which leaves its label less room: a long one takes two
// lines in its column and stays clear of the field.
func TestALongLabelOnATimeRow(t *testing.T) {
	const long = "Anchor of the session that this indicator starts from"
	mine := ta.Def{ID: "custom:anchored", Name: "Anchored", Overlay: true,
		Inputs:  []ta.Input{{Key: "anchor", Label: long, Type: "time", Default: 0.0}},
		Outputs: []ta.Output{{Key: "value"}}}
	js := `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"m1","id":"custom:anchored","params":{}}]}],"settings":{"volume":false}}`
	ts := openStudies(t, js, func(f *fakeData) {
		f.defs = func() []ta.Def { return append(ta.All(), mine) }
		f.compute = func(_ context.Context, _ string, bars []series.Candle, _ map[string]any) (*ta.Result, error) {
			r := ta.NewResult()
			r.Series["value"] = make([]float64, len(bars))
			return r, nil
		}
	})
	settingsOf(t, ts, "m1")
	label, ok := ts.w.Find(long)
	if !ok {
		t.Fatalf("no label among %v", ts.w.Texts())
	}
	pick, ok := ts.w.FindButton(pickOnChart)
	if !ok {
		t.Fatal("no Pick on chart")
	}
	one, _ := ts.w.Find("Timeframe")
	if label.Dy() < 2*one.Dy() || label.Max.X > pick.Min.X {
		t.Errorf("the long label is at %v (a line is %d high), the field's column starts at %d", label, one.Dy(), pick.Min.X)
	}
}

// A window that closes with an indicator's settings open keeps what the chart shows, in one write, with the
// number in a field that is being typed in taken as when the field is left. An untouched dialog writes
// nothing.
func TestClosingTheWindowKeepsAnIndicatorsSettings(t *testing.T) {
	for _, tc := range []struct {
		name   string
		do     func(t *testing.T, ts *testShell)
		length float64
		writes int
	}{
		{"a number shown on the chart", func(t *testing.T, ts *testShell) {
			typeIn(t, ts, "Length", "34")
			ts.w.Press(key.NameReturn, 0)
			waitForStudies(t, ts)
			if got := studyByID(t, ts.chart, "e1").Args; !strings.HasPrefix(got, "34") {
				t.Fatalf("the chart shows the EMA with %q", got)
			}
		}, 34, 1},
		{"a number being typed", func(t *testing.T, ts *testShell) { typeIn(t, ts, "Length", "55") }, 55, 1},
		{"no number", func(t *testing.T, ts *testShell) { typeIn(t, ts, "Length", "-") }, 21, 0},
		{"nothing", func(*testing.T, *testShell) {}, 21, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ts := openStudies(t, emaAndRSI, nil)
			settingsOf(t, ts, "e1")
			writes := 0
			defer ts.store.Subscribe(func(state.Change) { writes++ })()
			tc.do(t, ts)
			if writes != 0 {
				t.Fatalf("%d writes before the window closed", writes)
			}
			ts.Close()
			if got := paramsOf(t, ts, 0)["length"]; got != tc.length || writes != tc.writes {
				t.Errorf("after the window closed the length is %v in %d writes, want %v in %d", got, writes, tc.length, tc.writes)
			}
		})
	}
}
