package sessions

import (
	"testing"
	"time"
)

func at(name string, y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, loc(name))
}

func wantDay(t *testing.T, name string, got Day, ok bool, date string, start, end, open, close time.Time, known bool) {
	t.Helper()
	if !ok {
		t.Errorf("%s: no day", name)
		return
	}
	if got.Date != date || !got.Start.Equal(start) || !got.End.Equal(end) || !got.Open.Equal(open) || !got.Close.Equal(close) || got.Known != known {
		t.Errorf("%s:\n got  %s start %v end %v open %v close %v known %v\n want %s start %v end %v open %v close %v known %v", name,
			got.Date, got.Start, got.End, got.Open, got.Close, got.Known, date, start, end, open, close, known)
	}
}

func TestDayAtForFuturesStartsTheEveningBefore(t *testing.T) {
	ex := For("CME:NQ1!")
	ct := "America/Chicago"
	// Sunday 2026-12-13 18:00 CT belongs to Monday the 14th, whose day began at 17:00 that Sunday.
	d, ok := ex.DayAt(at(ct, 2026, 12, 13, 18, 0))
	wantDay(t, "Sunday evening", d, ok, "2026-12-14", at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), true)
	// Monday 10:00 is the same day.
	d, ok = ex.DayAt(at(ct, 2026, 12, 14, 10, 0))
	wantDay(t, "Monday morning", d, ok, "2026-12-14", at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), true)
	// The daily break (16:00 to 17:00) is shut: the last day that began is still Monday's.
	d, ok = ex.DayAt(at(ct, 2026, 12, 14, 16, 30))
	wantDay(t, "the break", d, ok, "2026-12-14", at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), at(ct, 2026, 12, 13, 17, 0), at(ct, 2026, 12, 14, 16, 0), true)
	// At 17:00 Tuesday's day begins.
	d, ok = ex.DayAt(at(ct, 2026, 12, 14, 17, 0))
	wantDay(t, "reopen", d, ok, "2026-12-15", at(ct, 2026, 12, 14, 17, 0), at(ct, 2026, 12, 15, 16, 0), at(ct, 2026, 12, 14, 17, 0), at(ct, 2026, 12, 15, 16, 0), true)
	// Friday's day began Thursday evening; the weekend belongs to it until Sunday 17:00.
	d, ok = ex.DayAt(at(ct, 2026, 12, 19, 12, 0))
	wantDay(t, "Saturday", d, ok, "2026-12-18", at(ct, 2026, 12, 17, 17, 0), at(ct, 2026, 12, 18, 16, 0), at(ct, 2026, 12, 17, 17, 0), at(ct, 2026, 12, 18, 16, 0), true)
	// Across the clock change of Sunday 2026-03-08 the start is 17:00 CDT.
	d, ok = ex.DayAt(at(ct, 2026, 3, 8, 20, 0))
	wantDay(t, "daylight saving Sunday", d, ok, "2026-03-09", at(ct, 2026, 3, 8, 17, 0), at(ct, 2026, 3, 9, 16, 0), at(ct, 2026, 3, 8, 17, 0), at(ct, 2026, 3, 9, 16, 0), true)
	// Christmas is one of CME's likely holidays: the day is there, and says it isn't known.
	d, ok = ex.DayAt(at(ct, 2026, 12, 23, 10, 0))
	if !ok || d.Known {
		t.Errorf("Dec 23: %+v %v: the days around Christmas are not known", d, ok)
	}
}

