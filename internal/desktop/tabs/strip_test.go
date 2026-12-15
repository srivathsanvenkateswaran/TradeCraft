package tabs

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"testing"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/text"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/nativewin"
	"tradecraft/internal/desktop/theme"
)

var shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Collection()))

var (
	macInsets = nativewin.Insets{Left: nativewin.LightsWidth}
	winInsets = nativewin.Insets{Right: 3 * nativewin.CaptionWidth, Captions: true}
	linInsets = nativewin.Insets{SystemBar: true}
	red       = color.NRGBA{R: 0xf2, G: 0x36, B: 0x45, A: 0xff}
)

// stripWindow is a strip in a window, with the tabs a caller would keep: the events are applied as the
// desktop applies them.
type stripWindow struct {
	w      *kittest.Window
	strip  Strip
	tabs   []Tab
	active int
	in     nativewin.Insets
	events []StripEvent
}

func newStrip(t *testing.T, width int, scale float32, in nativewin.Insets, titles ...string) *stripWindow {
	s := &stripWindow{in: in}
	for _, title := range titles {
		s.tabs = append(s.tabs, Tab{Title: title})
	}
	th := kit.NewTheme(theme.Dark, shaper)
	s.w = kittest.New(t, image.Pt(width, 200), scale, func(gtx layout.Context) {
		for _, e := range s.strip.Layout(gtx, th, s.tabs, s.active, s.in) {
			s.events = append(s.events, e)
			switch e.Kind {
			case Select:
				s.active = e.Index
			case Move:
				s.tabs = moved1(s.tabs, e.Index, e.To)
				s.active = MovedIndex(s.active, e.Index, e.To)
			}
		}
	})
	s.w.Frame()
	return s
}

func (s *stripWindow) take() []StripEvent {
	s.w.Frame()
	ev := s.events
	s.events = nil
	return ev
}

func (s *stripWindow) titles() (out []string) {
	for _, t := range s.tabs {
		out = append(out, t.Title)
	}
	return out
}

func mid(r image.Rectangle) (float32, float32) {
	return float32(r.Min.X+r.Max.X) / 2, float32(r.Min.Y+r.Max.Y) / 2
}

func kinds(ev []StripEvent) (out []StripKind) {
	for _, e := range ev {
		out = append(out, e.Kind)
	}
	return out
}

// Tabs share the strip's width between TradingView Desktop's most and least, after the traffic lights and
// before the + button and the room that is left for moving the window.
func TestTabsShareTheWidth(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two", "Three")
	for i := range 3 {
		if r := s.strip.TabRect(i); r.Dx() != 250 || r.Min.X != 76+250*i || r.Dy() != 34 {
			t.Errorf("tab %d is at %v, want 250 wide from %d", i, r, 76+250*i)
		}
	}
	if r := s.strip.PlusRect(); r.Min.X != 76+750 || r.Dx() != 34 {
		t.Errorf("the + button is at %v", r)
	}
	// Twelve tabs share what there is: 1280 - 76 - 34 - 50 = 1120.
	many := make([]string, 12)
	s = newStrip(t, 1280, 1, macInsets, many...)
	if w := s.strip.TabRect(0).Dx(); w != 1120/12 {
		t.Errorf("each of twelve tabs is %d wide, want %d", w, 1120/12)
	}
	// And never less than the least.
	s = newStrip(t, 600, 1, macInsets, make([]string, 60)...)
	if w := s.strip.TabRect(0).Dx(); w != 25 {
		t.Errorf("each of sixty tabs is %d wide, want 25", w)
	}
	// On Windows the tabs start at the left edge and the window's buttons have the right 150.
	s = newStrip(t, 1280, 1, winInsets, "One")
	if r := s.strip.TabRect(0); r.Min.X != 0 {
		t.Errorf("on Windows the first tab starts at %d", r.Min.X)
	}
	if r := s.strip.CaptionRect(0); r.Min.X != 1280-150 || r.Dx() != 50 {
		t.Errorf("the minimise button is at %v", r)
	}
	// At 2× everything is twice as many px.
	s = newStrip(t, 2560, 2, macInsets, "One")
	if r := s.strip.TabRect(0); r.Min.X != 152 || r.Dx() != 500 || r.Dy() != 68 {
		t.Errorf("at 2× the tab is at %v", r)
	}
}

func textsIn(s *stripWindow, r image.Rectangle) (out []string) {
	for _, x := range s.w.Texts() {
		if x.Bounds.Overlaps(r) {
			out = append(out, x.Text)
		}
	}
	return out
}

