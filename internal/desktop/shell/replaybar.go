package shell

import (
	"image"
	"strconv"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/replay"
)

// The header's Replay button and the replay toolbar.
//
// The button is measured (measurements 2, row 8, and 31.1): 90.2 × 38 with the icon's box of 28 five in, the
// label "Replay" four after it and ten before the right edge, as the Indicators button; its tooltip is "Bar
// replay". Everything else here is (P) until measurements [A] read the toolbar signed in: its place (a row
// under the charts, over the bottom bar), its height, its buttons and their order, menus, labels and
// tooltips, and how the button is marked while replaying.

// The toolbar's lengths in dp (P).
const (
	replayBarHeight = 39 // a line of the page colour and the row, as the bottom bar
	replayButton    = 38 // an icon button, as high as the row
	replayIcon      = 28
	replayPad       = 8  // at each side of a labelled button's text
	replayLeft      = 8  // before the first button, after the last
	replayMenuGap   = 2  // between a menu and its button, as the bottom bar's
	replayChevron   = 16 // the room for a menu button's chevron
)

// The header button's words, measured (31.1), and the toolbar's (P).
const (
	replayLabel       = "Replay"
	replayTip         = "Bar replay"
	selectBarLabel    = "Select bar"
	selectDateLabel   = "Select date…"
	firstDateLabel    = "Select first available date"
	randomBarLabel    = "Random bar"
	jumpToRealTime    = "Jump to real-time"
	autoStepLabel     = "Auto"
	allChartsLabel    = "All charts"
	currentChartLabel = "Current chart"
)

// The keys (H3, measured in section 31.7): ⇧↓ plays and pauses, ⇧→ steps forward. Nothing steps back.
var (
	playKeys    = kit.Shortcut{Mods: key.ModShift, Key: "↓"}
	forwardKeys = kit.Shortcut{Mods: key.ModShift, Key: "→"}
)

// The start menu's rows.
const (
	startBar = iota
	startDate
	startFirst
	startRandom
)

// replayBar is the toolbar's buttons and menus.
type replayBar struct {
	start, play, forward, speed, step, mode, realtime, exit kit.Area
	startMenu, speedMenu, stepMenu, modeMenu                kit.Menu
	// steps is the interval of each of stepMenu's rows, "" for Auto.
	steps []string
	rect  image.Rectangle // where the toolbar was laid out last, in px of the window
}

// initReplayBar registers the header's button and the keys, and sets the menus up.
func (s *Shell) initReplayBar() {
	b := &s.rp.bar
	b.startMenu.Items = []kit.MenuItem{
		startBar: {Label: selectBarLabel}, startDate: {Label: selectDateLabel},
		startFirst: {Label: firstDateLabel}, startRandom: {Label: randomBarLabel},
	}
	for _, m := range [...]*kit.Menu{&b.startMenu, &b.speedMenu, &b.stepMenu, &b.modeMenu} {
		m.Gap = replayMenuGap
	}
	b.speedMenu.Ticks, b.stepMenu.Ticks, b.modeMenu.Ticks = true, true, true
	b.modeMenu.Items = []kit.MenuItem{{Label: currentChartLabel}, {Label: allChartsLabel}}
	b.start.Tip = kit.Tip{Name: "Choose where the replay starts"}
	b.forward.Tip = kit.Tip{Name: "Forward", Keys: forwardKeys}
	b.speed.Tip = kit.Tip{Name: "Replay speed"}
	b.step.Tip = kit.Tip{Name: "Update interval"}
	b.mode.Tip = kit.Tip{Name: "Charts that replay"}
	b.realtime.Tip = kit.Tip{Name: jumpToRealTime}
	b.exit.Tip = kit.Tip{Name: "Exit replay"}
	s.addHeaderItem(headerItem{
		ID: "replay", Group: afterIndicators, Order: 20, Separated: true,
		Width:  s.replayButtonWidth,
		Layout: s.layoutReplayButton,
	})
	on := func() bool { return s.rp.has }
	s.addBinding(binding{Name: key.NameDownArrow, Mods: key.ModShift, Web: true, When: on, Do: s.togglePlay})
	s.addBinding(binding{Name: key.NameRightArrow, Mods: key.ModShift, Web: true, When: on, Do: s.stepForward})
	s.initSelectDate()
}

