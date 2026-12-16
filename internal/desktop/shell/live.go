package shell

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

const (
	// rebuiltEvery is how often Renko, line break, range bars, Kagi and point & figure take live bars
	// (decision 17): each update rebuilds every display bar from all raw bars.
	rebuiltEvery = time.Second
	// reloadEvery is how often bars found missing load the chart again, at most.
	reloadEvery = 30 * time.Second
)

// liveChart is the chart's feed and what has come from it. The feed's callback puts updates in queue and
// asks for a frame; the frame takes them (applyLive). Everything but mu and what it guards (gen, queue, said
// and saidIt) is the UI thread's.
type liveChart struct {
	mu    sync.Mutex
	gen   uint64        // the feed whose updates queue takes; updates of an older one are dropped
	queue []live.Update // what came since the last frame took it
	// said is the last update the feed's callback took, if it was a socket's bar: the same bar in the same
	// state again changes nothing, and asks for no frame (startFeed).
	said      series.Candle
	saidState live.State
	saidIt    bool

	feed      Feed // nil when the chart has none
	state     live.State
	stateSeen bool // whether state is one the feed sent
	// pollUp is whether the dot turns Up at the next poll's bars: the first since the feed started polling.
	pollUp bool
	// held is when a frame first found the queue waiting for a type that takes bars once a second; zero
	// while nothing waits.
	held time.Time
	// missing is what came after bars were found missing, kept until a reload brings what is before it.
	// Like queue, it keeps one socket update per bar time (addUpdate).
	missing []live.Update
	// during is what the chart has shown since the reload under way was asked for: its answer may be from
	// before them, so they are applied again over it (applyLive). It is kept as missing is, and empty
	// while no reload is under way.
	during []live.Update
	// moved is whether a poll came from another source than the chart's bars (live.Update.Source), whose bars
	// aren't shown, or the feed said Gap without bars: the chart is loaded again, and its feed starts again
	// when that load has landed.
	moved    bool
	reloads  loader.Loader[*loaded]
	reloaded time.Time // when the last reload started
	// quiet is whether the chart is hidden under another that is maximized: its updates ask for no frame.
	quiet atomic.Bool
}

// startFeed asks Data for a feed that keeps d, a load just applied, up to date, after stopping any feed
// there is.
func (s *Shell) startFeed(d *chart.Data) {
	s.stopFeed()
	l := &s.live
	l.mu.Lock()
	l.gen++
	gen := l.gen
	l.queue, l.saidIt = nil, false
	l.mu.Unlock()
	l.stateSeen, l.pollUp = false, false
	out := func(u live.Update) {
		l.mu.Lock()
		if l.gen != gen {
			l.mu.Unlock()
			return
		}
		// Binance sends a bar every 2 seconds, traded or not. One that is the last one again would only
		// cost a frame: liveBars finds the chart has it. After a poll or a reload it may differ from the
		// chart's, so those forget it.
		socket := !u.Poll && len(u.Bars) == 1
		if socket && l.saidIt && u.State == l.saidState && u.Bars[0] == l.said {
			l.mu.Unlock()
			s.tellHidden(d.Symbol, u.Bars[0].Close) // which may have come too soon the first time
			return
		}
		if l.saidIt = socket; socket {
			l.said, l.saidState = u.Bars[0], u.State
		}
		// One frame takes everything that came before it: a queue that wasn't empty has asked for it. A chart
		// that is hidden asks for none: its bars wait until it is shown again (splitter.go).
		wake := len(l.queue) == 0 && !l.quiet.Load()
		l.queue = addUpdate(l.queue, u)
		l.mu.Unlock()
		if wake {
			s.cfg.Wake()
		}
		if n := len(u.Bars); n > 0 {
			s.tellHidden(d.Symbol, u.Bars[n-1].Close)
		}
	}
	if f := s.liveFeed(d.Symbol, d.Provider, d.Tf, out); f != nil {
		l.feed = f
	}
}

