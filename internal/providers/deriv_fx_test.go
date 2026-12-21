package providers

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// fakeDerivFX answers ticks_history as Deriv's forex did when measured on 21 Dec 2026 (the review of this
// branch, live): the bars of min(count, 2000) steps of the granularity of wall-clock time back from end, the
// first stamped with the start of that stretch when it falls inside a bar; a stretch that starts on a Saturday
// or Sunday starts on the Friday before at 5m and longer, not at 1m; no bars from Friday 21:00 to Monday 00:00
// UTC, nor on 25 Dec and 1 Jan; history from floor, midnight a year back (0: the day of now less 364 days); an
// end before it answered with the newest bars.
type fakeDerivFX struct {
	mu         *sync.Mutex
	asked      *[]map[string]any
	now, floor int64
}

func (f fakeDerivFX) close() {}

// fxOpen is whether Deriv's forex trades at t.
func fxOpen(t int64) bool {
	u := time.Unix(t, 0).UTC()
	if md := u.Format("01-02"); md == "12-25" || md == "01-01" {
		return false
	}
	switch u.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	case time.Friday:
		return u.Hour() < 21
	}
	return true
}

// fxPrice is the fake's price of the bar at t: different every bar, so a bar in the wrong day shows.
func fxPrice(t int64) float64 { return 1 + float64(t/60%1000000)*1e-6 }

func (f fakeDerivFX) floorAt() int64 {
	if f.floor != 0 {
		return f.floor
	}
	return floorDiv(f.now-364*86400, 86400) * 86400
}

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
	g := int64(m["granularity"].(float64))
	floor := f.floorAt()
	end := f.now
	if e, ok := m["end"].(float64); ok && int64(e) >= floor {
		end = int64(e)
	}
	from := end - int64(min(2000, int(m["count"].(float64))))*g
	if g >= 300 {
		for wd := time.Unix(from, 0).UTC().Weekday(); wd == time.Saturday || wd == time.Sunday; wd = time.Unix(from, 0).UTC().Weekday() {
			from -= 86400
		}
	}
	from = max(from, floor)
	out := []any{}
	for h := floorDiv(from, g) * g; h <= end; h += g {
		if !fxOpen(h) {
			continue
		}
		p := fxPrice(h)
		out = append(out, map[string]any{"epoch": max(h, from), "open": p, "high": p + 0.0005, "low": p - 0.0005, "close": p + 0.0002})
	}
	return json.Marshal(map[string]any{"candles": out})
}

func withFakeDerivFX(t *testing.T, f fakeDerivFX) *[]map[string]any {
	t.Helper()
	var asked []map[string]any
	f.mu, f.asked = &sync.Mutex{}, &asked
	prev, prevNow := newDerivConn, derivNow
	newDerivConn = func() derivConn { return f }
	derivNow = func() time.Time { return time.Unix(f.now, 0) }
	t.Cleanup(func() { newDerivConn, derivNow = prev, prevNow; resetState() }) // its empty list of symbols is kept six hours
	resetState()
	return &asked
}

func histories(asked *[]map[string]any) []map[string]any {
	var out []map[string]any
	for _, m := range *asked {
		if m["ticks_history"] != nil {
			out = append(out, m)
		}
	}
	return out
}

func fxUTC(s string) int64 {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

type fxDay struct {
	date       int64
	o, h, l, c float64
}

// wantDays is the New York days the fake's hours from..to make, worked out apart from fxsession.go: an hour is in
// the day that New York's clock shows 7 hours after it.
func wantDays(from, to int64) []fxDay {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		panic(err)
	}
	var out []fxDay
	for h := from; h <= to; h += 3600 {
		if !fxOpen(h) {
			continue
		}
		l := time.Unix(h+7*3600, 0).In(ny)
		date := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC).Unix()
		p := fxPrice(h)
		if n := len(out); n > 0 && out[n-1].date == date {
			d := &out[n-1]
			d.h, d.l, d.c = math.Max(d.h, p+0.0005), math.Min(d.l, p-0.0005), p+0.0002
			continue
		}
		out = append(out, fxDay{date, p, p + 0.0005, p - 0.0005, p + 0.0002})
	}
	return out
}

