package kit

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/theme"
)

func day(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// calWindow is a window with cal at 20, 10 dp, and what it picked last.
type calWindow struct {
	*kittest.Window
	cal    *Calendar
	picked []time.Time
	size   image.Point
	scale  int
}

func newCalWindow(t *testing.T, scale int, cal *Calendar, today time.Time) *calWindow {
	cw := &calWindow{cal: cal, scale: scale}
	th := NewTheme(theme.Dark, shaper)
	cw.Window = kittest.New(t, image.Pt(320, 340).Mul(scale), float32(scale), func(gtx layout.Context) {
		if d, ok := cal.Picked(gtx); ok {
			cw.picked = append(cw.picked, d)
		}
		defer op.Offset(image.Pt(20, 10).Mul(scale)).Push(gtx.Ops).Pop()
		gtx.Constraints.Min = image.Point{}
		cw.size = cal.Layout(gtx, th, today).Size
	})
	return cw
}

// dp is r, which is in dp of the calendar, in px of the window.
func (cw *calWindow) dp(r image.Rectangle) image.Rectangle {
	r = r.Add(image.Pt(20, 10))
	return image.Rectangle{Min: r.Min.Mul(cw.scale), Max: r.Max.Mul(cw.scale)}
}

func (cw *calWindow) button(t *testing.T, name string) image.Rectangle {
	t.Helper()
	r, ok := cw.FindButton(name)
	if !ok {
		t.Fatalf("no button %q", name)
	}
	return r
}

func (cw *calWindow) click(t *testing.T, name string) {
	t.Helper()
	r := cw.button(t, name)
	cw.Click(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
}

// dayName is a day's name for screen readers: tradingview.com's "Tuesday 1 December 2026".
func dayName(d time.Time) string { return d.Format("Monday 2 January 2006") }

// December 2026 as tradingview.com's calendar shows it (measurements file, 9.2): the week starts on
// Monday, so the 1st, a Tuesday, is in the second column; the month's 31 days and no day of another
// month; and room for six rows whatever the month.
func TestCalendarMonth(t *testing.T) {
	for _, scale := range []int{1, 2} {
		cal := &Calendar{Month: day(2026, 12, 20)}
		cw := newCalWindow(t, scale, cal, day(2026, 12, 8))
		if cw.size != image.Pt(262, 306).Mul(scale) {
			t.Errorf("at %d× the calendar is %v, want 262 × 306 dp", scale, cw.size)
		}
		if _, ok := cw.Find("December 2026"); !ok {
			t.Errorf("at %d× the head doesn't say December 2026", scale)
		}
		last := -1
		for _, name := range []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"} {
			r, ok := cw.Find(name)
			if !ok {
				t.Fatalf("at %d× no weekday %s", scale, name)
			}
			if r.Min.X <= last || r.Min.Y < (10+46)*scale || r.Max.Y > (10+68)*scale {
				t.Errorf("at %d× the weekday %s is at %v: not after the one before, or outside the bar", scale, name, r)
			}
			last = r.Min.X
		}
		for d := 1; d <= 31; d++ {
			date := day(2026, 12, d)
			slot := d - 1 + 1 // the 1st is a Tuesday
			col, row := slot%7, slot/7
			want := cw.dp(image.Rect(38*col, 80+38*row, 38*col+34, 80+38*row+34))
			if r := cw.button(t, dayName(date)); r != want {
				t.Errorf("at %d× %s is at %v, want %v", scale, dayName(date), r, want)
			}
			text, ok := cw.Find(fmt.Sprint(d))
			if !ok {
				t.Errorf("at %d× the day %d has no number", scale, d)
			} else if cx, wx := (text.Min.X+text.Max.X)/2, (want.Min.X+want.Max.X)/2; cx < wx-scale || cx > wx+scale {
				t.Errorf("at %d× the number %d at %v isn't in the middle of its cell %v", scale, d, text, want)
			}
		}
		for _, other := range []time.Time{day(2026, 11, 30), day(2027, 1, 1)} {
			if _, ok := cw.FindButton(dayName(other)); ok {
				t.Errorf("at %d× %s, a day of another month, is shown", scale, dayName(other))
			}
		}
	}
}

// The head: a step back 3 dp from the left edge, a step on 3 dp from the right, each 34 dp, and the
// month's button in the middle between them.
func TestCalendarSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		cw := newCalWindow(t, scale, &Calendar{Month: day(2026, 12, 1)}, day(2026, 12, 8))
		if r, want := cw.button(t, "Previous month"), cw.dp(image.Rect(3, 0, 37, 34)); r != want {
			t.Errorf("at %d× the step back is at %v, want %v", scale, r, want)
		}
		if r, want := cw.button(t, "Next month"), cw.dp(image.Rect(225, 0, 259, 34)); r != want {
			t.Errorf("at %d× the step on is at %v, want %v", scale, r, want)
		}
		title := cw.button(t, "Switch to months")
		if mid := (title.Min.X + title.Max.X) / 2; mid < (20+131)*scale-scale || mid > (20+131)*scale+scale || title.Dy() != 34*scale || title.Min.Y != 10*scale {
			t.Errorf("at %d× the month's button is at %v, want 34 dp high in the middle of the head", scale, title)
		}
		text, _ := cw.Find("December 2026")
		if got, want := title.Dx(), text.Dx()+24*scale; got < want-scale || got > want+scale {
			t.Errorf("at %d× the month's button is %d px wide, want its text and 12 dp at each side, %d", scale, got, want)
		}
	}
}

