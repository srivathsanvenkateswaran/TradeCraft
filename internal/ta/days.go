package ta

import (
	"sync"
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

// barDay is a trade date as a number, the days since 1970, the whole of the day in it and its regular session. All
// but n are 0 when the date isn't one of the exchange's, or is a UTC day.
type barDay struct{ n, start, end, open, close int64 }

// askDay is the exchange's DayAt; a test counts the questions.
var askDay = sessions.Exchange.DayAt

// dayKey is a trade date of an exchange.
type dayKey struct {
	ex string
	n  int64
}

// knownDays has the days that were asked for, for every calculation after: a chart has many that go by them, and
// DayAt costs about a microsecond. A day never changes, as the tables are in the code. It is emptied at maxDays,
// which is more than a century of every exchange.
var knownDays = struct {
	sync.RWMutex
	m map[dayKey]barDay
}{m: map[dayKey]barDay{}}

const maxDays = 300_000

// dayAt is the exchange's DayAt.
func dayAt(ex sessions.Exchange, t int64) (barDay, bool) {
	id, n := ex.ID(), floorDiv64(t, 86400)
	knownDays.RLock()
	for _, k := range [3]int64{n, n + 1, n - 1} { // a day begins the evening before, or ends past midnight
		if x, ok := knownDays.m[dayKey{id, k}]; ok && t >= x.start && t < x.end {
			knownDays.RUnlock()
			return x, true
		}
	}
	knownDays.RUnlock()
	d, ok := askDay(ex, time.Unix(t, 0))
	if !ok {
		return barDay{}, false
	}
	x := barDay{dateNum(d.Date), d.Start.Unix(), d.End.Unix(), d.Open.Unix(), d.Close.Unix()}
	knownDays.Lock()
	if len(knownDays.m) >= maxDays {
		clear(knownDays.m)
	}
	knownDays.m[dayKey{id, x.n}] = x
	knownDays.Unlock()
	return x, true
}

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
// through it, as in a stock exchange's special session they don't have, is in the date its clock says. Where days
// begin the evening before, such a bar comes after the week's last close and is in that day, as a "Saturday" of one
// bar would be the day before Monday's.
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
	x, ok := dayAt(d.ex, t)
	if !ok {
		return barDay{n: floorDiv64(t, 86400)}
	}
	if t < x.end {
		return d.keep(x)
	}
	if d.step > 1 && d.step < 86400 {
		if next, ok := dayAt(d.ex, t+d.step-1); ok && next.start > t {
			return d.keep(next)
		}
	}
	if own := d.ex.ClockDate(time.Unix(t, 0)); own != "" && dateNum(own) != x.n {
		return barDay{n: dateNum(own)}
	}
	return x
}

// keep has cur be x, for every bar inside it.
func (d *barDays) keep(x barDay) barDay {
	d.from, d.until, d.cur = x.start, x.end, x
	return x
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
		p, ok := dayAt(d.ex, x.start-1)
		if !ok || t > x.open {
			return false
		}
		before = p.n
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
			if p, ok := dayAt(d.ex, x.start-1); ok {
				add(min(p.start, b.Time-1), p)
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
	x, ok := dayAt(d.ex, last)
	for ok && x.start < last+daysAhead*86400 {
		next, found := nextDay(d.ex, x)
		if !found {
			break
		}
		// The first bar that at would give it: one that opens with it, or before it with the market shut.
		if from := max(x.end, next.start-d.step+1); from > last {
			add(from, next)
		}
		x = next
	}
	return out
}

// nextDay is the trade date after x.
func nextDay(ex sessions.Exchange, x barDay) (barDay, bool) {
	for h := range int64(14 * 24) {
		if y, ok := dayAt(ex, x.end+h*3600); ok && y.start > x.start {
			return y, true
		}
	}
	return barDay{}, false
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

// EndOf is when a bar of symbol on tf that opened at open ends (series.BarEnd), except that a bar of several days
// counted in an exchange's sessions (sessions.GridFor: AAPL's 3D bar of 11 Dec 2026 holds the sessions of 11,
// 14 and 15 Dec) ends where the next one starts: at the midnight, UTC, of the date of the session after its N-th,
// or at the new year, when the next bar starts again. The days after the last session in it are no part of it:
// CloseOf with this end is the close of its N-th session.
//
// Where the exchange's holiday table doesn't cover the dates (AAPL before 2025, NSE from 2027), the sessions can't
// be counted, and EndOf is a bound the bar can't end after: 2N+4 days on, or the new year if that is sooner. A
// caller that has the next bar takes its start when that is sooner, which is exact. EarliestEndOf is the other
// bound. An interval that can't be read is a minute.
func EndOf(symbol string, open int64, tf string) int64 {
	end, exact, t := sessionEnd(symbol, open, tf)
	if exact {
		return end
	}
	start := open - open%86400
	return min(max(end, start+(2*t.N+4)*86400), newYearAfter(open))
}

// EarliestEndOf is EndOf, except that where the holiday table doesn't cover the dates it counts every weekday the
// exchange keeps as a session, holidays included: the bar can't end before then. It is for what must not show
// a price from after the moment it names, such as where a replay starts, and for a countdown, which can only guess.
func EarliestEndOf(symbol string, open int64, tf string) int64 {
	end, _, _ := sessionEnd(symbol, open, tf)
	return end
}

// sessionEnd is EarliestEndOf, whether it is exact (the holiday table covers every date it counted, or the bar
// isn't counted in sessions), and tf read.
func sessionEnd(symbol string, open int64, tf string) (int64, bool, series.TF) {
	t, err := series.ParseTf(tf)
	if err != nil {
		return open + 60, true, t
	}
	end := series.BarEnd(open, t)
	if t.Unit != "D" || t.N < 2 {
		return end, true, t
	}
	ex := sessions.GridFor(symbol)
	if !ex.HasHours() {
		return end, true, t
	}
	newYear := newYearAfter(open)
	start := open - open%86400
	seen, exact := int64(0), true
	for d := start; d < newYear && d < start+(t.N*3+30)*86400; d += 86400 {
		exact = exact && ex.Known(time.Unix(d+43200, 0))
		if ex.TradesOn(d) {
			if seen == t.N {
				return d, exact, t
			}
			seen++
		}
	}
	return newYear, exact, t
}

func newYearAfter(open int64) int64 {
	return time.Date(time.Unix(open, 0).UTC().Year()+1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
}

// Closes is, for the classic page, when each of bars has its last price: CloseOf, or for a bar of several days
// counted in sessions whose close isn't known, its end (EndOf, or the next bar's start when that is sooner), so the
// page never takes its N calendar days for one; 0 where neither is known. It is nil for bars shorter than a day,
// and when none is known.
func Closes(bars []series.Candle, on On) []int64 {
	tf, err := series.ParseTf(on.Tf)
	if err != nil || tf.Seconds < 86400 {
		return nil
	}
	counted := tf.Unit == "D" && tf.N > 1 && sessions.GridFor(on.Symbol).HasHours()
	out, any := make([]int64, len(bars)), false
	for i, b := range bars {
		end := EndOf(on.Symbol, b.Time, on.Tf)
		if i+1 < len(bars) {
			end = min(end, bars[i+1].Time)
		}
		if at, ok := CloseOf(on.Symbol, b.Time, end); ok {
			out[i], any = at, true
		} else if counted {
			out[i], any = end, true
		}
	}
	if !any {
		return nil
	}
	return out
}
