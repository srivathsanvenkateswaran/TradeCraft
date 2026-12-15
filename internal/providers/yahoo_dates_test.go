package providers

import (
	"fmt"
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
