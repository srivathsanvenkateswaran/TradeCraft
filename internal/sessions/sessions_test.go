package sessions

import (
	"testing"
	"time"
)

func utc(y int, m time.Month, d, h, mi int) time.Time {
	return time.Date(y, m, d, h, mi, 0, 0, time.UTC)
}

type probe struct {
	name string
	at   time.Time
	want State
	next time.Time // zero: not checked
}

func run(t *testing.T, ex Exchange, ps []probe) {
	t.Helper()
	for _, p := range ps {
		st := ex.StatusAt(p.at)
		got, next := st.State, st.Next
		if got == Unknown { // an unconfirmed day: its regular hours are the answer these rows ask for
			r := ex.RegularStatusAt(p.at)
			got, next = r.State, r.Next
		}
		if got != p.want {
			t.Errorf("%s: at %s state %q, want %q", p.name, p.at.Format(time.RFC3339), got, p.want)
		}
		if !p.next.IsZero() && !next.Equal(p.next) {
			t.Errorf("%s: at %s next %s, want %s", p.name, p.at.Format(time.RFC3339), next.UTC().Format(time.RFC3339), p.next.UTC().Format(time.RFC3339))
		}
	}
}

func TestNasdaqOpenPreAndPost(t *testing.T) {
	ex := For("US:AAPL")
	// Wednesday 2026-12-09, winter: New York is UTC-5.
	run(t, ex, []probe{
		{"before pre", utc(2026, 12, 9, 8, 59), Closed, utc(2026, 12, 9, 9, 0)},
		{"pre opens 04:00", utc(2026, 12, 9, 9, 0), PreMarket, utc(2026, 12, 9, 14, 30)},
		{"open 09:30", utc(2026, 12, 9, 14, 30), Open, utc(2026, 12, 9, 21, 0)},
		{"last minute", utc(2026, 12, 9, 20, 59), Open, utc(2026, 12, 9, 21, 0)},
		{"post 16:00", utc(2026, 12, 9, 21, 0), PostMarket, utc(2026, 12, 10, 1, 0)},
		{"closed 20:00", utc(2026, 12, 10, 1, 0), Closed, utc(2026, 12, 10, 9, 0)},
	})
	if !ex.ExtendedHours() {
		t.Error("US has extended hours")
	}
}

func TestHolidaysAndHalfDays(t *testing.T) {
	ex := For("US:AAPL")
	run(t, ex, []probe{
		// The plan's days.
		{"Christmas 2026", utc(2026, 12, 25, 15, 0), Holiday, utc(2026, 12, 28, 9, 0)},
		{"day after Thanksgiving 2026, open", utc(2026, 11, 27, 15, 0), Open, utc(2026, 11, 27, 18, 0)},
		{"day after Thanksgiving 2026, 13:00 sharp", utc(2026, 11, 27, 18, 0), PostMarket, utc(2026, 11, 27, 22, 0)},
		{"day after Thanksgiving 2026, after 17:00", utc(2026, 11, 27, 22, 0), Closed, utc(2026, 11, 30, 9, 0)},
		// Early closes, in summer time (UTC-4).
		{"2025-07-03 open at 16:59 UTC", utc(2025, 7, 3, 16, 59), Open, utc(2025, 7, 3, 17, 0)},
		{"2025-07-03 post", utc(2025, 7, 3, 17, 0), PostMarket, utc(2025, 7, 3, 21, 0)},
		// Holidays that move: July 4, 2026 is a Saturday, so Friday the 3rd is shut.
		{"Independence Day observed 2026", utc(2026, 7, 3, 15, 0), Holiday, utc(2026, 7, 6, 8, 0)},
		{"Good Friday 2025", utc(2025, 4, 18, 15, 0), Holiday, utc(2025, 4, 21, 8, 0)},
		{"Good Friday 2027", utc(2027, 3, 26, 15, 0), Holiday, utc(2027, 3, 29, 8, 0)},
		{"Christmas observed Friday 2027-12-24", utc(2027, 12, 24, 15, 0), Holiday, utc(2027, 12, 27, 9, 0)},
		{"Juneteenth observed 2027-06-18", utc(2027, 6, 18, 15, 0), Holiday, utc(2027, 6, 21, 8, 0)},
		{"day of mourning 2025-01-09", utc(2025, 1, 9, 15, 0), Holiday, utc(2025, 1, 10, 9, 0)},
		{"Saturday", utc(2026, 12, 12, 15, 0), Closed, utc(2026, 12, 14, 9, 0)},
	})
	if n, ok := ex.Holiday(utc(2026, 11, 27, 15, 0)); !ok || n != "Early close" {
		t.Errorf("Holiday on 2026-11-27 = %q, %v", n, ok)
	}
	if _, ok := ex.Holiday(utc(2026, 12, 9, 15, 0)); ok {
		t.Error("an ordinary day has no holiday name")
	}
}

