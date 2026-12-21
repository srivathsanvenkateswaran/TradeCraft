package shell

import (
	"context"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/market"
	"tradecraft/internal/seasonals"
	"tradecraft/internal/series"
)

// The details of the chart's symbol under the watchlist, as TradingView's "Watchlist, details, and news" has
// them (measurements 6.1, 6.4 and 32.8): under the list a split handle of 5 with ns-resize, then a column that
// scrolls, 16 in: the ticker in a head of 48, the name and exchange, the type, the price with its currency,
// the change, the market's session, Volume and Avg. volume (30D), the key stats, the headlines and the
// seasonals. The symbol is the active chart's: another chart made active shows its symbol.
//
// The figures come from market.Source (Details, News) and the seasonals from a day's bars (Data.Candles), each
// on a goroutine of its own whose answer waits in an inbox for the next frame and is matched by the symbol it
// was asked for. A change of symbol cancels what is under way. The pane asks nothing while it is collapsed,
// while the page isn't on screen (only the page's layout asks) and while its tab is hidden: each desktop tab
// has its own pane. In replay it shows the market's present figures (P).
//
// The split's place and whether the pane is open are the panels' preferences, which the desktop's tabs share.
// A binary without a market source (Config.Market nil) has no details: the list keeps the whole page.
//
// What TradingView has and TradeCraft leaves out: the logo, the head's three buttons (one of ours collapses the
// pane, P), Key facts, EPS, dividends, the income statement, technicals, the analyst rating, bonds, options and
// the profile. A headline opens the publisher's page (overview, decision 19), not TradingView's News view.

// The pane's lengths in dp: 6.4 and 32.8 where measured, (P) where not.
const (
	detailsHandle = 5 // the split handle's height (6.4)
	// At first the list takes detailsListShare of every detailsShareOf of the panel's height: the handle is at
	// 378 of a panel of 758 (6.4), and at the same share in another (P).
	detailsListShare = 378
	detailsShareOf   = 758
	detailsHead      = 48 // the head with the ticker (6.4)
	detailsPad       = 16 // the column's sides (32.8)
	detailsMinBody   = 100
	// detailsMinList is what the list keeps: its head, its titles and two rows (P).
	detailsMinList = wlHeadHeight + wlTitlesHeight + 2*wlRowHeight
	detailsButton  = 38 // the head's button (6.4: three of 38)
	detailsGap     = 16 // between two parts of the column (P)
	detailsStatRow = 24 // a key stat's row (32.8: 24 apart)
	// As measured on TradingView Desktop (47.3): the session's icon, and the volume bar, 6 high with round
	// ends, 4 under the values and 4 over what follows.
	detailsSessionIcon  = 18
	detailsVolumeBarH   = 6
	detailsVolumeBarGap = 4
	// detailsScrollbar is the kit's scrollbar's width, at the column's right edge.
	detailsScrollbar = 8
	// detailsRefresh is how old the figures may be when the pane is shown again before it asks anew (P).
	detailsRefresh = time.Minute
	// detailsNews is how many headlines the pane shows (P: TradingView's card has one, its News view more).
	detailsNews = 3
	// detailsDays is the day's bars asked for the seasonals: ten years of trading days.
	detailsDays = 2600
)

// The head's button's names, its tooltip (our words, P).
const (
	detailsCollapseName = "Collapse details"
	detailsExpandName   = "Show details"
	detailsMoreNews     = "More news"
)

// The volume's labels and bar, as measured on TradingView Desktop in the dark theme (47.3): the labels #707070
// (section 6.4 has #8c8c8c for the light theme), the bar #26c6da with the day's part #3179f5. The bar's light
// colours weren't seen and are the same (P).
var (
	detailsLabelDark  = theme.Hex("#707070")
	detailsLabelLight = theme.Hex("#8c8c8c")
	detailsVolumeRest = theme.Hex("#26c6da")
	detailsVolumePart = theme.Hex("#3179f5")
)

// detailsSession is the session line's word and colour for a market state: "Market open" #089981 (6.4) and
// "Pre-market" #fb8c00 (32.8) measured, the others ours (P).
type detailsSession struct {
	word string
	col  color.NRGBA
}