// addUpdate appends u to us, or puts it in place of the last one when it has the same bars in the same state:
// both a socket's bar of one time, or both polls that start at the same bar, the later with no fewer. Only the
// latest price of a bar counts. So a window that draws no frames (one that is minimized) and a reload that
// takes long keep one update per bar however many ticks and polls come, and not one per tick.
func addUpdate(us []live.Update, u live.Update) []live.Update {
	if n := len(us); n > 0 {
		last := us[n-1]
		same := last.Poll == u.Poll && last.State == u.State && len(last.Bars) > 0 && len(u.Bars) > 0 && last.Bars[0].Time == u.Bars[0].Time
		if same && (u.Poll && len(u.Bars) >= len(last.Bars) || !u.Poll && len(last.Bars) == 1 && len(u.Bars) == 1) {
			us[n-1] = u
			return us
		}
	}
	return append(us, u)
}

// stopFeed stops the chart's feed and forgets what it brought. A new load or Close calls it. Stop is called
// without l.mu, which the feed's callback takes and Stop waits for.
func (s *Shell) stopFeed() {
	l := &s.live
	if l.feed != nil {
		l.feed.Stop()
		l.feed = nil
	}
	l.mu.Lock()
	l.gen++
	l.queue, l.saidIt = nil, false
	l.mu.Unlock()
	l.held, l.missing, l.during, l.reloaded, l.moved = time.Time{}, nil, nil, time.Time{}, false
	l.reloads.Stop()
	s.queue.dropReload(s.slot)
}

// applyLive gives the chart what its feed brought since the last frame, and a reload that ended. It
// asks for a frame only when something waits for a time: bars held for a type that is rebuilt from all
// raw bars, or bars found missing while a reload can't start yet.
func (s *Shell) applyLive(gtx layout.Context) {
	if s.replayDropsLive() {
		return
	}
	l := &s.live
	var updates []live.Update
	landed := false
	if r, ok := l.reloads.Take(); ok {
		was, moved := "", l.moved
		if d := s.chart.Data(); d != nil {
			was = d.Provider
		}
		switch landed = s.applyReload(r); {
		case landed && s.chart.Data().Provider != was:
			// Another source answered than the one whose bars the chart had: what the feed brought is the
			// old source's, a stream's or a stand-in's, and has no place on these bars. The feed starts again
			// for the source that answered. The time of the reload stays, so that two sources that take
			// turns don't load the chart more often than bars found missing do.
			at := l.reloaded
			s.startFeed(s.chart.Data())
			l.reloaded = at
		case landed:
			// What came while it was under way, and after the gap, goes on the reloaded bars, as if it had just
			// arrived.
			updates, l.missing = slices.Concat(l.during, l.missing), nil
			if moved {
				// The chart's own source answered after all. The other source's polls weren't shown, a Gap
				// brought no bars, and the hub doesn't hand the same bars out twice: a new subscription gets
				// the last bars whatever they are.
				at := l.reloaded
				s.startFeed(s.chart.Data())
				l.reloaded = at
			}
		}
		l.during = nil
	}
	l.mu.Lock()
	// The reload has rebuilt the display bars: what waits for that goes with it.
	if len(l.queue) > 0 && rebuiltOnUpdate(s.chart.Type()) && !landed {
		if l.held.IsZero() {
			l.held = gtx.Now
		}
		if due := l.held.Add(rebuiltEvery); gtx.Now.Before(due) {
			l.mu.Unlock()
			gtx.Execute(op.InvalidateCmd{At: due})
			s.liveBars(gtx, nil, false)
			return
		}
	}
	queue := l.queue
	l.queue = nil
	l.mu.Unlock()
	l.held = time.Time{}
	for _, u := range queue {
		s.liveState(u)
	}
	s.liveBars(gtx, append(updates, queue...), landed)
}

// rebuiltOnUpdate is whether a live update rebuilds every display bar of chart type t from all raw bars:
// Renko, line break, range bars, Kagi and point & figure.
func rebuiltOnUpdate(t chart.Type) bool { return t.PriceOnly() || t == chart.RangeBars }

