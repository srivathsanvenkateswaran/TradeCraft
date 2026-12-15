package alerts_test

import (
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
)

// closesOnce is how often a Once Per Bar Close alert fires on bars of tf opening at opens (the last forming,
// closing above 100), when the next bar's first update comes late after it opens.
func closesOnce(t *testing.T, tf string, opens []int64, next int64, late time.Duration) int {
	var b []series.Candle
	for _, o := range opens[:len(opens)-1] {
		b = append(b, bar(o, 90))
	}
	last := opens[len(opens)-1]
	b = append(b, bar(last, 150))
	f, src := newFeed(), newBars(b)
	now := clock(last + 3600)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"`+tf+`","left":"open","op":">","right":100,"trigger":"oncePerBarClose"}`)
	alerts.WaitOpen(m)
	f.send("X", tf, hub.Update{Bars: []series.Candle{bar(last, 150)}})
	now.Store(next + int64(late/time.Second))
	f.send("X", tf, hub.Update{Bars: []series.Candle{bar(next, 90)}})
	return len(firedFor(m, a))
}

func weeks() (opens []int64, next int64) {
	week := int64(7 * 86400)
	w0 := end - end%week
	for i := 399; i >= 0; i-- {
		opens = append(opens, w0-int64(i)*week)
	}
	return opens, w0 + week
}

func TestAWeeksCloseFiresInANormalWeek(t *testing.T) {
	opens, next := weeks()
	if n := closesOnce(t, "1W", opens, next, 13*time.Hour+30*time.Minute); n != 1 {
		t.Errorf("fired %d times", n)
	}
}

// Monday a holiday: the next week's first trade is 37.5 h after it opens.
func TestAWeeksCloseFiresAfterAMondayHoliday(t *testing.T) {
	opens, next := weeks()
	if n := closesOnce(t, "1W", opens, next, 37*time.Hour+30*time.Minute); n != 1 {
		t.Errorf("fired %d times: Once Per Bar Close missed the week", n)
	}
}

// The month's 1st is a Saturday: its first trade is the Monday, 2 days and more after the bar opens.
func TestAMonthsCloseFiresWhenThe1stIsAWeekend(t *testing.T) {
	var opens []int64
	for i := 399; i >= 0; i-- {
		opens = append(opens, time.Date(2027, time.April-time.Month(i), 1, 0, 0, 0, 0, time.UTC).Unix())
	}
	next := time.Date(2027, time.May, 1, 0, 0, 0, 0, time.UTC).Unix() // a Saturday
	if n := closesOnce(t, "1M", opens, next, 2*24*time.Hour+14*time.Hour+30*time.Minute); n != 1 {
		t.Errorf("fired %d times: Once Per Bar Close missed the month", n)
	}
}
