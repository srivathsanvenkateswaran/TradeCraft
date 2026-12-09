package shell

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The price scale's switches are tradingview.com's (measurements file, section 9.3): A and L at the foot
// of the price axis while the pointer is on it, which the chart draws, and the keys ⌥L, ⌥P and ⌥I. There
// is no button for percent or for the inverted scale, and nothing of them in the bottom bar.
//
// The price pane's mode is saved in the pane: log in "log", today's browser version's key, percent as
// "scale": "percent", Indexed to 100 as "scale": "indexed", and the inverted scale as "inverted": true. The last two are the desktop's own keys,
// absent when off; the browser doesn't read them and keeps them, as it keeps every key of a pane (its
// ChartPane spreads the saved object into its cfg and writes that back). Auto scale isn't saved, and
// neither is what an indicator pane's own buttons set: the state has no place for a pane's scale.

// scalePercent and scaleIndexed are the pane's scale for the percent scale and for Indexed to 100, which the
// price scale's menu sets (Task D61). Today's browser version reads neither and keeps both.
const (
	scalePercent = "percent"
	scaleIndexed = "indexed"
)

// knownScale is whether scale is one of those.
func knownScale(scale string) bool { return scale == scalePercent || scale == scaleIndexed }

// mode is what the price scale measures by the view. Log wins over percent: the two are written together
// only by a browser tab that turned log on beside a scale it doesn't read.
func (v *view) mode() scale.Mode {
	switch {
	case v.Log:
		return scale.Log
	case v.Scale == scalePercent:
		return scale.Percent
	case v.Scale == scaleIndexed:
		return scale.Indexed
	}
	return scale.Normal
}

// saveScale writes the price scale's mode and whether it is inverted as the chart has them now, in one
// change of the state and only the keys that differ from what it has. A scale the desktop doesn't know
// stays in the pane while the chart isn't in percent or indexed.
func (s *Shell) saveScale() {
	mode, inverted := s.chart.Mode(), s.chart.Inverted()
	newMode, newInverted := mode != s.shown.mode(), inverted != s.shown.Inverted
	if !newMode && !newInverted {
		return
	}
	s.change(func(_ *state.State, p *state.Pane) {
		if newMode {
			if log := mode == scale.Log; log || p.Log != nil {
				p.Log = &log
			}
			switch {
			case mode == scale.Percent:
				percent := scalePercent
				p.Scale = &percent
			case mode == scale.Indexed:
				indexed := scaleIndexed
				p.Scale = &indexed
			case p.Scale != nil && knownScale(*p.Scale):
				p.Scale = nil
			}
		}
		if newInverted {
			p.Inverted = nil
			if inverted {
				p.Inverted = &inverted
			}
		}
	})
}

// scaleEvents does what the clicks on the price pane's A and L ask for, after the chart's layout has
// read them, and asks for the frame that shows it. L is ⌥L. A turns auto scale off or on; it follows the
// chart, which also turns it off when the price axis is dragged and on at a double click there, in
// percent, and for a new symbol.
func (s *Shell) scaleEvents(gtx layout.Context) {
	for _, act := range s.chart.ScaleEvents() {
		if act == chart.ScaleLog {
			s.run(cmdLog)
		} else {
			s.chart.ToggleAutoScale() // out of percent, when that had auto scale off
			s.saveScale()
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// scaleTip is the button of the price axis whose tooltip shows: a Spot over it, made anew for each
// button, as legendTip.
type scaleTip struct {
	act  chart.ScaleAct
	r    image.Rectangle
	spot *kit.Spot
}

// scaleTooltip shows the tooltip of the A or L under the pointer over it: its name, without keys, as
// tradingview.com's. chartAt is where the chart is in the window.
func (s *Shell) scaleTooltip(gtx layout.Context, chartAt image.Point) {
	act, _, r, ok := s.chart.ScaleHover()
	t := &s.scaleTip
	if !ok {
		t.spot = nil
		return
	}
	r = r.Add(chartAt)
	if t.spot == nil || t.act != act || t.r != r {
		*t = scaleTip{act: act, r: r, spot: &kit.Spot{}}
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	t.spot.Layout(gtx, s.th, r.Size(), true, kit.Tip{Name: s.chart.ScaleTip(), Side: kit.Above})
}