var detailsSessionWords = map[market.MarketStatus]detailsSession{
	market.Open:       {"Market open", theme.Hex("#089981")},
	market.PreMarket:  {"Pre-market", theme.Hex("#fb8c00")},
	market.PostMarket: {"Post-market", theme.Hex("#2962ff")},
	market.Closed:     {"Market closed", theme.Hex("#8c8c8c")},
	market.Holiday:    {"Market closed", theme.Hex("#8c8c8c")},
}

// The parts an answer can be.
const (
	detailsFigures = iota
	detailsHeadlines
	detailsBars
)

// detailsPart is one answer: of the request seq, for symbol.
type detailsPart struct {
	seq    uint64
	symbol string
	kind   int
	det    market.Details
	news   market.NewsPage
	bars   []series.Candle
	err    error
}

// detailsPane is the pane's state, kept while the window is open. It is part of the watchlist.
type detailsPane struct {
	// rect and handle are where the pane and its handle were in the last frame, in px of the window; empty
	// without a pane.
	rect, handle image.Rectangle
	// volumeBar is where the volume's bar was in the last frame, in px of the window; empty without one.
	volumeBar image.Rectangle
	resizer   kit.Resizer
	toggle    kit.Button
	// height is the pane's height in dp as the user dragged it, 0 for none yet; closed is whether it is
	// collapsed to its head; read is whether they were read from the preferences.
	height int
	closed bool
	read   bool
	laid   int // the height laid out last, in dp

	// What is asked and shown: symbol is the chart's symbol the figures are of, asked when the request for it
	// went out. seq counts the requests; an answer of another one is dropped.
	symbol  string
	asked   time.Time
	cancel  context.CancelFunc
	seq     uint64
	pending atomic.Int32
	wg      sync.WaitGroup // the questions' goroutines, which Close waits for
	shut    atomic.Bool    // the shell is closed: nothing more is asked, also by a frame laid out after it
	mu      sync.Mutex
	inbox   []detailsPart

	det     market.Details
	hasDet  bool
	detErr  error
	news    market.NewsPage
	hasNews bool
	newsErr error
	seas    seasonals.Result
	hasSeas bool
	seasErr error

	rows      []headlineRow
	headlines []kit.Area
	more      kit.Area
	seasArea  kit.Area
	monthly   bool // the seasonals show the monthly table under the chart (P: a click on the chart)

	// ask starts a question of the request on screen, with its context ctx; seasAsked is whether the seasonals'
	// bars were asked for.
	ask       func(kind int, fetch func(*detailsPart))
	ctx       context.Context
	seasAsked bool
	view      int // the column's height on screen, in px, as of the last frame

	hover   bool // the pointer is over the column
	off     int  // the column's scroll, in px
	content int  // the column's height in px, as of the last frame
	sb      kit.Scrollbar
}

// busy is whether an answer is under way or waits to be taken.
func (p *detailsPane) busy() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pending.Load() > 0 || len(p.inbox) > 0
}

// readDetailsPrefs takes the pane's height and state from the preferences, once.
func (s *Shell) readDetailsPrefs() {
	p := &s.watchlist.details
	if p.read {
		return
	}
	p.read = true
	s.prefs.view(func(pr *Prefs) {
		p.height = pr.Panels.DetailsH
		p.closed = pr.Panels.DetailsOpen != nil && !*pr.Panels.DetailsOpen
	})
}

// setDetailsOpen opens or collapses the pane, and remembers it.
func (s *Shell) setDetailsOpen(open bool) {
	p := &s.watchlist.details
	p.closed = !open
	s.prefs.change(func(pr *Prefs) bool {
		was := pr.Panels.DetailsOpen == nil || *pr.Panels.DetailsOpen
		if was == open {
			return false
		}
		if open {
			pr.Panels.DetailsOpen = nil
		} else {
			pr.Panels.DetailsOpen = &open
		}
		return true
	})
	s.cfg.Wake()
}

