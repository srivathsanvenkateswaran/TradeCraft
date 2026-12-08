package kit

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
)

// Lengths of the tabs at the left of TradingView's Settings dialog, in dp
// (tradingview-ui-measurements.md, 19).
const (
	sideTabHeight unit.Dp = 40
	sideTabRadius unit.Dp = 8
	sideTabPad    unit.Dp = 12 // left of the icon's box
	sideTabIcon   unit.Dp = 28 // the icon's box
	sideTabGap    unit.Dp = 4  // between the icon's box and the label
	sideTabEnd    unit.Dp = 16 // right of the label
)

// SideTabs is a column of tabs, one of which is selected: the sections at the left of TradingView's
// Settings dialog. Each is a row of 40 dp as wide as the column with an icon and a label of 14 sp; the
// selected one, and the one under the pointer, has the bars' hover fill and its label in the strong
// colour, the selected one's semi-bold. The caller keeps it between frames and draws what the selected tab
// shows.
//
// A click selects a tab. The column is one stop for Tab, as TradingView's: the focus comes to the selected
// tab, the arrows up and down move its ring through the tabs without selecting, and Enter or Space
// selects the tab with the ring.
type SideTabs struct {
	Labels []string
	// Icons has a drawing for each label, made for a box of 28 dp, or nil for none: the label then starts
	// where the icon's box would.
	Icons    []*icons.Icon
	Selected int

	changed bool
	focused bool
	ring    int // the tab with the ring while the column has the focus
	hover   int // the tab under the pointer, or -1
	pressed int // the tab the pointer went down on, or -1
	inited  bool
	rowH    int // a tab's height in device pixels, as of the last Layout
}

// Focused is the tab that has the keyboard's ring, or -1 while the column hasn't the focus.
func (t *SideTabs) Focused() int {
	if !t.focused {
		return -1
	}
	return t.ring
}

func (t *SideTabs) selectTab(i int) {
	if i >= 0 && i < len(t.Labels) && i != t.Selected {
		t.Selected, t.changed = i, true
	}
}

// update reads the pointer and the keys.
func (t *SideTabs) update(gtx layout.Context) {
	if !t.inited {
		t.inited, t.hover, t.pressed = true, -1, -1
	}
	// As for Tabs: a context without events is the window's under a dialog.
	if !gtx.Enabled() {
		return
	}
	row := func(y float32) int {
		if t.rowH <= 0 || y < 0 {
			return -1
		}
		if i := int(y) / t.rowH; i < len(t.Labels) {
			return i
		}
		return -1
	}
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: t, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Release | pointer.Cancel},
			key.FocusFilter{Target: t},
			key.Filter{Focus: t, Name: key.NameUpArrow},
			key.Filter{Focus: t, Name: key.NameDownArrow},
			key.Filter{Focus: t, Name: key.NameReturn},
			key.Filter{Focus: t, Name: key.NameEnter},
			key.Filter{Focus: t, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			if t.focused = e.Focus; e.Focus {
				t.ring = max(0, min(t.Selected, len(t.Labels)-1))
			}
		case key.Event:
			if e.State != key.Press || !t.focused {
				break
			}
			switch e.Name {
			case key.NameUpArrow:
				t.ring = max(0, t.ring-1)
			case key.NameDownArrow:
				t.ring = min(len(t.Labels)-1, t.ring+1)
			default:
				t.selectTab(t.ring)
			}
		case pointer.Event:
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				t.hover = row(e.Position.Y)
			case pointer.Leave:
				t.hover = -1
			case pointer.Cancel:
				t.hover, t.pressed = -1, -1
			case pointer.Press:
				gtx.Execute(key.FocusCmd{}) // as a button's press: it takes the focus from a field
				t.hover = row(e.Position.Y)
				t.pressed = -1
				if e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary {
					t.pressed = t.hover
				}
			case pointer.Release:
				if i := row(e.Position.Y); i >= 0 && i == t.pressed {
					t.selectTab(i)
				}
				t.pressed = -1
			}
		}
	}
}

// Changed is whether another tab was selected since it was asked last. Selected is the new one.
func (t *SideTabs) Changed(gtx layout.Context) bool {
	t.update(gtx)
	changed := t.changed
	t.changed = false
	return changed
}

// Layout draws the column, as wide as gtx.Constraints.Max.X and 40 dp high for each tab.
func (t *SideTabs) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	row := image.Pt(gtx.Constraints.Max.X, gtx.Dp(sideTabHeight))
	t.rowH = row.Y
	was, ringWas, hover := t.Selected, t.Focused(), t.hover
	t.update(gtx)
	if gtx.Enabled() && (t.Selected != was || t.Focused() != ringWas || t.hover != hover) {
		gtx.Execute(op.InvalidateCmd{}) // as for Tabs: what was found here shows in the next frame
	}
	pad, box, gap := gtx.Dp(sideTabPad), gtx.Dp(sideTabIcon), gtx.Dp(sideTabGap)
	radius := gtx.Dp(sideTabRadius)
	bold := *th
	bold.Font.Weight = font.SemiBold
	for i, label := range t.Labels {
		on := i == t.Selected
		at := op.Offset(image.Pt(0, i*row.Y)).Push(gtx.Ops)
		area := clip.Rect{Max: row}.Push(gtx.Ops)
		semantic.Button.Add(gtx.Ops)
		semantic.EnabledOp(gtx.Enabled()).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		semantic.DescriptionOp(label).Add(gtx.Ops)
		col, face := th.Text, th
		if on || i == t.hover {
			Fill(gtx, image.Rectangle{Max: row}, radius, th.Hover)
			col = th.Strong
		}
		if on {
			face = &bold
		}
		if i < len(t.Icons) && t.Icons[i] != nil {
			it := op.Offset(image.Pt(pad, (row.Y-box)/2)).Push(gtx.Ops)
			t.Icons[i].Draw(gtx, sideTabIcon, col)
			it.Pop()
		}
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, row.X-pad-box-gap-gtx.Dp(sideTabEnd)), row.Y)}
		m := op.Record(gtx.Ops)
		size := face.Label(lgtx, label, Roomy, col).Size
		call := m.Stop()
		lt := op.Offset(image.Pt(pad+box+gap, (row.Y-size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		lt.Pop()
		if i == t.Focused() {
			r := image.Rectangle{Max: row}
			width := gtx.Dp(focusRing)
			ring(gtx.Ops, r, radius, r.Inset(width), radius-width, th.Accent)
		}
		area.Pop()
		at.Pop()
	}
	size := image.Pt(row.X, len(t.Labels)*row.Y)
	if gtx.Enabled() {
		area := clip.Rect{Max: size}.Push(gtx.Ops)
		event.Op(gtx.Ops, t)
		pointer.CursorPointer.Add(gtx.Ops)
		area.Pop()
	}
	return layout.Dimensions{Size: size}
}
