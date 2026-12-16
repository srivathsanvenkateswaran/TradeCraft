package shell

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"slices"
	"strconv"
	"sync"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// Events on the chart's time scale (overview, decision 21; measurements 32.7): a symbol's earnings, dividends
// and splits, the economic events of its countries and its latest headlines, each a mark on its bar, as
// Settings › Events turns them on. A click on a mark opens its card: the report's figures with an alert on
// EPS or revenue (34.3), a dividend's amount, a split's ratio, an economic event's figures, or the headlines,
// each of which opens its publisher's page.
//
// The answers are the shell's, by symbol: two charts of a symbol ask once, and each draws them in its own
// view. A chart asks for its visible span and as much again at each side, and again only when its view
// leaves what was asked, for the days it hasn't (a zoom-out doesn't ask for years again), or when the answer
// is five minutes old with news in it, an hour without. A symbol no chart shows any more is forgotten. A hidden tab
// and a chart behind a maximized one aren't laid out, and ask nothing. An answer is matched by its symbol
// and its request, so one that comes after its chart changed symbol lands nowhere. Compares have no events.
// In a replay the chart shows no event after the cut (chart.SetTimeEvents); News notification is about the
// present, and goes on.
//
// The card is eventcard.go's: tradingview.com's card of 308 above the mark, with sections.

// The marks' colours (32.7): an earnings beat #089981, dividends and splits #2962ff, news #9c27b0 in the light
// theme and #ab47bc in the dark one. A miss is the theme's down colour, and a report without both figures and
// an economic event the muted one (P). evBreak is an economic event's line until a colour is picked (P).
var (
	evBeat      = theme.Hex("#089981")
	evBlue      = theme.Hex("#2962ff")
	evNewsLight = theme.Hex("#9c27b0")
	evNewsDark  = theme.Hex("#ab47bc")
	evBreak     = theme.RGBA(149, 152, 161, 0.6)
)

// evToastsKept is how many of the headlines told the shell keeps.
const evToastsKept = 32

// How old an answer may be before it is asked for again: the reference cache's lifetimes.
const (
	evNewsAge = 5 * time.Minute
	evAge     = time.Hour
)

// The kinds a request has, as bits.
const (
	evEarnings = 1 << iota
	evDividends
	evSplits
	evEconomic
	evNews
)

var evKindBits = [...]struct {
	bit  int
	kind market.EventKind
}{{evEarnings, market.EarningsEvent}, {evDividends, market.DividendEvent}, {evSplits, market.SplitEvent},
	{evEconomic, market.EconomicEvent}, {evNews, market.HeadlineEvent}}

// evFetch is a symbol's events: what was asked for, and what came.
type evFetch struct {
	kinds    int
	from, to int64     // the span asked for, under way or answered
	at       time.Time // when the whole span was asked for last
	seq      uint64    // of the request under way or answered last
	pending  bool
	has      bool
	events   []market.ChartEvent
	// held is the span and the kinds that events are of.
	heldFrom, heldTo int64
	heldKinds        int
	ver              uint64
	newest           int64 // the newest headline's time so far
	newsSeen         bool  // an answer with the news in it came: a headline newer than newest is news
}

// evSlot is what a chart shows of them.
type evSlot struct {
	key    string
	events []market.ChartEvent // those its marks' ids count in
}

// evAnswer is a request's answer, of kinds between from and to; a part's adds to what is held.
type evAnswer struct {
	symbol   string
	seq      uint64
	kinds    int
	from, to int64
	part     bool
	events   []market.ChartEvent
	err      error
}

// evAct is what a pick of a card's row does: opens a headline, or the alert dialog on an earnings figure.
type evAct struct {
	url, figure string
	slot        uint64
}

// chartEvents is a shell's events.
type chartEvents struct {
	fetches map[string]*evFetch
	slots   map[uint64]*evSlot
	seq     uint64
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	mu      sync.Mutex
	pending int
	inbox   []evAnswer

	read   evSettingsValues
	readAt uint64

	card   evCard
	toasts []string // the last evToastsKept headlines told, the newest last
	sect   evSection
}

