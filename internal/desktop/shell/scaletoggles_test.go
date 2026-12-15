package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/state"
)

// pane is the pane on screen as the state's file has it.
func (ts *testShell) pane(t *testing.T) map[string]any {
	t.Helper()
	panes, _ := written(t, ts)["panes"].([]any)
	if len(panes) == 0 {
		return nil
	}
	p, _ := panes[0].(map[string]any)
	return p
}

// overAxis puts the pointer on the price axis, on the price pane's part of it or, for pane k+1, on the
// k-th indicator pane's.
func (ts *testShell) overAxis(pane int) {
	r := ts.regions.chart
	y := float32(r.Min.Y + 200)
	if pane > 0 {
		y = float32(r.Max.Y - 60) // over the time axis, in the last indicator pane
	}
	ts.w.Move(float32(r.Max.X-20), y)
}

// scaleButton is the middle, in the window, of the chart's button act of pane, with the pointer on that
// pane's part of the price axis.
func (ts *testShell) scaleButton(t *testing.T, pane int, act chart.ScaleAct) (float32, float32) {
	t.Helper()
	ts.overAxis(pane)
	r, ok := ts.chart.ScaleButton(pane, act)
	if !ok {
		t.Fatalf("pane %d shows no button %d with the pointer on its axis", pane, act)
	}
	r = r.Add(ts.regions.chart.Min)
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

// changes counts the changes of the state from now on.
func (ts *testShell) changes(t *testing.T) *int {
	n := new(int)
	t.Cleanup(ts.store.Subscribe(func(state.Change) { *n++ }))
	return n
}

// tradingview.com has A and L at the foot of the price axis while the pointer is on it, and nothing for
// the scale in the bottom bar (measurements file, section 9.3). A click on L is ⌥L: the chart is in log,
// the pane's log is written, and the button is drawn as on.
func TestLogToggle(t *testing.T) {
	ks := newKeyShell(t)
	ts := ks.testShell
	for _, name := range []string{"%", "log", "auto", "A", "L"} {
		if _, ok := ts.w.FindButton(name); ok {
			t.Errorf("the window has a kit button %q", name)
		}
	}
	if _, ok := ts.chart.ScaleButton(0, chart.ScaleLog); ok {
		t.Fatal("L shows before the pointer is on the price axis")
	}
	n := ts.changes(t)
	x, y := ts.scaleButton(t, 0, chart.ScaleLog)
	ts.w.Click(x, y)
	if ts.chart.Mode() != scale.Log || !isOn(ks.logKey()) || !ts.chart.ScaleOn(0, chart.ScaleLog) {
		t.Fatalf("after a click on L the chart is in mode %v, the state's log is %v and L is drawn on: %v",
			ts.chart.Mode(), logText(ks.logKey()), ts.chart.ScaleOn(0, chart.ScaleLog))
	}
	if *n != 1 {
		t.Errorf("the click changed the state %d times, want once", *n)
	}
	ks.w.Press("L", key.ModAlt)
	if ts.chart.Mode() != scale.Normal || !isOff(ks.logKey()) || ts.chart.ScaleOn(0, chart.ScaleLog) {
		t.Fatalf("after ⌥L the chart is in mode %v, the state's log is %v and L is drawn on: %v",
			ts.chart.Mode(), logText(ks.logKey()), ts.chart.ScaleOn(0, chart.ScaleLog))
	}
	if *n != 2 {
		t.Errorf("click and key changed the state %d times, want twice", *n)
	}
}

// ⌥P is the pane's scale: "percent", and nothing when it is off. Percent and log exclude each other, in
// the chart and in the state; tradingview.com has no button for percent.
func TestPercentToggle(t *testing.T) {
	ks := newKeyShell(t)
	ts := ks.testShell
	ks.w.Press("L", key.ModAlt)
	n := ts.changes(t)
	ks.w.Press("P", key.ModAlt)
	if p := ts.pane(t); ts.chart.Mode() != scale.Percent || p["scale"] != "percent" || p["log"] != false {
		t.Fatalf("after ⌥P the chart is in mode %v and the pane is %v", ts.chart.Mode(), p)
	}
	if *n != 1 {
		t.Errorf("⌥P changed the state %d times, want once", *n)
	}
	if ts.chart.ScaleOn(0, chart.ScaleLog) || !ts.chart.ScaleOn(0, chart.ScaleAuto) {
		t.Error("in percent L is drawn on, or A off")
	}
	// Another tab's log, which today's browser version writes beside a scale it doesn't read, wins.
	ks.w.Press("L", key.ModAlt)
	if p := ts.pane(t); ts.chart.Mode() != scale.Log || p["log"] != true {
		t.Fatalf("⌥L from percent: mode %v, pane %v", ts.chart.Mode(), p)
	} else if _, has := p["scale"]; has {
		t.Fatalf("⌥L from percent left the pane's scale: %v", p)
	}
	ks.w.Press("L", key.ModAlt)
	ks.w.Press("P", key.ModAlt)
	ks.w.Press("P", key.ModAlt)
	if p := ts.pane(t); ts.chart.Mode() != scale.Normal {
		t.Fatalf("⌥P twice: mode %v", ts.chart.Mode())
	} else if _, has := p["scale"]; has {
		t.Fatalf("percent off left the pane's scale: %v", p)
	}
}

// A follows the chart: off after the price axis was dragged, on again at a click, and not in the state.
// The log scale leaves it as it is, and percent turns it on, as measured on tradingview.com.
func TestAutoToggle(t *testing.T) {
	ks := newKeyShell(t)
	ts := ks.testShell
	n := ts.changes(t)
	r := ts.regions.chart
	if !ts.chart.ScaleOn(0, chart.ScaleAuto) {
		t.Fatal("A is off on a new chart")
	}
	ts.w.Drag(float32(r.Max.X-20), float32(r.Min.Y+200), float32(r.Max.X-20), float32(r.Min.Y+300), 5)
	if ts.chart.AutoScale() || ts.chart.ScaleOn(0, chart.ScaleAuto) {
		t.Fatal("after a drag of the price axis auto scale is on")
	}
	ks.w.Press("L", key.ModAlt)
	if ts.chart.AutoScale() {
		t.Fatal("⌥L turned auto scale on")
	}
	ks.w.Press("L", key.ModAlt)
	*n = 0
	x, y := ts.scaleButton(t, 0, chart.ScaleAuto)
	ts.w.Click(x, y)
	if !ts.chart.AutoScale() || !ts.chart.ScaleOn(0, chart.ScaleAuto) {
		t.Fatal("a click on A left auto scale off")
	}
	ts.w.Advance(time.Second)
	x, y = ts.scaleButton(t, 0, chart.ScaleAuto)
	ts.w.Click(x, y)
	if ts.chart.AutoScale() {
		t.Fatal("a second click on A left auto scale on")
	}
	if *n != 0 {
		t.Errorf("A changed the state %d times", *n)
	}
	ks.w.Press("P", key.ModAlt)
	if !ts.chart.AutoScale() {
		t.Fatal("⌥P left auto scale off")
	}
	// A in percent: off, and then on again with the chart back in prices, in the state too.
	ts.w.Advance(time.Second)
	x, y = ts.scaleButton(t, 0, chart.ScaleAuto)
	ts.w.Click(x, y)
	if ts.chart.AutoScale() || ts.chart.Mode() != scale.Percent {
		t.Fatalf("A in percent: auto %v, mode %v", ts.chart.AutoScale(), ts.chart.Mode())
	}
	ts.w.Advance(time.Second)
	x, y = ts.scaleButton(t, 0, chart.ScaleAuto)
	ts.w.Click(x, y)
	if !ts.chart.AutoScale() || ts.chart.Mode() != scale.Normal {
		t.Fatalf("A on again in percent: auto %v, mode %v", ts.chart.AutoScale(), ts.chart.Mode())
	}
	if _, has := ts.pane(t)["scale"]; has {
		t.Fatalf("the pane still has its scale: %v", ts.pane(t))
	}
}

// ⌥I is the pane's inverted: true, and nothing when it is off.
func TestInvertedIsSaved(t *testing.T) {
	ks := newKeyShell(t)
	ts := ks.testShell
	n := ts.changes(t)
	ks.w.Press("I", key.ModAlt)
	if p := ts.pane(t); !ts.chart.Inverted() || p["inverted"] != true {
		t.Fatalf("after ⌥I the chart is inverted: %v, and the pane is %v", ts.chart.Inverted(), p)
	}
	ks.w.Press("I", key.ModAlt)
	if p := ts.pane(t); ts.chart.Inverted() {
		t.Fatal("after ⌥I again the chart is inverted")
	} else if _, has := p["inverted"]; has {
		t.Fatalf("inverted off left the pane's key: %v", p)
	}
	if *n != 2 {
		t.Errorf("two ⌥I changed the state %d times", *n)
	}
	// The mode's keys stay out of it.
	if p := ts.pane(t); p["log"] != nil || p["scale"] != nil {
		t.Errorf("⌥I wrote the mode: %v", p)
	}
}

// The chart starts as the pane says, and follows it when another tab changes it. A scale the desktop
// doesn't know is not percent, and stays in the file through the desktop's own changes, as does every
// other key of the pane.
func TestScaleFromTheState(t *testing.T) {
	for _, tc := range []struct {
		pane     string
		mode     scale.Mode
		inverted bool
	}{
		{`{}`, scale.Normal, false},
		{`{"scale":"percent"}`, scale.Percent, false},
		{`{"scale":"percent","inverted":true}`, scale.Percent, true},
		{`{"log":true,"inverted":true}`, scale.Log, true},
		{`{"log":true,"scale":"percent"}`, scale.Log, false}, // the browser turned log on beside a scale it doesn't read
		{`{"log":false,"scale":"percent"}`, scale.Percent, false},
		{`{"scale":"indexed","inverted":"yes"}`, scale.Indexed, false},
		{`{"scale":"dollars"}`, scale.Normal, false},
		{`{"scale":7,"inverted":0}`, scale.Normal, false},
	} {
		v := viewOf(parse(t, `{"panes":[`+tc.pane+`]}`), "")
		if v.mode() != tc.mode || v.Inverted != tc.inverted {
			t.Errorf("%s: mode %v, inverted %v; want %v and %v", tc.pane, v.mode(), v.Inverted, tc.mode, tc.inverted)
		}
	}

	ts := openTestShell(t, `{"panes":[{"scale":"percent","inverted":true,"future":{"a":1}}]}`, &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	if ts.chart.Mode() != scale.Percent || !ts.chart.Inverted() {
		t.Fatalf("the chart starts in mode %v, inverted %v", ts.chart.Mode(), ts.chart.Inverted())
	}
	patch(t, ts, "panes", `[{"scale":"dollars","future":{"a":1}}]`)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Normal || ts.chart.Inverted() {
		t.Fatalf("after another tab's change the chart is in mode %v, inverted %v", ts.chart.Mode(), ts.chart.Inverted())
	}
	// The desktop's own changes keep what it doesn't know: the scale, and the key beside it.
	ts.w.Press("I", key.ModAlt)
	ts.w.Press("L", key.ModAlt)
	if p := ts.pane(t); !isJSON(t, p, `{"scale":"dollars","future":{"a":1},"inverted":true,"log":true}`) {
		t.Fatalf("the pane is %v", p)
	}
	patch(t, ts, "panes", `[{"scale":"percent"}]`)
	ts.w.Frame()
	if ts.chart.Mode() != scale.Percent || ts.chart.Inverted() {
		t.Fatalf("percent from another tab: mode %v, inverted %v", ts.chart.Mode(), ts.chart.Inverted())
	}
}

// The buttons' tooltips are tradingview.com's: the name alone, over the button. Its tooltips there print
// no keys.
func TestScaleTooltips(t *testing.T) {
	ks := newKeyShell(t)
	ts := ks.testShell
	for _, tc := range []struct {
		act chart.ScaleAct
		tip string
	}{{chart.ScaleAuto, "Auto (fits data to screen)"}, {chart.ScaleLog, "Logarithmic"}} {
		x, y := ts.scaleButton(t, 0, tc.act)
		ts.w.Move(x, y)
		ts.w.Advance(600 * time.Millisecond)
		tip, ok := ts.w.Find(tc.tip)
		if !ok {
			t.Fatalf("no tooltip %q: %v", tc.tip, ts.w.Texts())
		}
		b, _ := ts.chart.ScaleButton(0, tc.act)
		b = b.Add(ts.regions.chart.Min)
		if tip.Max.Y > b.Min.Y || tip.Min.Y < b.Min.Y-30 {
			t.Errorf("%q is at %v, want just over the button at %v", tc.tip, tip, b)
		}
		for _, x := range ts.w.Texts() {
			if x.Text == "⌥" || x.Text == "Alt" {
				t.Errorf("%q prints a key: %v", tc.tip, ts.w.Texts())
			}
		}
		ts.w.Move(600, 400)
		ts.w.Advance(time.Second)
	}
}

// An indicator pane's buttons are for its own scale, which the chart keeps: nothing of them is written.
func TestAnIndicatorPanesScaleButtons(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	n := ts.changes(t)
	x, y := ts.scaleButton(t, 1, chart.ScaleLog)
	ts.w.Click(x, y)
	if !ts.chart.ScaleOn(1, chart.ScaleLog) || ts.chart.Mode() != scale.Normal {
		t.Fatalf("the pane's L: on %v, the price pane in mode %v", ts.chart.ScaleOn(1, chart.ScaleLog), ts.chart.Mode())
	}
	ts.w.Advance(time.Second)
	x, y = ts.scaleButton(t, 1, chart.ScaleAuto)
	ts.w.Click(x, y)
	if ts.chart.ScaleOn(1, chart.ScaleAuto) || !ts.chart.AutoScale() {
		t.Fatalf("the pane's A: on %v, the price pane's auto %v", ts.chart.ScaleOn(1, chart.ScaleAuto), ts.chart.AutoScale())
	}
	// ⌥L is the price pane's.
	ts.w.Press("L", key.ModAlt)
	if ts.chart.Mode() != scale.Log || !ts.chart.ScaleOn(1, chart.ScaleLog) {
		t.Fatal("⌥L didn't go to the price pane alone")
	}
	if *n != 1 {
		t.Errorf("the state changed %d times, want once, for ⌥L", *n)
	}
}