func TestDayAtForForexStartsAt1700NewYork(t *testing.T) {
	ex := For("FX:EURUSD")
	ny := "America/New_York"
	d, ok := ex.DayAt(at(ny, 2026, 12, 13, 17, 5))
	wantDay(t, "Sunday evening", d, ok, "2026-12-14", at(ny, 2026, 12, 13, 17, 0), at(ny, 2026, 12, 14, 17, 0), at(ny, 2026, 12, 13, 17, 0), at(ny, 2026, 12, 14, 17, 0), true)
	d, ok = ex.DayAt(at(ny, 2026, 12, 16, 3, 0))
	wantDay(t, "Wednesday night", d, ok, "2026-12-16", at(ny, 2026, 12, 15, 17, 0), at(ny, 2026, 12, 16, 17, 0), at(ny, 2026, 12, 15, 17, 0), at(ny, 2026, 12, 16, 17, 0), true)
	d, ok = ex.DayAt(at(ny, 2026, 12, 19, 20, 0)) // Saturday evening: Friday's day
	wantDay(t, "weekend", d, ok, "2026-12-18", at(ny, 2026, 12, 17, 17, 0), at(ny, 2026, 12, 18, 17, 0), at(ny, 2026, 12, 17, 17, 0), at(ny, 2026, 12, 18, 17, 0), true)
	// 2026-03-08 the clocks go forward at 02:00: Sunday's 17:00 is EDT.
	d, ok = ex.DayAt(at(ny, 2026, 3, 8, 18, 0))
	wantDay(t, "after the change", d, ok, "2026-03-09", at(ny, 2026, 3, 8, 17, 0), at(ny, 2026, 3, 9, 17, 0), at(ny, 2026, 3, 8, 17, 0), at(ny, 2026, 3, 9, 17, 0), true)
	// Christmas Day 2025 (Thursday) reopens at 17:00: that evening starts Friday's day. Not confirmed.
	d, ok = ex.DayAt(at(ny, 2025, 12, 25, 18, 0))
	wantDay(t, "reopening on Christmas", d, ok, "2025-12-26", at(ny, 2025, 12, 25, 17, 0), at(ny, 2025, 12, 26, 17, 0), at(ny, 2025, 12, 25, 17, 0), at(ny, 2025, 12, 26, 17, 0), true)
	d, _ = ex.DayAt(at(ny, 2025, 12, 25, 10, 0)) // the shut morning: the last day that began, Christmas Eve's day (ended 17:00 on the 24th)
	if d.Date != "2025-12-24" {
		t.Errorf("shut Christmas morning: %+v", d)
	}
}

func TestDayAtForTokyoIsOneDayWithItsLunchBreak(t *testing.T) {
	ex := For("YAHOO:7203.T")
	jp := "Asia/Tokyo"
	for _, h := range [][2]int{{9, 0}, {11, 29}, {11, 45}, {12, 30}, {15, 29}} {
		d, ok := ex.DayAt(at(jp, 2026, 12, 15, h[0], h[1]))
		wantDay(t, "Tokyo", d, ok, "2026-12-15", at(jp, 2026, 12, 15, 9, 0), at(jp, 2026, 12, 15, 15, 30), at(jp, 2026, 12, 15, 9, 0), at(jp, 2026, 12, 15, 15, 30), true)
	}
	// Shut after 15:30, at the weekend and on a holiday: the last day that began.
	for _, when := range []time.Time{at(jp, 2026, 12, 15, 18, 0), at(jp, 2026, 12, 15, 8, 0).Add(24 * time.Hour)} {
		d, ok := ex.DayAt(when)
		if !ok {
			t.Fatal("no day")
		}
		_ = d
	}
	d, _ := ex.DayAt(at(jp, 2026, 12, 15, 8, 0)) // before today's open: yesterday's
	if d.Date != "2026-12-14" {
		t.Errorf("before the open: %s", d.Date)
	}
	d, _ = ex.DayAt(at(jp, 2026, 12, 31, 10, 0)) // Market Holiday
	if d.Date != "2026-12-30" {
		t.Errorf("New Year's Eve: %s", d.Date)
	}
}

func TestDayAtForUSHasTheRegularSessionInsideTheExtendedOne(t *testing.T) {
	ex := For("US:AAPL")
	ny := "America/New_York"
	// An ordinary day: extended 04:00 to 20:00, regular 09:30 to 16:00.
	for _, h := range [][2]int{{4, 0}, {9, 30}, {19, 59}} {
		d, ok := ex.DayAt(at(ny, 2026, 12, 9, h[0], h[1]))
		wantDay(t, "ordinary", d, ok, "2026-12-09", at(ny, 2026, 12, 9, 4, 0), at(ny, 2026, 12, 9, 20, 0), at(ny, 2026, 12, 9, 9, 30), at(ny, 2026, 12, 9, 16, 0), true)
	}
	// An early close: regular to 13:00, extended to 17:00.
	d, ok := ex.DayAt(at(ny, 2026, 11, 27, 14, 0))
	wantDay(t, "early close", d, ok, "2026-11-27", at(ny, 2026, 11, 27, 4, 0), at(ny, 2026, 11, 27, 17, 0), at(ny, 2026, 11, 27, 9, 30), at(ny, 2026, 11, 27, 13, 0), true)
	// Christmas Day is shut: the last day that began is Christmas Eve's early close.
	d, ok = ex.DayAt(at(ny, 2026, 12, 25, 11, 0))
	wantDay(t, "holiday", d, ok, "2026-12-24", at(ny, 2026, 12, 24, 4, 0), at(ny, 2026, 12, 24, 17, 0), at(ny, 2026, 12, 24, 9, 30), at(ny, 2026, 12, 24, 13, 0), true)
	// Before 04:00 on a Tuesday: Monday's day.
	d, _ = ex.DayAt(at(ny, 2026, 12, 15, 3, 0))
	if d.Date != "2026-12-14" {
		t.Errorf("before the pre-market: %s", d.Date)
	}
	// A year past the tables: the day is there and not known.
	d, ok = ex.DayAt(at(ny, 2030, 3, 5, 10, 0))
	if !ok || d.Known || d.Date != "2030-03-05" {
		t.Errorf("2030: %+v", d)
	}
}

