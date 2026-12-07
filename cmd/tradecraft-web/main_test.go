//go:build js && wasm

// These run in Node: GOOS=js GOARCH=wasm go test ./cmd/tradecraft-web, with Go's lib/wasm on the PATH.

package main

import (
	"bytes"
	"encoding/json"
	"image"
	"log"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/state"
)

// TestThePageStarts makes the page's shell and lays it out before and after its first load fails, so a
// panic at startup in a browser fails CI.
func TestThePageStarts(t *testing.T) {
	woke := make(chan struct{}, 1)
	sh := newShell(func() {
		select {
		case woke <- struct{}{}:
		default:
		}
	})
	t.Cleanup(sh.Close)
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { sh.Layout(gtx) })
	select {
	case <-woke:
	case <-time.After(30 * time.Second):
		t.Fatal("the first load didn't end")
	}
	w.Frame()
	if w.Frames() < 2 {
		t.Errorf("%d frames, want 2", w.Frames())
	}
}

func TestStubStateTellsWhatChanged(t *testing.T) {
	st := newStubState()
	var got []state.Change
	cancel := st.Subscribe(func(c state.Change) { got = append(got, c) })
	layoutName := "2h"
	st.Update("desktop", func(s *state.State) { s.Layout = &layoutName })
	st.Update("desktop", func(s *state.State) { s.Layout = &layoutName }) // the same value: no change
	cancel()
	st.Update("desktop", func(s *state.State) { s.Layout = nil })
	if len(got) != 1 || got[0].Origin != "desktop" || !slices.Equal(got[0].Keys, []string{"layout"}) {
		t.Errorf("changes %+v, want one of [layout]", got)
	}
}

func TestStubStateDropsAChangeThatIsntJSON(t *testing.T) {
	var logged bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(prev) })
	st := newStubState()
	told := false
	st.Subscribe(func(state.Change) { told = true })
	st.Update("desktop", func(s *state.State) { s.Strategies = json.RawMessage("{") })
	st.View(func(s *state.State) {
		if s.Strategies != nil {
			t.Errorf("strategies %q, want the change undone", s.Strategies)
		}
	})
	if told {
		t.Error("a dropped change was told")
	}
	if !strings.Contains(logged.String(), "dropped") {
		t.Errorf("log %q", logged.String())
	}
}
