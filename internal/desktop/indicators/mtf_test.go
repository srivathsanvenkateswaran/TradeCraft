package indicators

import (
	"math"
	"slices"
	"testing"

	"tradecraft/internal/series"
	"tradecraft/internal/ta"
)

func TestMapToChart(t *testing.T) {
	const h = 3600
	hb := []series.Candle{{Time: 0}, {Time: 4 * h}, {Time: 8 * h}}
	var cb []series.Candle
	for i := range 12 {
		cb = append(cb, series.Candle{Time: int64(i) * h})
	}
	ext := 2
	res := &ta.Result{
		Series:        map[string][]float64{"value": {10, 20, 30}, "short": {1, 2}},
		Markers:       []ta.Marker{{Time: 0, Shape: "circle"}},
		Colors:        []string{"#a", "#b", "#c"},
		BarColors:     []string{"", "#y", "#z"},
		Breaks:        []bool{true, true, false},
		ExtendBars:    &ext,
		VolumeProfile: &ta.VolumeProfileSettings{Rows: 24},
		Extra:         map[string]any{"state": []any{"a", "b", "c"}, "note": "kept"},
	}
	got := MapToChart(res, hb, "4h", cb, "1h")

	// Hours 0-2 see nothing, 3-6 the first 4h bar (it ends with hour 3), 7 the second, and from hour 8
	// on, inside the newest 4h bar, the newest.
	nan := math.NaN()
	if want := []float64{nan, nan, nan, 10, 10, 10, 10, 20, 30, 30, 30, 30}; !sameFloats(got.Series["value"], want) {
		t.Errorf("value %v, want %v", got.Series["value"], want)
	}
	if !slices.Equal(got.Series["short"], []float64{1, 2}) {
		t.Errorf("a series shorter than the bars is kept as it is: %v", got.Series["short"])
	}
	if got.Markers != nil {
		t.Errorf("markers kept: %v", got.Markers)
	}
	if want := []string{"", "", "", "#a", "#a", "#a", "#a", "#b", "#c", "#c", "#c", "#c"}; !slices.Equal(got.Colors, want) {
		t.Errorf("colours %v", got.Colors)
	}
	if want := []string{"", "", "", "", "", "", "", "#y", "#z", "#z", "#z", "#z"}; !slices.Equal(got.BarColors, want) {
		t.Errorf("bar colours %v", got.BarColors)
	}
	if want := []bool{false, false, false, true, true, true, true, true, false, false, false, false}; !slices.Equal(got.Breaks, want) {
		t.Errorf("breaks %v", got.Breaks)
	}
	if got.ExtendBars != res.ExtendBars || got.VolumeProfile != res.VolumeProfile {
		t.Errorf("the settings that aren't per bar weren't kept")
	}
	if st, _ := got.Extra["state"].([]any); len(st) != 12 || st[2] != nil || st[3] != "a" || st[11] != "c" {
		t.Errorf("extra array %v", got.Extra["state"])
	}
	if got.Extra["note"] != "kept" {
		t.Errorf("extra value %v", got.Extra["note"])
	}
	if !slices.Equal(res.Series["value"], []float64{10, 20, 30}) || res.Markers == nil {
		t.Errorf("MapToChart changed its input")
	}
}

func TestMapToChartWithGaps(t *testing.T) {
	// Daily bars with a weekend gap under 1h bars: a daily bar ends where the next one starts.
	const d = 86400
	hb := []series.Candle{{Time: 0}, {Time: d}, {Time: 4 * d}}
	cb := []series.Candle{{Time: d - 3600}, {Time: 2*d + 5*3600}, {Time: 4*d - 3600}, {Time: 4*d + 3600}}
	res := ta.NewResult().Set("value", []float64{1, 2, 3})
	got := MapToChart(res, hb, "1D", cb, "1h")
	if want := []float64{1, 1, 2, 3}; !sameFloats(got.Series["value"], want) {
		t.Errorf("value %v, want %v", got.Series["value"], want)
	}
}
