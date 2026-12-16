package screener

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// The table's lengths in dp. The header's and the rows' heights, the header's 13 px labels and the rows'
// 14 px are measured (32.5); the columns' widths are proposals (P): tradingview.com sizes them by their
// content and scrolls sideways, and this table leaves out the columns that don't fit, from the right.
const (
	scrHeaderH   = 50
	scrRowH      = 41
	scrCellPad   = 8 // the kit's table's
	scrSymbolMin = 200
	scrSymbolCmp = 170 // in the overlay
	scrChipH     = 24  // the ticker's chip: 12 px 600 on the hover colour, radius 6 (32.5)
	scrChipPad   = 6
	scrChipR     = 6
)

// scrWidths is a column's width by its kind.
var scrWidths = map[string]unit.Dp{"price": 124, "percent": 96, "number": 104, "money": 124, "text": 176, "rating": 124}

// scrTitles is the columns' names in the header: TradingView's short ones (32.5) for the columns it has,
// and ours in their manner for the rest (P). A column that isn't here has the source's title.
var scrTitles = map[string]string{
	"close": "Price", "change": "Chg %", "volume": "Vol", "market_cap": "Mkt cap", "sector": "Sector", "industry": "Industry",
	"rating": "Tech rating", "rsi": "RSI (14)", "macd": "MACD level", "macd_signal": "MACD signal",
	"sma20": "SMA (20)", "sma50": "SMA (50)", "sma200": "SMA (200)", "ema20": "EMA (20)", "ema50": "EMA (50)", "ema200": "EMA (200)",
}

// scrTitle is a column's name in the header.
func scrTitle(c market.Column) string {
	if t := scrTitles[c.ID]; t != "" {
		return t
	}
	if c.Title != "" {
		return c.Title
	}
	return c.ID
}

// scrUnits is what follows a price, smaller: the market's currency (32.5 has "USD" after prices).
var scrUnits = map[string]string{mktUS: "USD", mktETF: "USD", mktIndia: "INR", mktCrypto: "USDT"}

// scrTicker is a symbol without its exchange.
func scrTicker(symbol string) string {
	if i := strings.IndexByte(symbol, ':'); i >= 0 {
		return symbol[i+1:]
	}
	return symbol
}

// scrGroup writes the digits before the point with a comma every three.
func scrGroup(s string) string {
	whole, rest := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		whole, rest = s[:i], s[i:]
	}
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String() + rest
}

// scrPrice is a price in the decimals its size asks for (P): a screen's row doesn't say its symbol's
// decimals, so 2 from 10 up, 4 under that and 8 under a cent, as the watchlist's prices come out.
func scrPrice(v float64) string {
	a := math.Abs(v)
	var s string
	switch {
	case a >= 10 || a == 0:
		s = strconv.FormatFloat(a, 'f', 2, 64)
	case a >= 1:
		s = strconv.FormatFloat(a, 'f', 4, 64)
		for strings.HasSuffix(s, "0") && len(s)-strings.IndexByte(s, '.') > 3 {
			s = s[:len(s)-1]
		}
	case a >= 0.01:
		s = strconv.FormatFloat(a, 'f', 4, 64)
	default:
		s = strings.TrimRight(strconv.FormatFloat(a, 'f', 8, 64), "0")
	}
	s = scrGroup(s)
	if v < 0 {
		s = "−" + s
	}
	return s
}

// The technical rating's words, which are TradingView's, and where each starts (the rating is −1 to 1).
func scrRating(v float64) string {
	switch {
	case v >= 0.5:
		return "Strong buy"
	case v > 0.1:
		return "Buy"
	case v >= -0.1:
		return "Neutral"
	case v > -0.5:
		return "Sell"
	}
	return "Strong sell"
}

// scrCellText is how a number of the column reads and its colour: a change and a rating in the up or the
// down colour, the rest in the text's.
func scrCellText(th theme.Tokens, c market.Column, v float64) (string, color.NRGBA) {
	switch c.Kind {
	case "price":
		return scrPrice(v), th.Text
	case "percent":
		s := strconv.FormatFloat(math.Abs(v), 'f', 2, 64) + "%"
		switch {
		case s == "0.00%":
			return s, th.Text
		case v > 0:
			return "+" + s, th.Up
		}
		return "−" + s, th.Down
	case "rating":
		word := scrRating(v)
		switch {
		case v > 0.1:
			return word, th.Up
		case v < -0.1:
			return word, th.Down
		}
		return word, th.Text
	}
	return scrAmount(v), th.Text
}