func TestNewYorkFollowsDaylightSaving(t *testing.T) {
	ex := For("US:AAPL")
	run(t, ex, []probe{
		// 2026-03-08 the clocks go forward: Friday 03-06 09:30 is 14:30 UTC, Monday 03-09 09:30 is 13:30 UTC.
		{"Friday before, 13:30Z is pre", utc(2026, 3, 6, 13, 30), PreMarket, utc(2026, 3, 6, 14, 30)},
		{"Friday before, 14:30Z is open", utc(2026, 3, 6, 14, 30), Open, utc(2026, 3, 6, 21, 0)},
		{"Monday after, 13:29Z is pre", utc(2026, 3, 9, 13, 29), PreMarket, utc(2026, 3, 9, 13, 30)},
		{"Monday after, 13:30Z is open", utc(2026, 3, 9, 13, 30), Open, utc(2026, 3, 9, 20, 0)},
		// 2026-11-01 they go back: Friday 10-30 close at 20:00Z, Monday 11-02 at 21:00Z.
		{"Friday before fall, 20:00Z is post", utc(2026, 10, 30, 20, 0), PostMarket, utc(2026, 10, 31, 0, 0)},
		{"Monday after fall, 20:00Z is open", utc(2026, 11, 2, 20, 0), Open, utc(2026, 11, 2, 21, 0)},
	})
}

func TestNSEHours(t *testing.T) {
	for _, id := range []string{"YAHOO:RELIANCE.NS", "NSE:RELIANCE"} {
		ex := For(id)
		// India has no daylight saving: 09:15 IST is 03:45 UTC in every month.
		for _, d := range []time.Time{utc(2026, 1, 20, 0, 0), utc(2026, 7, 21, 0, 0)} {
			run(t, ex, []probe{
				{"pre-open", d.Add(3*time.Hour + 30*time.Minute), PreMarket, d.Add(3*time.Hour + 45*time.Minute)},
				{"open", d.Add(3*time.Hour + 45*time.Minute), Open, d.Add(10 * time.Hour)},
				{"last minute", d.Add(9*time.Hour + 59*time.Minute), Open, d.Add(10 * time.Hour)},
				{"closed 15:30", d.Add(10 * time.Hour), Closed, utc(d.Year(), d.Month(), d.Day()+1, 3, 30)},
			})
		}
		if ex.ExtendedHours() {
			t.Error("NSE has no extended hours")
		}
	}
}