// setDetailsHeight remembers the pane's height in dp.
func (s *Shell) setDetailsHeight(h int) {
	s.watchlist.details.height = h
	s.prefs.change(func(pr *Prefs) bool {
		if pr.Panels.DetailsH == h {
			return false
		}
		pr.Panels.DetailsH = h
		return true
	})
}

// splitWatchPage parts the watchlist's page at r, in px of the window, into the list and the details, with
// the handle between them; the details are empty when there are none. It reads the handle's drag.
func (s *Shell) splitWatchPage(gtx layout.Context, r image.Rectangle) (list, details image.Rectangle) {
	p := &s.watchlist.details
	p.rect, p.handle = image.Rectangle{}, image.Rectangle{}
	if !s.hasMarket() {
		return r, image.Rectangle{}
	}
	s.readDetailsPrefs()
	scale := max(gtx.Metric.PxPerDp, 1e-6)
	avail := int(math.Round(float64(float32(r.Dy()) / scale))) // the page's height in dp
	if avail < detailsMinList+detailsHandle+detailsHead {
		return r, image.Rectangle{}
	}
	if p.toggle.Clicked(gtx) {
		s.setDetailsOpen(p.closed)
	}
	h := detailsHead
	if !p.closed {
		rz := &p.resizer
		rz.Vertical = true
		rz.Limits = kit.Limits{Min: detailsHead + detailsMinBody, KeepRest: detailsMinList + detailsHandle,
			Fallback: avail - avail*detailsListShare/detailsShareOf - detailsHandle}
		_, _, released := rz.Update(gtx, p.laid, avail)
		h = p.height
		if h == 0 {
			h = rz.Limits.Fallback
		}
		switch {
		case released && rz.Moved():
			h = kit.ClampSize(rz.Wanted(), avail, rz.Limits)
			s.setDetailsHeight(h)
		case rz.Dragging() && rz.Moved():
			h = rz.Wanted()
		}
		h = kit.ClampSize(h, avail, rz.Limits)
	}
	p.laid = h
	dh := gtx.Dp(unit.Dp(h))
	details = image.Rect(r.Min.X, r.Max.Y-dh, r.Max.X, r.Max.Y)
	list = image.Rect(r.Min.X, r.Min.Y, r.Max.X, details.Min.Y)
	if !p.closed {
		p.handle = image.Rect(r.Min.X, details.Min.Y-gtx.Dp(detailsHandle), r.Max.X, details.Min.Y)
		list.Max.Y = p.handle.Min.Y
	}
	p.rect = details
	return list, details
}

// detailsSymbol is the symbol the pane shows: the active chart's.
func (s *Shell) detailsSymbol() string { return s.cur().shown.Symbol }

// askDetails asks for the figures, the headlines and the bars of the pane's symbol when it hasn't them: a new
// symbol cancels what was asked for the last one. Nothing is asked while the pane is collapsed or the tab is
// hidden; the page's layout, the only caller, runs only while the page is on screen.
func (s *Shell) askDetails() {
	p := &s.watchlist.details
	sym := s.detailsSymbol()
	if p.closed || s.Hidden() || sym == "" || p.shut.Load() {
		return
	}
	now := s.cfg.Now()
	if sym == p.symbol && (p.cancel != nil && now.Sub(p.asked) < detailsRefresh || p.busy()) {
		return
	}
	if sym != p.symbol {
		p.det, p.hasDet, p.detErr = market.Details{}, false, nil
		p.news, p.hasNews, p.newsErr = market.NewsPage{}, false, nil
		p.seas, p.hasSeas, p.seasErr = seasonals.Result{}, false, nil
		p.rows, p.off, p.monthly = nil, 0, false
	}
	if p.cancel != nil {
		p.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.symbol, p.asked, p.cancel = sym, now, cancel
	p.seq++
	seq, src, data, wake := p.seq, s.cfg.Market, s.cfg.Data, s.cfg.Wake
	ask := func(kind int, fetch func(*detailsPart)) {
		p.pending.Add(1)
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			part := detailsPart{seq: seq, symbol: sym, kind: kind}
			fetch(&part)
			p.mu.Lock()
			p.inbox = append(p.inbox, part)
			p.pending.Add(-1)
			p.mu.Unlock()
			wake()
		}()
	}
	ask(detailsFigures, func(part *detailsPart) { part.det, part.err = src.Details(ctx, sym) })
	ask(detailsHeadlines, func(part *detailsPart) {
		part.news, part.err = src.News(ctx, market.NewsQuery{Symbol: sym, Limit: detailsNews})
	})
	p.ask = ask
	p.ctx = ctx
	p.seasAsked = false
	_ = data
}

