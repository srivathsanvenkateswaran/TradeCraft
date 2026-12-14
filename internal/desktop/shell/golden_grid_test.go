//go:build golden

package shell

import (
	"strings"
	"testing"

	"gioui.org/io/key"
)

// gridPanes is the charts after the first of the grids' images: each on its own symbol and interval, all on
// the fixture's bars.
const gridPanes = `,{"symbol":"BINANCE:ETHUSDT","tf":"4h"},{"symbol":"US:AAPL","tf":"1D"},{"symbol":"FX:EURUSD","tf":"15m"}`

// sixteenPanes is fifteen charts after the first, for the grid of four by four.
var sixteenPanes = strings.Repeat(gridPanes, 5)

func init() {
	goldenPoses["grid-menu"] = goldenScene{panes: gridPanes, state: `,"layout":"2v"`, pose: func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, "Layout setup")
		r, ok := ts.w.FindButtonIn("2-2", ts.gridMenu.popup.Rect())
		if !ok {
			t.Fatal("no 2-2 in the menu")
		}
		ts.w.Move(centre(r))
		ts.w.Frame()
	}}
	// Two columns, TradingView's 2h (the browser's 2v), the second active.
	goldenPoses["grid-2h"] = goldenScene{panes: gridPanes, state: `,"layout":"2v","active":1`, pose: waitForGrid}
	// Two by two, the first active.
	goldenPoses["grid-4"] = goldenScene{panes: gridPanes, state: `,"layout":"4"`, pose: waitForGrid}
	// Four by four, the sixth active.
	goldenPoses["grid-16c4"] = goldenScene{panes: sixteenPanes, state: `,"layout":"16","active":5`, pose: waitForGrid}
	// Two by two with the second chart maximized.
	goldenPoses["grid-maximized"] = goldenScene{panes: gridPanes, state: `,"layout":"4","active":1`, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForAll(t, ts)
		ts.w.Press(key.NameReturn, key.ModAlt)
		ts.w.Frame()
	}}
}

// waitForGrid waits until every chart of the grid has its bars.
func waitForGrid(t *testing.T, ts *testShell, _ float32) {
	waitForAll(t, ts)
}
