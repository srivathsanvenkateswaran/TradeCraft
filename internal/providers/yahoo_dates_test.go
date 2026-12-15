package providers

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// yahooAnswer is a chart reply of closes at the given stamps; the zone is left out of meta when empty.
func yahooAnswer(zone string, offset int, stamps ...int64) []byte {
	meta := fmt.Sprintf(`"gmtoffset":%d`, offset)
	if zone != "" {
		meta += `,"exchangeTimezoneName":"` + zone + `"`
	}
	ts, px := "", ""
	for i, s := range stamps {
		if i > 0 {
			ts, px = ts+",", px+","
		}
		ts += fmt.Sprint(s)
		px += "100"
	}
	return []byte(`{"chart":{"result":[{"meta":{` + meta + `},"timestamp":[` + ts + `],"indicators":{"quote":[{"open":[` +
		px + `],"high":[` + px + `],"low":[` + px + `],"close":[` + px + `],"volume":[` + px + `]}]}}],"error":null}}`)
}

// Yahoo stamps a futures, forex or weekly or monthly bar at its local midnight, and sends the zone's offset of
// the day of the request in gmtoffset: in December, winter time for New York and London. Seen on 15 Dec 2026
// for NQ=F, AAPL (weekly and monthly), EURUSD=X, VOD.L, SAP.DE and BHP.AX over two years. A bar of the
// other half of the year is stamped an hour earlier in UTC, and with the offset of the day of the request it
// fell on the day before.
func TestYahooDailyDatesFollowTheirOwnOffset(t *testing.T) {
	day := func(s string) int64 {
		d, err := time.Parse("2006-01-02", s)
		if err != nil {
			t.Fatal(err)
		}
		return d.Unix()
	}
	cases := []struct {
		name, tf, zone string
		offset         int
		stamps         []int64
		want           []string
	}{
		{"NQ=F daily", "1D", "America/New_York", -18000,
			[]int64{1741579200, 1797224400}, []string{"2025-03-10", "2026-12-14"}}, // 00:00 EDT, 00:00 EST
		{"AAPL weekly", "1W", "America/New_York", -18000,
			[]int64{1741579200, 1796619600}, []string{"2025-03-10", "2026-12-07"}},
		{"AAPL monthly", "1M", "America/New_York", -18000,
			[]int64{1743480000, 1796101200}, []string{"2025-04-01", "2026-12-01"}},
		{"EURUSD=X daily", "1D", "Europe/London", 0,
			[]int64{1743375600, 1797206400}, []string{"2025-03-31", "2026-12-14"}}, // 00:00 BST, 00:00 GMT
		{"SAP.DE monthly", "1M", "Europe/Berlin", 3600,
			[]int64{1743458400, 1796079600}, []string{"2025-04-01", "2026-12-01"}},
		// The same market in July: today's offset is the winter one, the bar of January is summer time.
		{"BHP.AX weekly in July", "1W", "Australia/Sydney", 36000,
			[]int64{1736082000}, []string{"2025-01-06"}},
		// Stamped at the open, as New York's stocks are: the date was never in doubt.
		{"AAPL daily", "1D", "America/New_York", -18000,
			[]int64{1741613400, 1797258600}, []string{"2025-03-10", "2026-12-14"}},
		// The forming bar is stamped with the last trade, 09:59:53 in New York.
		{"AAPL weekly, live bar", "1W", "America/New_York", -18000,
			[]int64{1797224400, 1797346793}, []string{"2026-12-14", "2026-12-15"}},
		// A zone Go doesn't know, or none, is today's offset as before.
		{"unknown zone", "1D", "Mars/Olympus", -18000,
			[]int64{1797224400}, []string{"2026-12-14"}},
		{"no zone", "1D", "", -18000,
			[]int64{1797224400}, []string{"2026-12-14"}},
	}
	for _, c := range cases {
		bars, err := parseYahoo(yahooAnswer(c.zone, c.offset, c.stamps...), c.tf)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(bars) != len(c.want) {
			t.Fatalf("%s: %d bars, want %d", c.name, len(bars), len(c.want))
		}
		for i, b := range bars {
			if want := day(c.want[i]); b.Time != want {
				t.Errorf("%s: bar %d is %s, want %s", c.name, i, time.Unix(b.Time, 0).UTC().Format("2006-01-02"), c.want[i])
			}
		}
	}
}

