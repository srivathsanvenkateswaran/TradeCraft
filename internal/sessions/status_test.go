package sessions

import (
	"math/rand"
	"testing"
	"time"
)

func TestUnknownIsNotAGuess(t *testing.T) {
	// A day whose year no table covers answers Unknown, never Open; the regular hours are asked for by name.
	cases := []struct {
		id      string
		at      time.Time
		regular State
	}{
		{"YAHOO:SAP.DE", utc(2028, 12, 27, 10, 0), Open},     // Xetra has no 2028
		{"YAHOO:7203.T", utc(2028, 12, 29, 1, 0), Open},      // Tokyo has no 2028
		{"YAHOO:RELIANCE.BO", utc(2025, 12, 25, 5, 0), Open}, // BSE's 2025 was not read
		{"CME:NQ1!", utc(2026, 12, 25, 15, 0), Open},         // CME's holidays are not in the package
		{"YAHOO:SAP.DE", utc(2027, 12, 30, 10, 0), Open},     // Xetra's 2027-12-30 hours "may differ"
		{"US:AAPL", utc(2029, 7, 4, 15, 0), Open},
	}
	for _, c := range cases {
		ex := For(c.id)
		st := ex.StatusAt(c.at)
		if st.State != Unknown || st.Known {
			t.Errorf("%s at %v: %+v, want Unknown and not Known", c.id, c.at, st)
		}
		if r := ex.RegularStatusAt(c.at); r.State != c.regular {
			t.Errorf("%s at %v: regular hours say %q, want %q", c.id, c.at, r.State, c.regular)
		}
	}
	// A covered day is not Unknown.
	if st := For("US:AAPL").StatusAt(utc(2026, 12, 9, 15, 0)); st.State != Open || !st.Known {
		t.Errorf("a covered day: %+v", st)
	}
}

func TestNextKnownAcrossAYearsEdge(t *testing.T) {
	ex := For("YAHOO:VOD.L")
	// 2027-12-31 is a half day: after 12:30 the next open is Tuesday 2028-01-04 (the 3rd is a substitute holiday),
	// and 2028 is covered.
	st := ex.StatusAt(utc(2027, 12, 31, 13, 0))
	if st.State != Closed || !st.Known || !st.Next.Equal(utc(2028, 1, 4, 8, 0)) || !st.NextKnown {
		t.Errorf("2027-12-31 13:00: %+v", st)
	}
	// 2028-12-29 is the last half day of the last year covered: at midnight, in 2029, the answer stops being known.
	st = ex.StatusAt(utc(2028, 12, 29, 13, 0))
	if !st.Known || !st.Next.Equal(utc(2029, 1, 1, 0, 0)) || st.NextKnown {
		t.Errorf("2028-12-29 13:00: %+v", st)
	}
	// An Unknown day running into a known one: Next is where the answer becomes known, and says so.
	us := For("US:AAPL")
	st = us.StatusAt(utc(2029, 1, 2, 15, 0))
	if st.State != Unknown || st.Known || st.NextKnown {
		t.Errorf("2029: %+v", st)
	}
	xs := For("YAHOO:SAP.DE")
	st = xs.StatusAt(utc(2027, 12, 30, 10, 0)) // unknown, then 12-31 is known (a holiday) at midnight Berlin
	if st.State != Unknown || st.Next.IsZero() {
		t.Errorf("Xetra 2027-12-30: %+v", st)
	}
	if !st.Next.After(utc(2027, 12, 30, 10, 0)) || st.Next.After(utc(2027, 12, 30, 16, 30)) {
		t.Errorf("Xetra 2027-12-30: next %v is where the day's hours change", st.Next)
	}
}

