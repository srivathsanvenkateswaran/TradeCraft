package chart

import (
	"image"
	"math"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/series"
)

// eventAt is an event on the bar at a share of the plot.
func eventAt(c *Chart, share float64, id, kind, letter string, col string) TimeEvent {
	return TimeEvent{ID: id, Time: c.data.Bars[visibleBar(c, share)].Time, Kind: kind, Letter: letter, Title: id, Color: theme.Hex(col)}
}

// The marks are on their bars, centred 12.5 above the time scale's top (measurements 32.7): earnings a
// hexagon about 24 × 26 stroked 1.5, dividends a ring of radius 9.5 and 2 on a disc of 11.5, news a ring of
// 9.8 and 1.5 on a disc of 10.5, each with its letter. A split has the dividends' ring (P).
func TestTimeEventMarks(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.SetTimeEvents([]TimeEvent{
		eventAt(c, 0.2, "e", "earnings", "E", "#089981"), eventAt(c, 0.4, "d", "dividend", "D", "#2962ff"),
		eventAt(c, 0.6, "n", "headline", "N", "#ab47bc"), eventAt(c, 0.8, "s", "split", "S", "#2962ff"),
	})
	m.frame()
	f := &c.last
	got := c.timeEvents.drawn
	if len(got) != 4 {
		t.Fatalf("%d marks are drawn, want 4: %+v", len(got), got)
	}
	want := []struct {
		share         float64
		shape         eventShape
		w, h          float64 // the mark's box, dp
		ring, stroke  float64
		disc          float64
		letter, color string
	}{
		{0.2, eventHexagon, 24, 26, 0, 1.5, 0, "E", "#089981"},
		{0.4, eventRing, 23, 23, 9.5, 2, 11.5, "D", "#2962ff"},
		{0.6, eventRing, 21, 21, 9.8, 1.5, 10.5, "N", "#ab47bc"},
		{0.8, eventRing, 23, 23, 9.5, 2, 11.5, "S", "#2962ff"},
	}
	for k, w := range want {
		d := got[k]
		x := float64(f.px(f.view.X(float64(visibleBar(c, w.share)))))
		y := float64(f.bottom()) - 12.5*f.ratio
		if math.Abs(float64(d.centre.X)-x) > 1 || math.Abs(float64(d.centre.Y)-y) > 0.01 {
			t.Errorf("mark %d is centred %v, want %v, %v", k, d.centre, x, y)
		}
		if d.shape != w.shape || d.ring != w.ring || d.stroke != w.stroke || d.disc != w.disc || d.letter != w.letter || d.col != theme.Hex(w.color) {
			t.Errorf("mark %d is %+v, want %+v", k, d, w)
		}
		if size := d.box.Size(); size != image.Pt(f.px(w.w), f.px(w.h)) {
			t.Errorf("mark %d's box is %v, want %v × %v dp", k, size, w.w, w.h)
		}
	}
	// An event before the first bar or outside the plot has no mark; one after the last bar is on a bar to come.
	first, last := c.data.Bars[0].Time, c.data.Bars[len(c.data.Bars)-1].Time
	c.SetTimeEvents([]TimeEvent{{ID: "old", Time: first - 86400, Kind: "earnings", Letter: "E"}, {ID: "next", Time: last + 2*c.tf.Seconds, Kind: "economic", Letter: "US"}})
	m.frame()
	if got := c.timeEvents.drawn; len(got) != 1 || got[0].ids[0] != "next" || float64(got[0].centre.X) <= float64(f.px(f.view.X(float64(len(c.disp.bars)-1)))) {
		t.Errorf("the marks are %+v, want the coming event's right of the last bar", got)
	}
}

// Several events on one bar, or on bars closer than a mark is wide, are one mark with their count, in the
// first one's shape; a line of an event goes through the panes at its bar.
func TestEventsOnOneBarStack(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	one := eventAt(c, 0.5, "fomc", "economic", "US", "#f23645")
	var evs []TimeEvent
	for _, id := range []string{"rate", "statement", "projections", "press", "minutes"} {
		e := one
		e.ID = id
		evs = append(evs, e)
	}
	evs[0].Line = theme.Hex("#f23645")
	next := eventAt(c, 0.5, "near", "earnings", "E", "#089981")
	next.Time = c.data.Bars[visibleBar(c, 0.5)+1].Time
	far := eventAt(c, 0.9, "far", "dividend", "D", "#2962ff")
	c.SetTimeEvents(append(evs, next, far))
	m.frame()
	got := c.timeEvents.drawn
	if len(got) != 2 {
		t.Fatalf("%d marks are drawn, want the stack and the far one: %+v", len(got), got)
	}
	if s := got[0]; len(s.ids) != 6 || s.letter != "6" || s.shape != eventRing || s.ids[0] != "rate" || s.ids[5] != "near" {
		t.Errorf("the stack is %+v, want six events counted on the first one's ring", s)
	}
	if got[1].letter != "D" || len(got[1].ids) != 1 {
		t.Errorf("the far mark is %+v", got[1])
	}
	if l := c.timeEvents.lines; len(l) != 1 || l[0].Min.Y != 0 || l[0].Max.Y != c.last.bottom() || l[0].Dx() != c.last.lineWidth() {
		t.Errorf("the events' lines are %+v, want one from the top to the time scale", l)
	}
}

