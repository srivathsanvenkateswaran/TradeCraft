package shell

import (
	"image"
	"testing"
	"time"

	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/series"
)

// The exit check of bar replay (PR 7), on two daily charts whose source has 5,000 days and whose load brought
// the last 3,000: a start by a click, by a date ten years back, at the first available date and at a random
// bar; playing to the end of a page; a step forward; another speed; one-chart mode; a pause, and a shell
// opened on the same store resumes the replay where it was, paused; Jump to real-time, and the charts are
// live and the layout has no replay.
func TestExitReplay(t *testing.T) {
	day := testStart.Truncate(24 * time.Hour)
	daily := barsOf("1D", 5000, day.Add(-24*time.Hour))
	setup := func(f *fakeData, _ *Config) {
		f.tfBars = map[string][]series.Candle{"1D": daily[2000:]}
		f.older = olderFrom(map[string][]series.Candle{"1D": daily})
	}
	js := `{"layout":"2h","panes":[{"symbol":"A","tf":"1D"},{"symbol":"B","tf":"1D"}],"settings":{"syncReplay":true}}`
	ts := openTestShellWith(t, js, &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, ts)

	// By a click.
	press(t, ts.w, replayLabel)
	ts.w.Frame()
	ts.w.Move(ts.inSlot(0, 0.5, 0.5))
	ts.w.Frame()
	ts.w.Click(ts.inSlot(0, 0.5, 0.5))
	waitReplay(t, ts)
	if _, ok := ts.cutOf(1); !ts.rp.has || !ok {
		t.Fatal("a click didn't start the replay on both charts")
	}

	// By a date ten years back: before the loaded bars, so a window of older ones comes.
	press(t, ts.w, selectBarLabel)
	ts.w.Frame()
	pressText(t, ts, selectDateLabel)
	ts.w.Frame()
	tenYears := day.AddDate(-10, 0, 0)
	ts.rp.date.row.set(tenYears, 0)
	press(t, ts.w, selectDateGo)
	waitReplay(t, ts)
	if end, ok := ts.cutOf(0); !ok || end != tenYears.Unix() || !ts.slots[0].replay.window {
		t.Fatalf("ten years back the cut is %v %v", time.Unix(end, 0).UTC(), ok)
	}

	// Play to the end of the window's first page and on into the next.
	ts.setReplaySpeed(10)
	ts.togglePlay()
	ts.w.Frame()
	pageEnd := ts.slots[0].replay.to
	for i := 0; i < 400 && ts.rp.sess.At <= pageEnd; i++ {
		ts.w.Advance(time.Second)
		select {
		case <-ts.data.woke:
		case <-time.After(5 * time.Millisecond):
		}
	}
	if ts.rp.sess.At <= pageEnd {
		t.Errorf("playing didn't go past the first page's end %v: at %v", time.Unix(pageEnd, 0).UTC(), time.Unix(ts.rp.sess.At, 0).UTC())
	}
	ts.togglePlay()
	waitReplay(t, ts)

	// A step forward, and another speed.
	at := ts.rp.sess.At
	press(t, ts.w, "Forward")
	waitReplay(t, ts)
	if ts.rp.sess.At != at+86400 {
		t.Errorf("forward went %v", time.Duration(ts.rp.sess.At-at)*time.Second)
	}
	press(t, ts.w, "10x")
	ts.w.Frame()
	pressText(t, ts, "0.5x")
	ts.w.Frame()
	if ts.rp.sess.Speed != 0.5 {
		t.Errorf("the speed is %v", ts.rp.sess.Speed)
	}

	// The first available date and a random bar, among the bars the chart has (here the window's and the
	// pages joined to it).
	bars := ts.cur().chart.Data().Bars
	ts.pickStart(startFirst)
	waitReplay(t, ts)
	if end, _ := ts.cutOf(0); end != bars[100].Time {
		t.Errorf("the first available date is %v, want %v", time.Unix(end, 0).UTC(), time.Unix(bars[100].Time, 0).UTC())
	}
	bars = ts.cur().chart.Data().Bars
	ts.pickStart(startRandom)
	waitReplay(t, ts)
	if end, _ := ts.cutOf(0); end < bars[100].Time || end > bars[len(bars)-101].Time {
		t.Errorf("a random bar at %v", time.Unix(end, 0).UTC())
	}

	// One-chart mode: the second chart is live again.
	press(t, ts.w, allChartsLabel)
	ts.w.Frame()
	pressText(t, ts, currentChartLabel)
	waitForAll(t, ts)
	waitReplay(t, ts)
	if _, ok := ts.cutOf(1); ok {
		t.Error("in one-chart mode the second chart replays")
	}

	// Paused and saved; a shell on the same store resumes it, paused.
	press(t, ts.w, "Forward")
	waitReplay(t, ts)
	at = ts.rp.sess.At
	ts.togglePlay()
	ts.togglePlay()
	ts.w.Frame()
	again := openTestShellWith(t, string(ts.store.Raw()), &memPrefs{}, image.Pt(1280, 800), 1, setup)
	waitForAll(t, again)
	waitReplay(t, again)
	if !again.rp.has || again.rp.sess.Playing || again.rp.sess.At != at || again.rp.sess.All {
		t.Fatalf("the reopened replay: has %v, playing %v, at %v (want %v), all %v", again.rp.has, again.rp.sess.Playing,
			time.Unix(again.rp.sess.At, 0).UTC(), time.Unix(at, 0).UTC(), again.rp.sess.All)
	}
	if end, ok := again.cutOf(0); !ok || replay.End(end, "1D") != at {
		t.Errorf("the reopened chart is cut at %v %v", time.Unix(end, 0).UTC(), ok)
	}

	// Jump to real-time: live, and the layout has no replay.
	press(t, again.w, jumpToRealTime)
	waitForAll(t, again)
	if _, ok := again.cutOf(0); ok {
		t.Error("the chart is still cut")
	}
	if r := again.savedReplay(); r != nil {
		t.Errorf("the layout keeps %+v", r)
	}
	if d := again.slots[0].chart.Data(); d.Bars[len(d.Bars)-1].Time != daily[len(daily)-1].Time {
		t.Error("the chart doesn't show its latest bars")
	}
}
