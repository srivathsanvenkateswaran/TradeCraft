package shell

import (
	"context"
	"encoding/json"
	"image"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// heldCompute is a Compute that waits for gate while held is set, as a slow indicator or one on another
// interval whose bars are still loading does.
func heldCompute(held *atomic.Bool, gate chan struct{}) func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
	return func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
		if held.Load() {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return ta.Compute(id, bars, params)
	}
}

// lookAhead is what slot k shows from after the moment at, "" when nothing: a bar that ends after it (a
// forming bar is built from what had ended by then), or a study with values for more bars than it shows.
func (ts *testShell) lookAhead(k int, at int64) string {
	sl := ts.slots[k]
	d := sl.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return ""
	}
	r, cut := sl.chart.Replay()
	if !cut {
		return "a chart without a cut"
	}
	shown := 0
	for _, b := range d.Bars {
		if b.Time <= r.End {
			shown++
			if r.Forming == nil && replay.End(b.Time, d.Tf) > at {
				return "a bar that ends " + time.Unix(replay.End(b.Time, d.Tf), 0).UTC().String()
			}
		}
	}
	for _, st := range sl.chart.Studies() {
		if st.Pending || st.Err != "" {
			continue
		}
		for _, se := range st.Series {
			if len(se.Values) > shown {
				return "a study with " + itoa(int64(len(se.Values))) + " values over " + itoa(int64(shown)) + " bars"
			}
		}
	}
	return ""
}

// watchHeld lays out frames while the studies are held and reports the first frame in which slot k showed
// anything from after at.
func (ts *testShell) watchHeld(t *testing.T, k int, at int64, frames int) {
	t.Helper()
	for i := range frames {
		ts.w.Frame()
		time.Sleep(3 * time.Millisecond)
		if k < len(ts.slots) {
			if what := ts.lookAhead(k, at); what != "" {
				t.Errorf("frame %d: chart %d shows %s, after the moment %v", i, k, what, time.Unix(at, 0).UTC())
				return
			}
		}
	}
}

func TestAnIntervalChangeShowsNothingAfterTheMoment(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	ts := replayShell(t, withEMA, func(f *fakeData) { f.compute = heldCompute(&held, gate) })
	waitReplay(t, ts)
	day := testStart.Truncate(24 * time.Hour)
	at := day.Add(-24*time.Hour + 13*time.Hour + 30*time.Minute).Unix() // within yesterday's daily bar
	ts.replayFrom(at, 0)
	waitReplay(t, ts)
	held.Store(true)
	ts.setTf("1D")
	ts.watchHeld(t, 0, at, 20)
	held.Store(false)
	close(gate)
	waitReplay(t, ts)
	if what := ts.lookAhead(0, at); what != "" {
		t.Errorf("after the studies came the chart shows %s", what)
	}
}

func TestAnIntervalChangeWithoutStudiesShowsNothingAfterTheMoment(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	day := testStart.Truncate(24 * time.Hour)
	at := day.Add(-24*time.Hour + 13*time.Hour + 30*time.Minute).Unix()
	ts.replayFrom(at, 0)
	waitReplay(t, ts)
	ts.setTf("1D")
	ts.watchHeld(t, 0, at, 20)
}

func TestAChartAddedInAllChartsModeShowsNothingAfterTheMoment(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	ts := replayShell(t, `{"panes":[{"symbol":"A","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5}}]}],"settings":{"syncReplay":true}}`,
		func(f *fakeData) { f.compute = heldCompute(&held, gate) })
	waitReplay(t, ts)
	at := replay.End(openBars[300].Time, "1h")
	ts.startAtMoment(t, at, 0)
	held.Store(true)
	ts.update(func(st *state.State) {
		layouts.Edit(st, "", testStart, func(l *state.Layout) {
			g := "2h"
			l.Grid = &g
			var p state.Pane
			if err := json.Unmarshal([]byte(`{"symbol":"B","tf":"1h","indicators":[{"uid":"e2","id":"ema","params":{"length":5}}]}`), &p); err != nil {
				t.Fatal(err)
			}
			l.Panes = append(l.Panes, p)
		})
	})
	ts.watchHeld(t, 1, at, 30)
	held.Store(false)
	close(gate)
}

func TestAResumedReplayShowsNothingAfterTheMoment(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	held.Store(true)
	at := replay.End(openBars[300].Time, "1h")
	pane := `{"symbol":"A","tf":"1h","indicators":[{"uid":"e1","id":"ema","params":{"length":5}}]}`
	js := `{"layout":"1","panes":[` + pane + `],"active":0,"layoutId":"L1","layouts":{"L1":{"layout":"s","active":0,"panes":[` + pane +
		`],"replay":{"at":` + itoa(at) + `,"mode":"one","chart":0,"playing":false}}}}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.tfBars = replayBars()
		f.compute = heldCompute(&held, gate)
	})
	ts.watchHeld(t, 0, at, 30)
	if !ts.rp.has {
		t.Error("the replay wasn't resumed")
	}
	held.Store(false)
	close(gate)
}

func TestAStartBeforeTheBarsShowsNothingAfterTheMoment(t *testing.T) {
	gate := make(chan struct{})
	var held atomic.Bool
	ts := replayShell(t, withEMA, func(f *fakeData) {
		f.tfBars["1h"] = deep[3000:]
		f.older = olderFrom(map[string][]series.Candle{"1h": deep})
		f.compute = heldCompute(&held, gate)
	})
	waitReplay(t, ts)
	at := replay.End(deep[1000].Time, "1h")
	held.Store(true)
	ts.replayFrom(at, 0)
	ts.watchHeld(t, 0, at, 30)
	if !ts.slots[0].replay.window {
		t.Error("the window didn't come")
	}
	held.Store(false)
	close(gate)
	waitReplay(t, ts)
	if end, _ := ts.cutOf(0); end != deep[1000].Time {
		t.Errorf("the cut is at %v", time.Unix(end, 0).UTC())
	}
}
