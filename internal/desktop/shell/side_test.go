package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// railName and hiderName are what the rail's button and the tab on the panel's edge are called.
const (
	railName  = "Watchlist"
	hiderName = "Hide Tab"
)

// sidePrefs is what the preferences have of the side panel: its width, and whether it is open, or nil.
func (ts *testShell) sidePrefs() (width int, open *bool) {
	ts.prefs.view(func(p *Prefs) {
		width = p.SideW
		if p.SideOpen != nil {
			v := *p.SideOpen
			open = &v
		}
	})
	return width, open
}

// stripX is the middle of the strip that resizes the panel, in px: it reaches from 3 dp left of the
// panel to 2 dp into it. A closed panel's is where the edge of a panel without a width would be.
func (ts *testShell) stripX(scale float32) float32 {
	edge := float32(ts.regions.rail.Min.X) - scale
	if !ts.regions.side.Empty() {
		edge = float32(ts.regions.side.Min.X)
	}
	return edge - scale/2
}

// dragStrip presses the strip, moves it by dp in steps, and releases it unless hold is set.
func (ts *testShell) dragStrip(scale, dp float32, steps int, hold bool) {
	y := 400 * scale
	from := ts.stripX(scale)
	to := from + dp*scale
	ts.w.Move(from, y)
	ts.w.Send(mouseAt(pointer.Press, from, y, pointer.ButtonPrimary))
	for i := 1; i <= steps; i++ {
		ts.w.Send(mouseAt(pointer.Move, from+(to-from)*float32(i)/float32(steps), y, pointer.ButtonPrimary))
	}
	if !hold {
		ts.w.Send(mouseAt(pointer.Release, to, y, 0))
	}
}

func mouseAt(kind pointer.Kind, x, y float32, buttons pointer.Buttons) pointer.Event {
	return pointer.Event{Kind: kind, Source: pointer.Mouse, Buttons: buttons, Position: f32.Pt(x, y)}
}

// widths is the widths of the middle row's parts, left to right, in px.
func (r regions) widths() [5]int {
	return [5]int{r.chart.Dx(), r.sideGap.Dx(), r.side.Dx(), r.sideLine.Dx(), r.rail.Dx()}
}

// The middle row of a 1280 dp window is tradingview.com's: the drawing column of 52 and its gap of 4, the
// chart, a gap of 4, the panel of 300, a line of 1 and the rail of 45, under the header and its gap.
func TestSidePanelLayout(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), float32(scale))
		r := ts.regions
		want := [5]int{874 * scale, 4 * scale, 300 * scale, 1 * scale, 45 * scale}
		if got := r.widths(); got != want {
			t.Errorf("at %d×: chart, gap, panel, line and rail are %v wide, want %v", scale, got, want)
		}
		sum := r.tools.Dx() + r.toolsGap.Dx()
		for _, w := range r.widths() {
			sum += w
		}
		if sum != 1280*scale {
			t.Errorf("at %d×: the parts are %d wide together", scale, sum)
		}
		for name, got := range map[string]image.Rectangle{"gap": r.sideGap, "panel": r.side, "line": r.sideLine, "rail": r.rail} {
			if got.Min.Y != 42*scale || got.Max.Y != 800*scale {
				t.Errorf("at %d×: the %s is at %v, want from under the header's gap to the window's bottom", scale, name, got)
			}
		}
		// The chart ends where the bottom bar starts, which is as wide as the chart.
		if r.chart.Min.Y != 42*scale || r.chart.Max.Y != 761*scale || r.bottom != image.Rect(r.chart.Min.X, 761*scale, r.chart.Max.X, 800*scale) {
			t.Errorf("at %d×: the chart is at %v and the bottom bar at %v", scale, r.chart, r.bottom)
		}
		if r.tools.Min.X != 0 || r.toolsGap.Min.X != r.tools.Max.X || r.chart.Min.X != r.toolsGap.Max.X || r.sideGap.Min.X != r.chart.Max.X || r.side.Min.X != r.sideGap.Max.X ||
			r.sideLine.Min.X != r.side.Max.X || r.rail.Min.X != r.sideLine.Max.X || r.rail.Max.X != 1280*scale {
			t.Errorf("at %d×: the parts don't follow each other: %v", scale, r)
		}
		// The rail's button is 44 dp, 2 dp under the rail's top. At 1× the rail's odd pixel is right of it.
		if b, want := button(t, ts.w, railName), image.Rect(1235, 44, 1279, 88); scale == 1 && b != want {
			t.Errorf("the rail's button is at %v, want %v", b, want)
		}
		if b, want := button(t, ts.w, railName), image.Rect(2471, 88, 2559, 176); scale == 2 && b != want {
			t.Errorf("at 2× the rail's button is at %v, want %v", b, want)
		}
		// The tab that hides the panel is 9 × 27 dp, 3 dp out into the gap, 58 dp over the window's bottom.
		want9 := image.Rectangle{Min: image.Pt(931, 715).Mul(scale), Max: image.Pt(940, 742).Mul(scale)}
		if h := button(t, ts.w, hiderName); h != want9 {
			t.Errorf("at %d×: the hiding tab is at %v, want %v", scale, h, want9)
		}
	}
}