// replayButtonWidth is the header button's width: with its label, or the icon's square when narrow.
func (s *Shell) replayButtonWidth(gtx layout.Context, narrow bool) int {
	dp := gtx.Dp
	if narrow {
		return dp(undoButtonWidth)
	}
	return dp(indsLeft) + dp(indsIcon) + dp(indsGap) + s.th.Measure(gtx, replayLabel, kit.Roomy).X + dp(indsRight)
}

// layoutReplayButton draws the header's Replay button, marked while in replay mode (P: the active button's
// fill, and the icon and label in the accent colour).
func (s *Shell) layoutReplayButton(gtx layout.Context, r image.Rectangle, narrow bool) {
	a, th, dp := &s.rp.button, s.th, gtx.Dp
	for a.Clicked(gtx) {
		s.startReplay()
		gtx.Execute(op.InvalidateCmd{})
	}
	a.Label, a.Tip = replayLabel, kit.Tip{Name: replayTip}
	box := image.Rectangle{Max: r.Size()}
	on := s.rp.on
	barFill(gtx, th, box, a, on, headerColoursOf(th.Name))
	col := th.Text
	if on {
		col = th.Accent
	}
	x := dp(indsLeft)
	if narrow {
		x = (box.Dx() - dp(indsIcon)) / 2
	}
	t := op.Offset(image.Pt(x, (box.Dy()-dp(indsIcon))/2)).Push(gtx.Ops)
	icons.Replay.Draw(gtx, indsIcon, col)
	t.Pop()
	if !narrow {
		lx := dp(indsLeft) + dp(indsIcon) + dp(indsGap)
		size := th.Measure(gtx, replayLabel, kit.Roomy)
		t := op.Offset(image.Pt(lx, (box.Dy()-size.Y)/2)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: size}
		th.Label(lgtx, replayLabel, kit.Roomy, col)
		t.Pop()
	}
	a.Layout(gtx, th, box.Size(), barRadius)
}

// placeReplayBar takes the toolbar's row from the bottom of the charts' region while in replay mode.
func (s *Shell) placeReplayBar(gtx layout.Context) {
	b := &s.rp.bar
	b.rect = image.Rectangle{}
	if !s.rp.on {
		return
	}
	r := &s.regions
	h := min(gtx.Dp(replayBarHeight), r.chart.Dy())
	b.rect = image.Rect(r.chart.Min.X, r.chart.Max.Y-h, r.chart.Max.X, r.chart.Max.Y)
	r.chart.Max.Y -= h
}

// speedLabel is a speed as the speed button and menu write it (P): "1x", "0.5x".
func speedLabel(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "x" }

// closeReplayMenus closes the toolbar's menus and the Select date dialog.
func (s *Shell) closeReplayMenus() {
	b := &s.rp.bar
	for _, m := range [...]*kit.Menu{&b.startMenu, &b.speedMenu, &b.stepMenu, &b.modeMenu} {
		m.Close(&s.host)
	}
	s.rp.date.dialog.Close(&s.host)
}

// toggleMenu opens m under a, or closes it.
func (s *Shell) toggleMenu(m *kit.Menu, a *kit.Area) {
	if m.IsOpen(&s.host) {
		m.Close(&s.host)
		return
	}
	m.Open(&s.host, &a.Button)
}

// replayMenuItems sets the speed, update interval and mode menus' rows to what they offer now: the speeds
// with the one in use ticked; Auto first (P), then the update intervals that divide every replaying chart's
// interval (from TradingView's help pages, section 33.8), the chosen one ticked; and the two modes.
func (s *Shell) replayMenuItems() {
	rp, b := &s.rp, &s.rp.bar
	sp := rp.sess.Speed
	if sp == 0 {
		sp = s.replaySpeed()
	}
	speeds := replay.Speeds()
	b.speedMenu.Items = b.speedMenu.Items[:0]
	for i := len(speeds) - 1; i >= 0; i-- { // fastest first (P)
		b.speedMenu.Items = append(b.speedMenu.Items, kit.MenuItem{Label: speedLabel(speeds[i]), Checked: speeds[i] == sp})
	}
	var tfs []string
	for i, sl := range s.slots {
		if rp.sess.All || i == s.active && !rp.has || rp.has && i == rp.sess.Chart {
			tfs = append(tfs, slotTf(sl))
		}
	}
	b.steps = append(b.steps[:0], "")
	b.steps = append(b.steps, replay.Steps(tfs...)...)
	b.stepMenu.Items = b.stepMenu.Items[:0]
	for _, st := range b.steps {
		label := autoStepLabel
		if st != "" {
			label = tfLabel(st)
		}
		b.stepMenu.Items = append(b.stepMenu.Items, kit.MenuItem{Label: label, Checked: st == rp.sess.Step})
	}
	b.modeMenu.Items[0].Checked, b.modeMenu.Items[1].Checked = !rp.sess.All, rp.sess.All
}

