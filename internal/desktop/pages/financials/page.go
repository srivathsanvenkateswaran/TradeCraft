package financials

import (
	"context"
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// The page (32.12): the symbol's name, "Fundamentals and stats", a pill for each statement the source has and
// one for the key figures, Annual and Quarterly, and the statement as a table. Under it the page says where
// the figures are from. Beside tradingview.com: no breadcrumb, no tabs of the symbol's other pages, the
// overview's charts (valuation, growth, segments, dividends) aren't built, a row's figures aren't drawn on a
// chart over the table, and a figure nobody reports is a dash.
//
// The statement's table is tradingview.com's (measurements 49.4): a head 48 high over a line, "Metrics" over
// "Currency: USD" at the left and each period's title right-aligned over its column, the year 14/18 over its
// month 12/16, both muted; then a row a line item, the oldest period at the left and the trailing twelve
// months last. A main line (Key) is 56 high with its change from the period before under each figure, 13/18
// in the theme's up or down colour (in the quarterly view from the same quarter a year before, and none under
// TTM); the other lines are 40. Names and figures are 14/18 in the theme's text colour, 9 from the row's top,
// with a line under each row. The columns are 80 wide and 96 apart, the first 366 from where the names start.

// The page's lengths in dp.
const (
	pad     = 20
	statRow = 32 // a row of the key figures (P)

	headH     = 48
	keyRowH   = 56
	rowH      = 40
	textTop   = 9  // a name's and a figure's line from the row's top
	changeTop = 27 // the change's line
	lineH     = 18 // the line those are in
	firstCol  = 366
	colW      = 80
	colPitch  = 96
	rightPad  = 20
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
	list    kit.List // the key figures
	table   kit.ScrollArea
	missing pages.MissingView
}

// New is the page of symbol's financials.
func New(env pages.Env, symbol string) pages.Page {
	p := &page{env: env, symbol: symbol, got: map[string]*market.Financials{}}
	p.details.Wake, p.loads.Wake = env.Wake, env.Wake
	p.periods.Labels = []string{"Annual", "Quarterly"}
	p.list.RowHeight, p.list.Selected, p.list.Pad = statRow, -1, pad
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

// label draws s at x, y in col and returns its size.
func label(gtx layout.Context, th *kit.Theme, x, y int, s string, st kit.TextStyle, col color.NRGBA) image.Point {
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-x), gtx.Constraints.Max.Y)}
	return th.Label(gtx, s, st, col).Size
}

