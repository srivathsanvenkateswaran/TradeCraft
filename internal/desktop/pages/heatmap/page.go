package heatmap

import (
	"context"
	"image"
	"image/color"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// heatKind is one of the maps: its address, its name, and the markets its Source offers.
type heatKind struct {
	addr, title string
	sources     []heatSource
	change      string // Color by's one choice
	screener    string // where "Open in Screener" goes
}

// heatSource is a market of a map as its Source button names it. tradingview.com's stock map starts on
// "S&P 500 Index"; no free source gives the index's list, so ours is the 500 largest US companies by
// market cap and says so (decision 18).
type heatSource struct{ id, name string }

var heatKinds = []heatKind{
	{"/heatmap/stock/", "Stock Heatmap", []heatSource{{"us", "US largest 500"}, {"india", "India"}}, "Change 1D, %", "/screener/"},
	{"/heatmap/crypto/", "Crypto Coins Heatmap", []heatSource{{"crypto", "Crypto coins"}}, "Change 24h, %", "/screener/crypto-pairs/"},
}

// The other pages, for the name's menu.
var heatElsewhere = []struct{ addr, title string }{
	{"/screener/", "Stock Screener"},
	{"/screener/etf/", "ETF Screener"},
	{"/screener/crypto-pairs/", "Crypto Pairs Screener"},
}

// The names on the page, tradingview.com's (32.10); the sentences are ours.
const (
	heatScreenerName = "Open in Screener"
	heatRetryName    = "Try again"
	heatLoading      = "Loading…"
)

var (
	heatSizes  = []struct{ id, name string }{{"", "Market cap"}, {"volume", "Volume"}}
	heatGroups = []string{"Sector", "No group"}
)

// heatEvery is how old a market's map gets before it is asked for again: the crypto map's ten minutes are
// the data design's budget for CoinGecko without a key; the stock maps' minute is how long the host keeps
// a market's rows.
func heatEvery(mkt string) time.Duration {
	if mkt == "crypto" {
		return 10 * time.Minute
	}
	return time.Minute
}

// heatKey is what an answer is kept by: who was asked, and what.
type heatKey struct {
	src market.Source
	q   market.HeatmapQuery
}

type heatAnswer struct {
	page market.HeatmapPage
	at   time.Time
}

// heatKept is the last answer for each map, the process's: a map that is opened again, in another tab or
// after another page, shows the answer that is here while it is younger than heatEvery, so the crypto map
// is asked for at most once in ten minutes however often it is opened.
var heatKept = struct {
	sync.Mutex
	by map[heatKey]heatAnswer
}{by: map[heatKey]heatAnswer{}}

// heatForget drops the kept answers: for tests.
func heatForget() {
	heatKept.Lock()
	heatKept.by = map[heatKey]heatAnswer{}
	heatKept.Unlock()
}

// heatKeptFor is the kept answer for key, if there is one. A source that can't be a key has none.
func heatKeptFor(key heatKey) (a heatAnswer, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	heatKept.Lock()
	defer heatKept.Unlock()
	a, ok = heatKept.by[key]
	return a, ok
}

func heatKeep(key heatKey, a heatAnswer) {
	defer func() { recover() }()
	heatKept.Lock()
	defer heatKept.Unlock()
	heatKept.by[key] = a
}

func init() {
	pages.Register("/heatmap/", func(env pages.Env, addr string) pages.Page {
		if p := heatNew(env, addr); p != nil {
			return p
		}
		return nil
	})
}

// page is a heatmap's page.
type page struct {
	env  pages.Env
	kind heatKind

	source  int // of kind.sources
	sizeBy  int // of heatSizes
	noGroup bool

	started   bool
	gen       uint64
	asking    bool
	loaded    bool
	askedAt   time.Time // when the map was last asked for, or when the answer that is shown came
	at        time.Time // when the answer that is shown came
	tiles     []market.HeatTile
	fresh     series.Freshness
	missing   *market.Missing
	attr      string
	err       string
	dataVer   uint64
	mapShown  string // the market of the tiles
	sizeShown string // and what they are sized by: an id of heatSizes

	mu     sync.Mutex
	inbox  []func()
	ctx    context.Context
	cancel context.CancelFunc
	spawn  func(fn func())

	// The map as it was last built: its ops are drawn again in every frame until what they show changes.
	laid     heatMap
	cache    op.Ops
	call     op.CallOp
	built    heatBuilt
	builds   int
	mapRect  image.Rectangle // of the last Layout, in the page
	cardRect image.Rectangle // the hover card's, empty without one
	hover    int             // the tile under the pointer, -1 for none
	pressed  int             // the tile the press was on, -1 for none
	tag      bool            // its address is the map's pointer tag

	nameBtn     kit.Area
	nameMenu    kit.Menu
	nameActs    []func()
	sourceSel   kit.Select
	sizeSel     kit.Select
	colorSel    kit.Select
	groupSel    kit.Select
	toScreener  kit.Button
	retry       kit.Button
	missingView pages.MissingView
}

// heatBuilt is what the kept ops were built for.
type heatBuilt struct {
	ver     uint64
	size    image.Point
	metric  unit.Metric
	theme   string
	noGroup bool
}

// heatNew is the heatmap's page at addr, nil for an address under /heatmap/ that no map has.
func heatNew(env pages.Env, addr string) *page {
	addr = pages.Clean(addr)
	for _, k := range heatKinds {
		if k.addr != addr {
			continue
		}
		p := &page{env: env, kind: k, hover: -1, pressed: -1}
		p.ctx, p.cancel = context.WithCancel(context.Background())
		p.spawn = func(fn func()) { go fn() }
		p.toScreener = kit.Button{Label: heatScreenerName}
		p.retry = kit.Button{Label: heatRetryName}
		p.sourceSel.Tip, p.sizeSel.Tip = kit.Tip{Name: "Source"}, kit.Tip{Name: "Size by"}
		p.colorSel.Tip, p.groupSel.Tip = kit.Tip{Name: "Color by"}, kit.Tip{Name: "Group by"}
		p.nameMenu.MinWidth = 240
		return p
	}
	return nil
}

func (p *page) Title() string { return p.kind.title }
func (p *page) Addr() string  { return p.kind.addr }

// Close ends what the page waits for.
func (p *page) Close() {
	p.cancel()
	p.mu.Lock()
	p.inbox = nil
	p.mu.Unlock()
}

func (p *page) now() time.Time {
	if p.env.Now != nil {
		return p.env.Now()
	}
	return time.Now()
}

func (p *page) post(fn func()) {
	p.mu.Lock()
	p.inbox = append(p.inbox, fn)
	p.mu.Unlock()
	if p.env.Wake != nil {
		p.env.Wake()
	}
}

func (p *page) take() {
	p.mu.Lock()
	in := p.inbox
	p.inbox = nil
	p.mu.Unlock()
	for _, fn := range in {
		fn()
	}
}

func (p *page) market() string { return p.kind.sources[p.source].id }

func (p *page) query() market.HeatmapQuery {
	return market.HeatmapQuery{Market: p.market(), SizeBy: heatSizes[p.sizeBy].id}
}

// show takes an answer as the map that is shown.
func (p *page) show(a heatAnswer) {
	p.loaded, p.err = true, ""
	p.tiles, p.fresh, p.missing, p.attr = a.page.Tiles, a.page.Fresh, a.page.Missing, a.page.Attribution
	p.at, p.askedAt = a.at, a.at
	p.mapShown, p.sizeShown = p.market(), heatSizes[p.sizeBy].id
	p.hover, p.pressed = -1, -1
	p.dataVer++
}

// load shows the map of the page's query: the answer that is here while it is young enough, else the
// source's, which is asked for.
func (p *page) load() {
	p.gen++
	p.asking = false
	if p.env.Market == nil {
		p.loaded, p.err, p.tiles = true, "", nil
		p.missing = &market.Missing{What: "The heatmap", Why: "This program has no market data for it."}
		p.dataVer++
		return
	}
	q := p.query()
	key := heatKey{p.env.Market, q}
	if a, ok := heatKeptFor(key); ok && p.now().Sub(a.at) < heatEvery(q.Market) {
		p.show(a)
		return
	}
	if p.mapShown != q.Market && len(p.tiles) > 0 {
		// Another market's tiles aren't shown under this one's name while its map is on its way.
		p.loaded, p.tiles, p.missing, p.err = false, nil, nil, ""
		p.hover, p.pressed = -1, -1
		p.dataVer++
	}
	p.asking, p.askedAt = true, p.now()
	gen, src, ctx := p.gen, p.env.Market, p.ctx
	p.spawn(func() {
		pg, err := src.Heatmap(ctx, q)
		if ctx.Err() != nil {
			return
		}
		p.post(func() {
			if gen != p.gen {
				return
			}
			p.asking = false
			if err != nil {
				// A map that is shown stays; without one the page says what went wrong.
				if !p.loaded || len(p.tiles) == 0 || p.mapShown != q.Market || p.sizeShown != q.SizeBy {
					p.loaded, p.tiles, p.missing = true, nil, nil
					p.err = "The heatmap couldn't be loaded: " + err.Error()
					p.dataVer++
				}
				return
			}
			a := heatAnswer{pg, p.now()}
			heatKeep(key, a)
			p.show(a)
		})
	})
}

// The page's lengths in dp. The name's 24px/28px 600, the buttons' 34, the strip of about 21 with a
// 12 px name, the tiles' 2 apart, the legend's cells of 55 × 34 over a strip of 8 and the card of
// 436.5 × 65.5 with corners of 6 are measured (32.10); the paddings are proposals (P).
const (
	heatPad      = 20
	heatTop      = 12
	heatNameH    = 36
	heatRowH     = 34
	heatGap      = 8
	heatStrip    = 21
	heatTileGap  = 2
	heatLegendW  = 55
	heatLegendH  = 34
	heatLegendB  = 8 // the colour under a legend's cell
	heatCardW    = 436
	heatCardH    = 66
	heatCardR    = 6
	heatCardUp   = 8 // from the card to the map's bottom edge (P)
	heatChevron  = 18
	heatNameSize = 24
)

// The hover card's colours, the same in both themes as far as the light theme's pass saw (32.10).
var (
	heatCardBg    = color.NRGBA{0x13, 0x13, 0x13, 0xff}
	heatCardLabel = color.NRGBA{0x70, 0x70, 0x70, 0xff}
	heatWhite     = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// heatLabel is what a tile of w × h dp shows: the text's size, 0 for nothing, and whether the ticker is
// over the change. The five sizes are measured (32.10: 20, 18, 14, 12 or 11 px by the tile's size; smaller
// tiles show only the change, and the smallest nothing); where one ends and the next begins is a proposal (P).
func heatLabel(w, h int) (size unit.Sp, ticker bool) {
	switch {
	case w >= 160 && h >= 90:
		return 20, true
	case w >= 110 && h >= 64:
		return 18, true
	case w >= 72 && h >= 44:
		return 14, true
	case w >= 52 && h >= 34:
		return 12, true
	case w >= 38 && h >= 28:
		return 11, true
	case w >= 30 && h >= 14:
		return 11, false
	}
	return 0, false
}

// heatName is what a tile is called: its ticker, a coin's without the pair's USDT, or its name when it
// has no symbol (a coin Binance doesn't list).
func (p *page) heatName(t market.HeatTile) string {
	if t.Symbol == "" {
		return t.Name
	}
	name := pages.Ticker(t.Symbol)
	if p.mapShown == "crypto" {
		name = strings.TrimSuffix(name, "USDT")
	}
	return name
}

// build draws the map of size px into the kept ops.
func (p *page) build(gtx layout.Context, size image.Point) {
	th := p.env.Theme
	p.builds++
	p.cache.Reset()
	g := gtx
	g.Ops = &p.cache
	m := op.Record(g.Ops)
	dp := g.Dp
	dark := th.Name == "dark"
	stops := heatStops(p.mapShown)
	p.laid = heatLayout(p.tiles, size, !p.noGroup, dp(heatStrip), dp(heatTileGap))
	for _, gr := range p.laid.Groups {
		if gr.Strip.Dy() < dp(heatStrip) || gr.Strip.Dx() < dp(24) {
			continue // no room for a name
		}
		lg := g
		lg.Constraints = layout.Constraints{Max: image.Pt(gr.Strip.Dx()-dp(8), gr.Strip.Dy())}
		lh := th.Measure(g, "", kit.Small).Y
		t := op.Offset(gr.Strip.Min.Add(image.Pt(dp(4), (gr.Strip.Dy()-lh)/2))).Push(g.Ops)
		th.Label(lg, gr.Name, kit.Small, th.Text)
		t.Pop()
	}
	px := func(v int) int { return int(float32(v) / max(g.Metric.PxPerDp, 1e-6)) }
	for _, b := range p.laid.Boxes {
		if b.R.Empty() {
			continue
		}
		tile := p.tiles[b.Tile]
		kit.Fill(g, b.R, 0, heatColor(tile.Change, stops, dark))
		size, ticker := heatLabel(px(b.R.Dx()), px(b.R.Dy()))
		if size == 0 {
			continue
		}
		lineH := g.Sp(size) * 13 / 10
		lg := g
		lg.Constraints = layout.Constraints{Max: image.Pt(1<<16, lineH)}
		change, _ := pages.Percent(tile.Change)
		cm := op.Record(g.Ops)
		cd := th.Centred(lg, change, size, font.Normal, lineH, heatWhite)
		ccall := cm.Stop()
		room := b.R.Dx() - dp(4)
		if cd.Size.X > room || lineH > b.R.Dy() {
			continue // not even the change fits: nothing, never text over the tile's edge
		}
		var tcall op.CallOp
		var td layout.Dimensions
		if ticker {
			tm := op.Record(g.Ops)
			td = th.Centred(lg, p.heatName(tile), size, font.SemiBold, lineH, heatWhite)
			tcall = tm.Stop()
			if td.Size.X > room || 2*lineH > b.R.Dy() {
				ticker = false
			}
		}
		y := b.R.Min.Y + (b.R.Dy()-lineH)/2
		if ticker {
			y = b.R.Min.Y + (b.R.Dy()-2*lineH)/2
			t := op.Offset(image.Pt(b.R.Min.X+(b.R.Dx()-td.Size.X)/2, y)).Push(g.Ops)
			tcall.Add(g.Ops)
			t.Pop()
			y += lineH
		}
		t := op.Offset(image.Pt(b.R.Min.X+(b.R.Dx()-cd.Size.X)/2, y)).Push(g.Ops)
		ccall.Add(g.Ops)
		t.Pop()
	}
	p.call = m.Stop()
}

// tileAt is the tile at pt of the map, -1 for none.
func (p *page) tileAt(pt image.Point) int {
	for _, b := range p.laid.Boxes {
		if pt.In(b.R) {
			return b.Tile
		}
	}
	return -1
}

// mapEvents reads the pointer over the map: the tile under it, and a click on one.
func (p *page) mapEvents(gtx layout.Context) {
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &p.tag, Kinds: pointer.Move | pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel | pointer.Drag})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		at := p.tileAt(pe.Position.Round())
		switch pe.Kind {
		case pointer.Leave, pointer.Cancel:
			p.hover, p.pressed = -1, -1
		case pointer.Press:
			p.hover, p.pressed = at, at
		case pointer.Release:
			if at >= 0 && at == p.pressed && at < len(p.tiles) && p.tiles[at].Symbol != "" && p.env.Open != nil {
				p.env.Open(p.tiles[at].Symbol)
			}
			p.hover, p.pressed = at, -1
		default:
			p.hover = at
		}
	}
}

