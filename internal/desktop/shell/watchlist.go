package shell

import (
	"cmp"
	"context"
	"image/color"
	"math"
	"slices"
	"sync"
	"time"
	"tradecraft/internal/market"

	"gioui.org/layout"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/state"
)

// The watchlist is the side panel's content, as tradingview.com has it (measurements file, section 6.4):
// a head with the list's name, which opens the list menu, and a button that adds a symbol; the titles
// Symbol, Last, Chg and Chg%, which sort; and a row for each symbol with its last price and the day's
// change. A click on a row shows its symbol on the chart, whose row has a line around it.
//
// TradingView shows one list and switches between lists in a dialog. TradeCraft's list menu has the lists
// themselves, and All lists, which shows every list under a heading of its own: today's browser version
// has that view and the state has its key.
//
// The lists are the state's (package watch). What is shown is rebuilt when the state changes, and the
// numbers' texts when a quote does, never in a frame that only draws: a frame's work goes by the rows in
// view. The sorting is the panel's and isn't saved, as on tradingview.com.

// The panel's lengths in dp, measured on tradingview.com (section 6.4). TradingView's px are the shell's dp.
const (
	// The head is wlHeadHeight high. The name's button starts wlNameLeft from the panel's left and
	// wlNameTop under its top and is wlNameHeight high: the name wlNamePad inside it, the chevron's box of
	// wlNameArrow after the name, and wlNameEnd after that. Its fill has corners of wlNameRadius.
	wlHeadHeight = 48
	wlNameLeft   = 8
	wlNameTop    = 7
	wlNameHeight = 34
	wlNamePad    = 8
	wlNameArrow  = 24
	wlNameEnd    = 1
	wlNameRadius = 6
	// The chevron is 8 × 4, 8 after the name: icons.ChevronDown at wlChevron, whose lines start 4 from its
	// left and 6 from its top. Under the pointer it is wlChevronDrop lower.
	wlChevron     = 16
	wlChevronLeft = 4
	wlChevronTop  = 6
	wlChevronGap  = 8
	wlChevronDrop = 2
	// The + button's fill ends wlAddRight before the panel's right edge, where TradingView's last head
	// button's does.
	wlAddRight = 10
	// The list menu is wlMenuWidth wide at least, wlMenuGap under the name's button.
	wlMenuWidth = 210
	wlMenuGap   = 2

	// The titles' row is wlTitlesHeight high with a line under it. Symbol starts wlSymbolLeft from the
	// panel's left, as the rows' symbols do. A number's title ends wlTitleShift left of where its column's
	// numbers end.
	wlTitlesHeight = 28
	wlSymbolLeft   = 16
	wlTitleShift   = 8
	// The sorted title's arrow is in a box of wlSortBox that overlaps the title by wlSortOverlap: before
	// the title of a column of numbers, after Symbol.
	wlSortBox     = 18
	wlSortOverlap = 3
	// The button that goes back to the list's own order is wlResetWidth × wlResetHeight at the row's
	// right end, wlResetTop under its top. Its fill under the pointer is wlResetInset inside it, with
	// corners of wlResetRadius.
	wlResetWidth  = 18
	wlResetHeight = 24
	wlResetTop    = 2
	wlResetInset  = 2
	wlResetRadius = 6

	// A row is wlRowHeight high: a line and 29 for its cells. A number ends wlCellPad before its column's
	// right edge (the kit's table has the same 8), and a column of numbers is as wide as its widest number
	// and that.
	wlRowHeight = 30
	wlCellPad   = 8
	// wlSymbolRoom is TradeCraft's own: the least the symbols' column keeps. It keeps more when a ticker
	// on screen, with its data letter, needs more (symbolRoom). tradingview.com keeps every column and cuts
	// the ticker; at its default 300 px BTCUSDT fits whole beside a five-digit price, as it does here with
	// the Quote style's narrow digits and wlNameGap. When the numbers leave the column less, as prices with
	// eight decimals do in a narrow panel, or a long ticker such as a spread's needs more, the Chg column is
	// left out, as the last resort.
	wlSymbolRoom = 72
	// wlSymbolSlack is how much more than that the symbols must have before Chg comes back, so that a
	// price that ticks between two lengths, a digit's 8.4 apart, doesn't make the column come and go.
	wlSymbolSlack = 9
	// wlNameGap is how far before its row's price a ticker is cut: tradingview.com's symbol cell has a pad
	// of 8 (measured), which with Inter's wider figures leaves BTCUSDT 2 px short beside "−1,485.66".
	wlNameGap = 4
	// The button that takes a symbol out of the list is wlRemove square with corners of wlRemoveRadius,
	// wlRemoveRight from the row's right edge, its icon wlRemoveIcon.
	wlRemove       = 22
	wlRemoveRight  = 6
	wlRemoveRadius = 4
	wlRemoveIcon   = 18
)

