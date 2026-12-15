// Package sessions holds the trading hours and holidays of each exchange as data in code, and says what
// state a market is in at an instant: open, in a pre- or post-market session, closed, or on a holiday.
//
// It imports only the standard library, so that the page can link it. The time zones come from the
// embedded database (time/tzdata): a Windows machine has no zoneinfo files, and neither has a browser.
//
// A table of holidays covers whole years, and each says where it was read and when (see Calendar). A
// year a table does not cover is treated as having no holidays, and Exchange.Known says so: the answer
// is then the regular week's, not a confirmed one.
package sessions

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	_ "time/tzdata" // zone rules inside the binary

	"tradecraft/internal/series"
)

// State is what a market is doing. The names are those of market.MarketStatus, which PR 5 converts to.
// The zero State means the exchange has no hours here, and says nothing.
type State string

const (
	Open       State = "Open"
	PreMarket  State = "PreMarket"
	PostMarket State = "PostMarket"
	Closed     State = "Closed"
	Holiday    State = "Holiday"
)

// shut reports whether the state is one where nothing trades (Closed and Holiday).
func (s State) shut() bool { return s == Closed || s == Holiday }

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

// spec is an exchange's data.
type spec struct {
	id, tz   string
	loc      *time.Location
	always   bool              // crypto: open every instant
	free     bool              // forex: no holiday table is needed, the week is the whole rule
	extended bool              // has pre- and post-market sessions
	week     [7][]seg          // the regular day, by time.Weekday
	holidays map[string]string // local date "2006-01-02" -> name; a weekday on which the exchange is shut
	special  map[string][]seg  // local date -> the day's segments in place of the regular ones (half days, Muhurat)
	unsure   map[string]bool   // local dates in a covered year that the exchange has not confirmed
	names    map[string]string // local date -> name of a special day
	cal      Calendar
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

// TZ is the IANA name of the exchange's time zone, or "" for none (crypto has none: it is always open).
func (e Exchange) TZ() string {
	if e.s == nil {
		return ""
	}
	return e.s.tz
}

// HasHours reports whether the exchange has hours at all. A spread or an unknown id has none.
func (e Exchange) HasHours() bool { return e.s != nil }

// ExtendedHours reports whether the exchange has pre- and post-market sessions.
func (e Exchange) ExtendedHours() bool {
	if e.s == nil {
		return false
	}
	return e.s.extended
}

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

// Known reports whether t falls in a year the holiday table covers. For crypto it is always true; for an
// exchange with no table, or for a year past it, it is false, and StatusAt then answers from the regular
// week alone.
func (e Exchange) Known(t time.Time) bool {
	if e.s == nil {
		return false
	}
	if e.s.always || e.s.free {
		return true
	}
	l := t.In(e.s.loc)
	if e.s.unsure[l.Format(time.DateOnly)] {
		return false
	}
	y := l.Year()
	for _, c := range e.s.cal.Years {
		if c == y {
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

// day is the segments of the local date k, and whether the date is a holiday.
func (s *spec) day(d time.Time) (segs []seg, holiday bool) {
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

func (s *spec) at(t time.Time) State {
	if s.always {
		return Open
	}
	l := t.In(s.loc)
	segs, hol := s.day(l)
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

// StatusAt is the state of the market at t, and the next instant at which it changes between shut (Closed
// or Holiday), PreMarket, Open and PostMarket. Next is zero when nothing changes within two weeks (crypto
// is always open) and for an exchange without hours, whose State is "".
func (e Exchange) StatusAt(t time.Time) (State, time.Time) {
	s := e.s
	if s == nil {
		return "", time.Time{}
	}
	st := s.at(t)
	if s.always {
		return st, time.Time{}
	}
	l := t.In(s.loc)
	midnight := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, s.loc)
	var edges []time.Time
	for i := -1; i <= 14; i++ {
		d := midnight.AddDate(0, 0, i)
		edges = append(edges, d)
		segs, _ := s.day(d)
		for _, g := range segs {
			edges = append(edges,
				time.Date(d.Year(), d.Month(), d.Day(), g.from/60, g.from%60, 0, 0, s.loc),
				time.Date(d.Year(), d.Month(), d.Day(), g.to/60, g.to%60, 0, 0, s.loc))
		}
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].Before(edges[j]) })
	for _, x := range edges {
		if !x.After(t) {
			continue
		}
		n := s.at(x)
		if n == st || (n.shut() && st.shut()) {
			continue
		}
		return st, x
	}
	return st, time.Time{}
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