// askSeasonals asks for the day's bars of the seasonals, once for the pane's symbol: when their section comes
// into view after the symbol's figures came, as TradingView's details fill their sections while they are
// scrolled to (P). A symbol whose source has no figures for it gets no seasonals either.
func (s *Shell) askSeasonals() {
	p := &s.watchlist.details
	if p.seasAsked || !p.hasDet || p.ask == nil || p.closed || s.Hidden() || p.shut.Load() {
		return
	}
	p.seasAsked = true
	sym, ctx, data := p.symbol, p.ctx, s.cfg.Data
	p.ask(detailsBars, func(part *detailsPart) {
		c, err := data.Candles(ctx, sym, "1D", detailsDays)
		part.bars, part.err = c.Candles, err
	})
}

// takeDetails takes the answers that came, in a frame: those of the request that is the pane's.
func (s *Shell) takeDetails() {
	p := &s.watchlist.details
	p.mu.Lock()
	in := p.inbox
	p.inbox = nil
	p.mu.Unlock()
	for _, a := range in {
		if a.seq != p.seq || a.symbol != p.symbol {
			continue
		}
		switch a.kind {
		case detailsFigures:
			p.det, p.hasDet, p.detErr = a.det, a.err == nil, a.err
		case detailsHeadlines:
			p.news, p.hasNews, p.newsErr = a.news, a.err == nil, a.err
			p.rows = s.headlineRows(a.news.Items)
		case detailsBars:
			p.seasErr = a.err
			if a.err == nil {
				p.seas, p.hasSeas = seasonals.Of(a.bars, s.seasonalsYear()), true
			}
		}
	}
}

// detailsEvents reads the clicks on the pane's headlines, More news and the seasonals' chart. It runs before
// the pane is drawn.
func (s *Shell) detailsEvents(gtx layout.Context) {
	p := &s.watchlist.details
	for i := range p.headlines {
		if p.headlines[i].Clicked(gtx) && i < len(p.rows) && p.rows[i].URL != "" && s.cfg.OpenURL != nil {
			s.cfg.OpenURL(p.rows[i].URL)
		}
	}
	if p.more.Clicked(gtx) {
		s.openPage(newsFlowOf(p.symbol))
	}
	if p.seasArea.Clicked(gtx) {
		p.monthly = !p.monthly
	}
}