func TestForexShutUntil1700OnChristmasAndNewYear(t *testing.T) {
	ex := For("FX:EURUSD")
	// OANDA: close at 16:59 on 24 December, open late at 17:05 on 25 December (a Thursday in 2025, New York time).
	st := ex.StatusAt(utc(2025, 12, 25, 15, 0)) // 10:00 EST
	if st.State != Unknown || st.Known {
		t.Errorf("Christmas Day is not confirmed: %+v", st)
	}
	if !st.Next.Equal(utc(2025, 12, 25, 22, 0)) {
		t.Errorf("shut until 17:00 New York (22:00Z): next %v", st.Next)
	}
	// The regular week would call that morning open.
	if r := ex.RegularStatusAt(utc(2025, 12, 25, 15, 0)); r.State != Open {
		t.Errorf("regular: %+v", r)
	}
	// What the table says on the two unconfirmed days, by hour.
	for _, c := range []struct {
		name string
		at   time.Time
		want State
	}{
		{"Christmas Day 2025 morning", utc(2025, 12, 25, 15, 0), Closed},
		{"Christmas Day 2025 17:00 EST", utc(2025, 12, 25, 22, 0), Open},
		{"New Year's Day 2026 morning", utc(2026, 1, 1, 15, 0), Closed},
		{"New Year's Day 2026 evening", utc(2026, 1, 1, 22, 0), Open},
		{"Christmas Day 2026 (a Friday): no hours at all", utc(2026, 12, 25, 15, 0), Closed},
		{"Christmas Day 2026 evening", utc(2026, 12, 25, 23, 0), Closed},
		{"New Year's Day 2027 (a Friday)", utc(2027, 1, 1, 15, 0), Closed},
	} {
		if got := ex.s.at(c.at, false); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	run(t, ex, []probe{
		{"Christmas Eve 16:59 EST", utc(2025, 12, 24, 21, 59), Open, utc(2025, 12, 24, 22, 0)},
		// at 17:00 it closes, and from midnight the day is not confirmed
		{"Christmas Eve 17:00 EST", utc(2025, 12, 24, 22, 0), Closed, utc(2025, 12, 25, 5, 0)},
		{"Sunday 2026-12-27 evening", utc(2026, 12, 27, 22, 0), Open, utc(2026, 12, 31, 22, 0)},
	})
	for _, d := range []time.Time{utc(2025, 12, 25, 15, 0), utc(2026, 1, 1, 15, 0), utc(2026, 12, 25, 15, 0), utc(2027, 1, 1, 15, 0)} {
		if st := ex.StatusAt(d); st.Known || st.State != Unknown {
			t.Errorf("%v: %+v", d, st)
		}
	}
	for _, d := range []time.Time{utc(2025, 12, 24, 15, 0), utc(2025, 12, 26, 15, 0), utc(2026, 6, 10, 15, 0), utc(2025, 12, 31, 15, 0)} {
		if st := ex.StatusAt(d); !st.Known || st.State != Open {
			t.Errorf("%v: %+v", d, st)
		}
	}
}

func TestCMEIsUnknownOnItsLikelyHolidays(t *testing.T) {
	ex := For("CME:NQ1!")
	for _, d := range []time.Time{
		utc(2026, 11, 26, 18, 0), utc(2026, 11, 27, 18, 0), utc(2026, 11, 25, 18, 0), // Thanksgiving and its neighbours
		utc(2026, 12, 24, 18, 0), utc(2026, 12, 25, 18, 0), utc(2026, 12, 31, 18, 0), utc(2027, 1, 1, 18, 0), utc(2027, 1, 2, 18, 0),
		utc(2026, 4, 3, 15, 0), utc(2026, 4, 2, 15, 0), // Good Friday and the day before
		utc(2026, 7, 3, 15, 0), utc(2026, 9, 7, 15, 0), utc(2026, 5, 25, 15, 0), utc(2026, 2, 16, 15, 0),
		utc(2029, 6, 12, 15, 0), // a year of no table at all
	} {
		if st := ex.StatusAt(d); st.State != Unknown || st.Known {
			t.Errorf("%v: %+v, want Unknown", d, st)
		}
	}
	for _, d := range []time.Time{utc(2026, 12, 15, 15, 0), utc(2026, 3, 10, 15, 0), utc(2027, 6, 8, 15, 0), utc(2026, 8, 12, 15, 0)} {
		if st := ex.StatusAt(d); !st.Known || st.State != Open {
			t.Errorf("%v: %+v, want Open and Known", d, st)
		}
	}
}

func TestRegularStatusIgnoresTheTable(t *testing.T) {
	ex := For("US:AAPL")
	at := utc(2026, 12, 25, 15, 0)
	if st := ex.StatusAt(at); st.State != Holiday || !st.Known {
		t.Errorf("Christmas: %+v", st)
	}
	st := ex.RegularStatusAt(at)
	if st.State != Open || !st.Next.Equal(utc(2026, 12, 25, 21, 0)) {
		t.Errorf("the regular day's hours: %+v", st)
	}
}

func TestStatusIsCachedUntilItChanges(t *testing.T) {
	ex := For("US:AAPL")
	at := utc(2026, 12, 9, 15, 0)
	ex.StatusAt(at) // fill
	if n := testing.AllocsPerRun(200, func() { ex.StatusAt(at.Add(time.Minute)) }); n != 0 {
		t.Errorf("a repeated ask allocates %v times", n)
	}
	// Answers from the cache equal fresh ones, in any order of asking, across every edge of a week.
	rng := rand.New(rand.NewSource(7))
	for _, id := range []string{"US:AAPL", "NSE:A", "CME:NQ1!", "FX:EURUSD", "YAHOO:VOD.L", "YAHOO:7203.T", "BINANCE:BTCUSDT"} {
		ex := For(id)
		for i := 0; i < 3000; i++ {
			at := utc(2026, 12, 7, 0, 0).Add(time.Duration(rng.Int63n(int64(10*24*time.Hour))) / time.Minute * time.Minute)
			if got, want := ex.StatusAt(at), ex.s.compute(at, false); got != want {
				t.Fatalf("%s at %v: cached %+v, fresh %+v", id, at, got, want)
			}
		}
	}
}