// scrSortRows puts rows in the order the source gives them for a sort by column: the largest first with
// desc, rows without a value last either way, and equal rows as they were.
func scrSortRows(rows []market.ScreenRow, column string, desc, text bool) {
	slices.SortStableFunc(rows, func(a, b market.ScreenRow) int {
		var c int
		if text {
			x, okA := a.Texts[column]
			y, okB := b.Texts[column]
			if okA != okB {
				if okA {
					return -1
				}
				return 1
			}
			c = strings.Compare(x, y)
		} else {
			x, okA := a.Values[column]
			y, okB := b.Values[column]
			if okA != okB {
				if okA {
					return -1
				}
				return 1
			}
			c = cmp.Compare(x, y)
		}
		if desc {
			c = -c
		}
		return c
	})
}

// shownColumns is the columns the table has room for in width px after the symbol's, and where each
// starts: edges[0] is the symbol column's left, edges[i+1] column i's, and the last where the table ends.
func (p *page) shownColumns(gtx layout.Context, width int) (cols []market.Column, edges []int) {
	symbol := gtx.Dp(scrSymbolMin)
	if p.opt.Compact {
		symbol = gtx.Dp(scrSymbolCmp)
	}
	used := symbol
	for _, c := range p.columns {
		w := scrWidths[c.Kind]
		if w == 0 {
			w = scrWidths["number"]
		}
		if used+gtx.Dp(w) > width {
			break
		}
		used += gtx.Dp(w)
		cols = append(cols, c)
	}
	// The symbol's column has the room that is left.
	x := max(symbol, symbol+width-used)
	edges = []int{0, x}
	for _, c := range cols {
		w := scrWidths[c.Kind]
		if w == 0 {
			w = scrWidths["number"]
		}
		x += gtx.Dp(w)
		edges = append(edges, x)
	}
	return cols, edges
}