func checkDays(t *testing.T, got []series.Candle, want []fxDay) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%d days from %v, want %d from %v", len(got), time.Unix(got[0].Time, 0).UTC(), len(want), time.Unix(want[0].date, 0).UTC())
	}
	for i, c := range got {
		w := want[i]
		if c.Time != w.date || c.Open != w.o || c.High != w.h || c.Low != w.l || c.Close != w.c {
			t.Fatalf("day %s: %+v, want %s %+v", time.Unix(c.Time, 0).UTC().Format(time.DateOnly), c, time.Unix(w.date, 0).UTC().Format(time.DateOnly), w)
		}
	}
}

// A forex pair's daily bars are New York's days from 17:00 to 17:00, made from Deriv's hourly bars, as
// tradingview.com's FX: days are; not Yahoo's, whose days close where they open (21 Dec 2026). They go back to
// Deriv's first, a year, and end there.
func TestForexDaysAreNewYorkSessionsFromDeriv(t *testing.T) {
	now := fxUTC("2026-12-21 08:00")
	f := fakeDerivFX{now: now}
	asked := withFakeDerivFX(t, f)
	ch := candles(t, "FX:EURUSD", "1D", 500)
	if ch.Provider != "Deriv" {
		t.Fatalf("provider %q, notes %q", ch.Provider, ch.Notes)
	}
	if !ch.Reached {
		t.Error("a forex pair's days end at Deriv's first: Reached")
	}
	// Deriv's first hour is 00:00 UTC on Monday 22 Dec 2025, two hours into that day: the first whole day is
	// Tuesday's, from 22:00 on Monday.
	checkDays(t, ch.Candles, wantDays(fxUTC("2025-12-22 22:00"), now))
	for _, m := range histories(asked) {
		if m["ticks_history"] != "frxEURUSD" || m["granularity"] != 3600.0 {
			t.Fatalf("asked %v", m)
		}
	}
	// Thursday 17 Dec's day opens with the hour of 22:00 on Wednesday and closes with the hour of 21:00 on Thursday.
	for _, c := range ch.Candles {
		if c.Time == fxUTC("2026-12-17 00:00") && (c.Open != fxPrice(fxUTC("2026-12-16 22:00")) || c.Close != fxPrice(fxUTC("2026-12-17 21:00"))+0.0002) {
			t.Errorf("Thursday %+v", c)
		}
	}
}

