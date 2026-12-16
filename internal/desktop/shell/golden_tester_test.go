//go:build golden

package shell

import (
	"testing"

	"tradecraft/internal/backtest"
)

// testerPane is the pane of the tester's scenes: EMA cross (9/21) as it is added from the Indicators dialog.
var testerPane = func() string {
	b, err := backtest.Marshal(backtest.Example("EMA cross (9/21)"))
	if err != nil {
		panic(err)
	}
	return `,"indicators":[{"uid":"s1","id":"strategy:EMA cross (9/21)","params":` + string(b) + `}]`
}()

// testerScene is a scene with the strategy's report on the tab named, after more.
func testerScene(tab string, more func(t *testing.T, ts *testShell, s float32)) goldenScene {
	return goldenScene{pane: testerPane, pose: func(t *testing.T, ts *testShell, s float32) {
		waitForStudies(t, ts)
		waitForStrategy(t, ts)
		ts.openBottom(testerTabID)
		ts.w.Frame()
		if tab != "" {
			press(t, ts.w, tab)
			ts.w.Frame()
		}
		if more != nil {
			more(t, ts, s)
		}
		ts.w.Frame()
	}}
}

func init() {
	goldenPoses["tester-metrics"] = testerScene("", nil)
	goldenPoses["tester-performance"] = testerScene("Performance analysis", nil)
	goldenPoses["tester-analysis"] = testerScene("Trades analysis", nil)
	goldenPoses["tester-trades"] = testerScene("List of trades", func(t *testing.T, ts *testShell, s float32) {
		r := ts.regions.panel
		ts.w.Move(float32(r.Min.X)+300*s, float32(r.Min.Y)+200*s)
	})
}
