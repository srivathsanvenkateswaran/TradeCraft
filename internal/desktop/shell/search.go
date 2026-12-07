package shell

import (
	"context"
	"image"
	"image/color"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/theme"
)

// Symbol search is tradingview.com's dialog (measurements file, section 3): a field with a magnifier and
// the results under it. Its title is only for screen readers, as TradingView's is. TradingView's category
// tabs filter by asset class, which TradeCraft's search can't, so they aren't there; nor are the symbols'
// logos or the spread calculator. Under the list is TradeCraft's own line about where its data comes from.

const (
	// searchPause is how long the field has to stay as it is before its text is searched for. TradingView
	// asks 13 to 28 ms after a key, and a key that comes sooner than about 20 ms replaces the request.
	searchPause = 20 * time.Millisecond
	// searchMost is how many results are shown.
	searchMost = 30
	// searchTimeout bounds one search.
	searchTimeout = 30 * time.Second
)

// searchHint is TradeCraft's own: where its data comes from.
const searchHint = "Crypto: Binance (falls back to Coinbase and Kraken). US stocks and ETFs: Nasdaq. Forex: Kraken. " +
	"Global indices, futures and non-US stocks use Yahoo symbols (YAHOO:^FTSE, YAHOO:GC=F) when Yahoo is reachable."

// searchPlaceholder is what the empty field says. TradingView's offers ISIN and CUSIP, which TradeCraft's
// search doesn't take; this is today's browser version's.
const searchPlaceholder = "BTC, AAPL, EURUSD, ^FTSE, VOD.L…"

// The dialog's lengths in dp, measured on tradingview.com (section 3). TradingView's px are the shell's dp.
const (
	// The card is searchWidth × searchHeight at most, searchMargin from the window's edges, in the middle.
	// In a window searchNarrow wide or less it is searchSmallW × searchSmallH at most.
	searchWidth  = 840
	searchHeight = 680
	searchNarrow = 800
	searchSmallW = 560
	searchSmallH = 562
	searchMargin = 20
	searchRadius = 20
	// The field's row: padding 16 20 4 around a field of 40 with no fill and no line.
	searchPad         = 20
	searchFieldTop    = 16
	searchFieldBottom = 4
	searchFieldH      = 40
	searchIconBox     = 28 // the magnifier's box, at the field's left edge
	searchTextLeft    = 32 // from the field's left edge to the text
	// Clear, at the field's right end while it has text: 28 high, 7 at each side of its word, corners of 8.
	searchClearH   = 28
	searchClearPad = 7
	searchClearGap = 8 // between the text and Clear
	// The list starts searchListGap under the field's row (TradingView's 8 under its tabs) and has 1 above
	// its first row and 6 under its last.
	searchListGap    = 8
	searchListTop    = 1
	searchListBottom = 6
	// A row: 58 high, its text searchRowPad from its sides, the ticker's line on top of the name's. Its fill
	// is searchRowInset inside it, with corners of searchRowRadius.
	searchRowH      = 58
	searchRowPad    = 20
	searchRowTop    = 8
	searchRowInset  = 12
	searchRowRadius = 8
	searchRightGap  = 24 // left of the exchange
	// The type's pill after the name: 12 high, 3 below the name line's top, 6 after the name, its word
	// 6 inside it, corners of 3.
	searchBadgeH   = 12
	searchBadgeTop = 3
	searchBadgeGap = 6
	searchBadgePad = 6
	searchBadgeR   = 3
	// The foot, TradeCraft's: a line, then the hint searchFootTop under it and searchFootBottom above the
	// card's bottom.
	searchFootTop    = 12
	searchFootBottom = 16
)

// Text sizes in sp and line heights in dp, measured (section 3).
const (
	searchTextSize   = unit.Sp(16) // the field's text and a result's ticker
	searchTickerLine = 24
	searchNameSize   = unit.Sp(13) // a result's name and exchange
	searchNameLine   = 18
	searchBadgeSize  = unit.Sp(8) // bold, in capitals
	searchClearSize  = unit.Sp(14)
	searchClearLine  = 18
	searchFootSize   = unit.Sp(12) // the hint, as the change-interval box's (section 4.1)
	searchFootLine   = 18
)

