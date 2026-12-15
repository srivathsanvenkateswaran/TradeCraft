package sessions

import (
	"testing"
	"time"
	"tradecraft/internal/series"
)

func TestNSEBudgetDaysAreLiveWeekendSessions(t *testing.T) {
	ex := For("NSE:RELIANCE")
	run(t, ex, []probe{
		// Saturday 2025-02-01 and Sunday 2026-02-01: pre-open 09:00, normal market 09:15 to 15:30 IST.
		{"2025-02-01 pre-open", utc(2025, 2, 1, 3, 30), PreMarket, utc(2025, 2, 1, 3, 45)},
		{"2025-02-01 open", utc(2025, 2, 1, 3, 45), Open, utc(2025, 2, 1, 10, 0)},
		{"2025-02-01 closed after", utc(2025, 2, 1, 10, 0), Closed, utc(2025, 2, 3, 3, 30)},
		{"2026-02-01 pre-open", utc(2026, 2, 1, 3, 30), PreMarket, utc(2026, 2, 1, 3, 45)},
		{"2026-02-01 open", utc(2026, 2, 1, 5, 0), Open, utc(2026, 2, 1, 10, 0)},
		{"the Saturday before is shut", utc(2025, 1, 25, 5, 0), Closed, utc(2025, 1, 27, 3, 30)},
		// The 2025 Muhurat pre-open is 13:30 to 13:45 IST.
		{"Muhurat 2025 pre-open", utc(2025, 10, 21, 8, 0), PreMarket, utc(2025, 10, 21, 8, 15)},
	})
}

func TestUSTo2028(t *testing.T) {
	ex := For("US:AAPL")
	run(t, ex, []probe{
		{"MLK 2028", utc(2028, 1, 17, 15, 0), Holiday, utc(2028, 1, 18, 9, 0)},
		{"no New Year's holiday in 2028 (a Saturday)", utc(2028, 1, 3, 15, 0), Open, utc(2028, 1, 3, 21, 0)},
		{"Good Friday 2028", utc(2028, 4, 14, 15, 0), Holiday, utc(2028, 4, 17, 8, 0)},
		{"Independence Day 2028", utc(2028, 7, 4, 15, 0), Holiday, utc(2028, 7, 5, 8, 0)},
		{"2028-07-03 closes at 13:00 EDT", utc(2028, 7, 3, 17, 0), PostMarket, utc(2028, 7, 3, 21, 0)},
		{"2028-11-24 closes at 13:00 EST", utc(2028, 11, 24, 18, 0), PostMarket, utc(2028, 11, 24, 22, 0)},
		{"Thanksgiving 2028", utc(2028, 11, 23, 15, 0), Holiday, utc(2028, 11, 24, 9, 0)},
		{"Christmas 2028", utc(2028, 12, 25, 15, 0), Holiday, utc(2028, 12, 26, 9, 0)},
	})
	if !ex.Known(utc(2028, 6, 1, 0, 0)) || ex.LastYear() != 2028 {
		t.Errorf("2028 is covered: %d", ex.LastYear())
	}
}

