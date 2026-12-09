package shell

import (
	"context"
	"image"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The dialog's sizes, as measured on tradingview.com (measurements file, section 9.2): a card of 302 dp,
// 565 dp high with one row of fields and 615 with the range's two; a head of 68, tabs of 32, the fields
// 17 under them, the calendar 17 under the fields and 25 over the foot of 66.
func TestGoToSizes(t *testing.T) {
	for _, scale := range []int{1, 2} {
		ts := clockShell(t, daily, time.UTC, stepBars(400, 24*time.Hour, day0), image.Pt(1280*scale, 800*scale), float32(scale))
		px := func(r image.Rectangle) image.Rectangle {
			return image.Rectangle{Min: r.Min.Mul(scale), Max: r.Max.Mul(scale)}
		}
		ts.openGoToByKey(t)
		ts.w.Frame()
		card := ts.goTo.dialog.Rect()
		if card.Size() != image.Pt(302, 565).Mul(scale) {
			t.Errorf("at %d× the card is %v, want 302 × 565 dp", scale, card.Size())
		}
		if mid := card.Min.Add(card.Max).Div(2); mid.X != 640*scale || mid.Y < 400*scale-1 || mid.Y > 400*scale+1 {
			t.Errorf("at %d× the card at %v isn't in the window's middle", scale, card)
		}
		in := func(r image.Rectangle) image.Rectangle { return px(r).Add(card.Min) }
		for name, want := range map[string]image.Rectangle{
			"Previous month":          in(image.Rect(23, 168, 57, 202)),
			"Next month":              in(image.Rect(245, 168, 279, 202)),
			"Monday 5 January 2026":   in(image.Rect(20, 248+38, 54, 248+38+34)),
			"Thursday 1 January 2026": in(image.Rect(20+3*38, 248, 54+3*38, 282)),
		} {
			if r, ok := ts.w.FindButton(name); !ok || r != want {
				t.Errorf("at %d× %s is at %v (%v), want %v", scale, name, r, ok, want)
			}
		}
		cancel, ok := button(t, ts.w, "Cancel"), image.Rectangle{}
		ok, _ = ts.w.FindButtonIn("Go to", card)
		if ok.Max.X != card.Min.X+282*scale || ok.Min.Y != card.Min.Y+515*scale || ok.Dy() != 34*scale {
			t.Errorf("at %d× the main button is at %v, want 34 dp high, 16 dp over the card's bottom and 20 from its right edge", scale, ok)
		}
		if cancel.Max.X != ok.Min.X-12*scale || cancel.Min.Y != ok.Min.Y {
			t.Errorf("at %d× Cancel is at %v, want 12 dp before the main button at %v", scale, cancel, ok)
		}
		for i, tab := range []string{"Date", "Custom range"} {
			r, found := ts.w.Find(tab)
			if !found || r.Min.Y < card.Min.Y+68*scale || r.Max.Y > card.Min.Y+100*scale || i == 0 && r.Min.X != card.Min.X+20*scale {
				t.Errorf("at %d× the tab %s is at %v, want in the 32 dp under the head, from 20 dp", scale, tab, r)
			}
		}
		// The range's tab: one more row of fields, and the card's top where it was.
		r, _ := ts.w.Find("Custom range")
		ts.w.Click(centre(r))
		ts.w.Frame()
		ts.w.Frame()
		ranged := ts.goTo.dialog.Rect()
		if ranged.Size() != image.Pt(302, 615).Mul(scale) || ranged.Min != card.Min {
			t.Errorf("at %d× the range's card is %v, want 302 × 615 dp with its top left at %v", scale, ranged, card.Min)
		}
		if r, ok := ts.w.FindButton("Previous month"); !ok || r != in(image.Rect(23, 218, 57, 252)) {
			t.Errorf("at %d× with two rows the step back is at %v, want %v", scale, r, in(image.Rect(23, 218, 57, 252)))
		}
	}
}

// The date field writes its digits as YYYY-MM-DD and the time field as HH:mm, as tradingview.com's do.
func TestGoToMasks(t *testing.T) {
	for _, tc := range []struct{ was, now, want string }{
		{"", "2", "2"}, {"202", "2025", "2025-"}, {"2025-", "2025-0", "2025-0"}, {"2025-0", "2025-07", "2025-07-"},
		{"2025-07-0", "2025-07-04", "2025-07-04"}, {"2025-07-04", "2025-07-041", "2025-07-04"},
		// Deleting: the dash goes alone, and doesn't come back.
		{"2025-07-", "2025-07", "2025-07"}, {"2025-07", "2025-0", "2025-0"}, {"2025-", "2025", "2025"},
		// A digit deleted before a dash leaves the dash.
		{"2025-0", "2025-", "2025-"}, {"2025-07-0", "2025-07-", "2025-07-"},
		// Letters and dashes typed are left out; the digits get theirs.
		{"", "20250704", "2025-07-04"}, {"2", "2x", "2"}, {"2025-07-", "2025-07-9", "2025-07-9"}, {"", "2025-7-4", "2025-74-"},
	} {
		if got := maskDate(tc.was, tc.now); got != tc.want {
			t.Errorf("maskDate(%q, %q) = %q, want %q", tc.was, tc.now, got, tc.want)
		}
	}
	for _, tc := range []struct{ now, want string }{
		{"1", "1"}, {"14", "14"}, {"143", "14:3"}, {"14:30", "14:30"}, {"14:", "14:"}, {"14:305", "14:30"}, {"2575", "25:75"}, {"a7", "7"},
	} {
		if got := maskTime(tc.now); got != tc.want {
			t.Errorf("maskTime(%q) = %q, want %q", tc.now, got, tc.want)
		}
	}
	for _, tc := range []struct {
		text string
		want time.Time
		ok   bool
	}{
		{"2025-07-28", date(2025, 7, 28), true}, {"1800-01-01", date(1800, 1, 1), true},
		// tradingview.com's field counts a day the month hasn't on into the next.
		{"2025-02-30", date(2025, 3, 2), true},
		{"2025-13-45", time.Time{}, false}, {"0000-00-00", time.Time{}, false}, {"2025-07-2", time.Time{}, false}, {"", time.Time{}, false},
	} {
		if got, ok := parseDate(tc.text); ok != tc.ok || !got.Equal(tc.want) {
			t.Errorf("parseDate(%q) = %v, %v; want %v, %v", tc.text, got, ok, tc.want, tc.ok)
		}
	}
	for _, tc := range []struct {
		text string
		want int
		ok   bool
	}{{"7", 7 * 60, true}, {"14:3", 14*60 + 3, true}, {"25:75", 23*60 + 59, true}, {"0930", 9*60 + 30, true}, {"", 0, false}} {
		if got, ok := looseTime(tc.text); ok != tc.ok || got != tc.want {
			t.Errorf("looseTime(%q) = %d, %v; want %d, %v", tc.text, got, ok, tc.want, tc.ok)
		}
	}
}

// The fields and the calendar follow each other; a field that is left with half a date gets its date
// back; and the dialog opens with today first and then with the date it went to last.
func TestGoToFieldsAndCalendar(t *testing.T) {
	ts := clockShell(t, hourly, time.UTC, closedBars, image.Pt(1280, 800), 1)
	g := &ts.goTo
	ts.openGoToByKey(t)
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2026-01-05" || g.single.clock.Text() != "00:00" {
		t.Fatalf("the dialog opens with %q and %q; want today and 00:00", got, g.single.clock.Text())
	}
	// The date field has the keyboard, with the caret after its text and nothing selected.
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2026-01-0" {
		t.Fatalf("a backspace in the open dialog leaves %q, want 2026-01-0", got)
	}
	// Typing a date moves the calendar to it; half a date leaves it.
	ts.overtype("20251117")
	ts.w.Frame()
	if _, ok := ts.w.Find("November 2025"); !ok || !g.cal.Day.Equal(date(2025, 11, 17)) {
		t.Errorf("after 2025-11-17 the calendar's day is %v", g.cal.Day)
	}
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if g.single.date.Text() != "2025-11-1" || !g.cal.Day.Equal(date(2025, 11, 17)) {
		t.Errorf("after a backspace the field has %q and the calendar %v", g.single.date.Text(), g.cal.Day)
	}
	// Tab leaves the field: its date is back. The time field takes "7" as 07:00 when it is left.
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2025-11-17" {
		t.Errorf("the field that was left has %q, want its date back", got)
	}
	ts.overtype("7")
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	if got := g.single.clock.Text(); got != "07:00" || g.single.mins != 7*60 {
		t.Errorf("the time field that was left with 7 has %q", got)
	}
	// A day picked in the calendar is in the field.
	press(t, ts.w, "Monday 3 November 2025")
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2025-11-03" || !g.cal.Day.Equal(date(2025, 11, 3)) {
		t.Errorf("after a click on 3 November the field has %q and the calendar %v", got, g.cal.Day)
	}
	// Esc in a field closes the dialog and goes nowhere; opened again, it has today, not what was typed.
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.openGoToByKey(t)
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2026-01-05" {
		t.Errorf("after Esc the dialog opens with %q, want today", got)
	}
	// After Go to it opens with that date and time, until the app is closed.
	ts.overtype("20260102")
	ts.w.Press(key.NameTab, 0)
	ts.w.Frame()
	ts.overtype("0930")
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	ts.wantMiddle(t, "2026-01-02 09:30", time.Date(2026, 1, 2, 9, 0, 0, 0, time.UTC))
	ts.openGoToByKey(t)
	ts.w.Frame()
	if d, c := g.single.date.Text(), g.single.clock.Text(); d != "2026-01-02" || c != "09:30" {
		t.Errorf("after Go to the dialog opens with %q and %q, want 2026-01-02 and 09:30", d, c)
	}
	if _, ok := ts.w.Find("January 2026"); !ok {
		t.Error("the calendar isn't on the date's month")
	}
}

