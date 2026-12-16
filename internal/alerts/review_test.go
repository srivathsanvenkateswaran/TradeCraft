package alerts_test

import (
	"context"
	"testing"

	"tradecraft/internal/alerts"
	"tradecraft/internal/hub"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// A crossing that happens while the alert is paused: restart it later, does it fire on the old bar?
func TestARestartIsCheckedFromNow(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"open","op":"crossesAbove","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 90)}})
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 90)}}) // checkedTo = end
	if _, err := m.Update(id(a), obj(t, `{"active":false}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	// While paused: crossed at end+3h, and fell back below at end+5h.
	hist := append(hourly(400, end, 90), bar(end+hour, 90), bar(end+2*hour, 95), bar(end+3*hour, 105), bar(end+4*hour, 106), bar(end+5*hour, 95), bar(end+10*hour, 95))
	src.set("X", hist[6:])
	now.Store(end + 10*hour + 60)
	if _, err := m.Update(id(a), obj(t, `{"active":true}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+10*hour, 95)}})
	for _, e := range firedFor(m, a) {
		bt, _ := e.Get("barTime")
		t.Errorf("restarted alert fired on bar %v (while it was paused; now is %d)", bt, end+10*hour)
	}
}

// tf changed from 1h to 1D: is the forming daily bar checked?
func TestAnIntervalChangeChecksTheNewBars(t *testing.T) {
	day := int64(86400)
	dayStart := end - end%day
	f, src := newFeed(), newBars(hourly(400, end, 90))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 90)}})
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 90)}})
	// daily bars for 1D
	var d []series.Candle
	for i := 399; i >= 0; i-- {
		d = append(d, bar(dayStart-int64(i)*day, 90))
	}
	src.set("X", d)
	if _, err := m.Update(id(a), obj(t, `{"tf":"1D"}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	f.send("X", "1D", hub.Update{Bars: []series.Candle{bar(dayStart, 150)}})
	now.Store(end + 3*hour)
	f.send("X", "1D", hub.Update{Bars: []series.Candle{bar(dayStart, 160)}})
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("1D alert with close 150 > 100 on today's bar fired %d times (want 1)", n)
	}
}

// A poll from another source (another instrument) is applied to the window as if it were the same.
func TestAPollOfAnotherSourceReloads(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	m := streamed(t, f, src, clock(end+60))
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	// src still says 90 everywhere; a fallback source answers a poll with 150.
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end-hour, 150), bar(end, 150)}, Poll: true, Source: "other"})
	if n := len(firedFor(m, a)); n != 0 {
		t.Errorf("fired %d on a poll of another source, whose bars aren't this instrument's (the source the window loaded says 90)", n)
	}
}

// /check (Evaluate) on bars that lag the stream lowers the floor and the stream fires the same bar again.
func TestTheCheckRouteDoesntFireABarTwice(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 150))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	base := len(firedFor(m, a))
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 150)}}) // new bar: fires on end+hour
	afterStream := len(firedFor(m, a))
	// the REST source lags: last bar is end
	if err := m.Evaluate(context.Background()); err != nil {
		t.Fatal(err)
	}
	afterCheck := len(firedFor(m, a))
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 151)}})
	final := len(firedFor(m, a))
	var times []any
	for _, e := range firedFor(m, a) {
		bt, _ := e.Get("barTime")
		times = append(times, bt)
	}
	t.Logf("base %d, after stream %d, after check %d, final %d; bars %v", base, afterStream, afterCheck, final, times)
	seen := map[any]int{}
	for _, bt := range times {
		seen[bt]++
		if seen[bt] > 1 {
			t.Errorf("bar %v fired twice under oncePerBar", bt)
		}
	}
}

func TestAnIntervalChangeDropsTheOldFloor(t *testing.T) {
	day := int64(86400)
	dayStart := end - end%day
	f, src := newFeed(), newBars(hourly(400, end, 90))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	a := add(t, m, `{"symbol":"X","tf":"1h","left":"open","op":">","right":100,"trigger":"oncePerBar"}`)
	alerts.WaitOpen(m)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end, 150)}}) // fires on end (08:00 of the day)
	f.send("X", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 90)}})
	if n := len(firedFor(m, a)); n != 1 {
		t.Fatalf("setup fired %d", n)
	}
	var d []series.Candle
	for i := 399; i >= 0; i-- {
		d = append(d, bar(dayStart-int64(i)*day, 90))
	}
	src.set("X", d)
	if _, err := m.Update(id(a), obj(t, `{"tf":"1D"}`)); err != nil {
		t.Fatal(err)
	}
	alerts.WaitOpen(m)
	now.Store(end + 3*hour)
	f.send("X", "1D", hub.Update{Bars: []series.Candle{bar(dayStart, 150)}})
	if n := len(firedFor(m, a)); n != 2 {
		t.Errorf("after the change to 1D, today's bar with open 150 > 100 fired %d times in all (want 2): lastBar of the 1h fire is a floor above today's daily bar", n-1+1)
	}
}

func TestASymbolAddedBackIsCheckedFromNow(t *testing.T) {
	f, src := newFeed(), newBars(hourly(400, end, 90))
	now := clock(end + 60)
	m := streamed(t, f, src, now)
	st, err := state.Open(store.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m.UseState(st)
	saveLists(t, st, `{"L":["A","B"]}`)
	a := add(t, m, `{"watchlist":"L","tf":"1h","left":"open","op":"crossesAbove","right":100,"trigger":"oncePerBar","expires":"2099-01-01T00:00:00Z"}`)
	alerts.WaitOpen(m)
	f.send("B", "1h", hub.Update{Bars: []series.Candle{bar(end, 90)}})
	f.send("B", "1h", hub.Update{Bars: []series.Candle{bar(end+hour, 90)}})
	saveLists(t, st, `{"L":["A"]}`)
	alerts.WaitOpen(m)
	hist := append(hourly(400, end, 90), bar(end+hour, 90), bar(end+2*hour, 95), bar(end+3*hour, 105), bar(end+4*hour, 95), bar(end+10*hour, 95))
	src.set("B", hist[5:])
	now.Store(end + 10*hour + 60)
	saveLists(t, st, `{"L":["A","B"]}`)
	alerts.WaitOpen(m)
	for _, e := range firedFor(m, a) {
		bt, _ := e.Get("barTime")
		s, _ := e.Get("symbol")
		t.Errorf("re-added %v fired on bar %v, a crossing from while it was out of the list", s, bt)
	}
}
