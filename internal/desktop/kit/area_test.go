package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// areaWindow has one Area of 60 × 38 px at (100, 20), a host, and counts the area's clicks.
type areaWindow struct {
	*kittest.Window
	area   Area
	host   Host
	clicks int
}

func newAreaWindow(t *testing.T) *areaWindow {
	th := NewTheme(theme.Dark, shaper)
	aw := &areaWindow{}
	th.Host = &aw.host
	aw.Window = kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		for aw.area.Clicked(gtx) {
			aw.clicks++
		}
		at := op.Offset(image.Pt(100, 20)).Push(gtx.Ops)
		aw.area.Layout(gtx, th, image.Pt(60, 38), 6)
		at.Pop()
		aw.host.Layout(gtx, th)
	})
	return aw
}

func TestAreaIsAButtonWithoutALook(t *testing.T) {
	aw := newAreaWindow(t)
	aw.area.Label = "BTCUSDT"
	aw.area.Tip = Tip{Name: "Symbol search"}
	aw.Frame()
	if r, ok := aw.FindButton("BTCUSDT"); !ok || r != image.Rect(100, 20, 160, 58) {
		t.Fatalf("the area is at %v (found: %v), want (100,20)-(160,58)", r, ok)
	}
	if _, ok := aw.Find("BTCUSDT"); ok {
		t.Error("the area drew its name")
	}

	aw.Move(120, 30)
	if !aw.area.Hovered() || aw.area.Pressed() {
		t.Fatalf("under the pointer: hovered %v, pressed %v", aw.area.Hovered(), aw.area.Pressed())
	}
	aw.Advance(600 * time.Millisecond)
	if _, ok := aw.Find("Symbol search"); !ok {
		t.Error("no tooltip after the pointer rested on the area")
	}
	aw.Click(120, 30)
	if aw.clicks != 1 {
		t.Errorf("a click gave %d clicks", aw.clicks)
	}
	aw.Click(300, 200)
	if aw.clicks != 1 || aw.area.Hovered() {
		t.Errorf("a click beside it: %d clicks, hovered %v", aw.clicks, aw.area.Hovered())
	}
}

// A popup hangs from an area's Button, and the keyboard reaches the area as it reaches a Button.
func TestAreaAnchorsAPopupAndTakesTheFocus(t *testing.T) {
	aw := newAreaWindow(t)
	aw.area.Label = "Menu"
	p := &Popup{From: &aw.area.Button, Place: Below, Gap: 4, Content: func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(80, 50)}
	}}
	aw.host.Open(p)
	aw.Frame()
	aw.Frame()
	if r := p.Rect(); r != image.Rect(100, 62, 180, 112) {
		t.Errorf("the popup is at %v, want under the area at (100,62)-(180,112)", r)
	}
	aw.host.Close(p)
	aw.Frame()

	aw.Press(key.NameTab, 0)
	if !aw.area.Focused() {
		t.Fatal("Tab didn't reach the area")
	}
	aw.Press(key.NameReturn, 0)
	if aw.clicks != 1 {
		t.Errorf("Enter on the focused area gave %d clicks", aw.clicks)
	}
}

func TestADisabledAreaTakesNoClick(t *testing.T) {
	aw := newAreaWindow(t)
	aw.area.Label, aw.area.Disabled = "Menu", true
	aw.Frame()
	aw.Click(120, 30)
	if aw.clicks != 0 || aw.area.Hovered() {
		t.Errorf("a disabled area: %d clicks, hovered %v", aw.clicks, aw.area.Hovered())
	}
}

// An area in a modal popup is laid out with events while the window's content has none. What asks
// Clicked there hears of the click that Layout found, in the frame after it, as with a Button.
func TestAreaIsAskedWithoutEvents(t *testing.T) {
	th := NewTheme(theme.Dark, shaper)
	var h Host
	th.Host = &h
	var a Area
	a.Label = "Row"
	clicks := 0
	w := kittest.New(t, image.Pt(400, 300), 1, func(gtx layout.Context) {
		cgtx := gtx
		if h.Modal() {
			cgtx = gtx.Disabled()
		}
		for a.Clicked(cgtx) {
			clicks++
		}
		h.Layout(gtx, th)
	})
	h.Open(&Popup{Place: Centered, Modal: true, Content: func(gtx layout.Context) layout.Dimensions {
		return a.Layout(gtx, th, image.Pt(120, 40), 6)
	}})
	w.Frame()
	w.Frame()
	r, ok := w.FindButton("Row")
	if !ok {
		t.Fatal("the popup has no area")
	}
	w.Move(float32(r.Min.X+5), float32(r.Min.Y+5))
	w.Frame()
	if !a.Hovered() {
		t.Error("the area under the pointer isn't hovered after another frame")
	}
	w.Click(float32(r.Min.X+5), float32(r.Min.Y+5))
	if clicks != 1 {
		t.Errorf("a click on the area was heard %d times", clicks)
	}
	asleep(t, w, "after the click")
}