// replayBarEvents does what the toolbar's buttons and menus were asked to.
func (s *Shell) replayBarEvents(gtx layout.Context) {
	rp, b := &s.rp, &s.rp.bar
	acted := false
	for b.start.Clicked(gtx) {
		s.toggleMenu(&b.startMenu, &b.start)
	}
	if i, ok := b.startMenu.Picked(gtx); ok {
		s.pickStart(i)
		acted = true
	}
	for b.play.Clicked(gtx) {
		s.togglePlay()
		acted = true
	}
	for b.forward.Clicked(gtx) {
		s.stepForward()
		acted = true
	}
	for b.speed.Clicked(gtx) {
		s.replayMenuItems()
		s.toggleMenu(&b.speedMenu, &b.speed)
	}
	if i, ok := b.speedMenu.Picked(gtx); ok {
		speeds := replay.Speeds()
		if j := len(speeds) - 1 - i; j >= 0 && j < len(speeds) {
			s.setReplaySpeed(speeds[j])
			acted = true
		}
	}
	for b.step.Clicked(gtx) {
		s.replayMenuItems()
		s.toggleMenu(&b.stepMenu, &b.step)
	}
	if i, ok := b.stepMenu.Picked(gtx); ok && i < len(b.steps) {
		s.setReplayStep(b.steps[i])
		acted = true
	}
	for b.mode.Clicked(gtx) {
		s.replayMenuItems()
		s.toggleMenu(&b.modeMenu, &b.mode)
	}
	if i, ok := b.modeMenu.Picked(gtx); ok {
		s.setReplayMode(i == 1)
		acted = true
	}
	for b.realtime.Clicked(gtx) {
		s.jumpToRealTime()
		acted = true
	}
	for b.exit.Clicked(gtx) {
		s.stopReplay()
		acted = true
	}
	if acted && rp.on {
		gtx.Execute(op.InvalidateCmd{}) // the step, the cut and the timed frame are the next frame's
	}
}

// pickStart does what a row of the start menu asks for: picking a bar on the charts, the Select date
// dialog, or a start at the active chart's first available date or a random bar of it (P until measurements
// [A]: both among the bars the chart has loaded, a hundred bars in from either end).
func (s *Shell) pickStart(row int) {
	rp := &s.rp
	d := s.cur().chart.Data()
	switch row {
	case startBar:
		s.startPicking()
	case startDate:
		s.openSelectDate()
	case startFirst, startRandom:
		if d == nil || len(d.Bars) == 0 {
			return
		}
		var t int64
		var ok bool
		if row == startFirst {
			t, ok = replay.FirstAvailable(d.Bars)
		} else {
			t, ok = replay.Random(d.Bars, rp.rand)
		}
		if ok {
			s.replayFrom(replay.End(t, d.Tf), s.active)
		}
	}
}

