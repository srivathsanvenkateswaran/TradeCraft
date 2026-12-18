package alerts

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
)

// A price alert that crosses a level, or enters or leaves a channel, goes from one price to the next as they
// arrive, as TradingView's do (section 50.5 of the measurements): it fires on the update whose price is on the
// other side of the level from the price before it, and quotes that price (TradingView's came within a second
// of the trade; ours as soon as the stream sends it, every 2 s at most on Binance's klines). Its
// forming bar is not judged against the close of the bar before it, and the bar is not judged again when it
// closes. Every Time fires at most once in a clock minute. The other alerts (an indicator, a drawing, another
// symbol, a financial figure, Greater Than and the like) keep being judged bar by bar on each update.

// tickOps are the operators that a price alert works out from one price to the next.
var tickOps = []string{"crosses", "crossesAbove", "crossesBelow", "enteringChannel", "exitingChannel"}

// ticked is whether a is checked price by price: a price alert (no indicator, drawing, compare symbol or
// figure: IntervalDependent) that crosses a level or enters or exits a channel, firing Only Once or Every Time.
func ticked(a *backtest.Object) bool {
	switch backtest.String(backtest.Prop(a, "trigger")) {
	case "once", TriggerOncePerMinute:
	default:
		return false
	}
	if IntervalDependent(a) {
		return false
	}
	op, _ := backtest.Prop(ConditionsOf(a)[0], "op").(string)
	return slices.Contains(tickOps, op)
}

// priceRef is the last price a ticked alert saw of one symbol: what the next price is compared with.
type priceRef struct {
	price    float64
	bar      int64  // the time of the bar it was the close of
	sig      string // the alert's condition and trigger when it was seen: changing them starts it again, as TradingView's restart
	provider string // the source the price came from: another source's prices aren't compared with it
}

// sigOf is what of a its priceRef goes by: its condition and trigger, not its name or message.
func sigOf(a *backtest.Object) string {
	b, _ := backtest.Marshal(ConditionsOf(a))
	return string(b) + "|" + backtest.String(backtest.Prop(a, "trigger"))
}

// refKey is a's priceRef's key for symbol.
func refKey(a *backtest.Object, symbol string) string {
	return backtest.String(backtest.Prop(a, "id")) + "|" + symbol
}

// editedOf is when a was last made or edited, "" when it doesn't say.
func editedOf(a *backtest.Object) string {
	if s := backtest.String(backtest.Prop(a, "editedAt")); backtest.Truthy(backtest.Prop(a, "editedAt")) {
		return s
	}
	if backtest.Truthy(backtest.Prop(a, "createdAt")) {
		return backtest.String(backtest.Prop(a, "createdAt"))
	}
	return ""
}

// num is a level as a number: a JSON number, or a string of one.
func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case string:
		if strings.TrimSpace(x) == "" {
			return math.NaN()
		}
		return backtest.StrNum(x)
	}
	return math.NaN()
}

// crossed is whether the price going from to to meets a's condition: crossing the level, or entering or
// exiting the channel.
func crossed(c any, from, to float64) bool {
	op, _ := backtest.Prop(c, "op").(string)
	r := num(backtest.Prop(c, "right"))
	if math.IsNaN(from) || math.IsNaN(to) || math.IsNaN(r) {
		return false
	}
	// A price at the level is on neither side: tickPick doesn't move its price onto one, so touching the level
	// and going back is no crossing, and a start at the level waits for the first side.
	switch op {
	case "crossesAbove":
		return from < r && to > r
	case "crossesBelow":
		return from > r && to < r
	case "crosses":
		return from < r && to > r || from > r && to < r
	}
	r2 := num(backtest.Prop(c, "right2"))
	if math.IsNaN(r2) {
		return false
	}
	in := func(x float64) bool { return x >= min(r, r2) && x <= max(r, r2) }
	if op == "enteringChannel" {
		return !in(from) && in(to)
	}
	return in(from) && !in(to)
}

// onLevel is whether price is at a crossing's level, where it is on neither side.
func onLevel(c any, price float64) bool {
	op, _ := backtest.Prop(c, "op").(string)
	return strings.HasPrefix(op, "crosses") && price == num(backtest.Prop(c, "right"))
}

// minuteHeld is whether a, firing Every Time or Once Per Minute, fired too lately to fire at now. A price
// alert's Every Time goes by the clock minute, as measured (50.5); the other alerts' Once Per Minute keeps
// 60 s from the last fire until TradingView's is measured.
func minuteHeld(a *backtest.Object, now time.Time) bool {
	if !IntervalDependent(a) {
		return sameMinute(a, now)
	}
	at, err := time.Parse(time.RFC3339Nano, backtest.String(backtest.Prop(a, "lastFiredAt")))
	return err == nil && now.Sub(at) < time.Minute
}

// sameMinute is whether a fired in the clock minute of now: Every Time fires once in a minute at most, and
// TradingView counts the minutes on the clock (two fires 12 s apart, at 13:17:54 and 13:18:06, in 50.5).
func sameMinute(a *backtest.Object, now time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, backtest.String(backtest.Prop(a, "lastFiredAt")))
	return err == nil && at.Truncate(time.Minute).Equal(now.Truncate(time.Minute))
}

