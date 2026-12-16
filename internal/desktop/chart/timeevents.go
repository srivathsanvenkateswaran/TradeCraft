package chart

import (
	"image"
	"image/color"
	"slices"
)

// TimeEvent is an event on the time scale of the price pane: earnings, a dividend, a split, an economic release or
// news, at a bar's time. Kind says which; Letter is what its mark shows, and Title and Detail what its card says.
// The chart keeps them; drawing them, their cards and what a click on one does come with the events' own pull
// request, in this file.
type TimeEvent struct {
	Time                        int64
	Kind, Letter, Title, Detail string
	Color                       color.NRGBA
}

// timeEventState is the chart's time events.
type timeEventState struct {
	events []TimeEvent
	shown  []TimeEvent // see shownTimeEvents
}

// SetTimeEvents replaces the chart's time events.
func (c *Chart) SetTimeEvents(ev []TimeEvent) { c.timeEvents.events = slices.Clone(ev) }

// TimeEventHover is the time event under the pointer, with where its mark is in the chart's local device pixels,
// for the app's card. There is none until the events are drawn.
func (c *Chart) TimeEventHover() (TimeEvent, image.Rectangle, bool) {
	return TimeEvent{}, image.Rectangle{}, false
}

// shownTimeEvents is the time events that can be shown: in a replay, those up to the cut.
func (c *Chart) shownTimeEvents() []TimeEvent {
	s := &c.timeEvents
	s.shown = s.shown[:0]
	for _, e := range s.events {
		if !c.afterCut(e.Time) {
			s.shown = append(s.shown, e)
		}
	}
	return s.shown
}
