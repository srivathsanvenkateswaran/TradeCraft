package shell

import (
	"image"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// Go to, as on tradingview.com (measurements file, section 9.2): the bottom bar's button and ⌥G open a
// dialog with a date, a time of day for bars within the day, and a calendar under them. Go to puts the
// bar of that time in the chart's middle. Its second tab, Custom range, has two dates and shows the bars
// between them.

// The dialog's lengths in dp.
const (
	goToWidth     = 302
	goToTabsGap   = 17 // under the tabs, and under the fields
	goToDateWidth = 150
	goToTimeWidth = 100
	goToFieldGap  = 12 // between the date and the time
	goToRowGap    = 16 // between the range's two rows
	goToField     = 34 // a field's height
	goToFieldIcon = 28 // the box of the icon at a field's right end,
	goToIconInset = 3  // which is that far inside the field
	goToIcon      = 18
	goToEnd       = 25 // under the calendar
	goToRadius    = 8
	// goToSpare is how many bars more than reach back to a date are asked for, so that the date's bar has
	// bars before it in the plot's left half.
	goToSpare = 300
)

// The dialog's words: tradingview.com's.
const (
	goToName     = "Go to"
	goToMenuRow  = "Go to…"
	goToDateTab  = "Date"
	goToRangeTab = "Custom range"
	goToDateHint = "YYYY-MM-DD"
	goToDateForm = "2006-01-02"
)

// goToKeys opens the dialog, as on tradingview.com.
var goToKeys = kit.Shortcut{Mods: key.ModAlt, Key: "G"}

// The dialog's tabs.
const (
	goToDate = iota
	goToRange
)

// dateRow is a date and a time of day with their two fields.
type dateRow struct {
	date, clock kit.TextField
	// day is the date the row has, at midnight UTC, and mins the minutes of its time of day: what the
	// fields said when they last were a date and a time. A text that is neither leaves them.
	day  time.Time
	mins int
	// dateWas and clockWas are the fields' texts after the last change, which the next one is compared
	// with.
	dateWas, clockWas string
}

// set gives the row a day and a time and writes them into its fields.
func (r *dateRow) set(day time.Time, mins int) {
	r.day, r.mins = day, mins
	r.show()
}

// show writes the row's day and time into its fields, as after a text that was no date.
func (r *dateRow) show() {
	r.dateWas, r.clockWas = r.day.Format(goToDateForm), clockText24(r.mins)
	r.date.SetText(r.dateWas)
	r.clock.SetText(r.clockWas)
}

// clockText24 is minutes of the day as "HH:mm".
func clockText24(mins int) string {
	return string([]byte{byte('0' + mins/600), byte('0' + mins/60%10), ':', byte('0' + mins%60/10), byte('0' + mins%10)})
}

// digits is the digits of s, n at most.
func digits(s string, n int) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' && b.Len() < n {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// maskDate is what the date field shows for now, the text typed into it, after was: its digits as
// YYYY-MM-DD, eight at most, as tradingview.com's field writes them. A dash follows the year and the
// month as soon as they are complete while the text grows; a dash that was deleted stays away.
func maskDate(was, now string) string {
	d := digits(now, 8)
	var b strings.Builder
	for i := 0; i < len(d); i++ {
		if i == 4 || i == 6 {
			b.WriteByte('-')
		}
		b.WriteByte(d[i])
	}
	if (len(d) == 4 || len(d) == 6) && (len(now) > len(was) || strings.HasSuffix(now, "-")) {
		b.WriteByte('-')
	}
	return b.String()
}

// maskTime is maskDate for the time field: four digits at most as HH:mm, with the colon before the
// third.
func maskTime(now string) string {
	d := digits(now, 4)
	if len(d) > 2 {
		return d[:2] + ":" + d[2:]
	}
	if len(d) == 2 && strings.HasSuffix(now, ":") {
		return d + ":"
	}
	return d
}

// maskedCaret is where the caret goes in masked, the form of typed, when it was after caret runes of
// typed: after as many digits as it had before it, and at the end when it was at the end.
func maskedCaret(typed, masked string, caret int) int {
	runes := []rune(typed)
	if caret >= len(runes) {
		return len(masked)
	}
	n := len(digits(string(runes[:max(0, caret)]), len(runes)))
	for i := 0; i < len(masked) && n > 0; i++ {
		if masked[i] >= '0' && masked[i] <= '9' {
			if n--; n == 0 {
				return i + 1
			}
		}
	}
	return 0
}

// parseDate is the day that a complete YYYY-MM-DD names, at midnight UTC. As tradingview.com's field,
// it takes a day up to 31 in any month and counts on into the next: 2025-02-30 is 2 March.
func parseDate(s string) (time.Time, bool) {
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return time.Time{}, false
	}
	y, err1 := strconv.Atoi(s[:4])
	m, err2 := strconv.Atoi(s[5:7])
	d, err3 := strconv.Atoi(s[8:])
	if err1 != nil || err2 != nil || err3 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return time.Time{}, false
	}
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC), true
}

