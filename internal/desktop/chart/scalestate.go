package chart

import (
	"maps"
	"slices"

	"tradecraft/internal/desktop/chart/scale"
)

// ScaleState is how the chart's scales are set: the price scale's mode, its way up and its fit or the range kept
// while that is off, each indicator pane's scale, and the panes' shares of the height. The app keeps one before
// and one after each change of them that TradingView's undo stack holds (Task D67), and gives both back to
// ApplyScales to take the change back or do it again. The time scale isn't in it: its changes aren't undo steps.
type ScaleState struct {
	mode      scale.Mode
	inverted  bool
	auto      bool
	manual    scale.Range // with hasManual
	hasManual bool
	manualLog scale.LogFormula
	panes     map[string]paneScale // by the pane's owner, as scaleState.panes; a nil manual there is none
	paneRange map[string]scale.Range
	weights   []float64 // nil for the default shares
	owners    []string  // whose each of weights is
}

// Scales is how the scales are set now.
func (c *Chart) Scales() ScaleState {
	s := ScaleState{mode: c.mode, inverted: c.inverted, auto: c.auto, manualLog: c.manualLog,
		weights: slices.Clone(c.paneW), owners: slices.Clone(c.paneWOwn)}
	if c.manual != nil {
		s.manual, s.hasManual = *c.manual, true
	}
	for o, p := range c.modes.panes {
		if s.panes == nil {
			s.panes, s.paneRange = map[string]paneScale{}, map[string]scale.Range{}
		}
		q := *p
		if q.manual != nil {
			s.paneRange[o] = *q.manual
			q.manual = nil
		}
		s.panes[o] = q
	}
	return s
}

// Same is whether a and b set the scales alike.
func (a ScaleState) Same(b ScaleState) bool {
	return a.mode == b.mode && a.inverted == b.inverted && a.samePrice(b) && a.samePanes(b) && slices.Equal(a.weights, b.weights) &&
		slices.Equal(a.owners, b.owners)
}

func (a ScaleState) samePrice(b ScaleState) bool {
	return a.auto == b.auto && a.hasManual == b.hasManual && a.manual == b.manual && a.manualLog == b.manualLog
}

func (a ScaleState) samePanes(b ScaleState) bool {
	return maps.Equal(a.panes, b.panes) && maps.Equal(a.paneRange, b.paneRange)
}

// HeightsOnly is whether a and b differ in the panes' heights alone: a change that belongs to the window's layout
// and not to the bars on screen.
func (a ScaleState) HeightsOnly(b ScaleState) bool {
	return a.mode == b.mode && a.inverted == b.inverted && a.samePrice(b) && a.samePanes(b) && !a.Same(b)
}

// ApplyScales sets what differs between from and to as to has it, and leaves the rest as it is now: undo of
// ⌥I turns the scale back over without taking back a pane's height dragged since.
func (c *Chart) ApplyScales(from, to ScaleState) {
	if from.mode != to.mode {
		c.mode = to.mode
	}
	if from.inverted != to.inverted {
		c.inverted = to.inverted
	}
	if !from.samePrice(to) || from.mode != to.mode {
		c.auto, c.manual, c.manualLog = to.auto, nil, to.manualLog
		if to.hasManual {
			r := to.manual
			c.manual = &r
		}
		if c.drag.axis == &c.priceAxis {
			c.drag = axisDrag{} // it has the old range
		}
	}
	owners := map[string]bool{}
	for o := range from.panes {
		owners[o] = true
	}
	for o := range to.panes {
		owners[o] = true
	}
	for o := range owners {
		fp, fok := from.panes[o]
		tp, tok := to.panes[o]
		if fok == tok && fp == tp && from.paneRange[o] == to.paneRange[o] {
			continue
		}
		if !tok {
			delete(c.modes.panes, o)
			continue
		}
		if r, ok := to.paneRange[o]; ok {
			tp.manual = &r
		}
		if c.modes.panes == nil {
			c.modes.panes = map[string]*paneScale{}
		}
		c.modes.panes[o] = &tp
	}
	if !slices.Equal(from.weights, to.weights) || !slices.Equal(from.owners, to.owners) {
		c.paneW, c.paneWOwn = slices.Clone(to.weights), slices.Clone(to.owners)
	}
	c.modes.ver++
}