// layoutDetails draws the pane at r, in px of the window, and its handle.
func (s *Shell) layoutDetails(gtx layout.Context, r image.Rectangle) {
	p, th := &s.watchlist.details, s.th
	if r.Empty() {
		return
	}
	s.takeDetails()
	s.askDetails()
	s.detailsEvents(gtx)
	dp := gtx.Dp

	if !p.handle.Empty() {
		// The handle is the page's colour, a gap between the list and the details (6.1), and drags their split.
		paint.FillShape(gtx.Ops, th.Page, clip.Rect(p.handle).Op())
		hgtx := gtx
		hgtx.Constraints = layout.Exact(p.handle.Size())
		t := op.Offset(p.handle.Min).Push(gtx.Ops)
		p.resizer.Add(hgtx)
		t.Pop()
	}

	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	size := r.Size()
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Max: size}.Op())

	// The head: the ticker, and at the right the button that collapses the pane or opens it.
	head := min(size.Y, dp(detailsHead))
	sym := s.detailsSymbol()
	tk := ticker(sym)
	textH := th.Measure(gtx, "", kit.Heavy).Y
	b := &p.toggle
	b.Kind, b.Icon = kit.Bar, icons.ChevronDown
	b.Tip = kit.Tip{Name: detailsCollapseName, Side: kit.Above}
	if p.closed {
		b.Icon, b.Tip.Name = icons.ChevronUp, detailsExpandName
	}
	side := dp(detailsButton)
	bx := size.X - dp(wlAddRight) - side
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, bx-dp(detailsPad)), head)}
	t := op.Offset(image.Pt(dp(detailsPad), (head-textH)/2)).Push(gtx.Ops)
	th.Label(lgtx, tk, kit.Heavy, th.Text)
	t.Pop()
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(side, side))
	t = op.Offset(image.Pt(bx, (head-side)/2)).Push(gtx.Ops)
	b.Layout(bgtx, th)
	t.Pop()
	if p.closed || size.Y <= head {
		return
	}

	// The column under the head scrolls.
	view := image.Rect(0, head, size.X, size.Y)
	p.view = view.Dy()
	defer clip.Rect(view).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.off)
	most := max(0, p.content-view.Dy())
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.off, Kinds: pointer.Scroll | pointer.Enter | pointer.Leave | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -p.off, Max: most - p.off}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			switch e.Kind {
			case pointer.Scroll:
				p.off += int(math.Round(float64(e.Scroll.Y)))
			case pointer.Enter:
				p.hover = true
			default:
				p.hover = false
			}
		}
	}
	// A drag of the scrollbar's thumb in the last frame.
	if d := p.sb.ScrollDistance(); d != 0 {
		p.off += int(math.Round(float64(d * float32(p.content))))
	}
	p.off = min(max(p.off, 0), most)
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, 1<<20)}
	p.content = s.layoutDetailsColumn(cgtx, size.X)
	if !p.volumeBar.Empty() {
		p.volumeBar = p.volumeBar.Add(r.Min).Add(image.Pt(0, head-p.off))
	}
	call := m.Stop()
	t = op.Offset(image.Pt(0, head-p.off)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	if p.content > view.Dy() {
		// The kit's scrollbar at the column's right edge, its thumb shown while the pointer is over the pane.
		sgtx := gtx
		sgtx.Constraints = layout.Exact(view.Size())
		t = op.Offset(image.Pt(view.Max.X-dp(detailsScrollbar), view.Min.Y)).Push(gtx.Ops)
		start := float32(p.off) / float32(p.content)
		kit.Scroll(sgtx, th, &p.sb, p.hover || p.sb.Dragging(), start, start+float32(view.Dy())/float32(p.content))
		t.Pop()
	}
}

// detailsLine draws text on a line height dp high at x, y, in px of the column, and returns its width. A text
// too long for the column goes on over more lines of that height: the column has a name of any length.
func (s *Shell) detailsLine(gtx layout.Context, x, y int, text string, style kit.TextStyle, col color.NRGBA, height int) image.Point {
	size, weight := unit.Sp(13), s.th.Font.Weight
	switch style {
	case kit.Small:
		size, weight = 12, s.th.SmallWeight
	case kit.Emphasis:
		weight = font.SemiBold
	case kit.Roomy:
		size = 14
	}
	room := max(1, gtx.Constraints.Max.X-x-gtx.Dp(detailsPad))
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(room, 1<<20)}
	if s.th.Measure(gtx, text, style).X > room {
		// Over more lines, from the left, each of the style's own height.
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		d := s.th.Wrapped(lgtx, text, style, col)
		t.Pop()
		return d.Size
	}
	return s.detailsBig(lgtx, x, y, text, size, weight, col, height)
}

// detailsBig draws text in sp size and weight on a line of height dp at x, y, and returns its size.
func (s *Shell) detailsBig(gtx layout.Context, x, y int, text string, size unit.Sp, weight font.Weight, col color.NRGBA, height int) image.Point {
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	d := s.th.Centred(gtx, text, size, weight, gtx.Dp(unit.Dp(height)), col)
	t.Pop()
	return d.Size
}

