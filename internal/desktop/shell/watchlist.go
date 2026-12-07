package shell

import (
	"cmp"
	"context"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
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
	// wlSymbolRoom is TradeCraft's own: what the symbols' column keeps. When the numbers leave it less,
	// as prices with eight decimals do in a narrow panel, the Chg column is left out. tradingview.com
	// wasn't seen in that state.
	wlSymbolRoom = 72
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
	name kit.Area   // the head's button with the list's name
	add  kit.Button // +
	menu kit.Menu
	acts []wlAct // what the menu's items do

	titles [wlCols]kit.Area
	reset  kit.Area
	sortBy int // the column the rows are sorted by, or -1 for the list's own order
	desc   bool

	table  kit.Table
	remove kit.Area
	// removeOf is the row whose remove button was laid out last.
	removeOf struct{ list, sym string }

	// stale is whether what is shown has to be made again from the view, and quotes what is known of each
	// symbol's price.
	stale  bool
	quotes map[string]*wlQuote
	rows   []wlRow
	secs   []wlSec
	heads  []*wlHead
	kit    []kit.Section // the table's sections, of secs
	// shownFor is the chart's symbol whose row the list was last scrolled to.
	shownFor string

	// The numbers' columns in px, measured for metric; unmeasured is whether they have to be measured
	// again. dash is how wide the text of a symbol without a quote is, and titleW the titles. shown is
	// the columns the table has, which are all of them unless the panel has no room for Chg.
	shown      []int
	widths     [wlCols]int
	titleW     [wlCols]int
	dash       int
	metric     unit.Metric
	epoch      uint // changes with metric: a quote's widths are of one epoch
	unmeasured bool

	named    nameDialog
	confirm  confirmDialog
	resolves loader.Loader[string]
}

// wlQuote is what a row shows of a symbol's quote: the numbers and their texts, made when the quote
// arrives and not in a frame.
type wlQuote struct {
	price, change, pct float64
	text               [wlCols]string // wlLast, wlChg and wlPct
	dir                int            // of the change: 1, -1 or 0
	width              [wlCols]int    // of the texts, in px, for epoch
	epoch              uint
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
	list    int // of the view's Lists, or -1 when the state has no list at all
	from, n int
	title   string // the list's name in capitals
	count   string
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
)

// initWatchlist sets the panel up.
func (s *Shell) initWatchlist() {
	wl := &s.watchlist
	wl.sortBy, wl.stale = -1, true
	wl.quotes = map[string]*wlQuote{}
	wl.add = kit.Button{Kind: kit.Bar, Icon: icons.Plus, Tip: kit.Tip{Name: "Add symbol", Side: kit.Above}}
	wl.reset.Tip = kit.Tip{Name: "Return to custom watchlist order", Side: kit.Above}
	wl.shown = wlAllCols
	wl.table = kit.Table{
		Cols:   make([]kit.Col, wlCols),
		SortBy: -1,
		List:   kit.List{RowHeight: wlRowHeight, Selected: -1, Marked: s.watchMarked},
	}
	wl.menu.MinWidth, wl.menu.Gap = wlMenuWidth, wlMenuGap
	wl.resolves.Timeout, wl.resolves.Wake = resolveTimeout, s.cfg.Wake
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

// setQuotes gives the panel the quotes of symbols, by their ids; a symbol that isn't in quotes, or whose
// quote has an error, has none from then on. The numbers' texts are made here, once for each quote that
// changed.
func (s *Shell) setQuotes(quotes map[string]Quote) {
	wl := &s.watchlist
	changed := false
	for sym := range wl.quotes {
		if q, ok := quotes[sym]; !ok || q.Err != "" {
			delete(wl.quotes, sym)
			changed = true
		}
	}
	for sym, q := range quotes {
		if q.Err != "" {
			continue
		}
		if old := wl.quotes[sym]; old != nil && old.price == q.Price && old.pct == q.ChangePct {
			continue
		}
		wl.quotes[sym] = newWlQuote(q)
		changed = true
	}
	if changed {
		wl.stale = true
	}
}

// newWlQuote is what a row shows of q. The day's change in the price's unit is what the percent says of
// the price before it. The texts are tradingview.com's: no sign for a rise, and a minus sign, not a hyphen,
// for a fall.
func newWlQuote(q Quote) *wlQuote {
	w := &wlQuote{price: q.Price, pct: q.ChangePct}
	w.change = q.Price - q.Price/(1+q.ChangePct/100)
	if math.IsNaN(w.change) || math.IsInf(w.change, 0) {
		w.change = math.NaN()
	}
	switch {
	case q.ChangePct > 0:
		w.dir = 1
	case q.ChangePct < 0:
		w.dir = -1
	}
	w.text[wlLast] = watch.FormatPrice(q.Price)
	w.text[wlChg] = signed(watch.FormatChangeAs(w.change, w.text[wlLast]))
	w.text[wlPct] = signed(watch.FormatPct(q.ChangePct))
	return w
}

// signed is a number's text with tradingview.com's signs: none before a number that isn't below zero, and
// U+2212 before one that is.
func signed(s string) string {
	if rest, ok := strings.CutPrefix(s, "+"); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return "−" + rest
	}
	return s
}