// events reads the head's buttons and menus.
func (p *page) events(gtx layout.Context) {
	h := p.env.Theme.Host
	if p.nameBtn.Clicked(gtx) {
		if p.nameMenu.IsOpen(h) {
			p.nameMenu.Close(h)
		} else {
			p.nameMenu.Items, p.nameActs = p.nameMenu.Items[:0], p.nameActs[:0]
			add := func(addr, title string) {
				p.nameMenu.Items = append(p.nameMenu.Items, kit.MenuItem{Label: title, Picked: addr == p.kind.addr})
				p.nameActs = append(p.nameActs, func() { p.goTo(addr) })
			}
			for _, k := range heatKinds {
				add(k.addr, k.title)
			}
			p.nameMenu.Items, p.nameActs = append(p.nameMenu.Items, kit.MenuItem{}), append(p.nameActs, nil)
			for _, e := range heatElsewhere {
				add(e.addr, e.title)
			}
			p.nameMenu.Open(h, &p.nameBtn.Button)
		}
	}
	if i, ok := p.nameMenu.Picked(gtx); ok && i < len(p.nameActs) && p.nameActs[i] != nil {
		p.nameActs[i]()
	}
	if p.sourceSel.Changed(gtx) && p.sourceSel.Value >= 0 && p.sourceSel.Value < len(p.kind.sources) {
		p.source = p.sourceSel.Value
		p.load()
	}
	if p.sizeSel.Changed(gtx) && p.sizeSel.Value >= 0 && p.sizeSel.Value < len(heatSizes) {
		p.sizeBy = p.sizeSel.Value
		p.load()
	}
	p.colorSel.Changed(gtx) // it has one choice
	if p.groupSel.Changed(gtx) {
		p.noGroup = p.groupSel.Value == 1
	}
	if p.toScreener.Clicked(gtx) {
		p.goTo(p.kind.screener)
	}
	if p.retry.Clicked(gtx) {
		p.load()
	}
}