// The chart's top corners are round with the gaps beside them, and the panel's top left one.
func TestCornersBesideTheSidePanel(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if left, right := roundedCorners(ts.regions.chart, 1280); !left || !right {
		t.Errorf("the chart's corners are round left %v, right %v", left, right)
	}
}

// A click on the rail's button closes the panel: the chart takes its room up to the gap before the rail,
// and the preferences say so. Another click opens it as wide as it was.
func TestRailButtonTogglesThePanel(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if w, open := ts.sidePrefs(); w != 0 || open != nil {
		t.Fatalf("before anything is clicked the preferences have the width %d and open %v", w, open)
	}
	press(t, ts.w, railName)
	if got, want := ts.regions.widths(), [5]int{1175, 4, 0, 0, 45}; got != want {
		t.Errorf("closed: chart, gap, panel, line and rail are %v wide, want %v", got, want)
	}
	if _, open := ts.sidePrefs(); open == nil || *open {
		t.Errorf("closed: the preferences' sideOpen is %v", open)
	}
	if _, ok := ts.w.FindButton(hiderName); ok {
		t.Error("the hiding tab shows with the panel closed")
	}
	press(t, ts.w, railName)
	if got, want := ts.regions.widths(), [5]int{874, 4, 300, 1, 45}; got != want {
		t.Errorf("open again: %v, want %v", got, want)
	}
	if w, open := ts.sidePrefs(); open == nil || !*open || w != 0 {
		t.Errorf("open again: the preferences' sideOpen is %v and the width %d", open, w)
	}
	// What is saved has the key, and a new window starts as the last one ended.
	press(t, ts.w, railName)
	ts.Close()
	b, _ := ts.mem.saved()
	if !sameJSON(t, b, `{"sideOpen":false}`) {
		t.Errorf("saved %s", b)
	}
	ts = openTestShell(t, "", ts.mem, image.Pt(1280, 800), 1)
	if !ts.regions.side.Empty() || ts.regions.chart.Dx() != 1175 {
		t.Errorf("a new window on sideOpen false has the panel at %v and the chart %d wide", ts.regions.side, ts.regions.chart.Dx())
	}
}

// The tab on the panel's edge closes it too.
func TestTheHidingTabClosesThePanel(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	press(t, ts.w, hiderName)
	if _, open := ts.sidePrefs(); !ts.regions.side.Empty() || open == nil || *open {
		t.Errorf("after a click on the tab the panel is at %v and sideOpen %v", ts.regions.side, open)
	}
}

// Dragging the strip 40 dp left makes the panel 40 dp wider and the chart as much narrower. The width
// reaches the preferences when the button comes up, and a new window has it.
func TestWidthIsRemembered(t *testing.T) {
	for _, scale := range []int{1, 2} {
		s := float32(scale)
		ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800).Mul(scale), s)
		if c := func() pointer.Cursor { ts.w.Move(ts.stripX(s), 400*s); return ts.w.Cursor() }(); c != pointer.CursorEastWestResize {
			t.Errorf("at %d×: over the strip the cursor is %v", scale, c)
		}
		ts.dragStrip(s, -40, 4, true)
		if got, want := ts.regions.widths(), [5]int{834 * scale, 4 * scale, 340 * scale, 1 * scale, 45 * scale}; got != want {
			t.Errorf("at %d×, dragged 40 dp: %v, want %v", scale, got, want)
		}
		if w, _ := ts.sidePrefs(); w != 0 {
			t.Errorf("at %d×: the preferences have the width %d before the button is up", scale, w)
		}
		ts.w.Send(mouseAt(pointer.Release, ts.stripX(s), 400*s, 0))
		if w, open := ts.sidePrefs(); w != 340 || open != nil {
			t.Errorf("at %d×: after the release the preferences have the width %d and sideOpen %v, want 340 and none", scale, w, open)
		}
		ts.Close()
		b, _ := ts.mem.saved()
		if !sameJSON(t, b, `{"sideW":340}`) {
			t.Errorf("at %d×: saved %s", scale, b)
		}
		ts = openTestShell(t, "", ts.mem, image.Pt(1280, 800).Mul(scale), s)
		if got := ts.regions.side.Dx(); got != 340*scale {
			t.Errorf("at %d×: a new window's panel is %d px wide", scale, got)
		}
	}
}