// A click picks a day; a day after Max or before Min can't be picked.
func TestCalendarPick(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1), Max: day(2026, 12, 8)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	cw.click(t, dayName(day(2026, 12, 3)))
	if len(cw.picked) != 1 || !cw.picked[0].Equal(day(2026, 12, 3)) {
		t.Fatalf("a click on the 3rd picked %v", cw.picked)
	}
	cw.click(t, dayName(day(2026, 12, 9)))
	if len(cw.picked) != 1 {
		t.Errorf("a click on a day after Max picked %v", cw.picked[1:])
	}
	cal.Min = day(2026, 12, 3)
	cw.Frame()
	cw.click(t, dayName(day(2026, 12, 2)))
	if len(cw.picked) != 1 {
		t.Errorf("a click on a day before Min picked %v", cw.picked[1:])
	}
	cw.click(t, dayName(day(2026, 12, 8)))
	if len(cw.picked) != 2 || !cw.picked[1].Equal(day(2026, 12, 8)) {
		t.Errorf("a click on Max's day picked %v", cw.picked[1:])
	}
}

// The grid is one stop for Tab, after the head's three buttons. The arrows move a ring through the days,
// into the next month too, Home goes to the month's first day, and Space picks the day with the ring, as
// on tradingview.com. Enter is left to the dialog.
func TestCalendarKeys(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1), Day: day(2026, 12, 3), Max: day(2026, 12, 8)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	// The step on is off, since January is after Max: Tab goes by the two other buttons to the grid.
	for i := 0; i < 3; i++ {
		cw.Press(key.NameTab, 0)
	}
	if got := cal.Focused(); !got.Equal(day(2026, 12, 3)) {
		t.Fatalf("after three Tabs the ring is on %v, want the picked day", got)
	}
	steps := []struct {
		key  key.Name
		want time.Time
	}{
		{key.NameRightArrow, day(2026, 12, 4)},
		{key.NameDownArrow, day(2026, 12, 4)}, // the 11th is after Max
		{key.NameUpArrow, day(2026, 11, 27)},
		{key.NameRightArrow, day(2026, 11, 28)},
		{key.NameDownArrow, day(2026, 12, 5)},
		{key.NameHome, day(2026, 12, 1)},
		{key.NameLeftArrow, day(2026, 11, 30)},
	}
	for i, s := range steps {
		cw.Press(s.key, 0)
		if got := cal.Focused(); !got.Equal(s.want) {
			t.Fatalf("step %d, %s: the ring is on %v, want %v", i, s.key, got, s.want)
		}
	}
	if cal.Month.Month() != time.November {
		t.Errorf("with the ring on 30 November the calendar shows %v", cal.Month.Month())
	}
	if len(cw.picked) != 0 {
		t.Fatalf("the arrows picked %v", cw.picked)
	}
	cw.Press(key.NameReturn, 0)
	if len(cw.picked) != 0 {
		t.Errorf("Enter picked %v", cw.picked)
	}
	cw.Press(key.NameSpace, 0)
	if len(cw.picked) != 1 || !cw.picked[0].Equal(day(2026, 11, 30)) {
		t.Errorf("Space picked %v, want 30 November", cw.picked)
	}
}