func TestLondonEveryYearOfThePlan(t *testing.T) {
	ex := For("YAHOO:VOD.L")
	run(t, ex, []probe{
		{"2025 New Year", utc(2025, 1, 1, 10, 0), Holiday, utc(2025, 1, 2, 8, 0)},
		{"2025 Good Friday", utc(2025, 4, 18, 10, 0), Holiday, utc(2025, 4, 22, 7, 0)},
		{"2025 Easter Monday", utc(2025, 4, 21, 10, 0), Holiday, utc(2025, 4, 22, 7, 0)},
		{"2025 Early May", utc(2025, 5, 5, 10, 0), Holiday, utc(2025, 5, 6, 7, 0)},
		{"2025 Summer", utc(2025, 8, 25, 10, 0), Holiday, utc(2025, 8, 26, 7, 0)},
		{"2025 Christmas Eve half day", utc(2025, 12, 24, 12, 30), Closed, utc(2025, 12, 29, 8, 0)},
		{"2025 Boxing Day", utc(2025, 12, 26, 10, 0), Holiday, utc(2025, 12, 29, 8, 0)},
		{"2025 New Year's Eve half day", utc(2025, 12, 31, 12, 29), Open, utc(2025, 12, 31, 12, 30)},
		{"2026 New Year", utc(2026, 1, 1, 10, 0), Holiday, utc(2026, 1, 2, 8, 0)},
		{"2026 Good Friday", utc(2026, 4, 3, 10, 0), Holiday, utc(2026, 4, 7, 7, 0)},
		{"2026 Easter Monday", utc(2026, 4, 6, 10, 0), Holiday, utc(2026, 4, 7, 7, 0)},
		{"2026 Early May", utc(2026, 5, 4, 10, 0), Holiday, utc(2026, 5, 5, 7, 0)},
		{"2026 Spring", utc(2026, 5, 25, 10, 0), Holiday, utc(2026, 5, 26, 7, 0)},
		{"2026 Summer", utc(2026, 8, 31, 10, 0), Holiday, utc(2026, 9, 1, 7, 0)},
		{"2028 New Year substitute", utc(2028, 1, 3, 10, 0), Holiday, utc(2028, 1, 4, 8, 0)},
		{"2028 Good Friday", utc(2028, 4, 14, 10, 0), Holiday, utc(2028, 4, 18, 7, 0)},
		{"2028 Easter Monday", utc(2028, 4, 17, 10, 0), Holiday, utc(2028, 4, 18, 7, 0)},
		{"2028 Summer", utc(2028, 8, 28, 10, 0), Holiday, utc(2028, 8, 29, 7, 0)},
		{"2028 Christmas half day", utc(2028, 12, 22, 12, 30), Closed, utc(2028, 12, 27, 8, 0)},
		{"2028 Boxing Day", utc(2028, 12, 26, 10, 0), Holiday, utc(2028, 12, 27, 8, 0)},
		{"2028 New Year's Eve half day", utc(2028, 12, 29, 12, 30), Closed, utc(2029, 1, 1, 0, 0)},
	})
	for _, y := range []int{2025, 2026, 2027, 2028} {
		if !ex.Known(utc(y, 6, 1, 0, 0)) {
			t.Errorf("%d is covered", y)
		}
	}
}

func TestXetraEveryYearAndTheShortLastDay(t *testing.T) {
	ex := For("YAHOO:SAP.DE")
	run(t, ex, []probe{
		{"2025 Good Friday", utc(2025, 4, 18, 10, 0), Holiday, utc(2025, 4, 22, 7, 0)},
		{"2025 Labour Day", utc(2025, 5, 1, 10, 0), Holiday, utc(2025, 5, 2, 7, 0)},
		{"2025 Christmas Eve", utc(2025, 12, 24, 10, 0), Holiday, utc(2025, 12, 29, 8, 0)},
		// 2025-12-30: 09:00 to 14:00 CET, the closing auction at 14:00.
		{"2025-12-30 open", utc(2025, 12, 30, 8, 0), Open, utc(2025, 12, 30, 13, 0)},
		{"2025-12-30 after 14:00", utc(2025, 12, 30, 13, 0), Closed, utc(2026, 1, 2, 8, 0)},
		{"2026 Good Friday", utc(2026, 4, 3, 10, 0), Holiday, utc(2026, 4, 7, 7, 0)},
		{"2026 Labour Day", utc(2026, 5, 1, 10, 0), Holiday, utc(2026, 5, 4, 7, 0)},
		{"2026-12-30 open", utc(2026, 12, 30, 8, 0), Open, utc(2026, 12, 30, 13, 0)},
		{"2026-12-30 after 14:00", utc(2026, 12, 30, 13, 0), Closed, utc(2027, 1, 4, 8, 0)},
		{"2026-12-24", utc(2026, 12, 24, 10, 0), Holiday, utc(2026, 12, 28, 8, 0)},
		{"2026-12-31", utc(2026, 12, 31, 10, 0), Holiday, utc(2027, 1, 4, 8, 0)},
	})
	// The page says of 2027-12-30 that its hours may differ and a circular will follow: not yet confirmed.
	if ex.Known(utc(2027, 12, 30, 12, 0)) {
		t.Error("2027-12-30 is not confirmed")
	}
	if !ex.Known(utc(2027, 12, 29, 12, 0)) || !ex.Known(utc(2025, 6, 1, 0, 0)) || !ex.Known(utc(2026, 6, 1, 0, 0)) {
		t.Error("the other days of 2025 to 2027 are covered")
	}
}

