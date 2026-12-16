package shell

import (
	"encoding/json"
	"image"
	"slices"
	"testing"

	"gioui.org/io/key"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
)

// A window of one chart has one slot, and it is the one the shell works on.
func TestOneSlotByDefault(t *testing.T) {
	s, w, f := newTestShell(t, "")
	waitForLoad(t, s, w, f)
	if len(s.slots) != 1 || s.active != 0 {
		t.Fatalf("%d slots, active %d", len(s.slots), s.active)
	}
	if s.slot != s.slots[0] || s.slots[0].id == 0 {
		t.Errorf("the shell works on slot %p of id %d, the first is %p", s.slot, s.slots[0].id, s.slots[0])
	}
	if s.Chart() != s.slots[0].chart || s.ChartRect() != s.slots[0].rect {
		t.Errorf("Chart and ChartRect aren't the slot's: %v, %v", s.ChartRect(), s.slots[0].rect)
	}
}

// cur is the active slot; within works on another and comes back.
func TestCurIsTheActiveSlot(t *testing.T) {
	s, w, f := newTestShell(t, "")
	waitForLoad(t, s, w, f)
	other := s.newSlot()
	t.Cleanup(func() { s.closeSlot(other) })
	s.slots = append(s.slots, other)
	t.Cleanup(func() { s.slots = s.slots[:1] })
	if s.cur() != s.slots[0] {
		t.Fatal("cur isn't the first slot")
	}
	ran := false
	s.within(other, func() {
		ran = s.slot == other && s.chart == other.chart && s.cur() == s.slots[0]
	})
	if !ran || s.slot != s.slots[0] {
		t.Errorf("within didn't work on the other slot, or didn't come back: %v", ran)
	}
	if other.id == s.slots[0].id {
		t.Error("two slots with one id")
	}
}

// testItem is a header button for the tests: a box of w px, or narrow px without its label.
func testItem(id string, g headerGroup, order, w, narrow int, sep bool) headerItem {
	return headerItem{ID: id, Group: g, Order: order, Separated: sep,
		Width: func(gtx layout.Context, n bool) int {
			if n {
				return narrow
			}
			return w
		},
		Layout: func(layout.Context, image.Rectangle, bool) {},
	}
}

// Registered buttons go in their groups: after the symbol, after the Indicators button, and at the right
// before a separator and the Settings button, as section 2 has Compare, Alert and Replay, and Layout setup.
func TestHeaderItemsInTheirGroups(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	// The real Replay and Compare buttons go, so that the test's stand in their place.
	ts.header.items = slices.DeleteFunc(ts.header.items, func(it *headerItem) bool { return it.ID == "replay" || it.ID == "compare" || it.ID == "indtemplates" })
	ts.addHeaderItem(testItem("replay", afterIndicators, 2, 90, 38, false))
	ts.addHeaderItem(testItem("right", rightGroup, 100, 38, 38, false)) // after Layout setup
	ts.addHeaderItem(testItem("compare", afterSymbol, 0, 38, 38, false))
	ts.addHeaderItem(testItem("alert", afterIndicators, 1, 78, 38, true))
	ts.w.Frame()
	compare, alert, replay, layout := ts.headerItemRect("compare"), ts.headerItemRect("alert"), ts.headerItemRect("replay"), ts.headerItemRect("right")
	// Compare at 188, right after the symbol's pill and its margin (section 2's row 2).
	if compare != image.Rect(188, 0, 226, 38) {
		t.Errorf("compare at %v, want 188, 0, 226, 38", compare)
	}
	inds := button(t, ts.w, indsLabel)
	if alert.Min.X != inds.Max.X+separatorWidth || alert.Dx() != 78 {
		t.Errorf("alert at %v, want a separator after the Indicators button at %v", alert, inds)
	}
	if replay.Min.X != alert.Max.X || replay.Dx() != 90 {
		t.Errorf("replay at %v, want right after alert at %v", replay, alert)
	}
	undo := button(t, ts.w, "Undo")
	if undo.Min.X != replay.Max.X+separatorWidth {
		t.Errorf("Undo at %v, want a separator after replay at %v", undo, replay)
	}
	settings := button(t, ts.w, settingsName)
	if layout.Max.X != settings.Min.X-separatorWidth || layout.Dx() != 38 {
		t.Errorf("the right group's last at %v, want a separator before Settings at %v", layout, settings)
	}
	if setup := ts.headerItemRect("layouts"); setup.Max.X != layout.Min.X {
		t.Errorf("Manage layouts at %v, want it before the test's button at %v", setup, layout)
	}
}