// The steps at the head's sides go a month back and on: January after December is the next year's. The
// step to a month that is all after Max does nothing.
func TestCalendarChevrons(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	cw.click(t, "Next month")
	cw.Frame()
	if _, ok := cw.Find("January 2027"); !ok || cal.Month.Year() != 2027 || cal.Month.Month() != time.January {
		t.Fatalf("after December 2026 the calendar shows %s", cal.Month.Format("January 2006"))
	}
	cw.button(t, dayName(day(2027, 1, 1))) // a Friday
	cw.click(t, "Previous month")
	cw.click(t, "Previous month")
	cw.Frame()
	if _, ok := cw.Find("November 2026"); !ok {
		t.Fatalf("two steps back from January 2027 show %s", cal.Month.Format("January 2006"))
	}
	if len(cw.picked) != 0 {
		t.Errorf("the steps picked %v", cw.picked)
	}
	cal.Month, cal.Max = day(2026, 12, 1), day(2026, 12, 8)
	cw.Frame()
	cw.click(t, "Next month")
	cw.Frame()
	if cal.Month.Month() != time.December {
		t.Errorf("the step to a month after Max went to %s", cal.Month.Format("January 2006"))
	}
}

// The head's middle button goes from the days to the year's months, from those to twenty years, and back
// to the days. A year opens its months and a month its days, and neither picks a day.
func TestCalendarMonthsAndYears(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1), Day: day(2026, 12, 3), Max: day(2026, 12, 8)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	cw.click(t, "Switch to months")
	cw.Frame()
	if _, ok := cw.Find("Months"); !ok {
		t.Fatal("the bar doesn't say Months")
	}
	if _, ok := cw.Find("2026"); !ok {
		t.Error("the head doesn't say 2026")
	}
	for i, name := range []string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"} {
		r := cw.button(t, time.Month(i+1).String()+" 2026")
		if r.Min.Y != 10+80+64*(i/3) || r.Dy() != 34 {
			t.Errorf("%s is at %v, want 34 dp high in row %d", name, r, i/3)
		}
		if _, ok := cw.Find(name); !ok {
			t.Errorf("no %s", name)
		}
	}
	cw.click(t, "Switch to years")
	cw.Frame()
	if _, ok := cw.Find("2020 - 2039"); !ok {
		t.Fatal("the head doesn't say 2020 - 2039")
	}
	if _, ok := cw.Find("Years"); !ok {
		t.Error("the bar doesn't say Years")
	}
	for y := 2020; y < 2040; y++ {
		i := y - 2020
		if r := cw.button(t, fmt.Sprint(y)); r.Min.Y != 10+80+48*(i/4) || r.Dy() != 34 {
			t.Errorf("%d is at %v, want 34 dp high in row %d", y, r, i/4)
		}
	}
	// 2027 is after Max; 2024 opens its months, and March its days.
	cw.click(t, "2027")
	cw.Frame()
	if _, ok := cw.Find("Years"); !ok {
		t.Fatal("a click on a year after Max opened it")
	}
	cw.click(t, "2024")
	cw.Frame()
	if _, ok := cw.Find("Months"); !ok {
		t.Fatal("a click on 2024 didn't show its months")
	}
	cw.click(t, "March 2024")
	cw.Frame()
	if _, ok := cw.Find("March 2024"); !ok || cal.Month.Year() != 2024 || cal.Month.Month() != time.March {
		t.Fatalf("a click on March shows %s", cal.Month.Format("January 2006"))
	}
	cw.button(t, dayName(day(2024, 3, 31)))
	if len(cw.picked) != 0 || !cal.Day.Equal(day(2026, 12, 3)) {
		t.Errorf("a year and a month picked %v, the day is %v", cw.picked, cal.Day)
	}
	// From the days two clicks on the head's button are the years, and a third the days again.
	cw.click(t, "Switch to months")
	cw.Frame()
	cw.click(t, "Switch to years")
	cw.Frame()
	cw.click(t, "Switch to dates")
	cw.Frame()
	if _, ok := cw.Find("March 2024"); !ok {
		t.Error("the third click didn't come back to the days")
	}
}