func TestDayAtForCryptoIsUTC(t *testing.T) {
	d, ok := For("BINANCE:BTCUSDT").DayAt(time.Date(2026, 12, 15, 23, 59, 0, 0, time.UTC))
	wantDay(t, "crypto", d, ok, "2026-12-15", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), true)
	// An instant given in another zone still belongs to UTC's date.
	d, _ = For("BINANCE:BTCUSDT").DayAt(time.Date(2026, 12, 16, 3, 0, 0, 0, loc("Asia/Tokyo")))
	if d.Date != "2026-12-15" {
		t.Errorf("03:00 Tokyo on the 16th is the 15th in UTC: %s", d.Date)
	}
	if _, ok := (Exchange{}).DayAt(utc(2026, 12, 15, 0, 0)); ok {
		t.Error("an exchange without hours has no days")
	}
}

func TestDayAtOfASessionThatHaltsAndReopens(t *testing.T) {
	// A futures-like exchange whose holiday halts at 12:00 and reopens at 17:00 Central: the part before the
	// halt belongs to the holiday's date, the reopening starts the next date's day.
	s := &spec{id: "T", tz: "America/Chicago", loc: loc("America/Chicago"), anchor: hm(17, 0), special: map[string][]seg{}, names: map[string]string{}}
	day := []seg{{0, hm(16, 0), Open}, {hm(17, 0), hm(24, 0), Open}}
	for d := time.Monday; d <= time.Thursday; d++ {
		s.week[d] = day
	}
	s.week[time.Friday] = []seg{{0, hm(16, 0), Open}}
	s.week[time.Sunday] = []seg{{hm(17, 0), hm(24, 0), Open}}
	s.special["2026-11-26"] = []seg{{0, hm(12, 0), Open}, {hm(17, 0), hm(24, 0), Open}} // Thursday: halt at 12:00, back at 17:00
	s.names["2026-11-26"] = "Thanksgiving"
	s.special["2026-11-27"] = []seg{{0, hm(12, 15), Open}}
	s.names["2026-11-27"] = "Early close"
	ex := Exchange{s}
	ct := "America/Chicago"
	d, ok := ex.DayAt(at(ct, 2026, 11, 26, 9, 0))
	wantDay(t, "before the halt", d, ok, "2026-11-26", at(ct, 2026, 11, 25, 17, 0), at(ct, 2026, 11, 26, 12, 0), at(ct, 2026, 11, 25, 17, 0), at(ct, 2026, 11, 26, 12, 0), false)
	d, ok = ex.DayAt(at(ct, 2026, 11, 26, 14, 0)) // halted: still that day
	wantDay(t, "halted", d, ok, "2026-11-26", at(ct, 2026, 11, 25, 17, 0), at(ct, 2026, 11, 26, 12, 0), at(ct, 2026, 11, 25, 17, 0), at(ct, 2026, 11, 26, 12, 0), false)
	d, ok = ex.DayAt(at(ct, 2026, 11, 26, 18, 0)) // reopened: Friday's day
	wantDay(t, "reopened", d, ok, "2026-11-27", at(ct, 2026, 11, 26, 17, 0), at(ct, 2026, 11, 27, 12, 15), at(ct, 2026, 11, 26, 17, 0), at(ct, 2026, 11, 27, 12, 15), false)
}

