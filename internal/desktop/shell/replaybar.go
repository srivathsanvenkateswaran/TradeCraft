package shell

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/replay"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/ta"
)

// The header's Replay button and the replay toolbar.
//
// The button is measured (measurements 2, row 8, 31.1 and 35.4): 90.2 × 38 with the icon's box of 28 five in,
// the label "Replay" four after it and ten before the right edge, as the Indicators button; icon only at
// 38 × 38 when narrow; its tooltip is "Bar replay". While replay mode is on it is filled in the inverted
// colours. The toolbar is the one read signed in (35.4): 49 high with a line of 1 on top and a row of 48,
// buttons 38 high, a split "Select bar" button, separators of 9, and the exit at the far right. What the
// pass didn't open (the start menu's rows, the speed and interval lists, the Select date dialog) is (P).

// The toolbar's lengths in dp.
const (
	replayBarHeight = 49 // a line of 1 and the row of 48 (35.4)
	replayButton    = 38 // an icon button, as high as the buttons of the row
	replayIcon      = 28
	replayPad       = 8  // at each side of a labelled button's text (P)
	replayLeft      = 8  // before the first button, after the last (P)
	replayMenuGap   = 2  // between a menu and its button, as the bottom bar's
	replayChevron   = 16 // the room for a menu button's chevron (P)
	replayPickPad   = 5  // around the Select bar button's icon and text (35.4)
	replayCaret     = 24 // the caret of the start menu, beside Select bar
	replaySep       = 9  // a separator's room, its line 1 × 22 in the middle
)

// The header button's words, measured (31.1), and the toolbar's (P).
const (
	replayLabel       = "Replay"
	replayTip         = "Bar replay"
	selectBarLabel    = "Select bar"
	selectDateLabel   = "Select date…"
	firstDateLabel    = "Select first available date"
	randomBarLabel    = "Random bar"
	jumpToRealTime    = "Jump to real-time chart"
	exitReplayLabel   = "Exit Bar Replay"
	startMenuLabel    = "Choose where the replay starts"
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
	// pick is the Select bar button, which picks a start on the charts, and start its caret, which opens the
	// start menu with the other ways to start.
	pick, start, play, forward, speed, step, mode, realtime, exit kit.Area
	startMenu, speedMenu, stepMenu, modeMenu                      kit.Menu
	// steps is the interval of each of stepMenu's rows, "" for Auto.
	steps []string
	rect  image.Rectangle // where the toolbar was laid out last, in px of the window
	// scroll is how far the group is moved to the left when it is wider than its room, and most how far it
	// can be; over is also the tag of the wheel's handler.
	scroll, most int
	over         bool
	// left and right are the arrows at the group's ends, as the header has them, shown while the pointer is over
	// the bar; focused is the button that had the keyboard at the last frame, which is scrolled into view when it
	// gets it.
	left, right kit.Area
	focused     *kit.Area
}

// replayFade is how wide the group's fade is at an end that has more behind it, 50 dp as TradingView's (35.4).
const replayFade = 50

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
	b.pick.Label, b.pick.Tip = selectBarLabel, kit.Tip{Name: selectBarLabel}
	b.start.Label, b.start.Tip = startMenuLabel, kit.Tip{Name: startMenuLabel}
	b.forward.Tip = kit.Tip{Name: "Forward", Keys: forwardKeys}
	b.speed.Tip = kit.Tip{Name: "Replay speed"}
	b.step.Tip = kit.Tip{Name: "Update interval"}
	b.mode.Tip = kit.Tip{Name: "Charts that replay"}
	b.realtime.Label, b.realtime.Tip = jumpToRealTime, kit.Tip{Name: jumpToRealTime}
	b.exit.Label, b.exit.Tip = exitReplayLabel, kit.Tip{Name: exitReplayLabel}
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

// layoutReplayButton draws the header's Replay button, marked while in replay mode: the inverted fill with a
// dark icon and label, as TradingView's pressed button (35.4).
func (s *Shell) layoutReplayButton(gtx layout.Context, r image.Rectangle, narrow bool) {
	a, th, dp := &s.rp.button, s.th, gtx.Dp
	for a.Clicked(gtx) {
		s.startReplay()
		gtx.Execute(op.InvalidateCmd{})
	}
	a.Label, a.Tip = replayLabel, kit.Tip{Name: replayTip}
	box := image.Rectangle{Max: r.Size()}
	on := s.rp.on
	col := th.Text
	if on {
		kit.Fill(gtx, box.Inset(dp(barInset)), dp(barRadius), th.ToggleOnBg)
		col = th.ToggleOnText
	} else {
		barFill(gtx, th, box, a, false, headerColoursOf(th.Name))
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
	for b.pick.Clicked(gtx) {
		s.startPicking()
		acted = true
	}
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
			s.replayFrom(ta.EarliestEndOf(d.Symbol, t, d.Tf), s.active)
		}
	}
}

