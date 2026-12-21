package shell

import (
	"image"
	"strconv"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/state"
)

// The bottom bar's lengths in dp, measured on tradingview.com's .chart-controls-bar (measurements file,
// section 9.1). Its buttons have the header's fill under the pointer: barInset inside the box with corners
// of barRadius.
const (
	// bottomLine is the line of the page colour over the bar; the rest of bottomBarHeight is the bar.
	bottomLine = 1
	// The first tab starts bottomLeft after the bar's left edge and the clock ends bottomRight before its
	// right edge. A tab and the clock have bottomPad at each side of their text.
	bottomLeft  = 8
	bottomRight = 4
	bottomPad   = 6
	// bottomSlack is the least room between the tabs and the clock: with less, the tabs are one button
	// with a menu.
	bottomSlack = 4
	// The menu's button has its name and, in a box of moreChevronBox, the header's chevron.
	moreChevronBox = 24
	// The bar's menus are bottomMenuGap over their buttons.
	bottomMenuGap = 2
	// After the tabs come a line of sepWidth, sepHeight high, with sepGap at each side, and the Go to
	// button, a square as high as the bar with its icon in the middle.
	sepGap, sepWidth, sepHeight = 4, 1, 22
	goToButton                  = 38
	goToIconSize                = 18
)

// The names of the clock's button and of the tabs' menu button: tradingview.com's.
const (
	clockName      = "Timezone"
	moreRangesName = "Date Range"
)

// The clock's menu: the two time zones the time axis has.
const (
	zoneUTC = iota
	zoneLocal
)

// localZoneName is the local time's row, after its offset in the form of tradingview.com's rows, which
// are a zone's offset and a city: "(UTC+5:30) Kolkata". The shell doesn't know the city.
const localZoneName = "Local time"

// bottomBar is the bar under the chart: the range tabs and Go to at its left, and the clock, the session's button
// and ADJ at its right.
// tradingview.com has nothing for the price scale in it: A and L are at the foot of the price axis
// (scaletoggles.go).
type bottomBar struct {
	tabs []kit.Area // one for each of rangeTabs
	// goTo is the button after the tabs (goto.go). A bar too narrow for the tabs has it as the last row
	// of rangeMenu, after a line.
	goTo kit.Area
	// more is the button that has the ranges in rangeMenu while the bar is too narrow for the tabs.
	more      kit.Area
	rangeMenu kit.Menu
	clock     kit.Area
	zoneMenu  kit.Menu
	adj       adjButton  // ADJ or TRD, the last thing in the bar (adj.go)
	sess      sessButton // RTH or ETH, after the clock (sessionbutton.go)
	widths    []int      // the tabs', in px, of the last layout
	// hidden is which tabs the history of the symbol on screen doesn't reach (history.go), allTf the
	// interval All goes to, and menuOf the tab of each of rangeMenu's rows, which are the tabs that show.
	hidden []bool
	allTf  string
	menuOf []int
	// text is what the clock says, made anew only when shown, the second it was made in, changes. wide is
	// how wide the clock is with seconds, in px, for wideOf.
	text   string
	shown  clockKey
	wide   int
	wideOf wideKey
	// wake is the command that asks for the clock's next frame, at wakeAt: kept, so that a frame doesn't
	// make it anew.
	wake   input.Command
	wakeAt time.Time
}

// wideKey is what the clock's width with seconds comes from.
type wideKey struct {
	offset int
	perSp  float32
	theme  *kit.Theme
}

// clockKey is what the clock's text comes from: the second, the zone's offset and whether seconds show.
type clockKey struct {
	second int64
	offset int
	live   bool
}

// init makes the bar's buttons and menus, once.
func (b *bottomBar) init() {
	if b.tabs != nil {
		return
	}
	b.tabs, b.widths, b.hidden = make([]kit.Area, len(rangeTabs)), make([]int, len(rangeTabs)), make([]bool, len(rangeTabs))
	for i, t := range rangeTabs {
		b.tabs[i].Label, b.tabs[i].Tip = t.Label, kit.Tip{Name: t.Words, Side: kit.Above}
	}
	b.rangeMenu.Gap = bottomMenuGap
	b.goTo.Label, b.goTo.Tip = goToName, kit.Tip{Name: goToName, Keys: goToKeys, Side: kit.Above}
	b.more.Label = moreRangesName
	b.clock.Label, b.clock.Tip = clockName, kit.Tip{Name: clockName, Side: kit.Above}
	b.zoneMenu.Items = []kit.MenuItem{zoneUTC: {Label: "UTC"}, zoneLocal: {}}
	b.zoneMenu.Ticks, b.zoneMenu.Gap = true, bottomMenuGap
}