// parseTime is the minutes of the day that a complete HH:mm names.
func parseTime(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(s[:2])
	m, err2 := strconv.Atoi(s[3:])
	if err1 != nil || err2 != nil || h > 23 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}

// looseTime is the time that a field left with s in it gets: its first two digits are the hour and the
// rest the minutes, each at its most when it is more: "7" is 07:00 and "25:75" 23:59. No digit: false.
func looseTime(s string) (int, bool) {
	d := digits(s, 4)
	if d == "" {
		return 0, false
	}
	h, _ := strconv.Atoi(d[:min(2, len(d))])
	m := 0
	if len(d) > 2 {
		m, _ = strconv.Atoi(d[2:])
	}
	return min(h, 23)*60 + min(m, 59), true
}

// update reads what was typed into the row's fields, and reports whether its day or time changed. The
// fields are masked as they are typed in, and one that is left with a text that is no date or time gets
// the row's own back.
func (r *dateRow) update(gtx layout.Context) (changed bool) {
	if r.date.Changed(gtx) {
		if typed, masked := r.date.Text(), maskDate(r.dateWas, r.date.Text()); masked != typed {
			r.date.SetTextCaret(masked, maskedCaret(typed, masked, r.date.Caret()))
		}
		r.dateWas = r.date.Text()
		if d, ok := parseDate(r.dateWas); ok && !d.Equal(r.day) {
			r.day, changed = d, true
		}
	}
	if r.clock.Changed(gtx) {
		if typed, masked := r.clock.Text(), maskTime(r.clock.Text()); masked != typed {
			r.clock.SetTextCaret(masked, maskedCaret(typed, masked, r.clock.Caret()))
		}
		r.clockWas = r.clock.Text()
		if m, ok := parseTime(r.clockWas); ok && m != r.mins {
			r.mins, changed = m, true
		}
	}
	if r.date.Blurred(gtx) && r.date.Text() != r.day.Format(goToDateForm) {
		r.dateWas = r.day.Format(goToDateForm)
		r.date.SetText(r.dateWas)
	}
	if r.clock.Blurred(gtx) {
		if m, ok := looseTime(r.clock.Text()); ok && m != r.mins {
			r.mins, changed = m, true
		}
		r.clockWas = clockText24(r.mins)
		r.clock.SetText(r.clockWas)
	}
	return changed
}

// focused is whether one of the row's fields has the keyboard.
func (r *dateRow) focused(gtx layout.Context) bool {
	return r.date.Focused(gtx) || r.clock.Focused(gtx)
}

// goToWait is a time, or a range, that waits for a load of older bars.
type goToWait struct {
	on  bool
	key loadKey
	// bars is how many bars the load it waits for asked for. Another load of the same chart, such as one
	// for a new bar count from the settings, isn't the one, and drops the wait.
	bars     int
	ranged   bool
	from, to int64
}

// goToDialog is the Go to dialog and what it remembers while the app runs.
type goToDialog struct {
	slot       *slot // the chart it was opened for, which it keeps until it closes (onSlot)
	dialog     kit.Dialog
	tabs       kit.Tabs
	single     dateRow // the Date tab's
	from, to   dateRow // the range's
	cal        kit.Calendar
	cancel, ok kit.Button
	// end is whether the calendar picks the range's last day: its first until that is picked, as on
	// tradingview.com, and whichever row's field has the keyboard.
	end   bool
	focus *kit.TextField // takes the keyboard at the next layout
	// last is the date and time gone to last, which the dialog opens with, as tradingview.com's does
	// until its tab is closed; before the first, it opens with today.
	lastDay  time.Time
	lastMins int
	went     bool
	wait     goToWait
	// loadedAll is whether the bars on screen are all the source has of them: the last load said so, or
	// brought fewer than it asked for.
	loadedAll bool
}