// The texts of the panel that aren't a control's name.
const (
	wlAllLists     = "All lists"
	wlEmptyList    = "Empty list. Add a symbol with +."
	wlEmptySection = "Empty. Drag a symbol here."
	wlKeepOne      = "Keep at least one list."
	wlNoQuote      = "—"
)

// resolveTimeout bounds finding the id of a typed symbol.
const resolveTimeout = 30 * time.Second

// The columns.
const (
	wlSymbol = iota
	wlLast
	wlChg
	wlPct
	wlCols
)

// wlAllCols is every column, and wlWithoutChg those of a panel that has no room for Chg.
var (
	wlAllCols    = []int{wlSymbol, wlLast, wlChg, wlPct}
	wlWithoutChg = []int{wlSymbol, wlLast, wlPct}
)

// wlTitles are the columns' titles, as tradingview.com's.
var wlTitles = [wlCols]string{"Symbol", "Last", "Chg", "Chg%"}

// watchColours are the panel's colours the theme has no token for, as measured.
type watchColours struct {
	up, down    color.NRGBA // a change above and below zero
	mark        color.NRGBA // the line around the row of the chart's symbol
	removeIcon  color.NRGBA // the remove button's icon while the pointer isn't on the button
	sortedHover color.NRGBA // the sorted title under the pointer
}

func watchColoursOf(th *kit.Theme) watchColours {
	c := watchColours{
		up: theme.Hex("#22ab94"), down: th.Down, mark: theme.Hex("#8c8c8c"),
		removeIcon: theme.Hex("#808080"), sortedHover: theme.Hex("#1e53e5"),
	}
	if th.Name == theme.Light.Name {
		c.mark = theme.Hex("#222222")
	}
	return c
}

// watchlist is the panel's state, kept while the window is open.
type watchlist struct {
	name  kit.Area   // the head's button with the list's name
	add   kit.Button // +
	menu  kit.Menu
	woven wovenMenu // the list menu's rows as they were built, with what each does
	// rowMenu is a row's right-click menu, which has only registered rows (MenuWatchlistRow).
	rowMenu struct {
		menu  kit.Menu
		woven wovenMenu
		ctx   menuCtx
	}

	titles [wlCols]kit.Area
	reset  kit.Area
	sortBy int // the column the rows are sorted by, or -1 for the list's own order
	desc   bool

	table  kit.Table
	remove kit.Area
	// removeOf is the row whose remove button was laid out last.
	removeOf struct{ list, sym string }

	// stale is whether what is shown has to be made again from the view.
	stale bool
	rows  []wlRow
	secs  []wlSec
	heads []*wlHead
	kit   []kit.Section // the table's sections, of secs
	// shownFor is the chart's symbol whose row the list was last scrolled to.
	shownFor string

	// The numbers' columns in px, measured for metric; unmeasured is whether they have to be measured
	// again. dash is how wide the text of a symbol without a quote is, and titleW the titles. shown is
	// the columns the table has, which are all of them unless the panel has no room for Chg.
	shown  []int
	widths [wlCols]int
	titleW [wlCols]int
	dash   int
	// names is how wide the widest ticker on screen is in px with its data letter, and nameW each ticker's
	// text, for metric: the symbols' column keeps room for names (fit).
	names      int
	nameW      map[string]int
	metric     unit.Metric
	unmeasured bool

	// quotes is what the goroutine handed over last, by symbol: the rows' prices (quotes.go). fed is the
	// rows whose price is the chart's feed's instead (Shell.price), by symbol. syms is the symbols of the
	// lists on screen, which the quotes are asked for. flashDue is when the next flash of a changed price is
	// due, zero for none; now is the frame's time.
	feed     quoteFeed
	quotes   map[string]*wlQuote
	fed      map[string]*wlQuote
	syms     []string
	all      []string        // the symbols of every list, whose quotes are kept while they are off screen
	seen     map[string]bool // of syms, while they are made
	seenAll  map[string]bool // of all
	flashDue time.Time
	now      time.Time
	// drag is a row being dragged (wldrag.go).
	drag wlDrag
	// letters is the rows' data-mode letters that were drawn, by symbol (watchletter.go).
	letters map[wlLetterKey]*wlLetter
	// dots is the rows' market dots that were drawn (watchletter.go), and dotted the symbols that have one
	// in this frame.
	dots   map[wlLetterKey]*wlDot
	dotted map[string]market.MarketStatus

	named    nameDialog
	confirm  confirmDialog
	resolves resolveQueue
	// noChg is whether the Chg column is left out for want of room.
	noChg bool
	// chosen is the selected rows (wlmenus.go): those ⌘ or ⇧ and a click picked, or the one a right click is
	// on while its menu is open (byMenu). anchor is the row ⇧ and a click selects from.
	chosen map[wlChosenKey]bool
	byMenu bool
	anchor wlChosenKey
	// flagIdx is each flagged symbol's colour, of the view's flags; flagShown is the colour of the flagged list
	// on screen, "" for the lists; lastFlag is the colour picked last (wlflags.go).
	flagIdx   map[string]string
	flagShown string
	lastFlag  string
	// collapsed is the sections whose rows are hidden, by list and entry, while the window is open (P).
	collapsed map[wlCollapseKey]bool
	imports   wlImports
	// details is the chart's symbol's details under the list (details.go).
	details detailsPane
}

