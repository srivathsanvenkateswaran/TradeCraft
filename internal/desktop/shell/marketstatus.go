package shell

import (
	"image/color"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
	"tradecraft/internal/sessions"
)

// The market item of the legend's status pill (measurements 32.1): an icon and "Open", "Pre-market" or
// "Closed", as TradingView has them, "Post-market" and "Holiday" in the same look (P: neither was seen), on a
// tint of the state's colour. What the market does comes from internal/sessions' tables of hours and holidays,
// in the shell, so it asks nobody and changes on time: each frame asks the window for a frame at the next
// change of each chart on screen, and the window keeps the soonest. A tab that is hidden lays nothing out, and
// is right in its first frame. The state is the market's now, also while the chart replays (P). A symbol
// without hours here (a spread, an exchange the tables don't have) and a day the tables don't cover have no
// item. Settings › Status line › Open market status hides it (23.7).
//
// The icons are ours (icons/src/status-*.svg) and so is the tooltip, which says when the state changes. A
// click does nothing: TradingView opens a card with the day's hours, which TradeCraft doesn't have.

// marketMark is the market item's id among the legend's extras, and its owner's name.
const marketMark = "status"

// marketTip stands for the item's tooltip in the chart, which keeps one text for a mark: the sentence counts
// down, so it is made when the pointer is on the item (legendExtraTip).
const marketTip = "\x00market"

// marketLook is how a state's item looks: its word, its icon and its colours.
type marketLook struct {
	word string
	icon *icons.Icon
	col  pillColour
}

// The states' looks. Open's, pre-market's and closed's light values are measured (32.1), and so are Open's
// dark word (section 7) and pre-market's dark values; closed's dark word is the dark theme's soft text, and
// post-market's blue and the holiday's grey are ours (P, "Not seen").
var marketLooks = map[market.MarketStatus]marketLook{
	market.Open: {"Open", icons.StatusOpen, pillColour{
		word: [2]color.NRGBA{theme.Hex("#056656"), theme.Hex("#42bda8")},
		tint: [2]color.NRGBA{theme.Hex("#089981"), theme.Hex("#42bda8")}}},
	market.PreMarket: {"Pre-market", icons.StatusPre, pillColour{
		word: [2]color.NRGBA{theme.Hex("#e65100"), theme.Hex("#ff9100")},
		tint: [2]color.NRGBA{theme.Hex("#ff9800"), theme.Hex("#ff9800")}}},
	market.PostMarket: {"Post-market", icons.StatusPost, pillColour{
		word: [2]color.NRGBA{theme.Hex("#1848cc"), theme.Hex("#5b9cf6")},
		tint: [2]color.NRGBA{theme.Hex("#2962ff"), theme.Hex("#2962ff")}}},
	market.Closed:  {"Closed", icons.StatusClosed, marketShut},
	market.Holiday: {"Holiday", icons.StatusHoliday, marketShut},
}

var marketShut = pillColour{
	word: [2]color.NRGBA{theme.Hex("#464646"), theme.Hex("#b8b8b8")},
	tint: [2]color.NRGBA{theme.Hex("#636363"), theme.Hex("#636363")},
}

// marketStatus is a chart's market item: the exchange of the symbol it shows, what that market does and when
// it changes, as of the last frame, and the marks the chart has for it.
type marketStatus struct {
	symbol   string
	exchange sessions.Exchange
	status   market.MarketStatus
	next     time.Time // zero when nothing changes (crypto) or the symbol has no hours
	// wake is the frame asked for at the change, on the window's clock, and wakeFor the change it was asked
	// for, on the shell's: that frame shows it whatever the two clocks say then (showMarketStatus).
	wake, wakeFor time.Time

	shown marketShown
	marks []chart.LegendMark
	icon  *icons.Icon // the item's, nil without one
}

// marketShown is what the marks were made from.
type marketShown struct {
	set, dark bool
	status    market.MarketStatus // "" for no item
}

// statusFor is what symbol's market does at now, and when that changes: zero when it doesn't within two
// weeks, as for crypto, and for a symbol without hours, whose status is market.StatusUnknown.
func (s *Shell) statusFor(symbol string, now time.Time) (market.MarketStatus, time.Time) {
	st := sessions.For(symbol).StatusAt(now)
	return market.MarketStatus(st.State), st.Next
}

// marketLag is how far behind the window's clock the shell's may be at the frame asked for at a change, for
// that frame to show it.
const marketLag = time.Second

