package kit

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

// tabsGap is between two tabs, in dp: TradingView's, as the tabs' text, their height and their lines are
// (tradingview-ui-measurements.md, 1.5 "Tabs with underline").
const tabsGap = 24

// Tabs is a bar of tabs, one of which is selected: TradingView's in its dialogs, each a label of 16 sp
// with a line of 4 dp under the selected one, on a paler line across the bar. The caller keeps it between
// frames and draws what the selected tab shows.
//
// A click selects a tab, and so do Enter and Space on the one that Tab has given the focus.
type Tabs struct {
	Labels   []string
	Selected int

	buttons []*Button // one for each label, and those of labels that are gone
	changed bool
}

// update reads the clicks on the tabs.
func (t *Tabs) update(gtx layout.Context) {
	// A context without events is the window's content's under a dialog, with which Changed may be asked
	// for tabs in the dialog. A button that looked for its events there would forget that it is hovered.
	if !gtx.Enabled() {
		return
	}
	for i, b := range t.buttons[:min(len(t.buttons), len(t.Labels))] {
		for b.Clicked(gtx) {
			if i != t.Selected {
				t.Selected, t.changed = i, true
			}
		}
	}
}

// Changed is whether another tab was selected since it was asked last. Selected is the new one.
func (t *Tabs) Changed(gtx layout.Context) bool {
	t.update(gtx)
	changed := t.changed
	t.changed = false
	return changed
}

// Layout draws the bar, as wide as gtx.Constraints.Max.X and 36 dp high. Tabs that have no room are cut
// off.
func (t *Tabs) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	for len(t.buttons) < len(t.Labels) {
		t.buttons = append(t.buttons, &Button{Kind: Underlined})
	}
	if was := t.Selected; gtx.Enabled() {
		// A click that is found here was not there for a Changed before this Layout: that of a caller who
		// asks with a context without events. It hears of it in the next frame.
		if t.update(gtx); t.Selected != was {
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(underlinedHeight))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, th.TabTrack, clip.Rect{Min: image.Pt(0, size.Y-gtx.Dp(underlinedLine)), Max: size}.Op())
	bgtx := gtx
	bgtx.Constraints.Min = image.Point{}
	x := 0
	for i, label := range t.Labels {
		b := t.buttons[i]
		b.Label, b.On = label, i == t.Selected
		bgtx.Constraints.Max.X = max(0, size.X-x)
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		x += b.Layout(bgtx, th).Size.X + gtx.Dp(tabsGap)
		at.Pop()
	}
	return layout.Dimensions{Size: size}
}