func TestNSEHolidaysAndMuhurat(t *testing.T) {
	ex := For("YAHOO:TCS.NS")
	run(t, ex, []probe{
		{"Republic Day 2026", utc(2026, 1, 26, 4, 0), Holiday, utc(2026, 1, 27, 3, 30)},
		{"added by circular: 2026-01-15", utc(2026, 1, 15, 4, 0), Holiday, utc(2026, 1, 16, 3, 30)},
		{"Good Friday 2026", utc(2026, 4, 3, 4, 0), Holiday, utc(2026, 4, 6, 3, 30)},
		{"Christmas 2025", utc(2025, 12, 25, 4, 0), Holiday, utc(2025, 12, 26, 3, 30)},
		{"Holi 2025", utc(2025, 3, 14, 4, 0), Holiday, utc(2025, 3, 17, 3, 30)},
		// Muhurat 2025-10-21 is on the holiday list and has 13:45 to 14:45 IST, which is 08:15 to 09:15 UTC.
		{"Muhurat 2025 before", utc(2025, 10, 21, 7, 59), Holiday, utc(2025, 10, 21, 8, 0)},
		{"Muhurat 2025 open", utc(2025, 10, 21, 8, 15), Open, utc(2025, 10, 21, 9, 15)},
		{"Muhurat 2025 after", utc(2025, 10, 21, 9, 15), Holiday, utc(2025, 10, 23, 3, 30)},
		// 2026-11-08 is a Sunday: pre-open 14:05 IST (08:35Z), open 14:20 (08:50Z) to 15:30 (10:00Z).
		{"Muhurat 2026 pre-open", utc(2026, 11, 8, 8, 35), PreMarket, utc(2026, 11, 8, 8, 50)},
		{"Muhurat 2026 open", utc(2026, 11, 8, 8, 50), Open, utc(2026, 11, 8, 10, 0)},
		{"Sunday otherwise", utc(2026, 11, 15, 8, 50), Closed, utc(2026, 11, 16, 3, 30)},
		{"Diwali Balipratipada 2026-11-10", utc(2026, 11, 10, 5, 0), Holiday, utc(2026, 11, 11, 3, 30)},
	})
	if !ex.Known(utc(2026, 6, 1, 0, 0)) || !ex.Known(utc(2025, 6, 1, 0, 0)) {
		t.Error("NSE's 2025 and 2026 are known")
	}
	if ex.Known(utc(2027, 6, 1, 0, 0)) {
		t.Error("NSE has not published 2027")
	}
	// 2027's Republic Day is a Tuesday and NSE has not said: the regular day, unconfirmed.
	run(t, ex, []probe{{"2027 unknown", utc(2027, 1, 26, 4, 0), Open, utc(2027, 1, 26, 10, 0)}})
}

func TestBSEHasHoursAndNoTable(t *testing.T) {
	ex := For("YAHOO:500325.BO")
	if ex.ID() != "BSE" || ex.Known(utc(2025, 6, 1, 0, 0)) || ex.Known(utc(2027, 6, 1, 0, 0)) {
		t.Fatalf("BSE: %q", ex.ID())
	}
	run(t, ex, []probe{{"open", utc(2026, 6, 2, 4, 0), Open, utc(2026, 6, 2, 10, 0)}})
}

func TestLondonAcrossDaylightSaving(t *testing.T) {
	ex := For("YAHOO:VOD.L")
	run(t, ex, []probe{
		// Clocks go forward on 2027-03-28 (Sunday). Good Friday and Easter Monday are shut.
		{"Thursday before: 08:00 GMT", utc(2027, 3, 25, 8, 0), Open, utc(2027, 3, 25, 16, 30)},
		{"Thursday before: 07:59 GMT", utc(2027, 3, 25, 7, 59), Closed, utc(2027, 3, 25, 8, 0)},
		{"Good Friday", utc(2027, 3, 26, 10, 0), Holiday, utc(2027, 3, 30, 7, 0)},
		{"Easter Monday", utc(2027, 3, 29, 10, 0), Holiday, utc(2027, 3, 30, 7, 0)},
		{"Tuesday after: 07:00Z is 08:00 BST", utc(2027, 3, 30, 7, 0), Open, utc(2027, 3, 30, 15, 30)},
		{"Tuesday after: 06:59Z", utc(2027, 3, 30, 6, 59), Closed, utc(2027, 3, 30, 7, 0)},
		// Back on 2027-10-31.
		{"Friday before fall: 07:00Z", utc(2027, 10, 29, 7, 0), Open, utc(2027, 10, 29, 15, 30)},
		{"Monday after fall: 08:00Z", utc(2027, 11, 1, 8, 0), Open, utc(2027, 11, 1, 16, 30)},
		{"Monday after fall: 07:00Z", utc(2027, 11, 1, 7, 0), Closed, utc(2027, 11, 1, 8, 0)},
		{"Christmas Eve 2027 half day: 12:29", utc(2027, 12, 24, 12, 29), Open, utc(2027, 12, 24, 12, 30)},
		{"Christmas Eve 2027 half day: 12:30", utc(2027, 12, 24, 12, 30), Closed, utc(2027, 12, 29, 8, 0)},
		{"Boxing Day substitute 2027", utc(2027, 12, 28, 10, 0), Holiday, utc(2027, 12, 29, 8, 0)},
		{"Christmas 2026", utc(2026, 12, 25, 10, 0), Holiday, utc(2026, 12, 29, 8, 0)},
		{"Christmas Eve 2026 half day", utc(2026, 12, 24, 12, 30), Closed, utc(2026, 12, 29, 8, 0)},
	})
	if !ex.Known(utc(2026, 6, 1, 0, 0)) || !ex.Known(utc(2027, 6, 1, 0, 0)) || ex.Known(utc(2029, 6, 1, 0, 0)) {
		t.Error("London: 2025 to 2028 are covered")
	}
}

