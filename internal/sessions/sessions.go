// Package sessions holds the trading hours and holidays of each exchange as data in code, and says what
// state a market is in at an instant: open, in a pre- or post-market session, closed, or on a holiday.
//
// It imports only the standard library, so that the page can link it. The time zones come from the
// embedded database (time/tzdata): a Windows machine has no zoneinfo files, and neither has a browser.
//
// A table of holidays covers whole years, and each says where it was read and when (see Calendar). A
// day the tables do not cover is treated as having no holidays, and the answer for it is State Unknown: a
// caller that reads nothing but State never shows a guess as a fact. The regular week's answer for such a
// day is asked for by name, with RegularStatusAt.
package sessions

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // zone rules inside the binary

	"tradecraft/internal/series"
)

// State is what a market is doing. The names are those of market.MarketStatus, which PR 5 converts to.
// Unknown is the answer for a day the tables don't cover, and for an exchange without hours.
type State string

const (
	Open       State = "Open"
	PreMarket  State = "PreMarket"
	PostMarket State = "PostMarket"
	Closed     State = "Closed"
	Holiday    State = "Holiday"
	Unknown    State = "Unknown"
)

// shut reports whether the state is one where nothing trades (Closed and Holiday).
func (s State) shut() bool { return s == Closed || s == Holiday }

// Status is the answer of StatusAt.
type Status struct {
	// State is what the market is doing at the instant asked, or Unknown when that day isn't covered by the
	// exchange's tables (or the exchange has no hours here).
	State State
	// Next is the next instant at which the answer may change: where the market goes between shut (Closed or
	// Holiday), PreMarket, Open and PostMarket, or where the day stops or starts being known (a midnight). On a
	// day that isn't Known it is the regular week's next change, and State can still be Unknown when it comes.
	// It is not a time to count down to unless Known and NextKnown are both true: use Countdown. Zero when
	// nothing changes within two weeks (crypto is always open), and for an exchange without hours.
	Next time.Time
	// Known is whether the day of the instant asked is covered. NextKnown is the same for Next's day: false
	// when the change is in a year, or on a day, that no table covers.
	Known, NextKnown bool
}

// Calendar says where an exchange's holidays came from and which years they cover.
type Calendar struct {
	Years  []int  // the calendar years the table is complete for, in the exchange's time zone
	Source string // the address of the published list
	Read   string // the day it was read, "2006-01-02"
}

// seg is a stretch of one local day, in minutes from midnight, [from, to).
type seg struct {
	from, to int
	st       State
}

func hm(h, m int) int { return h*60 + m }

// finalPrice is how many minutes after the end of continuous trading an exchange's closing auction has made its price,
// from a date on ("" for every day). Half days have the same.
type finalPrice struct {
	from    string
	minutes int
}

// spec is an exchange's data.
type spec struct {
	id, tz   string
	loc      *time.Location
	always   bool              // crypto: open every instant
	extended bool              // has pre- and post-market sessions
	anchor   int               // minutes from midnight at which a trade date begins the evening before (CME, forex); 0: at midnight
	week     [7][]seg          // the regular day, by time.Weekday
	holidays map[string]string // local date "2006-01-02" -> name; a weekday on which the exchange is shut
	special  map[string][]seg  // local date -> the day's segments in place of the regular ones (half days, Muhurat)
	names    map[string]string // local date -> name of a special day
	unsure   map[string]bool   // local dates in a covered year that the exchange has not confirmed
	cal      Calendar
	final    []finalPrice // from when on the last price comes how long after the close, oldest first; none: with it
	// knownFn, when set, is the whole rule for which days are known (forex, CME); else the years of cal are.
	knownFn func(l time.Time) bool
	// dayFn, when set, adjusts the regular segments of a date by a rule that holds in every year (forex's
	// Christmas and New Year); the tables are not needed for it.
	dayFn func(d time.Time, base []seg) []seg

	mu     sync.Mutex
	last   Status // the answer computed at lastAt, good until lastTo
	lastAt time.Time
	lastTo time.Time // the first instant at which the answer's State or Known differs (Closed to Holiday included); zero: never
	have   bool
}

// Exchange is the hours and holidays that a symbol follows. The zero Exchange has none.
type Exchange struct{ s *spec }

// ID is the exchange's short name ("US", "NSE", "CME", "CRYPTO", "FX"), or "" for none.
func (e Exchange) ID() string {
	if e.s == nil {
		return ""
	}
	return e.s.id
}

// TZ is the IANA name of the exchange's time zone ("UTC" for crypto, whose days are UTC's), or "" for none.
func (e Exchange) TZ() string {
	if e.s == nil {
		return ""
	}
	return e.s.tz
}

// HasHours reports whether the exchange has hours at all. A spread or an unknown id has none.
func (e Exchange) HasHours() bool { return e.s != nil }

// ExtendedHours reports whether the exchange has pre- and post-market sessions.
func (e Exchange) ExtendedHours() bool { return e.s != nil && e.s.extended }

