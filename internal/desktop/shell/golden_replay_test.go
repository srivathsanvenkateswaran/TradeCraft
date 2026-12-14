//go:build golden

package shell

import (
	"testing"

	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
)

func init() {
	goldenPoses["replay-picking"] = goldenScene{
		pose: func(t *testing.T, ts *testShell, _ float32) {
			press(t, ts.w, replayLabel)
			ts.w.Frame()
			ts.w.Move(ts.inSlot(0, 0.6, 0.45))
			ts.w.Frame()
			ts.w.Frame()
		},
	}
	paused := func(t *testing.T, ts *testShell) {
		d := ts.slots[0].chart.Data()
		ts.replayFrom(replay.End(d.Bars[len(d.Bars)-60].Time, d.Tf), 0)
		waitReplay(t, ts)
		ts.w.Move(ts.inSlot(0, 0.5, 1.2)) // off the chart
		ts.w.Frame()
	}
	goldenPoses["replay-paused"] = goldenScene{
		pose: func(t *testing.T, ts *testShell, _ float32) { paused(t, ts) },
	}
	goldenPoses["replay-playing"] = goldenScene{
		pose: func(t *testing.T, ts *testShell, _ float32) {
			paused(t, ts)
			ts.togglePlay()
			ts.w.Frame()
		},
	}
	// Two 1h and two 4h charts, the 4h ones made from the fixture's hours; the moment is two hours into a 4h bar,
	// which the 1h update interval builds from its first two hours.
	goldenPoses["replay-grid"] = goldenScene{
		panes: `,{"symbol":"BINANCE:ETHUSDT","tf":"4h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"},{"symbol":"FX:EURUSD","tf":"1h"}`,
		state: `,"layout":"4","active":0`,
		data: func(f *fakeData) {
			hours := f.bars
			four := series.Resample(hours, series.MustParseTf("4h"))
			f.tfBars = map[string][]series.Candle{"4h": four}
			f.older = olderFrom(map[string][]series.Candle{"1h": hours, "4h": four})
		},
		pose: func(t *testing.T, ts *testShell, _ float32) {
			waitForAll(t, ts)
			four := ts.slots[1].chart.Data().Bars
			at := replay.End(four[len(four)-12].Time, "4h") + 2*3600
			ts.rp.sess.All = true
			ts.replayFrom(at, 0)
			ts.setReplayStep("1h")
			waitReplay(t, ts)
			ts.w.Move(ts.inSlot(0, 0.5, 1.2))
			ts.w.Frame()
		},
	}
}
