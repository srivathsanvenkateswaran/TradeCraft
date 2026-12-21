package providers

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// fakeDerivFX answers ticks_history as Deriv's forex did on 21 Dec 2026: hourly bars from floor to now, none
// from Friday 21:00 to Monday 00:00 UTC; at most span seconds a request, the first bar stamped with the
// start of that stretch; an end before floor answered with the newest bars.
type fakeDerivFX struct {
	mu         *sync.Mutex
	asked      *[]map[string]any
	floor, now int64
	span       int64
}

func (f fakeDerivFX) close() {}

func fxOpen(t int64) bool {
	u := time.Unix(t, 0).UTC()
	switch u.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	case time.Friday:
		return u.Hour() < 21
	}
	return true
}

// fxPrice is the fake's price at hour t: different every hour, so a bar in the wrong day shows.
func fxPrice(t int64) float64 { return 1 + float64(t/3600%100000)*1e-5 }

func (f fakeDerivFX) ask(_ context.Context, msg any) ([]byte, error) {
	raw, _ := json.Marshal(msg)
	var m map[string]any
	json.Unmarshal(raw, &m)
	f.mu.Lock()
	*f.asked = append(*f.asked, m)
	f.mu.Unlock()
	if m["active_symbols"] != nil {
		return []byte(`{"active_symbols":[]}`), nil
	}
	end := f.now
	if e, ok := m["end"].(float64); ok && int64(e) >= f.floor {
		end = int64(e)
	}
	from := max(f.floor, end-f.span)
	var out []any
	for h := floorDiv(from, 3600) * 3600; h <= end; h += 3600 {
		if !fxOpen(h) {
			continue
		}
		stamp := max(h, from)
		p := fxPrice(h)
		out = append(out, map[string]any{"epoch": stamp, "open": p, "high": p + 0.0005, "low": p - 0.0005, "close": p + 0.0002})
	}
	if c := int(m["count"].(float64)); len(out) > c {
		out = out[len(out)-c:]
	}
	return json.Marshal(map[string]any{"candles": out})
}

func withFakeDerivFX(t *testing.T, f fakeDerivFX) *[]map[string]any {
	var asked []map[string]any
	f.mu, f.asked = &sync.Mutex{}, &asked
	prev := newDerivConn
	newDerivConn = func() derivConn { return f }
	t.Cleanup(func() { newDerivConn = prev; resetState() }) // its empty list of symbols is kept six hours
	resetState()
	return &asked
}

func utc(s string) int64 {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// A forex pair's daily bars are New York's days from 17:00 to 17:00, made from Deriv's hourly bars, as
// tradingview.com's FX: days are; not Yahoo's, whose days close where they open (21 Dec 2026).
func TestForexDaysAreNewYorkSessionsFromDeriv(t *testing.T) {
	now := utc("2026-12-21 08:00")
	asked := withFakeDerivFX(t, fakeDerivFX{floor: utc("2026-11-23 00:00") + 1234, now: now, span: 10 * 86400})
	ch := candles(t, "FX:EURUSD", "1D", 500)
	if ch.Provider != "Deriv" {
		t.Fatalf("provider %q, notes %q", ch.Provider, ch.Notes)
	}
	if ch.Reached {
		t.Error("Deriv's year isn't the pair's first bar: older pages go on from Yahoo")
	}
	// Each day by hand: in December New York is UTC-5, so a day runs from 22:00 UTC the evening before.
	type day struct{ o, h, l, c float64 }
	want := map[int64]*day{}
	var dates []int64
	for h := utc("2026-11-23 22:00"); h <= now; h += 3600 { // the day the floor is in isn't whole, so the first is Tuesday's
		if !fxOpen(h) {
			continue
		}
		u := time.Unix(h+2*3600, 0).UTC()
		date := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC).Unix()
		p := fxPrice(h)
		d := want[date]
		if d == nil {
			d = &day{p, p + 0.0005, p - 0.0005, p + 0.0002}
			want[date] = d
			dates = append(dates, date)
			continue
		}
		d.h, d.l, d.c = math.Max(d.h, p+0.0005), math.Min(d.l, p-0.0005), p+0.0002
	}
	if len(ch.Candles) != len(dates) {
		t.Fatalf("%d days, want %d", len(ch.Candles), len(dates))
	}
	for i, c := range ch.Candles {
		w := want[dates[i]]
		if c.Time != dates[i] || c.Open != w.o || c.High != w.h || c.Low != w.l || c.Close != w.c {
			t.Errorf("day %s: %+v, want %s %+v", time.Unix(c.Time, 0).UTC().Format(time.DateOnly), c,
				time.Unix(dates[i], 0).UTC().Format(time.DateOnly), *w)
		}
	}
	// Thursday 17 Dec's day opens with the hour of 22:00 on Wednesday and closes with the hour of 21:00 on Thursday.
	thu := want[utc("2026-12-17 00:00")]
	if thu.o != fxPrice(utc("2026-12-16 22:00")) || thu.c != fxPrice(utc("2026-12-17 21:00"))+0.0002 {
		t.Errorf("Thursday %+v", *thu)
	}
	for _, m := range *asked {
		if m["ticks_history"] != nil && (m["ticks_history"] != "frxEURUSD" || m["granularity"] != 3600.0) {
			t.Fatalf("asked %v", m)
		}
	}
}