func (s *Shell) initGoTo() {
	g := &s.goTo
	g.cancel = kit.Button{Label: "Cancel"}
	g.ok = kit.Button{Kind: kit.Primary, Label: goToName}
	g.tabs.Labels = []string{goToDateTab, goToRangeTab}
	for _, r := range [...]*dateRow{&g.single, &g.from, &g.to} {
		r.date.Placeholder, r.date.Width = goToDateHint, goToDateWidth
		r.clock.Width = goToTimeWidth
	}
	g.dialog = kit.Dialog{
		Title: goToName, Width: goToWidth, Body: s.layoutGoTo,
		Foot: []*kit.Button{&g.cancel, &g.ok}, Default: &g.ok,
		Light: true, EnterDefault: true, KeepTop: true,
	}
}

// today is the date in the zone the chart and the clock show, at midnight UTC.
func (s *Shell) today() time.Time {
	y, m, d := s.zoneNow().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// intraday is whether the chart's bars are shorter than a day: the time fields are for those.
func (s *Shell) intraday() bool {
	tf, err := series.ParseTf(s.shown.TF)
	return err == nil && tf.Seconds < 86400
}

// axisOffset is how far the chart's time axis is from UTC now, in seconds: nothing in UTC and for bars
// of a day or longer, which are named by their date.
func (s *Shell) axisOffset() int64 {
	if s.shown.UTC || !s.intraday() {
		return 0
	}
	_, off := s.cfg.Now().Zone()
	return int64(off)
}

// timeOf is the moment a row's day and time name on the chart's time axis.
func (s *Shell) timeOf(r *dateRow) int64 {
	t := r.day.Unix()
	if s.intraday() {
		t += int64(r.mins)*60 - s.axisOffset()
	}
	return t
}

// rowAt gives a row the day and time that the moment t has on the chart's time axis.
func (s *Shell) rowAt(r *dateRow, t int64) {
	at := time.Unix(t+s.axisOffset(), 0).UTC()
	y, m, d := at.Date()
	r.set(time.Date(y, m, d, 0, 0, 0, 0, time.UTC), at.Hour()*60+at.Minute())
}

// openGoTo opens the dialog on the tab it had last, with the keyboard in its first date field. While a
// modal dialog is open it does nothing.
func (s *Shell) openGoTo() {
	g := &s.goTo
	if g.dialog.IsOpen(&s.host) || s.host.Modal() {
		return
	}
	if g.went {
		g.single.set(g.lastDay, g.lastMins)
	} else {
		g.single.set(s.today(), 0)
	}
	g.slot = s.slot
	s.showGoToTab()
	g.dialog.Open(&s.host, &s.bottom.goTo.Button)
}

// showGoToTab sets the selected tab up: the Date tab's calendar on its day, and the range on the bars
// the chart shows now.
func (s *Shell) showGoToTab() {
	g := &s.goTo
	g.cal.To, g.end = time.Time{}, false
	if g.tabs.Selected == goToRange {
		if from, to, ok := s.chart.VisibleTimes(); ok {
			s.rowAt(&g.from, from)
			s.rowAt(&g.to, to)
		} else {
			g.from.set(s.today(), 0)
			g.to.set(s.today(), 0)
		}
		g.cal.Day, g.cal.To = g.from.day, g.to.day
		g.cal.Show(g.from.day)
		g.focus = &g.from.date
		return
	}
	g.cal.Day = g.single.day
	g.cal.Show(g.single.day)
	g.focus = &g.single.date
}

// goToReady is whether Go to has somewhere to go: a chart with bars, or one that is loading; no day
// after today; and a range that doesn't end before it starts.
func (s *Shell) goToReady() bool {
	g, today := &s.goTo, s.today()
	if d := s.chart.Data(); s.loads.Pending() == "" && (d == nil || len(d.Bars) == 0 || s.loadErr != nil) {
		return false
	}
	if g.tabs.Selected == goToRange {
		return !g.to.day.After(today) && s.timeOf(&g.from) <= s.timeOf(&g.to)
	}
	return !g.single.day.After(today)
}

// layoutGoTo is the dialog's body: the tabs, the fields of the selected one and the calendar. It reads
// what they were asked to do first.
func (s *Shell) layoutGoTo(gtx layout.Context) layout.Dimensions {
	if d, ok := s.onSlotLayout(s.goTo.slot, gtx, s.layoutGoTo); ok {
		return d
	}
	g, th := &s.goTo, s.th
	ranged := g.tabs.Selected == goToRange
	if g.tabs.Changed(gtx) {
		ranged = g.tabs.Selected == goToRange
		s.showGoToTab()
	}
	rows := [...]*dateRow{&g.single, nil}
	if ranged {
		rows = [...]*dateRow{&g.from, &g.to}
	}
	intraday := s.intraday()

	// The fields: a date that is typed is the calendar's day.
	entered, escaped := false, false
	for i, r := range rows {
		if r == nil {
			continue
		}
		if r.update(gtx) {
			switch {
			case !ranged:
				g.cal.Day = r.day
			case i == 0:
				g.cal.Day = r.day
			default:
				g.cal.To = r.day
			}
			g.cal.Show(r.day)
		}
		for _, f := range [...]*kit.TextField{&r.date, &r.clock} {
			if _, ok := f.Submitted(gtx); ok {
				entered = true
			}
			escaped = f.Escaped(gtx) || escaped
		}
		if ranged && r.focused(gtx) {
			g.end = i == 1
		}
	}
	// The calendar: the days that can be picked, and the day that was.
	today := s.today()
	g.cal.Min, g.cal.Max = time.Time{}, today
	if ranged && g.end {
		g.cal.Min = g.from.day
	} else if ranged && g.to.day.Before(today) {
		g.cal.Max = g.to.day
	}
	if day, ok := g.cal.Picked(gtx); ok {
		switch {
		case !ranged:
			g.single.set(day, g.single.mins)
			g.cal.Day = day
		case !g.end:
			g.from.set(day, g.from.mins)
			g.cal.Day, g.end, g.focus = day, true, &g.to.date
		default:
			g.to.set(day, g.to.mins)
			g.cal.To = day
		}
	}
	ready := s.goToReady()
	if g.ok.Disabled == ready {
		g.ok.Disabled = !ready // the foot is laid out before the body: the next frame shows it
		gtx.Execute(op.InvalidateCmd{})
	}
	switch {
	case escaped, g.cancel.Clicked(gtx):
		g.dialog.Close(&s.host)
	case g.ok.Clicked(gtx) || entered:
		if ready {
			s.goToGo()
			gtx.Execute(op.InvalidateCmd{}) // the chart is under the dialog: its frame is the next
		}
	}
	if !g.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	if f := g.focus; f != nil {
		g.focus = nil
		f.Focus(gtx)
		f.SetText(f.Text()) // the caret at the text's end, nothing selected
	}

	dp := gtx.Dp
	width := gtx.Constraints.Max.X
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(width, gtx.Constraints.Max.Y)}
	y := g.tabs.Layout(tgtx, th).Size.Y + dp(goToTabsGap)
	for i, r := range rows {
		if r == nil {
			continue
		}
		if i > 0 {
			y += dp(goToRowGap)
		}
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		s.layoutDateRow(gtx, r, intraday)
		at.Pop()
		y += dp(goToField)
	}
	y += dp(goToTabsGap)
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	cal := g.cal.Layout(gtx, th, today)
	at.Pop()
	return layout.Dimensions{Size: image.Pt(width, y+cal.Size.Y+dp(goToEnd))}
}

