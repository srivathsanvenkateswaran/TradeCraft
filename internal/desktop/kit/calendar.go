package kit

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
)

// Lengths of the calendar, in dp: those of tradingview.com's Go to dialog (tradingview-ui-measurements.md,
// 9.2).
const (
	calCell     unit.Dp = 34 // a day, a month, a year and the head's buttons
	calGap      unit.Dp = 4  // between two days
	calRadius   unit.Dp = 8
	calHeadSide unit.Dp = 3  // from the calendar's edge to a step button
	calTitlePad unit.Dp = 12 // at each side of the middle button's text
	calBarTop   unit.Dp = 46 // the bar of weekdays: 12 under the head
	calBarH     unit.Dp = 22
	calBarR     unit.Dp = 6
	calGridTop  unit.Dp = 80  // 12 under the bar
	calGridH    unit.Dp = 226 // six rows of days, whatever the month has
	calWide     unit.Dp = 262 // seven days and six gaps
	calIcon     unit.Dp = 18  // a step's chevron
	// Today's mark is a line under its number.
	calMarkW, calMarkH, calMarkLeft, calMarkTop unit.Dp = 20, 2, 7, 27
	// The keyboard's ring is around the cell, calRingGap away from it.
	calRingGap unit.Dp = 2
	// Months are three in a row and years four, with calPartGap between two and these from row to row.
	calPartGap  unit.Dp = 3
	calMonthRow unit.Dp = 64
	calYearRow  unit.Dp = 48
	calYears            = 20 // on a page of years
)

// calView is what the calendar's grid shows.
type calView uint8

const (
	calDays   calView = iota // the days of Month
	calMonths                // the months of Month's year
	calDecade                // the twenty years Month's is in
)

var (
	calWeekdays = [...]string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"}
	calBarNames = [...]string{calMonths: "Months", calDecade: "Years"}
	// The names of the head's buttons for screen readers, by view: tradingview.com's start with these.
	calPrevNames  = [...]string{"Previous month", "Previous year", "Previous years"}
	calNextNames  = [...]string{"Next month", "Next year", "Next years"}
	calTitleNames = [...]string{"Switch to months", "Switch to years", "Switch to dates"}
)

// Calendar is a month of days to pick one from: tradingview.com's, in its Go to dialog. Under a head with
// the month and a step to either side is a bar of weekdays, Monday first, and the month's days in rows of
// seven; the days of other months aren't shown. Today has a line under its number, the picked day the
// main button's fill, and with To the days from Day to To are marked as a range. The head's middle
// button shows the year's months to choose from, then twenty years, then the days again.
//
// The caller keeps it between frames, asks Picked and sets Day, or To, to what was picked. Dates are
// read by their year, month and day in their own zone.
//
// A click picks a day. For Tab the grid is one stop after the head's three buttons: the arrows move a ring
// through the days, into the months beside too, Home goes to the month's first day and End to its last,
// and Space picks the day with the ring. Enter is left for the dialog the calendar is in.
type Calendar struct {
	Month time.Time // any time in the month shown; zero: Day's, or today's
	Day   time.Time // the picked day; zero: none
	// To, when set, is the last day of a range that starts with Day.
	To time.Time
	// Min and Max, when set, are the first and the last day that can be picked.
	Min, Max time.Time

	view              calView
	prev, next, title Area
	picked            time.Time
	hasPicked         bool
	focused           bool
	keyed             bool      // the focus is the keyboard's: the ring shows
	byPress           bool      // a press on the grid asked for the focus that comes next
	ring              time.Time // the day, month or year with the ring
	hover, pressed    int       // the cell under the pointer and the one it went down on, or -1
	inited            bool
	today             time.Time // as of the last Layout
	px                float32   // px per dp then
}

