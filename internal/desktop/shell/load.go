package shell

import (
	"context"
	"fmt"
	"image"
	"math"
	"slices"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// loadKey is what a load asked for: a symbol's bars on an interval, as the settings for extended hours and
// ADJ had them for that symbol and interval (extended.go). Shell.keyOf makes one.
type loadKey struct {
	symbol, tf string
	opts       barsOpts
}

// loaded is a load's result: the chart's data and the symbol that was asked for, which the data's may
// differ from when Data resolved it.
type loaded struct {
	slot    uint64 // the id of the slot it is for: a result for another, or for one that is gone, is dropped
	asked   string
	data    *chart.Data
	dropped int // bars cleanBars dropped
	// reached is whether the source said that the symbol's first bar is among the bars (history.go).
	reached bool
	// fresh is how current the source said the bars are (freshbadge.go).
	fresh series.Freshness
	// short is whether the source said that older bars it has were wanted and couldn't be had now, and
	// limited that it has older bars it doesn't join to these.
	short, limited bool
}

// load starts loading bars of symbol on tf. The load before it is cancelled and its result dropped. The
// chart keeps what it shows until the bars arrive, as TradingView's does, with the loading dots in its
// legend. A chart with no bars shows the new symbol's title meanwhile.
//
// The chart gets a copy of the bars (see chart.SetSeries), because Data may hand out its cache's. Times
// are shifted to the local time zone unless the state says UTC.
//
// The chart's live feed stops here, and the next starts when the bars are on screen (applyLoad).
//
// A time that Go to waits to show is dropped by a load of another symbol or interval.
//
// No range tab is marked from here on: the load's bars are shown as a new chart's are. A range that waits
// for another symbol or interval than this load's is dropped; one that waits for this load is shown when
// its bars come (applyLoad). The range tabs, Go to and the history probe are the active chart's: a load of
// another chart leaves them as they are.
//
// The load waits its turn in the window's queue (loadqueue.go), which runs four at once.
func (s *Shell) load(symbol, tf string, bars int) {
	s.stopFeed()
	defer s.retryCompares() // a compare that failed is tried again with the chart's own load
	utc := s.shown.UTC
	s.asked, s.askedBars, s.loadErr, s.loading = s.keyOf(symbol, tf), bars, nil, true
	if s.slot == s.cur() {
		if r := &s.ranges; r.pendingFor != s.asked {
			r.pending = nil
		}
		s.ranges.active = nil
		if g := &s.goTo; g.wait.key != s.asked || g.wait.bars != bars {
			g.wait = goToWait{}
		}
		s.stopProbe(symbol)
	} else {
		s.follow.dropFor(s.asked, bars)
	}
	if s.timeAt != nil && s.timeKey != s.asked { // a moment that waited for another symbol or interval
		s.timeAt = nil
	}
	s.forgetMTF(symbol)
	if d := s.chart.Data(); d == nil || len(d.Bars) == 0 {
		s.chart.SetSeries(&chart.Data{Symbol: symbol, Tf: tf})
	}
	// The load before it is cancelled now, not when this one's turn comes: its result would land on the chart
	// meanwhile. Its goroutine still counts against maxLoads until it returns.
	s.loads.Stop()
	sl, q := s.slot, &s.queue
	q.want(s, sl, func() {
		sl.loads.Start(symbol+" "+tf, func(ctx context.Context) (*loaded, error) {
			defer q.done()
			l, err := s.fetch(ctx, symbol, tf, bars, utc)
			if l != nil {
				l.slot = sl.id
			}
			return l, err
		})
	})
}

// loadComing is whether the chart the shell works on waits for a load: one that waits its turn in the queue, is
// under way, or has ended and wasn't taken yet. Until it is taken the chart shows the bars of the load before,
// which may be of another symbol or interval.
func (s *Shell) loadComing() bool { return s.loads.Busy() || s.queue.waits(s.slot) }

// fetch is a load's work, on the load's goroutine: up to bars bars of symbol on tf from Data, made into
// the chart's data, with times shifted to the local time zone unless utc.
func (s *Shell) fetch(ctx context.Context, symbol, tf string, bars int, utc bool) (*loaded, error) {
	data, now := s.bars(), s.cfg.Now
	ch, err := data.Candles(ctx, symbol, tf, bars)
	if err != nil {
		return nil, err
	}
	// The chart's timeframe is what came back, or what was asked for if that says nothing usable.
	t, perr := series.ParseTf(ch.Tf)
	if perr != nil {
		ch.Tf = tf
		t, _ = series.ParseTf(tf)
	}
	if ch.Symbol == "" {
		ch.Symbol = symbol
	}
	kept, dropped := cleanBars(slices.Clone(ch.Candles))
	if len(kept) == 0 && dropped > 0 {
		// Bars came, but none can be drawn: that is a fault of the data, not a market without any.
		return nil, fmt.Errorf("%d bars had no price", dropped)
	}
	intraday := t.Seconds < 86400
	d := &chart.Data{
		Symbol: ch.Symbol, Tf: ch.Tf, Provider: ch.Provider, Bars: kept, Late: ch.Late,
		Time: scale.TimeFormat{TimeVisible: intraday, SecondsVisible: t.Seconds < 60},
	}
	if !utc {
		d.Shift = scale.Shift(intraday, now())
	}
	return &loaded{asked: symbol, data: d, dropped: dropped, reached: ch.Reached, fresh: ch.Freshness, short: ch.Short, limited: ch.Limited}, nil
}

// cleanBars is bars without those whose open, high, low or close isn't a finite number (1a Ruling KK):
// one such bar leaves Heikin Ashi empty from there on, and the browser would draw it. It reuses bars'
// array, whose order it keeps.
func cleanBars(bars []series.Candle) (kept []series.Candle, dropped int) {
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	kept = bars[:0]
	for _, b := range bars {
		if finite(b.Open) && finite(b.High) && finite(b.Low) && finite(b.Close) {
			kept = append(kept, b)
		}
	}
	return kept, len(bars) - len(kept)
}

// applyLoad shows the latest load's result once it has arrived, and reports whether there was one. A
// failed load empties the chart but for the asked symbol's title, and the chart area says why. When Data
// resolved the symbol to another id, the window shows that id. The state gets it if this window chose the symbol
// and the pane still has the one asked for. A window that wrote it for another one would send the pane as it knows
// it, over what the other one changed meanwhile: a page sends the whole of the key, after a pause.
func (s *Shell) applyLoad() bool {
	r, ok := s.loads.Take()
	if !ok {
		return false
	}
	if r.Err == nil && r.Val.slot != s.slot.id || r.Label != s.asked.symbol+" "+s.asked.tf {
		return false // another chart's, or one this chart no longer asks for
	}
	active := s.slot == s.cur()
	// Bars short of older ones the source has but couldn't give now aren't all: they are asked for again later
	// (hist_more.go).
	s.histLoaded(r.Err == nil && r.Val.short, r.Err == nil && r.Val.limited)
	s.loadedAll = r.Err == nil && !r.Val.short && (r.Val.reached || len(r.Val.data.Bars)+r.Val.dropped < s.askedBars)
	// How the data sources are is asked once the load has ended, whatever it brought.
	s.checkSources()
	// New bars, or none: the indicators are computed again.
	s.studies.due = true
	var waiting *rangeTab
	if active {
		waiting = s.ranges.pending
		s.ranges.pending = nil
	}
	if r.Err != nil {
		if active {
			s.goTo.wait = goToWait{}
		}
		s.follow = follow{}
		s.loadErr, s.emptyLoad = r.Err, true
		s.fresh = series.Freshness{} // no bars, and nothing to say of them
		s.chart.SetSeries(&chart.Data{Symbol: s.asked.symbol, Tf: s.asked.tf})
		s.showDrawings(&s.shown)
		return true
	}
	l := r.Val
	s.fresh = l.fresh
	s.forgetMTF(l.data.Symbol)
	s.emptyLoad = len(l.data.Bars) == 0
	if l.dropped > 0 {
		logf("%s on %s: %d bars without a price were left out", l.data.Symbol, l.data.Tf, l.dropped)
	}
	if s.optsKeepView(l) || active && s.goToKeepsView(l) {
		s.chart.ReplaceSeries(l.data)
	} else {
		s.chart.SetSeries(l.data)
	}
	if len(l.data.Bars) > 0 {
		s.startFeed(l.data)
		if active {
			s.learnFromLoad(l)
		}
		switch {
		case waiting == nil:
		case s.rangeTf(waiting) != s.asked.tf:
			// All's load has told the history, and with it that All belongs on another interval: go on to
			// it, as a click on tradingview.com's All would have at once.
			s.showRange(waiting)
		default:
			s.applyRange(waiting)
		}
	}
	if active {
		s.goToLoaded(l)
		s.follow = follow{} // what waited for this chart as a follower is the active chart's now, or gone
	} else if len(l.data.Bars) > 0 {
		s.followLoaded()
	} else {
		s.follow = follow{}
	}
	if got := l.data.Symbol; got != l.asked && s.shown.Symbol == l.asked {
		// The shown view has it first, so that the write doesn't load the chart again.
		s.shown.Symbol, s.asked.symbol = got, got
		s.resolved = resolvedSymbol{l.asked, got}
		if s.chose {
			s.change(func(*state.State, *state.Pane) {}) // which writes it (update)
		}
	}
	s.showDrawings(&s.shown) // the drawings of the symbol whose bars came
	return true
}

// The chart area's message, from TradingView's card over an empty chart (measurements file, section 14.2):
// a title, a line of text under it and a button under that, centred in the chart.
const (
	msgTitleSize = unit.Sp(18)
	msgTextSize  = unit.Sp(16)
	msgLine      = unit.Dp(24) // both lines' height
	msgGap       = unit.Dp(12) // under the title
	msgMaxWidth  = unit.Dp(640)
	msgPadding   = unit.Dp(12) // the card's, around the text
	msgButtonGap = unit.Dp(20) // between the text and the button
)

// changeSymbol is the button under the message: TradingView's words.
const changeSymbol = "Change symbol"

// message is what the chart area says, title first, or "" when it has something to show or is loading.
// another is whether another symbol may help, which the button under the message then offers. It goes by
// s.loading, which is as of the start of the frame, and the chart's Status, which is as of its Layout in
// this frame.
func (s *Shell) message() (title, detail string, another bool) {
	if s.loading {
		return "", "", false
	}
	if s.loadErr != nil {
		return fmt.Sprintf("Couldn't load %s on %s.", s.asked.symbol, s.asked.tf), s.failureDetail(), true
	}
	switch s.chart.Status() {
	case chart.NoBars:
		return "No data for this symbol and timeframe.", "", true
	case chart.NothingToShow:
		return "This chart type's box size is too small for these bars.", "", false
	}
	return "", "", false
}

// layoutMessage draws the message over the chart, which has been laid out in this frame so that its
// Status is current.
func (s *Shell) layoutMessage(gtx layout.Context) {
	title, detail, another := s.message()
	r := s.rect
	// The button's clicks are read also when it isn't drawn any more, so that none is left for later.
	for s.msgButton.Clicked(gtx) {
		if another && s.header.onSymbol != nil {
			s.header.onSymbol()
		}
	}
	s.keyOfferEvents(gtx)
	if title == "" || r.Empty() {
		return
	}
	width := min(gtx.Dp(msgMaxWidth), r.Dx()-2*gtx.Dp(msgPadding))
	if width <= 0 {
		return
	}
	line := gtx.Dp(msgLine)
	head := s.centredText(gtx, title, msgTitleSize, font.SemiBold, width, line)
	height := head.size.Y
	var body centred
	if detail != "" {
		body = s.centredText(gtx, detail, msgTextSize, font.Normal, width, line)
		height += gtx.Dp(msgGap) + body.size.Y
	}
	// The button, as under tradingview.com's message for a symbol that doesn't exist: the kit's main
	// button, which is its 34 dp with the inverted fill.
	var button op.CallOp
	var buttonSize image.Point
	if another {
		s.msgButton.Kind, s.msgButton.Label = kit.Primary, changeSymbol
		bgtx := gtx
		bgtx.Constraints = layout.Constraints{Max: image.Pt(width, r.Dy())}
		m := op.Record(gtx.Ops)
		buttonSize = s.msgButton.Layout(bgtx, s.th).Size
		button = m.Stop()
		height += gtx.Dp(msgButtonGap) + buttonSize.Y
	}
	// The key a source lacks, offered between the text and the button (loadfailure.go).
	offer, offered := s.keyOffer(gtx, width)
	if offered {
		height += gtx.Dp(msgGap) + offer.size.Y
	}
	// A chart too low for the whole card, as in a grid of many charts, keeps the title: the button goes first,
	// then the line under the title (P until measurements [P]).
	if height > r.Dy() && another {
		another, height = false, height-gtx.Dp(msgButtonGap)-buttonSize.Y
	}
	if height > r.Dy() && offered {
		offered, height = false, height-gtx.Dp(msgGap)-offer.size.Y
	}
	if height > r.Dy() && detail != "" {
		detail, height = "", height-gtx.Dp(msgGap)-body.size.Y
	}
	y := r.Min.Y + (r.Dy()-height)/2
	head.add(gtx.Ops, image.Pt(r.Min.X+(r.Dx()-head.size.X)/2, y))
	y += head.size.Y
	if detail != "" {
		y += gtx.Dp(msgGap)
		body.add(gtx.Ops, image.Pt(r.Min.X+(r.Dx()-body.size.X)/2, y))
		y += body.size.Y
	}
	if offered {
		y += gtx.Dp(msgGap)
		offer.add(gtx.Ops, image.Pt(r.Min.X+(r.Dx()-offer.size.X)/2, y))
		y += offer.size.Y
	}
	if another {
		t := op.Offset(image.Pt(r.Min.X+(r.Dx()-buttonSize.X)/2, y+gtx.Dp(msgButtonGap))).Push(gtx.Ops)
		button.Add(gtx.Ops)
		t.Pop()
	}
}

// centred is text recorded by centredText, to be put at the top left of its box.
type centred struct {
	call op.CallOp
	size image.Point
}

func (c centred) add(ops *op.Ops, at image.Point) {
	defer op.Offset(at).Push(ops).Pop()
	c.call.Add(ops)
}

// centredText records s broken between words into lines of at most width px, each line centred in the
// box, which is as wide as the longest line, and lineHeight px high (kit's Centred).
func (s *Shell) centredText(gtx layout.Context, str string, size unit.Sp, weight font.Weight, width, lineHeight int) centred {
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	m := op.Record(gtx.Ops)
	d := s.th.Centred(cgtx, str, size, weight, lineHeight, s.th.Text)
	return centred{m.Stop(), d.Size}
}
