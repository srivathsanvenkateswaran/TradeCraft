package shell

import (
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/theme"
)

// pressCompareSettings clicks the middle of the button called name in the compare's settings dialog, or
// where the dialog's popups are.
func pressCompareSettings(t *testing.T, ts *testShell, name string) {
	t.Helper()
	r, ok := image.Rectangle{}, false
	if d := &ts.cmpSettings.dialog; d.IsOpen(&ts.host) {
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

// threeCompares has one compare on each scale.
const threeCompares = `{"panes":[{"symbol":"X:A","tf":"1h","compare":["X:B","X:C","X:D"],` +
	`"compareOpts":{"X:B":{"color":"#3179f5"},"X:C":{"color":"#00c853","scale":"price"},"X:D":{"color":"#ff9800","scale":"pane"}}}]}`

func TestTheEyeHidesACompare(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	n := ts.changes(t)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActHide, Compare: "X:B"})
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Hidden == nil || !*o.Hidden || *n != 1 {
		t.Errorf("after Hide: %+v in %d updates", o, *n)
	}
	if c := compareOf(t, ts, "X:B"); !c.Hidden {
		t.Error("the chart still draws it")
	}
	ts.legendEvent(chart.LegendEvent{Act: chart.ActHide, Compare: "X:B"}) // Show
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Hidden != nil && *o.Hidden {
		t.Errorf("after Show: %+v", o)
	}
	if c := compareOf(t, ts, "X:B"); c.Hidden {
		t.Error("the chart doesn't draw it again")
	}
	// It keeps its bars while hidden, so that Show is at once.
	ts.legendEvent(chart.LegendEvent{Act: chart.ActHide, Compare: "X:B"})
	if len(compareOf(t, ts, "X:B").Bars) == 0 {
		t.Error("a hidden compare lost its bars")
	}
}

func TestRemoveACompareFromTheLegend(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	n := ts.changes(t)
	f := ts.feedOf("X:C")
	ts.legendEvent(chart.LegendEvent{Act: chart.ActRemove, Compare: "X:C"})
	p := ts.paneNow(0)
	if !slices.Equal(p.Compare, []string{"X:B", "X:D"}) || *n != 1 {
		t.Errorf("compare %v after %d updates", p.Compare, *n)
	}
	if _, ok := p.CompareOpts.Get("X:C"); ok {
		t.Error("its options stay")
	}
	if len(ts.chart.Compares()) != 2 || !f.stopped() {
		t.Errorf("the chart has %d compares, the feed stopped %v", len(ts.chart.Compares()), f.stopped())
	}
}

func TestACompareSettingsColour(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	ts.w.Frame()
	if !ts.cmpSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open the compare's dialog")
	}
	pressCompareSettings(t, ts, "Colour")
	if !ts.cmpSettings.palette.IsOpen(&ts.host) {
		t.Fatal("the colour button doesn't open the palette")
	}
	pressCompareSettings(t, ts, "#ff9800")
	if str(optOf(t, ts.paneNow(0), "X:B").Color) != "#3179f5" {
		t.Error("a pick was written before Ok")
	}
	ts.w.Press(key.NameEscape, 0)
	pressCompareSettings(t, ts, "Ok")
	if ts.cmpSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Ok left the dialog open")
	}
	o := optOf(t, ts.paneNow(0), "X:B")
	if str(o.Color) != "#ff9800" || o.Width != nil || o.Scale != nil {
		t.Errorf("options %+v with colour %s", o, str(o.Color))
	}
	if c := compareOf(t, ts, "X:B"); c.Color != theme.Hex("#ff9800") {
		t.Errorf("the chart's colour is %v", c.Color)
	}
}

func TestACompareSettingsWidth(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "2")
	pressCompareSettings(t, ts, "4")
	pressCompareSettings(t, ts, "Ok")
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Width == nil || *o.Width != 4 {
		t.Errorf("options %+v", o)
	}
	if c := compareOf(t, ts, "X:B"); c.Width != 4 {
		t.Errorf("the chart's width is %v", c.Width)
	}
}

// Cancel writes nothing.
func TestACompareSettingsCancel(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "2")
	pressCompareSettings(t, ts, "3")
	n := ts.changes(t)
	pressCompareSettings(t, ts, "Cancel")
	if *n != 0 || optOf(t, ts.paneNow(0), "X:B").Width != nil {
		t.Errorf("Cancel wrote: %d updates, %+v", *n, optOf(t, ts.paneNow(0), "X:B"))
	}
}

func TestAComparesScaleCanChange(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "Scale")
	pressCompareSettings(t, ts, "Same % scale")
	pressCompareSettings(t, ts, "New pane")
	pressCompareSettings(t, ts, "Ok")
	if got := str(optOf(t, ts.paneNow(0), "X:B").Scale); got != "pane" {
		t.Errorf("scale %s", got)
	}
	if c := compareOf(t, ts, "X:B"); c.Scale != chart.ComparePane {
		t.Errorf("the chart has scale %v", c.Scale)
	}
	// And back to Same % scale, which is the default: the key goes.
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "Scale")
	pressCompareSettings(t, ts, "New pane")
	pressCompareSettings(t, ts, "Same % scale")
	pressCompareSettings(t, ts, "Ok")
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Scale != nil {
		t.Errorf("scale %s", str(o.Scale))
	}
}

// A compare that another window removed closes its dialog.
func TestACompareSettingsCloseWhenItsCompareGoes(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	ts.removeCompare(ts.cur(), "X:B")
	ts.w.Frame()
	ts.w.Frame()
	if ts.cmpSettings.dialog.IsOpen(&ts.host) {
		t.Error("the dialog is open for a compare that is gone")
	}
}

// More has no menu yet: it does nothing, and writes nothing.
func TestMoreChangesNothing(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	n := ts.changes(t)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActMore, Compare: "X:B"})
	if *n != 0 {
		t.Errorf("%d updates", *n)
	}
}

// The compare pane's owner is never saved as an indicator's.
func TestTheComparePanesOwnerIsNotSaved(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	owners := ts.chart.PaneOwners()
	if !slices.ContainsFunc(owners, func(o string) bool { return len(o) > 0 && o[0] == 0 }) {
		t.Fatalf("the chart has no pane for X:D: %q", owners)
	}
	ts.saveHeights()
	p := ts.paneNow(0)
	if p.Heights == nil || p.Heights.ByOwner == nil {
		t.Fatal("no heights were written")
	}
	for _, k := range p.Heights.ByOwner.Keys() {
		if len(k) > 0 && k[0] == 0 {
			t.Errorf("heights name the compare pane %q", k)
		}
	}
	// Reading them back doesn't move the compare's pane.
	ts.w.Frame()
	if got := ts.chart.PaneOwners(); !slices.Equal(got, owners) {
		t.Errorf("the panes are %q after %q", got, owners)
	}
}

// A tab, a window or the app that closes with a compare's settings open keeps what they show, as it does with an
// indicator's and the chart's.
func TestClosingKeepsTheOpenCompareSettings(t *testing.T) {
	ts := compareShell(t, threeCompares, nil, nil)
	ts.legendEvent(chart.LegendEvent{Act: chart.ActSettings, Compare: "X:B"})
	ts.w.Frame()
	pressCompareSettings(t, ts, "2")
	pressCompareSettings(t, ts, "3")
	if optOf(t, ts.paneNow(0), "X:B").Width != nil {
		t.Fatal("the width was written before the dialog closed")
	}
	ts.Close()
	if o := optOf(t, ts.paneNow(0), "X:B"); o.Width == nil || *o.Width != 3 {
		t.Errorf("the saved options are %+v", o)
	}
}