// rebuildWatchlist makes the rows again from the view, the quotes and the sorting.
func (s *Shell) rebuildWatchlist() {
	wl, v := &s.watchlist, &s.shown
	wl.stale, wl.unmeasured = false, true
	wl.rows, wl.secs, wl.kit = wl.rows[:0], wl.secs[:0], wl.kit[:0]
	for i, l := range v.Lists {
		if !v.ShowAll && l.Name != v.ActiveList {
			continue
		}
		sec := wlSec{list: i, from: len(wl.rows), n: len(l.Symbols), title: strings.ToUpper(l.Name), count: strconv.Itoa(len(l.Symbols))}
		for _, sym := range l.Symbols {
			wl.rows = append(wl.rows, wlRow{list: i, sym: sym, ticker: ticker(sym), q: wl.quotes[sym]})
		}
		if wl.sortBy >= 0 {
			slices.SortStableFunc(wl.rows[sec.from:], wl.compare)
		}
		wl.secs = append(wl.secs, sec)
	}
	if len(wl.secs) == 0 { // a state without a list: the active one is made by the first symbol
		wl.secs = append(wl.secs, wlSec{list: -1})
	}
	for k, sec := range wl.secs {
		ks := kit.Section{Rows: max(sec.n, 1), Plain: sec.n == 0}
		if v.ShowAll && sec.list >= 0 {
			if k == len(wl.heads) {
				h := &wlHead{sec: k}
				h.draw = func(gtx layout.Context) layout.Dimensions { return s.layoutWatchHead(gtx, h) }
				wl.heads = append(wl.heads, h)
			}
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
			if i := slices.IndexFunc(wl.rows[sec.from:sec.from+sec.n], func(r wlRow) bool { return r.sym == v.Symbol }); i >= 0 {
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
	case wl.sortBy == wlChg:
		c = cmp.Compare(a.q.change, b.q.change)
	default:
		c = cmp.Compare(a.q.pct, b.q.pct)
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
		wl.epoch++
		wl.dash = th.MeasureFigures(gtx, wlNoQuote, kit.Roomy)
		for c, title := range wlTitles {
			wl.titleW[c] = th.Measure(gtx, title, kit.Roomy).X
		}
	}
	if !wl.unmeasured {
		return
	}
	wl.unmeasured = false
	widest := [wlCols]int{}
	for i := range wl.rows {
		q := wl.rows[i].q
		if q == nil {
			for c := wlLast; c < wlCols; c++ {
				widest[c] = max(widest[c], wl.dash)
			}
			continue
		}
		if q.epoch != wl.epoch {
			q.epoch = wl.epoch
			for c := wlLast; c < wlCols; c++ {
				q.width[c] = th.MeasureFigures(gtx, q.text[c], kit.Roomy)
			}
		}
		for c := wlLast; c < wlCols; c++ {
			widest[c] = max(widest[c], q.width[c])
		}
	}
	pad := gtx.Dp(wlCellPad)
	for c := wlLast; c < wlCols; c++ {
		wl.widths[c] = max(widest[c]+pad, wl.titleW[c]+pad+gtx.Dp(wlTitleShift))
	}
}

// fit gives the table its columns in a panel of width px: all of them, or without Chg when the symbols
// would have less than wlSymbolRoom beside the numbers.
func (wl *watchlist) fit(gtx layout.Context, width int) {
	wl.shown = wlAllCols
	if width-wl.widths[wlLast]-wl.widths[wlChg]-wl.widths[wlPct] < gtx.Dp(wlSymbolRoom) {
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
	if r, ok := wl.resolves.Take(); ok {
		switch {
		case r.Err != nil:
			s.host.Toast(r.Err.Error(), kit.Failure)
		case r.Val != "":
			s.addSymbol(r.Val)
		}
	}
	if i, ok := wl.menu.Picked(gtx); ok && i < len(wl.acts) {
		s.watchAct(wl.acts[i])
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
		s.removeSymbol(wl.removeOf.list, wl.removeOf.sym)
	}
	for _, h := range wl.heads {
		if h.area.Clicked(gtx) && h.sec < len(wl.secs) && wl.secs[h.sec].list >= 0 && wl.secs[h.sec].list < len(s.shown.Lists) {
			s.setActiveList(s.shown.Lists[wl.secs[h.sec].list].Name)
		}
	}
	for {
		flat, ok := wl.table.Clicked(gtx)
		if !ok {
			break
		}
		if sec, i := wl.table.SectionOf(flat); sec >= 0 && sec < len(wl.secs) && i >= 0 && i < wl.secs[sec].n {
			s.setSymbol(wl.rows[wl.secs[sec].from+i].sym)
		}
	}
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
	s.update(func(st *state.State) {
		off := false
		st.WatchlistShowAll, st.ActiveWatchlist = &off, &name
	})
}

// toggleAllLists shows every list, or the active one alone again.
func (s *Shell) toggleAllLists() {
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
// member of that name, a list or anything else. Today's browser version refuses such a name too.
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
	wl.menu.Items, wl.acts = wl.menu.Items[:0], wl.acts[:0]
	item := func(it kit.MenuItem, act wlAct) {
		wl.menu.Items, wl.acts = append(wl.menu.Items, it), append(wl.acts, act)
	}
	has := slices.ContainsFunc(v.Lists, func(l watchList) bool { return l.Name == v.ActiveList })
	item(kit.MenuItem{Label: "Make a copy…", Disabled: !has}, wlAct{kind: actCopy})
	item(kit.MenuItem{Label: "Rename", Disabled: !has}, wlAct{kind: actRename})
	item(kit.MenuItem{Label: "Clear list", Disabled: !has}, wlAct{kind: actClear})
	item(kit.MenuItem{Label: "Delete list", Disabled: !has}, wlAct{kind: actDelete})
	item(kit.MenuItem{}, wlAct{})
	item(kit.MenuItem{Label: "Create new list…"}, wlAct{kind: actNew})
	item(kit.MenuItem{}, wlAct{})
	for _, l := range v.Lists {
		item(kit.MenuItem{Label: l.Name, Picked: !v.ShowAll && l.Name == v.ActiveList}, wlAct{kind: actList, list: l.Name})
	}
	item(kit.MenuItem{Label: wlAllLists, Picked: v.ShowAll}, wlAct{kind: actAll})
}

// watchAct does what an item of the list menu is for.
func (s *Shell) watchAct(a wlAct) {
	wl, v := &s.watchlist, &s.shown
	switch a.kind {
	case actList:
		s.showList(a.list)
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
	s.openSearch("Add symbol", "", s.addPicked)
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
	s.watchlist.resolves.Start(sym, func(ctx context.Context) (string, error) { return data.Resolve(ctx, sym) })
}

// Drawing.

// layoutWatchlist draws the panel at r, in px of the window: the head, the titles and the rows.
func (s *Shell) layoutWatchlist(gtx layout.Context, r image.Rectangle) {
	wl, th := &s.watchlist, s.th
	if wl.stale { // a change since the events were read, such as a theme's
		s.rebuildWatchlist()
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	size := r.Size()
	gtx.Constraints = layout.Constraints{Max: size}
	cols := watchColoursOf(th)
	wl.measure(gtx, th)
	wl.fit(gtx, size.X)

	s.layoutWatchHeadRow(gtx, size.X)
	top := gtx.Dp(wlHeadHeight)
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	s.layoutWatchTitles(gtx, size.X, cols)
	t.Pop()
	top += gtx.Dp(wlTitlesHeight)

	wl.table.MarkColour = cols.mark
	tgtx := gtx
	tgtx.Constraints = layout.Exact(image.Pt(size.X, max(0, size.Y-top)))
	tgtx.Constraints.Min.Y = 0
	t = op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	wl.table.LayoutSections(tgtx, th, wl.kit, func(gtx layout.Context, sec, i, col int, st kit.RowState) layout.Dimensions {
		return s.layoutWatchCell(gtx, sec, i, col, st, cols)
	})
	t.Pop()
}

// layoutWatchHeadRow draws the panel's head, width px wide: the name's button and +.
func (s *Shell) layoutWatchHeadRow(gtx layout.Context, width int) {
	wl, th, v := &s.watchlist, s.th, &s.shown
	dp := gtx.Dp
	name := v.ActiveList
	if v.ShowAll {
		name = wlAllLists
	}

	// +, at the right. The kit's bar button is the 34 that TradingView fills of its 38.
	m := op.Record(gtx.Ops)
	ad := wl.add.Layout(gtx, th)
	addCall := m.Stop()
	addX := width - dp(wlAddRight) - ad.Size.X
	t := op.Offset(image.Pt(addX, dp(wlNameTop))).Push(gtx.Ops)
	addCall.Add(gtx.Ops)
	t.Pop()

	// The name, cut off where + starts.
	open := wl.menu.IsOpen(&s.host)
	b := &wl.name
	b.Label, b.Open = name, open
	fixed := dp(wlNamePad) + dp(wlNameArrow) + dp(wlNameEnd)
	room := max(0, addX-dp(wlNameLeft)-dp(wlNameLeft)-fixed)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(room, dp(wlNameHeight))}
	m = op.Record(gtx.Ops)
	ld := th.Label(lgtx, name, kit.Heavy, th.Text)
	label := m.Stop()
	box := image.Pt(ld.Size.X+fixed, dp(wlNameHeight))

	defer op.Offset(image.Pt(dp(wlNameLeft), dp(wlNameTop))).Push(gtx.Ops).Pop()
	hot := b.Hovered()
	if hot || open {
		kit.Fill(gtx, image.Rectangle{Max: box}, dp(wlNameRadius), th.Hover)
	}
	t = op.Offset(image.Pt(dp(wlNamePad), (box.Y-ld.Size.Y)/2)).Push(gtx.Ops)
	label.Add(gtx.Ops)
	t.Pop()
	// The chevron: 8 × 4 in the middle of the button's height, lower under the pointer, and pointing up
	// while the menu is open.
	chevron, drop := icons.ChevronDown, 0
	switch {
	case open:
		chevron = icons.ChevronUp
	case hot:
		drop = dp(wlChevronDrop)
	}
	cx := dp(wlNamePad) + ld.Size.X + dp(wlChevronGap) - dp(wlChevronLeft)
	cy := (box.Y-dp(wlChevron))/2 + drop
	t = op.Offset(image.Pt(cx, cy)).Push(gtx.Ops)
	chevron.Draw(gtx, wlChevron, th.Text)
	t.Pop()
	b.Layout(gtx, th, box, wlNameRadius)
}

// layoutWatchTitles draws the titles' row, width px wide: Symbol over the rows' symbols, each number's
// title wlTitleShift left of where its numbers end, the sorted one in the accent colour with its arrow,
// and at the right, while the rows are sorted, the button that goes back to the list's own order.
func (s *Shell) layoutWatchTitles(gtx layout.Context, width int, cols watchColours) {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	height := dp(wlTitlesHeight)
	line := max(1, dp(1))
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, th.Border, clip.Rect{Min: image.Pt(0, height-line), Max: image.Pt(width, height)}.Op())

	textH := th.Measure(gtx, "", kit.Roomy).Y
	y := (height - line - textH) / 2
	box := dp(wlSortBox)
	right := width // where the column ends
	for k := len(wl.shown) - 1; k >= 0; k-- {
		c := wl.shown[k]
		b := &wl.titles[c]
		b.Label = wlTitles[c]
		sorted := wl.sortBy == c
		col := th.Muted
		switch hot := b.Hovered(); {
		case sorted && hot:
			col = cols.sortedHover
		case sorted:
			col = th.Accent
		case hot:
			col = th.Text
		}
		// Where the title is, and its arrow's box.
		x := dp(wlSymbolLeft)
		arrow := x + wl.titleW[c] - dp(wlSortOverlap)
		if c != wlSymbol {
			x = right - dp(wlCellPad) - dp(wlTitleShift) - wl.titleW[c]
			arrow = x + dp(wlSortOverlap) - box
			right -= wl.widths[c]
		}
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, width-x), height)}
		th.Label(lgtx, wlTitles[c], kit.Roomy, col)
		b.Layout(gtx, th, image.Pt(wl.titleW[c], textH), 0)
		t.Pop()
		if sorted {
			s.drawSortArrow(gtx, image.Pt(arrow, (height-line-box)/2), wl.desc)
		}
	}

	if wl.sortBy < 0 {
		return
	}
	b := &wl.reset
	size := image.Pt(dp(wlResetWidth), dp(wlResetHeight))
	defer op.Offset(image.Pt(width-size.X, dp(wlResetTop))).Push(gtx.Ops).Pop()
	col := th.Muted
	if b.Hovered() {
		col = th.Text
		kit.Fill(gtx, image.Rectangle{Max: size}.Inset(dp(wlResetInset)), dp(wlResetRadius), th.Hover)
	}
	t := op.Offset(image.Pt((size.X-box)/2, (size.Y-box)/2)).Push(gtx.Ops)
	icons.Reset.Draw(gtx, wlSortBox, col)
	t.Pop()
	b.Layout(gtx, th, size, wlResetRadius)
}