func TestTokyoHolidaysFromJPXsRule(t *testing.T) {
	ex := For("YAHOO:7203.T")
	// Closed: weekends, national holidays, 1 to 3 January and 31 December.
	for _, d := range []time.Time{
		utc(2025, 1, 2, 3, 0), utc(2025, 1, 3, 3, 0), utc(2025, 1, 13, 3, 0), utc(2025, 2, 24, 3, 0), utc(2025, 5, 6, 3, 0),
		utc(2025, 11, 24, 3, 0), utc(2025, 12, 31, 3, 0), utc(2026, 1, 2, 3, 0), utc(2026, 5, 6, 3, 0), utc(2026, 9, 22, 3, 0),
		utc(2026, 12, 31, 3, 0), utc(2027, 3, 22, 3, 0), utc(2027, 5, 3, 3, 0), utc(2027, 12, 31, 3, 0),
	} {
		if st := ex.StatusAt(d); st.State != Holiday {
			t.Errorf("%s is %q, want Holiday", d.Format(time.DateOnly), st.State)
		}
	}
	// Open: the Saturday-holiday's neighbours and ordinary days.
	for _, d := range []time.Time{utc(2025, 1, 6, 1, 0), utc(2026, 1, 5, 1, 0), utc(2027, 4, 26, 1, 0), utc(2026, 5, 7, 1, 0)} {
		if st := ex.StatusAt(d); st.State != Open {
			t.Errorf("%s is %q, want Open", d.Format(time.DateOnly), st.State)
		}
	}
	for _, y := range []int{2025, 2026, 2027} {
		if !ex.Known(utc(y, 6, 1, 0, 0)) {
			t.Errorf("Tokyo %d is covered", y)
		}
	}
}

func TestASX(t *testing.T) {
	for _, id := range []string{"YAHOO:BHP.AX", "ASX:BHP"} {
		if For(id).ID() != "ASX" {
			t.Fatalf("%s is not ASX", id)
		}
	}
	ex := For("ASX:BHP")
	// Sydney is UTC+11 in summer (AEDT) and UTC+10 in winter (AEST): 10:00 is 23:00Z the evening before, or 00:00Z.
	run(t, ex, []probe{
		{"summer open", utc(2026, 2, 2, 23, 0), Open, utc(2026, 2, 3, 5, 0)},
		{"summer before open", utc(2026, 2, 2, 22, 59), Closed, utc(2026, 2, 2, 23, 0)},
		{"winter open", utc(2026, 7, 6, 0, 0), Open, utc(2026, 7, 6, 6, 0)},
		{"winter close 16:00", utc(2026, 7, 6, 6, 0), Closed, utc(2026, 7, 7, 0, 0)},
		{"Australia Day 2026", utc(2026, 1, 25, 23, 30), Holiday, utc(2026, 1, 26, 23, 0)},
		{"Good Friday 2027", utc(2027, 3, 26, 1, 0), Holiday, utc(2027, 3, 29, 23, 0)},
		{"ANZAC Day 2027 is a trading day", utc(2027, 4, 26, 1, 0), Open, utc(2027, 4, 26, 6, 0)},
		{"Christmas substitute 2027", utc(2027, 12, 27, 1, 0), Holiday, utc(2027, 12, 28, 23, 0)},
		// Early close, 2026-12-24 (a Thursday, AEDT): open 10:00 to 14:00.
		{"early close day, before 14:00", utc(2026, 12, 24, 2, 59), Open, utc(2026, 12, 24, 3, 0)},
		{"early close day, 14:00", utc(2026, 12, 24, 3, 0), Closed, utc(2026, 12, 28, 23, 0)},
		{"2027-12-31 early", utc(2027, 12, 31, 3, 0), Closed, utc(2027, 12, 31, 13, 0)},
	})
	if ex.ExtendedHours() {
		t.Error("ASX has no extended hours here")
	}
	if !ex.Known(utc(2026, 6, 1, 0, 0)) || !ex.Known(utc(2027, 6, 1, 0, 0)) {
		t.Error("ASX 2026 and 2027 are covered")
	}
	if ex.Known(utc(2025, 6, 1, 0, 0)) {
		t.Error("ASX 2025's early closes were not read: not covered")
	}
}