// replayLine is the toolbar's top line and the separators' colour: #222222 and #808080 in the dark theme
// (35.4). The light theme's weren't measured and keep the theme's page and border colours.
func replayLine(th *kit.Theme) (top, sep color.NRGBA) {
	if th.Name == theme.Light.Name {
		return th.Page, th.Border
	}
	return theme.Hex("#222222"), theme.Hex("#808080")
}

// replayPressed is the fill of Select bar while the charts pick, with its text and icon unchanged: #303030 in
// the dark theme (35.4). The light theme's wasn't measured and has its usual open fill.
func replayPressed(th *kit.Theme) color.NRGBA {
	if th.Name == theme.Light.Name {
		return th.Hover
	}
	return theme.Hex("#303030")
}

// layoutReplayBar draws the toolbar in its row: the Select bar button with the start menu's caret, a
// separator, play or pause, forward, the speed, the update interval and, with several charts, the mode,
// another separator and Jump to real-time, centred in the row; the exit at the right (35.4).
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
	lineCol, sepCol := replayLine(th)
	paint.FillShape(gtx.Ops, lineCol, clip.Rect{Max: image.Pt(r.Dx(), line)}.Op())
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Min: image.Pt(0, line), Max: r.Size()}.Op())
	h := r.Dy() - line
	if h <= 0 {
		return
	}
	defer op.Offset(image.Pt(0, line)).Push(gtx.Ops).Pop()
	cols := headerColoursOf(th.Name)
	// Every button is 38 high, in the middle of the row.
	bh := min(dp(replayButton), h)
	oy := (h - bh) / 2
	off := func(x int, draw func()) {
		t := op.Offset(image.Pt(x, oy)).Push(gtx.Ops)
		draw()
		t.Pop()
	}
	glyph := func(disabled, pressed bool) color.NRGBA {
		switch {
		case disabled:
			return th.DisabledText
		}
		return th.Text
	}
	// fill is what is behind a button: the pressed look, or the usual ones.
	fill := func(box image.Rectangle, a *kit.Area, pressed bool) {
		if pressed {
			kit.Fill(gtx, box.Inset(dp(barInset)), dp(barRadius), replayPressed(th))
			return
		}
		barFill(gtx, th, box, a, false, cols)
	}
	var reveal func(a *kit.Area, x, w int) // set where the group is placed
	var focused *kit.Area
	iconButton := func(a *kit.Area, ic *icons.Icon, x int, disabled, filled bool) int {
		w := dp(replayButton)
		a.Disabled = disabled
		off(x, func() {
			box := image.Rect(0, 0, w, bh)
			fill(box, a, false)
			t := op.Offset(image.Pt((w-dp(replayIcon))/2, (bh-dp(replayIcon))/2)).Push(gtx.Ops)
			if filled {
				ic.DrawFilled(gtx, replayIcon, glyph(disabled, false))
			} else {
				ic.Draw(gtx, replayIcon, glyph(disabled, false))
			}
			t.Pop()
			a.Layout(gtx, th, box.Size(), barRadius)
		})
		reveal(a, x, w)
		return x + w
	}
	// textW is the width of a labelled button.
	textW := func(label string, ic *icons.Icon, menu bool) int {
		w := th.Measure(gtx, label, kit.Roomy).X + 2*dp(replayPad)
		if ic != nil {
			w += dp(replayIcon)
		}
		if menu {
			w += dp(replayChevron) - dp(replayPad)/2
		}
		return max(w, dp(replayButton))
	}
	// textButton draws a labelled button that opens menu; a chevron shows when caret is set (the speed and
	// the update interval show their value alone, 38 wide).
	textButton := func(a *kit.Area, label string, menu *kit.Menu, caret bool, x int, disabled bool) int {
		size := th.Measure(gtx, label, kit.Roomy)
		w := textW(label, nil, caret)
		a.Open = menu != nil && menu.IsOpen(&s.host)
		a.Label, a.Disabled = label, disabled
		off(x, func() {
			box := image.Rect(0, 0, w, bh)
			fill(box, a, false)
			lx := (w - size.X) / 2
			if caret {
				lx = dp(replayPad)
			}
			t := op.Offset(image.Pt(lx, (bh-size.Y)/2)).Push(gtx.Ops)
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: size}
			th.Label(lgtx, label, kit.Roomy, glyph(disabled, false))
			t.Pop()
			if caret {
				chevron(gtx, image.Rect(w-dp(replayChevron), 0, w-dp(replayPad)/2, bh), a.Open, glyph(disabled, false))
			}
			a.Layout(gtx, th, box.Size(), barRadius)
		})
		reveal(a, x, w)
		return x + w
	}
	separator := func(x int) int {
		paint.FillShape(gtx.Ops, sepCol, clip.Rect{
			Min: image.Pt(x+(dp(replaySep)-dp(sepWidth))/2, (h-dp(sepHeight))/2),
			Max: image.Pt(x+(dp(replaySep)+dp(sepWidth))/2, (h+dp(sepHeight))/2),
		}.Op())
		return x + dp(replaySep)
	}
	// Select bar: its icon, its text and 5 around each, which looks pressed while the charts pick; then the
	// caret, 24 wide, which looks pressed while the start menu is open.
	pickW := dp(replayPickPad) + dp(replayIcon) + dp(replayPickPad) + th.Measure(gtx, selectBarLabel, kit.Roomy).X + dp(replayPickPad)

	sp := rp.sess.Speed
	if sp == 0 {
		sp = s.replaySpeed()
	}
	speed := speedLabel(sp)
	step := autoStepLabel
	if rp.sess.Step != "" {
		step = tfLabel(rp.sess.Step)
	}
	mode := currentChartLabel
	if rp.sess.All {
		mode = allChartsLabel
	}
	several := len(s.slots) > 1
	// The group's width, to centre it.
	total := pickW + dp(replayCaret) + dp(replaySep) + 2*dp(replayButton) + textW(speed, nil, false) + textW(step, nil, false)
	if several {
		total += textW(mode, nil, true)
	}
	total += dp(replaySep) + dp(replayButton)
	// The group has the room between the left edge and the exit, which it stays clear of. In that room it is
	// centred in the row; wider than it, it starts at the left and the wheel moves it, with a fade at each
	// end that has more behind it.
	exitX := r.Dx() - dp(replayLeft) - dp(replayButton)
	viewMax := exitX - dp(replayLeft)
	room := viewMax - dp(replayLeft)
	b.most = max(0, total-room)
	// An arrow moves the group by what shows of it between the arrows' places.
	page := max(1, room-2*dp(scrollWidth))
	for b.left.Clicked(gtx) {
		b.scroll -= page
	}
	for b.right.Clicked(gtx) {
		b.scroll += page
	}
	b.scroll = max(0, min(b.scroll, b.most))
	s.replayWheel(gtx)
	x := max(dp(replayLeft), min((r.Dx()-total)/2, viewMax-total))
	if b.most > 0 {
		x = dp(replayLeft) - b.scroll
	}
	group := clip.Rect(image.Rect(0, 0, viewMax, h)).Push(gtx.Ops)
	// reveal scrolls a button that just got the keyboard, at x and w wide in the window, in between the arrows.
	reveal = func(a *kit.Area, x, w int) {
		if !a.Focused() {
			return
		}
		focused = a
		if b.focused == a || b.most == 0 {
			return
		}
		edge := dp(scrollWidth)
		to := b.scroll
		if x < edge {
			to += x - edge
		} else if x+w > viewMax-edge {
			to += x + w - (viewMax - edge)
		}
		if to = max(0, min(to, b.most)); to != b.scroll {
			b.scroll = to
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	none := !rp.has
	b.pick.Disabled = false
	off(x, func() {
		box := image.Rect(0, 0, pickW, bh)
		fill(box, &b.pick, rp.picking)
		col := glyph(false, false)
		t := op.Offset(image.Pt(dp(replayPickPad), (bh-dp(replayIcon))/2)).Push(gtx.Ops)
		icons.ReplayStart.Draw(gtx, replayIcon, col)
		t.Pop()
		size := th.Measure(gtx, selectBarLabel, kit.Roomy)
		t = op.Offset(image.Pt(dp(replayPickPad)+dp(replayIcon)+dp(replayPickPad), (bh-size.Y)/2)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: size}
		th.Label(lgtx, selectBarLabel, kit.Roomy, col)
		t.Pop()
		b.pick.Layout(gtx, th, box.Size(), barRadius)
	})
	reveal(&b.pick, x, pickW)
	x += pickW
	b.start.Open = b.startMenu.IsOpen(&s.host)
	off(x, func() {
		box := image.Rect(0, 0, dp(replayCaret), bh)
		fill(box, &b.start, false)
		chevron(gtx, box, b.start.Open, th.Text)
		b.start.Layout(gtx, th, box.Size(), barRadius)
	})
	reveal(&b.start, x, dp(replayCaret))
	x += dp(replayCaret)
	x = separator(x)
	playIcon, playName := icons.ReplayPlay, "Play"
	if rp.sess.Playing {
		playIcon, playName = icons.ReplayPause, "Pause"
	}
	b.play.Label, b.play.Tip = playName, kit.Tip{Name: playName, Keys: playKeys}
	x = iconButton(&b.play, playIcon, x, none, true)
	x = iconButton(&b.forward, icons.ReplayForward, x, none || rp.stepping, true)
	x = textButton(&b.speed, speed, &b.speedMenu, false, x, false)
	x = textButton(&b.step, step, &b.stepMenu, false, x, none)
	if several {
		x = textButton(&b.mode, mode, &b.modeMenu, true, x, false)
	}
	x = separator(x)
	iconButton(&b.realtime, icons.ReplayRealtime, x, none, false)
	if gtx.Enabled() { // what takes the wheel is over the buttons and lets all else through
		pass := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &b.over)
		pass.Pop()
	}
	if b.most > 0 {
		fade := func(at image.Rectangle, from, to color.NRGBA, left bool) {
			f := clip.Rect(at).Push(gtx.Ops)
			a, z := f32.Pt(float32(at.Min.X), 0), f32.Pt(float32(at.Max.X), 0)
			if !left {
				a, z = z, a
			}
			paint.LinearGradientOp{Stop1: a, Color1: from, Stop2: z, Color2: to}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			f.Pop()
		}
		clear := th.Bg
		clear.A = 0
		w := min(dp(replayFade), viewMax/3)
		if b.scroll > 0 {
			fade(image.Rect(0, 0, w, h), th.Bg, clear, true)
		}
		if b.scroll < b.most {
			fade(image.Rect(viewMax-w, 0, viewMax, h), th.Bg, clear, false)
		}
	}
	if b.most > 0 && b.over {
		arrow := image.Pt(dp(scrollWidth), bh)
		b.left.Label, b.right.Label = "Scroll left", "Scroll right"
		if b.scroll > 0 {
			t := op.Offset(image.Pt(0, oy)).Push(gtx.Ops)
			scrollArrow(gtx, th, &b.left, arrow, -1, cols.scrollFill)
			t.Pop()
		}
		if b.scroll < b.most {
			t := op.Offset(image.Pt(viewMax-arrow.X, oy)).Push(gtx.Ops)
			scrollArrow(gtx, th, &b.right, arrow, 1, cols.scrollFill)
			t.Pop()
		}
	}
	b.focused = focused
	group.Pop()
	// The exit is at the far right.
	iconButton(&b.exit, icons.Close, r.Dx()-dp(replayLeft)-dp(replayButton), false, false)
}

