package sessions

import (
	"strings"
	"time"
)

// Day is one trade date of an exchange: the stretch of time whose bars belong to it, as an anchored indicator
// such as VWAP starts over at its Start.
type Day struct {
	Date        string    // the trade date, "2026-12-15"
	Start, End  time.Time // the whole day: from its first session's start to its last one's end
	Open, Close time.Time // the regular session inside it (the same as Start and End where there is no extended one)
	Known       bool      // whether the day is covered by the exchange's tables, as for Status
}

// DayAt is the trade date that t is in, or, when the market is shut at t, the last day that began. ok is false
// for an exchange without hours.
//
// DayAt costs about a microsecond and is not kept: an anchored indicator such as VWAP asks once for each day
// and reuses Start and End for the bars inside it, not once for every bar.
//
// A futures day (CME) and a forex day begin at 17:00 in the exchange's zone the evening before its date, so a
// Sunday evening belongs to Monday; a holiday that halts trading and reopens in the evening starts the next
// date with the reopening. Tokyo's two halves are one day. A US day starts with its pre-market session and
// ends with its post-market one, and Open and Close are the regular session. Crypto's days are UTC's.
func (e Exchange) DayAt(t time.Time) (Day, bool) {
	s := e.s
	if s == nil {
		return Day{}, false
	}
	if s.always {
		u := t.UTC()
		start := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 0, 1)
		return Day{Date: start.Format(time.DateOnly), Start: start, End: end, Open: start, Close: end, Known: true}, true
	}
	l := t.In(s.loc)
	date := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, s.loc)
	if s.anchor > 0 && l.Hour()*60+l.Minute() >= s.anchor {
		date = date.AddDate(0, 0, 1)
	}
	for i := 0; i < 14; i++ {
		if d, ok := s.dayOf(date); ok && !d.Start.After(t) {
			return d, true
		}
		date = date.AddDate(0, 0, -1)
	}
	return Day{}, false
}

// dayOf is the trade date at local midnight date: its window is the 24 hours that end at the anchor of that date
// (or the date itself, with no anchor), and its extent is that of the sessions in the window. ok is false when
// the window holds none.
func (s *spec) dayOf(date time.Time) (Day, bool) {
	at := func(d time.Time, m int) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), m/60, m%60, 0, 0, s.loc)
	}
	var winStart, winEnd time.Time
	days := []time.Time{date}
	if s.anchor > 0 {
		prev := date.AddDate(0, 0, -1)
		days = []time.Time{prev, date}
		winStart, winEnd = at(prev, s.anchor), at(date, s.anchor)
	} else {
		winStart, winEnd = at(date, 0), at(date, 24*60)
	}
	var start, end, open, close time.Time
	for _, d := range days {
		segs, _ := s.day(d, false)
		for _, g := range segs {
			if g.st.shut() {
				continue
			}
			from, to := at(d, g.from), at(d, g.to)
			if from.Before(winStart) {
				from = winStart
			}
			if to.After(winEnd) {
				to = winEnd
			}
			if !from.Before(to) {
				continue
			}
			if start.IsZero() || from.Before(start) {
				start = from
			}
			if end.IsZero() || to.After(end) {
				end = to
			}
			if g.st == Open {
				if open.IsZero() || from.Before(open) {
					open = from
				}
				if close.IsZero() || to.After(close) {
					close = to
				}
			}
		}
	}
	if start.IsZero() {
		return Day{}, false
	}
	if open.IsZero() {
		open, close = start, end
	}
	noon := time.Date(date.Year(), date.Month(), date.Day(), 12, 0, 0, 0, s.loc)
	return Day{Date: date.Format(time.DateOnly), Start: start, End: end, Open: open, Close: close, Known: s.known(noon)}, true
}

// ClockDate is the date t has on the clock of a stock exchange, whether or not the market is open then. It is for a
// bar that came at a time when the tables say nothing trades, such as a session on a Saturday that they don't have. It
// is "" for an exchange without hours, and for one whose days begin the evening before: it has no such sessions, and a
// bar from after the week's close belongs to the last trade date (DayAt).
func (e Exchange) ClockDate(t time.Time) string {
	if e.s == nil || e.s.anchor > 0 {
		return ""
	}
	return t.In(e.s.loc).Format(time.DateOnly)
}

// LastClose is when the last price of the regular session is made in the calendar dates from `from` up to, not
// including, `to`, both UTC midnights as daily bars carry them: a daily bar of those dates has all its prices then.
// Where a closing auction follows continuous trading, that is the auction's price, a few minutes after Day.Close
// (spec.final).
//
// ok is false unless every date from that session to the end is Known, so that an early close nobody told us of
// can't make it a guess. It is also false for crypto, whose days end at midnight anyway, and for an exchange whose
// days begin the evening before: its sources cut daily bars at other hours (Yahoo's forex day is London's, OANDA's
// is asked for at UTC midnight), so such a bar may have prices from after the close.
func (e Exchange) LastClose(from, to time.Time) (at time.Time, ok bool) {
	s := e.s
	if s == nil || s.always || s.anchor > 0 {
		return time.Time{}, false
	}
	from, to = from.UTC(), to.UTC()
	for d := to.AddDate(0, 0, -1); !d.Before(from); d = d.AddDate(0, 0, -1) {
		date := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, s.loc)
		if !s.known(date) {
			return time.Time{}, false
		}
		if day, ok := s.dayOf(date); ok {
			return day.Close.Add(s.finalAfter(day.Date)), true
		}
	}
	return time.Time{}, false
}

// finalAfter is how long after the close of date the exchange makes its final price.
func (s *spec) finalAfter(date string) time.Duration {
	after := 0
	for _, f := range s.final {
		if date >= f.from {
			after = f.minutes
		}
	}
	return time.Duration(after) * time.Minute
}

// TradesOn reports whether the exchange has a regular session on the date whose UTC midnight is day (the stamp of
// a daily bar). In a year the holiday table covers, the table says; in another, every weekday the exchange
// keeps is taken to trade, holidays included. Crypto trades every day; an exchange without hours never.
func (e Exchange) TradesOn(day int64) bool {
	s := e.s
	if s == nil {
		return false
	}
	if s.always {
		return true
	}
	u := time.Unix(day, 0).UTC()
	d := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, s.loc)
	segs, _ := s.day(d, !s.known(d))
	for _, g := range segs {
		if g.st == Open {
			return true
		}
	}
	return false
}

// gridExchanges are the exchanges whose bars TradingView counts in their sessions: an intraday bar longer than
// the source's from the session's open, a bar of several days in sessions from the year's first.
var gridExchanges = map[string]bool{"US": true, "NSE": true}

// usIndices are Yahoo's US indices, which keep New York's regular hours (TradingView's SPX bars start at 09:30
// too) though For gives them none.
var usIndices = map[string]bool{"^GSPC": true, "^NDX": true, "^DJI": true, "^RUT": true, "^VIX": true, "^IXIC": true}

// GridFor is the exchange whose sessions count the bars of symbol id, or the zero Exchange when they are counted
// on the plain grid (the epoch's hours, and days from 1 January, UTC).
func GridFor(id string) Exchange {
	if ex, tick, ok := strings.Cut(strings.ToUpper(strings.TrimSpace(id)), ":"); ok && ex == "YAHOO" && usIndices[tick] {
		return Exchange{us}
	}
	if ex := For(id); gridExchanges[ex.ID()] {
		return ex
	}
	return Exchange{}
}