func (p *page) Layout(gtx layout.Context) layout.Dimensions {
	th, size := p.env.Theme, gtx.Constraints.Max
	dp := gtx.Dp
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	if p.tabs.Changed(gtx) {
		p.list.ScrollTo(0)
		p.table.ScrollTo(0)
	}
	if p.periods.Changed(gtx) {
		p.table.ScrollTo(0)
	}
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
	w := label(gtx, th, x, y, name, kit.Heavy, th.Text).X
	y += label(gtx, th, x+w+dp(8), y, p.symbol, kit.Roomy, th.Muted).Y + dp(4)
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += th.Centred(inner, "Fundamentals and stats", 28, font.SemiBold, dp(36), th.Text).Size.Y + dp(12)
	t.Pop()
	if f == nil {
		label(gtx, th, x, y, "Loading…", kit.Roomy, th.Muted)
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
	if f.Note != "" && !stats {
		foot = strings.TrimPrefix(f.Note+" · "+foot, " · ")
		foot = strings.TrimSuffix(foot, " · ")
	}
	if pill := pages.FreshPill(f.Fresh); pill != "" {
		foot = strings.TrimPrefix(foot+" · "+pill, " · ")
	}
	footH := 0
	if foot != "" {
		footH = dp(28)
		label(gtx, th, x, size.Y-footH+dp(4), foot, kit.Small, th.Muted)
	}
	if stats {
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		p.list.Layout(body(size.Y-y-footH), th, len(f.Stats), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
			st := f.Stats[i]
			v := st.Value
			if v == "" {
				v = strconv.FormatFloat(st.Num, 'f', -1, 64) + st.Unit
			}
			return statRowLayout(gtx, th, st.Name, v)
		})
		return layout.Dimensions{Size: size}
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	p.statement(body(size.Y-y-footH), th, f.Statements[p.tabs.Selected])
	return layout.Dimensions{Size: size}
}

// statement draws st as tradingview.com's table, in all of gtx's room: the head, and under it the rows, which
// scroll.
func (p *page) statement(gtx layout.Context, th *kit.Theme, st market.Statement) {
	dp, size := gtx.Dp, gtx.Constraints.Max
	x := dp(pad)
	// As many of the newest periods as fit beside the names, drawn the oldest first: the columns' indexes into
	// st.Columns (the newest first, TTM before them all) from the left.
	fit := max(1, (size.X-x-dp(firstCol)-dp(rightPad)+dp(colPitch-colW))/dp(colPitch))
	n := min(len(st.Columns), fit)
	cols := make([]int, n)
	for i := range cols {
		cols[i] = n - 1 - i
	}
	colRight := func(i int) int { return x + dp(firstCol) + i*dp(colPitch) + dp(colW) }
	right := size.X - dp(pad)
	if n > 0 {
		right = max(right, colRight(n-1)+dp(rightPad))
	}
	// text draws s with its line of lineH at top, at x, or ending at x when alignRight.
	text := func(gtx layout.Context, s string, st kit.TextStyle, col color.NRGBA, x, top, lh int, alignRight bool) {
		m := th.Measure(gtx, s, st)
		if alignRight {
			x -= m.X
		}
		label(gtx, th, x, top+(lh-m.Y)/2, s, st, col)
	}

	// The head.
	text(gtx, "Metrics", kit.Roomy, th.Muted, x, dp(textTop), dp(lineH), false)
	if unit := statementUnit(st); unit != "" {
		text(gtx, "Currency: "+unit, kit.Roomy, th.Text, x, dp(textTop+lineH), dp(lineH), false)
	}
	for i, c := range cols {
		main, sub := columnTitle(st.Columns[c], st.Period)
		if sub == "" {
			text(gtx, main, kit.Roomy, th.Muted, colRight(i), (dp(headH)-dp(lineH))/2, dp(lineH), true)
			continue
		}
		text(gtx, main, kit.Roomy, th.Muted, colRight(i), dp(textTop), dp(lineH), true)
		text(gtx, sub, kit.Small, th.Muted, colRight(i), dp(textTop+lineH), dp(16), true)
	}
	kit.Fill(gtx, image.Rect(x, dp(headH), right, dp(headH)+max(1, dp(1))), 0, th.Page)
	top := dp(headH) + max(1, dp(1))

	// The rows.
	heights := make([]int, len(st.Rows))
	total := 0
	for i, r := range st.Rows {
		heights[i] = dp(rowH)
		if r.Key {
			heights[i] = dp(keyRowH)
		}
		total += heights[i]
	}
	prev := yearBefore(st.Columns)
	rg := gtx
	rg.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-top)))
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	p.table.Layout(rg, th, total, func(gtx layout.Context, from int) {
		y := 0
		for i, r := range st.Rows {
			h := heights[i]
			if y+h <= from || y >= from+rg.Constraints.Max.Y {
				y += h
				continue
			}
			name := r.Metric.Name
			if name == "" {
				name = r.Metric.ID
			}
			ng := gtx
			ng.Constraints.Max.X = x + dp(firstCol) - dp(16)
			text(ng, name, kit.Roomy, th.Text, x, y+dp(textTop), dp(lineH), false)
			for k, c := range cols {
				v := "—"
				if c < len(r.Values) && r.Values[c] != nil {
					v = pages.Figure(*r.Values[c])
				}
				text(gtx, v, kit.Roomy, th.Text, colRight(k), y+dp(textTop), dp(lineH), true)
				if !r.Key {
					continue
				}
				if ch, ok := change(r.Values, c, prev[c]); ok {
					s, dir := pages.Percent(ch)
					col := th.Muted
					switch dir {
					case 1:
						col = th.Up
					case -1:
						col = th.Down
					}
					text(gtx, s, kit.Body, col, colRight(k), y+dp(changeTop), dp(lineH), true)
				}
			}
			kit.Fill(gtx, image.Rect(x, y+h-max(1, dp(1)), right, y+h), 0, th.Page)
			y += h
		}
	})
	t.Pop()
}

// change is the change in percent of a row's figure in column c from the one in column o, the same period a
// year before, as tradingview.com writes under a main line's figure: (now − then) / |then|. There is none
// where there is no such column (o < 0, as for TTM), where either figure is missing or the older one is 0.
func change(vals []*float64, c, o int) (float64, bool) {
	if o < 0 || c >= len(vals) || o >= len(vals) || vals[c] == nil || vals[o] == nil || *vals[o] == 0 {
		return 0, false
	}
	return (*vals[c] - *vals[o]) / math.Abs(*vals[o]) * 100, true
}