// Deriv's pages are a stretch of time each, so a short one isn't the end; an end before its history is
// answered with its newest bars, which aren't joined to the older ones again; and bars within the day before
// Deriv's first go on from the next source.
func TestDerivPagesPastShortPagesAndStopsAtItsYear(t *testing.T) {
	now := fxUTC("2026-12-21 08:00")
	f := fakeDerivFX{now: now}
	withFakeDerivFX(t, f)
	ch := candles(t, "FX:GBPUSD", "1h", 50000)
	if ch.Provider != "Deriv" {
		t.Fatalf("provider %q", ch.Provider)
	}
	if ch.Candles[0].Time != f.floorAt() {
		t.Fatalf("%d bars from %v: the pages stopped short of Deriv's first", len(ch.Candles), time.Unix(ch.Candles[0].Time, 0).UTC())
	}
	if ch.Reached {
		t.Error("an hourly chart goes on from Yahoo before Deriv's year: not Reached")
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
	resetState()
	setHandler(nil)
	older, err := CandlesBefore(context.Background(), "FX:GBPUSD", "1h", f.floorAt()-86400, 100)
	if err == nil && older.Provider == "Deriv" {
		t.Fatalf("before Deriv's year: %d bars from Deriv", len(older.Candles))
	}
}

// A minute chart on Monday morning has Friday's minutes: the stretches of the weekend, which have none, are
// stepped over, not taken for the start of Deriv's history (the review: Monday 21 Dec 2026, 617 bars of
// Monday's only, then ten flat ones from Yahoo).
func TestForexMinutesOnMondayHaveFridays(t *testing.T) {
	now := fxUTC("2026-12-21 03:00")
	withFakeDerivFX(t, fakeDerivFX{now: now})
	ch := candles(t, "FX:EURUSD", "1m", 3000)
	if ch.Provider != "Deriv" || len(ch.Candles) != 3000 {
		t.Fatalf("provider %q, %d bars, notes %q", ch.Provider, len(ch.Candles), ch.Notes)
	}
	if first := ch.Candles[0].Time; first >= fxUTC("2026-12-19 00:00") {
		t.Fatalf("first minute %v: not Friday's", time.Unix(first, 0).UTC())
	}
	if last := ch.Candles[len(ch.Candles)-1]; last.Time != now || last.Close != fxPrice(now)+0.0002 {
		t.Fatalf("last minute %+v", last)
	}
	// A paper rate or a quote asks 10 minutes (clampLimit's least): on Sunday they are Friday's last.
	resetState()
	sunday := fxUTC("2026-12-20 12:00")
	withFakeDerivFX(t, fakeDerivFX{now: sunday})
	r := candles(t, "FX:EURUSD", "1m", 2)
	if r.Provider != "Deriv" || r.Candles[len(r.Candles)-1].Time != fxUTC("2026-12-18 20:59") {
		t.Fatalf("Sunday's rate: provider %q, last %v", r.Provider, time.Unix(r.Candles[len(r.Candles)-1].Time, 0).UTC())
	}
}

// A poll of a 4h chart on the Monday after the closed Friday of 25 Dec gets an empty stretch; a daily chart
// after it still has the whole year (the review: 59 days from 7 Oct, kept six hours as the year).
func TestForexYearAfterAHolidayPollIsWhole(t *testing.T) {
	now := fxUTC("2026-12-28 08:00")
	withFakeDerivFX(t, fakeDerivFX{now: now})
	poll := candles(t, "FX:EURUSD", "4h", 5)
	if poll.Provider != "Deriv" || len(poll.Candles) < 5 {
		t.Fatalf("poll: provider %q, %d bars", poll.Provider, len(poll.Candles))
	}
	for _, tf := range []string{"1D", "1W", "1M"} {
		ch := candles(t, "FX:EURUSD", tf, 3000)
		if first := ch.Candles[0].Time; first > fxUTC("2026-01-05 00:00") {
			t.Errorf("%s: %d bars from %v, want the year", tf, len(ch.Candles), time.Unix(first, 0).UTC())
		}
	}
	day := candles(t, "FX:EURUSD", "1D", 3000)
	checkDays(t, day.Candles, wantDays(fxUTC("2025-12-29 22:00"), now))
}

// A 4h forex bar counts from New York's 17:00, as on tradingview.com: 22:00, 02:00, 06:00 UTC in the winter,
// 21:00, 01:00 in the summer.
func TestForexFourHoursCountFromNewYorksFive(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	ch := candles(t, "FX:EURUSD", "4h", 30)
	for _, c := range ch.Candles {
		if h := time.Unix(c.Time, 0).UTC().Hour(); (h+2)%4 != 0 {
			t.Fatalf("4h bar at %v", time.Unix(c.Time, 0).UTC())
		}
	}
	tf := series.MustParseTf("4h")
	summer := []series.Candle{{Time: fxUTC("2026-06-10 20:00"), Open: 1, High: 1, Low: 1, Close: 1}, {Time: fxUTC("2026-06-10 21:00"), Open: 2, High: 2, Low: 2, Close: 2}}
	got := fxResample(summer, tf)
	if len(got) != 2 || got[0].Time != fxUTC("2026-06-10 17:00") || got[1].Time != fxUTC("2026-06-10 21:00") {
		t.Fatalf("summer 4h %+v", got)
	}
	if d := fxDayStamp(fxUTC("2026-06-10 21:00")); d != fxUTC("2026-06-11 00:00") {
		t.Fatalf("summer 21:00 UTC is in %v", time.Unix(d, 0).UTC())
	}
	if d := fxDayStamp(fxUTC("2026-06-10 20:59")); d != fxUTC("2026-06-10 00:00") {
		t.Fatalf("summer 20:59 UTC is in %v", time.Unix(d, 0).UTC())
	}
}

// Weeks and months are of the New York days, and a weekly chart says that Deriv's week opens at 00:00 UTC.
func TestForexWeeksAreOfNewYorkDays(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	ch := candles(t, "FX:EURUSD", "1W", 10)
	lastWeek := ch.Candles[len(ch.Candles)-1]
	if lastWeek.Time != fxUTC("2026-12-21 00:00") || lastWeek.Open != fxPrice(fxUTC("2026-12-21 00:00")) {
		t.Fatalf("last week %+v at %v", lastWeek, time.Unix(lastWeek.Time, 0).UTC())
	}
	prev := ch.Candles[len(ch.Candles)-2]
	if prev.Close != fxPrice(fxUTC("2026-12-18 20:00"))+0.0002 {
		t.Fatalf("week of 14 Dec closes %v", prev.Close)
	}
	if !hasNote(ch.Notes, `opens at 00:00 UTC on Monday`) {
		t.Fatalf("notes %q", ch.Notes)
	}
	if day := candles(t, "FX:EURUSD", "1D", 10); hasNote(day.Notes, `opens at 00:00 UTC`) {
		t.Fatalf("a daily chart's notes %q", day.Notes)
	}
}

// A forex pair's year of hours is kept: the next daily, weekly or monthly chart asks Deriv only for the hours
// since its last kept bar (inside 60 days, Deriv's cheaper bucket), and older pages come from what is kept.
func TestForexDaysAskOnlyTheNewHoursOnceTheYearIsKept(t *testing.T) {
	f := fakeDerivFX{now: fxUTC("2026-12-21 08:00")}
	asked := withFakeDerivFX(t, f)
	first := candles(t, "FX:EURUSD", "1D", 300)
	full := len(histories(asked))
	if full < 5 {
		t.Fatalf("%d requests for the year", full)
	}
	// An hour on, through a fake that knows it, with the chart cache emptied but the hours kept.
	f.now += 3600
	f.mu, f.asked = &sync.Mutex{}, asked
	newDerivConn = func() derivConn { return f }
	derivNow = func() time.Time { return time.Unix(f.now, 0) }
	httpx.Shared = httpx.NewCache(400)
	week := candles(t, "FX:EURUSD", "1W", 30)
	h := histories(asked)[full:]
	if len(h) != 1 || h[0]["count"].(float64) > 4 || h[0]["end"] != "latest" {
		t.Fatalf("asked %v for the weekly chart once the year is kept", h)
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
	n := len(histories(asked))
	older, err := CandlesBefore(context.Background(), "FX:EURUSD", "1D", fxUTC("2026-06-01 00:00"), 50)
	if err != nil || older.Provider != "Deriv" || len(older.Candles) != 50 {
		t.Fatalf("older days: %v, %q, %d", err, older.Provider, len(older.Candles))
	}
	if older.Candles[49].Time != fxUTC("2026-05-29 00:00") {
		t.Fatalf("older days end %v", time.Unix(older.Candles[49].Time, 0).UTC())
	}
	if got := len(histories(asked)) - n; got != 0 {
		t.Fatalf("%d requests for days kept already", got)
	}
}

// At Deriv's first day a forex pair's older daily page is empty and says so, and isn't Yahoo's: its days close
// where they open. The day whose hours begin before an end isn't in the page before it.
func TestForexDaysEndAtDerivsFirst(t *testing.T) {
	f := fakeDerivFX{now: fxUTC("2026-12-21 08:00")}
	withFakeDerivFX(t, f)
	day := candles(t, "FX:EURUSD", "1D", 3000)
	first := day.Candles[0].Time
	setHandler(func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked %s", r.URL)
		return status(r, 404, ""), nil
	})
	for _, keep := range []bool{true, false} {
		if !keep {
			derivHours.Clear()
		}
		httpx.Shared = httpx.NewCache(400)
		older, err := CandlesBefore(context.Background(), "FX:EURUSD", "1D", first, 10)
		if err != nil || len(older.Candles) != 0 || !older.Reached {
			t.Fatalf("kept %v: %v, %d bars, reached %v", keep, err, len(older.Candles), older.Reached)
		}
		mid, err := CandlesBefore(context.Background(), "FX:EURUSD", "1D", fxUTC("2026-12-17 00:00"), 10)
		if err != nil || len(mid.Candles) != 10 || mid.Candles[9].Time != fxUTC("2026-12-16 00:00") {
			t.Fatalf("kept %v: before 17 Dec: %v %+v", keep, err, mid.Candles)
		}
	}
}

// A short chart's first day is a whole day too: the watchlist's change is of the last daily bars (GetQuotes),
// and a day cut at the start of the hours asked for would open at the wrong price.
func TestForexShortChartsFirstDayIsWhole(t *testing.T) {
	now := fxUTC("2026-12-21 08:00")
	withFakeDerivFX(t, fakeDerivFX{now: now})
	for _, limit := range []int{3, 10, 15} {
		resetState()
		ch := candles(t, "FX:EURUSD", "1D", limit)
		want := wantDays(fxUTC("2026-11-01 22:00"), now)
		checkDays(t, ch.Candles, want[len(want)-len(ch.Candles):])
	}
}

// The day, week or month that Deriv's year starts inside isn't whole and isn't shown.
func TestForexFirstBarAtDerivsFloorIsLeftOut(t *testing.T) {
	now := fxUTC("2026-12-21 08:00")
	withFakeDerivFX(t, fakeDerivFX{now: now, floor: fxUTC("2025-12-23 00:00")}) // a Tuesday; its day began at 22:00 on Monday
	for _, c := range []struct {
		tf    string
		first int64
	}{{"1D", fxUTC("2025-12-24 00:00")}, {"1W", fxUTC("2025-12-29 00:00")}, {"1M", fxUTC("2026-01-01 00:00")}} {
		ch := candles(t, "FX:EURUSD", c.tf, 2000)
		if got := ch.Candles[0].Time; got != c.first {
			t.Errorf("%s starts %v, want %v", c.tf, time.Unix(got, 0).UTC(), time.Unix(c.first, 0).UTC())
		}
	}
}

// refusingDeriv refuses its first n history requests as Deriv does a run of long ones.
type refusingDeriv struct {
	fakeDerivFX
	left *atomic.Int64
}

func (f refusingDeriv) ask(ctx context.Context, msg any) ([]byte, error) {
	raw, _ := json.Marshal(msg)
	if strings.Contains(string(raw), "ticks_history") && f.left.Add(-1) >= 0 {
		return []byte(`{"error":{"code":"RateLimit","message":"You have reached the rate limit for ticks_history_expensive."}}`), nil
	}
	return f.fakeDerivFX.ask(ctx, msg)
}

func withRefusingDeriv(t *testing.T, refusals int64) *atomic.Int64 {
	t.Helper()
	prevWait := derivRateWait
	derivRateWait = time.Millisecond
	t.Cleanup(func() { derivRateWait = prevWait })
	f := fakeDerivFX{now: fxUTC("2026-12-21 08:00")}
	withFakeDerivFX(t, f)
	left := &atomic.Int64{}
	left.Store(refusals)
	f.mu, f.asked = &sync.Mutex{}, &[]map[string]any{}
	newDerivConn = func() derivConn { return refusingDeriv{f, left} }
	return left
}

// Deriv's refusal of a run of long histories passes in a moment: a chart waits for it rather than showing
// Yahoo's forex days, which close where they open.
func TestForexWaitsOutDerivsRateLimit(t *testing.T) {
	left := withRefusingDeriv(t, 5) // 2, 4, 8, 16 and 30 waits: a minute of Deriv's
	ch := candles(t, "FX:EURUSD", "1D", 300)
	if ch.Provider != "Deriv" || left.Load() > 0 {
		t.Fatalf("provider %q, %d refusals left, notes %q", ch.Provider, left.Load(), ch.Notes)
	}
}

// Past a minute of refusals in one load, of all its pages, the chart goes on to the next source; Deriv's
// message is named once.
func TestForexGivesUpOnDerivAfterAMinute(t *testing.T) {
	left := withRefusingDeriv(t, 1000)
	_, err := GetCandles(context.Background(), "FX:EURUSD", "1D", 300)
	if err == nil || !strings.Contains(err.Error(), "Deriv: You have reached the rate limit") || strings.Contains(err.Error(), "Deriv: Deriv") {
		t.Fatalf("err %v", err)
	}
	if asked := 1000 - max(left.Load(), 0); asked != 6 {
		t.Fatalf("asked %d times, want 6: one and five more", asked)
	}
}

// A watchlist, a poll, the paper engine and the alerts don't wait out Deriv's rate limit: a refusing Deriv
// holds no other symbol's quote (the review: GetQuotes with a 15 s deadline took 60 s).
func TestForexQuotesDontWaitOutDerivsRateLimit(t *testing.T) {
	left := withRefusingDeriv(t, 1000000)
	derivRateWait = 2 * time.Second
	setHandler(func(r *http.Request) (*http.Response, error) { return status(r, 404, ""), nil })
	for _, ctx := range []context.Context{
		context.Background(), // the page's /api/quotes: a quote asks 3 days
		WithPriority(context.Background(), PriorityWatchlist),
	} {
		dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		start := time.Now()
		q := GetQuotes(dctx, []string{"FX:EURUSD", "FX:GBPUSD"})
		cancel()
		if took := time.Since(start); took > time.Second {
			t.Fatalf("quotes took %v", took)
		}
		if q["FX:EURUSD"].Error == "" {
			t.Fatalf("quote %+v", q["FX:EURUSD"])
		}
	}
	for _, p := range []Priority{PriorityLive, PriorityAlerts} {
		start := time.Now()
		_, err := GetCandles(WithPriority(context.Background(), p), "FX:EURUSD", "4h", 300)
		if err == nil || time.Since(start) > time.Second {
			t.Fatalf("priority %d: %v after %v", p, err, time.Since(start))
		}
	}
	if left.Load() == 1000000 {
		t.Fatal("Deriv wasn't asked")
	}
}

// Yahoo's forex days, on a pair Deriv doesn't serve, say they aren't the day's prices.
func TestYahooForexDaysSayTheyArentTheDays(t *testing.T) {
	resetState()
	setHandler(yahooChartAnswer(946684800, day))
	ch := candles(t, "FX:NZDCAD", "1D", 50)
	if ch.Provider != "Yahoo" || !hasNote(ch.Notes, `Yahoo's forex days aren't the day's real prices`) {
		t.Fatalf("provider %q, notes %q", ch.Provider, ch.Notes)
	}
	resetState()
	setHandler(yahooChartAnswer(946684800, 3600))
	if h := candles(t, "FX:NZDCAD", "1h", 50); hasNote(h.Notes, `Yahoo's forex days`) {
		t.Fatalf("an hourly chart's notes %q", h.Notes)
	}
}

// oandaDays answers OANDA's daily candles before `to`, and fails every request while *down is set.
func oandaDays(down *atomic.Bool) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api-fxpractice.oanda.com" {
			return status(r, 404, ""), nil
		}
		if down.Load() {
			return status(r, 500, "down"), nil
		}
		q := r.URL.Query()
		to, err := time.Parse(time.RFC3339, q.Get("to"))
		if err != nil {
			return status(r, 400, `{"errorMessage":"no to"}`), nil
		}
		n, _ := strconv.Atoi(q.Get("count"))
		var rows []map[string]any
		for at := to.Unix()/day*day - day*int64(n-1); at <= to.Unix(); at += day {
			rows = append(rows, map[string]any{"time": time.Unix(at, 0).UTC().Format(time.RFC3339Nano), "volume": 5, "complete": true,
				"mid": map[string]string{"o": "1", "h": "2", "l": "0.5", "c": "1.5"}})
		}
		return jsonResp(r, 200, map[string]any{"candles": rows}), nil
	}
}