// tickPick is the bar a ticked alert fires on among bars (the last forming), with the price it fires at as the
// bar's close, and moves its priceRef on to the last price. Call it with m.mu held.
//
// The price it starts from is the last it saw. With none (the app just started, or the alert is new or was
// edited), an alert that was checked before the bar after the one it was checked to began starts from that
// bar's close, so that what the price did while the app was down counts, bar by bar; one that is new starts
// from the forming bar's open on a 1-minute stream, as TradingView's does (a level between the minute's open
// and the price fires on the next price), and from the price it first sees on a longer one. catchUp says that
// the bars may be ones missed: those that closed more than maxMissedAge ago move the price on without firing,
// as they do when it starts from a bar's close.
func (m *Manager) tickPick(a *backtest.Object, list bool, symbol, tf, provider string, bars []series.Candle, now time.Time, catchUp bool) (p pick) {
	p.at = -1
	last := len(bars) - 1
	if last < 0 {
		return p
	}
	if m.refs == nil {
		m.refs = map[string]priceRef{}
	}
	key, sig, ed := refKey(a, symbol), sigOf(a), editedOf(a)
	from, ok := m.refs[key]
	edited := ok && from.sig != sig // edited while it was watched: it starts again, as a new one
	if ok && (edited || from.provider != provider) {
		ok = false // edited, or the bars are another source's now: its last price isn't one of theirs
	}
	replay := false // from is a bar's close, not a price the alert saw: what it fired on already is passed over
	if !ok && !edited {
		if to, has := checkedTo(a, list, symbol); has {
			j, found := slices.BinarySearchFunc(bars, int64(to), func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
			switch {
			case found && j < last && editedBefore(ed, bars[j+1].Time):
				from, ok, replay = priceRef{price: bars[j].Close, bar: bars[j+1].Time}, true, true
			case !found && j == 0 && last > 0 && editedBefore(ed, bars[0].Time):
				// Down longer than the bars reach: from the oldest of them, so the crossings still among them count.
				from, ok, replay = priceRef{price: bars[0].Close, bar: bars[1].Time}, true, true
			}
		}
	}
	if !ok {
		from = priceRef{price: bars[last].Close, bar: bars[last].Time}
		if t, _ := series.ParseTf(tf); t.Seconds > 0 && t.Seconds <= 60 {
			from.price = bars[last].Open
		}
	}
	start, _ := slices.BinarySearchFunc(bars, from.bar, func(c series.Candle, t int64) int { return cmp.Compare(c.Time, t) })
	if from.bar < bars[0].Time && last > 0 {
		// The price it last saw is older than the bars (a long gap): it starts from the oldest of them, as a
		// replay does, so a crossing from a days-old price doesn't fire.
		from.price, start = bars[0].Close, 1
	}
	start = min(start, last)
	cond := ConditionsOf(a)[0]
	trigger := backtest.String(backtest.Prop(a, "trigger"))
	done := list && trigger == "once" && backtest.IsObject(backtest.Prop(a, "lastBars")) && backtest.Prop(a, "lastBars").(*backtest.Object).Has(symbol)
	if !list && !backtest.Truthy(backtest.Prop(a, "active")) {
		done = true
	}
	if trigger == TriggerOncePerMinute && minuteHeld(a, now) {
		done = true
	}
	floor, fired := lastFired(a, list, symbol)
	cutoff := now.Add(-maxMissedAge)
	price := from.price
	if onLevel(cond, price) {
		price = math.NaN() // no side yet: the first price off the level gives it
	}
	for i := start; i <= last; i++ {
		next := bars[i].Close
		if onLevel(cond, next) {
			continue // on neither side: the price before it stays the one compared with
		}
		hit := !done && p.at < 0 && crossed(cond, price, next)
		if hit && (catchUp || replay) && i < last && closedAt(symbol, tf, bars, i).Before(cutoff) {
			hit = false // too long ago: TradingView fires nothing older
		}
		if hit && replay && fired && float64(bars[i].Time) <= floor {
			hit = false // it may be the crossing it fired on before the app stopped
		}
		if hit {
			p.at, p.bar = i, bars[i]
		}
		price = next
	}
	m.refs[key] = priceRef{price: price, bar: bars[last].Time, sig: sig, provider: provider}
	return p
}

// editedBefore is whether an alert last edited at ed (an ISO time, "" for unknown) was as it is now before
// the time t, in Unix seconds.
func editedBefore(ed string, t int64) bool {
	if ed == "" {
		return true
	}
	at, err := time.Parse(time.RFC3339Nano, ed)
	return err != nil || at.Unix() < t
}

// forgetRefs drops the prices of the alerts that no longer check symbol, as keep says. Call with m.mu held.
func (m *Manager) forgetRefs(keep map[string]bool) {
	for k := range m.refs {
		if !keep[k] {
			delete(m.refs, k)
		}
	}
}