// searchColours are the dialog's colours the theme has no token for, as measured. The card, the text, the
// matched part of a ticker and the foot's line are the theme's Panel, Text, Accent and Border.
type searchColours struct {
	edge              color.NRGBA // the line around the card; none in the light theme
	icon, placeholder color.NRGBA
	clear             color.NRGBA
	name              color.NRGBA // a result's name and exchange
	badge, badgeText  color.NRGBA // the type's pill
	row               color.NRGBA // over the card, under a row that is hovered or highlighted
	hint              color.NRGBA
}

func searchColoursOf(name string) searchColours {
	if name == theme.Light.Name {
		return searchColours{
			icon: theme.Hex("#707070"), placeholder: theme.Hex("#b8b8b8"), clear: theme.Hex("#8c8c8c"),
			name: theme.Hex("#464646"), badge: theme.RGBA(99, 99, 99, 0.15), badgeText: theme.Hex("#000000"),
			row: theme.RGBA(0, 0, 0, 0.05), hint: theme.Hex("#707070"),
		}
	}
	return searchColours{
		edge: theme.RGBA(140, 140, 140, 0.1),
		icon: theme.Hex("#8c8c8c"), placeholder: theme.Hex("#555555"), clear: theme.Hex("#707070"),
		name: theme.Hex("#b8b8b8"), badge: theme.RGBA(184, 184, 184, 0.2), badgeText: theme.Hex("#b8b8b8"),
		row: theme.RGBA(255, 255, 255, 0.05), hint: theme.Hex("#8c8c8c"),
	}
}

// search is the dialog's state, kept while the window is open.
type search struct {
	popup kit.Popup
	field kit.TextField
	list  kit.List
	clear kit.Area

	title string
	pick  func(symbol string) // nil: setSymbol

	// results are the rows, for the text resultsFor; the field may say something else since.
	results    []Symbol
	resultsFor string
	// due is when the field's text is searched for, or zero when nothing waits; now is a search that runs
	// in the dialog's next layout, without the pause.
	due  time.Time
	now  bool
	runs loader.Loader[[]Symbol]
	// focus is whether the field takes the keyboard when the dialog is laid out next, and selectAll whether
	// its text is selected then: it is when the dialog opens with a text, and isn't when it opens with a
	// letter typed on the window.
	focus, selectAll bool
}

// initSearch makes the symbol button and a letter typed on the window open symbol search.
func (s *Shell) initSearch() {
	q := &s.search
	q.runs.Timeout, q.runs.Wake = searchTimeout, s.cfg.Wake
	// However it closes (a pick, Esc, a click outside), the search in flight stops: it would wake the window
	// for nothing.
	q.popup = kit.Popup{Place: kit.Centered, Modal: true, Content: s.layoutSearch, OnClose: q.stop}
	q.list.Selected = -1
	s.header.onSymbol = func() { s.openSearch("Symbol search", ticker(s.shown.Symbol), nil) }
	s.onLetter(s.typedLetter)
}

// openSearch opens the dialog. pick is what choosing a symbol does (nil: setSymbol). PR 5 passes its own
// to add a symbol to a watchlist.
//
// The field has initial in it, selected so that typing replaces it, and the results for it are asked for
// at once, as on tradingview.com, whose symbol button opens the dialog with the symbol on the chart.
func (s *Shell) openSearch(title, initial string, pick func(symbol string)) {
	q := &s.search
	q.title, q.pick = title, pick
	q.results, q.resultsFor, q.list.Selected = nil, "", -1
	q.runs.Stop()
	q.field.SetText(initial)
	q.due, q.now = time.Time{}, strings.TrimSpace(initial) != ""
	q.focus, q.selectAll = true, true
	s.host.Open(&q.popup)
}