// wlRow is a symbol's row.
type wlRow struct {
	list   int // of the view's Lists
	sym    string
	ticker string
	q      *wlQuote // nil: no quote
}

// wlSec is a list on screen: rows[from:from+n], under a heading in All lists.
type wlSec struct {
	list    int    // of the view's Lists, or -1 when the state has no list at all
	name    string // the list's, "" without one
	from, n int
	title   string // the list's name in capitals
	count   string
	flag    string // a flagged list's colour; list is -1
	// section is the "###NAME" entry that heads these rows, "" for a list's rows before its first section;
	// next is the list's entry after the last of them, "" at the list's end (wlsections.go). grouped is
	// whether the list has sections on screen.
	section, next string
	grouped       bool
}

// wlHead is the heading of a list in All lists.
type wlHead struct {
	area kit.Area
	sec  int
	draw layout.Widget
}

// wlAct is what an item of the list menu does.
type wlAct struct {
	kind wlActKind
	list string // for actList
}

type wlActKind uint8

const (
	actNone wlActKind = iota
	actCopy
	actRename
	actClear
	actDelete
	actNew
	actList
	actAll
	actFlagged // a flagged list; list is its colour
	actSection // Add section…, at the list's end
	actUpload  // Upload list… (wlimport.go)
	actExport  // Export list…
)

// wlMenuOrders is the list menu's own rows' orders, in TradingView's order (6.4): Make a copy…, Rename, Add
// section, Clear list, then Delete list, which TradingView has in its dialog; Create new list… and Upload
// list…, then Export list… (P: not seen without an account).
var wlMenuOrders = map[wlActKind]int{
	actCopy: 10, actRename: 20, actSection: 25, actClear: 30, actDelete: 40, actNew: 50, actUpload: 60, actExport: 70,
}

// initWatchlist sets the panel up.
func (s *Shell) initWatchlist() {
	wl := &s.watchlist
	wl.sortBy, wl.stale = -1, true
	wl.fed, wl.seen, wl.seenAll = map[string]*wlQuote{}, map[string]bool{}, map[string]bool{}
	wl.chosen = map[wlChosenKey]bool{} // quotes is nil until the first ones come
	// New bars on the chart may bring its symbol a new price.
	s.onBars(func() { s.watchlist.stale = true })
	wl.feed.init(s.cfg)
	wl.feed.live = true // the title's feed polls: Data.Quotes stays for it
	wl.add = kit.Button{Kind: kit.Bar, Icon: icons.Plus, Tip: kit.Tip{Name: "Add symbol", Side: kit.Above}}
	wl.reset.Tip = kit.Tip{Name: "Return to custom watchlist order", Side: kit.Above}
	wl.shown = wlAllCols
	wl.table = kit.Table{
		Cols:   make([]kit.Col, wlCols),
		SortBy: -1,
		List:   kit.List{RowHeight: wlRowHeight, HeadHeight: wlSectionHeight, Selected: -1, Marked: s.watchMarked, Chosen: s.watchChosenRow},
	}
	wl.menu.MinWidth, wl.menu.Gap = wlMenuWidth, wlMenuGap
	wl.resolves.init(s.cfg.Wake)
	wl.named.init(s)
	wl.confirm.init(s)
}

// watchMarked is whether the table's row at flat, counted with the headings, is of the chart's symbol.
func (s *Shell) watchMarked(flat int) bool {
	wl := &s.watchlist
	sec, i := wl.table.SectionOf(flat)
	if sec < 0 || sec >= len(wl.secs) || i < 0 || i >= wl.secs[sec].n {
		return false
	}
	return wl.rows[wl.secs[sec].from+i].sym == s.shown.Symbol
}

