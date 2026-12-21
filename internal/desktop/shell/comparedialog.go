package shell

import (
	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
)

// The Compare button and its dialog (measurements 31.4). The dialog is symbol search's, in Compare's mode: no
// head, close button or foot, 840 × 565, a row that shows three pills under the pointer, and while the field is
// empty the compares added last over TradingView's defaults.

const (
	// compareHeight is the card's height, 565 dp; its width is symbol search's.
	compareHeight = 565
	// The heading over the empty field's list is compareHeadH high.
	compareHeadH = 32
	// A pill is comparePillH high with comparePillPad each side of its word, comparePillGap apart, and the strip
	// of the card's colour under them reaches comparePillLead before the first.
	comparePillH    = 24
	comparePillPad  = 8
	comparePillGap  = 8
	comparePillLead = 16
	compareCheck    = 18 // the tick of a symbol that is there already
)

// comparePills are the pills' names, in the order of chart.CompareScale.
var comparePills = [3]string{"Same % scale", "New price scale", "New pane"}

// compareDefaults are what the empty field offers after the compares added last: TradingView's SPX, NDX, DJI,
// NI225, DEU30 and UKX. TradeCraft has DEU30, a CFD, as the index itself, XETR:DAX; the names and exchanges are
// what its symbol search gives (providers' indices.go), and their bars come from Yahoo.
var compareDefaults = []Symbol{
	{ID: "SP:SPX", Name: "S&P 500", Type: "index", Exchange: "SP"},
	{ID: "NASDAQ:NDX", Name: "NASDAQ-100 Index", Type: "index", Exchange: "NASDAQ"},
	{ID: "DJ:DJI", Name: "Dow Jones Industrial Average", Type: "index", Exchange: "DJ"},
	{ID: "TVC:NI225", Name: "Japan 225 Index", Type: "index", Exchange: "TVC"},
	{ID: "XETR:DAX", Name: "DAX Index", Type: "index", Exchange: "XETR"},
	{ID: "FTSE:UKX", Name: "FTSE 100 Index", Type: "index", Exchange: "FTSE"},
}

// initCompare adds the Compare button to the header, after the symbol.
func (s *Shell) initCompare() {
	a := &s.compareButton
	a.Label, a.Tip = compareTip, kit.Tip{Name: compareTip}
	s.addHeaderItem(headerItem{
		ID: "compare", Group: afterSymbol, Order: 0,
		Width:  func(gtx layout.Context, _ bool) int { return gtx.Dp(undoButtonWidth) },
		Layout: s.layoutCompareButton,
	})
}

// compareTip is the button's tooltip and name (measurements 31.1).
const compareTip = "Compare symbols"

// layoutCompareButton draws the header's Compare button: the icon in the 38 dp square.
func (s *Shell) layoutCompareButton(gtx layout.Context, r image.Rectangle, _ bool) {
	a, th := &s.compareButton, s.th
	for a.Clicked(gtx) {
		s.openCompare(&a.Button)
		gtx.Execute(op.InvalidateCmd{})
	}
	a.Open = s.search.compare && s.search.dialog.IsOpen(&s.host)
	box := image.Rectangle{Max: r.Size()}
	barFill(gtx, th, box, a, false, headerColoursOf(th.Name))
	px := gtx.Dp(undoIconSize)
	t := op.Offset(image.Pt((box.Dx()-px)/2, (box.Dy()-px)/2)).Push(gtx.Ops)
	icons.Compare.Draw(gtx, undoIconSize, th.Text)
	t.Pop()
	a.Layout(gtx, th, box.Size(), barRadius)
}

// openCompare opens the dialog for the chart the shell works on: a click on a row adds the symbol on Same %
// scale and the dialog stays open for the next one, which its row marks as taken. from is the button that has
// the focus back when the dialog closes, or nil.
func (s *Shell) openCompare(from kit.Anchor) {
	q := &s.search
	sl := s.slot
	s.openSearch("Compare symbol", "", func(sym string) { s.addCompare(sl, sym, chart.ComparePercent) }, from)
	q.compare, q.keep = true, true
	q.has = func(sym string) bool { return sym == sl.shown.Symbol || slices.Contains(sl.shown.Compares, sym) }
	q.field.Placeholder = comparePlaceholder
	q.dialog.Left, q.dialog.Flush = nil, true
	q.now = false
}

// comparePlaceholder is what Compare's empty field says (measurements 31.4).
const comparePlaceholder = "Symbol, ISIN, or CUSIP"

