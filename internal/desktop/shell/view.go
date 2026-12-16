package shell

import (
	"bytes"
	"math"
	"slices"
	"strconv"
	"sync/atomic"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/layouts"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/desktop/watch"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// The defaults are those today's browser version fills in (web/js/app.js init and ChartPane), because
// both read the same file.
const (
	defaultSymbol = "BINANCE:BTCUSDT"
	defaultTf     = "1D"
	defaultBars   = 3000
	defaultTheme  = "dark"
	minBars       = 200
)

// defaultPane is the pane for a state without panes, which is what change writes before its own change when
// the state has none. It has no indicators: a new chart has the volume alone, as on tradingview.com. Today's
// browser version puts an EMA and an RSI on it (web/js/app.js init), unless the state has a pane by then.
func defaultPane() state.Pane {
	sym, tf, typ := defaultSymbol, defaultTf, chart.Candles.ID()
	return state.Pane{Symbol: &sym, TF: &tf, Type: &typ, Indicators: []state.Indicator{}}
}

// uidSeq counts the uids the shell made, as the browser's uidSeq does.
var uidSeq atomic.Uint64

// newUID is an indicator uid in the browser's form (web/js/chart.js newUid): "i", the time in ms and seq,
// both in base 36.
func newUID(now time.Time, seq int) string {
	return "i" + strconv.FormatInt(now.UnixMilli(), 36) + strconv.FormatInt(int64(seq), 36)
}

// nextUID is a new indicator uid.
func (s *Shell) nextUID() string { return newUID(s.cfg.Now(), int(uidSeq.Add(1)-1)) }

// view is what the shell shows of the state, with the defaults filled in.
type view struct {
	Pane       int    // index into state.Panes of the chart on screen
	SyncGroup  string // the chart's sync tag, "" for none (H5)
	Symbol, TF string
	Type       chart.Type
	TypeID     string // the pane's type as the state has it, "" for none; Type is candles for an unknown one
	Log        bool
	// Scale is the pane's scale when it is one the desktop knows, scalePercent or scaleIndexed, and ""
	// otherwise. Log wins over it (mode). Inverted is whether the price scale is upside down.
	Scale      string
	Inverted   bool
	Indicators []state.Indicator
	// Compares are the pane's compare symbols in the order added, and CompareOpts how each is shown.
	Compares    []string
	CompareOpts map[string]state.CompareOpt
	// Heights and HeightsList are the pane's heights (slotView's).
	Heights     map[string]float64
	HeightsList []float64
	Theme       string // "dark" or "light"
	Volume      bool
	Bars        int
	UTC         bool
	Keep        bool // settings.stayInDrawMode: the drawing column's Keep drawing (drawmodes.go)
	// ExtendedHours and Adjust are settings.extendedHours and settings.adjust (extended.go, adj.go).
	ExtendedHours, Adjust bool
	// The chart look's part that the desktop reads: which of the grid's lines show, and how much of a
	// pane's height stays free above and under the prices, in percent.
	VertGrid, HorzGrid      bool
	MarginTop, MarginBottom int
	LegendVolume            bool // the volume's value in the legend's line of prices
	SymbolLabels            bool // the price scale's labels carry the series' symbol name (settings.look.symbolLabels)
	// HideMarketStatus is Status line › Open market status unticked: the legend's pill has no market item
	// (marketstatus.go). It is the look's "legendMarketStatus": false, a key state.Look keeps among its Extra.
	HideMarketStatus bool
	// Favourites is the starred intervals, when the settings have a list of them (HasFavourites).
	Favourites    []string
	HasFavourites bool
	// Lists is the watchlists in the order today's browser version shows them (watch.Order), or the
	// default list while the state has none, which isn't written until the user changes a list. ActiveList is the one symbols are
	// added to and the one shown, unless ShowAll shows them all.
	Lists      []watchList
	ActiveList string
	ShowAll    bool
	// Flags is the state's watchlistFlags, a copy: the symbols flagged in each colour (wlflags.go).
	Flags map[string][]string
	// settingsLook is what settings.look and settings.utc give every chart, and paneLook the chart's own look over
	// it (H4): setPane puts the second over the first into the fields above.
	settingsLook lookValues
	paneLook     state.Look
	hasLookBase  bool
	// Drawings is the shown symbol's drawings, a copy, and drawingsAs their JSON, to tell a change. sync fills
	// them, for the symbol after the data resolved it.
	Drawings   []state.Drawing
	drawingsAs string
}

// lookValues is the settings that a chart's own look may change (H4).
type lookValues struct {
	UTC                     bool
	VertGrid, HorzGrid      bool
	MarginTop, MarginBottom int
	LegendVolume            bool
	SymbolLabels            bool
	HideMarketStatus        bool
}

// look is the view's look fields.
func (v *view) look() lookValues {
	return lookValues{v.UTC, v.VertGrid, v.HorzGrid, v.MarginTop, v.MarginBottom, v.LegendVolume, v.SymbolLabels, v.HideMarketStatus}
}

// useLook gives the view's look fields lv's.
func (v *view) useLook(lv lookValues) {
	v.UTC, v.VertGrid, v.HorzGrid, v.MarginTop, v.MarginBottom, v.LegendVolume, v.SymbolLabels =
		lv.UTC, lv.VertGrid, lv.HorzGrid, lv.MarginTop, lv.MarginBottom, lv.LegendVolume, lv.SymbolLabels
	v.HideMarketStatus = lv.HideMarketStatus
}

// applyPaneLook gives the view's look fields what the settings give, with the pane's own look over it.
func (v *view) applyPaneLook() {
	lv := v.settingsLook
	l := &v.paneLook
	if l.UTC != nil {
		lv.UTC = *l.UTC
	}
	if l.Grid != nil {
		lv.VertGrid, lv.HorzGrid = gridLines(*l.Grid)
	}
	if l.MarginTop != nil {
		lv.MarginTop = min(max(*l.MarginTop, 0), maxMarginPercent)
	}
	if l.MarginBottom != nil {
		lv.MarginBottom = min(max(*l.MarginBottom, 0), maxMarginPercent)
	}
	if l.LegendVolume != nil {
		lv.LegendVolume = *l.LegendVolume
	}
	if l.SymbolLabels != nil {
		lv.SymbolLabels = *l.SymbolLabels
	}
	if shown, ok := marketStatusOf(l); ok {
		lv.HideMarketStatus = !shown
	}
	v.useLook(lv)
}

// settingsLookOf is the look that settings.look and settings.utc give a chart without a look of its own. A new
// state is in UTC, as a new chart on TradingView (30.12); one with charts and no zone saved keeps the local
// time, as before and as today's browser version reads it.
func settingsLookOf(s *state.State) lookValues {
	lv := lookValues{
		UTC: newState(s), VertGrid: true, HorzGrid: true,
		MarginTop:    int(math.Round(chart.DefaultMargins.Top * 100)),
		MarginBottom: int(math.Round(chart.DefaultMargins.Bottom * 100)),
	}
	st := s.Settings
	if st == nil {
		return lv
	}
	if st.UTC != nil {
		lv.UTC = *st.UTC
	}
	if look := st.Look; look != nil {
		if look.Grid != nil {
			lv.VertGrid, lv.HorzGrid = gridLines(*look.Grid)
		}
		lv.LegendVolume = look.LegendVolume != nil && *look.LegendVolume
		lv.SymbolLabels = look.SymbolLabels != nil && *look.SymbolLabels
		if shown, ok := marketStatusOf(look); ok {
			lv.HideMarketStatus = !shown
		}
		if look.MarginTop != nil {
			lv.MarginTop = min(max(*look.MarginTop, 0), maxMarginPercent)
		}
		if look.MarginBottom != nil {
			lv.MarginBottom = min(max(*look.MarginBottom, 0), maxMarginPercent)
		}
	}
	return lv
}

// slotView is what the window shows of one pane of the open layout, with the defaults filled in.
type slotView struct {
	Pane               int // index into the open layout's panes
	Symbol, TF, TypeID string
	Type               chart.Type
	Log, Inverted      bool
	Scale              string
	Indicators         []state.Indicator
	Compares           []string
	CompareOpts        map[string]state.CompareOpt
	Heights            map[string]float64 // each pane's share by its owner's uid, "" the price pane
	HeightsList        []float64          // a positional list of shares, the price pane's first, of an older file
	Look               state.Look         // the pane's own look, which goes over settings.look (H4)
	SyncGroup          string             // the chart's sync tag, "" for none (H5)
	ChartDrawings      []state.Drawing    // this chart's own drawings, sync off (H1)
}

// slotViewOf is pane p of panes as the window shows it. p out of range is the default chart.
func slotViewOf(panes []state.Pane, p int) slotView {
	v := slotView{Pane: p, Symbol: defaultSymbol, TF: defaultTf, Type: chart.Candles}
	if p < 0 || p >= len(panes) {
		return v
	}
	pane := &panes[p]
	if pane.Symbol != nil && *pane.Symbol != "" {
		v.Symbol = *pane.Symbol
	}
	if pane.TF != nil && *pane.TF != "" {
		v.TF = *pane.TF
	}
	if pane.Type != nil {
		v.TypeID = *pane.Type
		v.Type, _ = chart.ParseType(v.TypeID)
	}
	v.Log = pane.Log != nil && *pane.Log
	if pane.Scale != nil && knownScale(*pane.Scale) {
		v.Scale = *pane.Scale
	}
	v.Inverted = pane.Inverted != nil && *pane.Inverted
	v.Indicators = cloneIndicators(pane.Indicators)
	v.Compares = slices.Clone(pane.Compare)
	if o := pane.CompareOpts; o != nil {
		v.CompareOpts = map[string]state.CompareOpt{}
		for _, k := range o.Keys() {
			c, _ := o.Get(k)
			v.CompareOpts[k] = c
		}
	}
	if h := pane.Heights; h != nil && h.ByOwner != nil {
		v.Heights = map[string]float64{}
		for _, k := range h.ByOwner.Keys() {
			v.Heights[k], _ = h.ByOwner.Get(k)
		}
	} else if h != nil {
		v.HeightsList = slices.Clone(h.List)
	}
	if pane.Look != nil {
		v.Look = *pane.Look
	}
	if pane.SyncGroup != nil {
		v.SyncGroup = *pane.SyncGroup
	}
	v.ChartDrawings = slices.Clone(pane.Drawings)
	return v
}

// setPane puts what the view shows of a pane into v.
func (v *view) setPane(p slotView) {
	v.Pane, v.Symbol, v.TF, v.TypeID, v.Type = p.Pane, p.Symbol, p.TF, p.TypeID, p.Type
	v.Log, v.Scale, v.Inverted, v.Indicators = p.Log, p.Scale, p.Inverted, p.Indicators
	v.Heights, v.HeightsList = p.Heights, p.HeightsList
	v.Compares, v.CompareOpts = p.Compares, p.CompareOpts
	v.SyncGroup = p.SyncGroup
	v.paneLook = p.Look
	if v.hasLookBase {
		v.applyPaneLook()
	}
}

// watchList is one watchlist of the view.
type watchList struct {
	Name    string
	Symbols []string
}

// newState is whether st has nothing of a chart saved, as a new install's: no panes and no drawings.
func newState(st *state.State) bool {
	return st.Panes == nil && !st.HasLayouts() && (st.Drawings == nil || st.Drawings.Len() == 0)
}

// viewOf is the view of s with layout id's active pane in it (layouts.OpenOf: "" is the open layout). It
// shares nothing with s, so it may be kept after State.View returns.
//
// The pane is panes[active] of the layout's working copy, or panes[0] when active is missing or out of range.
// A type the desktop doesn't know shows candles.
func viewOf(s *state.State, id string) view {
	v := view{
		Symbol: defaultSymbol, TF: defaultTf, Type: chart.Candles,
		Theme: defaultTheme, Volume: true, Bars: defaultBars,
		VertGrid: true, HorzGrid: true,
		// A new state is in UTC, as a new chart on TradingView (30.12); one with charts and no zone saved keeps
		// the local time, as before and as today's browser version reads it. The first save writes it (update).
		UTC:          newState(s),
		MarginTop:    int(math.Round(chart.DefaultMargins.Top * 100)),
		MarginBottom: int(math.Round(chart.DefaultMargins.Bottom * 100)),
	}
	if o := layouts.OpenOf(s, id); len(o.Panes) > 0 {
		v.setPane(slotViewOf(o.Panes, o.Active))
	}
	if st := s.Settings; st != nil {
		if st.Theme != nil {
			if _, ok := theme.ByName(*st.Theme); ok {
				v.Theme = *st.Theme
			}
		}
		if st.Volume != nil {
			v.Volume = *st.Volume
		}
		if st.Bars != nil {
			v.Bars = min(max(*st.Bars, minBars), series.MaxBars)
		}
		v.Keep = st.StayInDrawMode != nil && *st.StayInDrawMode
		v.ExtendedHours = st.ExtendedHours != nil && *st.ExtendedHours
		v.Adjust = st.Adjust != nil && *st.Adjust
	}
	v.settingsLook, v.hasLookBase = settingsLookOf(s), true
	v.applyPaneLook()
	v.Favourites, v.HasFavourites = favouritesOf(s.Settings)
	lists := watch.Lists(s) // a copy
	for _, name := range watch.Order(lists.Keys()) {
		syms, _ := lists.Get(name)
		v.Lists = append(v.Lists, watchList{name, syms})
	}
	v.ActiveList = activeList(s, lists)
	v.ShowAll = s.WatchlistShowAll != nil && *s.WatchlistShowAll
	v.Flags = wlCloneFlags(s.WatchlistFlags)
	return v
}

// cloneIndicators is a copy of is that shares nothing with it, every key of each entry kept.
func cloneIndicators(is []state.Indicator) []state.Indicator { return state.CloneIndicators(is) }

// update changes the state with fn and shows the change at once. What else is subscribed hears of it
// as of any change.
//
// A symbol that the data resolved to another id goes as that id (resolved), so that the window's own write
// brings the state up to date.
func (s *Shell) update(fn func(st *state.State)) {
	s.cfg.State.Update(Origin, func(st *state.State) {
		// A state without a zone gets the one on screen at its first save, so that today's browser version, which
		// reads an absent settings.utc as the local time, shows the same from then on.
		unset := st.Settings == nil || st.Settings.UTC == nil
		var before []byte
		var baseUTC bool
		if unset {
			before, _ = st.Marshal()
			// The zone the charts without a look of their own have, as the state says it before this edit: never
			// what a dialog previews on screen.
			baseUTC = settingsLookOf(st).UTC
		}
		bound := s.layoutID
		fn(st)
		s.writeResolved(st)
		if s.rp.symbolWrite && s.layoutID == bound && !s.book.left {
			s.replayInUpdate(st) // a symbol changed on a chart that replays ends the replay in this same update
		}
		if unset && (st.Settings == nil || st.Settings.UTC == nil) {
			if after, _ := st.Marshal(); !bytes.Equal(before, after) {
				utc := baseUTC
				if st.Settings == nil {
					st.Settings = &state.Settings{}
				}
				st.Settings.UTC = &utc
			}
		}
	})
	s.own = true
	s.sync()
	s.own = false
}

// change changes the pane of the chart the shell works on with fn: the active chart's, or the one within
// runs for. Otherwise only what fn sets is written: the defaults the view fills in stay out of the file.
// When the state has no panes key, panes[0] is first the new chart's (defaultPane), as the browser writes a
// whole pane on its first save; when it has an empty list, panes[0] starts empty, which both read as the
// default chart without indicators. A chart of the grid beyond the panes the state has gets empty ones up to
// its own.
//
// The pane is in the working copy of the shell's layout (layouts.Edit), which a state without layouts gets
// first: decision 1's migration. The store derives the mirror after.
func (s *Shell) change(fn func(st *state.State, p *state.Pane)) {
	s.update(func(st *state.State) {
		p := s.shown.Pane
		if !s.slot.viewed { // before the first sync: the active chart of the layout
			p = gridViewOf(st, s.layoutID).Active
		}
		s.editPane(st, p, func(pane *state.Pane) { fn(st, pane) })
	})
}

// editPane changes pane p of the shell's layout's working copy with fn, in an update: the layout's panes
// are made as change says when it has none, and padded with empty ones up to p. A shell that had no layout
// yet is bound to the one the edit made.
func (s *Shell) editPane(st *state.State, p int, fn func(pane *state.Pane)) {
	id := layouts.Edit(st, s.layoutID, s.cfg.Now(), func(l *state.Layout) {
		switch {
		case l.Panes == nil:
			l.Panes = []state.Pane{defaultPane()}
		case len(l.Panes) == 0:
			l.Panes = []state.Pane{{}}
		}
		for len(l.Panes) <= p {
			l.Panes = append(l.Panes, state.Pane{})
		}
		fn(&l.Panes[p])
		pruneCompareOpts(&l.Panes[p])
	})
	s.boundOrDropped(id)
}

// paneIn is pane p of layout id's working copy in st, for reading only: nil when it has none. id "" or one
// that names no layout is the open one, and a state without layouts has its panes at the top level.
func paneIn(st *state.State, id string, p int) *state.Pane {
	panes := st.Panes
	if st.HasLayouts() {
		l, ok := st.Layouts.Get(id)
		if !ok {
			if id != "" {
				return nil // a layout that is gone has no pane: its window must not read, or edit, another's
			}
			open, _ := st.OpenLayoutID()
			l, _ = st.Layouts.Get(open)
		}
		panes = l.Working().Panes
	}
	if p < 0 || p >= len(panes) {
		return nil
	}
	return &panes[p]
}

// writeResolved writes, in an update, the id that the data resolved a chart's symbol to where the shell's
// layout still has the symbol as it was asked for, so that the window's own write brings the state up to
// date.
func (s *Shell) writeResolved(st *state.State) {
	for _, sl := range s.slots {
		p, asked := sl.shown.Pane, sl.resolved.asked
		if !sl.viewed || asked == "" {
			continue
		}
		got := sl.resolved.got
		if st.HasLayouts() {
			// A correction, not an edit: the saved copy and a draft get it, no draft is started and the
			// layout's "updated" stays, so that a launch or an opening leaves nothing unsaved.
			layouts.Normalize(st, boundLayout(st, s.layoutID), func(l *state.Layout) {
				if p < len(l.Panes) && l.Panes[p].Symbol != nil && *l.Panes[p].Symbol == asked {
					l.Panes[p].Symbol = &got
				}
			})
			continue
		}
		if p < len(st.Panes) && st.Panes[p].Symbol != nil && *st.Panes[p].Symbol == asked {
			st.Panes[p].Symbol = &got
		}
	}
}

// activeView is the view of st with its active chart's pane in it, as the window shows it: the grid's
// active chart of layout id, which for a grid of fewer charts than the layout's active one is its last.
func activeView(st *state.State, id string) view {
	v := viewOf(st, id)
	g := gridViewOf(st, id)
	v.setPane(g.Panes[g.Active])
	return v
}

// setSymbol shows sym on the chart. As the browser does, it also takes sym out of the pane's compare
// symbols. Choosing the symbol on screen again does nothing, as on TradingView, unless its last load
// failed or brought no bars: then it is a retry.
func (s *Shell) setSymbol(sym string) { s.syncSymbol(sym) }

// putSymbol makes sym the pane's symbol, and takes it out of its compare symbols and their options.
func putSymbol(p *state.Pane, sym string) {
	p.Symbol = &sym
	if p.Compare != nil {
		p.Compare = slices.DeleteFunc(p.Compare, func(c string) bool { return c == sym })
	}
	if p.CompareOpts != nil {
		p.CompareOpts.Delete(sym)
	}
}

// setTf shows the chart on timeframe tf. The timeframe on screen again is a retry when its load failed
// or brought no bars, and does nothing otherwise.
func (s *Shell) setTf(tf string) { s.syncInterval(tf) }

// Reconnected says that the page's server answers again after it was away: its event stream opened again. A chart
// whose load failed meanwhile is loaded again in the next frame, which it asks for, and the data sources are asked
// how they are. It may be called on any goroutine. The desktop app has no server between it and its data, and
// doesn't call it.
func (s *Shell) Reconnected() {
	s.reconnected.Store(true)
	s.cfg.Wake()
}

// takeReconnected does what Reconnected asked for.
func (s *Shell) takeReconnected() {
	if !s.reconnected.Swap(false) || !s.synced {
		return
	}
	s.forEachSlot(func(*slot) {
		if s.loadErr != nil {
			s.retry()
		}
		s.retryCompares()
	})
	s.checkSources()
}

// retry loads the chart on screen again when its last load failed or brought no bars and none is in
// flight.
func (s *Shell) retry() {
	if s.emptyLoad && !s.loadComing() {
		s.load(s.shown.Symbol, s.shown.TF, s.shown.Bars)
	}
}

// setType shows the chart as type t.
func (s *Shell) setType(t chart.Type) {
	id := t.ID()
	s.change(func(_ *state.State, p *state.Pane) { p.Type = &id })
}

// setTheme switches the window to the theme called name, "dark" or "light".
func (s *Shell) setTheme(name string) {
	s.update(func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.Theme = &name
	})
}