// yahooRows is a chart reply for New York with the rows (stamp, open, high, low, close, volume) and the
// time of the last trade.
func yahooRows(traded int64, rows ...[6]float64) []byte {
	cols := make([]string, 6)
	for _, r := range rows {
		for i, v := range r {
			cols[i] += fmt.Sprintf("%v,", v)
		}
	}
	for i := range cols {
		cols[i] = "[" + strings.TrimSuffix(cols[i], ",") + "]"
	}
	return []byte(fmt.Sprintf(`{"chart":{"result":[{"meta":{"gmtoffset":-18000,"exchangeTimezoneName":"America/New_York","regularMarketTime":%d},`+
		`"timestamp":%s,"indicators":{"quote":[{"open":%s,"high":%s,"low":%s,"close":%s,"volume":%s}]}}],"error":null}}`,
		traded, cols[0], cols[1], cols[2], cols[3], cols[4], cols[5]))
}

// Yahoo answers a weekly or monthly chart with the period's bar up to the day before and a second bar of the
// last trade's day, stamped with the time of that trade (seen on 15 Dec 2026 for AAPL, NQ=F, EURUSD=X and
// RELIANCE.NS: the Monday bar 14 Dec has Monday's trades, the bar of 15 Dec 09:59 has Tuesday's). One bar to
// a period, at the period's stamp: the period bar's open, the highest high and the lowest low, the last
// trade's close, and the volumes added.
func TestYahooLiveBarJoinsItsPeriod(t *testing.T) {
	const (
		dec1  = 1796101200 // 00:00 New York
		dec7  = 1796619600
		dec14 = 1797224400
		nov1  = 1793505600
		jan1  = 1798779600
		dec15 = 1797346793 // Tuesday 09:59:53
		dec11 = 1796999400 // Friday 09:30
		sun13 = 1797203100 // Sunday 18:05
		jan4  = 1799074793 // Monday 09:59:53
	)
	type bar = [6]float64
	cases := []struct {
		name, tf string
		traded   int64
		rows     []bar
		want     []bar // stamp, open, high, low, close, volume
	}{
		{"week, Tuesday", "1W", dec15,
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec14, 340, 341, 331, 333, 46e6}, {dec15, 332, 333, 330, 331, 4e6}},
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec14, 340, 341, 330, 331, 50e6}}},
		{"month, Tuesday", "1M", dec15,
			[]bar{{nov1, 340, 360, 325, 354, 1000e6}, {dec1, 351, 355, 338, 339, 318e6}, {dec15, 332, 333, 330, 331, 4e6}},
			[]bar{{nov1, 340, 360, 325, 354, 1000e6}, {dec1, 351, 355, 330, 331, 322e6}}},
		// The week's first trades are the live bar's alone: it takes the Monday's stamp.
		{"week, only the live bar of its week", "1W", dec15,
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec15, 332, 333, 330, 331, 4e6}},
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec14, 332, 333, 330, 331, 4e6}}},
		{"month, only the live bar of its month", "1M", jan4,
			[]bar{{dec1, 351, 355, 338, 339, 318e6}, {jan4, 330, 334, 329, 331, 5e6}},
			[]bar{{dec1, 351, 355, 338, 339, 318e6}, {jan1, 330, 334, 329, 331, 5e6}}},
		// A futures week opens on Sunday evening and Yahoo stamps it Monday.
		{"week, futures on Sunday evening", "1W", sun13,
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {sun13, 340, 340, 339, 340, 1e3}},
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec14, 340, 340, 339, 340, 1e3}}},
		// The market is shut on the Monday: the last trade is Friday's, in the week before.
		{"week, a holiday Monday", "1W", dec11,
			[]bar{{dec7, 350, 355, 338, 339, 180e6}, {dec11, 341, 342, 338, 339, 41e6}},
			[]bar{{dec7, 350, 355, 338, 339, 221e6}}},
		// Daily bars are stamped at the open and are one to a day: nothing to join.
		{"day", "1D", dec15,
			[]bar{{1797258600, 340, 341, 331, 333, 46e6}, {1797345000, 332, 333, 330, 331, 4e6}},
			[]bar{{dec14, 340, 341, 331, 333, 46e6}, {1797310800, 332, 333, 330, 331, 4e6}}},
	}
	for _, c := range cases {
		got, err := parseYahoo(yahooRows(c.traded, c.rows...), c.tf)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %d bars %v, want %d", c.name, len(got), got, len(c.want))
			continue
		}
		for i, w := range c.want {
			g := got[i]
			if g.Open != w[1] || g.High != w[2] || g.Low != w[3] || g.Close != w[4] || g.Volume != w[5] ||
				time.Unix(g.Time, 0).UTC().Format("2006-01-02") != time.Unix(int64(w[0]), 0).In(newYork).Format("2006-01-02") {
				t.Errorf("%s: bar %d is %v, want %v", c.name, i, g, w)
			}
		}
	}
}
