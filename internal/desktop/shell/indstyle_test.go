package shell

import (
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/dash"
)

const emaColourButton = "Exponential Moving Average (EMA) colour"

// closePalette closes the colour popup with Esc, as a click on Ok would only close the popup first.
func closePalette(ts *testShell) {
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
}

// openStyle opens the Style tab of indicator uid's settings and its first output's colour popup.
func openStyle(t *testing.T, ts *testShell, uid, button string) {
	t.Helper()
	settingsOf(t, ts, uid)
	pressButton(t, ts, "Style")
	pressButton(t, ts, button)
	ts.w.Frame()
	if !ts.settings.palette.IsOpen(&ts.host) {
		t.Fatal("the colour button doesn't open the palette")
	}
}

// A line's colour popup has its width and its style, as a drawing's has (stage 2's menus); a histogram's has
// not.
func TestTheStyleTabHasWidthAndStyle(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	openStyle(t, ts, "e1", emaColourButton)
	if !ts.settings.palette.Line || ts.settings.palette.Width != 1 || ts.settings.palette.Dash != 0 {
		t.Errorf("the popup is for a line: %v, width %d, style %d", ts.settings.palette.Line, ts.settings.palette.Width, ts.settings.palette.Dash)
	}
	for _, name := range []string{"1px", "2px", "3px", "4px"} {
		if _, ok := ts.w.FindButton(name); !ok {
			t.Errorf("the popup has no %s", name)
		}
	}
	pressButton(t, ts, "Ok")
	// MACD's histogram has no width or style.
	ts = openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"m1","id":"macd","params":{}}]}],"settings":{"volume":false}}`, nil)
	openStyle(t, ts, "m1", "Histogram colour")
	if ts.settings.palette.Line {
		t.Error("a histogram's popup has a width and a style")
	}
}

// A width picked shows on the chart at once, nothing is written before Ok, and Ok writes styles.<output>.width
// in one update and leaves the other keys of the entry.
func TestWidthIsWritten(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	n := countUpdates(t, ts)
	openStyle(t, ts, "e1", emaColourButton)
	pressButton(t, ts, "3px")
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Series[0].Width; got != 3 {
		t.Errorf("after the pick the line is %v dp wide", got)
	}
	if n.Load() != 0 {
		t.Errorf("%d updates before Ok", n.Load())
	}
	pressButton(t, ts, "Dashed line")
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Series[0].Dash; !slices.Equal(got, dash.Dashed(3)) {
		t.Errorf("after the pick the line's dash is %v, want %v", got, dash.Dashed(3))
	}
	ts.w.Frame()
	closePalette(ts)
	pressButton(t, ts, "Ok")
	if n.Load() != 1 {
		t.Errorf("%d updates at Ok", n.Load())
	}
	in := paneIndicators(t, ts)[0]
	if !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":21,"source":"close"},"colors":{"value":"#2962ff"},"styles":{"value":{"width":3,"dash":"dashed"}}}`) {
		t.Errorf("after Ok the EMA is %v", in)
	}
	waitForStudies(t, ts)
	s := studyByID(t, ts.chart, "e1").Series[0]
	if s.Width != 3 || !slices.Equal(s.Dash, dash.Dashed(3)) {
		t.Errorf("after Ok the line is %v dp with dash %v", s.Width, s.Dash)
	}
	// Dotted, and the other keys of a style stay.
	patch(t, ts, "panes", `[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21},"styles":{"value":{"width":2,"zz":1},"other":{"width":4}},"future":1}]}]`)
	ts.w.Frame()
	openStyle(t, ts, "e1", emaColourButton)
	pressButton(t, ts, "Dotted line")
	closePalette(ts)
	pressButton(t, ts, "Ok")
	in = paneIndicators(t, ts)[0]
	if !isJSON(t, in, `{"uid":"e1","id":"ema","params":{"length":21,"source":"close"},"colors":{"value":"#2962ff"},"styles":{"value":{"width":2,"dash":"dotted","zz":1},"other":{"width":4}},"future":1}`) {
		t.Errorf("after the second Ok the EMA is %v", in)
	}
}

func TestCancelKeepsTheOldStyle(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21},"styles":{"value":{"width":2}}}]}],"settings":{"volume":false}}`, nil)
	before := stateBytes(t, ts)
	n := countUpdates(t, ts)
	openStyle(t, ts, "e1", emaColourButton)
	if ts.settings.palette.Width != 2 {
		t.Errorf("the popup says width %d, want the saved 2", ts.settings.palette.Width)
	}
	pressButton(t, ts, "4px")
	pressButton(t, ts, "Dotted line")
	waitForStudies(t, ts)
	closePalette(ts)
	pressButton(t, ts, "Cancel")
	waitForStudies(t, ts)
	if got := studyByID(t, ts.chart, "e1").Series[0]; got.Width != 2 || got.Dash != nil {
		t.Errorf("after Cancel the line is %v dp with dash %v", got.Width, got.Dash)
	}
	if stateBytes(t, ts) != before || n.Load() != 0 {
		t.Errorf("Cancel wrote: %d updates", n.Load())
	}
}

// Reset settings takes the styles away with the colours, as the browser's Defaults does.
func TestResetTakesTheStylesAway(t *testing.T) {
	ts := openStudies(t, `{"panes":[{"symbol":"A:ONE","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":21},"styles":{"value":{"width":3,"dash":"dashed"}}}]}],"settings":{"volume":false}}`, nil)
	settingsOf(t, ts, "e1")
	pressButton(t, ts, "Defaults")
	pressText(t, ts, resetSettings)
	pressButton(t, ts, "Ok")
	in := paneIndicators(t, ts)[0]
	if !isJSON(t, in, `{"uid":"e1","id":"ema","params":{},"colors":{}}`) {
		t.Errorf("after Reset settings and Ok the EMA is %v", in)
	}
}

// A template carries the styles with the indicators (L33).
func TestATemplateKeepsTheStyles(t *testing.T) {
	ts := openStudies(t, emaAndRSI, nil)
	openStyle(t, ts, "e1", emaColourButton)
	pressButton(t, ts, "4px")
	pressButton(t, ts, "Dotted line")
	closePalette(ts)
	pressButton(t, ts, "Ok")
	ts.saveIndicatorTemplate("Styled", false, false)
	ts.applyIndicatorTemplate(ts.onlyTemplateID(t))
	waitForStudies(t, ts)
	in := paneIndicators(t, ts)[0].(map[string]any)
	if st, _ := in["styles"].(map[string]any); !isJSON(t, st, `{"value":{"width":4,"dash":"dotted"}}`) || in["uid"] == "e1" {
		t.Errorf("after applying the template the EMA is %v", in)
	}
	if s := studyByID(t, ts.chart, in["uid"].(string)).Series[0]; s.Width != 4 || !slices.Equal(s.Dash, dash.Dotted(4)) {
		t.Errorf("the line is %v dp with dash %v", s.Width, s.Dash)
	}
	_ = chart.LineSeries
}

func (ts *testShell) onlyTemplateID(t *testing.T) string {
	id, _ := ts.onlyTemplate(t)
	return id
}