// typedLetter is a letter typed on the window without a field or a popup to take it. The first opens symbol
// search with it in the field, the caret after it, and searches at once. Those that the window reads in the
// same frame, before the field has the keyboard, come here too and go in after it.
func (s *Shell) typedLetter(letter string) {
	q := &s.search
	if !s.host.IsOpen(&q.popup) {
		s.openSearch("Symbol search", "", nil)
	}
	q.field.Insert(letter)
	q.selectAll, q.now = false, true
}

// closeSearch closes the dialog. Its OnClose stops the search.
func (s *Shell) closeSearch() { s.host.Close(&s.search.popup) }

// stop stops the search in flight and the one that waits for its pause.
func (q *search) stop() {
	q.runs.Stop()
	q.due, q.now = time.Time{}, false
}

// pickSearch closes the dialog and does what choosing sym does.
func (s *Shell) pickSearch(sym string) {
	q := &s.search
	pick := q.pick
	s.closeSearch()
	switch {
	case sym == "":
	case pick != nil:
		pick(sym)
	default:
		s.setSymbol(sym)
	}
}

// rows is how many rows the list has: the results, or one that opens the typed text when its search found
// nothing.
func (q *search) rows() int {
	if len(q.results) > 0 {
		return len(q.results)
	}
	if q.raw() != "" {
		return 1
	}
	return 0
}

// raw is the typed text, in capitals, when the dialog offers to open it as it is.
func (q *search) raw() string {
	t := strings.TrimSpace(q.field.Text())
	if t == "" || len(q.results) > 0 || q.resultsFor != t {
		return ""
	}
	return strings.ToUpper(t)
}

// chosen is what Enter opens: the highlighted result, or the typed text in capitals, as on tradingview.com.
func (q *search) chosen() string {
	if i := q.list.Selected; i >= 0 && i < len(q.results) {
		return q.results[i].ID
	}
	return strings.ToUpper(strings.TrimSpace(q.field.Text()))
}

// searchEvents reads the dialog's keys and clicks, and starts and takes its searches.
//
// Down and Up are read first, before anything of the field that takes a context: its editor takes them
// while it has the keyboard. As on tradingview.com, the first Down highlights the first row, Up stops at
// it, and the highlighted row's symbol is written in the field, which doesn't search for it: the search
// that waited for the pause, or was in flight, for what was typed before is dropped too, and the highlight
// stays.
func (s *Shell) searchEvents(gtx layout.Context) {
	q := &s.search
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && len(q.results) > 0 {
			delta := 1
			if e.Name == key.NameUpArrow {
				delta = -1
			}
			q.list.Move(delta, len(q.results))
			q.field.SetText(q.results[q.list.Selected].ID)
			q.stop()
		}
	}
	if q.focus {
		// Focus first: SetText after it leaves the text unselected, and the next letter goes after it.
		q.focus = false
		text := q.field.Text()
		q.field.Focus(gtx)
		if !q.selectAll {
			q.field.SetText(text)
		}
	}
	if q.field.Escaped(gtx) {
		s.closeSearch() // at once, as on tradingview.com
		return
	}
	if _, ok := q.field.Submitted(gtx); ok {
		s.pickSearch(q.chosen())
		return
	}
	if i, ok := q.list.Clicked(gtx); ok {
		sym := q.raw()
		if i < len(q.results) {
			sym = q.results[i].ID
		}
		s.pickSearch(sym)
		return
	}
	for q.clear.Clicked(gtx) {
		q.field.SetText("")
		q.focus, q.selectAll = true, false
		gtx.Execute(op.InvalidateCmd{})
	}

	if q.field.Changed(gtx) {
		q.due = gtx.Now.Add(searchPause)
	}
	if q.now {
		q.now, q.due = false, gtx.Now
	}
	text := strings.TrimSpace(q.field.Text())
	if text == "" {
		q.runs.Stop()
		q.due, q.results, q.resultsFor, q.list.Selected = time.Time{}, nil, "", -1
	}
	if !q.due.IsZero() {
		if gtx.Now.Before(q.due) {
			gtx.Execute(op.InvalidateCmd{At: q.due})
		} else {
			q.due = time.Time{}
			data := s.cfg.Data
			q.runs.Start(text, func(ctx context.Context) ([]Symbol, error) {
				return data.Search(ctx, text)
			})
		}
	}
	// A result is shown only while the field still says what was searched for: one for an older text
	// never replaces what a newer one shows.
	if r, ok := q.runs.Take(); ok && r.Label == text {
		q.results, q.resultsFor = nil, text
		// TradingView has no state of its own for a search that failed (section 3): the dialog says what it
		// says when nothing matches, here the row that opens the text, and the log says why.
		if r.Err != nil {
			logf("symbol search for %q: %v", text, r.Err)
		}
		if r.Err == nil && len(r.Val) > 0 {
			q.results = r.Val[:min(len(r.Val), searchMost)]
		}
		q.list.Selected = -1
		q.list.ScrollTo(0)
	}
}

