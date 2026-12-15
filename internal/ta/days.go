package ta

import (
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/sessions"
)

// On is what a calculation is told of its bars beside them. The zero On says nothing.
type On struct {
	// Symbol is whose bars they are, by its id ("US:AAPL"): the exchange's trading days are the days that VWAP,
	// pivots and the rest begin anew with. Without one, and for a symbol without hours (an imported file, a
	// spread, a feed of one's own), they are UTC's.
	Symbol string
	// Tf is the interval of the bars, "4h" for one: the chart's also where the chart draws Renko or another type
	// made from its bars. A Tf that can't be read counts as none.
	Tf string
	// Step is the interval in seconds, for who has it so. It goes before Tf.
	Step int64
}

// step is the interval in seconds, 0 when it isn't known.
func (o On) step() int64 {
	if o.Step > 0 {
		return o.Step
	}
	t, _ := series.ParseTf(o.Tf)
	return t.Seconds
}

// barDays gives the bars of a calculation, in their order, the trade date each is in. It asks the exchange once for
// a day and not for each bar.
type barDays struct {
	ex   sessions.Exchange
	utc  bool // the days are UTC's
	step int64

	from, until int64 // the times cur is known to be right for
	cur         barDay

	n, key int64 // the last date's period (period)
	has    bool
}

// barDay is a trade date as a number, the days since 1970, and the regular session in it. open and close are 0 when
// the date isn't one of the exchange's, or is a UTC day.
type barDay struct{ n, start, open, close int64 }

func daysOf(bars []series.Candle, on On) *barDays {
	d := &barDays{ex: sessions.For(on.Symbol), step: on.step()}
	d.utc = !d.ex.HasHours() || d.ex.ID() == "CRYPTO"
	if !d.utc && d.step == 0 {
		d.step = barStep(bars)
	}
	return d
}

// at is the trade date of a bar that opens at t.
//
// A daily or longer bar has its date as UTC midnight already. Any other bar is in the day its opening is in; one
// that opens while the market is shut and goes on past the next opening is in the day that then begins: NSE's 4h
// bar of 00:00 UTC has the prices from 03:45. A bar that comes when the tables say that the market is shut all
// through it, as in a special session they don't have, is in the date its clock says.
//
// A day the tables don't cover goes by the regular week, whose days are right but for a special session (which the
// rule above has) and a futures holiday, which TradingView joins with the day after it.
func (d *barDays) at(t int64) barDay {
	if d.utc || d.step >= 86400 && t%86400 == 0 {
		return barDay{n: floorDiv64(t, 86400)}
	}
	if t >= d.from && t < d.until {
		return d.cur
	}
	x, ok := d.ex.DayAt(time.Unix(t, 0))
	if !ok {
		return barDay{n: floorDiv64(t, 86400)}
	}
	if t < x.End.Unix() {
		return d.keep(x)
	}
	if d.step > 1 && d.step < 86400 {
		if next, ok := d.ex.DayAt(time.Unix(t+d.step-1, 0)); ok && next.Start.Unix() > t {
			return d.keep(next)
		}
	}
	if own := d.ex.ClockDate(time.Unix(t, 0)); own != x.Date {
		return barDay{n: dateNum(own)}
	}
	return numbered(x)
}

// keep has cur be x, for every bar inside it.
func (d *barDays) keep(x sessions.Day) barDay {
	d.from, d.until, d.cur = x.Start.Unix(), x.End.Unix(), numbered(x)
	return d.cur
}

func numbered(x sessions.Day) barDay {
	return barDay{dateNum(x.Date), x.Start.Unix(), x.Open.Unix(), x.Close.Unix()}
}

// dateNum is a date, "2026-12-15", as the days since 1970.
func dateNum(date string) int64 {
	t, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return 0
	}
	return t.Unix() / 86400
}

// period is the period the bar at t is in, as a number (periodNum).
func (d *barDays) period(t int64, per string) int64 { return d.periodOf(d.at(t).n, per) }

func (d *barDays) periodOf(n int64, per string) int64 {
	if !d.has || n != d.n {
		d.n, d.key, d.has = n, periodNum(n*86400, per), true
	}
	return d.key
}

// opens is whether a bar at t is the first its period has: whether the bars of the period are all there when the
// history starts with it. The regular session's first bar counts, as most sources have no bars before it.
func (d *barDays) opens(t int64, per string) bool {
	x := d.at(t)
	before := x.n - 1
	if x.start == 0 {
		if t%86400 != 0 {
			return false
		}
	} else {
		p, ok := d.ex.DayAt(time.Unix(x.start-1, 0))
		if !ok || t > x.open {
			return false
		}
		before = dateNum(p.Date)
	}
	return periodNum(before*86400, per) != periodNum(x.n*86400, per)
}