func TestBSE2026IsNSEsList(t *testing.T) {
	ex := For("YAHOO:500325.BO")
	run(t, ex, []probe{
		{"Republic Day", utc(2026, 1, 26, 4, 0), Holiday, utc(2026, 1, 27, 3, 30)},
		{"2026-01-15 election", utc(2026, 1, 15, 4, 0), Holiday, utc(2026, 1, 16, 3, 30)},
		{"Christmas", utc(2026, 12, 25, 4, 0), Holiday, utc(2026, 12, 28, 3, 30)},
		{"Budget Sunday", utc(2026, 2, 1, 5, 0), Open, utc(2026, 2, 1, 10, 0)},
		{"Muhurat Sunday", utc(2026, 11, 8, 8, 50), Open, utc(2026, 11, 8, 10, 0)},
	})
	if !ex.Known(utc(2026, 6, 1, 0, 0)) || ex.Known(utc(2025, 6, 1, 0, 0)) {
		t.Error("BSE: 2026 covered (as NSE's list, seen through a search index), 2025 not")
	}
}

func TestOnlyTheFuturesTheProgramServesAreCMEs(t *testing.T) {
	for _, id := range []string{"CME:NQ1!", "CME_MINI:ES1!", "CME_MINI:MNQ1!", "CME:MES1!", "YAHOO:NQ=F", "YAHOO:MES=F", "COMEX:GC1!", "COMEX:SI1!", "YAHOO:GC=F", "YAHOO:SI=F"} {
		if For(id).ID() != "CME" {
			t.Errorf("%s is CME's", id)
		}
	}
	// Grains, rates, energy, ICE and Eurex products and CME's crypto futures have other hours.
	for _, id := range []string{"CBOT:ZC1!", "YAHOO:ZC=F", "YAHOO:FDAX=F", "YAHOO:KC=F", "YAHOO:DX=F", "YAHOO:BTC=F", "CME:BTC1!", "NYMEX:CL1!", "YAHOO:CL=F", "CBOT:ZB1!", "CME:6E1!"} {
		if For(id).HasHours() {
			t.Errorf("%s has no hours here: %q", id, For(id).ID())
		}
	}
}

func TestCryptoExchangesAreThePrograms(t *testing.T) {
	for _, ex := range series.CryptoExchanges {
		if For(ex+":BTCUSDT").ID() != "CRYPTO" {
			t.Errorf("%s is crypto", ex)
		}
	}
	if For("OKX:BTCUSDT").HasHours() {
		t.Error("the program serves no OKX: it is not crypto here")
	}
	if tz := For("BINANCE:BTCUSDT").TZ(); tz != "UTC" {
		t.Errorf("crypto's day is UTC's, got %q", tz)
	}
}

func TestDerivSyntheticIndicesAreAlwaysOpen(t *testing.T) {
	for _, id := range []string{"DERIV:R_100", "DERIV:1HZ100V", "DERIV:BOOM1000", "DERIV:CRASH500", "DERIV:JD50", "DERIV:STPRNG", "DERIV:RDBULL"} {
		if st := For(id).StatusAt(utc(2026, 12, 25, 12, 0)); st.State != Open || !st.Known {
			t.Errorf("%s: %+v", id, st)
		}
	}
	// WLD currency baskets are not synthetic indices: they follow forex's week.
	if For("DERIV:WLDUSD").HasHours() {
		t.Error("WLD baskets have no hours here")
	}
}
