package remote

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// The user erases a drawing and sets 4h. That PATCH arrives and its answer is lost. They undo both, and
// further saves fail without arriving, however many: the undo isn't forgotten, and when the server is back
// it has the drawing and 1h again.
func TestAnUndoAfterALostAnswerOutlastsFailedSaves(t *testing.T) {
	for _, n := range []int{1, 3, 6} {
		withD := strings.Replace(withLayouts, `"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}]`, `"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h","drawings":[{"id":"mine"}]}]`, 1)
		s, srv, c, _ := page(t, withD)
		edit := func(ds []state.Drawing, tf, name string) {
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				a.Panes[0].Drawings, a.Panes[0].TF, a.Name = ds, &tf, &name
				st.Layouts.Set("A", a)
			})
		}
		edit(nil, "4h", "a")
		c.Advance(400 * ms)
		srv.Lose(1, errors.New("no answer"))
		srv.mu.Lock()
		srv.askErr = errors.New("down")
		srv.mu.Unlock()
		for i := range n {
			edit([]state.Drawing{{ID: ptr("mine")}}, "1h", fmt.Sprint("n", i))
			c.Advance(60 * sec)
			if srv.Waiting() {
				srv.Fail(1, errors.New("down"))
			}
		}
		srv.mu.Lock()
		srv.askErr = nil
		srv.mu.Unlock()
		edit([]state.Drawing{{ID: ptr("mine")}}, "1h", "last")
		settle(srv, c)
		s.Resync()
		settle(srv, c)
		if got := srv.Stored(); !strings.Contains(got, `"tf":"1h","drawings":[{"id":"mine"}]`) {
			t.Errorf("after %d failed saves the server is %s", n, got)
		}
		same(t, "the page", view(s), srv.Stored())
	}
}

// A layout is deleted elsewhere while the page is cut off, and the page's edit of it reaches the server
// first, which drops it. The page says so when the PATCH is answered, however much later it hears of the
// deletion itself.
func TestADroppedEditIsSaidWithThePatchsAnswer(t *testing.T) {
	s, srv, c, said := page(t, withLayouts)
	retitle(s, "A", "mine")
	srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
	c.Advance(400 * ms)
	srv.Let(1)
	want := `The layout "mine" was deleted in another window, so the change to it wasn't saved.`
	if view(s); len(*said) != 1 || (*said)[0] != want {
		t.Errorf("after the answer the page said %q", *said)
	}
	if strings.Contains(view(s), `"A":`) || strings.Contains(srv.Stored(), `"A":`) {
		t.Errorf("the layout is back: the page %s, the server %s", view(s), srv.Stored())
	}
	c.Advance(6 * sec)
	s.Resync()
	settle(srv, c)
	if len(*said) != 1 {
		t.Errorf("said %q", *said)
	}
	same(t, "the page", view(s), srv.Stored())

	// The answer is lost: the page hears of it when it asks what became of the PATCH.
	s, srv, c, said = page(t, withLayouts)
	retitle(s, "A", "mine")
	srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
	c.Advance(400 * ms)
	srv.Lose(1, errors.New("no answer"))
	settle(srv, c)
	if len(*said) != 2 || (*said)[1] != want {
		t.Errorf("after a lost answer the page said %q", *said)
	}
	if got := srv.Patches(); len(got) != 1 {
		t.Errorf("the PATCHes are %q", got)
	}
}