func init() {
	onSlotFrame(func(s *Shell, sl *slot, gtx layout.Context, late bool) {
		if !late && s.hasMarket() {
			s.newsOf().ev.frame(s, sl, gtx)
		}
	})
	onSlotClose(func(s *Shell, sl *slot) {
		if v, ok := newsStates.Load(s); ok {
			delete(v.(*newsParts).ev.slots, sl.id)
		}
	})
}

// busy is whether an answer is under way or waits to be taken.
func (c *chartEvents) busy() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pending > 0 || len(c.inbox) > 0
}

// close ends the requests and waits for them: nothing lands after it.
func (c *chartEvents) close() {
	if c.slots == nil { // never laid out: what is asked after this is called off at once
		c.slots, c.fetches = map[uint64]*evSlot{}, map[string]*evFetch{}
		c.ctx, c.cancel = context.WithCancel(context.Background())
	}
	c.cancel()
	c.wg.Wait()
}

// wanted is the kinds the settings ask for.
func (v evSettingsValues) wanted() int {
	k := 0
	for bit, on := range map[int]bool{evEarnings: v.earnings, evDividends: v.dividends, evSplits: v.splits, evEconomic: v.economic, evNews: v.news || v.notify} {
		if on {
			k |= bit
		}
	}
	return k
}

// frame is a chart's part of a frame: the answers that came, the card's picks, a click on a mark, what the
// chart's view asks for, and its marks.
func (c *chartEvents) frame(s *Shell, sl *slot, gtx layout.Context) {
	set := s.evSettings()
	c.take(s, set)
	if i, ok := c.card.takePick(); ok {
		c.cardPick(s, i)
	}
	if evs, at, ok := sl.chart.TimeEventClicked(); ok {
		c.openCard(s, sl, evs, at)
	}
	if c.slots == nil {
		c.slots, c.fetches = map[uint64]*evSlot{}, map[string]*evFetch{}
		c.ctx, c.cancel = context.WithCancel(context.Background())
	}
	es := c.slots[sl.id]
	if es == nil {
		es = &evSlot{}
		c.slots[sl.id] = es
	}
	sym, want := sl.shown.Symbol, set.wanted()
	from, to, ok := sl.chart.VisibleSpan()
	if sym == "" || want == 0 || !ok {
		c.show(s, sl, es, "", nil, set)
		return
	}
	now := s.cfg.Now()
	f := c.fetches[sym]
	if f == nil {
		// A symbol no chart shows any more has its events dropped: going down a watchlist keeps only the
		// symbols on screen.
		for other := range c.fetches {
			if !s.showsSymbol(other) {
				delete(c.fetches, other)
			}
		}
		f = &evFetch{}
		c.fetches[sym] = f
	}
	age := evAge
	if want&evNews != 0 {
		age = evNewsAge
	}
	covered := f.seq != 0 && want&^f.kinds == 0 && from >= f.from && to <= f.to
	if !s.Hidden() && !(covered && (f.pending || now.Sub(f.at) < age)) {
		askFrom, askTo, part := f.from, f.to, false
		if !covered {
			span := max(to-from, 86400)
			lo, hi := from-span, to+span
			if f.seq != 0 && want&^f.kinds == 0 { // what was asked stays asked
				lo, hi = min(lo, f.from), max(hi, f.to)
			}
			f.from, f.to, f.kinds = lo, hi, f.kinds|want
			askFrom, askTo = lo, hi
			// While what is held is fresh and of these kinds, only the days beyond it at one side are asked.
			if f.has && now.Sub(f.at) < age && f.heldKinds == f.kinds && lo <= f.heldTo && hi >= f.heldFrom {
				switch {
				case lo >= f.heldFrom:
					askFrom = f.heldTo
				case hi <= f.heldTo:
					askTo = f.heldFrom
				}
				part = askFrom > lo || askTo < hi
			}
		}
		c.ask(s, sym, f, now, askFrom, askTo, part)
	}
	if !f.has {
		c.show(s, sl, es, "", nil, set)
		return
	}
	// The marks are made again when the answer, the settings or the minute changes: an economic event that
	// has passed goes with Only future events.
	key := sym + "|" + strconv.FormatUint(f.ver, 10) + "|" + strconv.FormatUint(s.syncs, 10) + "|" + strconv.FormatInt(now.Unix()/60, 10) + "|" + s.th.Name
	c.show(s, sl, es, key, f.events, set)
}

