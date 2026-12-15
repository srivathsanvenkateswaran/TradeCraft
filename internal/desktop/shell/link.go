package shell

import (
	"strconv"
	"strings"
	"sync"
)

// Link carries sync between the shells of one process: the desktop's tabs (H6). Tabs with the same colour
// tag form a group, and what the group's switches name (symbol, interval, date range, time) goes from the
// active chart of one of its tabs to the active chart of every other, in any window. The crosshair across
// windows is a setting of its own, for every shown tab whatever its tag.
//
// Its methods are safe on any goroutine. A shell takes what arrived in its next frame, which publish asks
// for; a hidden tab's shell takes it when it is shown, the last of each kind only. The page has no link.
type Link struct {
	mu   sync.Mutex
	subs map[*Shell]struct{}
	// last is the last symbol, interval and date range each colour's group was told. A tab's shell is made
	// when the tab is first shown, so a tagged tab that wasn't shown yet takes them when it joins.
	last map[string]*[linkKinds]*linkEvent
}

// NewLink makes the link of a process.
func NewLink() *Link {
	return &Link{subs: map[*Shell]struct{}{}, last: map[string]*[linkKinds]*linkEvent{}}
}

// linkKind is what a linkEvent carries.
type linkKind uint8

const (
	linkSymbol linkKind = iota
	linkInterval
	linkRange
	linkTime
	linkCross
	linkKinds
)

// linkCrosshair is a crosshair on a chart of another tab.
type linkCrosshair struct {
	T      int64
	Price  float64
	Symbol string
}

// linkEvent is one thing a tab did that others follow.
type linkEvent struct {
	Kind     linkKind
	From     *Shell // the sender, for publish alone: what the link and the other shells keep has none
	Color    string // the sender's tag; "" for the crosshair across windows, which every shown tab takes
	Symbol   string
	Interval string
	Range    string         // a range tab's label, or a time or range of Go to as "from:to" in seconds, to 0 for a time
	Time     int64          // the clicked moment, for time sync (P: the Time switch's tooltip and a user's guide, 33.6)
	Cross    *linkCrosshair // nil hides
}

// join makes s, a tab with the colour tag color, one of the link's shells. It gets what its colour's group
// was told last, to take in its first frame as if it had been there, by the group's switches as they are
// then: the symbol, the interval and the date range, not a clicked moment or a crosshair.
func (l *Link) join(s *Shell, color string) (leave func()) {
	l.mu.Lock()
	l.subs[s] = struct{}{}
	var missed []linkEvent
	if last := l.last[color]; color != "" && last != nil {
		for _, k := range []linkKind{linkSymbol, linkInterval, linkRange} {
			if e := last[k]; e != nil {
				missed = append(missed, *e)
			}
		}
	}
	l.mu.Unlock()
	for _, e := range missed {
		s.link.mu.Lock()
		s.link.inbox[e.Kind] = &e
		s.link.mu.Unlock()
	}
	return func() {
		l.mu.Lock()
		delete(l.subs, s)
		l.mu.Unlock()
	}
}

// publish hands e to every shell but the one it came from. Nothing comes back to that one.
func (l *Link) publish(e linkEvent) {
	l.mu.Lock()
	if e.Color != "" && e.Kind != linkCross && e.Kind != linkTime {
		if l.last[e.Color] == nil {
			l.last[e.Color] = &[linkKinds]*linkEvent{}
		}
		kept := e
		kept.From = nil // the link would keep the shell, with all its bars, after its tab has closed
		l.last[e.Color][e.Kind] = &kept
	}
	to := make([]*Shell, 0, len(l.subs))
	for s := range l.subs {
		if s != e.From {
			to = append(to, s)
		}
	}
	l.mu.Unlock()
	e.From = nil // as above: a hidden tab keeps the event until it is shown
	for _, s := range to {
		s.linkArrived(e)
	}
}

// linked is the shell's side of the link. mu guards color and inbox; the rest is the frame's goroutine's.
type linked struct {
	leave func()

	mu    sync.Mutex
	color string
	inbox [linkKinds]*linkEvent // the last event of each kind that hasn't been taken

	applying bool           // an event of the link is being applied: what it changes isn't published again
	cross    *linkCrosshair // the crosshair another tab shows, nil for none
	sentAt   linkCrosshair  // the crosshair last published
	sent     bool
}

// SetLinkColor gives the shell's tab its colour tag's name, "" for none. It may be called on any goroutine.
func (s *Shell) SetLinkColor(color string) {
	s.link.mu.Lock()
	s.link.color = color
	s.link.mu.Unlock()
}

// linkColor is the tab's tag.
func (s *Shell) linkColor() string {
	s.link.mu.Lock()
	defer s.link.mu.Unlock()
	return s.link.color
}

// linkSwitches is what the tab's group follows: its colour's switches in the preferences. A tab without a
// tag follows nothing.
func (s *Shell) linkSwitches() (color string, on LinkPrefs) {
	color = s.linkColor()
	if s.cfg.Link == nil || color == "" {
		return "", LinkPrefs{}
	}
	s.prefs.view(func(p *Prefs) { on = p.Links[color] })
	return color, on
}

// crossWindows is whether the crosshair goes across windows: the desktop's setting, on unless it was
// switched off (P: TradingView Desktop's default wasn't seen).
func (s *Shell) crossWindows() bool {
	if s.cfg.Link == nil {
		return false
	}
	on := true
	s.prefs.view(func(p *Prefs) {
		if p.CrosshairAcrossWindows != nil {
			on = *p.CrosshairAcrossWindows
		}
	})
	return on
}