// drawSortArrow draws the sorted title's arrow in its box at at: pointing up for the smallest first, down
// for the largest first.
func (s *Shell) drawSortArrow(gtx layout.Context, at image.Point, desc bool) {
	box := gtx.Dp(wlSortBox)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	if desc { // upside down, about the box's middle
		defer op.Affine(flipped(float32(box))).Push(gtx.Ops).Pop()
	}
	icons.ArrowUp.Draw(gtx, wlSortBox, s.th.Accent)
}

// layoutWatchCell draws a cell of row i of the section sec. The table puts it in its column: the symbol
// at the left, the numbers at the right.
func (s *Shell) layoutWatchCell(gtx layout.Context, sec, i, col int, st kit.RowState, cols watchColours) layout.Dimensions {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	if sec < 0 || sec >= len(wl.secs) {
		return layout.Dimensions{}
	}
	sc := wl.secs[sec]
	edges := wl.table.Edges()
	if col < 0 || col >= len(wl.shown) || len(edges) == 0 {
		return layout.Dimensions{}
	}
	col = wl.shown[col] // which of the columns it is
	// The symbol's column starts 8 inside the table's padding, at 16 from the panel's left.
	indent := dp(wlSymbolLeft) - dp(wlCellPad)
	if sc.n == 0 { // the line that says the list is empty, over all columns
		if col != wlSymbol {
			return layout.Dimensions{}
		}
		text := wlEmptyList
		if s.shown.ShowAll {
			text = wlEmptySection
		}
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, edges[len(edges)-1]-2*dp(wlSymbolLeft)), gtx.Constraints.Max.Y)}
		defer op.Offset(image.Pt(indent, 0)).Push(gtx.Ops).Pop()
		d := th.Label(lgtx, text, kit.Roomy, th.Muted)
		return layout.Dimensions{Size: image.Pt(indent+d.Size.X, d.Size.Y)}
	}
	if i < 0 || i >= sc.n {
		return layout.Dimensions{}
	}
	row := &wl.rows[sc.from+i]
	if col == wlSymbol {
		lgtx := gtx
		lgtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-indent)
		defer op.Offset(image.Pt(indent, 0)).Push(gtx.Ops).Pop()
		d := th.Label(lgtx, row.ticker, kit.Roomy, th.Text)
		return layout.Dimensions{Size: image.Pt(indent+d.Size.X, d.Size.Y)}
	}
	text, colour := wlNoQuote, th.Text
	if q := row.q; q != nil {
		text = q.text[col]
		if col != wlLast {
			switch q.dir {
			case 1:
				colour = cols.up
			case -1:
				colour = cols.down
			}
		}
	}
	d := th.Figures(gtx, text, kit.Roomy, colour, -1, colour)
	if col == wlPct && st.Hovered {
		// The remove button, over the number's end: its right edge is wlRemoveRight from the row's, and
		// the number's is wlCellPad from it.
		size := dp(wlRemove)
		b := &wl.remove
		b.Label = "Remove " + row.ticker
		wl.removeOf.list, wl.removeOf.sym = s.shown.Lists[row.list].Name, row.sym
		fill, icon := th.Hover, cols.removeIcon
		if b.Hovered() {
			fill, icon = th.StarHover, th.Text
		}
		t := op.Offset(image.Pt(d.Size.X+dp(wlCellPad)-dp(wlRemoveRight)-size, (d.Size.Y-size)/2)).Push(gtx.Ops)
		kit.Fill(gtx, image.Rectangle{Max: image.Pt(size, size)}, dp(wlRemoveRadius), fill)
		in := (size - dp(wlRemoveIcon)) / 2
		it := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
		icons.Close.Draw(gtx, wlRemoveIcon, icon)
		it.Pop()
		b.Layout(gtx, th, image.Pt(size, size), wlRemoveRadius)
		t.Pop()
	}
	return d
}