// liveBars applies updates in the order they came. A poll that another source answered than the one that
// served the chart's bars isn't applied at all, and the chart is loaded again (applyLive starts its feed again
// for the source that answers then): the bars of a source that stands in are another instrument's. A socket bar more than a timeframe after the chart's
// last bar (two below a minute, where a second without trades has no bar), or a poll (the feed's polls,
// and the one after a socket opens) whose oldest bar is after it, means bars are missing: that update and those after it wait in missing, and the chart is
// loaded again (reload). The rest are given to the chart, the last bar for each time, oldest first,
// leaving out those the chart has already: a quiet market's polls draw nothing.
//
// landed is whether a reload has just put its bars on the chart, which updates may be older or newer than.
// Those of its last bar and after it are applied. A bar before that had closed when the source answered, so
// the reload has its close, while the last that came of it may be from before a socket dropped.
func (s *Shell) liveBars(gtx layout.Context, updates []live.Update, landed bool) {
	l := &s.live
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return
	}
	// The interval is parsed for updates only: series.ParseTf matches a regular expression, which a frame
	// without live bars, as most are, has no use for (it costs allocations, more after each garbage
	// collection).
	var tf series.TF
	var tfErr error
	if len(updates) > 0 {
		tf, tfErr = series.ParseTf(d.Tf)
	}
	last := d.Bars[len(d.Bars)-1].Time
	from := settledBefore(d.Bars, landed)
	// What comes while a reload waits its turn goes on its bars too: the source may answer from what it
	// answered before that.
	reloading := l.reloads.Busy() || s.queue.waitsReload(s.slot)
	var bars []series.Candle
	for _, u := range updates {
		// Bars without a price are dropped, so that they count for no gap and no last bar; a poll's
		// oldest time still says how far back it reaches. A poll's bars may be Data's cache, which
		// cleanBars would write over.
		if u.Gap && len(u.Bars) == 0 {
			// The feed was down and couldn't get the last bars: a bar may have closed unseen.
			if !l.moved {
				logf("%s on %s: the stream was down and its last bars didn't come, loading the chart again", d.Symbol, d.Tf)
			}
			l.moved = true
			continue
		}
		if u.Poll && u.Source != "" && u.Source != d.Provider {
			// A poll that another source answered: its bars may be another instrument's.
			if !l.moved {
				logf("%s on %s: %s answers now, where %s served the chart; loading the chart again", d.Symbol, d.Tf, u.Source, d.Provider)
			}
			l.moved = true
			continue
		}
		kept, _ := cleanBars(slices.Clone(u.Bars))
		if len(kept) == 0 {
			continue
		}
		kept = s.adjustLive(d.Symbol, d.Tf, kept) // as the load's bars are (adj.go)
		missing := len(l.missing) > 0
		if !missing && tfErr == nil && gap(u.Poll, u.Bars[0].Time, kept, last, tf) {
			logf("%s on %s: bars are missing after %s UTC, loading the chart again", d.Symbol, d.Tf, time.Unix(last, 0).UTC().Format(time.DateTime))
			missing = true
		}
		if missing {
			l.missing = addUpdate(l.missing, u)
			continue
		}
		if reloading {
			l.during = addUpdate(l.during, u)
		}
		for _, b := range kept {
			last = max(last, b.Time)
			if b.Time >= from {
				bars = append(bars, b)
			}
		}
	}
	if len(l.missing) > 0 || l.moved {
		s.reload(gtx)
	}
	// The last bar for each time, oldest first.
	slices.Reverse(bars)
	slices.SortStableFunc(bars, func(a, b series.Candle) int { return cmp.Compare(a.Time, b.Time) })
	bars = slices.CompactFunc(bars, func(a, b series.Candle) bool { return a.Time == b.Time })
	bars = slices.DeleteFunc(bars, func(b series.Candle) bool {
		k, ok := slices.BinarySearchFunc(d.Bars, b.Time, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
		return ok && d.Bars[k] == b
	})
	if len(bars) == 0 {
		return
	}
	for _, b := range bars {
		s.chart.UpdateLastBar(b, nil)
	}
	s.barsApplied()
}

// settledBefore is the time from which live updates go on bars that a reload has just brought (landed): that of
// their last bar. Without a reload it is before every bar.
func settledBefore(bars []series.Candle, landed bool) int64 {
	if !landed || len(bars) == 0 {
		return math.MinInt64
	}
	return bars[len(bars)-1].Time
}