// linkArrived keeps e for the shell's next frame, which it asks for. A hidden tab's shell isn't shown a
// crosshair, and gets its frame when it is shown.
func (s *Shell) linkArrived(e linkEvent) {
	if e.Kind == linkCross && s.tab.hidden.Load() {
		return
	}
	s.link.mu.Lock()
	s.link.inbox[e.Kind] = &e
	s.link.mu.Unlock()
	s.cfg.Wake()
}

// linkSend publishes what the active chart of this tab did, when the tab has a tag whose switch for it is on.
// What the link itself made the tab do isn't published.
func (s *Shell) linkSend(e linkEvent) {
	if s.cfg.Link == nil || s.link.applying || s.slot != s.cur() {
		return
	}
	color, on := s.linkSwitches()
	switch e.Kind {
	case linkSymbol:
		if !on.Symbol {
			return
		}
	case linkInterval:
		if !on.Interval {
			return
		}
	case linkRange:
		if !on.DateRange {
			return
		}
	case linkTime:
		if !on.Time {
			return
		}
	}
	e.From, e.Color = s, color
	s.cfg.Link.publish(e)
}

// linkCrossSend tells the other tabs where the pointer's crosshair is on a chart of this one, or that it has
// gone, when that changed since the last time.
func (s *Shell) linkCrossSend(src *slot, t int64, price float64) {
	l := &s.link
	if s.cfg.Link == nil {
		return
	}
	if src == nil || !s.crossWindows() {
		if l.sent {
			l.sent = false
			s.cfg.Link.publish(linkEvent{Kind: linkCross, From: s})
		}
		return
	}
	at := linkCrosshair{T: t, Price: price, Symbol: src.shown.Symbol}
	if l.sent && at == l.sentAt {
		return
	}
	l.sent, l.sentAt = true, at
	s.cfg.Link.publish(linkEvent{Kind: linkCross, From: s, Cross: &at})
}

// takeLink applies what arrived since the last frame, each through the shell's own sync, so that the tab's
// sync in its layout goes on from the active chart. An event of a group the tab isn't in, or whose switch is
// off by now, is dropped.
func (s *Shell) takeLink() {
	if s.cfg.Link == nil {
		return
	}
	l := &s.link
	l.mu.Lock()
	inbox := l.inbox
	l.inbox = [linkKinds]*linkEvent{}
	l.mu.Unlock()
	color, on := s.linkSwitches()
	l.applying = true
	defer func() { l.applying = false }()
	for _, e := range inbox {
		if e == nil {
			continue
		}
		if e.Kind == linkCross {
			l.cross = nil
			if e.Cross != nil && s.crossWindows() {
				l.cross = e.Cross
			}
			continue
		}
		if color == "" || e.Color != color {
			continue
		}
		switch e.Kind {
		case linkSymbol:
			if on.Symbol && e.Symbol != "" && e.Symbol != s.shown.Symbol {
				s.syncSymbol(e.Symbol)
			}
		case linkInterval:
			if on.Interval && e.Interval != "" && e.Interval != s.shown.TF {
				s.syncInterval(e.Interval)
			}
		case linkRange:
			if on.DateRange {
				s.linkRangeApply(e.Range)
			}
		case linkTime:
			if on.Time {
				for _, sl := range s.slots {
					at := e.Time
					sl.timeAt, sl.timeKey, sl.timeLinked = &at, loadKey{sl.shown.Symbol, sl.shown.TF}, true
				}
			}
		}
	}
}

// linkRangeOf is a Go to time or range as the link carries it.
func linkRangeOf(w goToWait) string {
	to := int64(0)
	if w.ranged {
		to = w.to
	}
	return strconv.FormatInt(w.from, 10) + ":" + strconv.FormatInt(to, 10)
}

// linkRangeApply shows the date range another tab chose: a range tab by its label, or a time or range of Go
// to.
func (s *Shell) linkRangeApply(r string) {
	for i := range rangeTabs {
		if rangeTabs[i].Label == r {
			s.pickRange(&rangeTabs[i])
			return
		}
	}
	a, b, ok := strings.Cut(r, ":") // a time before 1970 is negative, so the two aren't joined with "-"
	from, err1 := strconv.ParseInt(a, 10, 64)
	to, err2 := strconv.ParseInt(b, 10, 64)
	if !ok || err1 != nil || err2 != nil {
		return
	}
	s.goToCharts(goToWait{ranged: to != 0, from: from, to: to})
}

// linkCrosshairs is syncCrosshair's part of the link. It tells the other tabs the pointer's crosshair on a
// chart of this tab: src with its time and price when the layout's crosshair switch found one, else the
// chart under the pointer, which the switch being off doesn't hide from other windows.
func (s *Shell) linkCrosshairs(src *slot, t int64, price float64) {
	if s.cfg.Link == nil {
		return
	}
	if src == nil {
		for _, sl := range s.slots {
			if s.hidden(sl) {
				continue
			}
			if at, p, ok := sl.chart.CrosshairAt(); ok {
				src, t, price = sl, at, p
				break
			}
		}
	}
	s.linkCrossSend(src, t, price)
}

// linkCrossGone tells the other tabs that this tab's crosshair is gone, when it had told them one: the tab
// is hidden or closed, and no frame of it will say so.
func (s *Shell) linkCrossGone() {
	if s.cfg.Link == nil || !s.link.sent {
		return
	}
	s.link.sent = false
	s.cfg.Link.publish(linkEvent{Kind: linkCross, From: s})
}