// civil is t's day at midnight UTC: what the calendar counts in.
func civil(t time.Time) time.Time {
	if t.IsZero() {
		return t
	}
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Focused is the day with the keyboard's ring, or the zero time while the grid hasn't the focus or shows
// months or years.
func (c *Calendar) Focused() time.Time {
	if !c.focused || c.view != calDays {
		return time.Time{}
	}
	return c.ring
}

// Show shows the days of the month that t is in, whatever the grid showed.
func (c *Calendar) Show(t time.Time) {
	c.Month, c.view = t, calDays
	c.hover, c.pressed = -1, -1
}

// Picked is the day that a click or Space picked since it was asked last, at midnight UTC.
func (c *Calendar) Picked(gtx layout.Context) (time.Time, bool) {
	c.update(gtx)
	d, ok := c.picked, c.hasPicked
	c.hasPicked = false
	return d, ok
}

// month is the first day of the month shown.
func (c *Calendar) month() time.Time {
	m := c.Month
	if m.IsZero() {
		m = c.Day
	}
	if m.IsZero() {
		m = c.today
	}
	if m.IsZero() {
		m = time.Unix(0, 0).UTC()
	}
	y, mo, _ := m.Date()
	return time.Date(y, mo, 1, 0, 0, 0, 0, time.UTC)
}

// cells is how many cells the grid has, and cell the first day of the i-th: a day, a month or a year.
func (c *Calendar) cells() int {
	switch c.view {
	case calMonths:
		return 12
	case calDecade:
		return calYears
	}
	m := c.month()
	return m.AddDate(0, 1, -1).Day()
}

func (c *Calendar) cell(i int) time.Time {
	m := c.month()
	switch c.view {
	case calMonths:
		return time.Date(m.Year(), time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)
	case calDecade:
		return time.Date(m.Year()-mod(m.Year(), calYears)+i, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return m.AddDate(0, 0, i)
}

// index is the cell that d is in, or -1.
func (c *Calendar) index(d time.Time) int {
	if d.IsZero() {
		return -1
	}
	m := c.month()
	switch c.view {
	case calMonths:
		if d.Year() == m.Year() {
			return int(d.Month()) - 1
		}
	case calDecade:
		if first := m.Year() - mod(m.Year(), calYears); d.Year() >= first && d.Year() < first+calYears {
			return d.Year() - first
		}
	default:
		if d.Year() == m.Year() && d.Month() == m.Month() {
			return d.Day() - 1
		}
	}
	return -1
}

func mod(a, n int) int { return (a%n + n) % n }

// span is the first and the last day of the cell that starts with d.
func (c *Calendar) span(d time.Time) (first, last time.Time) {
	switch c.view {
	case calMonths:
		return d, d.AddDate(0, 1, -1)
	case calDecade:
		return d, d.AddDate(1, 0, -1)
	}
	return d, d
}

// allowed is whether the cell that starts with d has a day that can be picked.
func (c *Calendar) allowed(d time.Time) bool {
	first, last := c.span(d)
	if lo := civil(c.Min); !lo.IsZero() && last.Before(lo) {
		return false
	}
	if hi := civil(c.Max); !hi.IsZero() && first.After(hi) {
		return false
	}
	return true
}

// step is the month shown after n steps of the head's buttons: months, years or pages of years.
func (c *Calendar) step(n int) time.Time {
	m := c.month()
	switch c.view {
	case calMonths:
		return m.AddDate(n, 0, 0)
	case calDecade:
		return m.AddDate(n*calYears, 0, 0)
	}
	return m.AddDate(0, n, 0)
}

// canStep is whether n steps lead to a page with something to pick.
func (c *Calendar) canStep(n int) bool {
	to := c.step(n)
	var first, last time.Time
	switch c.view {
	case calMonths:
		first = time.Date(to.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		last = first.AddDate(1, 0, -1)
	case calDecade:
		first = time.Date(to.Year()-mod(to.Year(), calYears), 1, 1, 0, 0, 0, 0, time.UTC)
		last = first.AddDate(calYears, 0, -1)
	default:
		first, last = to, to.AddDate(0, 1, -1)
	}
	if lo := civil(c.Min); !lo.IsZero() && last.Before(lo) {
		return false
	}
	if hi := civil(c.Max); !hi.IsZero() && first.After(hi) {
		return false
	}
	return true
}

// rect is where cell i is in the calendar, in px.
func (c *Calendar) rect(i int) image.Rectangle {
	px := func(dp float32) int { return int(math.Round(float64(dp * c.px))) }
	top, h := float32(calGridTop), float32(calCell)
	switch c.view {
	case calMonths:
		w := (float32(calWide) - 2*float32(calPartGap)) / 3
		x, y := float32(i%3)*(w+float32(calPartGap)), top+float32(i/3)*float32(calMonthRow)
		return image.Rect(px(x), px(y), px(x+w), px(y+h))
	case calDecade:
		w := (float32(calWide) - 3*float32(calPartGap)) / 4
		x, y := float32(i%4)*(w+float32(calPartGap)), top+float32(i/4)*float32(calYearRow)
		return image.Rect(px(x), px(y), px(x+w), px(y+h))
	}
	slot := i + mod(int(c.month().Weekday())-1, 7) // Monday is the first column
	pitch := float32(calCell + calGap)
	x, y := float32(slot%7)*pitch, top+float32(slot/7)*pitch
	return image.Rect(px(x), px(y), px(x+h), px(y+h))
}

// at is the cell at p, or -1.
func (c *Calendar) at(p image.Point) int {
	for i, n := 0, c.cells(); i < n; i++ {
		if p.In(c.rect(i)) {
			return i
		}
	}
	return -1
}

// choose does what a click or Space on cell i does: it picks a day, or opens a year's months or a
// month's days.
func (c *Calendar) choose(i int) {
	if i < 0 || i >= c.cells() {
		return
	}
	d := c.cell(i)
	if !c.allowed(d) {
		return
	}
	switch c.view {
	case calDays:
		c.picked, c.hasPicked, c.ring = d, true, d
	case calMonths:
		c.Month, c.view = d, calDays
		c.ring = c.rest()
	case calDecade:
		// The year's months, with the ring on the month that was shown.
		c.Month, c.view = time.Date(d.Year(), c.month().Month(), 1, 0, 0, 0, 0, time.UTC), calMonths
		c.ring = c.rest()
	}
	c.hover, c.pressed = -1, -1
}

// rest is where the ring is when the focus comes to the grid: the picked day's cell when the page has
// it, else today's, else the first that can be picked.
func (c *Calendar) rest() time.Time {
	for _, d := range [...]time.Time{civil(c.Day), c.today} {
		if i := c.index(d); i >= 0 && c.allowed(c.cell(i)) {
			return c.cell(i)
		}
	}
	for i, n := 0, c.cells(); i < n; i++ {
		if d := c.cell(i); c.allowed(d) {
			return d
		}
	}
	return c.cell(0)
}

// move takes the ring by a key: days by one and by seven, months by one and three, years by one and
// four. A cell that can't be picked isn't gone to. On another page the calendar shows that page.
func (c *Calendar) move(name key.Name) {
	i := c.index(c.ring)
	if i < 0 {
		c.ring = c.rest()
		return
	}
	across, down := 1, 7
	switch c.view {
	case calMonths:
		down = 3
	case calDecade:
		down = 4
	}
	by := 0
	switch name {
	case key.NameLeftArrow:
		by = -across
	case key.NameRightArrow:
		by = across
	case key.NameUpArrow:
		by = -down
	case key.NameDownArrow:
		by = down
	case key.NameHome:
		by = -i
	case key.NameEnd:
		by = c.cells() - 1 - i
	}
	var to time.Time
	switch c.view {
	case calMonths:
		to = c.ring.AddDate(0, by, 0)
	case calDecade:
		to = c.ring.AddDate(by, 0, 0)
	default:
		to = c.ring.AddDate(0, 0, by)
	}
	if by == 0 || !c.allowed(to) {
		return
	}
	c.ring = to
	if c.index(to) < 0 {
		c.Month = time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
}

// update reads the head's clicks, the pointer on the grid and the keys.
func (c *Calendar) update(gtx layout.Context) {
	if !c.inited {
		c.inited, c.hover, c.pressed = true, -1, -1
		// Enter isn't the buttons': the dialog's main button gets it, as on tradingview.com.
		c.prev.spaceOnly, c.next.spaceOnly, c.title.spaceOnly = true, true, true
	}
	if !gtx.Enabled() {
		return
	}
	for c.prev.Clicked(gtx) {
		if c.canStep(-1) {
			c.Month = c.step(-1)
		}
	}
	for c.next.Clicked(gtx) {
		if c.canStep(1) {
			c.Month = c.step(1)
		}
	}
	for c.title.Clicked(gtx) {
		c.Month = c.month()
		c.view = (c.view + 1) % 3
		c.hover, c.pressed = -1, -1
		c.ring = c.rest()
	}
	for {
		ev, ok := gtx.Event(
			pointer.Filter{Target: c, Kinds: pointer.Enter | pointer.Leave | pointer.Move | pointer.Press | pointer.Release | pointer.Cancel},
			key.FocusFilter{Target: c},
			key.Filter{Focus: c, Name: key.NameLeftArrow},
			key.Filter{Focus: c, Name: key.NameRightArrow},
			key.Filter{Focus: c, Name: key.NameUpArrow},
			key.Filter{Focus: c, Name: key.NameDownArrow},
			key.Filter{Focus: c, Name: key.NameHome},
			key.Filter{Focus: c, Name: key.NameEnd},
			key.Filter{Focus: c, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		switch e := ev.(type) {
		case key.FocusEvent:
			if c.focused = e.Focus; e.Focus {
				// The focus that a press asked for shows no ring, wherever in the grid the press was.
				c.keyed = !c.byPress
				c.byPress = false
				if c.index(c.ring) < 0 || c.keyed {
					c.ring = c.rest()
				}
			}
		case key.Event:
			if e.State != key.Press || !c.focused {
				break
			}
			c.keyed = true
			if e.Name == key.NameSpace {
				c.choose(c.index(c.ring))
			} else {
				c.move(e.Name)
			}
		case pointer.Event:
			p := e.Position.Round()
			switch e.Kind {
			case pointer.Enter, pointer.Move:
				c.hover = c.at(p)
			case pointer.Leave:
				c.hover = -1
			case pointer.Cancel:
				c.hover, c.pressed = -1, -1
			case pointer.Press:
				c.hover, c.pressed = c.at(p), -1
				if e.Source != pointer.Mouse || e.Buttons == pointer.ButtonPrimary {
					c.pressed = c.hover
				}
				// The grid gets the focus, as the day that is clicked does on tradingview.com, without a ring.
				c.keyed, c.byPress = false, !c.focused
				if i := c.hover; i >= 0 && c.allowed(c.cell(i)) {
					c.ring = c.cell(i)
				}
				gtx.Execute(key.FocusCmd{Tag: c})
			case pointer.Release:
				if i := c.at(p); i >= 0 && i == c.pressed {
					c.choose(i)
				}
				c.pressed = -1
			}
		}
	}
}

// calBarFill is the fill of the bar of weekdays: tradingview.com's, which in the light theme is paler
// than the fill under the pointer.
func calBarFill(th *Theme) color.NRGBA {
	if th.Name == theme.Light.Name {
		return theme.Hex("#f9f9f9")
	}
	return th.Hover
}

// Layout draws the calendar, 262 dp wide and 306 dp high, with today marked.
func (c *Calendar) Layout(gtx layout.Context, th *Theme, today time.Time) layout.Dimensions {
	c.today, c.px = civil(today), gtx.Metric.PxPerDp
	view, month, hover, ringed, ringAt := c.view, c.month(), c.hover, c.focused && c.keyed, c.ring
	c.update(gtx)
	if gtx.Enabled() && (c.view != view || !c.month().Equal(month) || c.hover != hover || (c.focused && c.keyed) != ringed || !c.ring.Equal(ringAt)) {
		gtx.Execute(op.InvalidateCmd{}) // what was found here shows in the next frame
	}
	dp := gtx.Dp
	size := image.Pt(dp(calWide), dp(calGridTop+calGridH))
	cell, radius := dp(calCell), dp(calRadius)
	m := c.month()

	// The head.
	title := m.Format("January 2006")
	switch c.view {
	case calMonths:
		title = strconv.Itoa(m.Year())
	case calDecade:
		first := m.Year() - mod(m.Year(), calYears)
		title = strconv.Itoa(first) + " - " + strconv.Itoa(first+calYears-1)
	}
	headButton := func(a *Area, x, w int, name string, draw func(col color.NRGBA)) {
		a.Label = name
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		box := image.Pt(w, cell)
		col := th.Text
		switch {
		case a.Disabled:
			col = th.DisabledText
		case a.Hovered():
			Fill(gtx, image.Rectangle{Max: box}, radius, th.Hover)
			col = th.Strong
		}
		draw(col)
		a.Layout(gtx, th, box, calRadius)
		at.Pop()
	}
	chevron := func(ic *icons.Icon) func(color.NRGBA) {
		return func(col color.NRGBA) {
			off := (cell - dp(calIcon)) / 2
			defer op.Offset(image.Pt(off, off)).Push(gtx.Ops).Pop()
			ic.Draw(gtx, calIcon, col)
		}
	}
	c.prev.Disabled, c.next.Disabled = !c.canStep(-1), !c.canStep(1)
	headButton(&c.prev, dp(calHeadSide), cell, calPrevNames[c.view], chevron(icons.ChevronLeft))
	text := th.Measure(gtx, title, wide)
	titleW := text.X + 2*dp(calTitlePad)
	headButton(&c.title, (size.X-titleW)/2, titleW, calTitleNames[c.view], func(col color.NRGBA) {
		defer op.Offset(image.Pt(dp(calTitlePad), (cell-text.Y)/2)).Push(gtx.Ops).Pop()
		th.Label(gtx, title, wide, col)
	})
	headButton(&c.next, size.X-dp(calHeadSide)-cell, cell, calNextNames[c.view], chevron(icons.ChevronRight))

	// The bar: the weekdays, as far apart as they are from the bar's ends twice, or the view's name.
	bar := image.Rect(0, dp(calBarTop), size.X, dp(calBarTop+calBarH))
	Fill(gtx, bar, dp(calBarR), calBarFill(th))
	label := func(s string, x int) {
		sz := th.Measure(gtx, s, Roomy)
		defer op.Offset(image.Pt(x, bar.Min.Y+(bar.Dy()-sz.Y)/2)).Push(gtx.Ops).Pop()
		th.Label(gtx, s, Roomy, th.Muted)
	}
	if c.view == calDays {
		var widths [7]int
		total := 0
		for i, s := range calWeekdays {
			widths[i] = th.Measure(gtx, s, Roomy).X
			total += widths[i]
		}
		room := float32(size.X-total) / 7
		x := room / 2
		for i, s := range calWeekdays {
			label(s, int(math.Round(float64(x))))
			x += float32(widths[i]) + room
		}
	} else {
		name := calBarNames[c.view]
		label(name, (size.X-th.Measure(gtx, name, Roomy).X)/2)
	}

	// The grid.
	from, to := civil(c.Day), civil(c.To)
	for i, n := 0, c.cells(); i < n; i++ {
		d, r := c.cell(i), c.rect(i)
		first, last := c.span(d)
		// An end of the range, or the one picked day; a month or a year that the picked day is in.
		end := c.view == calDays && (d.Equal(from) || d.Equal(to))
		inside := !from.IsZero() && !last.Before(from) && !first.After(from)
		if !from.IsZero() && !to.IsZero() {
			inside = !last.Before(from) && !first.After(to)
		}
		ok := c.allowed(d)
		col := th.Text
		switch {
		case !ok:
			col = th.DisabledText
		case end:
			Fill(gtx, r, radius, th.ToggleOnBg)
			col = th.ToggleOnText
		case inside && (c.view != calDays || !to.IsZero()), i == c.hover:
			Fill(gtx, r, radius, th.Hover)
			col = th.Strong
		}
		var s string
		switch c.view {
		case calMonths:
			s = d.Format("Jan")
		case calDecade:
			s = strconv.Itoa(d.Year())
		default:
			s = strconv.Itoa(d.Day())
		}
		sz := th.Measure(gtx, s, wide)
		at := op.Offset(image.Pt(r.Min.X+(r.Dx()-sz.X)/2, r.Min.Y+(r.Dy()-sz.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, s, wide, col)
		at.Pop()
		if c.view == calDays && d.Equal(c.today) {
			mark := image.Rect(dp(calMarkLeft), dp(calMarkTop), dp(calMarkLeft+calMarkW), dp(calMarkTop+calMarkH)).Add(r.Min)
			Fill(gtx, mark, dp(calMarkH)/2, col)
		}
		if c.focused && c.keyed && d.Equal(c.ring) {
			gap, width := dp(calRingGap), dp(focusRing)
			inner := r.Inset(-gap)
			ring(gtx.Ops, inner.Inset(-width), radius+gap+width, inner, radius+gap, th.Accent)
		}
		// Its name for screen readers: tradingview.com's "Tuesday 1 December 2026" and "December 2026".
		name := s
		switch c.view {
		case calDays:
			name = d.Format("Monday 2 January 2006")
		case calMonths:
			name = d.Format("January 2006")
		}
		area := clip.Rect(r).Push(gtx.Ops)
		semantic.Button.Add(gtx.Ops)
		semantic.EnabledOp(ok && gtx.Enabled()).Add(gtx.Ops)
		semantic.SelectedOp(end || inside).Add(gtx.Ops)
		semantic.DescriptionOp(name).Add(gtx.Ops)
		area.Pop()
	}
	if gtx.Enabled() {
		grid := image.Rect(0, dp(calGridTop), size.X, size.Y)
		area := clip.Rect(grid).Push(gtx.Ops)
		event.Op(gtx.Ops, c)
		area.Pop()
		if i := c.hover; i >= 0 && c.allowed(c.cell(i)) {
			area := clip.Rect(c.rect(i)).Push(gtx.Ops)
			pointer.CursorPointer.Add(gtx.Ops)
			area.Pop()
		}
	}
	return layout.Dimensions{Size: size}
}