// layoutReplayBar draws the toolbar in its row: the start menu's button, play or pause, forward, the speed,
// the update interval and, with several charts, the mode at the left; Jump to real-time and the exit at the
// right.
func (s *Shell) layoutReplayBar(gtx layout.Context) {
	rp, b, th := &s.rp, &s.rp.bar, s.th
	r := b.rect
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	dp := gtx.Dp
	line := min(dp(bottomLine), r.Dy())
	paint.FillShape(gtx.Ops, th.Page, clip.Rect{Max: image.Pt(r.Dx(), line)}.Op())
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Min: image.Pt(0, line), Max: r.Size()}.Op())
	h := r.Dy() - line
	if h <= 0 {
		return
	}
	defer op.Offset(image.Pt(0, line)).Push(gtx.Ops).Pop()
	cols := headerColoursOf(th.Name)
	off := func(x int, draw func()) {
		t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		draw()
		t.Pop()
	}
	iconButton := func(a *kit.Area, ic *icons.Icon, x int, disabled, filled bool) int {
		w := dp(replayButton)
		a.Disabled = disabled
		off(x, func() {
			box := image.Rect(0, 0, w, h)
			barFill(gtx, th, box, a, false, cols)
			col := th.Text
			if disabled {
				col = th.DisabledText
			}
			t := op.Offset(image.Pt((w-dp(replayIcon))/2, (h-dp(replayIcon))/2)).Push(gtx.Ops)
			if filled {
				ic.DrawFilled(gtx, replayIcon, col)
			} else {
				ic.Draw(gtx, replayIcon, col)
			}
			t.Pop()
			a.Layout(gtx, th, box.Size(), barRadius)
		})
		return x + w
	}
	textButton := func(a *kit.Area, ic *icons.Icon, label string, menu *kit.Menu, x int, disabled bool) int {
		size := th.Measure(gtx, label, kit.Roomy)
		w := size.X + 2*dp(replayPad)
		if ic != nil {
			w += dp(replayIcon)
		}
		if menu != nil {
			w += dp(replayChevron) - dp(replayPad)/2
			a.Open = menu.IsOpen(&s.host)
		}
		a.Label, a.Disabled = label, disabled
		off(x, func() {
			box := image.Rect(0, 0, w, h)
			barFill(gtx, th, box, a, false, cols)
			col := th.Text
			if disabled {
				col = th.DisabledText
			}
			lx := dp(replayPad)
			if ic != nil {
				t := op.Offset(image.Pt(dp(replayPad)/2, (h-dp(replayIcon))/2)).Push(gtx.Ops)
				ic.Draw(gtx, replayIcon, col)
				t.Pop()
				lx = dp(replayPad)/2 + dp(replayIcon)
			}
			t := op.Offset(image.Pt(lx, (h-size.Y)/2)).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: size}
			th.Label(lgtx, label, kit.Roomy, col)
			t.Pop()
			if menu != nil {
				chevron(gtx, image.Rect(w-dp(replayChevron), 0, w-dp(replayPad)/2, h), a.Open, col)
			}
			a.Layout(gtx, th, box.Size(), barRadius)
		})
		return x + w
	}

	none := !rp.has
	x := dp(replayLeft)
	x = textButton(&b.start, icons.ReplayStart, selectBarLabel, &b.startMenu, x, false)
	x += dp(sepGap)
	paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(x, (h-dp(sepHeight))/2), Max: image.Pt(x+dp(sepWidth), (h+dp(sepHeight))/2)}.Op())
	x += dp(sepWidth) + dp(sepGap)
	playIcon, playName := icons.ReplayPlay, "Play"
	if rp.sess.Playing {
		playIcon, playName = icons.ReplayPause, "Pause"
	}
	b.play.Tip = kit.Tip{Name: playName, Keys: playKeys}
	x = iconButton(&b.play, playIcon, x, none, true)
	x = iconButton(&b.forward, icons.ReplayForward, x, none || rp.stepping, true)
	sp := rp.sess.Speed
	if sp == 0 {
		sp = s.replaySpeed()
	}
	x = textButton(&b.speed, nil, speedLabel(sp), &b.speedMenu, x, false)
	step := autoStepLabel
	if rp.sess.Step != "" {
		step = tfLabel(rp.sess.Step)
	}
	x = textButton(&b.step, nil, step, &b.stepMenu, x, none)
	if len(s.slots) > 1 {
		mode := currentChartLabel
		if rp.sess.All {
			mode = allChartsLabel
		}
		textButton(&b.mode, nil, mode, &b.modeMenu, x, false)
	}
	// At the right: Jump to real-time, then the exit.
	right := r.Dx() - dp(replayLeft) - dp(replayButton)
	iconButton(&b.exit, icons.Close, right, false, false)
	rtW := th.Measure(gtx, jumpToRealTime, kit.Roomy).X + 2*dp(replayPad) + dp(replayIcon)
	textButton(&b.realtime, icons.ReplayRealtime, jumpToRealTime, nil, right-rtW, none)
}

