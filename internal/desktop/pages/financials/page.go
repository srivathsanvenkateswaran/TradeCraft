package financials

import (
	"context"
	"image"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// The page (32.12): the symbol's name, "Fundamentals and stats", a pill for each statement the source has and
// one for the key figures, Annual and Quarterly, and the statement as a table, a column a period, the newest
// first. Under it the page says where the figures are from. Beside tradingview.com: no breadcrumb, no tabs
// of the symbol's other pages, and the overview's charts (valuation, growth, segments, dividends) aren't
// built; a figure nobody reports is a dash.

// The page's lengths in dp (P: the measured page is a web page of another shape).
const (
	pad      = 20
	rowH     = 32
	nameCol  = 280
	valueCol = 120
)

const statistics = "Statistics"

func init() {
	pages.Register(Prefix, func(env pages.Env, addr string) pages.Page {
		symbol, ok := SymbolOf(addr)
		if !ok {
			return nil // another of the symbol's pages, which isn't built: the not-found page
		}
		return New(env, symbol)
	})
}

type page struct {
	env      pages.Env
	symbol   string
	exchange string // as the symbol's details said it

	details loader.Loader[market.Details]
	det     market.Details
	asked   bool

	loads   loader.Loader[market.Financials]
	period  string                        // the period the answer under way is for
	got     map[string]*market.Financials // by period
	tabs    pages.Pills
	periods pages.Pills
	list    kit.List
	missing pages.MissingView
}

// New is the page of symbol's financials.
func New(env pages.Env, symbol string) pages.Page {
	p := &page{env: env, symbol: symbol, got: map[string]*market.Financials{}}
	p.details.Wake, p.loads.Wake = env.Wake, env.Wake
	p.periods.Labels = []string{"Annual", "Quarterly"}
	p.list.RowHeight, p.list.Selected, p.list.Pad = rowH, -1, pad
	return p
}

func (p *page) ticker() string { return p.symbol[strings.IndexByte(p.symbol, ':')+1:] }
func (p *page) Title() string  { return p.ticker() + " financials" }

// Addr is the page's address: with the real exchange once the symbol's details have said it.
func (p *page) Addr() string { return Addr(p.symbol, p.exchange) }

func (p *page) Close() {
	p.details.Stop()
	p.loads.Stop()
}

func (p *page) busy() bool { return p.details.Busy() || p.loads.Busy() }

// wanted is the period the switch shows.
func (p *page) wanted() string {
	if p.periods.Selected == 1 {
		return "FQ"
	}
	return "FY"
}

// ask asks for the symbol's details, once, and for the shown period's statements when the page hasn't them.
func (p *page) ask() {
	src := p.env.Market
	if src == nil {
		p.got[p.wanted()] = &market.Financials{Missing: &market.Missing{What: "Financials", Why: "This program has no market data wired."}}
		return
	}
	sym := p.symbol
	if !p.asked {
		p.asked = true
		p.details.Start(sym, func(ctx context.Context) (market.Details, error) { return src.Details(ctx, sym) })
	}
	if r, ok := p.details.Take(); ok && r.Err == nil {
		p.det, p.exchange = r.Val, r.Val.Exchange
	}
	if r, ok := p.loads.Take(); ok {
		f := r.Val
		if r.Err != nil {
			f = market.Financials{Missing: &market.Missing{What: "Financials of " + p.ticker(), Why: r.Err.Error()}}
		}
		p.got[r.Label] = &f
	}
	if want := p.wanted(); p.got[want] == nil && !(p.loads.Busy() && p.period == want) {
		p.period = want
		p.loads.Start(want, func(ctx context.Context) (market.Financials, error) { return src.Financials(ctx, sym, want) })
	}
}

// label draws s at x, y and returns its size.
func label(gtx layout.Context, th *kit.Theme, x, y int, s string, st kit.TextStyle, muted bool) image.Point {
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-x), gtx.Constraints.Max.Y)}
	col := th.Text
	if muted {
		col = th.Muted
	}
	return th.Label(gtx, s, st, col).Size
}