// layoutTable draws the header and the rows in r, or what there is to say in their place.
func (p *page) layoutTable(gtx layout.Context, r image.Rectangle) {
	th := p.env.Theme
	if r.Dy() <= 0 || r.Dx() <= 0 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	dp := gtx.Dp
	cols, edges := p.shownColumns(gtx, r.Dx())
	head := min(dp(scrHeaderH), r.Dy())

	// The header: a title over each column, at the side its cells are at, with an arrow on the sorted one.
	line := max(1, dp(1))
	kit.Fill(gtx, image.Rect(0, head-line, r.Dx(), head), 0, th.Border)
	title := func(text string, col color.NRGBA, from, to int, right bool, arrow string) {
		room := to - from - 2*dp(scrCellPad)
		if room <= 0 {
			return
		}
		lg := gtx
		arrowW := 0
		if arrow != "" {
			arrowW = th.Measure(gtx, arrow, kit.Body).X + dp(3)
		}
		lg.Constraints = layout.Constraints{Max: image.Pt(max(0, room-arrowW), head)}
		m := op.Record(gtx.Ops)
		d := th.Label(lg, text, kit.Body, col)
		call := m.Stop()
		x := from + dp(scrCellPad)
		if right {
			x = to - dp(scrCellPad) - d.Size.X - arrowW
		}
		t := op.Offset(image.Pt(x, (head-line-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		if arrow != "" {
			a := op.Offset(image.Pt(d.Size.X+dp(3), 0)).Push(gtx.Ops)
			lg.Constraints.Max.X = arrowW
			th.Label(lg, arrow, kit.Body, col)
			a.Pop()
		}
		t.Pop()
	}
	title("Symbol", th.Muted, edges[0], edges[1], false, "")
	for i, c := range cols {
		a := p.headerArea(c.ID)
		a.Label = scrTitle(c)
		col := th.Muted
		if a.Hovered() {
			col = th.Text
		}
		arrow := ""
		if p.scr.Sort == c.ID {
			arrow = "↑"
			if p.scr.Desc {
				arrow = "↓"
			}
		}
		title(scrTitle(c), col, edges[i+1], edges[i+2], c.Kind != "text", arrow)
		t := op.Offset(image.Pt(edges[i+1], 0)).Push(gtx.Ops)
		a.Layout(gtx, th, image.Pt(edges[i+2]-edges[i+1], head-line), 0)
		t.Pop()
	}

	body := image.Pt(r.Dx(), r.Dy()-head)
	if body.Y <= 0 {
		return
	}
	defer op.Offset(image.Pt(0, head)).Push(gtx.Ops).Pop()
	bg := gtx
	bg.Constraints = layout.Exact(body)
	if p.layoutInstead(bg) {
		return
	}

	t := &p.table
	t.Header, t.RowHeight, t.SortBy = false, scrRowH, -1
	t.Cols = t.Cols[:0]
	t.Cols = append(t.Cols, kit.Col{})
	for _, c := range cols {
		w := scrWidths[c.Kind]
		if w == 0 {
			w = scrWidths["number"]
		}
		t.Cols = append(t.Cols, kit.Col{Width: w, Right: c.Kind != "text"})
	}
	t.Selected, t.SelectedFill = -1, th.RowSelected
	if p.opt.Current != nil {
		if cur := p.opt.Current(); cur != "" {
			first, end := t.InView()
			for i := max(first, 0); i < min(end, len(p.rows)); i++ {
				if p.rows[i].Symbol == cur {
					t.Selected = i
				}
			}
		}
	}
	letter, hasLetter := pages.FreshMark(p.fresh)
	unitText := scrUnits[p.scr.Market]
	t.Layout(bg, th, p.total, func(gtx layout.Context, row, col int, _ kit.RowState) layout.Dimensions {
		if row >= len(p.rows) || p.rows[row].Symbol == "" {
			return layout.Dimensions{} // not here yet: asked for as it comes into view
		}
		r := &p.rows[row]
		if col == 0 {
			return p.symbolCell(gtx, r, letter, hasLetter)
		}
		c := cols[col-1]
		if c.Kind == "text" {
			s, ok := r.Texts[c.ID]
			if !ok {
				return th.Label(gtx, "—", kit.Roomy, th.Muted)
			}
			return th.Label(gtx, s, kit.Roomy, th.Text)
		}
		v, ok := r.Values[c.ID]
		if !ok {
			return th.Label(gtx, "—", kit.Roomy, th.Muted)
		}
		s, colour := scrCellText(th.Tokens, c, v)
		d := th.Label(gtx, s, kit.Roomy, colour)
		if (c.Kind == "price" || c.Kind == "money") && unitText != "" {
			// The currency after the number, smaller (32.5), on the number's baseline as near as the two
			// line boxes allow.
			gap := gtx.Dp(4)
			small := th.Measure(gtx, unitText, kit.Tiny)
			at := op.Offset(image.Pt(d.Size.X+gap, d.Size.Y-small.Y-gtx.Dp(1))).Push(gtx.Ops)
			u := th.Label(gtx, unitText, kit.Tiny, th.Muted)
			at.Pop()
			d.Size.X += gap + u.Size.X
		}
		return d
	})
	p.wanted(t.InView())
}

// symbolCell draws a row's first cell: the ticker as a chip, the data-mode letter of a market that isn't
// live, and the name. TradingView has a flag mark and the company's logo before the ticker, which aren't
// drawn: the flag is the watchlist's, and logos are its own art.
func (p *page) symbolCell(gtx layout.Context, r *market.ScreenRow, letter string, hasLetter bool) layout.Dimensions {
	th := p.env.Theme
	dp := gtx.Dp
	h := dp(scrChipH)
	lineH := gtx.Sp(12) * 14 / 10
	m := op.Record(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Constraints{Max: image.Pt(1<<16, h)}
	td := th.Centred(cg, scrTicker(r.Symbol), 12, font.SemiBold, lineH, th.Text)
	call := m.Stop()
	chip := image.Pt(td.Size.X+2*dp(scrChipPad), h)
	kit.Fill(gtx, image.Rectangle{Max: chip}, dp(scrChipR), th.Hover)
	t := op.Offset(image.Pt(dp(scrChipPad), (h-td.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	x := chip.X
	if hasLetter {
		x += dp(4)
		ls := th.Measure(gtx, letter, kit.TenBold)
		t := op.Offset(image.Pt(x, (h-ls.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, letter, kit.TenBold, th.Warning)
		t.Pop()
		x += ls.X
	}
	if room := gtx.Constraints.Max.X - x - dp(8); r.Name != "" && room > dp(24) {
		ng := gtx
		ng.Constraints = layout.Constraints{Max: image.Pt(room, h)}
		ns := th.Measure(gtx, "", kit.Roomy)
		t := op.Offset(image.Pt(x+dp(8), (h-ns.Y)/2)).Push(gtx.Ops)
		d := th.Label(ng, r.Name, kit.Roomy, th.Text)
		t.Pop()
		x += dp(8) + d.Size.X
	}
	return layout.Dimensions{Size: image.Pt(min(x, gtx.Constraints.Max.X), h)}
}

// headerArea is the click area of the column's title.
func (p *page) headerArea(id string) *kit.Area {
	if p.headers == nil {
		p.headers = map[string]*kit.Area{}
	}
	a := p.headers[id]
	if a == nil {
		a = &kit.Area{}
		p.headers[id] = a
	}
	return a
}