// layoutWatchHead draws the heading of a list in All lists: its name in capitals, in the accent colour for
// the active list, and the number of its symbols at the right. A click makes the list the active one.
func (s *Shell) layoutWatchHead(gtx layout.Context, h *wlHead) layout.Dimensions {
	wl, th := &s.watchlist, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	if h.sec >= len(wl.secs) || wl.secs[h.sec].list < 0 || wl.secs[h.sec].list >= len(s.shown.Lists) {
		return layout.Dimensions{Size: size}
	}
	sc := wl.secs[h.sec]
	name := s.shown.Lists[sc.list].Name
	line := max(1, dp(1))
	fill := th.Bg
	if h.area.Hovered() {
		fill = th.Hover
	}
	paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, th.Hover, clip.Rect{Max: image.Pt(size.X, line)}.Op())
	col := th.Muted
	if name == s.shown.ActiveList {
		col = th.Accent
	}
	textH := th.Measure(gtx, "", kit.Tiny).Y
	y := line + (size.Y-line-textH)/2
	count := th.Measure(gtx, sc.count, kit.Tiny).X
	t := op.Offset(image.Pt(size.X-dp(wlCellPad)-count, y)).Push(gtx.Ops)
	th.Label(gtx, sc.count, kit.Tiny, th.Muted)
	t.Pop()
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-dp(wlSymbolLeft)-2*dp(wlCellPad)-count), size.Y)}
	t = op.Offset(image.Pt(dp(wlSymbolLeft), y)).Push(gtx.Ops)
	th.Label(lgtx, sc.title, kit.Tiny, col)
	t.Pop()
	h.area.Label = name
	h.area.Layout(gtx, th, size, 0)
	return layout.Dimensions{Size: size}
}

