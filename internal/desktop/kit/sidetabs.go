package kit

import (
	"image"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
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
// A click selects a tab, and so do Enter and Space on the one that Tab has given the focus.
type SideTabs struct {
	Labels []string
	// Icons has a drawing for each label, made for a box of 28 dp, or nil for none: the label then starts
	// where the icon's box would.
	Icons    []*icons.Icon
	Selected int

	areas   []*Area // one for each label, and those of labels that are gone
	changed bool
}

// update reads the clicks on the tabs.
func (t *SideTabs) update(gtx layout.Context) {
	// As for Tabs: a context without events is the window's under a dialog.
	if !gtx.Enabled() {
		return
	}
	for i, a := range t.areas[:min(len(t.areas), len(t.Labels))] {
		for a.Clicked(gtx) {
			if i != t.Selected {
				t.Selected, t.changed = i, true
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
	for len(t.areas) < len(t.Labels) {
		t.areas = append(t.areas, &Area{})
	}
	if was := t.Selected; gtx.Enabled() {
		if t.update(gtx); t.Selected != was {
			gtx.Execute(op.InvalidateCmd{}) // as for Tabs
		}
	}
	row := image.Pt(gtx.Constraints.Max.X, gtx.Dp(sideTabHeight))
	pad, box, gap := gtx.Dp(sideTabPad), gtx.Dp(sideTabIcon), gtx.Dp(sideTabGap)
	bold := *th
	bold.Font.Weight = font.SemiBold
	for i, label := range t.Labels {
		a := t.areas[i]
		a.Label, a.On = label, i == t.Selected
		at := op.Offset(image.Pt(0, i*row.Y)).Push(gtx.Ops)
		col, face := th.Text, th
		if a.On || a.Hovered() {
			Fill(gtx, image.Rectangle{Max: row}, gtx.Dp(sideTabRadius), th.Hover)
			col = th.Strong
		}
		if a.On {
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
		a.Layout(gtx, th, row, sideTabRadius)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(row.X, len(t.Labels)*row.Y)}
}