// An OANDA token's older days go back to 2005: OANDA failing once on a 2023 page isn't the pair's first bar,
// so the page fails and is asked again, rather than end the chart at Deriv's year.
func TestOandaFailingOnAnOlderForexDayDoesntEndTheChart(t *testing.T) {
	asked := withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	feedKeysFile(t, "oanda")
	down := &atomic.Bool{}
	down.Store(true)
	setHandler(oandaDays(down))
	end := fxUTC("2023-06-01 00:00")
	ch, err := CandlesBefore(context.Background(), "FX:EURUSD", "1D", end, 100)
	if err == nil && (ch.Reached || len(ch.Candles) == 0) {
		t.Fatalf("OANDA down: %d bars, reached %v, notes %q; want an error", len(ch.Candles), ch.Reached, ch.Notes)
	}
	if n := len(histories(asked)); n != 0 {
		t.Errorf("asked Deriv %d times before its year", n)
	}
	down.Store(false)
	httpx.Shared = httpx.NewCache(400)
	ch, err = CandlesBefore(context.Background(), "FX:EURUSD", "1D", end, 100)
	if err != nil || ch.Provider != "OANDA" || len(ch.Candles) != 100 || ch.Reached {
		t.Fatalf("OANDA back: %v, %q, %d bars, reached %v", err, ch.Provider, len(ch.Candles), ch.Reached)
	}

	// Within Deriv's year, OANDA failing leaves Deriv to serve, but Deriv's start isn't the chart's.
	down.Store(true)
	httpx.Shared = httpx.NewCache(400)
	ch, err = CandlesBefore(context.Background(), "FX:EURUSD", "1D", fxUTC("2026-01-10 00:00"), 100)
	if err == nil && ch.Reached {
		t.Fatalf("OANDA down inside Deriv's year: %q, %d bars, reached", ch.Provider, len(ch.Candles))
	}
}