// rebuildWatchlist makes the rows again from the view, the quotes and the sorting.
func (s *Shell) rebuildWatchlist() {
	wl, v := &s.watchlist, &s.shown
	wl.stale, wl.unmeasured = false, true
	wl.rows, wl.secs, wl.kit, wl.syms = wl.rows[:0], wl.secs[:0], wl.kit[:0], wl.syms[:0]
	clear(wl.seen)
	clear(wl.seenAll)
	wl.all = wl.all[:0]
	for _, l := range v.Lists {
		for _, sym := range l.Symbols {
			if !wl.seenAll[sym] && !watch.IsSection(sym) {
				wl.seenAll[sym] = true
				wl.all = append(wl.all, sym)
			}
		}
	}
	wl.flagIdx = wlFlagIndex(v.Flags)
	if wl.flagShown != "" && len(v.Flags[wl.flagShown]) == 0 {
		// Its last flag went: a flagged list is in the menu only while it has one, and the lists come back (P).
		wl.flagShown = ""
		clear(wl.chosen)
	}
	if wl.flagShown != "" {
		// A flagged list: its symbols from every list, under no heading.
		syms := s.flaggedSymbols()
		sec := wlSec{list: -1, from: 0, n: len(syms), flag: wl.flagShown}
		for _, sym := range syms {
			wl.rows = append(wl.rows, wlRow{list: -1, sym: sym, ticker: ticker(sym), q: s.rowQuote(sym)})
			if !wl.seen[sym] {
				wl.seen[sym] = true
				wl.syms = append(wl.syms, sym)
			}
		}
		if wl.sortBy >= 0 {
			slices.SortStableFunc(wl.rows, wl.compare)
		}
		wl.secs = append(wl.secs, sec)
	}
	for i, l := range v.Lists {
		if wl.flagShown != "" || !v.ShowAll && l.Name != v.ActiveList {
			continue
		}
		s.addListSecs(i, l)
	}
	if len(wl.secs) == 0 { // a state without a list: the active one is made by the first symbol
		wl.secs = append(wl.secs, wlSec{list: -1})
	}
	s.forgetWatchLetters()
	for k, sec := range wl.secs {
		if k == len(wl.heads) {
			h := &wlHead{sec: k}
			h.draw = func(gtx layout.Context) layout.Dimensions { return s.layoutWatchHead(gtx, h) }
			wl.heads = append(wl.heads, h)
		}
		var ks kit.Section
		switch {
		case sec.section != "": // a section's heading, and its rows unless it is collapsed (wlsections.go)
			ks = kit.Section{Rows: sec.n, Head: wl.heads[k].draw}
			if wl.collapsed[wlCollapseKey{sec.name, sec.section}] {
				ks.Rows = 0
			}
		case sec.grouped && sec.n == 0: // the rows before a list's first section: none, and no line saying so
			ks = kit.Section{}
		default:
			ks = kit.Section{Rows: max(sec.n, 1), Plain: sec.n == 0}
		}
		if sec.section == "" && v.ShowAll && sec.list >= 0 {
			ks.Head = wl.heads[k].draw
		}
		wl.kit = append(wl.kit, ks)
	}
	// The chart's symbol is in view when the panel first shows it, as on tradingview.com.
	if wl.shownFor != v.Symbol {
		wl.shownFor = v.Symbol
		flat := 0
		for k, sec := range wl.secs {
			if wl.kit[k].Head != nil {
				flat++
			}
			if i := slices.IndexFunc(wl.rows[sec.from:sec.from+sec.n], func(r wlRow) bool { return r.sym == v.Symbol }); i >= 0 && i < wl.kit[k].Rows {
				wl.table.ScrollTo(flat + i)
				break
			}
			flat += wl.kit[k].Rows
		}
	}
}

// compare orders two rows by the sorted column: the symbols by their tickers, the numbers by their size.
// A row without a quote comes after those with one, whichever way the rows are sorted.
func (wl *watchlist) compare(a, b wlRow) int {
	c := 0
	switch {
	case wl.sortBy == wlSymbol:
		c = cmp.Compare(a.ticker, b.ticker)
	case a.q == nil || b.q == nil:
		switch {
		case a.q != nil:
			return -1
		case b.q != nil:
			return 1
		}
		return 0
	case wl.sortBy == wlLast:
		c = cmp.Compare(a.q.price, b.q.price)
	default:
		x, y := a.q.pct, b.q.pct
		if wl.sortBy == wlChg {
			x, y = a.q.change, b.q.change
		}
		// A change that isn't known (a Binance pair whose daily bars failed) goes last, as a row without a
		// quote does, in either order: cmp.Compare would put NaN below every number.
		switch nx, ny := math.IsNaN(x), math.IsNaN(y); {
		case nx && ny:
			return 0
		case nx:
			return 1
		case ny:
			return -1
		}
		c = cmp.Compare(x, y)
	}
	if wl.desc {
		return -c
	}
	return c
}