// ask starts a request for f's kinds between from and to: f's whole span, or a part beyond what it holds.
func (c *chartEvents) ask(s *Shell, sym string, f *evFetch, now time.Time, from, to int64, part bool) {
	c.seq++
	f.seq, f.pending = c.seq, true
	if !part {
		f.at = now
	}
	var kinds []market.EventKind
	for _, k := range evKindBits {
		if f.kinds&k.bit != 0 {
			kinds = append(kinds, k.kind)
		}
	}
	seq, asked, src, ctx, wake := f.seq, f.kinds, s.cfg.Market, c.ctx, s.cfg.Wake
	c.mu.Lock()
	c.pending++
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		events, err := src.Events(ctx, sym, from, to, kinds)
		c.mu.Lock()
		c.inbox = append(c.inbox, evAnswer{sym, seq, asked, from, to, part, events, err})
		c.pending--
		c.mu.Unlock()
		wake()
	}()
}

// take takes the answers that came, and tells the headlines that are new since a symbol's last answer when
// News notification is on and a chart shows the symbol.
func (c *chartEvents) take(s *Shell, set evSettingsValues) {
	c.mu.Lock()
	in := c.inbox
	c.inbox = nil
	c.mu.Unlock()
	for _, a := range in {
		f := c.fetches[a.symbol]
		if f == nil || f.seq != a.seq {
			continue
		}
		f.pending = false
		if a.err != nil {
			continue // what the chart has stays; the next due request asks again
		}
		// Only an answer after one that had the news in it tells: the first with it (a chart's first, or News
		// notification or Latest news just turned on) has only the headlines there were.
		first := !f.newsSeen
		f.newsSeen = f.newsSeen || a.kinds&evNews != 0
		if a.part {
			kept := slices.DeleteFunc(slices.Clone(f.events), func(e market.ChartEvent) bool { return e.Time >= a.from && e.Time < a.to })
			f.events = append(kept, a.events...)
			slices.SortStableFunc(f.events, func(x, y market.ChartEvent) int { return cmp.Compare(x.Time, y.Time) })
			f.heldFrom, f.heldTo = min(f.heldFrom, a.from), max(f.heldTo, a.to)
		} else {
			f.events, f.heldFrom, f.heldTo, f.heldKinds = a.events, a.from, a.to, a.kinds
		}
		f.has = true
		f.ver++
		newest := f.newest
		for _, e := range a.events {
			if e.Kind != market.HeadlineEvent || e.Time <= f.newest {
				continue
			}
			newest = max(newest, e.Time)
			if !first && set.notify && s.showsSymbol(a.symbol) {
				text := ticker(a.symbol) + ": " + e.Title
				c.toasts = append(c.toasts[max(0, len(c.toasts)-evToastsKept+1):], text)
				s.host.Toast(text, kit.Info)
			}
		}
		f.newest = newest
	}
}

// showsSymbol is whether one of the shell's charts shows symbol.
func (s *Shell) showsSymbol(symbol string) bool {
	for _, sl := range s.slots {
		if sl.shown.Symbol == symbol {
			return true
		}
	}
	return false
}

// evBeats is whether an earnings event's EPS is at or over its estimate, and whether it has both as numbers.
func evBeats(e market.ChartEvent) (beat, known bool) {
	if !evKnown(e.EPSActual) || !evKnown(e.EPSEstimate) {
		return false, false
	}
	return *e.EPSActual >= *e.EPSEstimate, true
}

// evDay is whether events of a kind have a date and no time: the sources give their 00:00 UTC.
func evDay(k market.EventKind) bool {
	return k == market.EarningsEvent || k == market.DividendEvent || k == market.SplitEvent
}