func (p *page) goTo(addr string) {
	if p.env.Go != nil && addr != p.kind.addr {
		p.env.Go(addr)
	}
}

// freshLine says whose data the map is, how old, and when it came.
func (p *page) freshLine() string {
	if !p.loaded || p.err != "" || p.at.IsZero() || len(p.tiles) == 0 {
		return ""
	}
	var parts []string
	if p.fresh.Source != "" {
		parts = append(parts, p.fresh.Source)
	}
	if word := pages.FreshPill(p.fresh); word != "" {
		parts = append(parts, word)
	}
	return strings.Join(append(parts, "as of "+p.at.Local().Format("15:04")), " · ")
}

// layoutHead draws the name, the row of buttons and the lines under it, and returns the head's height.
func (p *page) layoutHead(gtx layout.Context, width int) int {
	th, h := p.env.Theme, p.env.Theme.Host
	dp := gtx.Dp
	pad := dp(heatPad)
	room := max(0, width-2*pad)
	y := dp(heatTop)

	// The map's name, with the menu of the other pages.
	p.nameBtn.Label, p.nameBtn.Open = p.kind.title, p.nameMenu.IsOpen(h)
	lineH := dp(28)
	m := op.Record(gtx.Ops)
	ng := gtx
	ng.Constraints = layout.Constraints{Max: image.Pt(max(0, room-dp(heatChevron)-dp(8)), lineH)}
	nc := clip.Rect{Max: image.Pt(ng.Constraints.Max.X, lineH)}.Push(gtx.Ops)
	nd := th.Centred(ng, p.kind.title, heatNameSize, font.SemiBold, lineH, th.Text)
	nc.Pop()
	call := m.Stop()
	nw := min(nd.Size.X, ng.Constraints.Max.X)
	nameSize := image.Pt(nw+dp(2)+dp(heatChevron)+dp(4), dp(heatNameH))
	t := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	if p.nameBtn.Hovered() || p.nameBtn.Open {
		kit.Fill(gtx, image.Rect(-dp(6), 0, nameSize.X, nameSize.Y), dp(6), th.Hover)
	}
	lt := op.Offset(image.Pt(0, (dp(heatNameH)-lineH)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	lt.Pop()
	ct := op.Offset(image.Pt(nw+dp(2), (dp(heatNameH)-dp(heatChevron))/2)).Push(gtx.Ops)
	icons.ChevronDown.Draw(gtx, heatChevron, th.Text)
	ct.Pop()
	p.nameBtn.Layout(gtx, th, nameSize, 6)
	t.Pop()
	y += dp(heatNameH) + dp(heatGap)

	// Source, Size by, Color by and Group by, and Open in Screener after them, on as many rows as they need.
	x := pad
	place := func(w layout.Widget) {
		m := op.Record(gtx.Ops)
		d := w(gtx)
		call := m.Stop()
		if x > pad && x+d.Size.X > width-pad {
			x, y = pad, y+dp(heatRowH)+dp(heatGap)
		}
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
		x += d.Size.X + dp(heatGap)
	}
	sel := func(s *kit.Select, options []string, value int) {
		s.Kind, s.Options, s.Value = kit.Plain, options, value
		place(func(g layout.Context) layout.Dimensions { return s.Layout(g, th) })
	}
	var sources []string
	for _, s := range p.kind.sources {
		sources = append(sources, s.name)
	}
	sel(&p.sourceSel, sources, p.source)
	sel(&p.sizeSel, []string{heatSizes[0].name, heatSizes[1].name}, p.sizeBy)
	sel(&p.colorSel, []string{p.kind.change}, 0)
	if len(p.kind.sources) > 1 { // the stock map; the crypto map has no grouping (32.10)
		group := 0
		if p.noGroup {
			group = 1
		}
		sel(&p.groupSel, heatGroups, group)
	}
	place(func(g layout.Context) layout.Dimensions { return p.toScreener.Layout(g, th) })
	y += dp(heatRowH) + dp(heatGap)

	// Whose data it is and when it came, the source's own notice, and what the map lacks and why.
	line := func(text string, col color.NRGBA) {
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(room, 1<<16)}
		t := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		y += th.Wrapped(lg, text, kit.Small, col).Size.Y
		t.Pop()
	}
	if s := p.freshLine(); s != "" {
		line(s, th.Muted)
	}
	if p.attr != "" && p.loaded {
		line(p.attr, th.Muted)
	}
	if m := p.missing; m != nil && len(p.tiles) > 0 {
		text := m.What
		if m.Why != "" {
			text += ": " + m.Why
		}
		line(text, th.Muted)
	}
	return y + dp(heatGap)
}

// layoutLegend draws the seven steps at at: each a label over a strip of its colour.
func (p *page) layoutLegend(gtx layout.Context, at image.Point, width int) {
	th := p.env.Theme
	dp := gtx.Dp
	stops := heatStops(p.market())
	labels := heatLegend(stops)
	dark := th.Name == "dark"
	w := min(dp(heatLegendW), width/7)
	if w < dp(28) {
		return
	}
	defer op.Offset(at).Push(gtx.Ops).Pop()
	for i, label := range labels {
		x := i * w
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(w, dp(heatLegendH))}
		s := th.Measure(gtx, label, kit.Body)
		t := op.Offset(image.Pt(x+(w-s.X)/2, (dp(heatLegendH)-s.Y)/2)).Push(gtx.Ops)
		th.Label(lg, label, kit.Body, th.Text)
		t.Pop()
		col := heatLight[i]
		if dark {
			col = heatDark[i]
		}
		kit.Fill(gtx, image.Rect(x, dp(heatLegendH), x+w, dp(heatLegendH)+dp(heatLegendB)), 0, col)
	}
}