// replayWheel moves the group by the wheel while the pointer is over the toolbar.
func (s *Shell) replayWheel(gtx layout.Context) {
	b := &s.rp.bar
	if !gtx.Enabled() {
		b.over = false
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &b.over, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -b.scroll, Max: b.most - b.scroll},
			ScrollY: pointer.ScrollRange{Min: -b.scroll, Max: b.most - b.scroll},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			b.over = true
		case pointer.Leave, pointer.Cancel:
			b.over = false
		case pointer.Scroll:
			// The vertical wheel moves it too, as a mouse that has no horizontal one needs.
			d := e.Scroll.X
			if d == 0 {
				d = e.Scroll.Y
			}
			b.scroll = max(0, min(b.scroll+int(math.Round(float64(d))), b.most))
		}
	}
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
	at := ta.EarliestEndOf(s.slot.shown.Symbol, t, tf)
	if d := s.chart.Data(); d != nil && len(d.Bars) > 0 && t >= d.Bars[0].Time {
		if open, ok := replay.StartOfBar(d.Bars, t); ok {
			at = ta.EarliestEndOf(s.slot.shown.Symbol, open, tf)
		}
	}
	idx := s.indexOf(s.slot)
	if idx < 0 {
		idx = s.active
	}
	s.replayFrom(at, idx)
}