// regular is whether a bar at t has prices of the regular session. Only bars before and after one, on an exchange
// with pre- and post-market trading, have none.
func (d *barDays) regular(t int64) bool {
	x := d.at(t)
	if x.open == 0 || !d.ex.ExtendedHours() {
		return true
	}
	return t+max(d.step, 1) > x.open && t < x.close
}

// TradeDay is where a trade date begins among bars: those from From on, up to the next one's, are in Date. Open and
// Close are the regular session, on an exchange that has one before and one after it.
type TradeDay struct {
	From  int64  `json:"from"`
	Date  string `json:"date"`
	Open  int64  `json:"open,omitempty"`
	Close int64  `json:"close,omitempty"`
}

// daysAhead is how far past the newest bar TradeDays goes, for the bars a page adds as they come.
const daysAhead = 60

// TradeDays is the trade dates of bars, for the classic page, whose JavaScript has no exchange hours: what
// barDays.at gives each bar, written down once a day. The dates of the next two months follow. The date before the
// first one is there too, from before the first bar, when that bar opens its day (opens goes by it).
//
// It is nil when the days are UTC's, which the page works out itself: for crypto, for a symbol without hours, and
// for daily and longer bars.
func TradeDays(bars []series.Candle, on On) []TradeDay {
	d := daysOf(bars, on)
	if d.utc || len(bars) == 0 {
		return nil
	}
	var out []TradeDay
	add := func(from int64, x barDay) {
		e := TradeDay{From: from, Date: dateText(x.n)}
		if d.ex.ExtendedHours() {
			e.Open, e.Close = x.open, x.close
		}
		out = append(out, e)
	}
	own := false
	for i, b := range bars {
		x := d.at(b.Time)
		if i == 0 && x.start != 0 && b.Time <= x.open {
			if p, ok := d.ex.DayAt(time.Unix(x.start-1, 0)); ok {
				add(min(p.Start.Unix(), b.Time-1), numbered(p))
			}
		}
		if i == 0 || len(out) == 0 || out[len(out)-1].Date != dateText(x.n) {
			add(b.Time, x)
		}
		own = own || x.start != 0
	}
	if !own {
		return nil // every bar has its date
	}
	last := bars[len(bars)-1].Time
	x, ok := d.ex.DayAt(time.Unix(last, 0))
	for ok && x.Start.Unix() < last+daysAhead*86400 {
		next, found := nextDay(d.ex, x)
		if !found {
			break
		}
		// The first bar that at would give it: one that opens with it, or before it with the market shut.
		if from := max(x.End.Unix(), next.Start.Unix()-d.step+1); from > last {
			add(from, numbered(next))
		}
		x = next
	}
	return out
}

// nextDay is the trade date after x.
func nextDay(ex sessions.Exchange, x sessions.Day) (sessions.Day, bool) {
	for h := range 14 * 24 {
		if y, ok := ex.DayAt(x.End.Add(time.Duration(h) * time.Hour)); ok && y.Start.After(x.Start) {
			return y, true
		}
	}
	return sessions.Day{}, false
}

func dateText(n int64) string { return time.Unix(n*86400, 0).UTC().Format(time.DateOnly) }

// CloseOf is when a daily, weekly or monthly bar of a symbol that opens at open and whose interval ends at end has
// its last price: the close of the last session in it (sessions.LastClose), where that is known.
func CloseOf(symbol string, open, end int64) (int64, bool) {
	if open%86400 != 0 || end-open < 86400 {
		return 0, false
	}
	at, ok := sessions.For(symbol).LastClose(time.Unix(open, 0), time.Unix(end, 0))
	if !ok || at.Unix() <= open {
		return 0, false
	}
	return at.Unix(), true
}

// Closes is CloseOf each of bars, 0 where it isn't known, for the classic page. It is nil for bars shorter than a
// day, and when none is known.
func Closes(bars []series.Candle, on On) []int64 {
	tf, err := series.ParseTf(on.Tf)
	if err != nil || tf.Seconds < 86400 {
		return nil
	}
	out, any := make([]int64, len(bars)), false
	for i, b := range bars {
		end := series.BarEnd(b.Time, tf)
		if i+1 < len(bars) {
			end = min(end, bars[i+1].Time)
		}
		if at, ok := CloseOf(on.Symbol, b.Time, end); ok {
			out[i], any = at, true
		}
	}
	if !any {
		return nil
	}
	return out
}