// showMarketStatus gives the chart the shell works on its market item for this frame, and asks for the frame
// at which the market's state changes next.
func (s *Shell) showMarketStatus(gtx layout.Context) {
	m := &s.market
	symbol := s.shown.Symbol
	if d := s.chart.Data(); d != nil && d.Symbol != "" {
		symbol = d.Symbol // the id the data resolved it to
	}
	if symbol != m.symbol {
		m.symbol, m.exchange = symbol, sessions.For(symbol)
		m.wake, m.wakeFor = time.Time{}, time.Time{} // another market's change
	}
	// The state is read on the shell's clock, and the frame for its change asked for on the window's, by how
	// long it is until then. The frame asked for comes when the window's clock says; the shell's, read later in
	// the frame or another clock, may then be a moment short of the change. That frame is the change's: it is
	// read as of the change, so that it shows it and doesn't ask for more frames a moment apart. A shell clock
	// further behind than marketLag is taken at its word.
	now := s.cfg.Now()
	if !m.wake.IsZero() && !gtx.Now.Before(m.wake) {
		if now.Before(m.wakeFor) && m.wakeFor.Sub(now) < marketLag {
			now = m.wakeFor
		}
		m.wake, m.wakeFor = time.Time{}, time.Time{}
	}
	st := m.exchange.StatusAt(now)
	m.status, m.next = market.MarketStatus(st.State), st.Next
	want := marketShown{set: true, dark: s.themeIndex() == 1}
	if _, ok := marketLooks[m.status]; ok && !s.shown.HideMarketStatus {
		want.status = m.status
		if m.next.After(now) {
			m.wake, m.wakeFor = gtx.Now.Add(m.next.Sub(now)), m.next
			gtx.Execute(op.InvalidateCmd{At: m.wake})
		}
	}
	if want == m.shown {
		return
	}
	m.shown, m.marks, m.icon = want, nil, nil
	if want.status != "" {
		look, i := marketLooks[want.status], s.themeIndex()
		m.icon = look.icon
		m.marks = []chart.LegendMark{{ID: marketMark, Text: look.word, Tip: marketTip, Color: look.col.word[i], Tint: look.col.tint[i],
			Icon: func(gtx layout.Context, c color.NRGBA) { look.icon.Draw(gtx, 18, c) }}}
	}
	s.chart.SetLegendExtras(marketMark, m.marks, nil)
}

// legendExtraTip is the tooltip of the mark under the pointer on the chart the shell works on, whose tip the
// chart has as tip. The market item's is made here, as of now, and asks for the frame at which its count of
// minutes changes while it shows.
func (s *Shell) legendExtraTip(gtx layout.Context, tip string) string {
	if tip != marketTip {
		return tip
	}
	m, now := &s.market, s.cfg.Now()
	if left := m.next.Sub(now); left > 0 {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add((left-1)%time.Minute + 1)})
	}
	return statusTipOf(m.exchange, now)
}

// statusTip is the market item's tooltip for symbol at now: what the market does and when that changes, in
// our words (P): "Market open. Closes in 2 h 15 min". "" for a symbol without hours.
func (s *Shell) statusTip(symbol string, now time.Time) string {
	return statusTipOf(sessions.For(symbol), now)
}

func statusTipOf(ex sessions.Exchange, now time.Time) string {
	st := ex.StatusAt(now)
	var what, then string
	switch st.State {
	case sessions.Open:
		what, then = "Market open", "Closes in "
	case sessions.PreMarket:
		what, then = "Pre-market", "The market opens in "
	case sessions.PostMarket:
		what, then = "Post-market", "Ends in "
	case sessions.Closed, sessions.Holiday:
		what, then = "Market closed", "Opens in "
		if name, ok := ex.Holiday(now); ok && st.State == sessions.Holiday {
			what += " for " + name
		}
		if ex.ExtendedHours() {
			then = "Pre-market opens in "
		}
	default:
		return ""
	}
	at, ok := ex.Countdown(now)
	switch {
	case ok && at.After(now):
		return what + ". " + then + spanText(at.Sub(now))
	case st.Next.IsZero() && st.State == sessions.Open:
		return what + ". It trades around the clock"
	}
	return what // a change on a day the tables don't cover would be a guess
}

// spanText is d in words for a countdown, rounded up to a minute: "2 h 15 min", "15 min", "2 d 18 h" (whole
// hours from a day on), "less than a minute".
func spanText(d time.Duration) string {
	if d < time.Minute {
		return "less than a minute"
	}
	mins := int((d + time.Minute - 1) / time.Minute)
	days, hours, rest := mins/(24*60), mins/60%24, mins%60
	part := func(n int, unit string) string {
		if n == 0 {
			return ""
		}
		return " " + strconv.Itoa(n) + " " + unit
	}
	var out string
	switch {
	case days > 0:
		if rest >= 30 {
			hours++
		}
		if hours == 24 {
			days, hours = days+1, 0
		}
		out = part(days, "d") + part(hours, "h")
	default:
		out = part(hours, "h") + part(rest, "min")
	}
	return out[1:]
}