// stateChanged is what the shell's subscription to the state does: when a key the view reads changed, it
// marks the view as out of date and asks for a frame, which syncs it. It can run on any goroutine.
func (s *Shell) stateChanged(c state.Change) {
	if slices.Contains(c.Keys, "strategies") {
		s.stratsVer.Add(1)
		s.cfg.Wake()
	}
	if !slices.ContainsFunc(c.Keys, viewKey) {
		return
	}
	s.dirty.Store(true)
	s.cfg.Wake()
}

// viewKey is whether viewOf reads the top-level key.
func viewKey(key string) bool {
	switch key {
	case "panes", "active", "settings", "watchlists", "activeWatchlist", "watchlistShowAll", "watchlistFlags", "drawings", "layout", "layouts", "layoutId":
		return true
	}
	return false
}

// sync shows what changed in the state since the last sync: the open layout's grid gets a slot for each of its
// charts, and in each chart a new symbol, timeframe, number of bars or time zone loads it again, the rest is
// applied to what is on screen. The loads it starts wait their turn in the queue, the active chart's first.
func (s *Shell) sync() {
	s.dirty.Store(false)
	s.syncs++
	var win view
	var g gridView
	s.cfg.State.View(func(st *state.State) {
		s.rebind(boundLayout(st, s.layoutID))
		win = viewOf(st, s.layoutID)
		win.Theme = s.withShownTheme(win.Theme)
		g = gridViewOf(st, s.layoutID)
		s.book.open = layouts.OpenOf(st, s.layoutID)
	})
	s.leaveLayout()
	s.tellAddress()
	s.setBarsSettings(win)
	oldTheme, first := s.slots[0].shown.Theme, !s.synced
	s.grid = g
	s.setSlots(g)
	views := make([]view, len(s.slots))
	for i, sl := range s.slots {
		v := win
		v.setPane(g.Panes[i])
		if v.Symbol == sl.resolved.asked && sl.resolved.asked != "" { // another window's, which it writes resolved itself
			v.Symbol = sl.resolved.got
		}
		views[i] = v
	}
	s.cfg.State.View(func(st *state.State) {
		for i := range views {
			views[i].Drawings, _, views[i].drawingsAs = s.readDrawings(st, views[i].Pane, views[i].Symbol)
		}
	})
	// The text box on the chart ends before the chart shows another symbol, interval or type, its text written
	// to its own symbol; the state then has it, and a sync of its own after.
	if cur, v := s.cur(), views[s.active]; cur.viewed && (s.text.open || s.text.left != nil) &&
		(v.Symbol != cur.shown.Symbol || v.TF != cur.shown.TF || v.Type != cur.shown.Type) {
		s.within(cur, s.endTextForView)
		s.sync()
		return
	}
	if d := &s.chartSettings; d.previewing {
		for i, sl := range s.slots {
			if sl == d.slot {
				d.draft.preview(&views[i]) // what the Settings dialog has for its chart, until it closes
			}
		}
	}
	s.synced = true
	s.watchlist.stale = true // the lists, the active one or the chart's symbol may have changed
	if first || win.Theme != oldTheme {
		s.applyTheme(win.Theme)
	}
	s.queue.hold()
	for i, sl := range s.slots {
		s.within(sl, func() { s.syncSlot(views[i]) })
	}
	s.queue.release(s)
	s.syncReplay()
}