// A header narrower than its content draws the registered buttons without their labels before it scrolls
// (measurements 2.2).
func TestANarrowHeaderDropsLabelsFirst(t *testing.T) {
	var narrowed []bool
	item := testItem("replay", afterIndicators, 0, 90, 38, false)
	item.Layout = func(_ layout.Context, _ image.Rectangle, narrow bool) { narrowed = append(narrowed, narrow) }
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.addHeaderItem(item)
	ts.w.Frame()
	if len(narrowed) == 0 || narrowed[len(narrowed)-1] {
		t.Fatalf("at 1280 the button was drawn narrow: %v", narrowed)
	}
	if r := ts.headerItemRect("replay"); r.Dx() != 90 {
		t.Errorf("at 1280 the button is %v", r)
	}
	// 700 is too narrow for the header with the label and wide enough without it: no scrolling.
	ts.w.Resize(image.Pt(700, 800))
	ts.w.Frame()
	if !narrowed[len(narrowed)-1] || ts.headerItemRect("replay").Dx() != 38 {
		t.Errorf("at 700 the button is %v, narrow %v", ts.headerItemRect("replay"), narrowed[len(narrowed)-1])
	}
}

// An added key does what it was added for, also on Ctrl elsewhere for ⌘.
func TestAnAddedBindingFires(t *testing.T) {
	s, w, f := newTestShell(t, "")
	waitForLoad(t, s, w, f)
	n := 0
	on := true
	// ⌥F8: ⌥↵ is the watchlist's, which flags a row (wlflags.go).
	s.addBinding(binding{Name: key.NameF8, Mods: key.ModAlt, Web: true, When: func() bool { return on }, Do: func() { n++ }})
	w.Frame()
	w.Press(key.NameF8, key.ModAlt)
	if n != 1 {
		t.Fatalf("⌥F8 fired %d times", n)
	}
	on = false
	s.keyFiltersChanged()
	w.Frame()
	w.Press(key.NameF8, key.ModAlt)
	if n != 1 {
		t.Errorf("a key whose When is false fired")
	}
}

// An added key isn't read while a field has the keyboard: the field types it.
func TestAnAddedBindingNotInAField(t *testing.T) {
	s, w, f := newTestShell(t, "")
	waitForLoad(t, s, w, f)
	n := 0
	s.addBinding(binding{Name: "Q", Web: true, Do: func() { n++ }})
	w.Frame()
	s.header.onSymbol() // symbol search, whose field has the keyboard
	w.Frame()
	w.Type("Q")
	w.Press("Q", 0)
	w.Frame()
	if n != 0 {
		t.Errorf("the added key fired %d times while a field had the keyboard", n)
	}
	if !s.host.Any() {
		t.Error("symbol search isn't open")
	}
}

// The charts' preferences are read and written with unknown keys kept.
func TestChartsPrefsRoundTrip(t *testing.T) {
	in := `{"charts":{"replaySpeed":3,"loadSort":"name","compareLabels":true,"later":{"x":1}},"sideW":300}`
	var p Prefs
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	c := p.Charts
	if c.ReplaySpeed != 3 || c.LoadSort != "name" || !c.CompareLabels || string(c.Extra["later"]) != `{"x":1}` {
		t.Fatalf("read %+v", c)
	}
	out, _ := json.Marshal(p)
	if !sameJSON(t, out, in) {
		t.Errorf("wrote %s, want %s", out, in)
	}
	p.Charts = ChartsPrefs{}
	if out, _ = json.Marshal(p); !sameJSON(t, out, `{"sideW":300}`) {
		t.Errorf("empty charts wrote %s", out)
	}
	_ = kit.Info
}