// searchSize is the card's size in a window of window px.
func searchSize(gtx layout.Context, window image.Point) image.Point {
	w, h := gtx.Dp(searchWidth), gtx.Dp(searchHeight)
	if window.X <= gtx.Dp(searchNarrow) {
		w, h = gtx.Dp(searchSmallW), gtx.Dp(searchSmallH)
	}
	margin := 2 * gtx.Dp(searchMargin)
	return image.Pt(max(0, min(w, window.X-margin)), max(0, min(h, window.Y-margin)))
}

// layoutSearch is the dialog's card. The host lays it out in the window less its margin of 8 dp.
func (s *Shell) layoutSearch(gtx layout.Context) layout.Dimensions {
	q, th := &s.search, s.th
	s.searchEvents(gtx)
	if !s.host.IsOpen(&q.popup) {
		return layout.Dimensions{}
	}
	dp := gtx.Dp
	cols := searchColoursOf(th.Name)
	margin := 8 // the host's, in dp
	size := searchSize(gtx, gtx.Constraints.Max.Add(image.Pt(2*dp(unit.Dp(margin)), 2*dp(unit.Dp(margin)))))
	size = gtx.Constraints.Constrain(size)
	card := image.Rectangle{Max: size}
	radius := dp(searchRadius)
	kit.Shadow(gtx, th, card, radius, kit.Scrimmed(th))
	kit.Fill(gtx, card, radius, th.Panel)
	if cols.edge.A > 0 {
		kit.Border(gtx, card, radius, theme.ForLinearBlend(cols.edge, th.Panel))
	}
	defer clip.UniformRRect(card, radius).Push(gtx.Ops).Pop()
	// The title, for screen readers only.
	area := clip.Rect(card).Push(gtx.Ops)
	semantic.LabelOp(q.title).Add(gtx.Ops)
	area.Pop()

	pad := dp(searchPad)
	field := image.Rect(pad, dp(searchFieldTop), size.X-pad, dp(searchFieldTop)+dp(searchFieldH))
	s.layoutSearchField(gtx, field, cols)

	// The foot, at the card's bottom.
	foot := s.wrappedText(gtx, searchHint, searchFootSize, dp(searchFootLine), size.X-2*pad, cols.hint)
	footTop := size.Y - dp(searchFootBottom) - foot.size.Y
	foot.add(gtx.Ops, image.Pt(pad, footTop))
	line := max(1, dp(1))
	lineY := footTop - dp(searchFootTop) - line
	kit.Fill(gtx, image.Rect(0, lineY, size.X, lineY+line), 0, th.Border)

	// The results, between the field's row and the foot.
	top := field.Max.Y + dp(searchFieldBottom) + dp(searchListGap) + dp(searchListTop)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, max(0, lineY-dp(searchListBottom)-top))}
	lth := *th
	lth.Hover = color.NRGBA{} // the rows draw their own fill, inset
	q.list.RowHeight = searchRowH
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	q.list.Layout(lgtx, &lth, q.rows(), func(gtx layout.Context, i int, st kit.RowState) layout.Dimensions {
		return s.layoutSearchRow(gtx, i, st, cols)
	})
	t.Pop()
	return layout.Dimensions{Size: size}
}

