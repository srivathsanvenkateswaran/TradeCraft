package shell

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
)

// The chart's navigation buttons (chart/navbuttons.go) are on in every window; their tooltips are the app's, as
// the price axis's A and L have theirs (scaletoggles.go). TradingView's carry the buttons' keys (30.8). The app
// prints the keys it has: ⌥R for Reset chart view. Zoom in's ⌘ +, Zoom out's ⌘ −, the scrolls' arrow keys and
// ⌥ ⇧ → aren't the app's keys, and their tooltips have the name alone.

// navKeys is the keys the app has for a button, by its name.
var navKeys = map[string]kit.Shortcut{"Reset chart view": {Mods: key.ModAlt, Key: "R"}}

// navTip is the navigation button whose tooltip shows, as scaleTip.
type navTip struct {
	name string
	r    image.Rectangle
	spot *kit.Spot
}

// navTooltip shows the tooltip of the navigation button under the pointer, over it. chartAt is where the chart
// is in the window.
func (s *Shell) navTooltip(gtx layout.Context, chartAt image.Point) {
	name, r, ok := s.chart.NavTip()
	t := &s.navTip
	if !ok {
		t.spot = nil
		return
	}
	r = r.Add(chartAt)
	if t.spot == nil || t.name != name || t.r != r {
		*t = navTip{name: name, r: r, spot: &kit.Spot{}}
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	t.spot.Layout(gtx, s.th, r.Size(), true, kit.Tip{Name: name, Keys: s.keysOf(navKeys[name]), Side: kit.Above})
}
