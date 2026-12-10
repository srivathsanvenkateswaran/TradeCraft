package kit

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

// toolTop is where toolWindow puts the button: at the left edge, toolTop dp down.
const toolTop = 42

// toolWindow is a window of 400 × 200 dp with a host and b at the left edge, toolTop dp down, as the drawing
// column has its first button. dims is the button's size as Layout returned it.
func toolWindow(t *testing.T, tokens theme.Tokens, scale int, b *ToolButton) (w *kittest.Window, dims *image.Point) {
	h := &Host{GOOS: "darwin"}
	th := NewTheme(tokens, shaper)
	th.Host = h
	dims = new(image.Point)
	w = kittest.New(t, image.Pt(400, 200).Mul(scale), float32(scale), func(gtx layout.Context) {
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		off := op.Offset(image.Pt(0, toolTop*scale)).Push(gtx.Ops)
		*dims = b.Layout(bgtx, th).Size
		off.Pop()
		h.Layout(gtx, th)
	})
	return w, dims
}

// groupButton is a group's button with its strip.
func groupButton() *ToolButton {
	return &ToolButton{Icon: icons.Plus, Tip: Tip{Name: "Trendline", Keys: altT}, ArrowTip: Tip{Name: "Trend tools"}}
}

// at is a point dp into the button, in px of the window.
func toolAt(scale int, x, y float32) (float32, float32) {
	return x * float32(scale), (toolTop + y) * float32(scale)
}

func TestToolButtonSize(t *testing.T) {
	for _, scale := range []int{1, 2} {
		for _, b := range []*ToolButton{groupButton(), {Icon: icons.Plus, Tip: Tip{Name: "Keep drawing"}}} {
			_, dims := toolWindow(t, theme.Dark, scale, b)
			if want := image.Pt(52, 38).Mul(scale); *dims != want {
				t.Errorf("at %d× the button is %v, want %v", scale, *dims, want)
			}
		}
	}
}

// The strip is invisible until the pointer is on the button, and shows while its menu is open.
func TestTheStripShowsOnHover(t *testing.T) {
	b := groupButton()
	w, _ := toolWindow(t, theme.Dark, 1, b)
	if b.stripShown() {
		t.Error("the strip shows before the pointer comes")
	}
	w.Move(toolAt(1, 20, 19))
	if !b.stripShown() {
		t.Error("the strip doesn't show with the pointer on the button")
	}
	w.Move(toolAt(1, 46, 19))
	if !b.stripShown() {
		t.Error("the strip doesn't show with the pointer on it")
	}
	w.Move(toolAt(1, 200, 100))
	if b.stripShown() {
		t.Error("the strip shows after the pointer left")
	}
	b.Open = true
	w.Frame()
	if !b.stripShown() {
		t.Error("the strip doesn't show while the menu is open")
	}
}

// A click on the strip is the strip's and not the button's, and the other way round.
func TestTheStripIsItsOwnClick(t *testing.T) {
	for _, scale := range []int{1, 2} {
		b := groupButton()
		w, _ := toolWindow(t, theme.Dark, scale, b)
		w.Click(toolAt(scale, 46, 19))
		if w.Frame(); !b.ArrowClicked(layout.Context{}) || b.Clicked(layout.Context{}) {
			t.Errorf("at %d× a click at x 46 isn't the strip's alone", scale)
		}
		w.Click(toolAt(scale, 20, 19))
		if w.Frame(); !b.Clicked(layout.Context{}) || b.ArrowClicked(layout.Context{}) {
			t.Errorf("at %d× a click at x 20 isn't the button's alone", scale)
		}
		// The strip is 34 high from 2 below the top: under it, the button has the click.
		w.Click(toolAt(scale, 46, 37))
		if w.Frame(); !b.Clicked(layout.Context{}) {
			t.Errorf("at %d× a click under the strip isn't the button's", scale)
		}
	}
}

