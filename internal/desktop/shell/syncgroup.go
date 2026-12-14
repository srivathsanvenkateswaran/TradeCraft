package shell

import (
	"image"
	"image/color"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// Sync tags (H5): besides the layout's switches, a chart gets a tag from the sync icon in its status line, and
// charts with the same tag stay in step for symbol and interval. TradingView's tags are emoji, and the pane's
// syncGroup keeps the emoji, so that a layout reads the same in both. The status line shows a tag as a disc of
// its colour, and the list names the colours: no emoji font is needed, and a tag this build doesn't know shows
// as a grey disc and stays as it is.
var syncTags = []struct {
	tag, name string
	col       color.NRGBA
}{
	{"🔴", "Red", theme.Hex("#f23645")},
	{"🟠", "Orange", theme.Hex("#ff9800")},
	{"🟡", "Yellow", theme.Hex("#fdd835")},
	{"🟢", "Green", theme.Hex("#089981")},
	{"🔵", "Blue", theme.Hex("#2962ff")},
	{"🟣", "Purple", theme.Hex("#9c27b0")},
	{"🟤", "Brown", theme.Hex("#795548")},
	{"⚪", "White", theme.Hex("#d1d4dc")},
}

// unknownTag is the disc of a tag that isn't one of the list's.
var unknownTag = theme.Hex("#868993")

// tagColour is the colour that shows tag in the status line.
func tagColour(tag string) color.NRGBA {
	for _, t := range syncTags {
		if t.tag == tag {
			return t.col
		}
	}
	return unknownTag
}

// showSyncIcon gives the chart the shell works on the status line's sync button: with several charts in the
// window, and the disc of the chart's tag when it has one.
func (s *Shell) showSyncIcon() {
	c := s.chart
	c.SyncIcon = len(s.slots) > 1
	c.SyncTag = s.shown.SyncGroup != ""
	c.SyncTagColor = tagColour(s.shown.SyncGroup)
}

// openSyncMenu opens the list of tags under the sync button of the chart the shell works on, at at, a place in
// the chart in px: "None" first, then the tags, the chart's own ticked. A pick is setSyncGroup, one update.
func (s *Shell) openSyncMenu(at image.Point) {
	sl := s.slot
	items := []kit.MenuItem{{Label: "None", Checked: sl.shown.SyncGroup == ""}}
	acts := []func(){func() { s.setSyncGroup(sl, "") }}
	for _, t := range syncTags {
		items = append(items, kit.MenuItem{Label: t.name, Checked: sl.shown.SyncGroup == t.tag, Swatch: t.col})
		acts = append(acts, func() { s.setSyncGroup(sl, t.tag) })
	}
	if g := sl.shown.SyncGroup; g != "" && tagColour(g) == unknownTag {
		items = append(items, kit.MenuItem{Label: "Other tag", Checked: true, Disabled: true})
		acts = append(acts, nil)
	}
	s.openChartMenuAt(chartSyncMenu, 160, items, acts, at)
}

// syncEvent is a click on the status line's sync button.
func (s *Shell) syncEvent() {
	if _, r, ok := s.chart.LegendHover(); ok {
		s.openSyncMenu(image.Pt(r.Min.X, r.Max.Y))
	}
}