// layoutSearchField draws the field's row in r: the magnifier, the text field and Clear. The field has no
// line of its own and no ring with the keyboard: the kit's field, which has no fill, draws its line in the
// card's colour and is cut inside its ring.
func (s *Shell) layoutSearchField(gtx layout.Context, r image.Rectangle, cols searchColours) {
	q, th := &s.search, s.th
	dp := gtx.Dp
	box := dp(searchIconBox)
	t := op.Offset(image.Pt(r.Min.X, r.Min.Y+(r.Dy()-box)/2)).Push(gtx.Ops)
	icons.Search.Draw(gtx, searchIconBox, cols.icon)
	t.Pop()

	right := r.Max.X
	if q.field.Text() != "" {
		w := s.measure(gtx, "Clear", searchClearSize, font.Normal) + 2*dp(searchClearPad)
		h := dp(searchClearH)
		cr := image.Rect(r.Max.X-w, r.Min.Y+(r.Dy()-h)/2, r.Max.X, r.Min.Y+(r.Dy()+h)/2)
		t := op.Offset(cr.Min).Push(gtx.Ops)
		if q.clear.Hovered() {
			kit.Fill(gtx, image.Rectangle{Max: cr.Size()}, dp(8), th.Hover)
		}
		word := s.textLine(gtx, "Clear", searchClearSize, font.Normal, dp(searchClearLine), w, cols.clear)
		word.add(gtx.Ops, image.Pt(dp(searchClearPad), (h-dp(searchClearLine))/2))
		q.clear.Label = "Clear"
		q.clear.Layout(gtx, th, cr.Size(), 8)
		t.Pop()
		right = cr.Min.X - dp(searchClearGap)
	}

	fth := *th
	fth.Border, fth.Muted = th.Panel, cols.placeholder
	const kitPad = 13 // the kit's search field has its text 13 dp inside it
	left := r.Min.X + dp(searchTextLeft) - dp(kitPad)
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, right+dp(kitPad)-left), r.Dy())}
	q.field.Size, q.field.Caps, q.field.Placeholder = kit.Search, true, searchPlaceholder
	m := op.Record(gtx.Ops)
	d := q.field.Layout(fgtx, &fth, &s.focus)
	call := m.Stop()
	at := image.Pt(left, r.Min.Y+(r.Dy()-d.Size.Y)/2)
	// The cut leaves out the ring: its 2 dp at the top and the bottom, and its rounded left end, which is
	// within the kit's corner radius of 8 dp. The text starts 13 dp in, the caret half a dp before it.
	const kitRing, kitCorner = 2, 8
	cut := clip.Rect(image.Rect(at.X+dp(kitCorner+1), at.Y+dp(kitRing), right, at.Y+d.Size.Y-dp(kitRing))).Push(gtx.Ops)
	t = op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	cut.Pop()
}