func TestATabsTitleHasTheLayoutsName(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "Alpha · BTCUSDT", "Beta")
	if got := textsIn(s, s.strip.TabRect(0)); !slices.Equal(got, []string{"Alpha · BTCUSDT"}) {
		t.Errorf("the first tab reads %q", got)
	}
	s.tabs[0].Title = "Gamma · BTCUSDT" // the layout was renamed
	s.w.Frame()
	if got := textsIn(s, s.strip.TabRect(0)); !slices.Equal(got, []string{"Gamma · BTCUSDT"}) {
		t.Errorf("after the rename the first tab reads %q", got)
	}
}

func TestAClickSelects(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two", "Three")
	x, y := mid(s.strip.TabRect(2))
	s.w.Click(x-40, y)
	if ev := s.take(); !slices.Equal(kinds(ev), []StripKind{Select}) || ev[0].Index != 2 || s.active != 2 {
		t.Errorf("a click on the third tab gave %+v", ev)
	}
	s.w.Click(x-40, y) // the shown tab again
	if ev := s.take(); len(ev) != 0 {
		t.Errorf("a click on the shown tab gave %+v", ev)
	}
}

// The close button is on the shown tab and on the tab under the pointer; a click on it closes that tab and
// doesn't select it, and so does a middle click anywhere on a tab.
func TestTheCloseButtonOnHoverAndActive(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two", "Three")
	if s.strip.CloseRect(0).Empty() || s.strip.CloseRect(1).Empty() {
		t.Fatal("a wide tab has no place for its close button")
	}
	x, y := mid(s.strip.CloseRect(1))
	s.w.Click(x, y)
	if ev := s.take(); !slices.Equal(kinds(ev), []StripKind{Close}) || ev[0].Index != 1 {
		t.Errorf("a click on the second tab's close button gave %+v", ev)
	}
	tx, ty := mid(s.strip.TabRect(2))
	s.w.Send(s.w.PointerEvent(pointer.Press, tx, ty, pointer.ButtonTertiary), s.w.PointerEvent(pointer.Release, tx, ty, 0))
	if ev := s.take(); !slices.Equal(kinds(ev), []StripKind{Close}) || ev[0].Index != 2 {
		t.Errorf("a middle click on the third tab gave %+v", ev)
	}
	// Narrow tabs: only the shown one has the button.
	s = newStrip(t, 600, 1, macInsets, make([]string, 20)...)
	if s.strip.CloseRect(0).Empty() || !s.strip.CloseRect(1).Empty() {
		t.Errorf("of narrow tabs, the shown one has %v and another %v", s.strip.CloseRect(0), s.strip.CloseRect(1))
	}
}

func TestThePlusButtonMakesANewTab(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One")
	x, y := mid(s.strip.PlusRect())
	s.w.Click(x, y)
	if ev := s.take(); !slices.Equal(kinds(ev), []StripKind{New}) {
		t.Errorf("a click on + gave %+v", ev)
	}
}

func TestDraggingReorders(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two", "Three")
	x, y := mid(s.strip.TabRect(0))
	// The first tab is dragged past the middle of the third.
	s.w.Send(s.w.PointerEvent(pointer.Press, x, y, pointer.ButtonPrimary))
	s.w.Frame()
	for _, to := range []float32{x + 100, x + 260, x + 520} {
		s.w.Send(s.w.PointerEvent(pointer.Move, to, y, pointer.ButtonPrimary))
		s.w.Frame()
	}
	if !s.strip.Dragging() {
		t.Fatal("the tab doesn't follow the pointer")
	}
	s.w.Send(s.w.PointerEvent(pointer.Release, x+520, y, 0))
	ev := s.take()
	if got := s.titles(); !slices.Equal(got, []string{"Two", "Three", "One"}) || s.active != 2 {
		t.Errorf("after the drag the tabs are %v, shown %d; events %+v", got, s.active, s.events)
	}
	for _, e := range ev {
		if e.Kind == DragOut {
			t.Errorf("a drag along the strip left it: %+v", e)
		}
	}
	if s.strip.Dragging() {
		t.Error("the drag didn't end with the release")
	}
}

func TestDraggingOutOfTheStrip(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two")
	x, y := mid(s.strip.TabRect(1))
	s.w.Send(s.w.PointerEvent(pointer.Press, x, y, pointer.ButtonPrimary))
	s.w.Frame()
	s.w.Send(s.w.PointerEvent(pointer.Move, x+10, y+30, pointer.ButtonPrimary))
	s.w.Frame()
	s.w.Send(s.w.PointerEvent(pointer.Move, x+40, y+120, pointer.ButtonPrimary))
	s.w.Frame()
	s.events = nil
	s.w.Send(s.w.PointerEvent(pointer.Release, x+40, y+120, 0))
	ev := s.take()
	if !slices.Equal(kinds(ev), []StripKind{DragOut}) || ev[0].Index != 1 || ev[0].At != image.Pt(int(x)+40, int(y)+120) {
		t.Errorf("letting the tab go under the strip gave %+v", ev)
	}
}