// Calendar is where the holiday table came from. Years is empty when the exchange has no table.
func (e Exchange) Calendar() Calendar {
	if e.s == nil {
		return Calendar{}
	}
	return e.s.cal
}

// LastYear is the last year the holiday table covers, 0 for none. A helper for a maintainer's reminder: a
// test that failed on it would break CI by the calendar.
func (e Exchange) LastYear() int {
	last := 0
	if e.s != nil {
		for _, y := range e.s.cal.Years {
			last = max(last, y)
		}
	}
	return last
}

// Known reports whether the local day of t is one the exchange's tables cover. For crypto it is always
// true; for forex it is true except on 25 December and 1 January; for CME it is false on the likely
// holidays and the days around them; for the others it is true in the years of the table, apart from days the
// exchange has not confirmed. StatusAt's State is Unknown on a day that is not known.
func (e Exchange) Known(t time.Time) bool {
	if e.s == nil {
		return false
	}
	return e.s.known(t.In(e.s.loc))
}

func (s *spec) known(l time.Time) bool {
	switch {
	case s.always:
		return true
	case s.unsure[l.Format(time.DateOnly)]:
		return false
	case s.knownFn != nil:
		return s.knownFn(l)
	}
	for _, y := range s.cal.Years {
		if y == l.Year() {
			return true
		}
	}
	return false
}

// Holiday names the holiday or special day the exchange has on t's local date: "Christmas Day", "Early
// close", "Diwali Muhurat trading". ok is false on an ordinary day.
func (e Exchange) Holiday(t time.Time) (name string, ok bool) {
	if e.s == nil || e.s.always {
		return "", false
	}
	k := t.In(e.s.loc).Format(time.DateOnly)
	if n, ok := e.s.holidays[k]; ok {
		return n, true
	}
	n, ok := e.s.names[k]
	return n, ok
}

// day is the segments of the local date d, and whether the date is a holiday. regular ignores the tables:
// the week as it is without holidays and special days.
func (s *spec) day(d time.Time, regular bool) (segs []seg, holiday bool) {
	if regular {
		return s.week[d.Weekday()], false
	}
	if s.dayFn != nil {
		return s.dayFn(d, s.week[d.Weekday()]), false
	}
	k := d.Format(time.DateOnly)
	_, holiday = s.holidays[k]
	if g, ok := s.special[k]; ok {
		return g, holiday // a holiday with a special session (Muhurat): the session, and a holiday around it
	}
	if holiday {
		return nil, true
	}
	return s.week[d.Weekday()], false
}

// at is the state by the hours alone (the tables applied unless regular), without the question of whether
// the day is known.
func (s *spec) at(t time.Time, regular bool) State {
	if s.always {
		return Open
	}
	l := t.In(s.loc)
	segs, hol := s.day(l, regular)
	m := l.Hour()*60 + l.Minute()
	for _, g := range segs {
		if m >= g.from && m < g.to {
			return g.st
		}
	}
	if hol {
		return Holiday
	}
	return Closed
}

// StatusAt is the state of the market at t, and when that changes (see Status). It keeps its answer for
// each exchange until Next, so asking for 500 symbols a second costs nothing after the first of each exchange.
func (e Exchange) StatusAt(t time.Time) Status {
	s := e.s
	if s == nil {
		return Status{State: Unknown}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.have && !t.Before(s.lastAt) && (s.lastTo.IsZero() || t.Before(s.lastTo)) {
		return s.last
	}
	st, to := s.computeUntil(t, false)
	s.last, s.lastAt, s.lastTo, s.have = st, t, to, true
	return st
}

// Countdown is the instant to count down to ("opens in", "closes in"): Next, and true, only when both the day of
// t and the day of Next are known. Otherwise a countdown would be a guess and ok is false.
func (e Exchange) Countdown(t time.Time) (time.Time, bool) {
	st := e.StatusAt(t)
	if st.Known && st.NextKnown && !st.Next.IsZero() {
		return st.Next, true
	}
	return time.Time{}, false
}

// RegularStatusAt is the state by the regular week's hours alone: no holiday, half day or special session of
// any table is applied, and State is never Unknown for an exchange that has hours. Known and NextKnown say, as
// for StatusAt, whether the days are confirmed. Use it for what an unconfirmed day would be if it were an
// ordinary one, never as a fact.
func (e Exchange) RegularStatusAt(t time.Time) Status {
	if e.s == nil {
		return Status{State: Unknown}
	}
	return e.s.compute(t, true)
}

// compute is the uncached answer.
func (s *spec) compute(t time.Time, regular bool) Status {
	st, _ := s.computeUntil(t, regular)
	return st
}

// computeUntil is the uncached answer and the first instant after t at which State or Known would differ
// (Closed and Holiday count as different here, though they don't end Next): the time the answer can be reused to.
func (s *spec) computeUntil(t time.Time, regular bool) (Status, time.Time) {
	if s.always {
		return Status{State: Open, Known: true, NextKnown: true}, time.Time{}
	}
	l := t.In(s.loc)
	known := s.known(l)
	st := s.at(t, regular)
	out := st
	if !known && !regular {
		out = Unknown
	}
	midnight := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, s.loc)
	var edges []time.Time
	for i := -1; i <= 14; i++ {
		d := midnight.AddDate(0, 0, i)
		edges = append(edges, d)
		segs, _ := s.day(d, regular)
		for _, g := range segs {
			edges = append(edges,
				time.Date(d.Year(), d.Month(), d.Day(), g.from/60, g.from%60, 0, 0, s.loc),
				time.Date(d.Year(), d.Month(), d.Day(), g.to/60, g.to%60, 0, 0, s.loc))
		}
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].Before(edges[j]) })
	res := Status{State: out, Known: known, NextKnown: known}
	var until time.Time
	for _, x := range edges {
		if !x.After(t) {
			continue
		}
		n := s.at(x, regular)
		kx := s.known(x.In(s.loc))
		if until.IsZero() && (n != st || kx != known) {
			until = x
		}
		if (n == st || (n.shut() && st.shut())) && kx == known {
			continue
		}
		res.Next, res.NextKnown = x, kx
		if until.IsZero() {
			until = x
		}
		return res, until
	}
	return res, until
}

