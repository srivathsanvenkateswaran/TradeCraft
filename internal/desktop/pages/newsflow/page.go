// Package newsflow is News Flow, the news page (measurements 32.11): the feed's name over filter pills and
// the headlines under them, the newest first, each with how old it is and its provider. A click on a
// headline opens the publisher's page (overview, decision 19), where tradingview.com shows the story beside
// the list: TradeCraft keeps headline, provider, time and link only, so the page has no reader.
//
// The filters are what TradeCraft's sources have (P until TM1: TradingView's are Watchlist, Instrument and
// "Add filter"): the watchlist's symbols, market news, crypto, forex and mergers, and the symbol of an
// address that names one ("/news-flow/US-AAPL/", which the watchlist's details open with "More news").
package newsflow

import (
	"context"
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// Prefix is the page's address.
const Prefix = "/news-flow/"

// The page's lengths in dp. The rows are 32.11's; the rest are proposals (P).
const (
	pad       = 20  // the page's sides and top
	listWidth = 766 // the list's width (32.11)
	// watchMost is how many of the watchlist's symbols the Watchlist filter asks for, the first ones, and
	// watchEach how many headlines of each: one request a symbol, so the list is kept short (P).
	watchMost = 8
	watchEach = 10
	// pageSize is the headlines asked at a time, and nearEnd how many rows before the list's end the next
	// ones are asked for.
	pageSize = 30
	nearEnd  = 3
)

func init() {
	pages.Register(Prefix, func(env pages.Env, addr string) pages.Page { return New(env, addr) })
}

// Addr is the page's address with symbol's headlines, the plain one for "".
func Addr(symbol string) string {
	if symbol == "" {
		return Prefix
	}
	return Prefix + pages.SymbolSlug(symbol) + "/"
}

// filter is one pill: a category's headlines, a symbol's, or the watchlist's symbols'.
type filter struct {
	label, title string
	q            market.NewsQuery
	watch        bool
}

type page struct {
	env     pages.Env
	symbol  string // the address' symbol, "" for none
	filters []filter
	pills   pages.Pills
	list    kit.List
	missing pages.MissingView

	loads loader.Loader[market.NewsPage]
	asked bool              // the selected filter's first headlines were asked for
	older bool              // the answer under way is of older headlines, for the list's end
	more  bool              // the feed may have older headlines
	items []market.NewsItem // the newest first
	lacks *market.Missing   // why there are none
}

// New is the page at addr.
func New(env pages.Env, addr string) pages.Page {
	p := &page{env: env}
	p.symbol, _ = pages.SlugSymbol(strings.Trim(strings.TrimPrefix(pages.Clean(addr), Prefix), "/"))
	p.loads.Wake = env.Wake
	if p.symbol != "" {
		p.filters = append(p.filters, filter{label: pages.Ticker(p.symbol), title: pages.Ticker(p.symbol) + " news", q: market.NewsQuery{Symbol: p.symbol}})
	}
	if len(pages.WatchSymbols(env.View)) > 0 {
		p.filters = append(p.filters, filter{label: "Watchlist", title: "Watchlist news", watch: true})
	}
	for _, c := range [][3]string{{"Market", "Market news", "general"}, {"Crypto", "Crypto news", "crypto"}, {"Forex", "Forex news", "forex"}, {"Mergers", "Merger news", "merger"}} {
		p.filters = append(p.filters, filter{label: c[0], title: c[1], q: market.NewsQuery{Category: c[2]}})
	}
	for _, f := range p.filters {
		p.pills.Labels = append(p.pills.Labels, f.label)
	}
	p.list.RowHeight, p.list.Selected, p.list.Pad = pages.HeadlineRowHeight, -1, pad
	return p
}

func (p *page) Title() string {
	if p.symbol != "" {
		return pages.Ticker(p.symbol) + " news"
	}
	return "News Flow"
}
func (p *page) Addr() string { return Addr(p.symbol) }
func (p *page) Close()       { p.loads.Stop() }

// ask asks for the selected filter's headlines: the latest, or with older those before the list's last.
func (p *page) ask(older bool) {
	f, src := p.filters[p.pills.Selected], p.env.Market
	p.asked, p.older = true, older
	if src == nil {
		p.lacks = &market.Missing{What: "News", Why: "This program has no market data wired."}
		return
	}
	if f.watch {
		symbols := pages.WatchSymbols(p.env.View)
		symbols = symbols[:min(len(symbols), watchMost)]
		p.loads.Start(f.label, func(ctx context.Context) (market.NewsPage, error) { return watchNews(ctx, src, symbols) })
		return
	}
	q := f.q
	q.Limit = pageSize
	if older && len(p.items) > 0 {
		// From the second after the last one's: Before is strictly older, and a feed has several headlines in
		// a second. take leaves out those the list has.
		q.Before = p.items[len(p.items)-1].Time.Truncate(time.Second).Add(time.Second)
	}
	p.loads.Start(f.label, func(ctx context.Context) (market.NewsPage, error) { return src.News(ctx, q) })
}

// watchNews is the symbols' headlines as one page, each symbol asked in turn. What one symbol lacks is said
// only when none has a headline.
func watchNews(ctx context.Context, src market.Source, symbols []string) (market.NewsPage, error) {
	var out market.NewsPage
	var firstErr error
	for _, sym := range symbols {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		pg, err := src.News(ctx, market.NewsQuery{Symbol: sym, Limit: watchEach})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if out.Missing == nil {
			out.Missing = pg.Missing
		}
		for _, it := range pg.Items {
			if !slices.ContainsFunc(out.Items, func(have market.NewsItem) bool { return have.URL == it.URL && have.Title == it.Title }) {
				out.Items = append(out.Items, it)
			}
		}
	}
	if len(out.Items) > 0 {
		out.Missing = nil
		return out, nil
	}
	return out, firstErr
}

// take takes an answer that came: the latest headlines replace the list, older ones follow it.
func (p *page) take() {
	r, ok := p.loads.Take()
	if !ok {
		return
	}
	items := slices.Clone(r.Val.Items)
	slices.SortStableFunc(items, func(a, b market.NewsItem) int { return b.Time.Compare(a.Time) })
	if p.older {
		// A page that isn't full is the feed's last, and so is one with nothing new. What is on the page stays.
		n := len(p.items)
		for _, it := range items {
			if !slices.ContainsFunc(p.items, func(have market.NewsItem) bool {
				return have.URL == it.URL && have.Title == it.Title && have.Time.Equal(it.Time)
			}) {
				p.items = append(p.items, it)
			}
		}
		p.more = len(items) >= pageSize && r.Err == nil && len(p.items) > n
		return
	}
	p.items, p.lacks = items, r.Val.Missing
	p.more = len(items) >= pageSize && !p.filters[p.pills.Selected].watch
	if r.Err != nil {
		p.lacks = &market.Missing{What: "News", Why: r.Err.Error()}
	}
	if len(items) > 0 {
		p.lacks = nil
	}
}

func (p *page) Layout(gtx layout.Context) layout.Dimensions {
	th, size := p.env.Theme, gtx.Constraints.Max
	dp := gtx.Dp
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	if p.pills.Changed(gtx) {
		p.loads.Stop()
		p.items, p.lacks, p.asked, p.more = nil, nil, false, false
		p.list.ScrollTo(0)
	}
	for {
		i, ok := p.list.Clicked(gtx)
		if !ok {
			break
		}
		if i >= 0 && i < len(p.items) {
			pages.OpenHeadline(p.env.OpenURL, p.items[i])
		}
	}
	p.take()
	if !p.asked {
		p.ask(false)
	}

	// The head: the page's name over the feed's (32.11: 14/18 over 24/28 at 600), then the filters.
	x, y := dp(pad), dp(pad)
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*x), size.Y)}
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += th.Label(lg, "News Flow", kit.Roomy, th.Muted).Size.Y
	t.Pop()
	t = op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += th.Centred(lg, p.filters[p.pills.Selected].title, 24, font.SemiBold, dp(28), th.Text).Size.Y + dp(12)
	t.Pop()
	t = op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += p.pills.Layout(lg, th).Size.Y + dp(12)
	t.Pop()

	body := image.Pt(min(size.X, dp(listWidth)), max(0, size.Y-y))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	bg := gtx
	bg.Constraints = layout.Exact(body)
	switch {
	case len(p.items) > 0:
		now := p.env.Now()
		p.list.Layout(bg, th, len(p.items), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
			d := pages.HeadlineRow(gtx, th, p.items[i], now)
			// tradingview.com's line of 1 under each row, #222222 / #f2f2f2 (measurements 48): the rows' fill
			// under the pointer.
			line := max(1, gtx.Dp(1))
			paint.FillShape(gtx.Ops, th.Hover, clip.Rect(image.Rect(0, d.Size.Y-line, d.Size.X, d.Size.Y)).Op())
			return d
		})
		if _, end := p.list.InView(); p.more && end >= len(p.items)-nearEnd && !p.loads.Busy() {
			p.ask(true)
		}
	case p.lacks != nil:
		p.missing.Layout(bg, th, pages.Unlinked(*p.lacks), nil)
	default:
		t := op.Offset(image.Pt(x, dp(12))).Push(gtx.Ops)
		th.Label(lg, "Loading…", kit.Roomy, th.Muted)
		t.Pop()
	}
	return layout.Dimensions{Size: size}
}
