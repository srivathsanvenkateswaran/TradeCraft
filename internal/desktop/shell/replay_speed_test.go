package shell

import (
	"context"
	"testing"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

// Playing keeps the speed's clock: at 10 steps a second with an EMA on the chart, about 100 steps show in 10 s
// of the window's time, although each shows a frame after it was asked for, once its run of the studies is
// done.
func TestPlayingKeepsTheSpeed(t *testing.T) {
	tokens, ran := make(chan struct{}, 1), make(chan struct{}, 1)
	ts := replayShell(t, withEMA, nil)
	waitReplay(t, ts)
	ts.startAt(0, 100)
	waitReplay(t, ts)
	// From now on a run of the studies ends when the test lets it, between two frames.
	ts.data.mu.Lock()
	ts.data.compute = func(ctx context.Context, id string, bars []series.Candle, params map[string]any) (*ta.Result, error) {
		select {
		case <-tokens:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		defer func() { ran <- struct{}{} }()
		return ta.Compute(id, bars, params)
	}
	ts.data.mu.Unlock()
	ts.setReplaySpeed(10)
	ts.togglePlay()
	ts.w.Frame()
	shown := ts.rp.shown
	end := ts.w.Now().Add(10 * time.Second)
	for ts.w.Now().Before(end) {
		// A display's frame every 10 ms. A step asked for in one frame has its studies by the next, which shows
		// it 10 ms after it was asked for, as a window's next frame does.
		ts.w.Advance(10 * time.Millisecond)
		ts.w.Frame()
		if ts.rp.stepping {
			tokens <- struct{}{}
			select {
			case <-ran:
			case <-time.After(5 * time.Second):
				t.Fatal("the step's run of the studies didn't end")
			}
			// Its result reaches the loader on the run's own goroutine, which a busy machine can hold back.
			for late := time.Now().Add(5 * time.Second); ts.slots[0].studies.runs.Pending() != ""; time.Sleep(100 * time.Microsecond) {
				if time.Now().After(late) {
					t.Fatal("the step's run of the studies ended, but its result didn't reach the loader")
				}
			}
		}
	}
	if n := ts.rp.shown - shown; n < 97 || n > 101 {
		t.Errorf("%d steps showed in 10 s at 10 a second", n)
	}
}