// A press anywhere in the grid gives it the focus without the keyboard's ring, also between two days and
// in the first row's empty places, as on tradingview.com, where the ring isn't shown for a click.
func TestCalendarNoRingAfterAPress(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1), Day: day(2026, 12, 3)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	for _, at := range []image.Point{
		{20 + 36, 10 + 80 + 38 + 17}, // the 4 dp between Monday the 7th and Tuesday the 8th
		{20 + 17, 10 + 80 + 17},      // the first row's empty Monday
		{20 + 38 + 17, 10 + 80 + 17}, // the 1st
	} {
		cw.Click(float32(at.X), float32(at.Y))
		cw.Frame()
		if !cal.focused || cal.keyed {
			t.Errorf("after a press at %v: the grid has the focus %v and shows the ring %v", at, cal.focused, cal.keyed)
		}
		cw.Press(key.NameTab, 0) // away again
		cw.Frame()
	}
	// The first arrow key after a press shows the ring.
	cw.Click(20+36, 10+80+38+17)
	cw.Frame()
	cw.Press(key.NameRightArrow, 0)
	if !cal.keyed {
		t.Error("an arrow key after a press shows no ring")
	}
}

// Home and End go to the month's first and last day only when that day can be picked: with the 9th to
// the 31st after Max, End stays where it is, as tradingview.com's did with the ring on the 1st of a month
// whose end was after today.
func TestCalendarHomeAndEndAtTheBounds(t *testing.T) {
	cal := &Calendar{Month: day(2026, 12, 1), Day: day(2026, 12, 5), Min: day(2026, 12, 3), Max: day(2026, 12, 8)}
	cw := newCalWindow(t, 1, cal, day(2026, 12, 8))
	for i := 0; i < 2; i++ { // both steps lead to months with nothing to pick: the middle button, then the grid
		cw.Press(key.NameTab, 0)
	}
	if got := cal.Focused(); !got.Equal(day(2026, 12, 5)) {
		t.Fatalf("the ring is on %v, want the 5th", got)
	}
	cw.Press(key.NameEnd, 0)
	cw.Press(key.NameHome, 0)
	if got := cal.Focused(); !got.Equal(day(2026, 12, 5)) {
		t.Errorf("End and Home with the month's ends out of bounds moved the ring to %v", got)
	}
	cal.Min, cal.Max = time.Time{}, time.Time{}
	cw.Frame()
	cw.Press(key.NameEnd, 0)
	if got := cal.Focused(); !got.Equal(day(2026, 12, 31)) {
		t.Errorf("End moved the ring to %v, want the 31st", got)
	}
	cw.Press(key.NameHome, 0)
	if got := cal.Focused(); !got.Equal(day(2026, 12, 1)) {
		t.Errorf("Home moved the ring to %v, want the 1st", got)
	}
}

// SetTextCaret puts a text in the field with the caret where it is told, within the text.
func TestSetTextCaret(t *testing.T) {
	var f TextField
	f.SetTextCaret("2025-07-10", 9)
	if f.Text() != "2025-07-10" || f.Caret() != 9 {
		t.Errorf("the field has %q with the caret at %d, want 2025-07-10 and 9", f.Text(), f.Caret())
	}
	f.SetTextCaret("14:3", 99)
	if f.Caret() != 4 {
		t.Errorf("a caret past the text is at %d, want its end, 4", f.Caret())
	}
	f.SetTextCaret("14:3", -1)
	if f.Caret() != 0 {
		t.Errorf("a caret before the text is at %d, want 0", f.Caret())
	}
}