// flipped turns what is drawn in a box of side px upside down, about the box's middle.
func flipped(side float32) f32.Affine2D {
	return f32.AffineId().Scale(f32.Pt(0, side/2), f32.Pt(1, -1))
}

// The dialogs. tradingview.com shows a visitor without an account none of them, so their wording is
// TradeCraft's and their form the kit's.

// nameKind is what the dialog with a name's field is for.
type nameKind uint8

const (
	nameNew    nameKind = iota // a new, empty list
	nameCopy                   // a new list with the symbols of another
	nameRename                 // another name for a list
)

// nameDialog asks for a list's name.
type nameDialog struct {
	dialog     kit.Dialog
	field      kit.TextField
	cancel, ok kit.Button
	kind       nameKind
	list       string // the list that is renamed or copied
	focus      bool   // the field takes the keyboard at the next layout
}

func (d *nameDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary}
	d.dialog = kit.Dialog{Body: s.layoutNameDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
}

// open opens the dialog for kind; list is the list that is renamed or copied. The field has the name to
// start from, selected, so that typing replaces it.
func (d *nameDialog) open(s *Shell, kind nameKind, list string) {
	d.kind, d.list, d.focus = kind, list, true
	switch kind {
	case nameNew:
		d.dialog.Title, d.ok.Label = "Create new list", "Create"
		d.field.SetText("")
	case nameCopy:
		d.dialog.Title, d.ok.Label = "Make a copy", "Create"
		d.field.SetText(list + " copy")
	case nameRename:
		d.dialog.Title, d.ok.Label = "Rename list", "Rename"
		d.field.SetText(list)
	}
	d.dialog.Open(&s.host, &s.watchlist.name.Button)
}

