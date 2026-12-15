package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A patch whose "settingsChanged", "panesChanged" or "layoutsFrom" isn't what that key holds is refused
// whole. Taken as far as it could be read, a layout that came with something else than its copies would
// replace the stored one, charts and drawings and all, and the sender would be told ok.
func TestAPatchWithAWrongShapeIsRefused(t *testing.T) {
	for _, body := range []string{
		`{"settingsChanged":[1],"watchlists":{"w":["x"]}}`,
		`{"settingsChanged":null}`,
		`{"settingsChanged":7,"activeWatchlist":"w"}`,
		`{"panesChanged":[{"tf":"4h"}]}`,
		`{"panesChanged":null}`,
		`{"panesChanged":{"0":null}}`,
		`{"panesChanged":{"0":7}}`,
		`{"panesChanged":{"1e0":{"tf":"1"}}}`,
		`{"panesChanged":{"+0":{"tf":"1"}}}`,
		`{"panesChanged":{"-1":{"tf":"1"}}}`,
		`{"panesChanged":{"00":{"tf":"1"}}}`,
		`{"panesChanged":{"99999999999999999999":{"tf":"1"}}}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":{"name":"a"}}}`,
		`{"layouts":[]}`,
		`{"layouts":7,"shared":"x"}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":[1]}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":null}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":7}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":["x",7]}}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":[{"name":"a"},[]]}}`,
		`{"layouts":{"A":7},"layoutsFrom":{"A":[{"name":"a"}]}}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"B":7}}`,
		// A copy says that part of a list is as the layout has it, and the layout has no such part.
		`{"layouts":{"A":{"name":"mine","panes":[{"symbol":"A1","drawings":[{"id":"d"}]}]}},"layoutsFrom":{"A":[{"name":"a","panes":[{"symbol":"A1","drawings":[{"same":[0,2]}]}]}]}}`,
		`{"layouts":{"A":{"name":"mine"}},"layoutsFrom":{"A":[{"name":"a","drawings":{"X":[{"same":[0,1]}]}}]}}`,
	} {
		st, _ := layoutsStore(t)
		before := st.Raw()
		events := 0
		st.Subscribe(func(Change) { events++ })
		var p patch
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		err := st.PatchBy(Sender{Origin: "http", Layout: "A"}, p)
		if !errors.Is(err, ErrBadPatch) {
			t.Errorf("%s: the error is %v, want ErrBadPatch", body, err)
		}
		if after := st.Raw(); !bytes.Equal(before, after) || events != 0 {
			t.Errorf("%s: the state is %s after %d events; it was %s", body, after, events, before)
		}
	}
	// What these keys may hold beside the usual is taken.
	st, _ := layoutsStore(t)
	var empty patch
	json.Unmarshal([]byte(`{"settingsChanged":{},"panesChanged":{},"layoutsFrom":{}}`), &empty)
	if err := st.PatchBy(Sender{Origin: "http", Layout: "A"}, empty); err != nil {
		t.Error(err)
	}
	mustPatch(t, st, `{"layoutsFrom":{"A":[{}]}}`) // no layout to go with: nothing to do
	mustPatch(t, st, `{"layouts":{"A":null},"layoutsFrom":{"A":[{"name":"a"}]}}`)
	if layoutText(t, st, "A") != "" {
		t.Error("A wasn't removed")
	}
}