// measure sets the numbers' columns: each as wide as its widest text with the padding, and as its title
// with the title's room at least. It measures a quote's texts once.
func (wl *watchlist) measure(gtx layout.Context, th *kit.Theme) {
	if wl.metric != gtx.Metric {
		wl.metric, wl.unmeasured = gtx.Metric, true
		wl.dash = th.MeasureFigures(gtx, wlNoQuote, kit.Quote)
		clear(wl.nameW)
		for c, title := range wlTitles {
			wl.titleW[c] = th.Measure(gtx, title, kit.Roomy).X
		}
	}
	if !wl.unmeasured {
		return
	}
	wl.unmeasured = false
	widest := [wlCols]int{}
	if wl.nameW == nil {
		wl.nameW = map[string]int{}
	}
	for i := range wl.rows {
		q := wl.rows[i].q
		if q == nil {
			for c := wlLast; c < wlCols; c++ {
				widest[c] = max(widest[c], wl.dash)
			}
			continue
		}
		if q.measured != wl.metric { // the goroutine measures for the metric it was given (quoteFeed.setMetric)
			q.measure(th, wl.metric)
		}
		for c := wlLast; c < wlCols; c++ {
			widest[c] = max(widest[c], q.width[c])
		}
	}
	pad := gtx.Dp(wlCellPad)
	for c := wlLast; c < wlCols; c++ {
		wl.widths[c] = max(widest[c]+pad, wl.titleW[c]+pad+gtx.Dp(wlTitleShift))
	}
	// What each row's ticker needs of the symbols' column: its width less the room its own price leaves in
	// Last (nameSlack).
	wl.names = 0
	for i := range wl.rows {
		wl.names = max(wl.names, wl.nameWidth(gtx, th, &wl.rows[i])-wl.nameSlack(gtx, &wl.rows[i]))
	}
}

// nameSlack is how much narrower row's price is than the Last column's widest, in px: room its ticker may
// run into, as the price is drawn at the column's right.
func (wl *watchlist) nameSlack(gtx layout.Context, row *wlRow) int {
	w := wl.dash
	if row.q != nil {
		w = row.q.width[wlLast]
	}
	return max(0, wl.widths[wlLast]-gtx.Dp(wlCellPad)-w)
}

// nameWidth is how wide row's ticker is in px, with its data letter when it has one (watchletter.go).
func (wl *watchlist) nameWidth(gtx layout.Context, th *kit.Theme, row *wlRow) int {
	w, ok := wl.nameW[row.ticker]
	if !ok {
		w = th.Measure(gtx, row.ticker, kit.Roomy).X
		wl.nameW[row.ticker] = w
	}
	if row.q != nil {
		if letter, show := pages.FreshMark(row.q.fresh); show {
			w += gtx.Dp(wlLetterGap) + th.Measure(gtx, letter, wlLetterStyle).X
		}
	}
	if wl.dotted[row.sym] != "" {
		w += gtx.Dp(wlDotGap) + gtx.Dp(wlDotSize)
	}
	return w
}

// symbolRoom is how wide the symbols' column must be in px: wlSymbolRoom, or more for the ticker on screen
// that needs the most, which starts wlSymbolLeft into the column and is clipped wlNameGap before its row's
// price.
func (wl *watchlist) symbolRoom(gtx layout.Context) int {
	return max(gtx.Dp(wlSymbolRoom), wl.names+gtx.Dp(wlSymbolLeft)+gtx.Dp(wlNameGap))
}

// fit gives the table its columns in a panel of width px: all of them, or without Chg when the symbols
// would have less than symbolRoom beside the numbers. Chg comes back when they would have wlSymbolSlack
// more than that.
func (wl *watchlist) fit(gtx layout.Context, width int) {
	room := width - wl.widths[wlLast] - wl.widths[wlChg] - wl.widths[wlPct]
	need := wl.symbolRoom(gtx)
	switch {
	case room < need:
		wl.noChg = true
	case room >= need+gtx.Dp(wlSymbolSlack):
		wl.noChg = false
	}
	wl.shown = wlAllCols
	if wl.noChg {
		wl.shown = wlWithoutChg
	}
	wl.table.Cols = wl.table.Cols[:len(wl.shown)]
	for k, c := range wl.shown {
		col := kit.Col{Right: c != wlSymbol}
		if c != wlSymbol {
			col.Width = unit.Dp(float32(wl.widths[c]) / max(gtx.Metric.PxPerDp, 1e-6))
		}
		wl.table.Cols[k] = col
	}
}