// A click on a mark, not a hover, reports its events once with where the mark is; the chart doesn't pan, and
// a press let go elsewhere is nothing.
func TestAClickOpensTheCard(t *testing.T) {
	c := testChart()
	m := newMouse(c)
	c.SetTimeEvents([]TimeEvent{eventAt(c, 0.3, "e1", "earnings", "E", "#089981"), eventAt(c, 0.3, "d1", "dividend", "D", "#2962ff"), eventAt(c, 0.7, "n1", "headline", "N", "#ab47bc")})
	m.frame()
	mark := c.timeEvents.drawn[0]
	x, y := mark.centre.X, mark.centre.Y
	m.hover(x, y)
	if _, _, ok := c.TimeEventClicked(); ok {
		t.Fatal("a hover opened the card")
	}
	if e, r, ok := c.TimeEventHover(); !ok || e.ID != "e1" || r != mark.box {
		t.Errorf("the event under the pointer is %+v at %v (%v)", e, r, ok)
	}
	view := c.view
	m.click(x, y)
	evs, r, ok := c.TimeEventClicked()
	if !ok || len(evs) != 2 || evs[0].ID != "e1" || evs[1].ID != "d1" || r != mark.box {
		t.Fatalf("the click reported %+v at %v (%v)", evs, r, ok)
	}
	if _, _, again := c.TimeEventClicked(); again {
		t.Error("the click was reported twice")
	}
	if !c.PressTaken() || c.view != view {
		t.Error("the press on a mark wasn't the chart's own control's, or moved the view")
	}
	// Pressed on the mark and let go beside it: no click.
	m.press(x, y)
	m.release(x+200, y-200)
	if _, _, ok := c.TimeEventClicked(); ok {
		t.Error("a press let go elsewhere is a click")
	}
	// Under a replay's cut the later mark isn't there to click.
	c.SetReplay(&Replay{End: c.data.Bars[visibleBar(c, 0.5)].Time})
	m.frame()
	m.frame()
	if n := len(c.timeEvents.drawn); n != 1 {
		t.Errorf("%d marks are drawn under the cut, want 1", n)
	}
}

// A day's event (earnings, an ex-date, a split: the sources give the date's 00:00 UTC) is on a bar of its date
// on an intraday chart, wherever the axis's zone is: a US stock's first session bar of Oct 30 in New York, a
// crypto pair's first bar of Oct 30 on an axis west or east of UTC. The bar at or before 00:00 UTC would be
// the day before's west of UTC.
func TestADaysEventIsOnABarOfItsDate(t *testing.T) {
	ny, _ := time.LoadLocation("America/New_York")
	stock := func() []series.Candle {
		var bars []series.Candle
		for d := 1; d <= 31; d++ {
			day := time.Date(2025, 10, d, 0, 0, 0, 0, ny)
			if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
				continue
			}
			for h := 9; h < 16; h++ {
				bars = append(bars, series.Candle{Time: time.Date(2025, 10, d, h, 30, 0, 0, ny).Unix(), Open: 1, High: 2, Low: 0.5, Close: 1.5})
			}
		}
		return bars
	}
	crypto := func() []series.Candle {
		var bars []series.Candle
		for tm := time.Date(2025, 10, 1, 0, 0, 0, 0, time.UTC); tm.Month() == 10; tm = tm.Add(time.Hour) {
			bars = append(bars, series.Candle{Time: tm.Unix(), Open: 1, High: 2, Low: 0.5, Close: 1.5})
		}
		return bars
	}
	day := time.Date(2025, 10, 30, 0, 0, 0, 0, time.UTC).Unix()
	for _, tc := range []struct {
		name  string
		bars  []series.Candle
		shift int64
		want  string // the bar's time on the axis
	}{
		{"a stock, the axis in New York", stock(), -4 * 3600, "2025-10-30 09:30"},
		{"a stock, the axis in UTC", stock(), 0, "2025-10-30 13:30"},
		{"crypto, the axis in New York", crypto(), -4 * 3600, "2025-10-30 00:00"},
		{"crypto, the axis in Kolkata", crypto(), 19800, "2025-10-30 00:30"}, // the hours are at :30 there
	} {
		c := New(shaper, Dark)
		c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1h", Provider: "test", Bars: tc.bars, Shift: tc.shift, Time: scale.TimeFormat{TimeVisible: true}})
		i := c.eventBar(TimeEvent{Time: day, Day: true})
		if got := time.Unix(c.timeAt(i), 0).UTC().Format("2006-01-02 15:04"); got != tc.want {
			t.Errorf("%s: an Oct 30 report is on the bar of %s, want %s", tc.name, got, tc.want)
		}
		// An event with a time keeps the bar that holds it.
		at := time.Date(2025, 10, 30, 14, 10, 0, 0, time.UTC).Unix()
		if c.eventBar(TimeEvent{Time: at}) != c.barAt(at) {
			t.Errorf("%s: an event at a time isn't on the bar that holds it", tc.name)
		}
	}
	// On a daily chart a day's event is on its day's bar, as before.
	var days []series.Candle
	for d := 1; d <= 31; d++ {
		days = append(days, series.Candle{Time: time.Date(2025, 10, d, 0, 0, 0, 0, time.UTC).Unix(), Open: 1, High: 2, Low: 0.5, Close: 1.5})
	}
	c := New(shaper, Dark)
	c.SetSeries(&Data{Symbol: "TEST:X", Tf: "1D", Provider: "test", Bars: days})
	if i := c.eventBar(TimeEvent{Time: day, Day: true}); c.data.Bars[i].Time != day {
		t.Errorf("on a daily chart the report is on bar %d", i)
	}
}
