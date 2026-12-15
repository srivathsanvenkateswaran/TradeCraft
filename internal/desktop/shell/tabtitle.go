package shell

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/series"
)

// TabTitle is what a desktop tab shows of its chart besides the layout's name: the symbol, and, once there is a
// price, the price, the day's change in percent and its direction (-1 down, 1 up, 0 none), each written as the
// page's title writes them. The desktop asks for the quotes of every tab's symbol itself, so that a tab in the
// background has a current price too (cmd/tradecraft-desktop, tabquotes.go).
type TabTitle struct {
	Symbol, Price, Change string
	Dir                   int
}

// TabSymbol is a symbol as a tab and the page's title name it: its ticker without the exchange, and a spread's
// legs joined.
func TabSymbol(symbol string) string { return ticker(symbol) }

// QuoteTab is the tab's parts for a quote of symbol, and false for one that has no price: a symbol that can't
// be quoted shows none. The price is the watchlist's text of it (priceText), so that the tab, the watchlist and the title agree.
func QuoteTab(symbol string, q Quote) (TabTitle, bool) {
	p := TabTitle{Symbol: ticker(symbol)}
	if q.Err != "" || math.IsNaN(q.Price) || math.IsInf(q.Price, 0) {
		return p, false
	}
	p.Price = signed(priceText(symbol, q.Price)) // the watchlist's text of it
	if pct := math.Round(q.ChangePct*100) / 100; !math.IsNaN(pct) && !math.IsInf(pct, 0) {
		p.Change = strconv.FormatFloat(math.Abs(pct), 'f', -1, 64) + "%"
		switch {
		case pct > 0:
			p.Dir = 1
		case pct < 0:
			p.Dir = -1
		}
	}
	return p, true
}

// TabReplayPrice is the close of the bar the active chart's replay is cut at, written as a tab writes a price,
// and whether the active chart replays. A tab shows it with no change, in place of the live quote, so that it
// never shows what is after the replay's moment. It may be called from any goroutine; the shell updates it in
// every frame.
func (s *Shell) TabReplayPrice() (string, bool) {
	p := s.tabReplay.Load()
	if p == nil {
		return "", false
	}
	return *p, true
}

// InReplay is whether the shell is in a replay, from the moment it is made: a saved replay that is still loading
// counts. It is for the desktop's strip, which is drawn before the shell.
func (s *Shell) InReplay() bool { return s.inReplay.Load() }

// publishTabReplay sets what TabReplayPrice answers, and asks for a frame when it changed, which draws the
// strip with it.
func (s *Shell) publishTabReplay() bool {
	var next *string
	if s.active < len(s.slots) {
		if sl := s.slots[s.active]; s.replaying(sl) {
			if c, ok := replayClose(sl); ok {
				text := signed(scale.Conv{Fixed: true, Decimals: sl.chart.Decimals()}.PriceLabel(c)) // as the chart writes it
				next = &text
			}
		}
	}
	was := s.tabReplay.Load()
	if (was == nil) == (next == nil) && (was == nil || *was == *next) {
		return false
	}
	s.tabReplay.Store(next)
	return true
}

// replayClose is the close of the last bar slot sl shows in its replay: the forming bar's, or the last bar that
// opened up to the cut.
func replayClose(sl *slot) (float64, bool) {
	r, ok := sl.chart.Replay()
	d := sl.chart.Data()
	if !ok || d == nil {
		return 0, false
	}
	if r.Forming != nil {
		return r.Forming.Close, true
	}
	k, found := slices.BinarySearchFunc(d.Bars, r.End, func(b series.Candle, t int64) int { return cmp.Compare(b.Time, t) })
	if found {
		k++
	}
	if k == 0 {
		return 0, false
	}
	return d.Bars[k-1].Close, true
}
