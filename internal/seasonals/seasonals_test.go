package seasonals

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"tradecraft/internal/series"
)

// browserResult is what web/lib/seasonals.js returns, as testdata/seasonals.json has it: recorded by node from
// the daily bars of testdata/bars.json, which run from March 2019 to the end of 2025 with January and February
// 2021 missing.
type browserResult struct {
	Years []struct {
		Year   int `json:"year"`
		Points []struct {
			Doy int     `json:"doy"`
			Pct float64 `json:"pct"`
		} `json:"points"`
		Total    *float64 `json:"total"`
		Complete bool     `json:"complete"`
	} `json:"years"`
	Monthly []struct {
		Year   int        `json:"year"`
		Months []*float64 `json:"months"`
		Total  *float64   `json:"total"`
	} `json:"monthly"`
	Average []struct {
		Doy int     `json:"doy"`
		Pct float64 `json:"pct"`
	} `json:"average"`
	MonthAvg []*struct {
		Avg   float64 `json:"avg"`
		UpPct float64 `json:"upPct"`
		N     int     `json:"n"`
	} `json:"monthAvg"`
	CompleteYears int `json:"completeYears"`
}

func readJSON(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

func near(a, b float64) bool { return math.Abs(a-b) <= 1e-9*math.Max(1, math.Abs(b)) }

// The fixture's daily bars give the same paths, average and monthly table as the browser's seasonals.
func TestOfIsTheBrowsers(t *testing.T) {
	var bars []series.Candle
	var want browserResult
	readJSON(t, "testdata/bars.json", &bars)
	readJSON(t, "testdata/seasonals.json", &want)
	got := Of(bars, 2026) // the browser's year when it was recorded; the bars end in 2025

	if got.CompleteYears != want.CompleteYears {
		t.Errorf("complete years %d, the browser's %d", got.CompleteYears, want.CompleteYears)
	}
	if len(got.Years) != len(want.Years) {
		t.Fatalf("%d years, the browser's %d", len(got.Years), len(want.Years))
	}
	for i, w := range want.Years {
		g := got.Years[i]
		if g.Year != w.Year || g.Complete != w.Complete || len(g.Points) != len(w.Points) {
			t.Fatalf("year %d: %d complete %v with %d points, the browser's %d %v %d", i, g.Year, g.Complete, len(g.Points), w.Year, w.Complete, len(w.Points))
		}
		for k, p := range w.Points {
			if g.Points[k].Doy != p.Doy || !near(g.Points[k].Pct, p.Pct) {
				t.Fatalf("%d point %d: %+v, the browser's %+v", w.Year, k, g.Points[k], p)
			}
		}
		if w.Total == nil || !g.HasTotal || !near(g.Total, *w.Total) {
			t.Errorf("%d's total %v, the browser's %v", w.Year, g.Total, w.Total)
		}
	}
	if len(got.Monthly) != len(want.Monthly) {
		t.Fatalf("%d monthly rows, the browser's %d", len(got.Monthly), len(want.Monthly))
	}
	for i, w := range want.Monthly {
		g := got.Monthly[i]
		if g.Year != w.Year {
			t.Fatalf("monthly row %d is %d, the browser's %d", i, g.Year, w.Year)
		}
		for m, v := range w.Months {
			if (v == nil) == g.Has[m] || v != nil && !near(g.Months[m], *v) {
				t.Errorf("%d month %d: %v %v, the browser's %v", w.Year, m+1, g.Has[m], g.Months[m], v)
			}
		}
	}
	if len(got.Average) != len(want.Average) {
		t.Fatalf("%d average points, the browser's %d", len(got.Average), len(want.Average))
	}
	for k, p := range want.Average {
		if got.Average[k].Doy != p.Doy || !near(got.Average[k].Pct, p.Pct) {
			t.Fatalf("average point %d: %+v, the browser's %+v", k, got.Average[k], p)
		}
	}
	for m, w := range want.MonthAvg {
		g := got.MonthAvg[m]
		if (w == nil) != (g.N == 0) || w != nil && (g.N != w.N || !near(g.Avg, w.Avg) || !near(g.UpPct, w.UpPct)) {
			t.Errorf("month %d's average %+v, the browser's %+v", m+1, g, w)
		}
	}
}

// Without bars there is nothing, and the current year is never complete.
func TestOfNothingAndThisYear(t *testing.T) {
	if r := Of(nil, 2026); len(r.Years) != 0 || len(r.Average) != 0 || r.CompleteYears != 0 {
		t.Errorf("no bars give %+v", r)
	}
	var bars []series.Candle
	readJSON(t, "testdata/bars.json", &bars)
	r := Of(bars, 2025)
	if last := r.Years[len(r.Years)-1]; last.Year != 2025 || last.Complete {
		t.Errorf("the current year is %+v", last)
	}
}