// watchlistEvents does what the clicks on the panel and its menu ask for, and takes a typed symbol's id
// when it has been found. It runs before the regions are drawn, so that the frame shows what changed, and
// before the rows are made again: a click is on a row of the last frame.
func (s *Shell) watchlistEvents(gtx layout.Context) {
	wl := &s.watchlist
	s.dragEvents(gtx)
	for {
		id, err, ok := wl.resolves.take()
		if !ok {
			break
		}
		switch {
		case err != nil:
			s.host.Toast(err.Error(), kit.Failure)
		case id != "":
			s.addSymbol(id)
		}
	}
	if i, ok := wl.menu.Picked(gtx); ok {
		wl.woven.pick(i)
	}
	if i, ok := wl.rowMenu.menu.Picked(gtx); ok {
		wl.rowMenu.woven.pick(i)
	}
	if i, j, ok := wl.rowMenu.menu.SubPicked(gtx); ok {
		wl.rowMenu.woven.pickSub(i, j)
	}
	if i, j, ok := wl.rowMenu.menu.DiscPicked(gtx); ok { // a flag's colour
		wl.rowMenu.woven.pickSub(i, j)
	}
	if wl.byMenu && !wl.rowMenu.menu.IsOpen(&s.host) { // the right-clicked row is selected while its menu is open
		wl.byMenu = false
		clear(wl.chosen)
	}
	if wl.name.Clicked(gtx) {
		s.toggleWatchMenu()
	}
	if wl.add.Clicked(gtx) {
		s.openAddSymbol()
	}
	for c := range wl.titles {
		for wl.titles[c].Clicked(gtx) {
			if wl.sortBy == c {
				wl.desc = !wl.desc
			} else {
				wl.sortBy, wl.desc = c, false
			}
			wl.stale = true
		}
	}
	if wl.reset.Clicked(gtx) {
		wl.sortBy, wl.desc, wl.stale = -1, false, true
	}
	for wl.remove.Clicked(gtx) {
		switch {
		case wl.drag.swallow: // the release of a drag over the button
		case wl.flagShown != "": // a flagged list's row loses its flag (P)
			s.setFlag([]string{wl.removeOf.sym}, "")
		default:
			s.removeSymbol(wl.removeOf.list, wl.removeOf.sym)
		}
	}
	for _, h := range wl.heads {
		// The heading is of the last frame's list, whose name the section has: the view may be newer.
		if h.area.Clicked(gtx) && h.sec < len(wl.secs) && wl.secs[h.sec].list >= 0 {
			if wl.secs[h.sec].section != "" {
				s.toggleSection(h.sec)
				continue
			}
			s.setActiveList(wl.secs[h.sec].name)
		}
	}
	for {
		flat, ok := wl.table.Clicked(gtx)
		if !ok {
			break
		}
		if wl.drag.swallow { // the release that ended a drag over the row it started on
			continue
		}
		if sec, i := wl.table.SectionOf(flat); sec >= 0 && sec < len(wl.secs) && i >= 0 && i < wl.secs[sec].n {
			clear(wl.chosen) // a plain click selects none, as on tradingview.com
			wl.anchor = wlChosenKey{wl.rows[wl.secs[sec].from+i].list, wl.rows[wl.secs[sec].from+i].sym}
			s.setSymbol(wl.rows[wl.secs[sec].from+i].sym)
		}
	}
	for {
		flat, ok := wl.table.DoubleClicked(gtx)
		if !ok {
			break
		}
		// A double click changes every chart's symbol, also with sync off (33.4).
		if sec, i := wl.table.SectionOf(flat); sec >= 0 && sec < len(wl.secs) && i >= 0 && i < wl.secs[sec].n && !wl.drag.swallow {
			s.setSymbolEverywhere(wl.rows[wl.secs[sec].from+i].sym)
		}
	}
	s.takeImports()
	if wl.stale {
		s.rebuildWatchlist()
		if wl.menu.IsOpen(&s.host) { // a browser tab may change the lists while the menu is open
			s.buildWatchMenu()
		}
	}
}

// The state's changes. Each reads the lists inside its own Update, so that it changes what the state has
// then and not what a frame saw before.

// addSymbol puts sym at the end of the active list. A symbol the list has stays where it is.
func (s *Shell) addSymbol(sym string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if watch.Add(lists, activeList(st, lists), sym) {
			st.Watchlists = lists
		}
	})
}

// removeSymbol takes sym out of the list called list.
func (s *Shell) removeSymbol(list, sym string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if syms, ok := lists.Get(list); ok && slices.Contains(syms, sym) {
			watch.Remove(lists, list, sym)
			st.Watchlists = lists
		}
	})
}

// setActiveList makes the list called name the one symbols are added to.
func (s *Shell) setActiveList(name string) {
	s.update(func(st *state.State) { st.ActiveWatchlist = &name })
}

// showList shows the list called name alone.
func (s *Shell) showList(name string) {
	s.showFlagged("")
	s.update(func(st *state.State) {
		off := false
		st.WatchlistShowAll, st.ActiveWatchlist = &off, &name
	})
}

// toggleAllLists shows every list, or the active one alone again.
func (s *Shell) toggleAllLists() {
	if s.watchlist.flagShown != "" { // from a flagged list, All lists is picked: it shows them all
		s.showFlagged("")
		s.update(func(st *state.State) {
			on := true
			st.WatchlistShowAll = &on
		})
		return
	}
	s.update(func(st *state.State) {
		on := st.WatchlistShowAll == nil || !*st.WatchlistShowAll
		st.WatchlistShowAll = &on
	})
}

// newList adds an empty list called name, with the symbols of the list called from when that isn't "",
// and makes it the active one. It does nothing when the name is taken.
func (s *Shell) newList(name, from string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if !listNameFree(lists, name) || !watch.NewList(lists, name) {
			return
		}
		if syms, ok := lists.Get(from); ok && from != "" {
			lists.Set(name, slices.Clone(syms))
		}
		st.Watchlists, st.ActiveWatchlist = lists, &name
	})
}