// layoutDateRow draws a row's two fields, each with its icon at its right end. The time is a field for
// bars within the day; for longer ones it shows 00:00 and can't be typed in, as on tradingview.com.
func (s *Shell) layoutDateRow(gtx layout.Context, r *dateRow, intraday bool) {
	th, dp := s.th, gtx.Dp
	icon := func(ic *icons.Icon, fieldWidth unit.Dp) {
		off := dp(fieldWidth) - dp(goToIconInset) - dp(goToFieldIcon) + (dp(goToFieldIcon)-dp(goToIcon))/2
		defer op.Offset(image.Pt(off, (dp(goToField)-dp(goToIcon))/2)).Push(gtx.Ops).Pop()
		ic.Draw(gtx, goToIcon, th.Muted)
	}
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(dp(goToDateWidth), dp(goToField))}
	r.date.Layout(fgtx, th, &s.focus)
	icon(icons.Calendar, goToDateWidth)

	defer op.Offset(image.Pt(dp(goToDateWidth)+dp(goToFieldGap), 0)).Push(gtx.Ops).Pop()
	if intraday {
		fgtx.Constraints = layout.Constraints{Max: image.Pt(dp(goToTimeWidth), dp(goToField))}
		r.clock.Layout(fgtx, th, &s.focus)
	} else {
		box := image.Rect(0, 0, dp(goToTimeWidth), dp(goToField))
		kit.Fill(gtx, box, dp(goToRadius), th.Hover)
		kit.Border(gtx, box, dp(goToRadius), th.Border)
		col := th.DisabledText
		if th.Name == theme.Light.Name {
			col = th.Muted // tradingview.com's light field is darker than its other disabled text
		}
		const none = "00:00"
		size := th.Measure(gtx, none, kit.Roomy)
		at := op.Offset(image.Pt(dp(8), (box.Dy()-size.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, none, kit.Roomy, col)
		at.Pop()
	}
	icon(icons.Clock, goToTimeWidth)
}

// goToGo does what the dialog's fields ask for, closes it and remembers the Date tab's day.
func (s *Shell) goToGo() {
	g := &s.goTo
	ranged := g.tabs.Selected == goToRange
	from, to := s.timeOf(&g.single), int64(0)
	if ranged {
		from, to = s.timeOf(&g.from), s.timeOf(&g.to)
	} else {
		g.lastDay, g.lastMins, g.went = g.single.day, g.single.mins, true
	}
	g.dialog.Close(&s.host)
	s.goToCharts(goToWait{ranged: ranged, from: from, to: to})
}

// goToTime shows the time, or the range, that w has. When it starts before the bars on screen and the
// source may have older ones, those are loaded first: as many as reach back to it on this interval,
// series.MaxBars at most. While the chart is loading, it waits for that load's bars.
func (s *Shell) goToTime(w goToWait) {
	if s.loads.Pending() != "" {
		w.on, w.key, w.bars = true, s.asked, s.askedBars
		s.goTo.wait = w
		return
	}
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.loadErr != nil {
		return
	}
	if w.from < d.Bars[0].Time && !s.goTo.loadedAll && s.askedBars < series.MaxBars {
		need := barsIn(s.cfg.Now().Unix()-w.from, d.Tf, s.askedBars)
		need = min(need+goToSpare, series.MaxBars)
		if need > s.askedBars {
			w.on, w.key, w.bars = true, loadKey{s.shown.Symbol, s.shown.TF}, need
			s.goTo.wait = w
			s.load(s.shown.Symbol, s.shown.TF, need)
			return
		}
	}
	s.showTime(w)
}

// goToKeepsView is whether the load that has just ended brought older bars of the chart on screen for
// Go to: those take the place of the ones there with the view as it is (chart.ReplaceSeries), so that
// the zoom and a price scale set by hand stay, as on tradingview.com.
func (s *Shell) goToKeepsView(l *loaded) bool {
	w, d := &s.goTo.wait, s.chart.Data()
	return w.on && w.key == s.asked && d != nil && len(d.Bars) > 0 && len(l.data.Bars) > 0 &&
		d.Symbol == l.data.Symbol && d.Tf == l.data.Tf
}

// showTime puts the chart on the time, or the range, of w with the bars it has.
//
// A time is shown by the bar it is in, in the plot's middle; a time that no bar has, as a day the market
// was closed, by the next bar; a time before the first bar by the first, and one after the last by the
// last (chart.GoToNearest, which goes by the bars the chart draws: on Renko those aren't the data's).
// tradingview.com says nothing when the data starts later than the date, and neither does this.
//
// A range is shown from the first bar at or after its start to the first at or after its end.
func (s *Shell) showTime(w goToWait) {
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return
	}
	bars := d.Bars
	// after is the index of the first bar later than t.
	after := func(t int64) int { return sort.Search(len(bars), func(i int) bool { return bars[i].Time > t }) }
	if w.ranged {
		to := bars[len(bars)-1].Time
		if i := after(w.to - 1); i < len(bars) {
			to = bars[i].Time
		}
		s.chart.FitTimeRange(w.from, to)
		return
	}
	// The bar the time is in is the last one that opened at or before it, when the time is within the
	// bar's length of its opening: the bars' own times say where a bar starts, which for a US stock's
	// hourly bars is half past. A month's bar has its month, whatever the month's length. A time further
	// on than that, as a Saturday on daily bars, is in no bar and goes to the next one.
	t := w.from
	if i := after(t) - 1; i >= 0 {
		if tf, err := series.ParseTf(d.Tf); err == nil {
			in := t-bars[i].Time < tf.Seconds
			if tf.Unit == "M" {
				in = series.BucketStart(t, tf) == series.BucketStart(bars[i].Time, tf)
			}
			if in {
				t = bars[i].Time
			}
		}
	}
	s.chart.GoToNearest(t)
}

// goToLoaded is called with a load's bars on screen: it notes whether they are all there are, and shows
// the time that waited for them.
func (s *Shell) goToLoaded(l *loaded) {
	g := &s.goTo
	g.loadedAll = l.reached || len(l.data.Bars)+l.dropped < s.askedBars
	w := g.wait
	g.wait = goToWait{}
	if w.on && w.key == s.asked {
		// Again from the start: a load that Go to found under way may not reach the date.
		w.on = false
		s.goToTime(w)
	}
}