// yearBefore is, for each column, the column of the same period a year before it, or -1: a year's is the year
// before, a quarter's the same quarter of the year before ("Q3 FY2025" for "Q3 FY2026"; for a period that ends
// on a date, the one that ends 350 to 380 days before). It goes by the periods, not the columns' places, so a
// quarter a source hasn't doesn't make the change one from another quarter. TTM has none.
func yearBefore(cols []string) []int {
	type when struct {
		end      time.Time // a period that ends on a date
		q, year  int       // a fiscal label: q 0 for a year
		labelled bool
	}
	of := func(c string) (when, bool) {
		if t, err := time.Parse("1/2/2006", c); err == nil {
			return when{end: t}, true
		}
		if m := fiscalYear.FindStringSubmatch(c); m != nil {
			y, _ := strconv.Atoi(m[1])
			return when{year: y, labelled: true}, true
		}
		if m := fiscalQuarterFull.FindStringSubmatch(c); m != nil {
			q, _ := strconv.Atoi(m[1])
			y, _ := strconv.Atoi(m[2])
			return when{q: q, year: y, labelled: true}, true
		}
		return when{}, false
	}
	out := make([]int, len(cols))
	for i, c := range cols {
		out[i] = -1
		a, ok := of(c)
		if !ok || c == market.TTM {
			continue
		}
		for j, d := range cols {
			b, ok := of(d)
			if !ok || j == i || a.labelled != b.labelled {
				continue
			}
			if a.labelled && b.q == a.q && b.year == a.year-1 {
				out[i] = j
			} else if !a.labelled {
				if days := a.end.Sub(b.end).Hours() / 24; days >= 350 && days <= 380 {
					out[i] = j
				}
			}
		}
	}
	return out
}

// statementUnit is the currency of a statement's figures, as its rows say it, in capitals ("USD" for FMP's and
// Finnhub's "usd"); "" when no row's unit is a currency (Finnhub's "usd/shares" and "shares" aren't).
func statementUnit(st market.Statement) string {
	for _, r := range st.Rows {
		if currencyUnit.MatchString(r.Metric.Unit) {
			return strings.ToUpper(r.Metric.Unit)
		}
	}
	return ""
}

var currencyUnit = regexp.MustCompile(`^[A-Za-z]{3}$`)

var (
	fiscalYear    = regexp.MustCompile(`^FY(\d{4})$`)
	fiscalQuarter = regexp.MustCompile(`^(Q[1-4]) (?:FY)?\d{2}(\d{2})$`)
	// fiscalQuarterFull is fiscalQuarter with the quarter's number and the whole year.
	fiscalQuarterFull = regexp.MustCompile(`^Q([1-4]) (?:FY)?(\d{4})$`)
)

// columnTitle is a period's title in the table's head and the line under it, as tradingview.com writes them:
// "2026" over "Sep 2026" for a year, "Q4 '26" for a quarter, "TTM" alone. A source's period that ends on a
// date (Nasdaq's "9/26/2026") is the year it ends in over its month, or in the quarterly view the month alone;
// SEC EDGAR's and the keyed sources' fiscal labels ("FY2026", "Q4 FY2026", "Q1 2026") have no month to add.
func columnTitle(c, period string) (main, sub string) {
	if t, err := time.Parse("1/2/2006", c); err == nil {
		if period == "FQ" {
			return t.Format("Jan 2006"), ""
		}
		return t.Format("2006"), t.Format("Jan 2006")
	}
	if m := fiscalYear.FindStringSubmatch(c); m != nil {
		return m[1], ""
	}
	if m := fiscalQuarter.FindStringSubmatch(c); m != nil {
		return m[1] + " '" + m[2], ""
	}
	return c, ""
}

// statRowLayout draws a key figure's row in the constraints' Max: the name at the left, the value after the
// names' column, right-aligned.
func statRowLayout(gtx layout.Context, th *kit.Theme, name, value string) layout.Dimensions {
	size := gtx.Constraints.Max
	y := (size.Y - th.Measure(gtx, "", kit.Roomy).Y) / 2
	ng := gtx
	ng.Constraints.Max.X = min(size.X, gtx.Dp(firstCol)-gtx.Dp(16))
	label(ng, th, 0, y, name, kit.Roomy, th.Text)
	right := gtx.Dp(firstCol) + gtx.Dp(colW)
	label(gtx, th, max(0, right-th.Measure(gtx, value, kit.Roomy).X), y, value, kit.Roomy, th.Text)
	return layout.Dimensions{Size: size}
}