// The panel is 200 dp at least and leaves the chart 296 beside the drawing column: the limits of
// tradingview.com's (6.3: 878 at 1280). What was asked
// for past the greatest is remembered, as there, and shows when the window has the room.
func TestSidePanelLimits(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.dragStrip(1, -800, 5, false)
	if got, want := ts.regions.widths(), [5]int{296, 4, 878, 1, 45}; got != want {
		t.Errorf("dragged far left: %v, want %v", got, want)
	}
	if w, _ := ts.sidePrefs(); w != 1100 {
		t.Errorf("dragged far left, the preferences have the width %d, want the 1100 asked for", w)
	}
	ts.w.Resize(image.Pt(1920, 800))
	if got := ts.regions.side.Dx(); got != 1100 {
		t.Errorf("in a 1920 window the panel is %d wide, want 1100", got)
	}
	ts.w.Resize(image.Pt(1280, 800))
	// Towards the rail it stops at 200.
	ts.dragStrip(1, 800, 5, true)
	if got := ts.regions.side.Dx(); got != 200 {
		t.Errorf("held 134 dp into the least width, the panel is %d wide, want 200", got)
	}
	ts.w.Send(mouseAt(pointer.Release, 0, 0, 0))
	if w, open := ts.sidePrefs(); w != 200 || open != nil {
		t.Errorf("released there, the preferences have the width %d and sideOpen %v", w, open)
	}
}

// Dragged to 50 dp or less from the rail the panel hides, and comes back when the pointer goes back. Let
// go while it is hidden, it stays closed with the width it had; dragging the strip out of the rail's edge
// opens it again.
func TestDraggingThePanelShut(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{b: []byte(`{"sideW":260}`)}, image.Pt(1280, 800), 1)
	if got := ts.regions.side.Dx(); got != 260 {
		t.Fatalf("the panel starts %d wide", got)
	}
	ts.dragStrip(1, 209, 4, true) // 51 dp are left
	if got := ts.regions.side.Dx(); got != 200 {
		t.Errorf("with 51 dp asked for the panel is %d wide, want the least", got)
	}
	y := float32(400)
	x := float32(ts.regions.rail.Min.X) - 1 - 50 - 0.5 // where the strip is held, for a panel of 50 dp
	ts.w.Send(mouseAt(pointer.Move, x, y, pointer.ButtonPrimary))
	if got, want := ts.regions.widths(), [5]int{1175, 4, 0, 0, 45}; got != want {
		t.Errorf("with 50 dp asked for: %v, want the panel hidden: %v", got, want)
	}
	ts.w.Send(mouseAt(pointer.Move, x-30, y, pointer.ButtonPrimary))
	if got := ts.regions.side.Dx(); got != 200 {
		t.Errorf("back at 80 dp the panel is %d wide", got)
	}
	ts.w.Send(mouseAt(pointer.Move, x+20, y, pointer.ButtonPrimary))
	ts.w.Send(mouseAt(pointer.Release, x+20, y, 0))
	if w, open := ts.sidePrefs(); !ts.regions.side.Empty() || w != 260 || open == nil || *open {
		t.Errorf("let go hidden: the panel is at %v, the width %d, sideOpen %v", ts.regions.side, w, open)
	}
	// Out of the rail's edge again.
	ts.dragStrip(1, -320, 4, false)
	if w, open := ts.sidePrefs(); ts.regions.side.Dx() != 320 || w != 320 || open == nil || !*open {
		t.Errorf("dragged out 320 dp: the panel is %d wide, the width %d, sideOpen %v", ts.regions.side.Dx(), w, open)
	}
}