func TestADragOnTheEmptyStripMovesTheWindow(t *testing.T) {
	// Where the system's title bar stays the strip reads every press itself, so the test can see it.
	s := newStrip(t, 1280, 1, linInsets, "One")
	x := float32(s.strip.PlusRect().Max.X + 200)
	s.w.Send(s.w.PointerEvent(pointer.Press, x, 17, pointer.ButtonPrimary))
	s.w.Frame()
	s.w.Send(s.w.PointerEvent(pointer.Move, x+30, 20, pointer.ButtonPrimary))
	ev := s.take()
	if !slices.Equal(kinds(ev), []StripKind{WindowMove}) {
		t.Errorf("a drag on the empty strip gave %+v", ev)
	}
}

func TestARightClickAsksForTheMenu(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "One", "Two")
	x, y := mid(s.strip.TabRect(1))
	s.w.RightClick(x, y)
	ev := s.take()
	if !slices.Equal(kinds(ev), []StripKind{Menu}) || ev[0].Index != 1 || ev[0].At != image.Pt(int(x), int(y)) || s.active != 0 {
		t.Errorf("a right click on the second tab gave %+v, shown %d", ev, s.active)
	}
}

// On Windows the strip's own three buttons minimise, maximise and close the window.
func TestTheWindowsButtons(t *testing.T) {
	s := newStrip(t, 1280, 1, winInsets, "One")
	for i, want := range []StripKind{Minimize, Maximize, CloseWindow} {
		x, y := mid(s.strip.CaptionRect(i))
		s.w.Click(x, y)
		if ev := s.take(); !slices.Equal(kinds(ev), []StripKind{want}) {
			t.Errorf("button %d gave %+v", i, ev)
		}
	}
	if s := newStrip(t, 1280, 1, macInsets, "One"); !s.strip.CaptionRect(0).Empty() {
		t.Error("a Mac's strip has window buttons")
	}
}

// A tab with a quote is the symbol, the direction's arrow, the price, the change and "/ Name" (35.5).
func TestATabWithAQuoteShowsItsParts(t *testing.T) {
	s := newStrip(t, 1280, 1, macInsets, "x", "Beta")
	s.tabs[0] = Tab{Title: "NIFTY / Unnamed", Symbol: "NIFTY", Price: "24,538.20", Change: "1.06%", Dir: -1, Name: "Unnamed"}
	s.w.Frame()
	want := []string{"NIFTY", "▼", "24,538.20", "1.06%", "/ Unnamed"}
	if got := textsIn(s, s.strip.TabRect(0)); !slices.Equal(got, want) {
		t.Errorf("the tab reads %q, want %q", got, want)
	}
	// Before a price there is only the symbol and the name.
	s.tabs[0] = Tab{Title: "NIFTY / Unnamed", Symbol: "NIFTY", Name: "Unnamed"}
	s.w.Frame()
	if got := textsIn(s, s.strip.TabRect(0)); !slices.Equal(got, []string{"NIFTY", "/ Unnamed"}) {
		t.Errorf("without a quote the tab reads %q", got)
	}
}

// The nine tags' colours are those of TradingView Desktop's tab menu, left to right (35.5).
func TestTheTagColours(t *testing.T) {
	want := []string{"#f23645", "#4caf50", "#3179f5", "#fdd835", "#fb8c00", "#00bcd4", "#9c27b0", "#ff80ab", "#651fff"}
	if len(Tags) != len(want) {
		t.Fatalf("%d tags", len(Tags))
	}
	for i, tag := range Tags {
		if got := fmt.Sprintf("#%02x%02x%02x", tag.Color.R, tag.Color.G, tag.Color.B); got != want[i] {
			t.Errorf("%s is %s, want %s", tag.Name, got, want[i])
		}
	}
}

// A part of a title that has no room for a letter and its "…" is left out, not drawn as a dot or two (35.5).
func TestNoClippedEllipsisInATitle(t *testing.T) {
	for width := 300; width <= 900; width += 7 {
		s := newStrip(t, width, 1, macInsets, "")
		s.tabs = []Tab{
			{Title: "SPX / Day", Symbol: "SPX", Price: "5,890.10", Change: "0.04%", Dir: 1, Name: "Day"},
			{Title: "AAPL / Swing", Symbol: "AAPL", Price: "189.30", Change: "1.12%", Dir: -1, Name: "Swing"},
			{Title: "NVDA / Scalp", Symbol: "NVDA", Price: "131.20", Change: "0.80%", Dir: 1, Name: "Scalp", Unsaved: true},
		}
		s.w.Frame()
		for _, tx := range s.w.Texts() {
			if n := len([]rune(tx.Text)); n >= 4 && tx.Bounds.Dx() > 0 && tx.Bounds.Dx() < 14 {
				t.Errorf("width %d: %q is drawn %d px wide", width, tx.Text, tx.Bounds.Dx())
			}
		}
	}
}