// gap is whether an update with bars kept (those with a price) comes after bars that are missing from a
// chart whose last bar opened at last. oldest is the time of the update's first bar, with a price or not.
// poll is whether the bars are a poll's rather than a socket message's.
func gap(poll bool, oldest int64, kept []series.Candle, last int64, tf series.TF) bool {
	if poll {
		return oldest > last // a poll has the last five bars, which reach back to the chart's
	}
	next := last + tf.Seconds
	switch {
	case tf.Unit == "M": // months aren't all as long as ParseTf's
		next = time.Unix(last, 0).UTC().AddDate(0, int(tf.N), 0).Unix()
	case tf.Seconds < 60: // a second without trades has no bar: one may be skipped
		next += tf.Seconds
	}
	for _, b := range kept {
		if b.Time > next {
			return true
		}
	}
	return false
}

// liveState logs each change of the feed's state. After the first, which comes just after the load has
// asked, it asks the data sources how they are again: the feed's state changes when the connection does.
// It turns the status dot Up when the first poll since the feed started polling brings bars: a poll goes
// through the sources the check asks about. A check's Failing stays, since one source working doesn't
// say the others do, and a check that ends later has the last word (takeSources). An open socket doesn't
// turn the dot Up: Binance's stream says nothing of the other sources.
func (s *Shell) liveState(u live.Update) {
	l := &s.live
	if !l.stateSeen || u.State != l.state {
		if d := s.chart.Data(); d != nil {
			logf("%s on %s: %v", d.Symbol, d.Tf, u.State)
		}
		if l.stateSeen {
			s.checkSources()
		}
		l.state, l.stateSeen, l.pollUp = u.State, true, u.State == live.Polling
	}
	if l.pollUp && len(u.Bars) > 0 {
		l.pollUp = false
		h := &s.header
		if lv := h.status().level; lv == sourcesDown || lv == sourcesUnknown {
			h.sources, h.hasSource = sourceStatus{sourcesOK, "All data sources responding"}, true
		}
	}
}

// reload loads the chart on screen again, with the same symbol, timeframe and count, which is a range's
// when a range tab asked for more bars than the settings have, unless one is under
// way or one started less than reloadEvery ago: then it asks for the frame at which it may. It waits its turn in the
// window's queue, as a load does. What the feed brings from now on goes on the chart and, once the answer is
// there, on its bars (during): the answer can be older, since the providers keep one for a few seconds and join
// a request under way.
func (s *Shell) reload(gtx layout.Context) {
	l := &s.live
	if l.reloads.Pending() != "" || s.queue.waitsReload(s.slot) {
		return
	}
	if due := l.reloaded.Add(reloadEvery); !l.reloaded.IsZero() && gtx.Now.Before(due) {
		gtx.Execute(op.InvalidateCmd{At: due})
		return
	}
	l.reloaded = gtx.Now
	l.mu.Lock()
	l.saidIt = false // the bar the chart has is to come again, for during: the reload's may be older
	l.mu.Unlock()
	q := &s.queue
	symbol, tf, bars, utc := s.asked.symbol, s.asked.tf, s.askedBars, s.shown.UTC
	q.wantReload(s, s.slot, func() {
		l.reloads.Start(symbol+" "+tf, func(ctx context.Context) (*loaded, error) {
			defer q.doneReload()
			return s.fetch(ctx, symbol, tf, bars, utc)
		})
	})
}

// applyReload puts a reload's bars on the chart without moving the view, and reports whether it did. One
// that failed or brought no bars leaves the chart as it is, and the next missing bars try again.
func (s *Shell) applyReload(r loader.Result[*loaded]) bool {
	if r.Err != nil {
		logf("%s: the chart wasn't loaded again: %v", r.Label, r.Err)
		return false
	}
	d := r.Val.data
	if len(d.Bars) == 0 {
		logf("%s: loading the chart again brought no bars", r.Label)
		return false
	}
	if r.Val.dropped > 0 {
		logf("%s on %s: %d bars without a price were left out", d.Symbol, d.Tf, r.Val.dropped)
	}
	// The bars were shifted for the zone the chart had when the reload started; it may have another now.
	d.Shift = s.zoneShift(d)
	if old := s.chart.Data(); old != nil && old.Symbol == d.Symbol && old.Tf == d.Tf {
		d.Bars, _ = keepOlderOf(d.Symbol, d.Tf, old.Provider, d.Provider, old.Bars, d.Bars)
	}
	s.chart.ReplaceSeries(d)
	s.fresh = r.Val.fresh // the source may have changed since the load: a key added, a source that rests
	s.live.moved = false
	s.live.mu.Lock()
	s.live.saidIt = false // the socket's last bar isn't on the chart any more
	s.live.mu.Unlock()
	s.barsApplied()
	return true
}

