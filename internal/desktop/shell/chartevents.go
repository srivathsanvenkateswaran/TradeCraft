package shell

import (
	"context"
	"image"
	"image/color"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/layout"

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
// leaves what was asked or the answer is five minutes old with news in it, an hour without. A hidden tab
// and a chart behind a maximized one aren't laid out, and ask nothing. An answer is matched by its symbol
// and its request, so one that comes after its chart changed symbol lands nowhere. Compares have no events.
// In a replay the chart shows no event after the cut (chart.SetTimeEvents); News notification is about the
// present, and goes on.
//
// The card is the kit's menu at the mark (P: tradingview.com's is a card of 308 above it, with sections).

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
	from, to int64
	at       time.Time
	seq      uint64 // of the request under way or answered last
	pending  bool
	has      bool
	events   []market.ChartEvent
	ver      uint64
	newest   int64 // the newest headline's time so far
}

// evSlot is what a chart shows of them.
type evSlot struct {
	key    string
	events []market.ChartEvent // those its marks' ids count in
}

// evAnswer is a request's answer.
type evAnswer struct {
	symbol string
	seq    uint64
	events []market.ChartEvent
	err    error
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

	card       kit.Menu
	cardEvents []chart.TimeEvent
	cardActs   []evAct
	toasts     []string // the headlines told so far, the newest last
	sect       evSection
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
	if c.cancel != nil {
		c.cancel()
	}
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
	if i, ok := c.card.Picked(gtx); ok {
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
		f = &evFetch{}
		c.fetches[sym] = f
	}
	age := evAge
	if want&evNews != 0 {
		age = evNewsAge
	}
	covered := f.seq != 0 && want&^f.kinds == 0 && from >= f.from && to <= f.to
	if !s.Hidden() && !(covered && (f.pending || now.Sub(f.at) < age)) {
		if !covered {
			span := max(to-from, 86400)
			lo, hi := from-span, to+span
			if f.seq != 0 && want&^f.kinds == 0 { // what was asked stays asked
				lo, hi = min(lo, f.from), max(hi, f.to)
			}
			f.from, f.to, f.kinds = lo, hi, f.kinds|want
		}
		c.ask(s, sym, f, now)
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

// ask starts a request for f's kinds and span.
func (c *chartEvents) ask(s *Shell, sym string, f *evFetch, now time.Time) {
	c.seq++
	f.seq, f.at, f.pending = c.seq, now, true
	var kinds []market.EventKind
	for _, k := range evKindBits {
		if f.kinds&k.bit != 0 {
			kinds = append(kinds, k.kind)
		}
	}
	seq, from, to, src, ctx, wake := f.seq, f.from, f.to, s.cfg.Market, c.ctx, s.cfg.Wake
	c.mu.Lock()
	c.pending++
	c.mu.Unlock()
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		events, err := src.Events(ctx, sym, from, to, kinds)
		c.mu.Lock()
		c.inbox = append(c.inbox, evAnswer{sym, seq, events, err})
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
		first := !f.has
		f.events, f.has = a.events, true
		f.ver++
		newest := f.newest
		for _, e := range a.events {
			if e.Kind != market.HeadlineEvent || e.Time <= f.newest {
				continue
			}
			newest = max(newest, e.Time)
			if !first && set.notify && s.showsSymbol(a.symbol) {
				text := ticker(a.symbol) + ": " + e.Title
				c.toasts = append(c.toasts, text)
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

// evBeats is whether an earnings event's EPS is over its estimate, and whether its detail has both ("EPS 2.31
// (estimate 2.1)", as the market source writes it).
func evBeats(detail string) (beat, known bool) {
	eps, rest, ok := strings.Cut(strings.TrimPrefix(detail, "EPS "), " (estimate ")
	if !ok {
		return false, false
	}
	a, err1 := strconv.ParseFloat(eps, 64)
	b, err2 := strconv.ParseFloat(strings.TrimSuffix(rest, ")"), 64)
	return a >= b, err1 == nil && err2 == nil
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
		m := chart.TimeEvent{ID: strconv.Itoa(i), Time: e.Time, Kind: string(e.Kind), Title: e.Title, Detail: e.Detail}
		switch e.Kind {
		case market.EarningsEvent:
			if !set.earnings {
				continue
			}
			m.Letter, m.Color = "E", th.Muted
			if beat, known := evBeats(e.Detail); known && beat {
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
var evKindTitles = map[market.EventKind]string{market.EarningsEvent: "Earnings", market.DividendEvent: "Dividends", market.SplitEvent: "Split",
	market.EconomicEvent: "Economic events", market.HeadlineEvent: "Latest news"}

// openCard opens the card of a clicked mark's events at the mark, which is at in sl's chart.
func (c *chartEvents) openCard(s *Shell, sl *slot, evs []chart.TimeEvent, at image.Rectangle) {
	es := c.slots[sl.id]
	if es == nil {
		return
	}
	zone := s.calZone()
	var items []kit.MenuItem
	c.cardActs = c.cardActs[:0]
	add := func(it kit.MenuItem, act evAct) {
		items, c.cardActs = append(items, it), append(c.cardActs, act)
	}
	var last market.EventKind
	alerted := false
	for _, m := range evs {
		i, err := strconv.Atoi(m.ID)
		if err != nil || i < 0 || i >= len(es.events) {
			continue
		}
		e := es.events[i]
		if e.Kind != last {
			add(kit.MenuItem{Header: evKindTitles[e.Kind]}, evAct{})
			last = e.Kind
		}
		day := time.Unix(e.Time, 0).In(zone)
		switch e.Kind {
		case market.HeadlineEvent:
			add(kit.MenuItem{Label: e.Title, Detail: e.Detail}, evAct{url: e.URL})
		case market.EconomicEvent:
			add(kit.MenuItem{Label: e.Title, Detail: day.Format("Jan 2, 15:04") + "  " + e.Detail}, evAct{})
		default:
			add(kit.MenuItem{Label: day.Format("Jan 2, 2006"), Detail: e.Detail}, evAct{})
		}
		// An alert on EPS or revenue is for NYSE, NASDAQ and AMEX symbols (34.3): TradeCraft's US ones.
		if e.Kind == market.EarningsEvent && !alerted && s.hasAlerts() && strings.HasPrefix(sl.shown.Symbol, "US:") {
			alerted = true
			add(kit.MenuItem{Label: "Add alert on EPS…"}, evAct{figure: "eps", slot: sl.id})
			add(kit.MenuItem{Label: "Add alert on revenue…"}, evAct{figure: "revenue", slot: sl.id})
		}
	}
	if len(items) == 0 {
		return
	}
	c.cardEvents = evs
	c.card.Items, c.card.MinWidth = items, 308
	c.card.OpenAt(&s.host, at.Add(sl.rect.Min))
}

// cardPick does what row i of the card does.
func (c *chartEvents) cardPick(s *Shell, i int) {
	if i < 0 || i >= len(c.cardActs) {
		return
	}
	act := c.cardActs[i]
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
