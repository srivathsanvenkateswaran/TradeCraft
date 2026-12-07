package kit

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// Select is a button that shows the current one of its options and opens a pick-one menu below itself,
// through the theme's host.
type Select struct {
	Options  []string
	Value    int        // the index of the current option
	Kind     ButtonKind // Bar in the top bar, Plain in forms
	Width    unit.Dp    // 0: as wide as the current option needs
	Tip      Tip
	Disabled bool
	Size     Size // as Button's, for a Plain select: Regular is TradingView's in dialogs, 34 dp high

	button  Button
	menu    Menu
	host    *Host
	changed bool
}

// update reads the clicks on the button and the menu's pick.
func (s *Select) update(gtx layout.Context) {
	h := s.host
	if h == nil {
		return
	}
	for s.button.Clicked(gtx) {
		if s.menu.IsOpen(h) {
			s.menu.Close(h)
			continue
		}
		s.menu.Items = s.menu.Items[:0]
		for i, o := range s.Options {
			s.menu.Items = append(s.menu.Items, MenuItem{Label: o, Picked: i == s.Value})
		}
		// The list is at least as wide as the button.
		s.menu.MinWidth = unit.Dp(float32(s.button.size.X) / gtx.Metric.PxPerDp)
		s.menu.Open(h, &s.button)
	}
	if i, ok := s.menu.Picked(gtx); ok && i != s.Value && i < len(s.Options) {
		s.Value, s.changed = i, true
	}
}

// Changed is whether another option was picked since it was asked last. Value is the new one.
func (s *Select) Changed(gtx layout.Context) bool {
	s.update(gtx)
	changed := s.changed
	s.changed = false
	return changed
}

// Layout draws the button. Its height is its kind's.
func (s *Select) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	s.host = th.Host
	s.update(gtx)
	b := &s.button
	b.Kind, b.Tip, b.Disabled, b.Size, b.chevron = s.Kind, s.Tip, s.Disabled, s.Size, true
	b.Label = ""
	if s.Value >= 0 && s.Value < len(s.Options) {
		b.Label = s.Options[s.Value]
	}
	b.Open = s.menu.IsOpen(s.host)
	if s.Width > 0 {
		w := min(gtx.Dp(s.Width), gtx.Constraints.Max.X)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	}
	return b.Layout(gtx, th)
}