// The fields of a chart that the state doesn't have don't make one. A sender names such a chart when its
// copy of the charts is older than a change elsewhere that left fewer of them: it is told to load them
// again, and nothing of its patch is taken, where it used to be told ok for an edit that went nowhere or
// that left a chart without a symbol.
func TestChangedFieldsOfAChartThatIsntThere(t *testing.T) {
	for _, body := range []string{
		`{"panesChanged":{"1":{"tf":"4h"}},"activeWatchlist":"w"}`,
		`{"panesChanged":{"1":{"tf":"4h","symbol":null}}}`,
		`{"panesChanged":{"1":{"tf":"4h","symbol":7}}}`,
		`{"panesChanged":{"0":{"tf":"4h"},"2":{"symbol":"X"}}}`,
		`{"panesChanged":{"7":{"symbol":"X"}}}`,
	} {
		for _, layouts := range []bool{false, true} {
			delay(t, time.Hour)
			dir := t.TempDir()
			write(t, dir, `{"layout":"1","panes":[{"symbol":"A1","tf":"1h"}],"active":0}`)
			if layouts {
				write(t, dir, `{"layoutId":"A","layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h"}],"active":0}}}`)
			}
			st := open(t, dir)
			before := st.Raw()
			var p patch
			json.Unmarshal([]byte(body), &p)
			by := Sender{Origin: "http"}
			if layouts {
				by.Layout = "A"
			}
			if err := st.PatchBy(by, p); !errors.Is(err, ErrStaleLayout) {
				t.Errorf("%s, layouts %v: the error is %v, want ErrStaleLayout", body, layouts, err)
			}
			if after := st.Raw(); !bytes.Equal(before, after) {
				t.Errorf("%s, layouts %v: the state is %s; it was %s", body, layouts, after, before)
			}
		}
	}
	// The chart after the last one is added, with its symbol.
	delay(t, time.Hour)
	dir := t.TempDir()
	write(t, dir, `{"layout":"1","panes":[{"symbol":"A1","tf":"1h"}],"active":0}`)
	st := open(t, dir)
	mustPatch(t, st, `{"panesChanged":{"0":{"tf":"4h"},"1":{"symbol":"NEW","tf":"1D"}}}`)
	isJSON(t, "the charts", st.Get("panes"), `[{"symbol":"A1","tf":"4h"},{"symbol":"NEW","tf":"1D"}]`)
}

// A PATCH that merges a layout doesn't hold up the desktop app, whose every frame waits for the lock that
// Update takes. The merge is made before the file is written, without that lock, and when an Update came in
// meanwhile it used to be made again with the lock held: for a layout of 5000 drawings that was the better
// part of a second.
func TestAMergedLayoutDoesntHoldUpUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("times a merge")
	}
	delay(t, time.Hour)
	layout := func(list string) string {
		return `{"name":"a","panes":[{"symbol":"X"}],"drawings":{"X":[` + list + `]}}`
	}
	base := drawnList("a", 5000)
	body := patch{
		"layouts":     json.RawMessage(`{"A":` + layout(base+","+drawnList("m", 1)) + `}`),
		"layoutsFrom": json.RawMessage(`{"A":[` + layout(base+","+drawnList("q", 1)) + `]}`),
	}
	// wait is the longest that an Update waited while the store took a PATCH.
	wait := func(body patch) time.Duration {
		dir := t.TempDir()
		write(t, dir, `{"layoutId":"A","layouts":{"A":`+layout(base+","+drawnList("t", 1))+`}}`)
		st := open(t, dir)
		var stop atomic.Bool
		worst := make(chan time.Duration)
		go func() {
			var w time.Duration
			for i := 0; !stop.Load(); i++ {
				from := time.Now()
				st.Update("desktop", func(s *State) { s.ActiveWatchlist = ptr(fmt.Sprint(i)) })
				w = max(w, time.Since(from))
				time.Sleep(time.Millisecond)
			}
			worst <- w
		}()
		time.Sleep(50 * time.Millisecond)
		if err := st.Patch("http", body); err != nil {
			t.Fatal(err)
		}
		stop.Store(true)
		w := <-worst
		got := layoutText(t, st, "A")
		for _, id := range []string{`"m0000000"`, `"a0004999"`} {
			if !bytes.Contains([]byte(got), []byte(id)) {
				t.Fatalf("the layout doesn't have %s", id)
			}
		}
		if _, merged := body["layoutsFrom"]; merged && !bytes.Contains([]byte(got), []byte(`"t0000000"`)) {
			t.Fatal("the merged layout doesn't have the server's drawing")
		}
		return w
	}
	// A layout that replaces the stored one is read into the state with the lock held, as ever, and that
	// is what a merged one may cost an Update too: the bound is twice that wait, which is long under the
	// race detector. The best of three tries counts: the machine may be busy with other tests.
	var best, bound time.Duration
	for try := 0; try < 3; try++ {
		whole := wait(patch{"layouts": body["layouts"]})
		merged := wait(body)
		if best, bound = merged, max(150*time.Millisecond, 2*whole); best <= bound {
			return
		}
	}
	t.Errorf("an Update waited %v for a PATCH that merged a layout, and %v at most for one that replaced it", best, bound)
}