// A click on the strip that moves nothing leaves the preferences alone.
func TestAClickOnTheStripChangesNothing(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	x := ts.stripX(1)
	ts.w.Click(x, 400)
	ts.w.Click(x, 400)
	if w, open := ts.sidePrefs(); w != 0 || open != nil || ts.regions.side.Dx() != 300 {
		t.Errorf("after a double click on the strip: width %d, sideOpen %v, panel %d wide", w, open, ts.regions.side.Dx())
	}
}

// A window too narrow for the panel's width and the chart's 296 dp beside the drawing column shrinks the
// panel, without changing what is remembered. At 601 dp there is no room for its 200 and it closes; at 600
// and under, tradingview.com shows neither panel nor rail (nor the column). The panel stays closed when the
// window grows again, until its button is clicked; the preferences still say open (6.3).
func TestNarrowWindowShrinksThePanel(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.w.Resize(image.Pt(620, 800))
	if got, want := ts.regions.widths(), [5]int{296, 4, 218, 1, 45}; got != want {
		t.Errorf("620 wide: %v, want %v", got, want)
	}
	ts.w.Resize(image.Pt(1280, 800))
	if got := ts.regions.side.Dx(); got != 300 {
		t.Errorf("1280 wide again, the panel is %d wide", got)
	}
	ts.w.Resize(image.Pt(602, 800))
	if got, want := ts.regions.widths(), [5]int{296, 4, 200, 1, 45}; got != want {
		t.Errorf("602 wide: %v, want %v", got, want)
	}
	ts.w.Resize(image.Pt(601, 800))
	if got, want := ts.regions.widths(), [5]int{496, 4, 0, 0, 45}; got != want {
		t.Errorf("601 wide: %v, want the panel closed: %v", got, want)
	}
	ts.w.Resize(image.Pt(600, 800))
	if got, want := ts.regions.widths(), [5]int{544, 0, 0, 0, 0}; got != want {
		t.Errorf("600 wide: %v, want only the chart beside the column: %v", got, want)
	}
	if _, ok := ts.w.FindButton(railName); ok {
		t.Error("600 wide: the rail's button is there")
	}
	ts.w.Resize(image.Pt(1280, 800))
	if got, want := ts.regions.widths(), [5]int{1175, 4, 0, 0, 45}; got != want {
		t.Errorf("1280 wide after 600: %v, want the panel closed: %v", got, want)
	}
	if w, open := ts.sidePrefs(); w != 0 || open != nil {
		t.Errorf("the window's width changed the preferences: width %d, sideOpen %v", w, open)
	}
	press(t, ts.w, railName)
	if got := ts.regions.side.Dx(); got != 300 {
		t.Errorf("after a click on the rail's button the panel is %d wide", got)
	}
}

// A width in the preferences that no panel can have is shown within the limits.
func TestOddWidthsInThePreferences(t *testing.T) {
	for js, want := range map[string]int{`{"sideW":12}`: 200, `{"sideW":-40}`: 200, `{"sideW":5000}`: 878, `{"sideW":"wide"}`: 300, `{"sideOpen":true}`: 300} {
		ts := openTestShell(t, "", &memPrefs{b: []byte(js)}, image.Pt(1280, 800), 1)
		if got := ts.regions.side.Dx(); got != want {
			t.Errorf("%s: the panel is %d wide, want %d", js, got, want)
		}
		ts.Close()
	}
}

// The rail's button says what it is after the pointer has rested on it, left of it, and shows that the
// panel is open to a screen reader.
func TestRailTooltip(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	r := button(t, ts.w, railName)
	ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	ts.w.Advance(600 * time.Millisecond)
	tip, ok := ts.w.Find(railName)
	if !ok {
		t.Fatal("no tooltip")
	}
	if mid := (tip.Min.Y + tip.Max.Y) / 2; tip.Max.X > r.Min.X || mid < (r.Min.Y+r.Max.Y)/2-2 || mid > (r.Min.Y+r.Max.Y)/2+2 {
		t.Errorf("the tooltip's text is at %v, the button at %v", tip, r)
	}
	if !ts.side.buttons["watchlist"].On {
		t.Error("the button of an open panel isn't on")
	}
	press(t, ts.w, railName)
	if ts.side.buttons["watchlist"].On {
		t.Error("the button of a closed panel is on")
	}
}