// layoutNameDialog is the dialog's body: the field. The main button is off while the name is empty or
// taken, and Enter in the field presses it.
func (s *Shell) layoutNameDialog(gtx layout.Context) layout.Dimensions {
	d := &s.watchlist.named
	if d.focus {
		d.focus = false
		d.field.Focus(gtx)
	}
	d.field.Changed(gtx) // reads what was typed since the last frame, so that the button goes by it
	name := strings.TrimSpace(d.field.Text())
	free := false
	s.cfg.State.View(func(st *state.State) {
		lists := st.Watchlists
		if lists == nil {
			lists = watch.Default()
		}
		free = listNameFree(lists, name)
	})
	if d.ok.Disabled == free {
		// The foot is laid out before the body: it shows the button as it is now in the next frame.
		d.ok.Disabled = !free
		gtx.Execute(op.InvalidateCmd{})
	}
	_, entered := d.field.Submitted(gtx)
	switch {
	case d.field.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case (d.ok.Clicked(gtx) || entered) && free:
		d.dialog.Close(&s.host)
		switch d.kind {
		case nameNew:
			s.newList(name, "")
		case nameCopy:
			s.newList(name, d.list)
		case nameRename:
			s.renameList(d.list, name)
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	return d.field.Layout(gtx, s.th, &s.focus)
}

// confirmKind is what the dialog that asks before a list loses something is for.
type confirmKind uint8

const (
	confirmDelete confirmKind = iota
	confirmClear
)

// confirmDialog asks before a list is deleted or emptied.
type confirmDialog struct {
	dialog     kit.Dialog
	cancel, ok kit.Button
	kind       confirmKind
	list       string
}

func (d *confirmDialog) init(s *Shell) {
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Danger}
	d.dialog = kit.Dialog{Body: s.layoutConfirmDialog, Foot: []*kit.Button{&d.cancel, &d.ok}}
}

func (d *confirmDialog) open(s *Shell, kind confirmKind, list string) {
	d.kind, d.list = kind, list
	switch kind {
	case confirmDelete:
		d.dialog.Title, d.ok.Label = `Delete the list "`+list+`"?`, "Delete"
	case confirmClear:
		d.dialog.Title, d.ok.Label = `Clear the list "`+list+`"?`, "Clear"
	}
	d.dialog.Open(&s.host, &s.watchlist.name.Button)
}

// layoutConfirmDialog is the dialog's body, which is empty: the title asks, and the foot's buttons answer.
func (s *Shell) layoutConfirmDialog(gtx layout.Context) layout.Dimensions {
	d := &s.watchlist.confirm
	switch {
	case d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		d.dialog.Close(&s.host)
		switch d.kind {
		case confirmDelete:
			s.deleteList(d.list)
		case confirmClear:
			s.clearList(d.list)
		}
	}
	return layout.Dimensions{}
}