func (p *page) Layout(gtx layout.Context) layout.Dimensions {
	th, size := p.env.Theme, gtx.Constraints.Max
	dp := gtx.Dp
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	if p.tabs.Changed(gtx) {
		p.list.ScrollTo(0)
	}
	p.periods.Changed(gtx)
	p.ask()
	f := p.got[p.wanted()]

	// The head: the symbol's name over the page's title (32.12: 28 at 600).
	x, y := dp(pad), dp(pad)
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*x), size.Y)}
	name := p.det.Name
	if name == "" {
		name = p.ticker()
	}
	w := label(gtx, th, x, y, name, kit.Heavy, false).X
	y += label(gtx, th, x+w+dp(8), y, p.symbol, kit.Roomy, true).Y + dp(4)
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += th.Centred(inner, "Fundamentals and stats", 28, font.SemiBold, dp(36), th.Text).Size.Y + dp(12)
	t.Pop()
	if f == nil {
		label(gtx, th, x, y, "Loading…", kit.Roomy, true)
		return layout.Dimensions{Size: size}
	}
	body := func(h int) layout.Context {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(size.X, max(0, h)))
		return g
	}
	if len(f.Statements) == 0 && len(f.Stats) == 0 {
		m := market.Missing{What: "Financials of " + p.ticker(), Why: "No source has figures for this symbol."}
		if f.Missing != nil {
			m = *f.Missing
		}
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		p.missing.Layout(body(size.Y-y), th, pages.Unlinked(m), nil)
		return layout.Dimensions{Size: size}
	}

	// A pill for each statement and one for the key figures; the same pill stays when the period changes.
	was := ""
	if p.tabs.Selected < len(p.tabs.Labels) {
		was = p.tabs.Labels[p.tabs.Selected]
	}
	p.tabs.Labels = p.tabs.Labels[:0]
	for _, st := range f.Statements {
		p.tabs.Labels = append(p.tabs.Labels, st.Name)
	}
	if len(f.Stats) > 0 {
		p.tabs.Labels = append(p.tabs.Labels, statistics)
	}
	p.tabs.Selected = 0
	for i, l := range p.tabs.Labels {
		if l == was {
			p.tabs.Selected = i
		}
	}
	t = op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	tw := p.tabs.Layout(inner, th).Size.X
	t.Pop()
	stats := p.tabs.Selected >= len(f.Statements)
	if !stats {
		rest := inner
		rest.Constraints.Max.X = max(0, inner.Constraints.Max.X-tw-dp(24))
		t = op.Offset(image.Pt(x+tw+dp(24), y)).Push(gtx.Ops)
		p.periods.Layout(rest, th)
		t.Pop()
	}
	y += dp(pages.PillHeight) + dp(12)

	// Where the figures are from, at the page's foot.
	foot := f.Attribution
	if pill := pages.FreshPill(f.Fresh); pill != "" {
		foot = strings.TrimPrefix(foot+" · "+pill, " · ")
	}
	footH := 0
	if foot != "" {
		footH = dp(28)
		label(gtx, th, x, size.Y-footH+dp(4), foot, kit.Small, true)
	}
	if stats {
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		p.list.Layout(body(size.Y-y-footH), th, len(f.Stats), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
			st := f.Stats[i]
			v := st.Value
			if v == "" {
				v = strconv.FormatFloat(st.Num, 'f', -1, 64) + st.Unit
			}
			return row(gtx, th, st.Name, []string{v}, false)
		})
		return layout.Dimensions{Size: size}
	}
	st := f.Statements[p.tabs.Selected]
	// As many of the periods as fit beside the names, the newest first.
	cols := min(len(st.Columns), max(1, (size.X-2*x-dp(nameCol))/dp(valueCol)))
	hg := gtx
	hg.Constraints = layout.Exact(image.Pt(size.X-2*x, dp(rowH)))
	t = op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	row(hg, th, "", st.Columns[:cols], true)
	t.Pop()
	y += dp(rowH)
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	vals := make([]string, cols)
	p.list.Layout(body(size.Y-y-footH), th, len(st.Rows), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
		r := st.Rows[i]
		for c := range vals {
			vals[c] = "—"
			if c < len(r.Values) && r.Values[c] != nil {
				vals[c] = pages.Money(*r.Values[c])
			}
		}
		name := r.Metric.Name
		if name == "" {
			name = r.Metric.ID
		}
		return row(gtx, th, name, vals, false)
	})
	return layout.Dimensions{Size: size}
}

// row draws a table's row in the constraints' Max: the name at the left, the values in columns after the
// names', each right-aligned; head is the columns' titles, muted.
func row(gtx layout.Context, th *kit.Theme, name string, vals []string, head bool) layout.Dimensions {
	size := gtx.Constraints.Max
	st := kit.Roomy
	if head {
		st = kit.Small
	}
	y := (size.Y - th.Measure(gtx, "", st).Y) / 2
	ng := gtx
	ng.Constraints.Max.X = min(size.X, gtx.Dp(nameCol)-gtx.Dp(8))
	label(ng, th, 0, y, name, st, false)
	for i, v := range vals {
		right := gtx.Dp(nameCol) + (i+1)*gtx.Dp(valueCol)
		label(gtx, th, max(0, right-th.Measure(gtx, v, st).X), y, v, st, head)
	}
	return layout.Dimensions{Size: size}
}