// selectDate is the Select date dialog: a date and the calendar under it, as Go to's Date tab (9.2), whose
// day starts the replay at the first bar of that day (P until measurements [A]).
type selectDate struct {
	dialog     kit.Dialog
	row        dateRow
	cal        kit.Calendar
	cancel, ok kit.Button
	focus      *kit.TextField
	slot       *slot
}

// The dialog's words (P).
const (
	selectDateTitle = "Select date"
	selectDateGo    = "Start replay"
)

func (s *Shell) initSelectDate() {
	d := &s.rp.date
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary, Label: selectDateGo}
	d.row.date.Placeholder, d.row.date.Width = goToDateHint, goToDateWidth
	d.row.clock.Width = goToTimeWidth
	d.dialog = kit.Dialog{
		Title: selectDateTitle, Width: goToWidth, Body: s.layoutSelectDate,
		Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok,
		Light: true, EnterDefault: true, KeepTop: true,
	}
}

// openSelectDate opens the dialog on the active chart's moment in replay, or on today.
func (s *Shell) openSelectDate() {
	d := &s.rp.date
	if d.dialog.IsOpen(&s.host) || s.host.Modal() {
		return
	}
	if s.rp.has {
		s.rowAt(&d.row, s.rp.sess.At)
	} else {
		d.row.set(s.today(), 0)
	}
	d.slot = s.slot
	d.cal.Day = d.row.day
	d.cal.Show(d.row.day)
	d.focus = &d.row.date
	d.dialog.Open(&s.host, &s.rp.bar.start.Button)
}

// layoutSelectDate is the dialog's body: the date and time fields and the calendar.
func (s *Shell) layoutSelectDate(gtx layout.Context) layout.Dimensions {
	d := &s.rp.date
	if dims, ok := s.onSlotLayout(d.slot, gtx, s.layoutSelectDate); ok {
		return dims
	}
	th := s.th
	intraday := s.intraday()
	entered, escaped := false, false
	if d.row.update(gtx) {
		d.cal.Day = d.row.day
		d.cal.Show(d.row.day)
	}
	for _, f := range [...]*kit.TextField{&d.row.date, &d.row.clock} {
		if _, ok := f.Submitted(gtx); ok {
			entered = true
		}
		escaped = f.Escaped(gtx) || escaped
	}
	today := s.today()
	d.cal.Min, d.cal.Max = time.Time{}, today
	if day, ok := d.cal.Picked(gtx); ok {
		d.row.set(day, d.row.mins)
		d.cal.Day = day
	}
	ready := !d.row.day.After(today) && s.chart.Data() != nil
	if d.ok.Disabled == ready {
		d.ok.Disabled = !ready
		gtx.Execute(op.InvalidateCmd{})
	}
	switch {
	case escaped, d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx) || entered:
		if ready {
			t := s.timeOf(&d.row)
			d.dialog.Close(&s.host)
			s.replayFromTime(t)
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	if f := d.focus; f != nil {
		d.focus = nil
		f.Focus(gtx)
		f.SetText(f.Text())
	}
	width := gtx.Constraints.Max.X
	at := op.Offset(image.Pt(0, 0)).Push(gtx.Ops)
	s.layoutDateRow(gtx, &d.row, intraday)
	at.Pop()
	y := gtx.Dp(goToField) + gtx.Dp(goToTabsGap)
	t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	cal := d.cal.Layout(gtx, th, today)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(width, y+cal.Size.Y+gtx.Dp(unit.Dp(goToEnd)))}
}

// replayFromTime starts the replay at the bar of the chart the shell works on that holds t, or, before its
// bars, at t on its interval: the window of older bars is asked for then (replaypages.go).
func (s *Shell) replayFromTime(t int64) {
	tf := slotTf(s.slot)
	at := replay.End(t, tf)
	if d := s.chart.Data(); d != nil && len(d.Bars) > 0 && t >= d.Bars[0].Time {
		if open, ok := replay.StartOfBar(d.Bars, t); ok {
			at = replay.End(open, tf)
		}
	}
	idx := s.indexOf(s.slot)
	if idx < 0 {
		idx = s.active
	}
	s.replayFrom(at, idx)
}