func TestFrankfurtAcrossDaylightSaving(t *testing.T) {
	ex := For("YAHOO:SAP.DE")
	run(t, ex, []probe{
		{"Thursday before: 09:00 CET is 08:00Z", utc(2027, 3, 25, 8, 0), Open, utc(2027, 3, 25, 16, 30)},
		{"Thursday before: 07:59Z", utc(2027, 3, 25, 7, 59), Closed, utc(2027, 3, 25, 8, 0)},
		{"Easter Monday", utc(2027, 3, 29, 10, 0), Holiday, utc(2027, 3, 30, 7, 0)},
		{"Tuesday after: 09:00 CEST is 07:00Z", utc(2027, 3, 30, 7, 0), Open, utc(2027, 3, 30, 15, 30)},
		{"Monday after fall (10-31): 09:00 CET is 08:00Z", utc(2027, 11, 1, 8, 0), Open, utc(2027, 11, 1, 16, 30)},
		{"Christmas Eve 2027 has no trading", utc(2027, 12, 24, 10, 0), Holiday, utc(2027, 12, 27, 8, 0)},
		{"New Year's Eve 2027", utc(2027, 12, 31, 10, 0), Holiday, utc(2027, 12, 31, 23, 0)},
	})
}

func TestTokyoHasALunchBreak(t *testing.T) {
	ex := For("YAHOO:7203.T")
	// Japan has no daylight saving: 09:00 JST is 00:00 UTC all year.
	for _, d := range []time.Time{utc(2026, 3, 9, 0, 0), utc(2026, 9, 9, 0, 0)} {
		run(t, ex, []probe{
			{"before", d.Add(-time.Minute), Closed, d},
			{"morning", d, Open, d.Add(2*time.Hour + 30*time.Minute)},
			{"lunch", d.Add(2*time.Hour + 30*time.Minute), Closed, d.Add(3*time.Hour + 30*time.Minute)},
			{"afternoon", d.Add(3*time.Hour + 30*time.Minute), Open, d.Add(6*time.Hour + 30*time.Minute)},
			{"after", d.Add(6*time.Hour + 30*time.Minute), Closed, time.Time{}},
		})
	}
	if ex.Known(utc(2028, 6, 1, 0, 0)) {
		t.Error("Tokyo 2028 is not covered")
	}
}

func TestFuturesTradeOvernightWithADailyBreak(t *testing.T) {
	ex := For("CME:NQ1!")
	run(t, ex, []probe{
		// Winter: Chicago is UTC-6. Sunday 2026-03-01 17:00 CST is 23:00Z.
		{"Sunday before open", utc(2026, 3, 1, 22, 59), Closed, utc(2026, 3, 1, 23, 0)},
		{"Sunday open", utc(2026, 3, 1, 23, 0), Open, utc(2026, 3, 2, 22, 0)},
		{"Monday after midnight", utc(2026, 3, 2, 3, 0), Open, utc(2026, 3, 2, 22, 0)},
		{"Monday daily break 16:00 CST", utc(2026, 3, 2, 22, 0), Closed, utc(2026, 3, 2, 23, 0)},
		{"Monday reopens", utc(2026, 3, 2, 23, 0), Open, utc(2026, 3, 3, 22, 0)},
		// The clocks go forward on Sunday 2026-03-08: its 17:00 is CDT, 22:00Z.
		{"Friday close in CST", utc(2026, 3, 6, 22, 0), Closed, utc(2026, 3, 8, 22, 0)},
		{"Saturday", utc(2026, 3, 7, 12, 0), Closed, utc(2026, 3, 8, 22, 0)},
		{"Sunday 21:59Z is still shut", utc(2026, 3, 8, 21, 59), Closed, utc(2026, 3, 8, 22, 0)},
		{"Sunday 22:00Z opens", utc(2026, 3, 8, 22, 0), Open, utc(2026, 3, 9, 21, 0)},
		{"Monday break in CDT", utc(2026, 3, 9, 21, 0), Closed, utc(2026, 3, 9, 22, 0)},
	})
	if !ex.Known(utc(2026, 3, 2, 18, 0)) || ex.Known(utc(2026, 12, 25, 18, 0)) {
		t.Error("CME: an ordinary March day is known, Christmas Day is not")
	}
	for _, id := range []string{"CME_MINI:NQ1!", "COMEX:GC1!", "YAHOO:NQ=F"} {
		if For(id).ID() != "CME" {
			t.Errorf("%s is not CME's", id)
		}
	}
}