// zoneLabel is a time's zone as tradingview.com's clock says it: "UTC", "UTC+5:30", "UTC-8".
func zoneLabel(t time.Time) string {
	_, off := t.Zone()
	if off == 0 {
		return "UTC"
	}
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	s := "UTC" + sign + strconv.Itoa(off/3600)
	if m := off % 3600 / 60; m != 0 {
		s += ":" + strconv.Itoa(m/10) + strconv.Itoa(m%10)
	}
	return s
}

// clockText is what the clock says at now, in now's zone: the time, with its seconds or without, and the
// zone.
func clockText(now time.Time, seconds bool) string {
	form := "15:04"
	if seconds {
		form = "15:04:05"
	}
	return now.Format(form) + " " + zoneLabel(now)
}

// isLive is whether the chart changes by itself from second to second: its countdown shows, as of its
// last layout, or its feed streams. The clock shows seconds only then.
func (s *Shell) isLive() bool {
	l := &s.live
	return s.chart.Counting() || l.feed != nil && l.stateSeen && l.state == live.Streaming
}

// setUTC writes whether the chart on screen and the clock show UTC instead of the local time. The zone is one of
// the chart's settings (H4): it goes to the chart's own look when it differs from settings.utc, which is the
// default and what today's browser version reads. A state with charts and no zone saved gets settings.utc at
// this first change, with the zone it has been showing.
func (s *Shell) setUTC(on bool) {
	if d := &s.chartSettings; d.slot == s.slot {
		d.zonePicked(on) // the Settings dialog's zone too, while it is open
	}
	s.update(func(st *state.State) {
		base := settingsLookOf(st).UTC
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		if st.Settings.UTC == nil {
			st.Settings.UTC = &base
		}
		s.editPane(st, s.shown.Pane, func(p *state.Pane) {
			l := &state.Look{}
			if p.Look != nil {
				l = state.CloneLook(p.Look)
			}
			l.UTC = nil
			if on != base {
				l.UTC = &on
			}
			p.Look = l
			if lookEmpty(l) {
				p.Look = nil
			}
		})
	})
}

// toggleZoneMenu opens the clock's menu over the clock, or closes it. tradingview.com's lists the world's
// time zones; this one has the two the time axis can show, the current one ticked.
func (s *Shell) toggleZoneMenu() {
	b := &s.bottom
	if b.zoneMenu.IsOpen(&s.host) {
		b.zoneMenu.Close(&s.host)
		return
	}
	s.markZones()
	b.zoneMenu.Open(&s.host, &b.clock.Button)
}

// markZones names the local time's row with its offset now and ticks the zone the settings have.
func (s *Shell) markZones() {
	items := s.bottom.zoneMenu.Items
	if local := "(" + zoneLabel(s.cfg.Now()) + ") " + localZoneName; items[zoneLocal].Label != local {
		items[zoneLocal].Label = local
	}
	items[zoneUTC].Checked, items[zoneLocal].Checked = s.shown.UTC, !s.shown.UTC
}

// followHistory hides the tabs that the history of the symbol on screen doesn't reach and puts All on the
// interval that fits it, in its tooltip too, as tradingview.com does. The menu of a narrow bar gets a row
// for each tab that shows, the marked one as the picked row.
func (s *Shell) followHistory() {
	b := &s.bottom
	// While the narrow bar's menu is open its rows stay: what was learned shows when it has closed.
	if b.menuOf != nil && b.rangeMenu.IsOpen(&s.host) {
		for row, i := range b.menuOf {
			b.rangeMenu.Items[row].Picked = s.ranges.active == &rangeTabs[i]
		}
		return
	}
	h, now := s.historyOf(), s.zoneNow()
	changed := b.menuOf == nil
	for i := range rangeTabs {
		t := &rangeTabs[i]
		if hide := !h.shows(t, now); hide != b.hidden[i] {
			b.hidden[i], changed = hide, true
		}
		if t.isAll() {
			if tf := h.allTf(now); tf != b.allTf {
				b.allTf, changed = tf, true
				b.tabs[i].Tip = kit.Tip{Name: allWords(tf), Side: kit.Above}
			}
		}
	}
	if changed {
		b.menuOf, b.rangeMenu.Items = b.menuOf[:0], b.rangeMenu.Items[:0]
		for i := range rangeTabs {
			if !b.hidden[i] {
				b.menuOf = append(b.menuOf, i)
				b.rangeMenu.Items = append(b.rangeMenu.Items, kit.MenuItem{Label: b.tabs[i].Tip.Name})
			}
		}
		b.rangeMenu.Items = append(b.rangeMenu.Items, kit.MenuItem{}, kit.MenuItem{Label: goToMenuRow})
	}
	for row, i := range b.menuOf {
		b.rangeMenu.Items[row].Picked = s.ranges.active == &rangeTabs[i]
	}
}