// In the range's tab the calendar picks the first day, then the last, and again the first when a field
// of the first row has the keyboard, as on tradingview.com. Days outside what the other end allows can't
// be picked.
func TestCustomRangeByTheCalendar(t *testing.T) {
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	ts.chart.SetLogicalRange(240, 409)
	ts.w.Frame()
	g := &ts.goTo
	ts.openGoToByKey(t)
	r, _ := ts.w.Find("Custom range")
	ts.w.Click(centre(r))
	ts.w.Frame()
	ts.w.Frame()
	// It opens on the bars in view: the last 160 days.
	if from, to := g.from.date.Text(), g.to.date.Text(); from != "2025-07-30" || to != "2026-01-05" {
		t.Fatalf("the range opens with %s to %s, want the bars in view, 2025-07-30 to 2026-01-05", from, to)
	}
	press(t, ts.w, "Next month")
	ts.w.Frame()
	press(t, ts.w, "Tuesday 5 August 2025")
	ts.w.Frame()
	ts.w.Frame()
	if g.from.date.Text() != "2025-08-05" || !g.end {
		t.Fatalf("after the first pick the range starts %s, the calendar picks its end %v", g.from.date.Text(), g.end)
	}
	// The keyboard is in the last day's field now.
	ts.overtype("20250820")
	ts.w.Frame()
	if g.from.date.Text() != "2025-08-05" || g.to.date.Text() != "2025-08-20" {
		t.Fatalf("typing after the first pick made the range %s to %s, want the end typed", g.from.date.Text(), g.to.date.Text())
	}
	// A day before the start can't be the end.
	press(t, ts.w, "Friday 1 August 2025")
	ts.w.Frame()
	if g.to.date.Text() != "2025-08-20" {
		t.Errorf("a day before the start became the end: %s", g.to.date.Text())
	}
	press(t, ts.w, "Friday 22 August 2025")
	ts.w.Frame()
	press(t, ts.w, "Friday 29 August 2025")
	ts.w.Frame()
	if g.from.date.Text() != "2025-08-05" || g.to.date.Text() != "2025-08-29" {
		t.Fatalf("the range is %s to %s, want 2025-08-05 to 2025-08-29", g.from.date.Text(), g.to.date.Text())
	}
	if !g.cal.Day.Equal(date(2025, 8, 5)) || !g.cal.To.Equal(date(2025, 8, 29)) {
		t.Errorf("the calendar marks %v to %v", g.cal.Day, g.cal.To)
	}
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	ts.w.Frame()
	if from, to, ok := ts.chart.VisibleTimes(); !ok || from != date(2025, 8, 5).Unix() || to != date(2025, 8, 29).Unix() {
		t.Errorf("the chart shows %d to %d, want 5 to 29 August 2025", from, to)
	}
}