func TestForexRunsSundayToFridayEveningNewYork(t *testing.T) {
	ex := For("FX:EURUSD")
	run(t, ex, []probe{
		{"Friday close in EST", utc(2026, 3, 6, 21, 59), Open, utc(2026, 3, 6, 22, 0)},
		{"Friday 17:00 EST", utc(2026, 3, 6, 22, 0), Closed, utc(2026, 3, 8, 21, 0)},
		{"Sunday before the change", utc(2026, 3, 8, 20, 59), Closed, utc(2026, 3, 8, 21, 0)},
		{"Sunday 17:00 EDT is 21:00Z", utc(2026, 3, 8, 21, 0), Open, utc(2026, 3, 13, 21, 0)},
		{"Friday 17:00 EDT is 21:00Z", utc(2026, 3, 13, 21, 0), Closed, utc(2026, 3, 15, 21, 0)},
		// The clocks go back on Sunday 2026-11-01: its 17:00 is EST, 22:00Z.
		{"fall Sunday 21:00Z still shut", utc(2026, 11, 1, 21, 0), Closed, utc(2026, 11, 1, 22, 0)},
		{"fall Sunday 22:00Z open", utc(2026, 11, 1, 22, 0), Open, utc(2026, 11, 6, 22, 0)},
		{"Wednesday midnight", utc(2026, 11, 4, 5, 0), Open, utc(2026, 11, 6, 22, 0)},
	})
	if !ex.Known(utc(2030, 1, 1, 0, 0)) {
		t.Error("forex needs no table")
	}
	if For("OANDA:EUR_USD").ID() != "FX" {
		t.Error("OANDA ids are forex")
	}
}

func TestCryptoIsAlwaysOpen(t *testing.T) {
	for _, id := range []string{"BINANCE:BTCUSDT", "BINANCE:BTCUSDT.P", "COINBASE:BTC-USD"} {
		ex := For(id)
		for _, at := range []time.Time{utc(2026, 12, 25, 12, 0), utc(2026, 12, 12, 3, 0), utc(2027, 3, 14, 7, 0), utc(2040, 1, 1, 0, 0)} {
			st := ex.StatusAt(at)
			if st.State != Open || !st.Next.IsZero() || !st.Known || !st.NextKnown {
				t.Errorf("%s at %v: %+v", id, at, st)
			}
		}
		if !ex.Known(utc(2040, 1, 1, 0, 0)) || ex.ExtendedHours() || !ex.HasHours() {
			t.Errorf("%s: known, no extended hours, has hours", id)
		}
	}
}