// An hourly page before Deriv's year comes from Yahoo without saying Deriv isn't answering: Deriv isn't asked.
func TestForexHoursBeforeDerivsYearDontBlameDeriv(t *testing.T) {
	asked := withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	setHandler(yahooChartAnswer(946684800, 3600))
	ch, err := CandlesBefore(context.Background(), "FX:EURUSD", "1h", fxUTC("2025-01-01 00:00"), 100)
	if err != nil || ch.Provider != "Yahoo" || hasNote(ch.Notes, "isn't answering") {
		t.Fatalf("%v, %q, notes %q", err, ch.Provider, ch.Notes)
	}
	if n := len(histories(asked)); n != 0 {
		t.Errorf("asked Deriv %d times before its year", n)
	}
}

// A 4h chart is on New York's 17:00 like a day: its older pages end at Deriv's first rather than join
// Yahoo's 4h bars, which are on UTC's hours.
func TestForexFourHoursEndAtDerivsFirst(t *testing.T) {
	withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	ch := candles(t, "FX:EURUSD", "4h", 5000)
	if !ch.Reached || ch.Provider != "Deriv" {
		t.Fatalf("provider %q, reached %v", ch.Provider, ch.Reached)
	}
	setHandler(func(r *http.Request) (*http.Response, error) {
		t.Errorf("asked %s", r.URL)
		return status(r, 404, ""), nil
	})
	for _, end := range []int64{ch.Candles[0].Time, fxUTC("2025-06-01 00:00")} {
		httpx.Shared = httpx.NewCache(400)
		older, err := CandlesBefore(context.Background(), "FX:EURUSD", "4h", end, 100)
		if err != nil || len(older.Candles) != 0 || !older.Reached {
			t.Fatalf("before %v: %v, %d bars, reached %v", time.Unix(end, 0).UTC(), err, len(older.Candles), older.Reached)
		}
	}
}

// Once the kept year has run out, an open weekly chart's poll (10 weeks: 1,680 hours, a window in Deriv's
// expensive bucket) asks the year again and keeps it, so the next polls ask only the newest hours.
func TestForexWeeklyPollKeepsTheYearAgain(t *testing.T) {
	asked := withFakeDerivFX(t, fakeDerivFX{now: fxUTC("2026-12-21 08:00")})
	candles(t, "FX:EURUSD", "1W", 10)
	if _, ok := derivHoursOf("frxEURUSD"); !ok {
		t.Fatal("the year isn't kept after a weekly poll")
	}
	*asked = nil
	httpx.Shared = httpx.NewCache(400)
	candles(t, "FX:EURUSD", "1W", 10)
	if h := histories(asked); len(h) != 1 || h[0]["end"] != "latest" {
		t.Fatalf("the next poll asked %v", h)
	}
}
