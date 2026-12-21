package shell

import (
	"context"
	"image"
	"image/color"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/theme"
)

// Symbol search is tradingview.com's dialog (measurements file, section 3): a field with a magnifier and
// the results under it, in a kit.Dialog whose title is for screen readers only, as TradingView's is.
// TradingView's category tabs filter by asset class, which TradeCraft's search can't, so they aren't there;
// nor are the symbols' logos or the spread calculator. In the dialog's foot is TradeCraft's own line about
// where its data comes from.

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
const searchHint = "Crypto: Binance (falls back to Coinbase and Kraken). US stocks and ETFs: Nasdaq. Forex: Deriv, then Yahoo (your OANDA token goes first). " +
	"Indices (SPX, NIFTY, DAX), futures and non-US stocks: Yahoo, whose own symbols work too (YAHOO:^STOXX50E, YAHOO:GC=F)."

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
	// The field's row: padding 16 20 4 around a field of 40 with no line and no ring.
	searchPad         = 20
	searchFieldTop    = 16
	searchFieldBottom = 4
	searchFieldH      = 40
	searchIconBox     = 28 // the magnifier's box, at the field's left edge
	searchTextLeft    = 32 // from the field's left edge to the text
	// Clear, at the field's right end while it has text: 28 high, 7 at each side of its word, corners of 8.
	searchClearH      = 28
	searchClearPad    = 7
	searchClearRadius = 8
	searchClearGap    = 8 // between the text and Clear
	// The list starts searchListGap under the field's row (TradingView's 8 under its tabs) and has 1 above
	// its first row.
	searchListGap = 8
	searchListTop = 1
	// A row: 58 high, its text searchRowPad from its sides, the ticker's line of 24 on top of the name's of
	// 18. Its fill is searchRowInset inside it.
	searchRowH      = 58
	searchRowPad    = 20
	searchRowTop    = 8
	searchRowInset  = 12
	searchTickerBox = 24
	searchRightGap  = 24 // left of the exchange
	// The type's pill after the name: 12 high, 3 below the name line's top, 6 after the name, its word 6
	// inside it, corners of 3.
	searchBadgeH   = 12
	searchBadgeTop = 3
	searchBadgeGap = 6
	searchBadgePad = 6
	searchBadgeR   = 3
	// While the dialog adds symbols to a watchlist (section 3.5), a row ends with a box of searchAddBox
	// with a plus of searchAddIcon in it, searchAddGap after the exchange.
	searchAddBox  = 28
	searchAddIcon = 18
	searchAddGap  = 8
)

// searchColours are the dialog's colours the theme has no token for, as measured. The card, the text, the
// matched part of a ticker and the foot are the theme's.
type searchColours struct {
	icon, placeholder color.NRGBA
	clear             color.NRGBA
	name              color.NRGBA // a result's name and exchange
	badge, badgeText  color.NRGBA // the type's pill
	row               color.NRGBA // over the card, under a row that is hovered or highlighted
}

func searchColoursOf(name string) searchColours {
	if name == theme.Light.Name {
		return searchColours{
			icon: theme.Hex("#707070"), placeholder: theme.Hex("#b8b8b8"), clear: theme.Hex("#8c8c8c"),
			name: theme.Hex("#464646"), badge: theme.RGBA(99, 99, 99, 0.15), badgeText: theme.Hex("#000000"),
			row: theme.RGBA(0, 0, 0, 0.05),
		}
	}
	return searchColours{
		icon: theme.Hex("#8c8c8c"), placeholder: theme.Hex("#555555"), clear: theme.Hex("#707070"),
		name: theme.Hex("#b8b8b8"), badge: theme.RGBA(184, 184, 184, 0.2), badgeText: theme.Hex("#b8b8b8"),
		row: theme.RGBA(255, 255, 255, 0.05),
	}
}