// Under a dialog the rail and the strip take nothing: the press closes the dialog and reaches nothing else.
func TestSideUnderADialog(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	dialog := &kit.Popup{Place: kit.Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(100, 100)}
	}}
	ts.host.Open(dialog)
	ts.w.Frame()
	r := ts.regions.rail
	ts.w.Click(float32(r.Min.X+22), float32(r.Min.Y+24))
	if ts.regions.side.Dx() != 300 {
		t.Error("a click through the dialog closed the panel")
	}
	ts.host.Open(dialog)
	ts.w.Frame()
	ts.dragStrip(1, -40, 2, false)
	if w, _ := ts.sidePrefs(); ts.regions.side.Dx() != 300 || w != 0 {
		t.Errorf("a drag through the dialog made the panel %d wide and the remembered width %d", ts.regions.side.Dx(), w)
	}
}

// A drag that goes out of the window's left edge stores no more than a panel that reaches that edge:
// the window less the rail, the line and the gap.
func TestADragOutOfTheWindowStoresWhatFits(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.dragStrip(1, -3000, 5, false)
	if w, _ := ts.sidePrefs(); w != 1280-45-1-4 {
		t.Errorf("dragged 3000 dp left, the preferences have the width %d, want 1230", w)
	}
	if got := ts.regions.side.Dx(); got != 878 {
		t.Errorf("the panel is %d wide, want the greatest, 878", got)
	}
}

// The rail's button has no fill at rest, the bars' hover fill under the pointer, tradingview.com's
// #303030 / #ebebeb while its panel is open and #464646 / #dbdbdb when the pointer is over it then.
func TestRailFillColours(t *testing.T) {
	for _, tc := range []struct {
		theme       string
		open, hot   bool
		want        string
		transparent bool
	}{
		{"dark", false, false, "", true}, {"dark", false, true, "#222222", false},
		{"dark", true, false, "#303030", false}, {"dark", true, true, "#464646", false},
		{"light", false, false, "", true}, {"light", false, true, "#f2f2f2", false},
		{"light", true, false, "#ebebeb", false}, {"light", true, true, "#dbdbdb", false},
	} {
		tokens, _ := theme.ByName(tc.theme)
		got := railFillColour(kit.NewTheme(tokens, nil), tc.open, tc.hot)
		if tc.transparent {
			if got.A != 0 {
				t.Errorf("%s, open %v, hot %v: the fill is %v, want none", tc.theme, tc.open, tc.hot, got)
			}
			continue
		}
		if got != theme.Hex(tc.want) {
			t.Errorf("%s, open %v, hot %v: the fill is %v, want %s", tc.theme, tc.open, tc.hot, got, tc.want)
		}
	}
}

// The button knows the pointer is over it while its panel is open, which is when it has the fourth fill,
// and its focus ring is around the 38 dp fill, 3 dp inside the 44 dp button.
func TestTheOpenPanelsButtonUnderThePointer(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	r := button(t, ts.w, railName)
	ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
	if b := ts.side.buttons["watchlist"]; !b.On || !b.Hovered() {
		t.Errorf("the open panel's button under the pointer: on %v, hovered %v", b.On, b.Hovered())
	}
	if got := ts.side.buttons["watchlist"].RingInset; got != 3 {
		t.Errorf("the focus ring is %v dp inside the button, want 3", got)
	}
}

// While the strip is held the cursor is the strip's wherever the pointer is: over the chart when the
// panel has stopped at its greatest width, and over the rail when it has stopped at its least. After the
// release it is what is under the pointer again.
func TestTheDragKeepsItsCursor(t *testing.T) {
	ts := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	ts.dragStrip(1, -800, 5, true)
	if c := ts.w.Cursor(); c != pointer.CursorEastWestResize {
		t.Errorf("held over the chart, past the greatest width, the cursor is %v", c)
	}
	ts.w.Send(mouseAt(pointer.Move, 1260, 400, pointer.ButtonPrimary))
	if c := ts.w.Cursor(); c != pointer.CursorEastWestResize {
		t.Errorf("held over the rail the cursor is %v", c)
	}
	ts.w.Send(mouseAt(pointer.Release, 1260, 400, 0))
	ts.w.Move(400, 400)
	if c := ts.w.Cursor(); c == pointer.CursorEastWestResize {
		t.Error("after the release the cursor is still the strip's over the chart")
	}
}