// The page changes one setting of the chart look and adds a symbol to one watchlist while the desktop app
// changes another setting of the look and adds a symbol to another list, whether or not the page has heard
// of that before it saves. All four are there afterwards.
func TestTheLookAndTheWatchlistsOfTwoWriters(t *testing.T) {
	for _, heard := range []bool{false, true} {
		s, srv, c, _ := page(t, `{"layout":"1","panes":[{"symbol":"P"}],"settings":{"theme":"dark","look":{"grid":"both","marginTop":10}},"watchlists":{"Main":["X"],"Other":["O"]}}`)
		s.Update("page", func(st *state.State) {
			l := *st.Settings.Look
			l.Grid = ptr("none")
			st.Settings.Look = &l
			list, _ := st.Watchlists.Get("Main")
			st.Watchlists.Set("Main", append(list, "PAGE"))
		})
		srv.Set(`{"settings":{"theme":"dark","look":{"grid":"both","marginTop":33}},"watchlists":{"Main":["X"],"Other":["O","DESK"]}}`)
		if heard {
			s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"settings", "watchlists"}})
		}
		settle(srv, c)
		s.Resync()
		settle(srv, c)
		want := `{"layout":"1","panes":[{"symbol":"P"}],"settings":{"theme":"dark","look":{"grid":"none","marginTop":33}},"watchlists":{"Main":["X","PAGE"],"Other":["O","DESK"]}}`
		same(t, fmt.Sprintf("heard %v: the server", heard), srv.Stored(), want)
		same(t, fmt.Sprintf("heard %v: the page", heard), view(s), want)
	}
}

// The page draws d, blue. The server takes the PATCH and its answer is lost. The desktop app makes d green
// and gives it a text, or erases it. The page did nothing to d since its PATCH, so the desktop's change
// stays.
func TestADrawingChangedElsewhereAfterALostAnswer(t *testing.T) {
	for _, how := range []string{"recoloured", "erased"} {
		s, srv, clock, _ := page(t, withLayouts)
		s.Update("page", func(st *state.State) {
			a, _ := st.Layouts.Get("A")
			a.Panes[0].Drawings = []state.Drawing{{ID: ptr("d"), Color: ptr("blue")}}
			st.Layouts.Set("A", a)
		})
		clock.Advance(400 * ms)
		srv.Lose(1, errors.New("timeout"))
		d := `[{"id":"d","color":"green","text":"support"}]`
		if how == "erased" {
			d = `[]`
		}
		theirs := strings.Replace(layoutA, `{"symbol":"A1"}`, `{"symbol":"A1","drawings":`+d+`}`, 1)
		srv.Set(`{"layouts":{"A":` + theirs + `}}`)
		s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"A"}}})
		settle(srv, clock)
		got := srv.Stored()
		if how == "erased" && strings.Contains(got, `"id":"d"`) || how != "erased" && (strings.Contains(got, "blue") || !strings.Contains(got, `"text":"support","color":"green"`)) {
			t.Errorf("%s: the server is %s\nthe PATCHes: %q", how, got, srv.Patches())
		}
		same(t, how+": the page", view(s), srv.Stored())
	}
}