// compareStart is what the empty field lists: the symbols compared last, newest first, and the defaults that
// aren't among them. It is made again when the compares added last change.
func (s *Shell) compareStart() {
	q := &s.search
	key := strings.Join(s.recentCompares, ",") + "|"
	if q.startFor == key && len(q.results) > 0 {
		return
	}
	q.startFor, q.resultsFor, q.list.Selected = key, "", -1
	q.results = q.results[:0]
	for _, sym := range s.recentCompares {
		q.results = append(q.results, Symbol{ID: sym, Name: sym, Exchange: exchangeOf(sym)})
	}
	for _, d := range compareDefaults {
		if !slices.Contains(s.recentCompares, d.ID) {
			q.results = append(q.results, d)
		}
	}
}

// exchangeOf is the part of a symbol before its colon, as a result's exchange.
func exchangeOf(sym string) string {
	if exch, _, ok := strings.Cut(sym, ":"); ok {
		if len(exch) <= 3 {
			return strings.ToUpper(exch)
		}
		return strings.ToUpper(exch[:1]) + strings.ToLower(exch[1:])
	}
	return ""
}

// layoutCompareHeading draws "Recent symbols" over the empty field's list at y, and returns its height.
func (s *Shell) layoutCompareHeading(gtx layout.Context, y int) int {
	dp := gtx.Dp
	h := dp(unit.Dp(compareHeadH))
	line := s.th.Measure(gtx, "", kit.Tiny).Y
	t := op.Offset(image.Pt(dp(searchRowInset+searchRowPad), y+(h-line)/2)).Push(gtx.Ops)
	s.th.Label(gtx, "RECENT SYMBOLS", kit.Tiny, theme.Hex("#8c8c8c")) // 11 sp, in capitals (measurements 31.4)
	t.Pop()
	return h
}

// comparePillColours are the pill's fill and text on the card: white at 10% with white text, and black at 5% with
// black text in the light theme (measurements 31.4).
func comparePillColours(name string, panel color.NRGBA) (fill, text color.NRGBA) {
	if name == theme.Light.Name {
		return theme.ForLinearBlend(theme.RGBA(0, 0, 0, 0.05), panel), theme.Hex("#000000")
	}
	return theme.ForLinearBlend(theme.RGBA(255, 255, 255, 0.10), panel), theme.Hex("#ffffff")
}

// layoutComparePills draws the end of a row of Compare's dialog for symbol sym in a row of size: a tick for a
// symbol that is there already, and under the pointer a strip of the card's colour with the three pills on it.
// A pill adds the symbol on its scale.
func (s *Shell) layoutComparePills(gtx layout.Context, sym string, size image.Point, hovered, taken bool) {
	q, th, dp := &s.search, s.th, gtx.Dp
	if taken {
		box := dp(searchAddBox)
		in := (box - dp(compareCheck)) / 2
		t := op.Offset(image.Pt(size.X-box+in, (size.Y-box)/2+in)).Push(gtx.Ops)
		icons.Check.Draw(gtx, compareCheck, th.Muted)
		t.Pop()
		return
	}
	if !hovered {
		return
	}
	fill, text := comparePillColours(th.Name, th.Panel)
	var words [3]image.Point
	total := 0
	for i, name := range comparePills {
		words[i] = th.Measure(gtx, name, kit.Body)
		total += words[i].X + 2*dp(comparePillPad)
	}
	total += 2 * dp(comparePillGap)
	left := size.X - total
	// The strip hides the exchange and the type under it: it reaches to the row's end.
	strip := image.Rect(left-dp(comparePillLead), 0, size.X+dp(searchRowPad), size.Y)
	kit.Fill(gtx, strip, 0, th.Panel)
	x := left
	top := (size.Y - dp(comparePillH)) / 2
	for i := range comparePills {
		w := words[i].X + 2*dp(comparePillPad)
		r := image.Rect(x, top, x+w, top+dp(comparePillH))
		a := &q.pills[i]
		a.Label = comparePills[i]
		for a.Clicked(gtx) {
			s.addCompare(q.slot, sym, chart.CompareScale(i))
		}
		t := op.Offset(r.Min).Push(gtx.Ops)
		kit.Fill(gtx, image.Rectangle{Max: r.Size()}, r.Dy()/2, fill)
		l := op.Offset(image.Pt(dp(comparePillPad), (r.Dy()-words[i].Y)/2)).Push(gtx.Ops)
		th.Label(gtx, comparePills[i], kit.Body, text)
		l.Pop()
		a.Layout(gtx, th, r.Size(), unit.Dp(comparePillH/2))
		t.Pop()
		x += w + dp(comparePillGap)
	}
}
