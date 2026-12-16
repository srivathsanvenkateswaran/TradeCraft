package shell

import (
	"context"
	"errors"
	"image/color"
	"reflect"
	"slices"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// compareState is what a chart's compare symbols keep: per symbol its bars on the chart's interval, how
// they were loaded, and a live feed. The slot gives the chart the series (showCompares). Everything but an
// item's queue is the UI goroutine's.
//
// A compare's load, page or live update belongs to its slot and its symbol: a result is taken from the
// item's own loader, so one for a compare that was removed meanwhile, or one for an interval the chart left,
// never lands.
type compareState struct {
	items []*cmpItem
	ver   uint64 // the version SetCompares was last given
	// older fetches the pages of older bars, one at a time for all the compares of the chart; paging is the
	// item whose page is in flight.
	older  *olderBars
	paging *cmpItem
}

// cmpKey is what a compare's bars were loaded for: they are loaded again when the chart's symbol, interval or
// number of bars changes.
type cmpKey struct {
	symbol, tf string
	bars       int
}

// cmpItem is one compare symbol of a chart.
type cmpItem struct {
	sym      string
	key      cmpKey
	bars     []series.Candle // its own, on the chart's interval, ascending
	provider string          // where the load's bars came from, which its feed goes by
	// older is where its oldest bars came from, which its pages go by: provider, or the source before it
	// when that one's older bars were kept in front of a shorter answer (keepOlder).
	older  string
	err    error // why its latest load failed
	loaded bool  // its bars came
	// exhausted is whether the source has no bars older than the first.
	exhausted bool
	// given is the copy of bars the chart holds: a change of the bars makes it nil, and the next showCompares
	// clones them again. A compare that didn't change keeps the one it gave.
	given []series.Candle
	// resume is whether a hidden tab stopped its feed: it starts again when the tab is shown.
	resume bool
	// opts is what the settings asked of its latest load (extended.go).
	opts barsOpts
	// refreshing is whether the load under way loads a compare that has bars again (refreshCompare).
	refreshing bool
	// missing is what came after bars were found missing, and during what was put on the bars since the
	// refresh under way was asked for: both go on the bars it brings (liveChart has the same two).
	missing, during []live.Update
	// moved is whether a poll came from another source than the compare's bars, or its feed said Gap without
	// bars: it is loaded again, and its feed starts again when that load has landed.
	moved bool
	// reloadAt is when bars found missing last loaded the compare again.
	reloadAt time.Time
	load     loader.Loader[*loaded]
	feed     Feed

	mu    sync.Mutex // guards gen and queue, which the feed's goroutine writes
	gen   uint64
	queue []live.Update
}

// item is the compare of symbol sym, or nil.
func (c *compareState) item(sym string) *cmpItem {
	for _, it := range c.items {
		if it.sym == sym {
			return it
		}
	}
	return nil
}

// busy is whether a load or a page of the compares is in flight or untaken.
func (c *compareState) busy() bool {
	if c.paging != nil {
		return true
	}
	for _, it := range c.items {
		if it.load.Busy() {
			return true
		}
	}
	return false
}

// compareKey is what the chart's compares are loaded for now.
func (s *Shell) compareKey() cmpKey {
	return cmpKey{symbol: s.shown.Symbol, tf: s.shown.TF, bars: s.askedBars}
}

// syncCompares shows the compares that the view has: a symbol that is new loads, one that is gone stops with
// its feed, and all of them load again when the chart's symbol, interval or number of bars isn't what they
// were loaded for. It runs in syncSlot after the chart's own load was asked for.
func (s *Shell) syncCompares(old view, first bool) {
	cs, v := &s.compare, s.shown
	key := s.compareKey()
	changed := first || !slices.Equal(v.Compares, old.Compares) || !reflect.DeepEqual(v.CompareOpts, old.CompareOpts)
	for _, it := range slices.Clone(cs.items) {
		if !slices.Contains(v.Compares, it.sym) {
			s.dropCompare(it)
			changed = true
		}
	}
	for _, sym := range v.Compares {
		it := cs.item(sym)
		switch {
		case it == nil:
			it = &cmpItem{sym: sym}
			it.load.Timeout, it.load.Wake = loadTimeout, s.cfg.Wake
			cs.items = append(cs.items, it)
			it.key = key
			s.startCompareLoad(it)
			changed = true
		case it.key != key:
			s.resetCompare(it)
			it.key = key
			s.startCompareLoad(it)
			changed = true
		}
	}
	if changed {
		s.showCompares()
	}
}

// dropCompare forgets a compare: its load, its page and its feed stop.
func (s *Shell) dropCompare(it *cmpItem) {
	cs := &s.compare
	s.resetCompare(it)
	cs.items = slices.DeleteFunc(cs.items, func(x *cmpItem) bool { return x == it })
}

// resetCompare stops what an item has under way and forgets its bars.
func (s *Shell) resetCompare(it *cmpItem) {
	cs := &s.compare
	s.queue.dropCompare(s.slot, it.sym)
	it.load.Stop()
	s.stopCompareFeed(it)
	if cs.paging == it {
		cs.older.stop()
		cs.paging = nil
	}
	it.bars, it.given, it.err, it.loaded, it.exhausted, it.provider, it.older, it.refreshing = nil, nil, nil, false, false, "", "", false
}

// startCompareLoad asks the queue for the item's bars on its key's interval, as many as the chart asked for.
func (s *Shell) startCompareLoad(it *cmpItem) {
	it.err, it.loaded, it.refreshing = nil, false, false
	s.queueCompareLoad(it)
}

// refreshCompare loads a compare that has bars again, which its tab shown again or bars found missing ask for.
// The bars, the feed and the compare's state stay as they are until the new bars come; a refresh that fails, or
// brings no bars, is logged and changes nothing: the line stays, and a gap tries again after reloadEvery, or the
// next show does.
func (s *Shell) refreshCompare(it *cmpItem) {
	it.refreshing = true
	s.queueCompareLoad(it)
}

// queueCompareLoad asks the queue for the item's load.
func (s *Shell) queueCompareLoad(it *cmpItem) {
	sl, q := s.slot, &s.queue
	sym, tf, bars := it.sym, it.key.tf, it.key.bars
	if bars <= 0 {
		bars = defaultBars
	}
	it.load.Stop()
	it.opts = s.optsFor(sym, tf)
	q.wantCompare(s, sl, sym, func() {
		it.load.Start(sym+" "+tf, func(ctx context.Context) (*loaded, error) {
			defer q.done()
			l, err := s.fetch(ctx, sym, tf, bars, true)
			if l != nil {
				l.slot = sl.id
			}
			return l, err
		})
	})
}

// retryCompares loads the compares whose load failed again, with the chart's own retry or load.
func (s *Shell) retryCompares() {
	cs := &s.compare
	for _, it := range cs.items {
		if it.err != nil && !it.load.Busy() { // each failed compare, whatever else waits in the queue
			it.key = s.compareKey()
			s.startCompareLoad(it)
			s.showCompares()
		}
	}
}

// pauseCompareFeeds stops the feeds of the slot's compares, for a tab that is hidden (SetHidden): the compare
// that had one is marked, so that it starts again, and loads its bars again, when the tab is shown.
func (s *Shell) pauseCompareFeeds() {
	for _, it := range s.compare.items {
		if it.feed != nil {
			s.stopCompareFeed(it)
			it.resume = true
		}
	}
}

// resumeCompares starts the feeds that pauseCompareFeeds stopped, and loads those compares again under what the
// chart shows: their bars are as old as the tab was hidden long. A compare with a load under way gets its feed
// from that load.
func (s *Shell) resumeCompares() {
	for _, it := range s.compare.items {
		if !it.resume {
			continue
		}
		it.resume = false
		if !it.loaded || it.feed != nil || it.load.Busy() {
			continue
		}
		s.startCompareFeed(it)
		s.refreshCompare(it)
	}
}

// stopCompares stops every compare of the slot: its loads, its pages and its feeds.
func (s *Shell) stopCompares() {
	cs := &s.compare
	for _, it := range cs.items {
		it.load.Stop()
		s.stopCompareFeed(it)
	}
	if cs.older != nil {
		cs.older.stop()
	}
	cs.paging = nil
}

// startCompareFeed asks Data for a feed that keeps the item's last bar up to date.
func (s *Shell) startCompareFeed(it *cmpItem) {
	s.stopCompareFeed(it)
	it.mu.Lock()
	it.gen++
	gen := it.gen
	it.queue = nil
	it.mu.Unlock()
	wake := s.cfg.Wake
	out := func(u live.Update) {
		it.mu.Lock()
		if it.gen != gen {
			it.mu.Unlock()
			return
		}
		first := len(it.queue) == 0
		it.queue = addUpdate(it.queue, u)
		it.mu.Unlock()
		if first {
			wake()
		}
	}
	if f := s.liveFeed(it.sym, it.provider, it.key.tf, out); f != nil {
		it.feed = f
	}
}

// stopCompareFeed stops an item's feed and forgets what it brought. Stop is called without the item's lock,
// which the feed's callback takes.
func (s *Shell) stopCompareFeed(it *cmpItem) {
	if it.feed != nil {
		it.feed.Stop()
		it.feed = nil
	}
	it.mu.Lock()
	it.gen++
	it.queue = nil
	it.mu.Unlock()
	it.missing, it.during = nil, nil
}

// applyCompares takes what the compares' loads, pages and feeds brought since the last frame and gives the
// chart the series when that changed them. Nothing live is shown while the chart replays: the bars after the
// moment aren't there yet, and a compare is cut with its chart.
func (s *Shell) applyCompares(gtx layout.Context) {
	cs := &s.compare
	if len(cs.items) == 0 {
		return
	}
	changed := false
	var landed []*cmpItem // the compares that a refresh has just brought bars for
	var again []*cmpItem  // those of them whose feed starts again, as the chart's does (applyLive)
	for _, it := range cs.items {
		r, ok := it.load.Take()
		if !ok || r.Label != it.sym+" "+it.key.tf {
			continue
		}
		refresh := it.refreshing && it.loaded
		it.refreshing = false
		if refresh && r.Err == nil && len(r.Val.data.Bars) == 0 {
			r.Err = errors.New("no bars came")
		}
		if r.Err != nil && refresh {
			logf("compare %s on %s wasn't loaded again: %v", it.sym, it.key.tf, r.Err)
			// What came during it is on the bars that stay.
			it.during = nil
			if it.feed == nil && len(it.bars) > 0 { // a hidden tab stopped it, and the refresh was to start it again
				s.startCompareFeed(it)
			}
			continue
		}
		changed = true
		if r.Err != nil {
			it.err = r.Err
			logf("compare %s on %s: %v", it.sym, it.key.tf, r.Err)
			continue
		}
		l := r.Val
		if cs.paging == it {
			// The page on its way ends at the first of the bars that go: the new ones are paged on their own.
			cs.older.stop()
			cs.paging = nil
		}
		if refresh {
			landed = append(landed, it)
		}
		other := it.provider != l.data.Provider && it.feed != nil
		if it.moved && !other && it.feed != nil {
			again = append(again, it)
		}
		older := l.data.Provider
		if refresh {
			var joined bool
			if l.data.Bars, joined = keepOlderOf(it.sym, it.key.tf, it.provider, l.data.Provider, it.bars, l.data.Bars); joined {
				older = it.older
			}
		}
		it.older = older
		it.bars, it.given, it.provider, it.err, it.loaded, it.moved = l.data.Bars, nil, l.data.Provider, nil, true, false
		if other {
			// Another source answered than the one whose bars the compare had: its feed starts again for
			// that one, and what the old one brought has no place on these bars (applyLive).
			s.startCompareFeed(it)
			refresh = false
		}
		it.exhausted = l.reached || len(l.data.Bars) == 0
		if l.dropped > 0 {
			logf("%s on %s: %d bars without a price were left out", it.sym, it.key.tf, l.dropped)
		}
		if len(it.bars) > 0 && it.feed == nil {
			s.startCompareFeed(it)
		}
	}
	for _, it := range cs.items {
		if s.mergeCompareLive(gtx, it, slices.Contains(landed, it)) {
			changed = true
		}
	}
	for _, it := range again {
		if len(it.missing) == 0 {
			s.startCompareFeed(it)
		} else {
			it.moved = true // after the refresh that the missing bars ask for
		}
	}
	if s.pageCompares(gtx) {
		changed = true
	}
	if changed {
		s.showCompares()
	}
}

// mergeCompareLive puts what the item's feed brought on its bars: the last bar for each time replaces the
// bar of that time, and a bar after the last is added. It reports whether a bar changed. This goes on while the
// chart replays: the chart shows only the compare's values at its own display bars, which end at the cut, so
// nothing after the moment shows, and the bars are there when the replay ends. A bar more than a step after the
// last one, or a poll that doesn't reach back to it, says that bars are missing: the compare loads again, at
// most every reloadEvery, as the chart does (liveBars), and what came from there on waits for it. landed is
// whether a refresh has just brought the item's bars: what came while it was under way goes on them, as on the
// chart's.
func (s *Shell) mergeCompareLive(gtx layout.Context, it *cmpItem, landed bool) bool {
	it.mu.Lock()
	queue := it.queue
	it.queue = nil
	it.mu.Unlock()
	if landed {
		queue = slices.Concat(it.during, it.missing, queue)
		it.during, it.missing = nil, nil
	}
	if !it.loaded || len(it.bars) == 0 || len(queue) == 0 && len(it.missing) == 0 && !it.moved {
		return false
	}
	from := settledBefore(it.bars, landed)
	tf, tfErr := series.ParseTf(it.key.tf)
	changed := false
	for _, u := range queue {
		if u.Gap && len(u.Bars) == 0 {
			it.moved = true // the feed was down and its last bars didn't come
			continue
		}
		if u.Poll && u.Source != "" && u.Source != it.provider {
			if !it.moved {
				logf("compare %s on %s: %s answers now, where %s served it; loading the compare again", it.sym, it.key.tf, u.Source, it.provider)
			}
			it.moved = true
			continue
		}
		kept, _ := cleanBars(slices.Clone(u.Bars))
		if len(kept) == 0 {
			continue
		}
		kept = s.adjustLive(it.sym, it.key.tf, kept) // as its load's bars are (adj.go)
		last := it.bars[len(it.bars)-1].Time
		// What ends at the last bar or before it isn't after the gap.
		missing := len(it.missing) > 0 && kept[len(kept)-1].Time > last
		if !missing && tfErr == nil && gap(u.Poll, u.Bars[0].Time, kept, last, tf) {
			logf("%s on %s: bars are missing after %s UTC, loading the compare again", it.sym, it.key.tf,
				time.Unix(last, 0).UTC().Format(time.DateTime))
			missing = true
		}
		if missing {
			it.missing = addUpdate(it.missing, u)
			continue
		}
		if it.refreshing {
			it.during = addUpdate(it.during, u)
		}
		for _, b := range kept {
			if b.Time < from {
				continue
			}
			k, ok := slices.BinarySearchFunc(it.bars, b.Time, func(c series.Candle, t int64) int {
				switch {
				case c.Time < t:
					return -1
				case c.Time > t:
					return 1
				}
				return 0
			})
			switch {
			case ok && it.bars[k] == b:
			case ok:
				it.bars[k], changed = b, true
				it.given = nil
			default:
				it.bars = slices.Insert(it.bars, k, b)
				changed, it.given = true, nil
			}
		}
	}
	if (len(it.missing) > 0 || it.moved) && !it.refreshing {
		if due := it.reloadAt.Add(reloadEvery); !it.reloadAt.IsZero() && gtx.Now.Before(due) {
			gtx.Execute(op.InvalidateCmd{At: due})
		} else {
			it.reloadAt = gtx.Now
			s.refreshCompare(it)
		}
	}
	return changed
}

// pageCompares asks for the bars before the first of a compare that doesn't reach the chart's first bar, one
// page at a time, and puts a page that arrived before its bars. It reports whether bars were added. A symbol
// whose source has no older bars is marked, and isn't asked again.
func (s *Shell) pageCompares(gtx layout.Context) bool {
	cs := &s.compare
	if cs.older == nil {
		cs.older = newOlderBars(s.cfg.Wake)
	}
	added := false
	if p, err, ok := cs.older.take(); ok {
		it := cs.paging
		cs.paging = nil
		if it != nil && p.series == it.sym+"\x00"+it.key.tf {
			switch {
			case errors.Is(err, ErrNoHistory):
				it.exhausted = true
			case err != nil:
				logf("compare %s: older bars: %v", it.sym, err)
			case len(it.bars) == 0 || p.end != it.bars[0].Time:
				// It doesn't end where the bars start now: joined, it would leave a hole. It is asked again below,
				// also when its source had nothing older than what is dropped here.
				delete(cs.older.ranOut, p.series)
			case it.older != "" && p.provider != "" && p.provider != it.older:
				it.exhausted = true // another source's bars aren't a continuation
			default:
				page, _ := cleanBars(slices.Clone(p.bars))
				if len(page) == 0 {
					it.exhausted = true
				} else {
					it.bars, it.given = joinOlder(page, it.bars), nil
					added = true
				}
				if p.exhausted {
					it.exhausted = true
				}
			}
		}
	}
	d := s.chart.Data()
	if cs.paging != nil || d == nil || len(d.Bars) == 0 {
		return added
	}
	first := d.Bars[0].Time
	for _, it := range cs.items {
		if !it.loaded || it.exhausted || len(it.bars) == 0 || it.bars[0].Time <= first {
			continue
		}
		step := int64(1)
		if t, err := series.ParseTf(it.key.tf); err == nil && t.Seconds > 0 {
			step = t.Seconds
		}
		n := min(max(int((it.bars[0].Time-first)/step)+2, 100), olderMaxBars)
		end := it.bars[0].Time
		ser := it.sym + "\x00" + it.key.tf
		if cs.older.ask(s.bars(), it.sym, it.key.tf, end, n) {
			cs.paging = it
			break
		}
		if at, ok := cs.older.ranOut[ser]; ok && end <= at {
			it.exhausted = true
		} else if w, ok := cs.older.waits[ser]; ok {
			gtx.Execute(op.InvalidateCmd{At: w.until}) // after its backoff
		}
	}
	return added
}

// showCompares gives the chart the series of the view's compares, in the order added: each with its bars, its
// colour (its option's, or the loop's by its place for one that the browser added), its width, its scale, whether
// it is hidden, and why its load failed.
func (s *Shell) showCompares() {
	cs, v := &s.compare, s.shown
	if len(v.Compares) == 0 && len(s.chart.Compares()) == 0 {
		return
	}
	out := make([]chart.CompareSeries, 0, len(v.Compares))
	for i, sym := range v.Compares {
		o := v.CompareOpts[sym]
		c := chart.CompareSeries{Symbol: sym}
		col := compareColor(i)
		if o.Color != nil {
			col = *o.Color
		}
		c.Color, _ = cssColor(col)
		if c.Color == (color.NRGBA{}) {
			c.Color, _ = cssColor(compareColor(i))
		}
		if o.Width != nil {
			c.Width = float32(*o.Width)
		}
		if o.Scale != nil {
			c.Scale = scaleOf(*o.Scale)
		}
		c.Hidden = o.Hidden != nil && *o.Hidden
		if it := cs.item(sym); it != nil {
			if it.given == nil && len(it.bars) > 0 {
				it.given = slices.Clone(it.bars) // the chart takes them; one that didn't change keeps its copy
			}
			c.Bars = it.given
			if it.err != nil {
				c.Err = it.err.Error()
			}
		}
		out = append(out, c)
	}
	cs.ver++
	s.chart.SetCompares(out, cs.ver)
}