// barsApplied is what follows new bars on the chart: the price of its symbol, the title's, and the hooks.
func (s *Shell) barsApplied() {
	d := s.chart.Data()
	s.setPrice(d.Symbol, d.Bars[len(d.Bars)-1].Close)
	s.titlePrice.live = true
	for _, fn := range s.barHooks {
		fn()
	}
}

// price is the last close a feed or a quote delivered for symbol; the watchlist reads it. setPrice gives
// symbol one, as a quote's new price does (Shell.applyQuotes), and forgetPrice takes it away, as a quote
// that is gone does.
func (s *Shell) price(symbol string) (float64, bool) {
	p, ok := s.prices[symbol]
	return p, ok
}

func (s *Shell) setPrice(symbol string, p float64) {
	if s.prices == nil {
		s.prices = map[string]float64{}
	}
	s.prices[symbol] = p
}

func (s *Shell) forgetPrice(symbol string) { delete(s.prices, symbol) }

// onBars has fn called in each frame that applied new bars to the chart, live or reloaded: the watchlist
// draws the chart's symbol's new price from it, and the indicators are computed again (onLiveBars).
func (s *Shell) onBars(fn func()) { s.barHooks = append(s.barHooks, fn) }

// sameWithin is how far apart two sources' prices of the same bars may be, as a share of the price, to be
// the same stock at the same adjustment. Yahoo and Nasdaq are within a percent on a bar, also on its first
// minute; the smallest ordinary split, three for two, is a third.
const sameWithin = 0.05

// overnightWithin is how far a session's first bars may close from the close before it and still be joined
// to it without a bar in both. A stock seldom opens a quarter away, and the common splits are beyond it:
// two for one is a half down, three for two a third. Smaller ones exist and are joined: five for four is a
// fifth down, and a stock dividend of a tenth is a tenth. The chart then has a step of that size at the
// seam which the stock never made, until the first source answers again and replaces the chart with its
// adjusted prices.
const overnightWithin = 0.25

// nothingTraded reports whether the exchange's regular sessions have no time between end, where the chart's
// last bar ends, and first, where the answer's first begins: the chart then missed no bar. It is false for
// an exchange without hours and for days its tables don't cover.
//
// An answer whose first bar is inside a session that opened after end counts from that session's open. The
// answer is the day's bars from its start, so a first bar minutes or an hour into the day is a thinly traded
// stock's first trade, not bars the answer left out. TradingView keeps such a chart's history as well.
func nothingTraded(ex sessions.Exchange, end, first int64) bool {
	if end >= first {
		return true
	}
	from, to := time.Unix(end, 0), time.Unix(first, 0)
	if d, ok := ex.DayAt(to); ok && d.Known && !to.Before(d.Open) && to.Before(d.Close) && !from.After(d.Open) {
		to = d.Open
	}
	at := to
	for range 10 {
		d, ok := ex.DayAt(at)
		if !ok || !d.Known {
			return false
		}
		open, shut := d.Open, d.Close
		if open.Before(from) {
			open = from
		}
		if shut.After(to) {
			shut = to
		}
		if open.Before(shut) {
			return false
		}
		if !d.Open.After(from) {
			return true
		}
		at = d.Start.Add(-time.Nanosecond)
	}
	return false
}