// renameList calls the list called name to, and the active list with it.
func (s *Shell) renameList(name, to string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		active := activeList(st, lists)
		if !listNameFree(lists, to) || !watch.RenameList(lists, name, to) {
			return
		}
		st.Watchlists = lists
		if active == name {
			st.ActiveWatchlist = &to
		}
	})
}

// deleteList removes the list called name, unless it is the last one. The first list left is the active
// one then, as in today's browser version.
func (s *Shell) deleteList(name string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if _, ok := watch.DeleteList(lists, name); !ok {
			return
		}
		next := watch.Order(lists.Keys())[0]
		st.Watchlists, st.ActiveWatchlist = lists, &next
	})
}

// clearList takes every symbol out of the list called name.
func (s *Shell) clearList(name string) {
	s.update(func(st *state.State) {
		lists := watch.Lists(st)
		if syms, ok := lists.Get(name); ok && len(syms) > 0 {
			lists.Set(name, []string{})
			st.Watchlists = lists
		}
	})
}

// activeList is the list symbols are added to: the state's activeWatchlist when it names one of lists,
// and otherwise the first list as today's browser version has them (watch.Order), which is the one it
// falls back to.
func activeList(st *state.State, lists *state.Ordered[[]string]) string {
	names := lists.Keys()
	if st.ActiveWatchlist != nil && slices.Contains(names, *st.ActiveWatchlist) {
		return *st.ActiveWatchlist
	}
	if len(names) > 0 {
		return watch.Order(names)[0]
	}
	return watch.Active(st)
}

// listNameFree is whether a list can be called name: it isn't empty, and the file's watchlists have no
// member of that name, a list or anything else. Today's browser version refuses a name whose member is
// truthy (a list, an object, a number that isn't 0) and would write over one that is falsy (0, "", false,
// null); TradeCraft refuses both.
func listNameFree(lists *state.Ordered[[]string], name string) bool {
	return name != "" && !lists.Taken(name)
}

// The list menu.

// toggleWatchMenu opens the list menu under the name's button, or closes it.
func (s *Shell) toggleWatchMenu() {
	wl := &s.watchlist
	if wl.menu.IsOpen(&s.host) {
		wl.menu.Close(&s.host)
		return
	}
	s.buildWatchMenu()
	wl.menu.Open(&s.host, &wl.name.Button)
}

// buildWatchMenu makes the list menu's items: what tradingview.com's menu has of what TradeCraft can do,
// in its order, then the lists with the one on screen picked, and All lists.
func (s *Shell) buildWatchMenu() {
	wl, v := &s.watchlist, &s.shown
	// The rows' orders and groups are what a registered row is placed by (menurows.go): the list's own
	// actions 10 to 40 (Add section 25), Create new list 50, Upload list 60 and Export list 70, and the lists
	// from 100.
	var b menuBuild
	order, group := 0, 1
	item := func(it kit.MenuItem, act wlAct) {
		if act.kind == actNone {
			group++
			return
		}
		switch act.kind {
		case actList, actFlagged:
			order = max(order+1, 100)
		case actAll:
			order = 100000
		default:
			order = wlMenuOrders[act.kind]
		}
		b.add("", order, group, it, func() { s.watchAct(act) })
	}
	defer func() {
		wl.woven = s.weave(MenuWatchlistList, menuCtx{Slot: s.cur(), List: v.ActiveList, Rows: wl.syms}, &b, false)
		wl.menu.Items = wl.woven.items
	}()
	has := slices.ContainsFunc(v.Lists, func(l watchList) bool { return l.Name == v.ActiveList })
	// tradingview.com's labels. In All lists, which tradingview.com hasn't, the screen shows every list, so
	// the labels name the one they act on: the active one, whose heading is in the accent colour.
	labels := [4]string{"Make a copy…", "Rename", "Clear list", "Delete list"}
	if v.ShowAll && has {
		n := v.ActiveList
		labels = [4]string{"Make a copy of " + n + "…", "Rename " + n, "Clear " + n, "Delete " + n}
	}
	flagged := wl.flagShown != ""
	section, export := "Add section…", "Export list…"
	if v.ShowAll && has {
		section, export = "Add section to "+v.ActiveList+"…", "Export "+v.ActiveList+"…"
	}
	item(kit.MenuItem{Label: labels[0], Disabled: !has}, wlAct{kind: actCopy})
	item(kit.MenuItem{Label: labels[1], Disabled: !has}, wlAct{kind: actRename})
	item(kit.MenuItem{Label: section, Disabled: !has || flagged}, wlAct{kind: actSection})
	item(kit.MenuItem{Label: labels[2], Disabled: !has}, wlAct{kind: actClear})
	item(kit.MenuItem{Label: labels[3], Disabled: !has}, wlAct{kind: actDelete})
	item(kit.MenuItem{}, wlAct{})
	item(kit.MenuItem{Label: "Create new list…"}, wlAct{kind: actNew})
	if s.hasFiles() {
		item(kit.MenuItem{Label: "Upload list…"}, wlAct{kind: actUpload})
		item(kit.MenuItem{Label: export, Disabled: !has && !flagged}, wlAct{kind: actExport})
	}
	item(kit.MenuItem{}, wlAct{})
	for _, l := range v.Lists {
		item(kit.MenuItem{Label: l.Name, Picked: !flagged && !v.ShowAll && l.Name == v.ActiveList}, wlAct{kind: actList, list: l.Name})
	}
	for _, c := range s.flaggedLists() {
		item(kit.MenuItem{Label: flagListName(c.id), Swatch: c.col, Picked: wl.flagShown == c.id}, wlAct{kind: actFlagged, list: c.id})
	}
	item(kit.MenuItem{Label: wlAllLists, Picked: !flagged && v.ShowAll}, wlAct{kind: actAll})
}

