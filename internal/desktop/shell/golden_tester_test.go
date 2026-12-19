//go:build golden

package shell

import (
	"testing"

	"tradecraft/internal/backtest"
)

// testerPane is the pane of the tester's scenes: EMA cross (9/21) as it is added from the Indicators dialog.
var testerPane = func() string {
	b, err := backtest.Marshal(stamped(backtest.Example("EMA cross (9/21)")))
	if err != nil {
		panic(err)
	}
	return `,"indicators":[{"uid":"s1","id":"strategy:EMA cross (9/21)","params":` + string(b) + `}]`
}()

// testerScene is a scene with the strategy's report on the view named, after more.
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
	// The overview's page in four views: its top in the panel as it opens, then, in a panel dragged as high
	// as the window lets it be, the cards with All metrics open, Performance analysis by side, and the page's
	// end with Trades analysis.
	tall := func(more func(ts *testShell, s float32)) func(t *testing.T, ts *testShell, s float32) {
		return func(t *testing.T, ts *testShell, s float32) {
			ts.setBottomHeight(640)
			ts.w.Frame()
			more(ts, s)
		}
	}
	goldenPoses["tester-report"] = testerScene("", nil)
	goldenPoses["tester-report-metrics"] = testerScene("", tall(func(ts *testShell, s float32) {
		ts.tester.metricsOpen = true
		ts.tester.page.ScrollTo(int((tlTop + tlChartCard) * s))
	}))
	goldenPoses["tester-report-performance"] = testerScene("", tall(func(ts *testShell, s float32) {
		ts.tester.bySide = true
		ts.tester.page.ScrollTo(int((tlTop + tlChartCard + tlGap + tlCardH + tlMoreGap + tlMoreH + tlSection - 12) * s))
	}))
	goldenPoses["tester-report-analysis"] = testerScene("", tall(func(ts *testShell, s float32) {
		ts.tester.page.ScrollTo(1 << 30)
	}))
	goldenPoses["tester-trades"] = testerScene("List of trades", func(t *testing.T, ts *testShell, s float32) {
		ts.setBottomHeight(640)
		ts.w.Frame()
		ts.tradeClicked(1)
		ts.w.Frame()
		r := ts.regions.panel
		ts.w.Move(float32(r.Min.X)+300*s, float32(r.Min.Y)+(testerHeadH+tlListHead+30)*s)
	})
	goldenPoses["tester-quant"] = testerScene("Quant checks", func(t *testing.T, ts *testShell, s float32) {
		press(t, ts.w, quantRunName)
		waitForQuant(t, ts)
	})
	dialog := func(tab string) goldenScene {
		return goldenScene{pane: testerPane, pose: func(t *testing.T, ts *testShell, s float32) {
			waitForStudies(t, ts)
			waitForStrategy(t, ts)
			ts.openSettings("s1")
			ts.w.Frame()
			if tab != "" {
				press(t, ts.w, tab)
			}
			ts.w.Frame()
		}}
	}
	goldenPoses["strategy-inputs"] = dialog("")
	goldenPoses["strategy-properties"] = dialog("Properties")
	goldenPoses["indicators-star"] = goldenScene{state: `,"strategies":{"My breakout":{"entryLong":[{"left":"close","op":">","right":100}]}}`, pose: func(t *testing.T, ts *testShell, s float32) {
		ts.toggleFavourite("ad")
		press(t, ts.w, "Indicators")
		ts.w.Frame()
		r, ok := ts.w.Find("Aroon")
		if !ok {
			t.Fatal("no Aroon row")
		}
		ts.w.Move(float32(r.Min.X)+80*s, float32(r.Min.Y)+6*s)
		ts.w.Frame()
	}}
}
