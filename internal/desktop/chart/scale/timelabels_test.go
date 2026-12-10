package scale

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// timeLabelCases are what tradingview.com had on its time axis with 10 bars after the last one, on 9 December 2026
// (measurements file, section 29.2). Bold labels have a star, and a label whose middle is outside the plot is
// left out. "…" is for labels that weren't read, or that came from where the loaded bars started.
var timeLabelCases = []struct {
	market  string // "BTC" trades all the time, "AAPL" from 14:30 to 21:00 UTC on working days
	step    time.Duration
	last    string
	width   float64 // the plot's, which depends on how long the prices are
	spacing float64
	want    string
}{
	{"BTC", time.Minute, "12-09 00:39", 794, 1.5, "17:00 18:00 19:00 20:00 21:00 22:00 23:00 *9"},
	{"BTC", time.Minute, "12-09 00:39", 794, 3, "20:30 21:00 21:30 22:00 22:30 23:00 23:30 *9 00:30"},
	{"BTC", time.Minute, "12-09 00:39", 794, 6, "22:45 23:00 23:15 23:30 23:45 *9 00:15 00:30 00:45"},
	{"BTC", time.Minute, "12-09 00:39", 794, 20, "00:10 00:15 00:20 00:25 *00:30 00:35 00:40 00:45"},
	{"BTC", time.Minute, "12-09 00:39", 794, 50, "*00:35 *00:40 *00:45"},
	{"BTC", 5 * time.Minute, "12-09 00:40", 794, 1.5, "06:00 09:00 12:00 15:00 18:00 21:00 *8 03:00 06:00 09:00 12:00 15:00 18:00 21:00 *9"},
	{"BTC", 5 * time.Minute, "12-09 00:40", 794, 6, "15:00 16:00 17:00 18:00 19:00 20:00 21:00 22:00 23:00 *9 01:00"},
	{"BTC", 5 * time.Minute, "12-09 00:40", 794, 20, "22:15 22:30 22:45 23:00 23:15 23:30 23:45 *9 00:15 00:30 00:45 01:00 01:15 01:30"},
	{"BTC", 15 * time.Minute, "12-09 00:30", 794, 0.6, "26 27 28 29 30 *Dec 2 3 4 5 6 7 8 9"},
	{"BTC", 15 * time.Minute, "12-09 00:30", 794, 1.2, "12:00 3 12:00 4 12:00 5 12:00 6 12:00 *7 12:00 8 12:00 9"},
	{"BTC", 15 * time.Minute, "12-09 00:30", 794, 2.5, "6 06:00 12:00 18:00 *7 06:00 12:00 18:00 8 06:00 12:00 18:00 9"},
	{"BTC", 15 * time.Minute, "12-09 00:30", 794, 4, "06:00 12:00 18:00 *8 06:00 12:00 18:00 *9"},
	{"BTC", 15 * time.Minute, "12-09 00:30", 794, 26, "19:30 20:00 20:30 21:00 21:30 22:00 22:30 23:00 23:30 *9 00:30 01:00 01:30 02:00 02:30 03:00"},
	{"BTC", time.Hour, "12-09 00:00", 794, 0.6, "… *Nov 5 9 13 17 21 25 *Dec 5 9"},
	{"BTC", time.Hour, "12-09 00:00", 794, 1, "7 10 13 16 19 22 25 28 *Dec 4 7"},
	{"BTC", time.Hour, "12-09 00:00", 794, 1.6, "19 21 23 25 27 29 *Dec 3 5 7 9"},
	{"BTC", time.Hour, "12-09 00:00", 794, 3, "29 30 *Dec 2 3 4 5 6 7 8 9"},
	{"BTC", time.Hour, "12-09 02:00", 794, 4.6, "3 4 5 6 *7 8 9"},
	{"BTC", time.Hour, "12-09 02:00", 794, 4.8, "3 12:00 4 12:00 5 12:00 6 12:00 *7 12:00 …"},
	{"BTC", time.Hour, "12-09 00:00", 794, 6, "4 12:00 5 12:00 6 12:00 *7 12:00 8 12:00 9"},
	{"BTC", time.Hour, "12-09 00:00", 794, 10, "06:00 12:00 18:00 *7 06:00 12:00 18:00 8 06:00 12:00 18:00 9 06:00"},
	{"BTC", time.Hour, "12-09 01:00", 794, 17.1, "18:00 *8 06:00 12:00 18:00 *9 06:00"},
	{"BTC", time.Hour, "12-09 00:00", 794, 17.5, "15:00 18:00 21:00 *8 03:00 06:00 09:00 12:00 15:00 18:00 21:00 *9 03:00 06:00 09:00"},
	{"BTC", time.Hour, "12-09 00:00", 794, 50, "21:00 *9 03:00 06:00 09:00"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 0.6, "*Jun *Jul *Aug *Sep *Oct *Nov *Dec"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 1.6, "*Oct *Nov *Dec"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 2, "6 11 16 21 26 *Nov 6 11 16 21 26 *Dec 6"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 3, "28 *Nov 4 7 10 13 16 19 22 25 28 *Dec 4 7 10"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 10, "28 29 30 *Dec 2 3 4 5 6 7 8 9 10"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 19, "4 5 6 *7 8 9 10"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 20, "12:00 5 12:00 6 12:00 *7 12:00 8 12:00 9 12:00 10 12:00"},
	{"BTC", 4 * time.Hour, "12-09 00:00", 794, 50, "12:00 *9 12:00 *10 12:00"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 0.6, "Jul *2024 Jul *2025 Jul *2026 Jul"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 1, "Nov *2025 Mar May Jul Sep Nov *2026 Mar May Jul Sep Nov"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 1.7, "Nov *2026 Mar May Jul Sep Nov"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 2, "Dec *2026 Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 6, "*Sep *Oct *Nov *Dec"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 10.2, "*Nov *Dec"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 12, "16 21 26 *Nov 6 11 16 21 26 *Dec 6 11 16"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 16.5, "5 9 13 17 21 25 *Dec 5 9 13 17"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 20, "13 16 19 22 25 28 *Dec 4 7 10 13 16 19"},
	{"BTC", 24 * time.Hour, "12-09 00:00", 788, 50, "5 *7 9 11 13 15 17 19"},
	{"BTC", 7 * 24 * time.Hour, "12-07 00:00", 788, 3, "Jul *2023 Jul *2024 Jul *2025 Jul *2026 Jul *2027"},
	{"BTC", 7 * 24 * time.Hour, "12-07 00:00", 788, 6, "*2025 Jul *2026 Jul *2027"},
	{"BTC", 7 * 24 * time.Hour, "12-07 00:00", 788, 10, "Sep Nov *2026 Mar May Jul Sep Nov *2027"},
	{"BTC", 7 * 24 * time.Hour, "12-07 00:00", 788, 20, "Jun Jul Aug Sep Oct Nov Dec *2027 Feb"},
	{"BTC", 7 * 24 * time.Hour, "12-07 00:00", 788, 50, "Nov 16 Dec 21 *2027 18 Feb 15"},
	{"BTC", 30 * 24 * time.Hour, "12-01 00:00", 788, 1.5, "*2018 *2021 *2024 *2027"},
	{"BTC", 30 * 24 * time.Hour, "12-01 00:00", 788, 6, "*2018 *2019 *2020 *2021 *2022 *2023 *2024 *2025 *2026 *2027"},
	{"BTC", 30 * 24 * time.Hour, "12-01 00:00", 788, 20, "*2025 Jul *2026 Jul *2027 Jul"},
	{"BTC", 30 * 24 * time.Hour, "12-01 00:00", 788, 51, "Sep Nov *2027 Mar May Jul Sep"},
	{"BTC", 30 * 24 * time.Hour, "12-01 00:00", 788, 52, "Aug Sep Oct Nov Dec *2027 Feb …"},
	{"AAPL", 5 * time.Minute, "12-08 20:55", 812, 4, "18:00 *7 18:00 8 18:00 9"},
	{"AAPL", 5 * time.Minute, "12-08 20:55", 812, 6, "18:00 19:00 20:00 *8 16:00 17:00 18:00 19:00 20:00 *9"},
	{"AAPL", 15 * time.Minute, "12-08 20:45", 804, 3, "24 25 27 *Dec 2 3 4 7 8 9"},
	{"AAPL", 15 * time.Minute, "12-08 20:45", 804, 6, "18:00 3 18:00 4 18:00 *7 18:00 8 18:00 9"},
	{"AAPL", 15 * time.Minute, "12-08 20:45", 804, 13, "*7 16:00 17:00 18:00 19:00 20:00 8 16:00 17:00 18:00 19:00 20:00 9 16:00"},
	{"AAPL", time.Hour, "12-08 20:30", 804, 13, "30 *Dec 2 3 4 7 8 9 10"},
	{"AAPL", time.Hour, "12-08 20:30", 804, 17.2, "2 18:30 3 18:30 4 18:30 *7 18:30 8 18:30 9 18:30 10"},
	{"AAPL", 24 * time.Hour, "12-08 14:30", 810, 3, "Dec *2026 Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec"},
	{"AAPL", 24 * time.Hour, "12-08 14:30", 810, 11, "*Oct *Nov *Dec"},
	{"AAPL", 24 * time.Hour, "12-08 14:30", 810, 13, "*Oct 7 13 19 23 *Nov 6 12 18 24 *Dec 7 11 17"},
}

// holidays of 2026 on which AAPL didn't trade, and the afternoon of 27 November.
var holidays = []string{"01-01", "01-19", "02-16", "04-03", "05-25", "06-19", "07-03", "09-07", "11-26"}

// marketTimes is the starts of count bars before last, last and after more.
func marketTimes(market string, step time.Duration, last time.Time, count, after int) []int64 {
	open := func(t time.Time) bool {
		if market == "BTC" {
			return true
		}
		if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday || slices.Contains(holidays, t.Format("01-02")) {
			return false
		}
		m := t.Hour()*60 + t.Minute()
		return m >= 14*60+30 && m < 21*60 && (t.Format("01-02") != "11-27" || m < 18*60)
	}
	next := func(t time.Time, by int) time.Time {
		for {
			if step == 30*24*time.Hour {
				t = t.AddDate(0, by, 0)
			} else {
				t = t.Add(time.Duration(by) * step)
			}
			if open(t) {
				return t
			}
		}
	}
	out := []int64{last.Unix()}
	for t := last; len(out) <= count; {
		t = next(t, -1)
		out = append(out, t.Unix())
	}
	slices.Reverse(out)
	for t := last; len(out) <= count+after; {
		t = next(t, 1)
		out = append(out, t.Unix())
	}
	return out
}

func TestTimeLabelsAreTradingViews(t *testing.T) {
	for _, tc := range timeLabelCases {
		t.Run(fmt.Sprintf("%s %v at %v", tc.market, tc.step, tc.spacing), func(t *testing.T) {
			last, err := time.Parse("2006-01-02 15:04", "2026-"+tc.last)
			if err != nil {
				t.Fatal(err)
			}
			const before = 3000
			count := before
			if tc.step == 7*24*time.Hour || tc.step == 30*24*time.Hour { // from August 2017 on
				count = int(last.Sub(time.Date(2017, 8, 10, 0, 0, 0, 0, time.UTC)) / tc.step)
			}
			if tc.step == 30*24*time.Hour {
				count = 112
			}
			times := marketTimes(tc.market, tc.step, last, count, 12)
			w := make([]Weight, len(times))
			FillWeights(times, w, 0)
			var tm TickMarks
			tm.SetPoints(w, 0)
			v := View{Width: tc.width, Spacing: tc.spacing, RightOffset: 10, N: count + 1}
			var got []string
			for _, l := range Labels(v, &tm, times, TimeFormat{TimeVisible: tc.step < 24*time.Hour}) {
				if l.X+1 < 0 || l.X+1 >= v.Width { // tradingview.com's are a pixel further right
					continue
				}
				if l.Bold {
					l.Text = "*" + l.Text
				}
				got = append(got, l.Text)
			}
			s := strings.Join(got, " ")
			from, cutFrom := strings.CutPrefix(tc.want, "… ")
			to, cutTo := strings.CutSuffix(tc.want, " …")
			if !(s == tc.want || cutFrom && strings.HasSuffix(s, " "+from) || cutTo && strings.HasPrefix(s, to+" ")) {
				t.Errorf("the labels are\n%s, on tradingview.com\n%s", s, tc.want)
			}
		})
	}
}

// Where every bar has room for a label, every bar has one, also on the intervals that tradingview.com's steps aren't
// multiples of, as 3 hours of bars of 4.
func TestEveryBarHasALabelWhereThereIsRoom(t *testing.T) {
	last := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	for _, step := range []time.Duration{
		2 * time.Second, 10 * time.Second, time.Minute, 2 * time.Minute, 3 * time.Minute, 10 * time.Minute, 30 * time.Minute,
		45 * time.Minute, time.Hour, 2 * time.Hour, 3 * time.Hour, 4 * time.Hour, 6 * time.Hour, 8 * time.Hour, 12 * time.Hour,
	} {
		times := marketTimes("BTC", step, last, 300, 12)
		w := make([]Weight, len(times))
		FillWeights(times, w, 0)
		var tm TickMarks
		tm.SetPoints(w, 0)
		least := 52.0
		switch {
		case step < time.Minute:
			least = secondDist
		case step > 6*time.Hour: // 12:00 needs more
			least = 58
		}
		for _, spacing := range []float64{least, 130} {
			if n := len(tm.Build(spacing, times)); n != len(times) {
				t.Errorf("%v at %v px: %d of %d bars have a label", step, spacing, n, len(times))
			}
		}
	}
}
