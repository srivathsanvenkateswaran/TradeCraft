package remote

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// refusal is a Transport's error for a PATCH that the server answered with this status, which isn't one of
// the two 409s that have errors of their own.
func refusal(status int) error { return fmt.Errorf("HTTP %d: %w", status, ErrRefused) }

// trendlines is n drawings as the elements of a list.
func trendlines(n int) string {
	var b strings.Builder
	for i := range n {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":"%08d","type":"trendline","points":[{"time":1700000000000,"price":64123.25},{"time":1700003600000,"price":64999.75}],"color":"#2962ff"}`, i)
	}
	return b.String()
}

// A page that is being closed can promise a PATCH of up to 60 KB. A layout goes with the copy it is an
// edit of, and that copy must not cost what the layout does: a layout of 250 drawings is 36 KB, one of 400
// is 57 KB, and both went in one keepalive request before layouts were merged.
func TestLeavingWithALargeLayout(t *testing.T) {
	for _, n := range []int{250, 400} {
		layout := `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"drawings":{"A1":[` + trendlines(n) + `]}}`
		for _, edit := range []string{"a new name", "another interval", "one more drawing"} {
			s, srv, _, _ := page(t, `{"layoutId":"A","layouts":{"A":`+layout+`}}`)
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				switch edit {
				case "a new name":
					a.Name = ptr("b")
				case "another interval":
					a.Panes[0].TF = ptr("4h")
				default:
					list, _ := a.Drawings.Get("A1")
					by := a.Drawings.Clone(func(l []state.Drawing) []state.Drawing { return l })
					by.Set("A1", append(list[:len(list):len(list)], state.Drawing{ID: ptr("new"), Type: ptr("hline")}))
					a.Drawings = by
				}
				st.Layouts.Set("A", a)
			})
			safe := s.Leave()
			body := srv.Patches()[0]
			if !safe || len(body) > len(layout)+600 {
				t.Errorf("%d drawings, %s: the layout has %d bytes and the PATCH %d; Leave is %v", n, edit, len(layout), len(body), safe)
			}
			srv.Let(1)
			same(t, "the server", srv.Stored(), view(s))
		}
	}
}

// A long run of saves that fail, on a large layout that its user goes on editing. Every PATCH that may have
// arrived leaves a copy that the layout may be an edit of. The PATCH doesn't grow with them: a few are
// kept, and each costs what differs in it. And a PATCH that the server refused has not arrived, and leaves
// none.
func TestFailedSavesDontGrowThePatch(t *testing.T) {
	layout := `{"name":"a","layout":"s","panes":[{"symbol":"A1"}],"active":0,"drawings":{"A1":[` + trendlines(400) + `]}}`
	for _, how := range []string{"no answer", "500", "413"} {
		s, srv, c, _ := page(t, `{"layoutId":"A","layouts":{"A":`+layout+`}}`)
		for i := range 40 {
			s.Update("page", func(st *state.State) {
				a, _ := st.Layouts.Get("A")
				a.Name = ptr(fmt.Sprint("name ", i))
				list, _ := a.Drawings.Get("A1")
				by := a.Drawings.Clone(func(l []state.Drawing) []state.Drawing { return l })
				by.Set("A1", append(list[:len(list):len(list)], state.Drawing{ID: ptr(fmt.Sprint("new", i)), Type: ptr("hline")}))
				a.Drawings = by
				st.Layouts.Set("A", a)
			})
			c.Advance(60 * sec)
			if !srv.Waiting() {
				t.Fatalf("%s: no PATCH after edit %d", how, i)
			}
			switch how {
			case "no answer":
				srv.Lose(1, errors.New("no answer"))
			case "500":
				srv.Fail(1, errors.New("HTTP 500: the disk is full"))
			default:
				srv.Fail(1, refusal(413))
			}
		}
		bodies := srv.Patches()
		last := bodies[len(bodies)-1]
		// The layout's list once, and a few hundred bytes for each copy.
		if limit := len(layout) + 6000; len(last) > limit {
			t.Errorf("%s: the PATCH after %d failures has %d bytes, more than %d; the first had %d", how, len(bodies), len(last), limit, len(bodies[0]))
		}
		if how == "413" && strings.Count(last, `"same"`) != 1 {
			t.Errorf("a refused PATCH left a copy: %.300s", last[strings.Index(last, `"layoutsFrom"`):])
		}
		settle(srv, c)
		same(t, how+": the server", srv.Stored(), view(s))
		if got := srv.Stored(); !strings.Contains(got, `"name 39"`) || !strings.Contains(got, `"new0"`) || !strings.Contains(got, `"new39"`) {
			t.Errorf("%s: the server has lost an edit: %.200s", how, got)
		}
	}
}

// What the oldest copy is for, when not all are kept: an edit that never arrived is still sent, however
// many PATCHes failed after it. And what was changed elsewhere meanwhile stays.
func TestTheOldestCopyIsKept(t *testing.T) {
	s, srv, c, _ := page(t, withLayouts)
	s.Update("page", func(st *state.State) {
		a, _ := st.Layouts.Get("A")
		a.Panes[0].TF = ptr("4h")
		st.Layouts.Set("A", a)
	})
	c.Advance(400 * ms)
	srv.Fail(1, errors.New("no server"))
	for i := range 10 {
		retitle(s, "A", fmt.Sprint("n", i))
		c.Advance(60 * sec)
		srv.Fail(1, errors.New("no server"))
	}
	srv.Set(`{"layouts":{"A":{"name":"a","layout":"s","panes":[{"symbol":"A1","log":true}],"active":0}}}`)
	settle(srv, c)
	s.Resync()
	same(t, "the server", srv.Stored(), view(s))
	if got := srv.Stored(); !strings.Contains(got, `"A":{"name":"n9","layout":"s","panes":[{"symbol":"A1","tf":"4h","log":true}],"active":0}`) {
		t.Errorf("the server has %s", got)
	}
}
