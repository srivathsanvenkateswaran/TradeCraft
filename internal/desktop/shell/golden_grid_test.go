//go:build golden

package shell

import (
	"testing"
)

// gridPanes is the charts after the first of the grids' images: each on its own symbol and interval, all on
// the fixture's bars.
const gridPanes = `,{"symbol":"BINANCE:ETHUSDT","tf":"4h"},{"symbol":"US:AAPL","tf":"1D"},{"symbol":"FX:EURUSD","tf":"15m"}`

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
}