// layoutCard draws the card of the tile under the pointer at the map's bottom centre.
func (p *page) layoutCard(gtx layout.Context, m image.Rectangle) {
	p.cardRect = image.Rectangle{}
	if p.hover < 0 || p.hover >= len(p.tiles) {
		return
	}
	th := p.env.Theme
	dp := gtx.Dp
	tile := p.tiles[p.hover]
	w, h := min(dp(heatCardW), m.Dx()-dp(16)), dp(heatCardH)
	if w < dp(160) || m.Dy() < h+2*dp(heatCardUp) {
		return
	}
	r := image.Rect(0, 0, w, h).Add(image.Pt(m.Min.X+(m.Dx()-w)/2, m.Max.Y-dp(heatCardUp)-h))
	p.cardRect = r
	kit.Fill(gtx, r, dp(heatCardR), heatCardBg)
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	x := dp(16)
	big, small := gtx.Sp(18)*13/10, gtx.Sp(11)*14/10
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<16, big)}
	t := op.Offset(image.Pt(x, (h-big)/2)).Push(gtx.Ops)
	x += th.Centred(g, p.heatName(tile), 18, font.Bold, big, heatWhite).Size.X + dp(24)
	t.Pop()
	price := "—"
	if tile.Price > 0 {
		price = pages.Price(tile.Price)
	}
	change, _ := pages.Percent(tile.Change)
	sizeName := heatSizes[0].name
	for _, s := range heatSizes {
		if s.id == p.sizeShown {
			sizeName = s.name
		}
	}
	stats := [][2]string{{price, "Price"}, {pages.Amount(tile.Size), sizeName}, {change, p.kind.change}}
	top := (h - big - small) / 2
	for _, s := range stats {
		t := op.Offset(image.Pt(x, top)).Push(gtx.Ops)
		vd := th.Centred(g, s[0], 18, font.Normal, big, heatWhite)
		lt := op.Offset(image.Pt(0, big)).Push(gtx.Ops)
		ld := th.Centred(g, s[1], 11, font.Normal, small, heatCardLabel)
		lt.Pop()
		t.Pop()
		x += max(vd.Size.X, ld.Size.X) + dp(24)
	}
}