// An Update of the same layout that comes in while a PATCH is being written isn't lost, and neither is the
// PATCH: it is merged again, into the layout as that Update left it.
func TestAPatchAndAnUpdateOfOneLayoutAtATime(t *testing.T) {
	delay(t, time.Hour)
	for round := range 20 {
		dir := t.TempDir()
		write(t, dir, `{"layoutId":"A","layouts":{"A":{"name":"a","panes":[{"symbol":"X"}]}}}`)
		st := open(t, dir)
		done := make(chan struct{})
		const n = 30
		go func() {
			defer close(done)
			for i := range n {
				st.Update("desktop", func(s *State) {
					a, _ := s.Layouts.Get("A")
					a.Panes[0].Drawings = append(a.Panes[0].Drawings, Drawing{ID: ptr(fmt.Sprint("desk", i))})
					s.Layouts.Set("A", a)
				})
			}
		}()
		for i := range n {
			var p patch
			json.Unmarshal([]byte(fmt.Sprintf(`{"layouts":{"A":{"name":"a","panes":[{"symbol":"X"}],"drawings":{"S%d":[{"id":"page%d"}]}}},"layoutsFrom":{"A":[{"name":"a","panes":[{"symbol":"X"}]}]}}`, i, i)), &p)
			if err := st.Patch("http", p); err != nil {
				t.Fatal(err)
			}
		}
		<-done
		got := layoutText(t, st, "A")
		for i := range n {
			for _, id := range []string{fmt.Sprintf(`"desk%d"`, i), fmt.Sprintf(`"page%d"`, i)} {
				if !bytes.Contains([]byte(got), []byte(id)) {
					t.Fatalf("round %d: %s is lost: %s", round, id, got)
				}
			}
		}
	}
}

// Today's browser shows a default chart of its own when the server has none, and sends it whole with its
// first edit (web/test/persist.test.mjs has the body). The store takes that from an empty state, from one
// with watchlists only and into a layout without charts. The few fields that the browser used to send are
// refused in all three, as an edit of a chart that isn't there.
func TestTheBrowsersOwnChartIsTaken(t *testing.T) {
	delay(t, time.Hour)
	const whole = `{"panesChanged":{"0":{"symbol":"BINANCE:BTCUSDT","tf":"4h","type":"candles","indicators":[{"uid":"a","id":"ema","params":{"length":21}}]}}}`
	for name, stored := range map[string]string{
		"an empty state":          `{}`,
		"watchlists only":         `{"watchlists":{"Main":["X"]},"activeWatchlist":"Main"}`,
		"a layout without charts": `{"layoutId":"A","layouts":{"A":{"name":"a"}},"settings":{"theme":"dark"}}`,
	} {
		dir := t.TempDir()
		write(t, dir, stored)
		st := open(t, dir)
		by := Sender{Origin: "http", OldCopy: true}
		if strings.Contains(stored, "layouts") {
			by.Layout = "A"
		}
		var few, all patch
		json.Unmarshal([]byte(`{"panesChanged":{"0":{"tf":"4h"}}}`), &few)
		json.Unmarshal([]byte(whole), &all)
		if err := st.PatchBy(by, few); !errors.Is(err, ErrStaleLayout) {
			t.Errorf("%s: a few fields of a chart that isn't there: %v", name, err)
		}
		if err := st.PatchBy(by, all); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		isJSON(t, name+": the charts", st.Get("panes"), `[{"symbol":"BINANCE:BTCUSDT","tf":"4h","type":"candles","indicators":[{"uid":"a","id":"ema","params":{"length":21}}]}]`)
		var next patch
		json.Unmarshal([]byte(`{"panesChanged":{"0":{"type":"line"}}}`), &next)
		if err := st.PatchBy(by, next); err != nil {
			t.Errorf("%s: the next edit: %v", name, err)
		}
	}
}