// show gives sl's chart the marks of events under the settings, when key isn't what it has.
func (c *chartEvents) show(s *Shell, sl *slot, es *evSlot, key string, events []market.ChartEvent, set evSettingsValues) {
	if es.key == key {
		return
	}
	es.key, es.events = key, events
	th := s.th
	now := s.cfg.Now().Unix()
	var marks []chart.TimeEvent
	for i, e := range events {
		m := chart.TimeEvent{ID: strconv.Itoa(i), Time: e.Time, Kind: string(e.Kind), Title: e.Title, Detail: e.Detail, Day: evDay(e.Kind)}
		switch e.Kind {
		case market.EarningsEvent:
			if !set.earnings {
				continue
			}
			m.Letter, m.Color = "E", th.Muted
			if beat, known := evBeats(e); known && beat {
				m.Color = evBeat
			} else if known {
				m.Color = th.Down
			}
		case market.DividendEvent, market.SplitEvent:
			if e.Kind == market.DividendEvent && !set.dividends || e.Kind == market.SplitEvent && !set.splits {
				continue
			}
			m.Letter, m.Color = "D", evBlue
			if e.Kind == market.SplitEvent {
				m.Letter = "S"
			}
		case market.EconomicEvent:
			if !set.economic || set.onlyFuture && e.Time < now {
				continue
			}
			// The country's code is the mark's letters: the market source's titles start with it.
			m.Letter, m.Color = "·", th.Muted
			if len(e.Title) > 3 && e.Title[2] == ' ' {
				m.Letter = e.Title[:2]
			}
			if set.breaks {
				m.Line = evBreak
				if set.hasColor {
					m.Line = set.breakColor
				}
			}
		case market.HeadlineEvent:
			if !set.news {
				continue
			}
			m.Letter, m.Color = "N", evNewsDark
			if th.Name == "light" {
				m.Color = evNewsLight
			}
		default:
			continue
		}
		marks = append(marks, m)
	}
	sl.chart.SetTimeEvents(marks)
}

// evKindTitles is the card's heading of each kind.
var evKindTitles = map[market.EventKind]string{market.EarningsEvent: "Earnings & Revenue", market.DividendEvent: "Dividends", market.SplitEvent: "Split",
	market.EconomicEvent: "Economic events", market.HeadlineEvent: "Latest updates"}

// openCard opens the card of a clicked mark's events above the mark, which is at in sl's chart.
func (c *chartEvents) openCard(s *Shell, sl *slot, evs []chart.TimeEvent, at image.Rectangle) {
	es := c.slots[sl.id]
	if es == nil {
		return
	}
	var events []market.ChartEvent
	for _, m := range evs {
		if i, err := strconv.Atoi(m.ID); err == nil && i >= 0 && i < len(es.events) {
			events = append(events, es.events[i])
		}
	}
	rows := s.cardRows(sl, events)
	if len(rows) == 0 {
		return
	}
	k := &c.card
	k.rows, k.events, k.picked = rows, evs, -1
	k.stripe = evs[0].Color // the card's left edge is its mark's colour
	k.clicks = make([]widget.Clickable, len(rows))
	th := s.th
	k.popup = kit.Popup{At: at.Add(sl.rect.Min), Place: kit.Above, Gap: 4, Content: func(gtx layout.Context) layout.Dimensions { return k.layout(gtx, th) }}
	s.host.Open(&k.popup)
}

// cardPick does what row i of the card does.
func (c *chartEvents) cardPick(s *Shell, i int) {
	if i < 0 || i >= len(c.card.rows) {
		return
	}
	act := c.card.rows[i].act
	c.card.Close(&s.host)
	switch {
	case act.url != "":
		pages.OpenHeadline(s.cfg.OpenURL, market.NewsItem{URL: act.url})
	case act.figure != "":
		if sl := s.slotByID(act.slot); sl != nil {
			s.within(sl, func() { s.openAlertDialog(s.seedFromEarnings(sl, act.figure)) })
		}
	}
}

// evSettingsValues is Settings › Events as the shell reads it.
type evSettingsValues struct {
	economic, onlyFuture, breaks, news, notify bool
	earnings, dividends, splits                bool
	breakColor                                 color.NRGBA
	hasColor                                   bool
}