// syncSlot shows v on the chart the shell works on.
func (s *Shell) syncSlot(v view) {
	old, first := s.shown, !s.slot.viewed
	if first || v.Symbol != old.Symbol {
		s.chose = first || s.own
	}
	if !first {
		s.dropDrawingInProgress(v, old)
	}
	s.shown, s.slot.viewed = v, true
	s.wantHeights(v, first)
	s.showDrawings(&v)
	if first || v.Type != old.Type {
		s.chart.SetType(v.Type)
		s.studies.due = true
	}
	if first || !sameIndicators(v.Indicators, old.Indicators) {
		s.studies.due = true
	}
	if mode := v.mode(); (first || mode != old.mode()) && s.chart.Mode() != mode {
		s.chart.SetMode(mode)
	}
	if (first || v.Inverted != old.Inverted) && s.chart.Inverted() != v.Inverted {
		s.chart.SetInverted(v.Inverted)
	}
	if v.Volume {
		s.studies.volumeRow = false
	}
	s.chart.ShowVolume, s.chart.VolumeHidden = v.Volume, !v.Volume && s.studies.volumeRow
	s.applyLook(v)
	switch {
	case first || v.Symbol != old.Symbol || v.TF != old.TF || v.Bars != old.Bars:
		s.load(v.Symbol, v.TF, s.rangeBars(v.Symbol, v.TF, v.Bars))
	case s.asked.symbol == v.Symbol && s.asked.tf == v.TF && s.asked.opts != s.optsFor(v.Symbol, v.TF):
		s.reloadForOpts() // extended hours or ADJ changed what its bars are (extended.go)
	case v.UTC != old.UTC:
		s.showZone()
	}
	s.syncCompares(old, first)
	s.syncCompareOpts()
}