// For is the exchange of one of our symbol ids: US: (and NASDAQ:, NYSE:, AMEX:, ARCA:) is New York's
// hours, NSE: and YAHOO:….NS are NSE's, BSE: and YAHOO:….BO are BSE's, YAHOO:….L is London's, YAHOO:….DE is
// Xetra's, YAHOO:….T is Tokyo's, YAHOO:….AX is Sydney's, FX: and OANDA: are forex, the crypto exchanges of
// series.CryptoExchanges and Deriv's synthetic indices are always open, and a CME future is CME's only when
// its root is one the program charts (NQ, MNQ, ES, MES) or GC and SI: the other CME, CBOT, NYMEX and ICE
// products keep other hours, and CME's crypto futures trade all week. A spread or an id it doesn't know has no
// hours, and says nothing.
func For(symbol string) Exchange {
	ex, tick, ok := strings.Cut(strings.ToUpper(strings.TrimSpace(symbol)), ":")
	if !ok || tick == "" {
		return Exchange{}
	}
	switch ex {
	case "US", "NASDAQ", "NYSE", "AMEX", "ARCA":
		return Exchange{us}
	case "NSE":
		return Exchange{nse}
	case "BSE":
		return Exchange{bse}
	case "CME", "CME_MINI", "CBOT", "CBOT_MINI", "NYMEX", "COMEX":
		if cmeRoot(tick) {
			return Exchange{cme}
		}
		return Exchange{}
	case "LSE":
		return Exchange{lse}
	case "XETR":
		return Exchange{xetra}
	case "TSE":
		return Exchange{tokyo}
	case "ASX":
		return Exchange{asx}
	case "FX", "OANDA", "FX_IDC", "FOREXCOM":
		return Exchange{forex}
	case "DERIV":
		if derivSynthetic.MatchString(tick) {
			return Exchange{crypto}
		}
		return Exchange{}
	case "YAHOO":
		switch {
		case strings.HasSuffix(tick, ".NS"):
			return Exchange{nse}
		case strings.HasSuffix(tick, ".BO"):
			return Exchange{bse}
		case strings.HasSuffix(tick, ".L"):
			return Exchange{lse}
		case strings.HasSuffix(tick, ".DE"):
			return Exchange{xetra}
		case strings.HasSuffix(tick, ".T"):
			return Exchange{tokyo}
		case strings.HasSuffix(tick, ".AX"):
			return Exchange{asx}
		case strings.HasSuffix(tick, "=F") && cmeRoot(tick):
			return Exchange{cme}
		}
		return Exchange{}
	}
	if slices.Contains(series.CryptoExchanges, ex) {
		return Exchange{crypto}
	}
	return Exchange{}
}

// cmeRoots are the futures whose CME Globex week is the equity-index one: providers.Futures's roots, and COMEX's
// gold and silver, which CME's contract specifications give the same week (Sunday 17:00 to Friday 16:00
// Central with an hour's break at 16:00; read through a search result, not the page).
var cmeRoots = map[string]bool{"NQ": true, "MNQ": true, "ES": true, "MES": true, "GC": true, "SI": true}

// cmeRoot reports whether a ticker is "NQ1!", "NQ=F" or "NQ" of one of those roots.
func cmeRoot(tick string) bool {
	tick = strings.TrimSuffix(strings.TrimSuffix(tick, "=F"), "1!")
	return cmeRoots[tick]
}

// derivSynthetic matches Deriv's synthetic indices (Volatility, Boom, Crash, Jump, Step, Range Break, DEX), which
// run all day and night. The WLD… currency baskets are not among them.
var derivSynthetic = regexp.MustCompile(`^(R_\d+|1HZ\d+V|BOOM\d+N?|CRASH\d+N?|JD\d+|STPRNG\d?|RDBEAR|RDBULL|RB\d+)$`)