// TestDaysNeverOverlapAndHoldEveryBar: over a whole year, every bar of a session falls in exactly one day, the
// same day for every bar of that day, and no two days overlap. VWAP's anchor is built on it.
func TestDaysNeverOverlapAndHoldEveryBar(t *testing.T) {
	step := 10 * time.Minute
	if testing.Short() {
		step = time.Hour
	}
	for _, id := range []string{"US:AAPL", "YAHOO:RELIANCE.NS", "NSE:A", "CME:NQ1!", "FX:EURUSD", "YAHOO:VOD.L", "YAHOO:SAP.DE", "YAHOO:7203.T", "YAHOO:BHP.AX", "BINANCE:BTCUSDT"} {
		ex := For(id)
		start := utc(2026, 1, 1, 0, 0)
		end := utc(2027, 1, 1, 0, 0)
		byDate := map[string]Day{}
		for tm := start; tm.Before(end); tm = tm.Add(step) {
			if ex.s.at(tm, false).shut() {
				continue
			}
			d, ok := ex.DayAt(tm)
			if !ok {
				t.Fatalf("%s: a bar at %v has no day", id, tm)
			}
			if tm.Before(d.Start) || !tm.Before(d.End) {
				t.Fatalf("%s: bar %v is outside its day %s [%v, %v)", id, tm, d.Date, d.Start, d.End)
			}
			if prev, seen := byDate[d.Date]; seen && prev != d {
				t.Fatalf("%s: two answers for %s: %+v and %+v", id, d.Date, prev, d)
			}
			byDate[d.Date] = d
		}
		var days []Day
		for _, d := range byDate {
			days = append(days, d)
		}
		sortDays(days)
		for i := 1; i < len(days); i++ {
			if days[i].Start.Before(days[i-1].End) {
				t.Errorf("%s: %s [%v, %v) overlaps %s [%v, %v)", id, days[i-1].Date, days[i-1].Start, days[i-1].End, days[i].Date, days[i].Start, days[i].End)
			}
		}
		if len(days) < 200 {
			t.Errorf("%s: only %d days in a year", id, len(days))
		}
	}
}

