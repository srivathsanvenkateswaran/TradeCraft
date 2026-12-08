package shell

import (
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
)

// rangeTab is one of the bottom bar's range tabs: a click shows the chart on Tf from From to now.
type rangeTab struct {
	Label, Tf string
	Words     string                        // the tooltip, and the tab's row in the menu of a narrow bar
	From      func(now time.Time) time.Time // midnight of the range's first day in now's zone; the zero time: from the first bar
	// Days, when it isn't 0, makes the range the last Days days that have bars, as tradingview.com counts
	// trading days for 1D and 5D: on a market that is closed today, 1D is its last day. From is what that
	// comes to on a market that trades every day.
	Days int
}

// rangeTabs is tradingview.com's tabs, with its intervals and its tooltips' words, plural where it has
// one (measurements file, section 9.1).
var rangeTabs = []rangeTab{
	{Label: "1D", Tf: "1m", Words: "1 day in 1 minute intervals", From: daysBack(1), Days: 1},
	{Label: "5D", Tf: "5m", Words: "5 days in 5 minutes intervals", From: daysBack(5), Days: 5},
	{Label: "1M", Tf: "30m", Words: "1 month in 30 minutes intervals", From: monthsBack(1)},
	{Label: "3M", Tf: "1h", Words: "3 months in 1 hour intervals", From: monthsBack(3)},
	{Label: "6M", Tf: "2h", Words: "6 months in 2 hours intervals", From: monthsBack(6)},
	{Label: "YTD", Tf: "1D", Words: "Year to day in 1 day intervals", From: yearStart},
	{Label: "1Y", Tf: "1D", Words: "1 year in 1 day intervals", From: monthsBack(12)},
	{Label: "5Y", Tf: "1W", Words: "5 years in 1 week intervals", From: monthsBack(60)},
	{Label: "All", Tf: "1M", Words: "All data in 1 month intervals", From: func(time.Time) time.Time { return time.Time{} }},
}

// midnight is the start of t's day in t's zone.
func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// daysBack is the start of the day n-1 days before today: n days with today.
func daysBack(n int) func(time.Time) time.Time {
	return func(now time.Time) time.Time { return midnight(now).AddDate(0, 0, -(n - 1)) }
}

// monthsBack is the start of the day n months before today, or of that month's last day when it has no
// such day: a month before 31 March is 28 February.
func monthsBack(n int) func(time.Time) time.Time {
	return func(now time.Time) time.Time {
		y, m, d := now.Date()
		first := time.Date(y, m-time.Month(n), 1, 0, 0, 0, 0, now.Location())
		if last := first.AddDate(0, 1, -1).Day(); d > last {
			d = last
		}
		return first.AddDate(0, 0, d-1)
	}
}

// yearStart is 1 January of this year.
func yearStart(now time.Time) time.Time {
	return time.Date(now.Year(), time.January, 1, 0, 0, 0, 0, now.Location())
}

// bars is how many bars the tab's range needs at now: the range divided by the interval and a tenth more,
// at least least and at most series.MaxBars. A range in days is counted as whole days of bars, which a
// market that never closes has. All asks for as many as a chart can have.
func (t *rangeTab) bars(now time.Time, least int) int {
	tf, err := series.ParseTf(t.Tf)
	if err != nil || tf.Seconds <= 0 {
		return least
	}
	var seconds int64
	switch from := t.From(now); {
	case t.Days > 0:
		seconds = int64(t.Days) * 86400
	case from.IsZero():
		return series.MaxBars
	default:
		seconds = max(0, now.Unix()-from.Unix())
	}
	n := (seconds*11 + tf.Seconds*10 - 1) / (tf.Seconds * 10)
	return int(min(max(n, int64(least)), series.MaxBars))
}

// rangeStart is the time from which the bars of d are in the tab's range at now, to compare with the times
// of d.Bars: the bar that the range's first moment is in belongs to it, as on tradingview.com, where 5Y on
// a Wednesday starts with the weekly bar of that Monday.
//
// A day is one of the clock's zone for bars within the day, whose times d.Shift moves there. Daily and
// longer bars are named by their date, so the range's first day is that date whatever the zone.
func rangeStart(t *rangeTab, now time.Time, d *chart.Data) int64 {
	if t.Days > 0 {
		return daysStart(d, t.Days)
	}
	from := t.From(now)
	if from.IsZero() || len(d.Bars) == 0 {
		return 0
	}
	tf, err := series.ParseTf(d.Tf)
	if err != nil {
		return from.Unix()
	}
	start := from.Unix()
	if tf.Seconds >= 86400 {
		y, m, day := from.Date()
		start = time.Date(y, m, day, 0, 0, 0, 0, time.UTC).Unix()
	}
	return start - tf.Seconds + 1
}

