package shell

import (
	"context"
	"errors"
	"strconv"
	"time"

	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/series"
)

// olderTimeout is how long a page of older bars may take: a deep page on a source of 1,000 bars a request
// is tens of requests.
const olderTimeout = 2 * time.Minute

// olderPage is what one request for older bars brought: its bars, whether the source has nothing older
// (Reached or ErrNoHistory), and the source that served it, which a caller compares with its chart's to
// refuse a page from another one.
type olderPage struct {
	bars      []series.Candle
	exhausted bool
	provider  string
}

// olderBars fetches pages of bars before a time on its own goroutine, one at a time. Replay (PR 7) and
// compare (PR 8) hold one each per chart. It knows nothing of the shell, so that a chart's slot can hold it.
// Its methods are called from the window's goroutine.
type olderBars struct {
	load loader.Loader[olderPage]
	// asked is the request in flight or whose page hasn't been taken: symbol, tf, end and n.
	asked string
}

// newOlderBars is an olderBars that calls wake when a page has arrived, typically the window's Invalidate.
func newOlderBars(wake func()) *olderBars {
	o := &olderBars{}
	o.load.Timeout, o.load.Wake = olderTimeout, wake
	return o
}

// ask starts fetching up to n bars of symbol on tf before end, unless the same is in flight or waiting to be
// taken. Any other ask drops the one in flight, a new one for another symbol or tf among them.
func (o *olderBars) ask(d Data, symbol, tf string, end int64, n int) {
	key := symbol + "\x00" + tf + "\x00" + strconv.FormatInt(end, 10) + "\x00" + strconv.Itoa(n)
	if key == o.asked && o.load.Busy() {
		return
	}
	o.asked = key
	o.load.Start(key, func(ctx context.Context) (olderPage, error) {
		ch, err := d.CandlesBefore(ctx, symbol, tf, end, n)
		if errors.Is(err, ErrNoHistory) {
			return olderPage{exhausted: true}, err
		}
		if err != nil {
			return olderPage{}, err
		}
		return olderPage{bars: ch.Candles, exhausted: ch.Reached, provider: ch.Provider}, nil
	})
}

// take is the page that arrived since the last call and its error. ok is false when nothing arrived. Each
// page is taken once.
func (o *olderBars) take() (p olderPage, err error, ok bool) {
	r, ok := o.load.Take()
	if !ok {
		return olderPage{}, nil, false
	}
	return r.Val, r.Err, true
}

// stop cancels the request in flight and drops any page that wasn't taken.
func (o *olderBars) stop() {
	o.load.Stop()
	o.asked = ""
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