func sortDays(d []Day) {
	for i := 1; i < len(d); i++ {
		for j := i; j > 0 && d[j].Start.Before(d[j-1].Start); j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
}

func TestClockDateGoesByTheClockAlone(t *testing.T) {
	for _, c := range []struct {
		symbol, zone string
		at           [4]int // month, day, hour, minute of 2026
		want         string
	}{
		{"US:AAPL", "America/New_York", [4]int{12, 19, 12, 0}, "2026-12-19"}, // a Saturday
		{"NSE:TCS", "Asia/Kolkata", [4]int{12, 20, 0, 0}, "2026-12-20"},
		{"CME:NQ1!", "America/Chicago", [4]int{12, 19, 12, 0}, ""}, // their days begin the evening before
		{"FX:EURUSD", "America/New_York", [4]int{12, 18, 18, 0}, ""},
	} {
		if got := For(c.symbol).ClockDate(at(c.zone, 2026, time.Month(c.at[0]), c.at[1], c.at[2], c.at[3])); got != c.want {
			t.Errorf("%s at %v: %s, want %s", c.symbol, c.at, got, c.want)
		}
	}
	if d := (Exchange{}).ClockDate(time.Now()); d != "" {
		t.Errorf("no exchange: %s", d)
	}
}

func TestLastClose(t *testing.T) {
	ny, in, sy := "America/New_York", "Asia/Kolkata", "Australia/Sydney"
	lo, fr, to := "Europe/London", "Europe/Berlin", "Asia/Tokyo"
	day := func(m time.Month, d int) (time.Time, time.Time) {
		return utc(2026, m, d, 0, 0), utc(2026, m, d+1, 0, 0)
	}
	one := func(m time.Month, d int) [2]time.Time { a, b := day(m, d); return [2]time.Time{a, b} }
	for _, c := range []struct {
		name, symbol string
		from, to     time.Time
		want         time.Time // zero: not known
	}{
		{"a day", "US:AAPL", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), at(ny, 2026, 12, 15, 16, 0)},
		{"a half day", "US:AAPL", utc(2026, 11, 27, 0, 0), utc(2026, 11, 28, 0, 0), at(ny, 2026, 11, 27, 13, 0)},
		{"a holiday", "US:AAPL", utc(2026, 12, 25, 0, 0), utc(2026, 12, 26, 0, 0), time.Time{}},
		{"the week of Good Friday", "US:AAPL", utc(2026, 3, 30, 0, 0), utc(2026, 4, 6, 0, 0), at(ny, 2026, 4, 2, 16, 0)},
		{"a month that ends on a Sunday", "US:AAPL", utc(2026, 5, 1, 0, 0), utc(2026, 6, 1, 0, 0), at(ny, 2026, 5, 29, 16, 0)},
		{"a year no table covers", "US:AAPL", utc(2019, 12, 17, 0, 0), utc(2019, 12, 18, 0, 0), time.Time{}},
		{"NSE before its closing auction", "NSE:TCS", one(7, 31)[0], one(7, 31)[1], at(in, 2026, 7, 31, 15, 30)},
		{"NSE, the auction's first day, 15:15 to 15:35", "NSE:TCS", one(8, 3)[0], one(8, 3)[1], at(in, 2026, 8, 3, 15, 35)},
		{"NSE's Muhurat", "NSE:TCS", one(11, 8)[0], one(11, 8)[1], at(in, 2026, 11, 8, 15, 35)},
		{"NSE, the last day of that", "NSE:TCS", one(12, 4)[0], one(12, 4)[1], at(in, 2026, 12, 4, 15, 35)},
		{"NSE since the auction runs 15:30 to 15:40", "NSE:TCS", one(12, 7)[0], one(12, 7)[1], at(in, 2026, 12, 7, 15, 40)},
		{"NSE's week into the change", "NSE:TCS", utc(2026, 12, 1, 0, 0), utc(2026, 12, 9, 0, 0), at(in, 2026, 12, 8, 15, 40)},
		{"BSE", "BSE:TCS", one(12, 15)[0], one(12, 15)[1], at(in, 2026, 12, 15, 15, 40)},
		{"London", "YAHOO:VOD.L", one(12, 15)[0], one(12, 15)[1], at(lo, 2026, 12, 15, 16, 36)},
		{"London's half day", "YAHOO:VOD.L", one(12, 24)[0], one(12, 24)[1], at(lo, 2026, 12, 24, 12, 36)},
		{"Xetra", "YAHOO:SAP.DE", one(12, 15)[0], one(12, 15)[1], at(fr, 2026, 12, 15, 17, 36)},
		{"Xetra's last day of the year", "YAHOO:SAP.DE", one(12, 30)[0], one(12, 30)[1], at(fr, 2026, 12, 30, 14, 6)},
		{"Tokyo, whose auction ends with the session", "YAHOO:7203.T", one(12, 15)[0], one(12, 15)[1], at(to, 2026, 12, 15, 15, 30)},
		{"Sydney's half day", "YAHOO:BHP.AX", one(12, 24)[0], one(12, 24)[1], at(sy, 2026, 12, 24, 14, 11)},
		{"NSE in a year without a list yet", "NSE:TCS", utc(2027, 3, 2, 0, 0), utc(2027, 3, 3, 0, 0), time.Time{}},
		{"BSE's Muhurat, whose hours weren't seen", "BSE:TCS", utc(2026, 11, 8, 0, 0), utc(2026, 11, 9, 0, 0), time.Time{}},
		{"Sydney", "YAHOO:BHP.AX", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), at(sy, 2026, 12, 15, 16, 11)},
		{"futures", "CME:NQ1!", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), time.Time{}},
		{"forex", "FX:EURUSD", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), time.Time{}},
		{"crypto", "BINANCE:BTCUSDT", utc(2026, 12, 15, 0, 0), utc(2026, 12, 16, 0, 0), time.Time{}},
	} {
		got, ok := For(c.symbol).LastClose(c.from, c.to)
		if ok == c.want.IsZero() || !got.Equal(c.want) {
			t.Errorf("%s: %v %v, want %v", c.name, got, ok, c.want)
		}
	}
}

// The closing auction moves the last price alone: the trading day, which VWAP and pivots go by, and the market's state
// have the end of continuous trading as before.
func TestTheAuctionLeavesTheDayAlone(t *testing.T) {
	for symbol, c := range map[string]time.Time{
		"NSE:TCS": at("Asia/Kolkata", 2026, 12, 15, 15, 30), "YAHOO:VOD.L": at("Europe/London", 2026, 12, 15, 16, 30),
		"YAHOO:SAP.DE": at("Europe/Berlin", 2026, 12, 15, 17, 30), "YAHOO:BHP.AX": at("Australia/Sydney", 2026, 12, 15, 16, 0),
	} {
		d, ok := For(symbol).DayAt(c.Add(-time.Minute))
		if !ok || !d.Close.Equal(c) || !d.End.Equal(c) || For(symbol).StatusAt(c).State != Closed {
			t.Errorf("%s: closes at %v, ends at %v, then %v", symbol, d.Close, d.End, For(symbol).StatusAt(c).State)
		}
	}
}