func TestNoStripWithoutAnArrowTip(t *testing.T) {
	b := &ToolButton{Icon: icons.Plus, Tip: Tip{Name: "Keep drawing"}}
	w, _ := toolWindow(t, theme.Dark, 1, b)
	w.Move(toolAt(1, 20, 19))
	if b.stripShown() {
		t.Error("a strip shows without an arrow tip")
	}
	w.Click(toolAt(1, 46, 19))
	if w.Frame(); !b.Clicked(layout.Context{}) || b.ArrowClicked(layout.Context{}) {
		t.Error("a click at x 46 isn't the button's")
	}
}

// The tooltip is right of the column with its left edge 4 dp from the button's right edge, 24 dp high for a
// name and keys, and in the middle of the button's height. The strip's is placed the same way.
func TestTheTooltipIsRightOfTheColumn(t *testing.T) {
	for _, scale := range []int{1, 2} {
		b := groupButton()
		w, _ := toolWindow(t, theme.Dark, scale, b)
		for _, c := range []struct {
			x          float32
			name, keys string
		}{{20, "Trendline", "⌥ T"}, {46, "Trend tools", ""}} {
			w.Move(toolAt(scale, 200, 150))
			w.Advance(5 * time.Second)
			w.Move(toolAt(scale, c.x, 19))
			w.Advance(time.Second)
			r := tipRect(t, w, scale, c.name, c.keys)
			if r.Min.X != 56*scale || r.Dy() != 24*scale {
				t.Errorf("at %d× %q's tip is at %v, want its left edge at %d and 24 dp high", scale, c.name, r, 56*scale)
			}
			if mid := r.Min.Y + r.Max.Y; mid < (2*toolTop+38)*scale-1 || mid > (2*toolTop+38)*scale+1 {
				t.Errorf("at %d× %q's tip at %v isn't in the middle of the button's height", scale, c.name, r)
			}
		}
	}
}

// A tip with a description has it as a second line under the name.
func TestATipWithADescriptionHasTwoLines(t *testing.T) {
	b := groupButton()
	b.Tip.Desc = "A straight line."
	w, _ := toolWindow(t, theme.Dark, 1, b)
	w.Move(toolAt(1, 20, 19))
	w.Advance(time.Second)
	name, ok := w.Find("Trendline")
	if !ok {
		t.Fatal("no tooltip")
	}
	desc, ok := w.Find("A straight line.")
	if !ok {
		t.Fatal("the tooltip has no description")
	}
	if desc.Min.Y < name.Max.Y || desc.Min.X != name.Min.X {
		t.Errorf("the description at %v isn't under the name at %v", desc, name)
	}
}

// The button and the strip are two stops for Tab, and Space and Enter press the one with the focus.
func TestToolButtonTabStops(t *testing.T) {
	b := groupButton()
	w, _ := toolWindow(t, theme.Dark, 1, b)
	w.Press(key.NameTab, 0)
	if !b.main.Focused() {
		t.Fatal("Tab didn't reach the button")
	}
	w.Press(key.NameSpace, 0)
	if w.Frame(); !b.Clicked(layout.Context{}) {
		t.Error("Space didn't press the button")
	}
	w.Press(key.NameTab, 0)
	if !b.arrow.Focused() || b.main.Focused() {
		t.Fatal("the second Tab didn't reach the strip")
	}
	if !b.stripShown() {
		t.Error("the strip with the focus isn't shown")
	}
	w.Press(key.NameReturn, 0)
	if w.Frame(); !b.ArrowClicked(layout.Context{}) || b.Clicked(layout.Context{}) {
		t.Error("Enter didn't press the strip alone")
	}
}

// The chevron is 4 × 6 dp (the comparison with tradingview.com: x 44 to 47, 6 rows in the strip's middle).
func TestTheChevronsSize(t *testing.T) {
	if toolChevronW != 4 || toolChevronH != 6 {
		t.Errorf("the chevron is %v × %v", toolChevronW, toolChevronH)
	}
}
