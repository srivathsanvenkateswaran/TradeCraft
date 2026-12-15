package shell

import (
	"context"
	"errors"
	"math"
	"strconv"
	"time"

	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// olderTimeout is how long a page of older bars may take: a deep page on a source of 1,000 bars a request
// is tens of requests.
const olderTimeout = 2 * time.Minute

// olderMaxBars is the most bars one page asks for: 5 requests to Binance or Bybit, where 50,000 one-minute
// bars would be 50.
const olderMaxBars = 5000

// olderBackoff is how long the same symbol and interval wait after an error before they are asked again,
// doubling each time up to olderMaxBackoff. There is no limiter per source yet (the data design's), so this
// keeps a caller that asks on every frame from asking a failing source on every frame.
const (
	olderBackoff    = 2 * time.Second
	olderMaxBackoff = time.Minute
)

// olderPage is what one request for older bars brought: its bars, whether the source has nothing older
// (Reached or ErrNoHistory), and the source that served it, which a caller compares with its chart's to
// refuse a page from another one.
type olderPage struct {
	bars      []series.Candle
	exhausted bool
	provider  string
	late      int64 // series.Chart.Late of bars

	series string // the symbol and interval it was for
	end    int64  // and the end it was asked before
}

// olderWait is when a symbol and interval that failed may be asked again, and how long the next failure waits.
type olderWait struct {
	until time.Time
	next  time.Duration
}

// olderBars fetches pages of bars before a time on its own goroutine, one at a time. Replay (PR 7) and
// compare (PR 8) hold one each per chart. It knows nothing of the shell, so that a chart's slot can hold it.
// Its methods are called from the window's goroutine.
//
// It remembers what it learned from the pages taken: a symbol and interval that failed wait before they are
// asked again (olderBackoff), and one whose source ran out isn't asked for bars before the end of the page
// that said so, as everything there was came in that page and the ones before it. An ask it refuses does
// nothing: no request, no page, no wake.
//
// What it remembers is only true of the chart it was learned for. Its holder calls stop when that chart is
// loaded again or changes symbol or interval: replay (PR 7) when a replay starts, ends or its chart reloads,
// and compare (PR 8) when a compare symbol is removed or the chart under it reloads. A CSV imported again
// with older rows, a key added or removed in data/feeds.json, or a source's quiet spell taken for its start
// is then asked about afresh.
type olderBars struct {
	load loader.Loader[olderPage]
	now  func() time.Time
	// asked is the request in flight or whose page hasn't been taken: symbol, tf, end and n.
	asked string
	// waits are the symbols and intervals that failed; ranOut the end of the page after which each that ran
	// out has nothing older (the largest int64 for ErrNoHistory).
	waits  map[string]olderWait
	ranOut map[string]int64
}

// newOlderBars is an olderBars that calls wake when a page has arrived, typically the window's Invalidate.
func newOlderBars(wake func()) *olderBars {
	o := &olderBars{now: time.Now, waits: map[string]olderWait{}, ranOut: map[string]int64{}}
	o.load.Timeout, o.load.Wake = olderTimeout, wake
	return o
}

// ask starts fetching up to n bars (at most olderMaxBars) of symbol on tf before end, unless the same is in
// flight or waiting to be taken, the symbol and tf are waiting after an error, or they ran out at or after
// end. Any other ask drops the one in flight, a new one for another symbol or tf among them. It reports whether
// the page is under way: started now, or the same one in flight; false for an ask it refused.
func (o *olderBars) ask(d Data, symbol, tf string, end int64, n int) bool {
	n = min(n, olderMaxBars)
	ser := symbol + "\x00" + tf
	key := ser + "\x00" + strconv.FormatInt(end, 10) + "\x00" + strconv.Itoa(n)
	if key == o.asked && o.load.Busy() {
		return true
	}
	if w, ok := o.waits[ser]; ok && o.now().Before(w.until) {
		return false
	}
	if at, ok := o.ranOut[ser]; ok && end <= at {
		return false
	}
	o.asked = key
	o.load.Start(key, func(ctx context.Context) (olderPage, error) {
		p := olderPage{series: ser, end: end}
		ch, err := d.CandlesBefore(ctx, symbol, tf, end, n)
		if errors.Is(err, ErrNoHistory) {
			p.exhausted = true
			return p, err
		}
		if err != nil {
			return p, err
		}
		p.bars, p.exhausted, p.provider, p.late = ch.Candles, ch.Reached, ch.Provider, ch.Late
		return p, nil
	})
	return true
}

// take is the page that arrived since the last call and its error. ok is false when nothing arrived. Each
// page is taken once.
func (o *olderBars) take() (p olderPage, err error, ok bool) {
	r, ok := o.load.Take()
	if !ok {
		return olderPage{}, nil, false
	}
	p, err = r.Val, r.Err
	switch {
	case errors.Is(err, ErrNoHistory):
		o.ranOut[p.series] = math.MaxInt64
	case err != nil:
		wait := olderBackoff
		if w, ok := o.waits[p.series]; ok {
			wait = w.next
		}
		o.waits[p.series] = olderWait{until: o.now().Add(wait), next: min(2*wait, olderMaxBackoff)}
	default:
		delete(o.waits, p.series)
		if p.exhausted {
			o.ranOut[p.series] = max(o.ranOut[p.series], p.end)
		}
	}
	return p, err, true
}

// stop cancels the request in flight, drops any page that wasn't taken, and forgets what it learned.
func (o *olderBars) stop() {
	o.load.Stop()
	o.asked = ""
	clear(o.waits)
	clear(o.ranOut)
}

// joinOlder puts older before have without a repeat: a bar of older whose time is have[0]'s or later is
// dropped. Both are ascending. The result is a new slice.
func joinOlder(older, have []series.Candle) []series.Candle {
	if len(have) > 0 {
		i := len(older)
		for i > 0 && older[i-1].Time >= have[0].Time {
			i--
		}
		older = older[:i]
	}
	out := make([]series.Candle, 0, len(older)+len(have))
	return append(append(out, older...), have...)
}