// showZone shows the chart in the time zone the view has now. The bars on screen get their times moved
// and stay as they are, with the view, the price scale and a range's mark, as tradingview.com's do when a
// zone is picked. A chart that is still loading, or has nothing, is loaded again in the new zone.
func (s *Shell) showZone() {
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 || s.loadComing() || s.loadErr != nil {
		s.load(s.shown.Symbol, s.shown.TF, s.rangeBars(s.shown.Symbol, s.shown.TF, s.shown.Bars))
		return
	}
	s.chart.SetShift(s.zoneShift(d))
}

// applyTheme gives the kit and the chart the theme called name. The kit's new theme keeps the window's
// host, so what is open stays open, and both keep their text weights.
func (s *Shell) applyTheme(name string) {
	tokens, ok := theme.ByName(name)
	if !ok {
		tokens = theme.Dark
	}
	s.cmds.dark.Store(tokens.Name == theme.Dark.Name) // the menu bar's check mark
	th := kit.NewTheme(tokens, s.shaper)
	if s.th != nil {
		th.SmallWeight = s.th.SmallWeight
	}
	th.Host = &s.host
	s.th = th
	for _, sl := range s.slots {
		ct := chart.ThemeFor(tokens)
		ct.SmallWeight = sl.chart.Theme.SmallWeight
		sl.chart.Theme = ct
	}
}