// watchAct does what an item of the list menu is for.
func (s *Shell) watchAct(a wlAct) {
	wl, v := &s.watchlist, &s.shown
	switch a.kind {
	case actList:
		s.showList(a.list)
	case actFlagged:
		s.showFlagged(a.list)
	case actSection:
		wl.named.openSection(s, v.ActiveList, "")
	case actUpload:
		s.importList()
	case actExport:
		if wl.flagShown != "" {
			s.exportEntries(flagListName(wl.flagShown), s.flaggedSymbols())
			return
		}
		s.exportList(v.ActiveList)
	case actAll:
		s.toggleAllLists()
	case actNew:
		wl.named.open(s, nameNew, "")
	case actCopy:
		wl.named.open(s, nameCopy, v.ActiveList)
	case actRename:
		wl.named.open(s, nameRename, v.ActiveList)
	case actClear:
		wl.confirm.open(s, confirmClear, v.ActiveList)
	case actDelete:
		if len(v.Lists) < 2 {
			s.host.Toast(wlKeepOne, kit.Info)
			return
		}
		wl.confirm.open(s, confirmDelete, v.ActiveList)
	}
}

// Adding a symbol.

// openAddSymbol opens symbol search to add symbols to the active list, as tradingview.com's + does. The
// dialog stays open after a pick, for the next symbol.
func (s *Shell) openAddSymbol() {
	s.openSearch("Add symbol", "", s.addPicked, &s.watchlist.add)
	q := &s.search
	q.keep, q.has = true, s.inActiveList
}

// inActiveList is whether the active list has sym.
func (s *Shell) inActiveList(sym string) bool {
	v := &s.shown
	for _, l := range v.Lists {
		if l.Name == v.ActiveList {
			return slices.Contains(l.Symbols, sym)
		}
	}
	return false
}

// addPicked is symbol search's pick while it adds: a result goes to the active list as it is. A text that
// was typed and isn't one of the results is looked up first, off the UI thread; its id is added when it
// comes, and a failure is a toast with what the data source said.
func (s *Shell) addPicked(sym string) {
	if slices.ContainsFunc(s.search.results, func(r Symbol) bool { return r.ID == sym }) {
		s.addSymbol(sym)
		return
	}
	data := s.cfg.Data
	s.watchlist.resolves.start(func(ctx context.Context) (string, error) { return data.Resolve(ctx, sym) })
}

// resolveQueue looks typed symbols up, each on a goroutine of its own, and hands the answers back in the
// order the symbols were picked: one that is slow keeps those after it waiting, and none is dropped for
// the next.
type resolveQueue struct {
	mu     sync.Mutex
	queue  []*resolving
	wake   func()
	ctx    context.Context
	cancel context.CancelFunc
}

// resolving is one lookup: its answer, once done.
type resolving struct {
	id   string
	err  error
	done bool
}

func (q *resolveQueue) init(wake func()) {
	q.wake = wake
	q.ctx, q.cancel = context.WithCancel(context.Background())
}

// start looks a symbol up with fetch, which gets a context that ends after resolveTimeout or at stop.
func (q *resolveQueue) start(fetch func(context.Context) (string, error)) {
	r := &resolving{}
	q.mu.Lock()
	q.queue = append(q.queue, r)
	q.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(q.ctx, resolveTimeout)
		id, err := fetch(ctx)
		cancel()
		q.mu.Lock()
		r.id, r.err, r.done = id, err, true
		q.mu.Unlock()
		q.wake()
	}()
}

// take is the answer of the oldest lookup, when it has one.
func (q *resolveQueue) take() (id string, err error, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) == 0 || !q.queue[0].done {
		return "", nil, false
	}
	r := q.queue[0]
	q.queue = q.queue[1:]
	return r.id, r.err, true
}

// pending is how many lookups haven't been taken.
func (q *resolveQueue) pending() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.queue)
}

// stop ends the lookups in flight and forgets them all.
func (q *resolveQueue) stop() {
	q.cancel()
	q.mu.Lock()
	q.queue = nil
	q.mu.Unlock()
}