// Deriv's pages are a stretch of time each, so a short one isn't the end; an end before its history is
// answered with its newest bars, which aren't joined to the older ones again.
func TestDerivPagesPastShortPagesAndStopsAtItsYear(t *testing.T) {
	now := utc("2026-12-21 08:00")
	floor := utc("2026-10-01 00:00")
	withFakeDerivFX(t, fakeDerivFX{floor: floor, now: now, span: 7 * 86400})
	ch := candles(t, "FX:GBPUSD", "1h", 5000)
	if ch.Provider != "Deriv" {
		t.Fatalf("provider %q", ch.Provider)
	}
	if len(ch.Candles) == 0 || ch.Candles[0].Time > floor+7*86400 {
		t.Fatalf("%d bars from %v: the pages stopped at the first short one", len(ch.Candles), time.Unix(ch.Candles[0].Time, 0).UTC())
	}
	for i, c := range ch.Candles {
		if c.Time%3600 != 0 {
			t.Fatalf("bar %d at %v isn't on the hour", i, time.Unix(c.Time, 0).UTC())
		}
		if i > 0 && c.Time <= ch.Candles[i-1].Time {
			t.Fatalf("bar %d at %v repeats or goes back", i, time.Unix(c.Time, 0).UTC())
		}
	}
	if got := ch.Candles[len(ch.Candles)-1].Time; got != now {
		t.Fatalf("last bar %v", time.Unix(got, 0).UTC())
	}
	// Bars before Deriv's year come from the next source, not Deriv's newest again.
	resetState()
	setHandler(nil)
	older, err := CandlesBefore(context.Background(), "FX:GBPUSD", "1h", floor-86400, 100)
	if err == nil && older.Provider == "Deriv" {
		t.Fatalf("before Deriv's year: %d bars from Deriv", len(older.Candles))
	}
}

// A 4h forex bar counts from New York's 17:00, as on tradingview.com: 22:00, 02:00, 06:00 UTC in the winter,
// 21:00, 01:00 in the summer.
func TestForexFourHoursCountFromNewYorksFive(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{floor: utc("2026-12-01 00:00"), now: utc("2026-12-21 08:00"), span: 30 * 86400})
	ch := candles(t, "FX:EURUSD", "4h", 30)
	for _, c := range ch.Candles {
		if h := time.Unix(c.Time, 0).UTC().Hour(); (h+2)%4 != 0 {
			t.Fatalf("4h bar at %v", time.Unix(c.Time, 0).UTC())
		}
	}
	tf := series.MustParseTf("4h")
	summer := []series.Candle{{Time: utc("2026-06-10 20:00"), Open: 1, High: 1, Low: 1, Close: 1}, {Time: utc("2026-06-10 21:00"), Open: 2, High: 2, Low: 2, Close: 2}}
	got := fxResample(summer, tf)
	if len(got) != 2 || got[0].Time != utc("2026-06-10 17:00") || got[1].Time != utc("2026-06-10 21:00") {
		t.Fatalf("summer 4h %+v", got)
	}
	if d := fxDayStamp(utc("2026-06-10 21:00")); d != utc("2026-06-11 00:00") {
		t.Fatalf("summer 21:00 UTC is in %v", time.Unix(d, 0).UTC())
	}
	if d := fxDayStamp(utc("2026-06-10 20:59")); d != utc("2026-06-10 00:00") {
		t.Fatalf("summer 20:59 UTC is in %v", time.Unix(d, 0).UTC())
	}
}