// A save's PATCH with drawings is under way when the page leaves, which sends the lists again, whole. The
// desktop app erases a drawing, so the save's PATCH is refused for its revision, and the save reads the
// drawings again. The leaving PATCH has no answer yet, so the page can't say what the server has of its
// lists, took in nothing of what it read, and sent its own list with the new revision: the erased drawing
// was back. The save waits for the leaving PATCH's end, and then merges.
func TestASaveReadsNoDrawingsWhileALeavingPatchHasNoAnswer(t *testing.T) {
	s, srv, c, _ := page(t, `{"layout":"1","drawings":{"S":[{"id":"x"}]}}`)
	draw := func(id string) {
		s.Update("page", func(st *state.State) {
			list, _ := st.Drawings.Get("S")
			st.Drawings.Set("S", append(slices.Clone(list), state.Drawing{ID: ptr(id)}))
		})
	}
	draw("a")
	c.Advance(400 * ms)
	draw("b")
	s.Leave()
	if got := srv.Patches(); len(got) != 2 {
		t.Fatalf("the PATCHes are %q", got)
	}
	srv.Set(`{"drawings":{"S":[]}}`) // the desktop app erases x
	srv.Let(1)                       // the save's PATCH: refused, the drawings changed
	srv.Fail(1, errors.New("gone"))  // the leaving PATCH never arrives
	settle(srv, c)
	if got := srv.Stored(); got != `{"layout":"1","drawings":{"S":[{"id":"a"},{"id":"b"}]}}` {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	same(t, "the page", view(s), srv.Stored())
}

// The page deletes the state's last layout, and an Unnamed one with its charts takes its place
// (layouts.Delete). The PATCH removes the one and makes the other, which the server never had, and the
// desktop's drawing in the deleted layout, which the page hadn't heard of, goes with it.
func TestThePageDeletesTheLastLayout(t *testing.T) {
	one := `{"layoutId":"A","layouts":{"A":` + layoutA + `}}`
	s, srv, c, said := page(t, one)
	s.Update("page", func(st *state.State) { layouts.Delete(st, "A", time.UnixMilli(5000)) })
	settle(srv, c)
	got := srv.Stored()
	if strings.Contains(got, `"A":`) || !strings.Contains(got, `"panes":[{"symbol":"A1"}]`) || strings.Count(got, `"name"`) != 0 && !strings.Contains(got, `"layoutId"`) {
		t.Errorf("the server is %s\nthe PATCHes: %q", got, srv.Patches())
	}
	var st struct {
		LayoutID string                     `json:"layoutId"`
		Layouts  map[string]json.RawMessage `json:"layouts"`
	}
	if err := json.Unmarshal([]byte(got), &st); err != nil || len(st.Layouts) != 1 || st.Layouts[st.LayoutID] == nil {
		t.Errorf("the layouts are %s, open %q (%v)", got, st.LayoutID, err)
	}
	same(t, "the page", view(s), got)
	if len(*said) != 0 || !s.Leave() {
		t.Errorf("said %q, or the page isn't at rest", *said)
	}
}

// A browser sends a plain PATCH again by itself when the connection was reset under it, and the page sees
// only the second answer: refused, the number came before. The server took the first. With no later PATCH
// of the page's, the refusal says nothing about that, so the PATCH stays open and the next save asks. The
// user set 4h and went back to 1h before the answer: the server has 1h in the end.
func TestAPatchThatTheBrowserSentTwiceKeepsAnUndo(t *testing.T) {
	withTF := strings.Replace(withLayouts, `"A":{"name":"a","layout":"s","panes":[{"symbol":"A1"}]`, `"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","tf":"1h"}]`, 1)
	for _, undone := range []bool{false, true} {
		s, srv, c, said := page(t, withTF)
		tf := func(v string) {
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				a.Panes[0].TF = &v
				st.Layouts.Set("A", a)
			})
		}
		tf("4h")
		c.Advance(400 * ms)
		srv.Reach() // the first copy of the request, which the server takes
		want := `"tf":"4h"`
		if undone {
			tf("1h")
			want = `"tf":"1h"`
		}
		srv.Lose(1, fmt.Errorf("HTTP 409: %w", ErrLate)) // the answer to the second copy
		settle(srv, c)
		if got := srv.Stored(); !strings.Contains(got, want) {
			t.Errorf("undone %v: the server is %s; want %s\nthe PATCHes: %q", undone, got, want, srv.Patches())
		}
		if asks := srv.Asks(); asks != 1 {
			t.Errorf("undone %v: the page asked %d times", undone, asks)
		}
		same(t, fmt.Sprintf("undone %v: the page", undone), view(s), srv.Stored())
		if len(*said) != 0 || !s.Leave() {
			t.Errorf("undone %v: said %q, or the page isn't at rest", undone, *said)
		}
	}
}