// layoutDetailsColumn draws the column's parts from its top, width px wide, and returns its height.
func (s *Shell) layoutDetailsColumn(gtx layout.Context, width int) int {
	p, th := &s.watchlist.details, s.th
	dp := gtx.Dp
	x, y := dp(detailsPad), 0
	sym := s.detailsSymbol()
	d := p.det
	if d.Symbol != "" && d.Symbol != sym && !p.hasDet {
		d = market.Details{}
	}

	// The name and the exchange, the type, then the sector and the industry (32.8).
	var name []string
	if d.Name != "" {
		name = append(name, d.Name)
	}
	if d.Exchange != "" {
		name = append(name, d.Exchange)
	}
	if len(name) > 0 {
		y += s.detailsLine(gtx, x, y, strings.Join(name, " · "), kit.Small, th.Text, 22).Y
	}
	if d.Type != "" {
		y += s.detailsLine(gtx, x, y, detailsTypeWord(d.Type), kit.Small, theme.Hex("#8c8c8c"), 17).Y
	}
	var sector []string
	for _, v := range []string{d.Sector, d.Industry} {
		if v != "" {
			sector = append(sector, v)
		}
	}
	if len(sector) > 0 {
		y += s.detailsLine(gtx, x, y, strings.Join(sector, " · "), kit.Small, theme.Hex("#9c9c9c"), 17).Y
	}

	// The price with its currency and the data's letter, then the change: the watchlist row's, which follow
	// the chart's live price (detailsQuote).
	price, chg, pct, fresh, ok := s.detailsQuote(sym, d)
	y += dp(8)
	if ok {
		last := priceText(sym, price)
		w := s.detailsBig(gtx, x, y, last, 28, font.SemiBold, th.Text, 36).X
		// After the price, two lines of 16: the data's letter over the currency (47.3).
		cx := x + w + dp(4)
		if letter, show := pages.FreshMark(fresh); show {
			s.detailsLine(gtx, cx, y, letter, kit.Small, theme.Hex("#ff9800"), 16)
		}
		if d.Currency != "" {
			s.detailsLine(gtx, cx, y+dp(16), d.Currency, kit.Small, th.Text, 16)
		}
		y += dp(36)
		col := th.Text
		switch {
		case chg > 0 || chg == 0 && pct > 0:
			col = theme.Hex("#22ab94")
		case chg < 0 || chg == 0 && pct < 0:
			col = th.Down
		}
		// The amount and the percent, 8 apart (47.3).
		cw := s.detailsBig(gtx, x, y, detailsMinus(watch.FormatChangeAs(chg, last)), 16, font.SemiBold, col, 24).X
		s.detailsBig(gtx, x+cw+dp(8), y, detailsMinus(watch.FormatPct(pct)), 16, font.SemiBold, col, 24)
		y += dp(24)
		y += s.detailsExtended(gtx, x, y, sym, d.Currency)
	}
	// The session, as the market's tables say now: the legend's market item's (marketstatus.go).
	if st, _ := s.statusFor(sym, s.cfg.Now()); detailsSessionWords[st].word != "" {
		// The market item's icon in a box of 18, then the words (47.3).
		w := detailsSessionWords[st]
		if ic := marketLooks[st].icon; ic != nil {
			t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			ic.Draw(gtx, detailsSessionIcon, w.col)
			t.Pop()
		}
		s.detailsLine(gtx, x+dp(detailsSessionIcon), y, w.word, kit.Body, w.col, 18)
		y += dp(18)
	}

	// What is missing of the figures, and why.
	if m := d.Missing; m != nil {
		y += dp(detailsGap)
		y += s.detailsMissing(gtx, y, width, *m)
	} else if p.detErr != nil && p.symbol == sym {
		y += dp(detailsGap)
		y += s.detailsMissing(gtx, y, width, market.Missing{What: "Details of " + sym, Why: p.detErr.Error()})
	}

	// Volume at the left and Avg. volume (30D) at the right edge, each over its value, and under them a bar
	// of how the volume compares with the average (47.3). Then the key stats.
	p.volumeBar = image.Rectangle{}
	if d.Volume != 0 || d.AvgVolume30 != 0 {
		y += dp(detailsGap)
		label := detailsLabelDark
		if th.Name == "light" {
			label = detailsLabelLight
		}
		right := width - x
		s.detailsLine(gtx, x, y, "Volume", kit.Small, label, 16)
		s.detailsLine(gtx, x, y+dp(16), detailsVolume(d.Volume), kit.Body, th.Text, 18)
		const avgName = "Avg. volume (30D)"
		avg := detailsVolume(d.AvgVolume30)
		s.detailsLine(gtx, right-th.Measure(gtx, avgName, kit.Small).X, y, avgName, kit.Small, label, 16)
		s.detailsLine(gtx, right-th.Measure(gtx, avg, kit.Body).X, y+dp(16), avg, kit.Body, th.Text, 18)
		y += dp(34 + detailsVolumeBarGap)
		bar := image.Rect(x, y, right, y+dp(detailsVolumeBarH))
		kit.Fill(gtx, bar, dp(detailsVolumeBarH)/2, detailsVolumeRest)
		if part := int(math.Round(detailsVolumeShare(d.Volume, d.AvgVolume30) * float64(bar.Dx()))); part > 0 {
			cl := clip.UniformRRect(bar, dp(detailsVolumeBarH)/2).Push(gtx.Ops)
			kit.Fill(gtx, image.Rect(bar.Min.X, bar.Min.Y, bar.Min.X+part, bar.Max.Y), 0, detailsVolumePart)
			cl.Pop()
		}
		p.volumeBar = bar // in the column; layoutDetails moves it to the window
		y += dp(detailsVolumeBarH + detailsVolumeBarGap)
	}
	if len(d.Stats) > 0 {
		y += dp(detailsGap)
		s.detailsLine(gtx, x, y, "Key stats", kit.Emphasis, th.Text, 17)
		y += dp(17)
		for _, st := range d.Stats {
			v := st.Value
			if v == "" {
				v = strconv.FormatFloat(st.Num, 'f', -1, 64) + st.Unit
			}
			s.detailsLine(gtx, x, y, st.Name, kit.Body, th.Text, detailsStatRow)
			vw := th.Measure(gtx, v, kit.Emphasis).X
			s.detailsLine(gtx, width-x-vw, y, v, kit.Emphasis, th.Text, detailsStatRow)
			y += dp(detailsStatRow)
		}
		y += dp(headlineGap) + s.finDetailsLink(gtx, y+dp(headlineGap), width) // More financials (financials.go)
	}

	// The headlines.
	y += dp(detailsGap)
	y += s.layoutHeadlines(gtx, y, width)

	// The seasonals.
	y += dp(detailsGap)
	y += s.layoutSeasonals(gtx, y, width)
	return y + dp(detailsGap)
}

