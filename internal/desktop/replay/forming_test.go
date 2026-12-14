package replay

import (
	"slices"
	"testing"

	"tradecraft/internal/series"
)

func TestFormingAggregatesTheLowerBars(t *testing.T) {
	lower := hourly(48, day)
	at := day + 86400 + 5*3600 // five hours into the second day
	got, ok := Forming(lower, "1h", day+86400, at)
	if !ok {
		t.Fatal("no forming bar")
	}
	first, last := lower[24], lower[28]
	want := series.Candle{Time: day + 86400, Open: first.Open, High: last.High, Low: first.Low, Close: last.Close, Volume: 5}
	if got != want {
		t.Errorf("forming is %+v, want %+v", got, want)
	}
	if _, ok := Forming(lower, "1h", day+86400, day+86400+1800); ok {
		t.Error("a forming bar before its first lower bar has ended")
	}
}

func TestFormingWithAGapInTheLowerBars(t *testing.T) {
	lower := hourly(24, day)
	lower = slices.Delete(lower, 1, 3) // the second and third hours are missing
	got, ok := Forming(lower, "1h", day, day+4*3600)
	if !ok {
		t.Fatal("no forming bar")
	}
	if got.Open != lower[0].Open || got.Close != lower[1].Close || got.Volume != 2 {
		t.Errorf("forming over a gap is %+v", got)
	}
}