// daysStart is the time of the first bar of the last days days that have bars in d, or of the first bar
// when d has fewer days.
func daysStart(d *chart.Data, days int) int64 {
	if len(d.Bars) == 0 {
		return 0
	}
	day := func(i int) int64 { return (d.Bars[i].Time + d.Shift) / 86400 }
	i := len(d.Bars) - 1
	for seen := 1; i > 0; i-- {
		if day(i-1) != day(i) {
			if seen == days {
				break
			}
			seen++
		}
	}
	return d.Bars[i].Time
}

// ranges is which range the chart shows and which one waits for its bars.
type ranges struct {
	// pending is the tab whose range is shown when the load for pendingFor has brought its bars. Another
	// load drops it.
	pending    *rangeTab
	pendingFor loadKey
	// active is the tab whose range the chart shows: the one that is marked. spacing and offset are where
	// the chart's time scale was put for it, read after the chart's layout when settle says so. The mark
	// goes when they change: the user has moved the chart.
	active          *rangeTab
	spacing, offset float64
	settle          bool
}

// zoneNow is the time in the zone the chart and the clock show: UTC when the settings say so, and
// otherwise the zone of the shell's clock, which is the system's.
func (s *Shell) zoneNow() time.Time {
	now := s.cfg.Now()
	if s.shown.UTC {
		return now.UTC()
	}
	return now
}

// showRange shows the chart on the tab's interval from the start of its range to now. The bars on screen
// do when they are of that interval and were loaded with as many as the range needs. Otherwise the chart
// is loaded first, on the tab's interval, which is written to the state as any choice of an interval is.
func (s *Shell) showRange(t *rangeTab) {
	r := &s.ranges
	need := t.bars(s.zoneNow(), s.shown.Bars)
	d := s.chart.Data()
	loaded := d != nil && len(d.Bars) > 0 && s.loads.Pending() == "" && s.loadErr == nil
	if loaded && s.shown.TF == t.Tf && s.asked.tf == t.Tf && s.askedBars >= need {
		s.applyRange(t)
		return
	}
	r.pending, r.pendingFor = t, loadKey{s.shown.Symbol, t.Tf}
	if s.shown.TF != t.Tf {
		s.setTf(t.Tf) // the sync loads the chart, with rangeBars
		return
	}
	s.load(s.shown.Symbol, t.Tf, need)
}

// rangeBars is how many bars a load of symbol on tf asks for: bars, the settings' count, or what the
// range that waits for this load needs when that is more.
func (s *Shell) rangeBars(symbol, tf string, bars int) int {
	if t := s.ranges.pending; t != nil && s.ranges.pendingFor == (loadKey{symbol, tf}) {
		return max(bars, t.bars(s.zoneNow(), bars))
	}
	return bars
}

// applyRange puts the chart's time scale on the tab's range of the bars it has, and marks the tab.
func (s *Shell) applyRange(t *rangeTab) {
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return
	}
	now := s.zoneNow()
	// The last bar belongs to the range, also one that the feed dated a moment after the clock's now.
	s.chart.ShowTimeRange(rangeStart(t, now, d), max(now.Unix(), d.Bars[len(d.Bars)-1].Time))
	r := &s.ranges
	r.active, r.settle = t, true
}

// watchRange takes the mark from the active tab once the chart's time scale isn't where the range put it.
// It runs after the chart's layout, which is when a range is put on the scale and when the pointer moves
// it.
func (s *Shell) watchRange() {
	r := &s.ranges
	if r.active == nil {
		return
	}
	spacing, offset := s.chart.Spacing(), s.chart.RightOffset()
	if r.settle {
		r.spacing, r.offset, r.settle = spacing, offset, false
		return
	}
	if spacing != r.spacing || offset != r.offset {
		r.active = nil
	}
}