// detailsExtended draws, at x, y, the last trade of sym outside the regular session when its quote has one, and
// returns the height it took: as tradingview.com's details have it in pre-market (measured 21 Dec 2026), 12
// under the regular change, the price in 20 semibold on a line of 24, the currency in 12 4 after it, then the
// change from the regular close and its percent in 16 semibold, 8 apart. The session's line under it says
// which hours they are.
func (s *Shell) detailsExtended(gtx layout.Context, x, y int, sym, currency string) int {
	q := s.watchlist.quotes[sym]
	if q == nil || q.ext <= 0 {
		return 0
	}
	th, dp := s.th, gtx.Dp
	y += dp(detailsExtGap)
	last := priceText(sym, q.ext)
	cx := x + s.detailsBig(gtx, x, y, last, 20, font.SemiBold, th.Text, 24).X + dp(4)
	if currency != "" {
		cx += s.detailsLine(gtx, cx, y+dp(6), currency, kit.Small, th.Text, 16).X
	}
	col := th.Text
	switch {
	case q.extPct > 0:
		col = theme.Hex("#22ab94")
	case q.extPct < 0:
		col = th.Down
	}
	chg := q.ext - q.price
	cx += dp(8)
	cw := s.detailsBig(gtx, cx, y, detailsMinus(watch.FormatChangeAs(chg, last)), 16, font.SemiBold, col, 24).X
	s.detailsBig(gtx, cx+cw+dp(8), y, detailsMinus(watch.FormatPct(q.extPct)), 16, font.SemiBold, col, 24)
	return dp(detailsExtGap) + dp(24)
}