// Weeks and months are of the New York days: the week of Monday 21 Dec 2026 starts with Sunday evening's hours.
func TestForexWeeksAreOfNewYorkDays(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{floor: utc("2026-11-02 00:00"), now: utc("2026-12-21 08:00"), span: 60 * 86400})
	ch := candles(t, "FX:EURUSD", "1W", 10)
	lastWeek := ch.Candles[len(ch.Candles)-1]
	if lastWeek.Time != utc("2026-12-21 00:00") || lastWeek.Open != fxPrice(utc("2026-12-21 00:00")) {
		t.Fatalf("last week %+v at %v", lastWeek, time.Unix(lastWeek.Time, 0).UTC())
	}
	prev := ch.Candles[len(ch.Candles)-2]
	if prev.Close != fxPrice(utc("2026-12-18 20:00"))+0.0002 {
		t.Fatalf("week of 14 Dec closes %v", prev.Close)
	}
}

// A forex pair's year of hours is kept: the next daily, weekly or monthly chart asks Deriv for its newest page
// only, and has the hours since.
func TestForexDaysAskTheNewestPageOnceTheYearIsKept(t *testing.T) {
	f := fakeDerivFX{floor: utc("2026-09-01 00:00"), now: utc("2026-12-21 08:00"), span: 10 * 86400}
	asked := withFakeDerivFX(t, f)
	histories := func() int {
		n := 0
		for _, m := range *asked {
			if m["ticks_history"] != nil {
				n++
			}
		}
		return n
	}
	first := candles(t, "FX:EURUSD", "1D", 300)
	full := histories()
	if full < 10 {
		t.Fatalf("%d requests for the year", full)
	}
	// An hour on, through a fresh fake that knows it, with the chart cache emptied but the hours kept.
	f.now += 3600
	f.mu, f.asked = &sync.Mutex{}, asked
	newDerivConn = func() derivConn { return f }
	httpx.Shared = httpx.NewCache(400)
	week := candles(t, "FX:EURUSD", "1W", 30)
	if n := histories() - full; n != 1 {
		t.Fatalf("%d requests for the weekly chart once the year is kept", n)
	}
	again := candles(t, "FX:EURUSD", "1D", 300)
	if len(again.Candles) != len(first.Candles) || again.Candles[0] != first.Candles[0] {
		t.Fatalf("%d days from %v, were %d from %v", len(again.Candles), again.Candles[0], len(first.Candles), first.Candles[0])
	}
	if got, want := again.Candles[len(again.Candles)-1].Close, fxPrice(f.now)+0.0002; got != want {
		t.Fatalf("today closes %v, want the new hour's %v", got, want)
	}
	if w := week.Candles[len(week.Candles)-1]; w.Close != fxPrice(f.now)+0.0002 {
		t.Fatalf("this week closes %v", w.Close)
	}
}

// A short chart's first day is a whole day too: the watchlist's change is of the last 3 daily bars
// (GetQuotes), and a day cut at the start of the hours asked for would open at the wrong price.
func TestForexShortChartsFirstDayIsWhole(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{floor: utc("2026-10-01 00:00"), now: utc("2026-12-21 08:00"), span: 30 * 86400})
	for _, limit := range []int{3, 10, 15} {
		resetState()
		ch := candles(t, "FX:EURUSD", "1D", limit)
		if len(ch.Candles) < limit {
			t.Fatalf("limit %d: %d days", limit, len(ch.Candles))
		}
		for _, c := range ch.Candles {
			day := time.Unix(c.Time, 0).UTC()
			first := utc(day.AddDate(0, 0, -1).Format(time.DateOnly) + " 22:00")
			if day.Weekday() == time.Monday {
				first = c.Time // the fake, as Deriv, has no Sunday hours
			}
			if c.Open != fxPrice(first) {
				t.Errorf("limit %d: %s opens %v, want the hour of %v's %v", limit, day.Format(time.DateOnly), c.Open, time.Unix(first, 0).UTC(), fxPrice(first))
			}
		}
	}
}