// layoutSearchRow draws row i of the list: a result, or the row that opens the typed text. The list gives
// it the row less 10 dp at each side.
func (s *Shell) layoutSearchRow(gtx layout.Context, i int, st kit.RowState, cols searchColours) layout.Dimensions {
	q, th := &s.search, s.th
	dp := gtx.Dp
	const listPad = 10 // the kit's, at the row's sides
	size := gtx.Constraints.Max
	if st.Hovered || st.Selected {
		in := dp(searchRowInset - listPad)
		kit.Fill(gtx, image.Rect(in, 0, size.X-in, size.Y), dp(searchRowRadius), theme.ForLinearBlend(cols.row, th.Panel))
	}
	x, right := dp(searchRowPad-listPad), size.X-dp(searchRowPad-listPad)
	tickerLine, nameLine := dp(searchTickerLine), dp(searchNameLine)
	if i >= len(q.results) {
		hint := s.textLine(gtx, "press Enter", searchNameSize, font.Normal, nameLine, right-x, cols.name)
		hint.add(gtx.Ops, image.Pt(right-hint.size.X, (size.Y-nameLine)/2))
		open := s.textLine(gtx, "Open "+q.raw(), searchTextSize, font.Normal, tickerLine, max(0, right-hint.size.X-dp(searchRightGap)-x), th.Text)
		open.add(gtx.Ops, image.Pt(x, (size.Y-tickerLine)/2))
		return layout.Dimensions{Size: size}
	}
	r := q.results[i]
	query := q.resultsFor
	if k := strings.LastIndexByte(query, ':'); k >= 0 { // "BINANCE:ETH" matches the ticker ETHUSDT
		query = query[k+1:]
	}

	// The exchange, in the middle of the row's height at its right.
	var exch centred
	if r.Exchange != "" {
		exch = s.textLine(gtx, r.Exchange, searchNameSize, font.Normal, nameLine, (right-x)/3, cols.name)
		exch.add(gtx.Ops, image.Pt(right-exch.size.X, (size.Y-nameLine)/2))
	}
	room := right - x
	if exch.size.X > 0 {
		room -= exch.size.X + dp(searchRightGap)
	}

	// The ticker: all of it in the accent colour when the text is in it, as TradingView's server marks it.
	tk := ticker(r.ID)
	col := th.Text
	if query != "" && strings.Contains(strings.ToUpper(tk), strings.ToUpper(query)) {
		col = th.Accent
	}
	sym := s.textLine(gtx, tk, searchTextSize, font.Normal, tickerLine, max(0, room), col)
	sym.add(gtx.Ops, image.Pt(x, dp(searchRowTop)))

	// The name, with the part that is the text in the accent colour, and the type's pill after it.
	nameY := dp(searchRowTop) + tickerLine
	badge := strings.ToUpper(r.Type)
	bw := 0
	if badge != "" {
		bw = s.measure(gtx, badge, searchBadgeSize, font.Bold) + 2*dp(searchBadgePad)
	}
	nameRoom := room
	if bw > 0 {
		nameRoom -= bw + dp(searchBadgeGap)
	}
	name := s.highlighted(gtx, r.Name, matchIn(r.Name, query), searchNameSize, font.Normal, nameLine, max(0, nameRoom), cols.name, th.Accent)
	name.add(gtx.Ops, image.Pt(x, nameY))
	if bw > 0 && nameRoom >= 0 {
		bh := dp(searchBadgeH)
		bx, by := x+name.size.X, nameY+dp(searchBadgeTop)
		if name.size.X > 0 {
			bx += dp(searchBadgeGap)
		}
		kit.Fill(gtx, image.Rect(bx, by, bx+bw, by+bh), dp(searchBadgeR), theme.ForLinearBlend(cols.badge, th.Panel))
		b := s.textLine(gtx, badge, searchBadgeSize, font.Bold, bh, bw, cols.badgeText)
		b.add(gtx.Ops, image.Pt(bx+dp(searchBadgePad), by))
	}
	return layout.Dimensions{Size: size}
}

// matchIn is where q first is in s, ignoring case, in runes [start, end); [0, 0) when it isn't.
func matchIn(s, q string) [2]int {
	q = strings.TrimSpace(q)
	if q == "" {
		return [2]int{}
	}
	i := strings.Index(strings.ToUpper(s), strings.ToUpper(q))
	if i < 0 || len(strings.ToUpper(s)) != len(s) { // a capital of another length: no place to show
		return [2]int{}
	}
	start := utf8.RuneCountInString(s[:i])
	return [2]int{start, start + utf8.RuneCountInString(q)}
}

// textLine records str on one line of at most width px, cut off with "…", lineHeight px high with the text
// in its middle, as a browser draws a line. It is labelled with str for screen readers and kittest.
func (s *Shell) textLine(gtx layout.Context, str string, size unit.Sp, weight font.Weight, lineHeight, width int, col color.NRGBA) centred {
	return s.highlighted(gtx, str, [2]int{}, size, weight, lineHeight, width, col, col)
}

