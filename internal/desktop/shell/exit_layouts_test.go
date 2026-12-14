package shell

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/state"
)

// shownNow is what a window shows of its layout: its name, whether it is unsaved, and each chart's symbol and
// interval.
type shownNow struct {
	name    string
	unsaved bool
	charts  []string
}

func shownBy(ts *testShell) shownNow {
	o := ts.shownLayout()
	s := shownNow{name: o.Name, unsaved: ts.unsaved()}
	for _, sl := range ts.slots {
		s.charts = append(s.charts, sl.shown.Symbol+" "+sl.shown.TF)
	}
	return s
}

// The exit checks of the named layouts: after each action, with autosave on and off, a new window on the same
// store shows what the first one shows, and the mirror that today's browser version reads is the open
// layout's charts.
func TestExitLayouts(t *testing.T) {
	for _, autosave := range []bool{true, false} {
		settings := `"settings":{"autosave":false},`
		if autosave {
			settings = ""
		}
		ts, _ := bookShell(t, `{`+settings+`"panes":[{"symbol":"A:ONE","tf":"1h"}]}`)
		check := func(step string) {
			t.Helper()
			waitForAll(t, ts)
			want := shownBy(ts)
			again := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.LayoutID = ts.layoutID })
			defer again.Close()
			waitForAll(t, again)
			if got := shownBy(again); got.name != want.name || got.unsaved != want.unsaved || !slices.Equal(got.charts, want.charts) {
				t.Errorf("autosave %v, %s: a new window shows %+v, the window %+v", autosave, step, got, want)
			}
			// The browser's keys: the open layout's working copy.
			ts.store.View(func(st *state.State) {
				if !st.HasLayouts() {
					return
				}
				o := layouts.OpenOf(st, "")
				a, _ := json.Marshal(o.Panes)
				b, _ := json.Marshal(st.Panes)
				if string(a) != string(b) {
					t.Errorf("autosave %v, %s: the mirror has %s, the open layout %s", autosave, step, b, a)
				}
			})
		}
		ts.saveLayoutAs("Daily")
		check("save as")
		ts.setTf("4h")
		check("a change")
		ts.renameLayout("Daily 2")
		check("rename")
		ts.copyLayout()
		check("make a copy")
		ts.newLayout("Fresh")
		check("create new")
		// Load Daily 2 from the dialog, answering the question when there is one.
		ts.openLoadDialog()
		ts.w.Frame()
		r, ok := ts.w.Find("Daily 2")
		if !ok {
			t.Fatalf("autosave %v: no Daily 2 in %q", autosave, ts.loadNames())
		}
		ts.w.Click(centre(r))
		ts.w.Frame()
		if ts.book.question.dialog.IsOpen(&ts.host) {
			ts.answer(t, "Save")
		}
		check("load")
		if o := ts.shownLayout(); o.Name != "Daily 2" {
			t.Fatalf("autosave %v: loaded %q", autosave, o.Name)
		}
		ts.deleteLayout(ts.layoutID)
		check("delete")
	}
}