// A digit typed in the middle of a date leaves the caret after it, though the field writes the text
// again with its dashes.
func TestGoToCaretStaysWhereItTyped(t *testing.T) {
	for _, tc := range []struct {
		typed, masked string
		caret, want   int
	}{
		{"2025", "2025-", 4, 5},             // at the end: after the dash
		{"2025-071-04", "2025-07-10", 8, 9}, // a 1 typed before the last dash
		{"12025-07-04", "1202-50-70", 1, 1},
		{"2025x-07", "2025-07-", 5, 4},
		{"", "", 0, 0},
	} {
		if got := maskedCaret(tc.typed, tc.masked, tc.caret); got != tc.want {
			t.Errorf("maskedCaret(%q, %q, %d) = %d, want %d", tc.typed, tc.masked, tc.caret, got, tc.want)
		}
	}
	ts := dailyShell(t, stepBars(400, 24*time.Hour, day0))
	g := &ts.goTo
	ts.openGoToByKey(t)
	ts.overtype("20250704")
	for range 3 {
		ts.w.Press(key.NameLeftArrow, 0)
	}
	ts.w.Type("1")
	ts.w.Frame()
	if got, caret := g.single.date.Text(), g.single.date.Caret(); got != "2025-07-10" || caret != 9 {
		t.Fatalf("a 1 typed before the last dash: the field has %q with the caret at %d, want 2025-07-10 and 9", got, caret)
	}
	// The next digit goes where the caret is, not to the end.
	ts.w.Type("2")
	ts.w.Frame()
	if got := g.single.date.Text(); got != "2025-07-12" {
		t.Errorf("a 2 typed after it: the field has %q, want 2025-07-12", got)
	}
}

