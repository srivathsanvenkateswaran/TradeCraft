package hub

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// count is how many of the granted symbols start with prefix.
func count(granted []string, prefix string) int {
	n := 0
	for _, s := range granted {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

// Alpaca's 30 slots with 40 alerts' symbols, a chart and 10 watchlist rows: the alerts take half, the
// chart one, the rows theirs, and the four that are left go to alerts. The other 21 alerts are polled.
func TestAlertsTakeAtMostHalfTheSlots(t *testing.T) {
	changes := 0
	s := NewSlots(func(string) { changes++ })
	s.Set("alpaca", 30)
	for i := range 40 {
		s.Ask("alpaca", fmt.Sprintf("ALERT%02d", i), WantAlert)
	}
	if got := s.Granted("alpaca"); len(got) != 30 || count(got, "ALERT") != 30 {
		t.Fatalf("with alerts alone %d slots are taken, %d by alerts; want all 30", len(got), count(got, "ALERT"))
	}
	s.Ask("alpaca", "CHART", WantChart)
	for i := range 10 {
		s.Ask("alpaca", fmt.Sprintf("ROW%02d", i), WantRow)
	}
	got := s.Granted("alpaca")
	if len(got) != 30 || count(got, "ALERT") != 19 || count(got, "CHART") != 1 || count(got, "ROW") != 10 {
		t.Fatalf("%d slots: %d alerts, %d charts, %d rows; want 19, 1 and 10", len(got), count(got, "ALERT"), count(got, "CHART"), count(got, "ROW"))
	}
	// The alerts that asked first hold the half that is theirs, then the chart, then the rows.
	if !slices.Equal(got[:16], []string{"ALERT00", "ALERT01", "ALERT02", "ALERT03", "ALERT04", "ALERT05", "ALERT06", "ALERT07",
		"ALERT08", "ALERT09", "ALERT10", "ALERT11", "ALERT12", "ALERT13", "ALERT14", "CHART"}) {
		t.Errorf("the first sixteen are %v", got[:16])
	}
	if !s.Has("alpaca", "ALERT18") || s.Has("alpaca", "ALERT19") {
		t.Error("the alerts past the half don't hold the slots that were left in the order they asked")
	}
	// With more charts and rows than the other half, the alerts keep their half.
	for i := range 40 {
		s.Ask("alpaca", fmt.Sprintf("MORE%02d", i), WantChart)
	}
	got = s.Granted("alpaca")
	if count(got, "ALERT") != 15 || count(got, "CHART")+count(got, "MORE") != 15 || count(got, "ROW") != 0 {
		t.Errorf("with 41 charts: %d alerts, %d charts, %d rows; want 15, 15 and 0", count(got, "ALERT"), count(got, "CHART")+count(got, "MORE"), count(got, "ROW"))
	}
	if changes == 0 {
		t.Error("nobody was told that the holders changed")
	}
	// A provider without a limit streams every symbol.
	s.Ask("oanda", "EURUSD", WantRow)
	s.Ask("oanda", "EURUSD", WantChart)
	s.Ask("oanda", "GBPUSD", WantAlert)
	if got := s.Granted("oanda"); len(got) != 2 {
		t.Errorf("a provider without a limit grants %v", got)
	}
}

func TestASlotFreedGoesToTheNext(t *testing.T) {
	s := NewSlots(nil)
	s.Set("finnhub", 2)
	a := s.Ask("finnhub", "A", WantChart)
	a2 := s.Ask("finnhub", "A", WantRow)
	s.Ask("finnhub", "B", WantChart)
	s.Ask("finnhub", "C", WantChart)
	s.Ask("finnhub", "D", WantRow)
	if got := s.Granted("finnhub"); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatalf("granted %v", got)
	}
	a()
	a()
	// A is still a watchlist row, which comes after the charts.
	if got := s.Granted("finnhub"); !slices.Equal(got, []string{"B", "C"}) {
		t.Errorf("after the chart of A closed: %v", got)
	}
	a2()
	s.Ask("finnhub", "E", WantAlert)
	if got := s.Granted("finnhub"); !slices.Equal(got, []string{"E", "B"}) {
		t.Errorf("with an alert: %v, want the alert in its half and the first chart", got)
	}
	s.Set("finnhub", 4)
	if got := s.Granted("finnhub"); !slices.Equal(got, []string{"E", "B", "C", "D"}) {
		t.Errorf("with four slots: %v", got)
	}
}
