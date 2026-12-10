package shell

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/pointer"
)

// With 200 drawings on the chart and one selected, ten seconds of an idle window lay out no frame but the
// bottom bar's clock's, once a minute.
func TestIdleWithDrawingsAsksForNoFrames(t *testing.T) {
	list := make([]string, 200)
	for i := range list {
		k := 300 + i%150
		list[i] = trendJSON("d"+string(rune('a'+i%26))+string(rune('a'+i/26)), k, 100+float64(i%10), k+40, 110-float64(i%7))
	}
	js := `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"drawings":{"BINANCE:BTCUSDT":[` + strings.Join(list, ",") + `]}}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) { f.bars = closedBars })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if !ts.chart.Select("daa") {
		t.Fatal("no drawing daa")
	}
	ts.w.Frame()
	// The pointer rests on the chart's plot, right of the drawing column, away from the drawings.
	ts.w.Move(float32(ts.regions.chart.Min.X+5), 300)
	ts.w.Frame()
	if c := ts.w.Cursor(); c != pointer.CursorCrosshair {
		t.Fatalf("the pointer has the cursor %v, not the chart's crosshair", c)
	}
	ts.w.Frame()
	frames := ts.w.Frames()
	ts.w.Advance(10 * time.Second)
	if n := ts.w.Frames() - frames; n > 1 {
		t.Errorf("%d frames in 10 s", n)
	}
}
