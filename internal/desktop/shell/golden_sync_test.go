//go:build golden

package shell

import "testing"

func init() {
	// Two by two on the fixture's bars; the first and the third chart are on one symbol, so with the pointer
	// on the first one the third also draws the horizontal line.
	goldenPoses["sync-crosshair"] = goldenScene{
		panes: `,{"symbol":"BINANCE:ETHUSDT","tf":"4h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"},{"symbol":"FX:EURUSD","tf":"15m"}`,
		state: `,"layout":"4","active":0`,
		pose: func(t *testing.T, ts *testShell, _ float32) {
			waitForAll(t, ts)
			ts.w.Move(ts.inSlot(0, 0.55, 0.45))
			ts.w.Frame()
			ts.w.Frame()
		},
	}
	goldenPoses["sync-tag-menu"] = goldenScene{
		panes: gridPanes,
		state: `,"layout":"4"`,
		pose: func(t *testing.T, ts *testShell, _ float32) {
			waitForAll(t, ts)
			ts.setSyncGroup(ts.slots[0], "🔵")
			ts.w.Frame()
			x, y := ts.syncButton(t, 0)
			ts.w.Click(x, y)
			ts.w.Frame()
			ts.w.Frame()
		},
	}
}