// A Go to that waits for older bars is dropped by another load of the same chart, such as one for the
// settings' new bar count: its fewer bars aren't the ones the date needs.
func TestAnotherLoadDropsTheWaitingGoTo(t *testing.T) {
	all := stepBars(5000, 24*time.Hour, day0)
	gate := make(chan struct{})
	held := false
	quiet(t)
	ts := openTestShellWith(t, `{"panes":[{"tf":"1D"}],"settings":{"bars":500,"utc":true}}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, _ *Config) {
		f.answer = func(ctx context.Context, _, _ string, limit int) ([]series.Candle, bool, error) {
			if limit > 1000 && !held {
				held = true
				select {
				case <-gate:
				case <-ctx.Done():
					return nil, false, ctx.Err()
				}
			}
			return all[len(all)-min(limit, len(all)):], false, nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openGoToByKey(t)
	ts.overtype(day0.AddDate(0, 0, -899).Format("20060102"))
	ts.w.Press(key.NameReturn, 0)
	ts.w.Frame()
	if !ts.goTo.wait.on {
		t.Fatal("Go to doesn't wait for older bars")
	}
	ts.store.Update("test", func(st *state.State) { n := 600; st.Settings.Bars = &n })
	ts.w.Frame()
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if ts.goTo.wait.on {
		t.Error("the wait outlived the other load")
	}
	if n := len(ts.chart.Data().Bars); n != 600 {
		t.Fatalf("the chart has %d bars, want the settings' 600", n)
	}
	if from, to, _ := ts.chart.VisibleTimes(); to != day0.Unix() || from == all[len(all)-600].Time {
		t.Errorf("the chart shows %d to %d: want a new chart's latest bars, not the first of the 600", from, to)
	}
}