// detailsExtGap is the space over the details' extended-hours line (measured, see detailsExtended).
const detailsExtGap = 12

// detailsQuote is the price and the day's change the details show of sym, and whether there is a price: the
// watchlist row's (Shell.rowQuote), whose price is the chart's live one when the chart has it, so that the
// details, the row, the chart's price line and its legend say the same, as tradingview.com's do. The source's
// figures d, which are asked for once in detailsRefresh, give only what the row hasn't: the close the change
// is from, when the symbol has no quote of its own, and the price, when there is no live one either.
func (s *Shell) detailsQuote(sym string, d market.Details) (price, chg, pct float64, fresh series.Freshness, ok bool) {
	q := s.rowQuote(sym)
	if q != nil && !math.IsNaN(q.pct) {
		return q.price, q.change, q.pct, q.fresh, true
	}
	if d.Price != 0 {
		price, fresh = d.Price, d.Fresh
		if q != nil { // the chart's live price, without a change of its own
			price = q.price
		}
		if d.Change == 0 && d.ChangePct != 0 {
			// CoinGecko's figures, which stand in when the daily bars failed: a percent of the rolling 24
			// hours and no close, so no day's change rather than another basis's.
			return price, math.NaN(), math.NaN(), fresh, true
		}
		prev := d.Price - d.Change
		return price, price - prev, (price - prev) / prev * 100, fresh, true
	}
	if q != nil {
		return q.price, q.change, q.pct, q.fresh, true
	}
	return 0, 0, 0, series.Freshness{}, false
}

// detailsMissing draws m in the column at y and returns its height.
func (s *Shell) detailsMissing(gtx layout.Context, y, width int, m market.Missing) int {
	h := gtx.Dp(120)
	t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Exact(image.Pt(width, h))
	s.missingView(mgtx, m)
	t.Pop()
	return h
}

// detailsTypeWord is a Details' type as the pane names it.
func detailsTypeWord(t string) string {
	switch t {
	case "forex":
		return "Forex"
	case "crypto":
		return "Crypto"
	case "fund":
		return "Fund"
	case "futures":
		return "Futures"
	case "index":
		return "Index"
	case "stock":
		return "Stock"
	}
	if t == "" {
		return ""
	}
	return strings.ToUpper(t[:1]) + t[1:]
}

// detailsVolume is a volume in the pane: "51.23 M" from a million up, with TradingView's narrow space before the
// letter (47.3: "117.29 M"), "18.25 K" from a thousand, the number below (P for the K).
func detailsVolume(v float64) string {
	switch a := math.Abs(v); {
	case a >= 1e6:
		t := watch.FormatPrice(v)
		if n := len(t); n > 0 && (t[n-1] < '0' || t[n-1] > '9') {
			return t[:n-1] + "\u202f" + t[n-1:]
		}
		return t
	case a >= 1e3:
		return strconv.FormatFloat(v/1e3, 'f', 2, 64) + "\u202fK"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// detailsVolumeShare is how much of the volume bar is the day's volume: its share of the volume and the
// average together, as TradingView's is (47.3: 66.6 of 268 for 117.29 M and an average of 354.46 M).
func detailsVolumeShare(volume, avg float64) float64 {
	if volume <= 0 {
		return 0
	}
	if avg <= 0 {
		return 1
	}
	return volume / (volume + avg)
}

// detailsMinus writes a fall with U+2212, as TradingView's numbers have it (6.4).
func detailsMinus(s string) string {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return "−" + rest
	}
	return s
}

func init() {
	// A closed shell's questions end with it: their goroutines read what the process may change after it.
	addShellInit("watchlist-details", func(s *Shell) {
		s.onClose(func() {
			p := &s.watchlist.details
			p.shut.Store(true)
			if p.cancel != nil {
				p.cancel()
			}
			p.wg.Wait()
		})
	})
}