// Deriv's year starts at 00:00 UTC, two hours into that day's New York session: the day, week or month it
// starts in isn't whole and isn't shown.
func TestForexFirstBarAtDerivsFloorIsLeftOut(t *testing.T) {
	floor := utc("2026-11-24 00:00") // a Tuesday; its day began at 22:00 on Monday
	withFakeDerivFX(t, fakeDerivFX{floor: floor, now: utc("2026-12-21 08:00"), span: 10 * 86400})
	for _, c := range []struct {
		tf    string
		first int64
	}{{"1D", utc("2026-11-25 00:00")}, {"1W", utc("2026-11-30 00:00")}, {"4h", utc("2026-11-24 02:00")}} {
		ch := candles(t, "FX:EURUSD", c.tf, 2000)
		if got := ch.Candles[0].Time; got != c.first {
			t.Errorf("%s starts %v, want %v", c.tf, time.Unix(got, 0).UTC(), time.Unix(c.first, 0).UTC())
		}
	}
}

// refusingDeriv refuses its first n history requests as Deriv does a run of long ones.
type refusingDeriv struct {
	fakeDerivFX
	left *int
}

func (f refusingDeriv) ask(ctx context.Context, msg any) ([]byte, error) {
	raw, _ := json.Marshal(msg)
	if strings.Contains(string(raw), "ticks_history") && *f.left > 0 {
		*f.left--
		return []byte(`{"error":{"code":"RateLimit","message":"You have reached the rate limit for ticks_history_expensive."}}`), nil
	}
	return f.fakeDerivFX.ask(ctx, msg)
}

// Deriv's refusal of a run of long histories passes in a moment: the chart waits for it rather than showing
// Yahoo's forex days, which close where they open.
func TestForexWaitsOutDerivsRateLimit(t *testing.T) {
	prevWait := derivRateWait
	derivRateWait = time.Millisecond
	t.Cleanup(func() { derivRateWait = prevWait })
	f := fakeDerivFX{floor: utc("2026-12-01 00:00"), now: utc("2026-12-21 08:00"), span: 10 * 86400}
	withFakeDerivFX(t, f)
	left := 5 // 2, 4, 8, 16 and 30 waits: a minute of Deriv's
	f.mu, f.asked = &sync.Mutex{}, &[]map[string]any{}
	newDerivConn = func() derivConn { return refusingDeriv{f, &left} }
	ch := candles(t, "FX:EURUSD", "1D", 300)
	if ch.Provider != "Deriv" || left != 0 {
		t.Fatalf("provider %q, %d refusals left, notes %q", ch.Provider, left, ch.Notes)
	}
}

// Past a minute of refusals the chart goes on to the next source.
func TestForexGivesUpOnDerivAfterAMinute(t *testing.T) {
	prevWait := derivRateWait
	derivRateWait = time.Millisecond
	t.Cleanup(func() { derivRateWait = prevWait })
	f := fakeDerivFX{floor: utc("2026-12-01 00:00"), now: utc("2026-12-21 08:00"), span: 10 * 86400}
	withFakeDerivFX(t, f)
	left := 1000
	f.mu, f.asked = &sync.Mutex{}, &[]map[string]any{}
	newDerivConn = func() derivConn { return refusingDeriv{f, &left} }
	_, err := GetCandles(context.Background(), "FX:EURUSD", "1D", 300)
	if err == nil || !strings.Contains(err.Error(), "rate limit") {
		t.Fatalf("err %v", err)
	}
	if asked := 1000 - left; asked != 6 {
		t.Fatalf("asked %d times, want 6: one and five more", asked)
	}
}
