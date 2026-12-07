package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/state"
)

// measuredTypes is the menu as tradingview.com has it (measurements file, section 5), without the types
// TradeCraft doesn't have: a name a row, "" a line between groups.
var measuredTypes = []string{
	"Bars", "Candles", "Hollow candles", "",
	"Line", "Line with markers", "Step line", "",
	"Area", "Baseline", "",
	"Columns", "",
	"Heikin Ashi", "Renko", "Line break", "Kagi", "Point & figure", "Range",
}

// stateType is the type id of the state's first pane, or "".
func (ts *testShell) stateType() string {
	id := ""
	ts.store.View(func(st *state.State) {
		if len(st.Panes) > 0 && st.Panes[0].Type != nil {
			id = *st.Panes[0].Type
		}
	})
	return id
}

// centre is the middle of r.
func centre(r image.Rectangle) (float32, float32) {
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

func TestChartTypeMenuListsAll15(t *testing.T) {
	ts := headerShell(t, "")
	press(t, ts.w, "Candles")
	m := &ts.typeMenu
	if !m.menu.IsOpen(&ts.host) {
		t.Fatal("a click on the chart-type button didn't open its menu")
	}
	if len(m.menu.Items) != len(measuredTypes) {
		t.Fatalf("the menu has %d items, want %d", len(m.menu.Items), len(measuredTypes))
	}
	seen := map[chart.Type]bool{}
	icon := map[*icons.Icon]bool{}
	lastY := 0
	for i, want := range measuredTypes {
		it := m.menu.Items[i]
		if it.Label != want {
			t.Errorf("item %d is %q, want %q", i, it.Label, want)
		}
		if want == "" {
			if it.Icon != nil || m.types[i] != noType {
				t.Errorf("item %d is a line with an icon or a type", i)
			}
			continue
		}
		typ := m.types[i]
		if typeName(typ) != want {
			t.Errorf("item %d picks %s", i, typ.Name())
		}
		if it.Icon == nil || it.Icon != typeIcon(typ) {
			t.Errorf("%s has the icon %p, want its own %p", want, it.Icon, typeIcon(typ))
		}
		if it.Picked != (typ == chart.Candles) {
			t.Errorf("%s: picked is %v", want, it.Picked)
		}
		seen[typ], icon[it.Icon] = true, true
		// The row is on screen, under the one before it.
		if want == "Candles" {
			// The button has that name too, so the row is found by its text: the second row, 42 dp
			// from the card's left edge, in the middle of its 40 dp.
			card := m.menu.Rect()
			label, ok := ts.w.Find(want)
			row := image.Rect(card.Min.X+6, card.Min.Y+6+40, card.Max.X-6, card.Min.Y+6+80)
			if mid := label.Min.Y + label.Max.Y - row.Min.Y - row.Max.Y; !ok || label.Min.X != card.Min.X+42 || mid < -1 || mid > 1 {
				t.Errorf("Candles: its name is at %v (found %v), its row at %v", label, ok, row)
			}
			lastY = row.Min.Y
			continue
		}
		r, ok := ts.w.FindButton(want)
		if !ok || r.Dy() != 40 || r.Min.Y <= lastY {
			t.Errorf("%s: its row is at %v (found %v), after y %d", want, r, ok, lastY)
		}
		lastY = r.Min.Y
	}
	if len(seen) != len(chart.Types) || len(icon) != len(chart.Types) {
		t.Errorf("the menu has %d types with %d different icons, want %d", len(seen), len(icon), len(chart.Types))
	}
}

func TestPickingAType(t *testing.T) {
	ts := headerShell(t, "")
	name := "Candles"
	for _, typ := range chart.Types {
		press(t, ts.w, name) // the button is called what the chart is
		name = typeName(typ)
		row := -1
		for i, it := range ts.typeMenu.menu.Items {
			if it.Label == name {
				row = i
			}
		}
		if row < 0 {
			t.Fatalf("no row %q", name)
		}
		// Not through FindButton: the button may have the row's name.
		card := ts.typeMenu.menu.Rect()
		y := card.Min.Y + 6 + 20
		for _, it := range ts.typeMenu.menu.Items[:row] {
			if it.Label == "" {
				y += 13
			} else {
				y += 40
			}
		}
		ts.w.Click(float32(card.Min.X+60), float32(y))
		ts.w.Frame()
		if ts.typeMenu.menu.IsOpen(&ts.host) {
			t.Fatalf("%s: the menu is still open after the pick", name)
		}
		// The type on screen picked again writes nothing: the state has no pane yet when candles, the
		// default, are picked first.
		wantID := typ.ID()
		if typ == chart.Candles {
			wantID = ""
		}
		if ts.chart.Type() != typ || ts.stateType() != wantID {
			t.Errorf("%s: the chart shows %s and the state has %q", name, ts.chart.Type().Name(), ts.stateType())
		}
		if ts.header.kind.Tip.Name != name || ts.typeMenu.shownIcon != typeIcon(typ) {
			t.Errorf("%s: the button's tooltip is %q and its icon %p, want %p", name, ts.header.kind.Tip.Name, ts.typeMenu.shownIcon, typeIcon(typ))
		}
		if _, ok := ts.w.FindButton(name); !ok {
			t.Errorf("%s: no button of that name", name)
		}
		if st := ts.chart.Status(); st != chart.Ready {
			t.Errorf("%s: the chart's status is %v", name, st)
		}
	}
}

// The keys are the kit's menu's: Esc closes, Down and Enter pick.
func TestChartTypeMenuKeys(t *testing.T) {
	t.Run("Esc closes", func(t *testing.T) {
		ts := headerShell(t, `{"panes":[{"type":"line"}]}`)
		press(t, ts.w, "Line")
		ts.w.Press(key.NameEscape, 0)
		ts.w.Frame()
		if ts.typeMenu.menu.IsOpen(&ts.host) || ts.chart.Type() != chart.Line {
			t.Errorf("after Esc the menu is open: %v, and the chart shows %s", ts.typeMenu.menu.IsOpen(&ts.host), ts.chart.Type().Name())
		}
	})
	t.Run("Down then Enter picks a row", func(t *testing.T) {
		ts := headerShell(t, `{"panes":[{"type":"line"}]}`)
		press(t, ts.w, "Line")
		ts.w.Press(key.NameDownArrow, 0)
		ts.w.Press(key.NameDownArrow, 0)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		// The first Down lands on Line, the picked row, and the second on the row under it.
		if ts.typeMenu.menu.IsOpen(&ts.host) || ts.chart.Type() != chart.LineMarkers {
			t.Errorf("after Down, Down, Enter the menu is open: %v, and the chart shows %s", ts.typeMenu.menu.IsOpen(&ts.host), ts.chart.Type().Name())
		}
	})
	// On tradingview.com the first Down goes to the row of the type on screen (measurements file, 5.1).
	t.Run("the first Down lands on the type on screen", func(t *testing.T) {
		ts := headerShell(t, `{"panes":[{"type":"line"}]}`)
		press(t, ts.w, "Line")
		ts.w.Press(key.NameDownArrow, 0)
		ts.w.Press(key.NameReturn, 0)
		ts.w.Frame()
		if ts.typeMenu.menu.IsOpen(&ts.host) || ts.chart.Type() != chart.Line || ts.stateType() != "line" {
			t.Errorf("after Down and Enter the chart shows %s and the state has %q", ts.chart.Type().Name(), ts.stateType())
		}
	})
}

// A type's icon is a drawing in the 28 box and is drawn at 28 dp, in the button and in the menu: at a
// smaller size its lines a unit apart would run together.
func TestTypeIconsAreDrawnAt28(t *testing.T) {
	if typeIconSize != 28 {
		t.Errorf("the button draws the icon at %d dp", typeIconSize)
	}
	for _, typ := range chart.Types {
		if box := typeIcon(typ).Box(); box != typeIconSize {
			t.Errorf("%s: its icon is drawn in a box of %v", typ.Name(), box)
		}
	}
	// The menu: a row's name begins after 6 and 4 dp, the icon's box and 4 dp, so the box is 28.
	ts := headerShell(t, "")
	press(t, ts.w, "Candles")
	card := ts.typeMenu.menu.Rect()
	if label, ok := ts.w.Find("Bars"); !ok || label.Min.X-card.Min.X-6-4-4 != typeIconSize {
		t.Errorf("the menu's icons have a box of %d dp", label.Min.X-card.Min.X-6-4-4)
	}
}

// Every type has an icon of its own, and what isn't a type has the candles'.
func TestTypeIcons(t *testing.T) {
	seen := map[*icons.Icon]chart.Type{}
	for _, typ := range chart.Types {
		ic := typeIcon(typ)
		if ic == nil {
			t.Fatalf("%s has no icon", typ.Name())
		}
		if other, dup := seen[ic]; dup {
			t.Errorf("%s and %s share an icon", typ.Name(), other.Name())
		}
		seen[ic] = typ
	}
	if typeIcon(chart.Type(200)) != icons.TypeCandles {
		t.Error("a type that doesn't exist has no icon")
	}
}

func TestTypeFromTheBrowserIsShown(t *testing.T) {
	ts := headerShell(t, "")
	patch(t, ts, "panes", `[{"type":"renko"}]`)
	ts.w.Frame()
	if ts.header.kind.Tip.Name != "Renko" || ts.typeMenu.shownIcon != icons.TypeRenko || ts.chart.Type() != chart.Renko {
		t.Fatalf("after the browser chose Renko the tooltip is %q and the chart shows %s", ts.header.kind.Tip.Name, ts.chart.Type().Name())
	}
	// The tooltip itself, after the delay: in the middle under the button, its box 4 dp under the header.
	// The box isn't found, its text is, which is as far from the box's top as from its bottom.
	r := button(t, ts.w, "Renko")
	ts.w.Move(centre(r))
	ts.w.Advance(600 * time.Millisecond)
	tip, ok := ts.w.Find("Renko")
	if !ok {
		t.Fatal("no tooltip")
	}
	if mid := tip.Min.X + tip.Max.X - r.Min.X - r.Max.X; mid < -2 || mid > 2 {
		t.Errorf("the tooltip's text is at %v, the button at %v", tip, r)
	}
	top := ts.regions.header.Max.Y + 4
	if pad := tip.Min.Y - top; pad < 0 || pad > 8 {
		t.Errorf("the tooltip's text begins at y %d, want its box from %d", tip.Min.Y, top)
	}
	// While the menu is open a change from the browser moves the picked row.
	press(t, ts.w, "Renko")
	patch(t, ts, "panes", `[{"type":"kagi"}]`)
	ts.w.Frame()
	for i, it := range ts.typeMenu.menu.Items {
		if it.Picked != (ts.typeMenu.types[i] == chart.Kagi) {
			t.Errorf("with Kagi on screen %q is picked: %v", it.Label, it.Picked)
		}
	}
	// A type the desktop doesn't know shows candles.
	patch(t, ts, "panes", `[{"type":"footprint"}]`)
	ts.w.Frame()
	if ts.header.kind.Tip.Name != "Candles" {
		t.Errorf("with an unknown type the tooltip is %q", ts.header.kind.Tip.Name)
	}
	// Picking Candles then writes them: the state's type isn't the one on screen. The menu is still open.
	if !ts.typeMenu.menu.IsOpen(&ts.host) {
		t.Fatal("the menu closed when the type changed")
	}
	card := ts.typeMenu.menu.Rect()
	if ts.typeMenu.menu.Items[1].Label != "Candles" {
		t.Fatalf("the second row is %q", ts.typeMenu.menu.Items[1].Label)
	}
	ts.w.Click(float32(card.Min.X+60), float32(card.Min.Y+6+40+20))
	ts.w.Frame()
	if got := ts.stateType(); got != "candles" {
		t.Errorf("after picking Candles over an unknown type the state has %q", got)
	}
}

func TestTheMenuHangsFromItsButton(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		waitForLoad(t, ts.Shell, ts.w, ts.data)
		dp := func(v int) int { return v * scale }
		r := button(t, ts.w, "Candles")
		more := button(t, ts.w, "Chart interval")
		// After the intervals and a separator, as high as the header.
		if r.Min != image.Pt(more.Max.X+dp(9), 0) || r.Size() != image.Pt(dp(38), dp(38)) {
			t.Errorf("at %d× the button is at %v, after the intervals' at %v", scale, r, more)
		}
		ts.w.Click(centre(r))
		card := ts.typeMenu.menu.Rect()
		// Its left edge at the button's, 2 dp under it; 124 dp wider than its longest name.
		if card.Min != image.Pt(r.Min.X, r.Max.Y+dp(2)) {
			t.Errorf("at %d× the menu is at %v, the button at %v", scale, card, r)
		}
		long, _ := ts.w.Find("Line with markers")
		if d := card.Dx() - long.Dx() - dp(124); d < -1 || d > 1 {
			t.Errorf("at %d× the menu is %d px wide and its longest name %d", scale, card.Dx(), long.Dx())
		}
		if want := dp(15*40 + 4*13 + 2*6); card.Dy() != want {
			t.Errorf("at %d× the menu is %d px high, want %d", scale, card.Dy(), want)
		}
		// A row: 6 dp inside the card, its name 42 dp from the card's edge.
		bars := button(t, ts.w, "Bars")
		label, _ := ts.w.Find("Bars")
		if bars.Min != card.Min.Add(image.Pt(dp(6), dp(6))) || bars.Dx() != card.Dx()-dp(12) || label.Min.X != card.Min.X+dp(42) {
			t.Errorf("at %d× the first row is at %v and its name at %v in the card at %v", scale, bars, label, card)
		}
		if !ts.header.kind.Open {
			t.Errorf("at %d× the button isn't drawn as open", scale)
		}
		// A second click on the button closes the menu, and so does Esc.
		ts.w.Click(centre(r))
		ts.w.Frame()
		if ts.typeMenu.menu.IsOpen(&ts.host) {
			t.Errorf("at %d× a second click left the menu open", scale)
		}
	}
}