// keepOlder is got, a reload's answer, with the chart's bars from before its first in front, when got is a
// shorter answer for the same US stock; otherwise got. Nasdaq, which answers while Yahoo rests, has
// today's intraday bars only, and without this a chart of 1,500 bars became one of a few.
//
// Only symbols of "US:" are joined: their sources all serve the stock itself, where another exchange's
// symbol may be answered by a stand-in whose bars are another instrument's. And only when the two agree:
// the median difference of the bars both have is within sameWithin, by their closes, and for the chart's
// last bar, which was still forming, by the nearer of its open and its close. When no bar is at the same
// time in both (an hour's bars start at half past at Yahoo and on the hour at Nasdaq), the two last closes
// are compared. A split or adjusted prices on one side fail that, and the answer replaces the chart as
// before; why then says so.
//
// When the chart's last bar is before the answer's first, the two are joined if the interval is an intraday
// one, no regular session of the exchange has time between them (internal/sessions), and the answer's first
// close is within overnightWithin of the chart's last: a chart that ended with yesterday's session keeps its
// history under today's first bars. Otherwise the answer replaces the chart, and why says which of the two. Its last bar stays as the chart had it: one that was still forming when
// the chart stopped, in the session's last minutes, keeps the close it had then.
//
// step is the interval in seconds, 0 when it isn't known. A bar of the chart's that starts before the
// answer's first and reaches into it goes too, so that no time is covered by two bars. On an hourly chart
// the bars before the seam then start at half past and those after it on the hour.
func keepOlder(symbol string, step int64, old, got []series.Candle) (bars []series.Candle, why string) {
	if !strings.HasPrefix(symbol, "US:") || len(old) == 0 || len(got) == 0 {
		return got, ""
	}
	first := got[0].Time
	if old[0].Time >= first {
		return got, ""
	}
	if last := old[len(old)-1]; last.Time < first {
		// No bar is in both. The answer may still be what comes next: today's first bars after a chart
		// that ends with the session before.
		if step <= 0 || step >= 86400 {
			return got, ""
		}
		if !nothingTraded(sessions.For(symbol), last.Time+step, first) {
			return got, "trading hours, or a day the calendar doesn't have, lie between the chart's last bar and its first"
		}
		if d := math.Abs(got[0].Close/last.Close - 1); !(d <= overnightWithin) {
			return got, fmt.Sprintf("the price is %.0f%% from the last session's close", d*100)
		}
		// A bar that began before the open and reaches into the answer's first goes, as below.
		k := len(old)
		for k > 0 && old[k-1].Time+step > first {
			k--
		}
		return slices.Concat(old[:k], got), ""
	}
	k := sort.Search(len(old), func(i int) bool { return old[i].Time >= first })
	apart := func(a, b float64) float64 { return math.Abs(a/b - 1) }
	var off []float64
	for i, j := k, 0; i < len(old) && j < len(got); {
		a, b := old[i], got[j]
		switch {
		case a.Time < b.Time:
			i++
		case a.Time > b.Time:
			j++
		default:
			d := apart(a.Close, b.Close)
			if i == len(old)-1 { // it was still forming
				d = min(d, apart(a.Open, b.Open))
			}
			off = append(off, d)
			i, j = i+1, j+1
		}
	}
	if len(off) == 0 {
		off = []float64{apart(old[len(old)-1].Close, got[len(got)-1].Close)}
	}
	slices.Sort(off)
	if m := off[len(off)/2]; !(m <= sameWithin) {
		return got, fmt.Sprintf("their prices are %.1f%% apart", m*100)
	}
	if step > 0 && step < 86400 {
		for k > 0 && old[k-1].Time+step > first {
			k--
		}
	}
	return slices.Concat(old[:k], got), ""
}

// keepOlderOf is keepOlder for a reload of a chart whose bars were from the source was and are now from
// now, with a line in the log when the two didn't agree. The same source's answer replaces the chart when
// it is no shorter: a chart that was joined says the second source, whose next answer is short again.
// joined is whether the older bars were kept.
func keepOlderOf(symbol, tf, was, now string, old, got []series.Candle) (bars []series.Candle, joined bool) {
	if was == now && len(got) >= len(old) {
		return got, false
	}
	var step int64
	if t, err := series.ParseTf(tf); err == nil {
		step = t.Seconds
	}
	bars, why := keepOlder(symbol, step, old, got)
	if why != "" {
		logf("%s on %s: %s answers with %d bars where %s gave %d, and %s: the older bars go", symbol, tf, now, len(got), was, len(old), why)
	}
	return bars, len(bars) > len(got)
}