// The user opens layout A, which sends a PATCH with no more than the time of opening. Another window
// deletes A, and before the answer comes the user gives A a new name. The answer says that the edit of A
// was dropped, and the page takes A out with the new name. That PATCH had nothing worth a word, and what
// the user did since has: the page says so.
func TestAnEditOfADeletedLayoutThatItsPatchOnlyOpenedIsSaid(t *testing.T) {
	s, srv, c, said := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Opened = ptr(float64(99))
		st.Layouts.Set("A", a)
	})
	srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
	c.Advance(400 * ms)
	retitle(s, "A", "mine")
	srv.Let(1)
	settle(srv, c)
	want := `The layout "mine" was deleted in another window, so the change to it wasn't saved.`
	if view(s); len(*said) != 1 || (*said)[0] != want {
		t.Errorf("the page said %q", *said)
	}
	if strings.Contains(view(s), `"A":`) || strings.Contains(srv.Stored(), `"A":`) {
		t.Errorf("the layout is back: the page %s, the server %s", view(s), srv.Stored())
	}

	// Opened and nothing else: dropped without a word, as before.
	s, srv, c, said = page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Opened = ptr(float64(99))
		st.Layouts.Set("A", a)
	})
	srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
	settle(srv, c)
	if view(s); len(*said) != 0 || strings.Contains(view(s), `"A":`) {
		t.Errorf("after only opening it the page said %q and is %s", *said, view(s))
	}
}

// Two PATCHes of the page's are open, both with an edit of a layout that was deleted elsewhere: the save's,
// and the one that leaving sent with a later name. The server drops both edits, and the page says it once.
// A layout of the same id that is deleted later, after the page made it again, is said again.
func TestTwoDroppedEditsOfOneDeletedLayoutAreSaidOnce(t *testing.T) {
	s, srv, c, said := page(t, withLayouts)
	srv.Set(`{"layoutId":"B","layouts":{"A":null}}`)
	retitle(s, "A", "one")
	c.Advance(400 * ms)
	retitle(s, "A", "two")
	s.Leave()
	if got := srv.Patches(); len(got) != 2 {
		t.Fatalf("the PATCHes are %q", got)
	}
	srv.Let(2)
	settle(srv, c)
	want := `The layout "one" was deleted in another window, so the change to it wasn't saved.`
	if view(s); len(*said) != 1 || (*said)[0] != want {
		t.Errorf("the page said %q", *said)
	}
	if strings.Contains(view(s), `"A":`) {
		t.Errorf("the page still has the layout: %s", view(s))
	}

	srv.Set(`{"layouts":{"A":` + layoutA + `}}`)
	s.RemoteChange(state.Change{Origin: "desktop", Keys: []string{"layouts"}, IDs: map[string][]string{"layouts": {"A"}}})
	settle(srv, c)
	srv.Set(`{"layouts":{"A":null}}`)
	retitle(s, "A", "three")
	settle(srv, c)
	if view(s); len(*said) != 2 || !strings.Contains((*said)[1], `"three"`) {
		t.Errorf("after the layout came back and went again the page said %q", *said)
	}
}

// The server has seen a higher number from this page than the page has given out. Its refusal says which,
// and the page goes on from there: it doesn't climb one number with every try.
func TestAPageBehindTheServersNumberCatchesUpAtOnce(t *testing.T) {
	s, srv, c, said := page(t, base)
	srv.mu.Lock()
	srv.taken[""] = &Taken{From: 1, Top: 12}
	srv.mu.Unlock()
	set(s, `{"layout":"2v"}`)
	settle(srv, c)
	if got := srv.Stored(); !strings.Contains(got, `"layout":"2v"`) {
		t.Errorf("the server is %s", got)
	}
	srv.mu.Lock()
	var ns []uint64
	for _, r := range srv.patches {
		ns = append(ns, r.n)
	}
	top := srv.taken[""].Top
	srv.mu.Unlock()
	if !slices.Equal(ns, []uint64{1, 14}) || srv.Asks() != 1 || top != 14 {
		t.Errorf("the PATCHes had the numbers %d and the page asked %d times, up to number %d", ns, srv.Asks(), top)
	}
	if len(*said) != 0 || !s.Leave() {
		t.Errorf("said %q, or the page isn't at rest", *said)
	}
}