// highlighted is textLine with the runes from match[0] to match[1] in hi.
func (s *Shell) highlighted(gtx layout.Context, str string, match [2]int, size unit.Sp, weight font.Weight, lineHeight, width int, col, hi color.NRGBA) centred {
	f := s.th.Font
	f.Weight = weight
	s.shaper.LayoutString(text.Parameters{
		Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(width, 1), MaxLines: 1, Truncator: "…", Locale: gtx.Locale,
	}, str)
	m := op.Record(gtx.Ops)
	w := 0
	var buf [64]text.Glyph
	part := buf[:0]
	in, runes, base := false, 0, float32(0)
	flush := func() {
		if len(part) > 0 {
			c := col
			if in {
				c = hi
			}
			fillGlyphs(gtx.Ops, s.shaper, part, f32.Pt(float32(part[0].X)/64, base), c)
			part = part[:0]
		}
	}
	first := true
	for g, ok := s.shaper.NextGlyph(); ok; g, ok = s.shaper.NextGlyph() {
		if first {
			first = false
			a, d := g.Ascent.Ceil(), g.Descent.Ceil()
			base = float32((lineHeight-a-d)/2 + a)
			in = runes >= match[0] && runes < match[1]
		}
		// A part ends where the match starts or ends, or when the buffer is full.
		if now := runes >= match[0] && runes < match[1]; now != in || len(part) == cap(part) {
			flush()
			in = now
		}
		part = append(part, g)
		if g.Flags&text.FlagClusterBreak != 0 {
			runes += int(g.Runes)
		}
		w = max(w, (g.X + g.Advance).Ceil())
	}
	flush()
	box := image.Pt(min(w, width), lineHeight)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	semantic.LabelOp(str).Add(gtx.Ops)
	area.Pop()
	return centred{m.Stop(), box}
}

// measure is how wide str is in px, on one line.
func (s *Shell) measure(gtx layout.Context, str string, size unit.Sp, weight font.Weight) int {
	f := s.th.Font
	f.Weight = weight
	s.shaper.LayoutString(text.Parameters{Font: f, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: 1 << 20, Locale: gtx.Locale}, str)
	w := 0
	for g, ok := s.shaper.NextGlyph(); ok; g, ok = s.shaper.NextGlyph() {
		w = max(w, (g.X + g.Advance).Ceil())
	}
	return w
}

// wrappedText records str broken between words into lines of at most width px, lineHeight px each, from
// the left. It is labelled with str.
func (s *Shell) wrappedText(gtx layout.Context, str string, size unit.Sp, lineHeight, width int, col color.NRGBA) centred {
	s.shaper.LayoutString(text.Parameters{Font: s.th.Font, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(width, 1), Locale: gtx.Locale}, str)
	m := op.Record(gtx.Ops)
	var line []text.Glyph
	n, w := 0, 0
	flush := func() {
		if len(line) == 0 {
			return
		}
		a, d := line[0].Ascent.Ceil(), line[0].Descent.Ceil()
		fillGlyphs(gtx.Ops, s.shaper, line, f32.Pt(float32(line[0].X)/64, float32(n*lineHeight+(lineHeight-a-d)/2+a)), col)
		line = line[:0]
		n++
	}
	for g, ok := s.shaper.NextGlyph(); ok; g, ok = s.shaper.NextGlyph() {
		line = append(line, g)
		if g.Bounds.Max.X > g.Bounds.Min.X {
			w = max(w, (g.X + g.Advance).Ceil())
		}
		if g.Flags&text.FlagLineBreak != 0 {
			flush()
		}
	}
	flush()
	box := image.Pt(min(w, width), n*lineHeight)
	area := clip.Rect{Max: box}.Push(gtx.Ops)
	semantic.LabelOp(str).Add(gtx.Ops)
	area.Pop()
	return centred{m.Stop(), box}
}