// allWords is All's tooltip when it goes to tf: tradingview.com's "All data in 1 week intervals".
func allWords(tf string) string { return "All data in " + tfName(tf) + " intervals" }

// toggleRangeMenu opens the menu of the ranges over its button, or closes it.
func (s *Shell) toggleRangeMenu() {
	b := &s.bottom
	if b.rangeMenu.IsOpen(&s.host) {
		b.rangeMenu.Close(&s.host)
		return
	}
	b.rangeMenu.Open(&s.host, &b.more.Button)
}

// bottomBarEvents does what the clicks on the bar and the picks in its menus ask for. It runs before the
// chart is laid out, so that the frame shows the range that was chosen.
func (s *Shell) bottomBarEvents(gtx layout.Context) {
	b := &s.bottom
	b.init()
	var picked *rangeTab
	for i := range b.tabs {
		for b.tabs[i].Clicked(gtx) {
			picked = &rangeTabs[i]
		}
	}
	for b.more.Clicked(gtx) {
		s.toggleRangeMenu()
	}
	if row, ok := b.rangeMenu.Picked(gtx); ok {
		if row < len(b.menuOf) {
			picked = &rangeTabs[b.menuOf[row]]
		} else {
			s.openGoTo() // the row after the line
		}
	}
	for b.goTo.Clicked(gtx) {
		s.openGoTo()
	}
	if picked != nil {
		s.pickRange(picked)
	}
	s.followHistory()
	for b.clock.Clicked(gtx) {
		s.toggleZoneMenu()
	}
	if i, ok := b.zoneMenu.Picked(gtx); ok {
		if utc := i == zoneUTC; utc != s.shown.UTC {
			s.setUTC(utc)
		}
	}
	// A browser tab may change the zone while the menu is open.
	if b.zoneMenu.IsOpen(&s.host) {
		s.markZones()
	}
	s.followZone()
	s.sessEvents(gtx)
	s.adjEvents(gtx)
}

// zoneShift is by how much the times of d's bars are moved for the zone the chart shows now: the local
// zone's offset now for bars within the day, and nothing for longer bars and in UTC (scale.Shift).
func (s *Shell) zoneShift(d *chart.Data) int64 {
	if s.shown.UTC {
		return 0
	}
	return scale.Shift(d.Time.TimeVisible, s.cfg.Now())
}

// followZone moves the bars on screen when the local zone's offset isn't the one they were loaded with:
// the clock has gone over a change to or from daylight saving time, and the chart goes with it.
func (s *Shell) followZone() {
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.loadComing() {
		return
	}
	if shift := s.zoneShift(d); shift != d.Shift {
		s.chart.SetShift(shift)
	}
}