// search is the dialog's state, kept while the window is open.
type search struct {
	slot   *slot // the chart it was opened for, which it keeps until it closes (onSlot)
	dialog kit.Dialog
	field  kit.TextField
	list   kit.List
	clear  kit.Area

	pick func(symbol string) // nil: setSymbol
	// compare is whether the dialog is Compare's (comparedialog.go): its own size, no foot, a row that shows
	// three pills under the pointer and a list of recent symbols and defaults while the field is empty. pills
	// are the three buttons of the row under the pointer, in the order of chart.CompareScale.
	compare bool
	pills   [3]kit.Area
	// startFor is what the empty field's list was made from (startKey).
	startFor string
	// keep is whether the dialog stays open after a pick, for the next one, as the watchlist's Add symbol
	// does. has, when set, is whether a symbol is there already, where the picks go: its row says so.
	keep bool
	has  func(symbol string) bool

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
//
// The dialog's title is hidden, as on tradingview.com, also in its watchlist's "Add symbol" dialog (section
// 3.5). A caller that wants it shown sets dialog.HideTitle to false: the kit's head, with the title and a
// close button, is then above the field.
func (s *Shell) initSearch() {
	q := &s.search
	q.runs.Timeout, q.runs.Wake = searchTimeout, s.cfg.Wake
	q.dialog = kit.Dialog{
		HideTitle: true, Fitted: true, Margin: searchMargin, Fit: s.searchSize,
		Body: s.layoutSearch, Left: s.layoutSearchHint,
		// However it closes (a pick, Esc, a click outside), the search in flight stops: it would wake the
		// window for nothing.
		OnClose: q.stop,
	}
	q.field.Size, q.field.Bare, q.field.Caps, q.field.Placeholder = kit.Search, true, true, searchPlaceholder
	q.list.Selected, q.list.RowHeight, q.list.Inset, q.list.Pad = -1, searchRowH, searchRowInset, searchRowPad
	s.header.onSymbol = func() { s.openSearch("Symbol search", ticker(s.shown.Symbol), nil, nil) }
	s.onLetter(s.typedLetter)
}

// openSearch opens the dialog. pick is what choosing a symbol does (nil: setSymbol). PR 5 passes its own
// to add a symbol to a watchlist. from is the button that opens it, which gets the focus back when the
// dialog closes if it had it, or nil.
//
// The field has initial in it, selected so that typing replaces it, and the results for it are asked for
// at once, as on tradingview.com, whose symbol button opens the dialog with the symbol on the chart.
func (s *Shell) openSearch(title, initial string, pick func(symbol string), from kit.Anchor) {
	q := &s.search
	q.pick, q.keep, q.has, q.slot = pick, false, nil, s.slot
	q.compare, q.startFor = false, ""
	q.field.Placeholder = searchPlaceholder
	q.dialog.Left, q.dialog.Flush = s.layoutSearchHint, false
	q.results, q.resultsFor, q.list.Selected = nil, "", -1
	q.runs.Stop()
	q.field.SetText(initial)
	q.due, q.now = time.Time{}, strings.TrimSpace(initial) != ""
	q.focus, q.selectAll = true, true
	q.dialog.Title = title
	q.dialog.Open(&s.host, from)
}

// typedLetter is a letter typed on the window without a field or a popup to take it. The first opens symbol
// search with it in the field, the caret after it, and searches at once. Those that the window reads in the
// same frame, before the field has the keyboard, come here too and go in after it.
func (s *Shell) typedLetter(letter string) {
	q := &s.search
	if !q.dialog.IsOpen(&s.host) {
		s.openSearch("Symbol search", "", nil, nil)
	}
	q.field.Insert(letter)
	q.selectAll, q.now = false, true
}

// closeSearch closes the dialog. Its OnClose stops the search.
func (s *Shell) closeSearch() { s.search.dialog.Close(&s.host) }

// stop stops the search in flight and the one that waits for its pause.
func (q *search) stop() {
	q.runs.Stop()
	q.due, q.now = time.Time{}, false
}

// pickSearch closes the dialog and does what choosing sym does. A dialog that stays open for the next pick
// gives its field the keyboard again, with its text selected: what is typed next replaces it.
func (s *Shell) pickSearch(sym string) {
	q := &s.search
	pick := q.pick
	if q.keep {
		q.focus, q.selectAll = true, true
	} else {
		s.closeSearch()
	}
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
		switch {
		case !q.selectAll:
			q.field.SetText(text)
		case q.keep:
			// After a pick with Enter the field has the keyboard already, and Focus selects nothing then.
			q.field.SelectAll()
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
	switch {
	case text == "" && q.compare:
		q.runs.Stop()
		q.due = time.Time{}
		s.compareStart() // the recent compares and the defaults, as long as the field is empty
	case text == "":
		q.runs.Stop()
		q.due, q.results, q.resultsFor, q.list.Selected = time.Time{}, nil, "", -1
	case q.startFor != "":
		q.startFor, q.results, q.resultsFor = "", nil, "" // what was typed over the empty field's list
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

// searchSize is the card's size in a window of window px: tradingview.com's two sizes, and Compare's 840 × 565
// (as wide as the small card in a narrow window).
func (s *Shell) searchSize(gtx layout.Context, window image.Point) image.Point {
	if s.search.compare {
		if window.X <= gtx.Dp(searchNarrow) {
			return image.Pt(gtx.Dp(searchSmallW), gtx.Dp(compareHeight))
		}
		return image.Pt(gtx.Dp(searchWidth), gtx.Dp(compareHeight))
	}
	if window.X <= gtx.Dp(searchNarrow) {
		return image.Pt(gtx.Dp(searchSmallW), gtx.Dp(searchSmallH))
	}
	return image.Pt(gtx.Dp(searchWidth), gtx.Dp(searchHeight))
}

// layoutSearch is the dialog's body: the field's row and the results under it. It has all of the card's
// width and the height above the foot.
func (s *Shell) layoutSearch(gtx layout.Context) layout.Dimensions {
	if d, ok := s.onSlotLayout(s.search.slot, gtx, s.layoutSearch); ok {
		return d
	}
	q, th := &s.search, s.th
	s.searchEvents(gtx)
	size := gtx.Constraints.Max
	if !q.dialog.IsOpen(&s.host) {
		return layout.Dimensions{Size: size}
	}
	dp := gtx.Dp
	cols := searchColoursOf(th.Name)
	field := image.Rect(dp(searchPad), dp(searchFieldTop), size.X-dp(searchPad), dp(searchFieldTop)+dp(searchFieldH))
	s.layoutSearchField(gtx, field, cols)

	top := field.Max.Y + dp(searchFieldBottom) + dp(searchListGap) + dp(searchListTop)
	if q.compare && q.startFor != "" {
		top += s.layoutCompareHeading(gtx, top)
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, max(0, size.Y-top))}
	lth := *th
	lth.Hover = theme.ForLinearBlend(cols.row, th.Panel) // TradingView's rows have a fill of their own
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	q.list.Layout(lgtx, &lth, q.rows(), func(gtx layout.Context, i int, st kit.RowState) layout.Dimensions {
		return s.layoutSearchRow(gtx, i, cols, st)
	})
	t.Pop()
	return layout.Dimensions{Size: size}
}

// layoutSearchHint is the dialog's foot: TradeCraft's line about its data, in Small and Muted.
func (s *Shell) layoutSearchHint(gtx layout.Context) layout.Dimensions {
	return s.th.Wrapped(gtx, searchHint, kit.Small, s.th.Muted)
}

// layoutSearchField draws the field's row in r: the magnifier, the text field and Clear.
func (s *Shell) layoutSearchField(gtx layout.Context, r image.Rectangle, cols searchColours) {
	q, th := &s.search, s.th
	dp := gtx.Dp
	box := dp(searchIconBox)
	t := op.Offset(image.Pt(r.Min.X, r.Min.Y+(r.Dy()-box)/2)).Push(gtx.Ops)
	icons.Search.Draw(gtx, searchIconBox, cols.icon)
	t.Pop()

	right := r.Max.X
	if q.field.Text() != "" {
		word := th.Measure(gtx, "Clear", kit.Roomy)
		top := r.Min.Y + (r.Dy()-dp(searchClearH))/2
		cr := image.Rect(r.Max.X-word.X-2*dp(searchClearPad), top, r.Max.X, top+dp(searchClearH))
		t := op.Offset(cr.Min).Push(gtx.Ops)
		if q.clear.Hovered() {
			kit.Fill(gtx, image.Rectangle{Max: cr.Size()}, dp(searchClearRadius), th.Hover)
		}
		w := op.Offset(image.Pt(dp(searchClearPad), (cr.Dy()-word.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, "Clear", kit.Roomy, cols.clear)
		w.Pop()
		q.clear.Label = "Clear"
		q.clear.Layout(gtx, th, cr.Size(), searchClearRadius)
		t.Pop()
		right = cr.Min.X - dp(searchClearGap)
	}

	fth := *th
	fth.Muted = cols.placeholder
	left := r.Min.X + dp(searchTextLeft)
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, right-left), r.Dy())}
	t = op.Offset(image.Pt(left, r.Min.Y)).Push(gtx.Ops)
	q.field.Layout(fgtx, &fth, &s.focus)
	t.Pop()
}

// layoutSearchRow draws row i of the list: a result, or the row that opens the typed text. The list gives
// it the row less searchRowPad at each side.
func (s *Shell) layoutSearchRow(gtx layout.Context, i int, cols searchColours, st kit.RowState) layout.Dimensions {
	q, th := &s.search, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	gtx.Constraints.Min = image.Point{}
	at := func(x, y int, draw func(gtx layout.Context) layout.Dimensions, width int) layout.Dimensions {
		lgtx := gtx
		lgtx.Constraints.Max.X = max(0, width)
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		return draw(lgtx)
	}
	// Each line is in the middle of its measured box: the ticker's 24, the name's 18.
	tickerY := dp(searchRowTop) + (dp(searchTickerBox)-th.Measure(gtx, "", kit.Large).Y)/2
	nameLine := th.Measure(gtx, "", kit.Body).Y
	if i >= len(q.results) {
		hint := th.Measure(gtx, "press Enter", kit.Body)
		at(size.X-hint.X, (size.Y-nameLine)/2, func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, "press Enter", kit.Body, cols.name)
		}, hint.X)
		raw := q.raw()
		lineY := (size.Y - th.Measure(gtx, "", kit.Large).Y) / 2
		at(0, lineY, func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, "Open "+raw, kit.Large, th.Text)
		}, size.X-hint.X-dp(searchRightGap))
		return layout.Dimensions{Size: size}
	}
	r := q.results[i]
	query := q.resultsFor
	if k := strings.LastIndexByte(query, ':'); k >= 0 { // "BINANCE:ETH" matches the ticker ETHUSDT
		query = query[k+1:]
	}

	// While the dialog adds symbols, a row ends with a plus in a box, as on tradingview.com, or with a tick
	// when the symbol is there already. Compare's rows have a tick for the ones there, and three pills for
	// the others under the pointer (comparedialog.go).
	room := size.X
	full := size
	taken := q.compare && q.has != nil && q.has(r.ID)
	if taken {
		size.X -= dp(searchAddBox) + dp(searchAddGap) // the tick's place, after the exchange
		room = size.X
	}
	if q.has != nil && !q.compare {
		box := dp(searchAddBox)
		icon, col := icons.Plus, th.Strong
		if q.has(r.ID) {
			icon, col = icons.Check, th.Muted
		}
		in := (box - dp(searchAddIcon)) / 2
		t := op.Offset(image.Pt(size.X-box+in, (size.Y-box)/2+in)).Push(gtx.Ops)
		icon.Draw(gtx, searchAddIcon, col)
		t.Pop()
		size.X -= box + dp(searchAddGap)
		room = size.X
	}
	// The exchange, in the middle of the row's height at its right.
	if r.Exchange != "" {
		ex := min(th.Measure(gtx, r.Exchange, kit.Body).X, size.X/3)
		at(size.X-ex, (size.Y-nameLine)/2, func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, r.Exchange, kit.Body, cols.name)
		}, ex)
		room -= ex + dp(searchRightGap)
	}

	// The ticker: all of it in the accent colour when the text is in it, as TradingView's server marks it.
	tk := ticker(r.ID)
	col := th.Text
	if query != "" && strings.Contains(strings.ToUpper(tk), strings.ToUpper(query)) {
		col = th.Accent
	}
	if taken { // the chart's own symbol and those compared already are greyed
		col = th.Muted
	}
	at(0, tickerY, func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, tk, kit.Large, col) }, room)

	// The name, with the part that is the text in the accent colour, and the type's pill after it.
	nameY := dp(searchRowTop) + dp(searchTickerBox)
	badge := strings.ToUpper(r.Type)
	bw := 0
	if badge != "" {
		bw = th.Measure(gtx, badge, kit.Badge).X + 2*dp(searchBadgePad)
	}
	nameRoom := room
	if bw > 0 {
		nameRoom -= bw + dp(searchBadgeGap)
	}
	from, to := matchIn(r.Name, query)
	name := at(0, nameY, func(gtx layout.Context) layout.Dimensions {
		return th.Marked(gtx, r.Name, kit.Body, cols.name, from, to, th.Accent)
	}, nameRoom)
	if bw > 0 && nameRoom >= 0 {
		bh := dp(searchBadgeH)
		bx, by := name.Size.X, nameY+dp(searchBadgeTop)
		if name.Size.X > 0 {
			bx += dp(searchBadgeGap)
		}
		kit.Fill(gtx, image.Rect(bx, by, bx+bw, by+bh), dp(searchBadgeR), theme.ForLinearBlend(cols.badge, th.Panel))
		line := th.Measure(gtx, "", kit.Badge).Y
		at(bx+dp(searchBadgePad), by+(bh-line)/2, func(gtx layout.Context) layout.Dimensions {
			return th.Label(gtx, badge, kit.Badge, cols.badgeText)
		}, bw)
	}
	if q.compare {
		s.layoutComparePills(gtx, r.ID, full, st.Hovered, taken)
	}
	return layout.Dimensions{Size: full}
}

// matchIn is where q first is in s, ignoring case, in runes from to before to; 0 and 0 when it isn't.
func matchIn(s, q string) (from, to int) {
	q = strings.TrimSpace(q)
	if q == "" {
		return 0, 0
	}
	i := strings.Index(strings.ToUpper(s), strings.ToUpper(q))
	if i < 0 || len(strings.ToUpper(s)) != len(s) { // a capital of another length: no place to show
		return 0, 0
	}
	from = utf8.RuneCountInString(s[:i])
	return from, from + utf8.RuneCountInString(q)
}