func TestForReadsOurIds(t *testing.T) {
	cases := map[string]string{
		"US:AAPL": "US", "NASDAQ:AAPL": "US", "NYSE:IBM": "US",
		"YAHOO:RELIANCE.NS": "NSE", "NSE:RELIANCE": "NSE", "YAHOO:RELIANCE.BO": "BSE", "BSE:RELIANCE": "BSE",
		"CME:NQ1!": "CME", "CME_MINI:NQ1!": "CME", "YAHOO:GC=F": "CME",
		"FX:EURUSD": "FX", "BINANCE:BTCUSDT": "CRYPTO", "YAHOO:VOD.L": "LSE", "YAHOO:SAP.DE": "XETRA", "YAHOO:7203.T": "TSE",
		"binance:btcusdt": "CRYPTO",
		// no hours, and it says nothing
		"SPREAD:US:AAPL - US:MSFT": "", "SPREAD:BINANCE:BTCUSDT / BINANCE:ETHUSDT": "", "": "", "AAPL": "", "US:": "",
		"YAHOO:^GSPC": "", "CSV:MYFILE": "", "NOSUCH:X": "",
	}
	for id, want := range cases {
		ex := For(id)
		if ex.ID() != want {
			t.Errorf("For(%q) = %q, want %q", id, ex.ID(), want)
		}
		if want == "" {
			if st := ex.StatusAt(utc(2026, 12, 9, 15, 0)); st.State != Unknown || !st.Next.IsZero() || st.Known || st.NextKnown || ex.HasHours() || ex.ExtendedHours() || ex.TZ() != "" {
				t.Errorf("%q should say nothing: %+v", id, st)
			}
		}
	}
	if For("US:AAPL").TZ() != "America/New_York" || For("YAHOO:X.NS").TZ() != "Asia/Kolkata" || For("CME:NQ1!").TZ() != "America/Chicago" {
		t.Error("time zone names")
	}
}

func TestAYearPastTheTableHasNoHolidays(t *testing.T) {
	ex := For("US:AAPL")
	// Christmas 2029 is a Tuesday and Independence Day 2029 a Wednesday: the table ends in 2028, so they read as
	// ordinary days, and Known says the answer isn't confirmed.
	for _, at := range []time.Time{utc(2029, 12, 25, 15, 0), utc(2029, 7, 4, 15, 0)} {
		if st := ex.StatusAt(at); st.State != Unknown {
			t.Errorf("%v: %q, want Unknown", at, st.State)
		}
		if st := ex.RegularStatusAt(at); st.State != Open {
			t.Errorf("%v: regular hours say %q, want Open", at, st.State)
		}
		if ex.Known(at) {
			t.Errorf("%v must not be known", at)
		}
	}
	for _, at := range []time.Time{utc(2025, 1, 2, 0, 0), utc(2026, 6, 1, 0, 0), utc(2027, 12, 31, 12, 0)} {
		if !ex.Known(at) {
			t.Errorf("%v is in the table", at)
		}
	}
	// The year is the exchange's local one: 2028-01-01 00:30 in Tokyo is still 2027-12-31 in New York.
	if !ex.Known(time.Date(2028, 1, 1, 3, 0, 0, 0, time.UTC)) {
		t.Error("2027-12-31 22:00 in New York is 2027")
	}
}

func TestTablesAreWellFormed(t *testing.T) {
	for _, s := range []*spec{us, nse, bse, cme, lse, xetra, tokyo, forex} {
		for k := range s.holidays {
			d, err := time.ParseInLocation(time.DateOnly, k, s.loc)
			if err != nil {
				t.Errorf("%s: %s: %v", s.id, k, err)
				continue
			}
			if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
				t.Errorf("%s: holiday %s is on a weekend: leave those out", s.id, k)
			}
			if _, both := s.special[k]; both && s.id != "NSE" {
				t.Errorf("%s: %s is both a holiday and a special day", s.id, k)
			}
		}
		for k := range s.special {
			if _, err := time.Parse(time.DateOnly, k); err != nil {
				t.Errorf("%s: special %s: %v", s.id, k, err)
			}
			if s.names[k] == "" {
				t.Errorf("%s: special day %s has no name", s.id, k)
			}
		}
		if len(s.cal.Years) > 0 && (s.cal.Source == "" || s.cal.Read == "") {
			t.Errorf("%s: a table without its source and the day it was read", s.id)
		}
	}
}

// TestTablesReachNextYear is a reminder for the maintainer, not a gate: a test that failed when the last
// year of a table is the current year would break CI by the calendar.
func TestTablesReachNextYear(t *testing.T) {
	year := time.Now().Year()
	for _, id := range []string{"US:A", "NSE:A", "LSE:A", "XETR:A"} {
		ex := For(id)
		if ex.LastYear() <= year {
			t.Logf("reminder: %s's holiday table ends in %d; add %d from the exchange's list (docs/data-sources.md)", ex.ID(), ex.LastYear(), ex.LastYear()+1)
		}
	}
}
