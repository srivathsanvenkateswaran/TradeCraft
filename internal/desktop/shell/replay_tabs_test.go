package shell

import (
	"image"
	"testing"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// Bar replay in the desktop's tabs (PR 7 with PR 11).

// A hidden tab's replay stops playing and keeps its session: shown again it is in replay at the moment it
// was hidden at, paused, and its record says so.
func TestAHiddenTabsReplayPausesAndKeepsItsSession(t *testing.T) {
	ts := replayShell(t, oneHourly, nil)
	at := ts.startAt(0, 300)
	ts.setReplaySpeed(2)
	ts.w.Frame()
	press(t, ts.w, "Play")
	ts.w.Frame()
	ts.w.Advance(time.Second)
	if ts.rp.sess.At != at+2*3600 || !ts.rp.sess.Playing {
		t.Fatalf("before hiding the replay is at %d steps, playing %v", (ts.rp.sess.At-at)/3600, ts.rp.sess.Playing)
	}
	ts.SetHidden(true)
	moment := ts.rp.sess.At
	if !ts.rp.has || ts.rp.sess.Playing {
		t.Fatalf("hidden: replay %v, playing %v", ts.rp.has, ts.rp.sess.Playing)
	}
	if r := ts.savedReplay(); r == nil || r.Playing == nil || *r.Playing || r.At == nil || int64(*r.At) != moment {
		t.Errorf("the hidden tab's replay is saved as %+v, want paused at %d", r, moment)
	}
	ts.SetHidden(false)
	ts.w.Frame()
	ts.w.Advance(3 * time.Second)
	if cut, ok := ts.cutOf(0); !ok || ts.rp.sess.At != moment || ts.rp.sess.Playing || cut > moment {
		t.Errorf("shown again: replaying %v at %d (was %d), playing %v", ok, ts.rp.sess.At, moment, ts.rp.sess.Playing)
	}
	// It plays on when asked.
	press(t, ts.w, "Play")
	ts.w.Frame()
	ts.w.Advance(time.Second)
	if ts.rp.sess.At != moment+2*3600 {
		t.Errorf("played again, the replay is %d steps on", (ts.rp.sess.At-moment)/3600)
	}
}

// A tab's replay is its own layout's: another tab's layout gets none, and closing the tab during the replay
// writes it as it is, as leaving the layout does.
func TestAReplayIsItsTabsLayouts(t *testing.T) {
	open := func(store *state.Store, id string) *testShell {
		setup := func(f *fakeData, c *Config) { f.tfBars, c.LayoutID = replayBars(), id }
		var ts *testShell
		if store == nil {
			ts = openTestShellWith(t, twoLayouts, &memPrefs{}, image.Pt(1280, 800), 1, setup)
		} else {
			ts = openShellOn(t, store, &memPrefs{}, image.Pt(1280, 800), 1, setup)
		}
		waitForAll(t, ts)
		return ts
	}
	a := open(nil, "A")
	b := open(a.store, "B")
	replayOf := func(id string) (r *state.ReplayState) {
		a.store.View(func(st *state.State) { r = layouts.OpenOf(st, id).Replay })
		return r
	}
	at := b.startAt(b.active, 300)
	a.w.Frame()
	if r := replayOf("B"); r == nil || r.At == nil || int64(*r.At) != at {
		t.Fatalf("layout B's replay is %+v, want one at %d", r, at)
	}
	if replayOf("A") != nil || a.rp.has || stateLayoutID(a) != "A" {
		t.Errorf("the other tab: its layout's replay %v, replaying %v, layoutId %q", replayOf("A"), a.rp.has, stateLayoutID(a))
	}
	// Two steps on, then the tab closes: the record has the moment it closed at.
	b.stepForward()
	b.w.Frame()
	b.stepForward()
	b.w.Frame()
	moment := b.rp.sess.At
	b.Close()
	if r := replayOf("B"); moment == at || r == nil || r.At == nil || int64(*r.At) != moment {
		t.Errorf("after the tab closed %d steps on, layout B's replay is %+v", (moment-at)/3600, r)
	}
	if replayOf("A") != nil {
		t.Error("closing the tab gave the other layout a replay")
	}
}