// layoutInstead draws what there is to say in the map's place, and reports whether it did.
func (p *page) layoutInstead(gtx layout.Context, r image.Rectangle) bool {
	th := p.env.Theme
	dp := gtx.Dp
	var text string
	var col color.NRGBA
	var button *kit.Button
	switch {
	case !p.loaded:
		text, col = heatLoading, th.Muted
	case p.err != "":
		text, col, button = p.err, th.Text, &p.retry
	case len(p.tiles) > 0:
		return false
	case p.missing != nil:
		m := *p.missing
		m.Provider = "" // a page has no Settings to open: the sentence names the key
		t := op.Offset(r.Min).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(r.Size())
		p.missingView.Layout(g, th, m, nil)
		t.Pop()
		return true
	default:
		text, col = "This map has no tiles now.", th.Muted
	}
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(max(0, min(r.Dx()-2*dp(16), dp(420))), 1<<16)}
	m := op.Record(gtx.Ops)
	d := th.Wrapped(lg, text, kit.Roomy, col)
	call := m.Stop()
	y := r.Min.Y + max(dp(16), (r.Dy()-d.Size.Y-dp(46))/2)
	t := op.Offset(image.Pt(r.Min.X+max(dp(16), (r.Dx()-d.Size.X)/2), y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	if button != nil {
		bm := op.Record(gtx.Ops)
		bd := button.Layout(gtx, th)
		bcall := bm.Stop()
		t := op.Offset(image.Pt(r.Min.X+(r.Dx()-bd.Size.X)/2, y+d.Size.Y+dp(12))).Push(gtx.Ops)
		bcall.Add(gtx.Ops)
		t.Pop()
	}
	return true
}

// Layout draws the page in the constraints' Max.
func (p *page) Layout(gtx layout.Context) layout.Dimensions {
	th := p.env.Theme
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Constraints{Max: size}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	dp := gtx.Dp
	// The pointer's events first: they were made on the tiles of the last frame, which an answer taken
	// now would replace under them.
	p.events(gtx)
	p.mapEvents(gtx)
	p.take()
	if !p.started {
		// The first request is the first frame's: a page that isn't shown asks nothing.
		p.started = true
		p.load()
	}
	// The map is asked for again when it is as old as its market allows, while the page is laid out.
	if p.loaded && !p.asking && p.env.Market != nil && !p.askedAt.IsZero() {
		every := heatEvery(p.market())
		if age := p.now().Sub(p.askedAt); age >= every {
			p.load()
		} else {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(every - age)})
		}
	}
	head := min(p.layoutHead(gtx, size.X), size.Y)
	legend := dp(heatLegendH) + dp(heatLegendB)
	p.mapRect = image.Rect(0, head, size.X, max(head, size.Y-legend-dp(heatGap)))
	p.cardRect = image.Rectangle{}
	if p.layoutInstead(gtx, image.Rect(0, head, size.X, size.Y)) {
		p.laid = heatMap{}
		return layout.Dimensions{Size: size}
	}
	m := p.mapRect
	if m.Empty() {
		return layout.Dimensions{Size: size}
	}
	want := heatBuilt{p.dataVer, m.Size(), gtx.Metric, th.Name, p.noGroup}
	if want != p.built {
		p.built = want
		p.build(gtx, m.Size())
	}
	// The offset before the area: the pointer's place is then the map's, as the tiles' are.
	off := op.Offset(m.Min).Push(gtx.Ops)
	area := clip.Rect{Max: m.Size()}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.tag)
	p.call.Add(gtx.Ops)
	// The tile under the pointer has a line around it, in the gap between the tiles (P: tradingview.com's
	// own mark wasn't read).
	if p.hover >= 0 {
		for _, b := range p.laid.Boxes {
			if b.Tile == p.hover && !b.R.Empty() {
				kit.Border(gtx, b.R.Inset(-dp(heatTileGap)), 0, th.Text)
			}
		}
	}
	area.Pop()
	off.Pop()
	p.layoutCard(gtx, m)
	p.layoutLegend(gtx, image.Pt(dp(heatPad), m.Max.Y+dp(heatGap)/2), size.X-2*dp(heatPad))
	return layout.Dimensions{Size: size}
}
