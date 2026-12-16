package shell

import (
	"context"
	"image"
	"math"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/series"
)

// seasonalsDays is daily bars of a price that climbs through each year, from 2022 to the test's day.
func seasonalsDays() []series.Candle {
	var out []series.Candle
	for t := time.Date(2022, 1, 3, 0, 0, 0, 0, time.UTC); t.Before(testStart); t = t.AddDate(0, 0, 1) {
		if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		p := 100 + 10*math.Sin(float64(t.YearDay())/58) + float64(t.Year()-2022)
		out = append(out, series.Candle{Time: t.Unix(), Open: p, High: p + 1, Low: p - 1, Close: p, Volume: 1000})
	}
	return out
}

// seasonalsShell is a details shell on AAPL whose day's bars are seasonalsDays.
func seasonalsShell(t *testing.T) (*testShell, *[]string) {
	t.Helper()
	m := newDetailsMarket()
	var asked []string
	days := seasonalsDays()
	ts := openTestShellWith(t, detailsAAPLChart, &memPrefs{}, image.Pt(1280, 800), 1, func(d *fakeData, cfg *Config) {
		cfg.Market = m
		cfg.OpenURL = func(string) {}
		d.answer = func(_ context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
			if tf == "1D" && limit == detailsDays {
				asked = append(asked, symbol)
				return slices.Clone(days), false, nil
			}
			return slices.Clone(d.bars), false, nil
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleDetails(t)
	return ts, &asked
}

// The seasonals are the details' last section: the last three years' names and a chart, asked for when the
// section comes into view; a click on the chart shows the monthly table (P).
func TestTheSeasonalsSection(t *testing.T) {
	ts, asked := seasonalsShell(t)
	if len(*asked) != 0 {
		t.Errorf("the bars were asked for before the section was in view: %q", *asked)
	}
	ts.scrollDetailsTo(t, "Seasonals")
	ts.settleDetails(t)
	ts.scrollDetailsTo(t, "2024")
	if !slices.Equal(*asked, []string{"US:AAPL"}) {
		t.Errorf("the bars were asked for %q", *asked)
	}
	title := ts.detailsText(t, "Seasonals")
	for _, y := range []string{"2026", "2025", "2024", "Average"} {
		if r := ts.detailsText(t, y); r.Min.Y < title.Max.Y {
			t.Errorf("%s is at %v, over the title %v", y, r, title)
		}
	}
	if _, ok := findIn(ts.w, ts.detailsRect(), "2023"); ok {
		t.Error("a fourth year is drawn")
	}
	if headline, ok := findIn(ts.w, ts.detailsRect(), "Apple's shares rise ahead of its results"); ok && headline.Min.Y > title.Min.Y {
		t.Errorf("the seasonals %v are over the headlines %v", title, headline)
	}
	var r image.Rectangle
	ok := false
	for range 10 {
		if r, ok = ts.w.FindButtonIn("Seasonals of AAPL", ts.detailsRect()); ok {
			break
		}
		d := ts.detailsRect()
		ts.w.Scroll(float32(d.Min.X+50), float32(d.Min.Y+100), 0, 60)
		ts.w.Frame()
	}
	if !ok {
		t.Fatal("the chart can't be clicked")
	}
	ts.w.Click(float32(r.Min.X+20), float32(r.Min.Y+20))
	ts.w.Frame()
	ts.scrollDetailsTo(t, "Dec")
	ts.detailsText(t, "Jan")
}
