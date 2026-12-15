package main

import (
	"testing"
	"time"

	"tradecraft/internal/state"
)

// Windows ending the session, or an installer that replaces the running copy, stops the app through
// askToQuit (quit.OnSessionEnd). No window asks about its unsaved changes or refuses the close that may
// follow, a change made just before is saved, and the drafts and both windows are there at the next launch.
func TestTheSessionsEndAsksNothingAndKeepsTheDrafts(t *testing.T) {
	const two = `{"windows":[` +
		`{"frame":[100,80,1000,700],"mode":"windowed","tabs":[{"layout":"A"}],"active":0},` +
		`{"frame":[200,120,1000,700],"mode":"windowed","tabs":[{"layout":"B"}],"active":0}]}`
	d, _, home := deskOn(t, draftLayouts, two, offlineData{}, mainScreen)
	if len(d.wins) != 2 {
		t.Fatalf("%d windows, want two", len(d.wins))
	}
	w := d.wins[1]
	if !w.asksBeforeClosing() {
		t.Fatal("the window with the draft closes without asking: the test shows nothing")
	}
	d.state.Update("test", func(st *state.State) {
		l, _ := st.Layouts.Get("B")
		sym := "B:LAST"
		l.Draft.Panes[0].Symbol = &sym
		st.Layouts.Set("B", l)
	})

	start := time.Now()
	d.askToQuit()
	for i, w := range d.wins {
		if w.onClosing() {
			t.Errorf("window %d refuses to close at the session's end", i+1)
		}
		if w.ask.dialog.Body != nil && w.ask.dialog.IsOpen(&w.host) {
			t.Errorf("window %d asks at the session's end", i+1)
		}
	}
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	// Windows waits five seconds, and Server.Stop may take two of them.
	if took := time.Since(start); took > 4*time.Second {
		t.Errorf("the stop took %v", took)
	}
	select {
	case <-d.stopped:
	default:
		t.Error("stopped isn't closed: the answer to Windows would wait until its limit")
	}

	d2, err := launchWith(home, 0, offlineData{}, &fakeMaker{})
	if err != nil {
		t.Fatal(err)
	}
	defer d2.close()
	if len(d2.wins) != 2 {
		t.Errorf("%d windows came back, want two", len(d2.wins))
	}
	d2.state.View(func(st *state.State) {
		l, _ := st.Layouts.Get("B")
		if l.Draft == nil || *l.Draft.Panes[0].Symbol != "B:LAST" || *l.Panes[0].Symbol != "B:ONE" {
			t.Errorf("layout B came back as %+v, want its saved charts and the last draft", l)
		}
	})
}