// layoutBottomBar draws the bar in r, after the chart has been laid out: the clock goes by whether the
// chart is live, and the marked tab by where the chart's time scale is.
//
// The clock is the one thing in the shell that changes with time alone. It asks for a frame at the next
// whole second while the chart is live, when the chart's countdown asks for the same one, and at the next
// whole minute otherwise.
func (s *Shell) layoutBottomBar(gtx layout.Context, r image.Rectangle) {
	b, th := &s.bottom, s.th
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	dp := gtx.Dp
	line := min(dp(bottomLine), r.Dy())
	paint.FillShape(gtx.Ops, th.Page, clip.Rect{Max: image.Pt(r.Dx(), line)}.Op())
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Min: image.Pt(0, line), Max: r.Size()}.Op())
	height := r.Dy() - line
	if height <= 0 {
		return
	}
	defer op.Offset(image.Pt(0, line)).Push(gtx.Ops).Pop()
	cols := headerColoursOf(th.Name)
	at := func(x int, draw func()) {
		t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		draw()
		t.Pop()
	}

	// The clock, at the right.
	live, now := s.isLive(), s.zoneNow()
	if at, ok := s.replayClock(); ok {
		live, now = false, at
	}
	_, offset := now.Zone()
	if key := (clockKey{now.Unix(), offset, live}); key != b.shown || b.text == "" {
		b.shown, b.text = key, clockText(now, live)
	}
	text := b.text
	clockW := th.MeasureFigures(gtx, text, kit.Roomy) + 2*dp(bottomPad)
	// After the clock come the session's button, where the chart has one, and ADJ, where the symbol has
	// dividends, with adjGap before it (measurements 48: the clock ends where the session's button starts, and
	// 9 are before ADJ; without either the clock is the last thing in the bar).
	sessW, adjW := s.sessWidth(gtx), s.adjWidth(gtx)
	if adjW > 0 {
		adjW += dp(adjGap)
	}
	adjW += sessW // what is after the clock
	clockX := r.Dx() - dp(bottomRight) - adjW - clockW
	tick := time.Minute
	if live {
		tick = time.Second
	}
	if at := gtx.Now.Truncate(tick).Add(tick); b.wake == nil || !at.Equal(b.wakeAt) {
		b.wake, b.wakeAt = op.InvalidateCmd{At: at}, at
	}
	gtx.Execute(b.wake)
	// The tabs give way by the clock's width with seconds, as if it always had them: the bar doesn't
	// change its form when the chart goes live.
	if key := (wideKey{offset, gtx.Metric.PxPerSp, th}); key != b.wideOf || b.wide == 0 {
		b.wideOf, b.wide = key, th.MeasureFigures(gtx, clockText(now, true), kit.Roomy)+2*dp(bottomPad)
	}
	tabsEnd := r.Dx() - dp(bottomRight) - adjW - b.wide

	// The tabs, at the left, or their menu's button when the tabs would come too near the clock.
	tabsW := 0
	for i := range b.tabs {
		if b.hidden[i] {
			continue
		}
		b.widths[i] = th.Measure(gtx, b.tabs[i].Label, kit.Roomy).X + 2*dp(bottomPad)
		tabsW += b.widths[i]
	}
	x := dp(bottomLeft)
	goW := 2*dp(sepGap) + dp(sepWidth) + dp(goToButton)
	if collapsed := x+tabsW+goW+dp(bottomSlack) > tabsEnd; !collapsed {
		if b.rangeMenu.IsOpen(&s.host) {
			b.rangeMenu.Close(&s.host)
		}
		for i := range b.tabs {
			if b.hidden[i] {
				continue
			}
			a, w := &b.tabs[i], b.widths[i]
			a.On = s.ranges.active == &rangeTabs[i]
			at(x, func() {
				box := image.Rect(0, 0, w, height)
				barFill(gtx, th, box, a, a.On, cols)
				barLabel(gtx, th, box, a.Label)
				a.Layout(gtx, th, box.Size(), barRadius)
			})
			x += w
		}
		// The line and Go to.
		x += dp(sepGap)
		paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(x, (height-dp(sepHeight))/2), Max: image.Pt(x+dp(sepWidth), (height+dp(sepHeight))/2)}.Op())
		x += dp(sepWidth) + dp(sepGap)
		at(x, func() {
			box := image.Rect(0, 0, dp(goToButton), height)
			barFill(gtx, th, box, &b.goTo, false, cols)
			off := op.Offset(image.Pt((box.Dx()-dp(goToIconSize))/2, (box.Dy()-dp(goToIconSize))/2)).Push(gtx.Ops)
			icons.Calendar.Draw(gtx, goToIconSize, th.Text)
			off.Pop()
			b.goTo.Layout(gtx, th, box.Size(), barRadius)
		})
	} else {
		name := th.Measure(gtx, moreRangesName, kit.Roomy)
		w := dp(bottomPad) + name.X + dp(moreChevronBox) + dp(bottomPad)
		b.more.Open = b.rangeMenu.IsOpen(&s.host)
		at(x, func() {
			// What of the button is left of the clock; narrower than that, the window shows no more.
			defer clip.Rect{Max: image.Pt(max(0, clockX-x), height)}.Push(gtx.Ops).Pop()
			box := image.Rect(0, 0, w, height)
			barFill(gtx, th, box, &b.more, false, cols)
			barLabel(gtx, th, image.Rect(dp(bottomPad), 0, dp(bottomPad)+name.X, height), moreRangesName)
			chevron(gtx, image.Rect(dp(bottomPad)+name.X, 0, dp(bottomPad)+name.X+dp(moreChevronBox), height), b.more.Open, th.Text)
			b.more.Layout(gtx, th, box.Size(), barRadius)
		})
	}

	b.clock.Open = b.zoneMenu.IsOpen(&s.host)
	// The replay bar's exit sits right over the clock: while it shows, the tip goes left of the clock, in the
	// bottom bar's row, so it never covers the exit however wide the clock's text is.
	b.clock.Tip.Side = kit.Above
	if !s.rp.bar.rect.Empty() {
		b.clock.Tip.Side = kit.LeftOf
	}
	at(clockX, func() {
		box := image.Rect(0, 0, clockW, height)
		barFill(gtx, th, box, &b.clock, false, cols)
		lineH := th.Measure(gtx, "", kit.Roomy).Y
		t := op.Offset(image.Pt(dp(bottomPad), (height-lineH)/2)).Push(gtx.Ops)
		th.Figures(gtx, text, kit.Roomy, th.Text, -1, th.Text)
		t.Pop()
		b.clock.Layout(gtx, th, box.Size(), barRadius)
	})
	at(clockX+clockW, func() { s.layoutSess(gtx, height, cols) })
	if w := s.adjWidth(gtx); w > 0 {
		at(r.Dx()-dp(bottomRight)-w, func() { s.layoutAdj(gtx, height, cols) })
	}
}
