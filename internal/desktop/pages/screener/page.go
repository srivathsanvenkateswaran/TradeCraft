package screener

import (
	"context"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
	"tradecraft/internal/series"
)

// scrChunk is how many rows the table asks for at a time, and scrAhead how near the end of the rows it
// has the view may come before the next ones are asked for.
const (
	scrChunk = 100
	scrAhead = 30
)

// scrRefresh is how old the rows in view get before they are asked for again: the host keeps a market's
// rows a minute. A page that isn't laid out asks nothing.
const scrRefresh = time.Minute

// The names on the page. "Stock Screener", "ETF Screener", the heatmaps' names, "Overview", "Save",
// "Manual setup" and "Reset" are tradingview.com's (32.5, 32.9, 32.10); the rest, and every sentence,
// are ours.
const (
	manualName  = "Manual setup"
	resetName   = "Reset"
	editName    = "Edit as JSON…"
	applyName   = "Apply"
	cancelName  = "Cancel"
	clearName   = "Clear filters"
	retryName   = "Try again"
	refreshName = "Refresh"
	filtersName = "Filters"
	saveName    = "Save"
	saveAsName  = "Save screen as…"
	renameName  = "Rename…"
	deleteName  = "Delete screen"

	noMatchText = "No symbol matches these filters."
	noRowsText  = "This market has no symbols now."
	loadingText = "Loading…"
)

// scrKind is one of the screeners: its address, its name and its market.
type scrKind struct{ addr, title, market string }

var scrKinds = []scrKind{
	{"/screener/", "Stock Screener", mktUS},
	{"/screener/etf/", "ETF Screener", mktETF},
	{"/screener/crypto-pairs/", "Crypto Pairs Screener", mktCrypto},
}

// The heatmaps, for the screener's menu: their pages are package heatmap's.
var scrHeatmaps = []struct{ addr, title string }{
	{"/heatmap/stock/", "Stock Heatmap"},
	{"/heatmap/crypto/", "Crypto Coins Heatmap"},
}

// scrStockMarkets is the stock screener's market switch.
var scrStockMarkets = []struct{ id, name string }{{mktUS, "US"}, {mktIndia, "India"}}

// Options is what a host of the page may set beside its Env.
type Options struct {
	// Compact is the screener in the overlay panel: the column sets are one dropdown, and the screen's
	// name is smaller (32.5).
	Compact bool
	// Current is the symbol whose row is marked: the active chart's, in the overlay. Nil marks none.
	Current func() string
	// Focus is the window's focus set, for the dialogs' fields; nil is the page's own.
	Focus *kit.FocusSet
	// Settings opens Settings › Data on a provider's row, for the link under a line that says a key
	// would fill what is missing. Nil leaves the link out.
	Settings func(provider string)
}

func init() {
	pages.Register("/screener/", func(env pages.Env, addr string) pages.Page { return New(env, addr, Options{}) })
}

// scrDialog is what the page's one dialog is for.
type scrDialog uint8

const (
	dlgManual scrDialog = iota // a pill's Manual setup
	dlgCustom                  // the custom condition's JSON
	dlgSaveAs
	dlgRename
)

// scrMenu is a menu with what a pick of each row does.
type scrMenu struct {
	kit.Menu
	acts []func()
}

func (m *scrMenu) reset() { m.Items, m.acts = m.Items[:0], m.acts[:0] }

func (m *scrMenu) add(it kit.MenuItem, act func()) {
	m.Items, m.acts = append(m.Items, it), append(m.acts, act)
}

// picked runs what the picked row does.
func (m *scrMenu) picked(gtx layout.Context) {
	if i, ok := m.Picked(gtx); ok && i < len(m.acts) && m.acts[i] != nil {
		m.acts[i]()
	}
}

// page is a screener's page.
type page struct {
	env  pages.Env
	opt  Options
	kind scrKind

	scr  screen // what is shown and asked for
	base screen // as it was opened or last saved: Save shows while scr differs
	// lacking is the columns an answer came without though they were asked for: their pills aren't offered
	// and they aren't asked for again.
	lacking map[string]bool

	// The rows. An answer of a generation before gen is dropped. rows is as long as total once an answer
	// came; got says which chunks of it are here, asking which were asked for.
	gen      uint64
	started  bool
	loaded   bool
	total    int
	rows     []market.ScreenRow
	got      map[int]bool
	asking   map[int]bool
	columns  []market.Column
	fresh    series.Freshness
	missing  *market.Missing
	err      string
	loadedAt time.Time // when the rows that are shown came
	askedAt  time.Time // when they were last asked for again

	mu     sync.Mutex
	inbox  []func()
	ctx    context.Context
	cancel context.CancelFunc
	spawn  func(fn func()) // a goroutine; the tests' runs fn at once

	table       kit.Table
	tableRect   image.Rectangle // of the last Layout
	headers     map[string]*kit.Area
	kindBtn     kit.Area
	kindMenu    scrMenu
	nameBtn     kit.Area
	nameMenu    scrMenu
	save        kit.Button
	marketSel   kit.Select
	pills       map[string]*kit.Area
	pillMenu    scrMenu
	tabs        map[string]*kit.Area
	tabSel      kit.Select
	filtersBtn  kit.Area
	filtersOpen bool // the overlay shows its pills
	refreshBtn  kit.Button
	clear       kit.Button
	retry       kit.Button
	keyLink     kit.Button
	missingView pages.MissingView

	dlg       kit.Dialog
	dlgKind   scrDialog
	dlgDef    filterDef
	dlgOp     kit.Select
	dlgA      kit.TextField
	dlgB      kit.TextField
	dlgText   kit.TextField
	dlgErr    string
	dlgApply  kit.Button
	dlgCancel kit.Button
	dlgFocus  bool // the dialog's first field takes the focus in its next frame
	dlgSubmit bool // Enter in a field of the dialog
	ownFocus  kit.FocusSet
}

// New is the screener's page at addr, nil for an address under /screener/ that no screener has.
func New(env pages.Env, addr string, opt Options) pages.Page {
	addr = pages.Clean(addr)
	for _, k := range scrKinds {
		if k.addr == addr {
			p := &page{env: env, opt: opt, kind: k, scr: defaultScreen(k.market)}
			p.base = p.scr.clone()
			p.ctx, p.cancel = context.WithCancel(context.Background())
			p.spawn = func(fn func()) { go fn() }
			p.save = kit.Button{Label: saveName, Size: kit.Compact}
			p.refreshBtn = kit.Button{Kind: kit.Bar, Icon: icons.Reset, Tip: kit.Tip{Name: refreshName}}
			p.clear = kit.Button{Label: clearName}
			p.retry = kit.Button{Label: retryName}
			p.dlgApply = kit.Button{Label: applyName, Kind: kit.Primary}
			p.dlgCancel = kit.Button{Label: cancelName}
			p.dlgText.Lines = true
			p.dlg = kit.Dialog{Body: p.dialogBody, Foot: []*kit.Button{&p.dlgCancel, &p.dlgApply}, Default: &p.dlgApply}
			p.pillMenu.MinWidth = 320 // a pill's card (32.9)
			p.kindMenu.MinWidth, p.nameMenu.MinWidth = 220, 240
			return p
		}
	}
	return nil
}

func (p *page) Title() string { return p.kind.title }
func (p *page) Addr() string  { return p.kind.addr }

// Close ends what the page waits for.
func (p *page) Close() {
	p.cancel()
	p.mu.Lock()
	p.inbox = nil
	p.mu.Unlock()
}

// scrEdits is the Edit menu's commands as the kit's fields take them.
var scrEdits = map[pages.EditOp]kit.EditCommand{
	pages.EditUndo: kit.EditUndo, pages.EditRedo: kit.EditRedo, pages.EditCut: kit.EditCut,
	pages.EditCopy: kit.EditCopy, pages.EditPaste: kit.EditPaste, pages.EditSelectAll: kit.EditSelectAll,
}

// CanEdit is whether the Edit menu's command would do something: while a field of one of the page's
// dialogs has the keyboard. On the desktop the menu bar has those keys, and they come to the page this way.
func (p *page) CanEdit(op pages.EditOp) bool {
	_, ok := scrEdits[op]
	return ok && p.focus().HasField() // as of the last frame's end: the page itself is laid out without events under its dialog
}

// Edit does the command in the field that has the keyboard.
func (p *page) Edit(gtx layout.Context, op pages.EditOp) {
	if c, ok := scrEdits[op]; ok {
		p.focus().Do(gtx, c)
	}
}

func (p *page) host() *kit.Host { return p.env.Theme.Host }

func (p *page) focus() *kit.FocusSet {
	if p.opt.Focus != nil {
		return p.opt.Focus
	}
	return &p.ownFocus
}

func (p *page) now() time.Time {
	if p.env.Now != nil {
		return p.env.Now()
	}
	return time.Now()
}

// post leaves fn for the page's next frame, and asks for it. It is called on any goroutine.
func (p *page) post(fn func()) {
	p.mu.Lock()
	p.inbox = append(p.inbox, fn)
	p.mu.Unlock()
	if p.env.Wake != nil {
		p.env.Wake()
	}
}

// take runs what was posted.
func (p *page) take() {
	p.mu.Lock()
	in := p.inbox
	p.inbox = nil
	p.mu.Unlock()
	for _, fn := range in {
		fn()
	}
}

// reload asks for the screen's rows from the top: after a change of what is asked for.
func (p *page) reload() {
	p.gen++
	p.loaded, p.total, p.rows, p.err, p.missing = false, 0, nil, "", nil
	p.got, p.asking = map[int]bool{}, map[int]bool{}
	p.table.ScrollTo(0)
	if p.env.Market == nil {
		p.loaded = true
		p.missing = &market.Missing{What: "The screener", Why: "This program has no market data for it."}
		return
	}
	p.ask(0)
}

// refresh asks again for the rows in view, and keeps what is shown until they come.
func (p *page) refresh() {
	if p.env.Market == nil {
		return
	}
	// What one answer left out is asked for again: the source that answered may have been a fallback.
	p.lacking = nil
	if !p.loaded || p.total == 0 {
		p.reload()
		return
	}
	p.gen++
	p.got, p.asking = map[int]bool{}, map[int]bool{}
	p.askedAt = p.now() // asked now: not again until it is due, whatever comes of it
	// Only the chunks in view are asked for: the rows of the others go, and are asked for when they come
	// into view, so that no symbol is listed twice, or not at all, by chunks from either side of a change.
	first, end := p.table.InView()
	if from, to := max(first, 0)/scrChunk*scrChunk, ((min(end+scrAhead, p.total)-1)/scrChunk+1)*scrChunk; from < to {
		clear(p.rows[:min(from, len(p.rows))])
		clear(p.rows[min(to, len(p.rows)):])
	}
	p.wanted(first, end)
}

// allIn is whether every row of the screen is in memory.
func (p *page) allIn() bool {
	if !p.loaded || len(p.rows) != p.total {
		return false
	}
	for c := 0; c*scrChunk < p.total; c++ {
		if !p.got[c] {
			return false
		}
	}
	return true
}

// wanted asks for the chunks of the rows from first to before end, and for the next one when the view is
// near the end of what is here.
func (p *page) wanted(first, end int) {
	if !p.loaded || p.total == 0 || end <= first {
		return
	}
	for c := max(first, 0) / scrChunk; c <= (min(end+scrAhead, p.total)-1)/scrChunk; c++ {
		p.ask(c)
	}
}

// ask asks the market for chunk c of the rows, once.
func (p *page) ask(c int) {
	if c < 0 || p.got[c] || p.asking[c] || p.env.Market == nil || p.loaded && c*scrChunk >= p.total {
		return
	}
	p.asking[c] = true
	q := p.scr.query(c*scrChunk, scrChunk)
	q.Columns = slices.DeleteFunc(q.Columns, func(id string) bool { return p.lacking[id] })
	// A filter is always asked for: without its column the source says so, rather than rows it didn't filter.
	if p.lacking[q.Sort] {
		q.Sort, q.Desc = "", false
	}
	gen, src, ctx := p.gen, p.env.Market, p.ctx
	p.spawn(func() {
		pg, err := src.Screen(ctx, q)
		if ctx.Err() != nil {
			return
		}
		p.post(func() { p.answer(gen, c, q, pg, err) })
	})
}

// answer takes the market's answer for chunk c of generation gen.
func (p *page) answer(gen uint64, c int, q market.ScreenQuery, pg market.ScreenPage, err error) {
	if gen != p.gen {
		return
	}
	delete(p.asking, c)
	if err != nil {
		// Rows that are shown stay; a first load that failed says so in the table's place.
		if !p.loaded || p.total == 0 {
			p.loaded, p.err = true, "The screener couldn't be loaded: "+err.Error()
		}
		p.got[c] = true // not asked for again in every frame: the next refresh asks
		return
	}
	p.err, p.loaded, p.loadedAt = "", true, p.now()
	p.fresh, p.missing = pg.Fresh, pg.Missing
	if len(pg.Columns) > 0 || c == 0 {
		p.columns = pg.Columns
	}
	p.total = max(pg.Total, 0)
	if len(p.rows) != p.total {
		rows := make([]market.ScreenRow, p.total)
		copy(rows, p.rows)
		p.rows = rows
	}
	if at := c * scrChunk; at < p.total {
		copy(p.rows[at:], pg.Rows)
		// A chunk that came short of what the total says leaves its rest for another request.
		if len(pg.Rows) >= min(scrChunk, p.total-at) {
			p.got[c] = true
		}
	}
	// What the source left out of the columns it was asked for, it doesn't fill.
	if len(pg.Rows) > 0 {
		for _, id := range q.Columns {
			if !slices.ContainsFunc(pg.Columns, func(col market.Column) bool { return col.ID == id }) {
				if p.lacking == nil {
					p.lacking = map[string]bool{}
				}
				p.lacking[id] = true
			}
		}
	}
}

// show makes s the screen that is shown, as it was opened.
func (p *page) show(s screen) {
	p.scr = s.clone()
	p.base = s.clone()
	p.reload()
}

// setMarket switches the stock screener's market, on the market's default screen.
func (p *page) setMarket(mkt string) {
	if mkt == p.scr.Market {
		return
	}
	p.lacking = nil
	p.show(defaultScreen(mkt))
}

// setFilter puts f on its pill: in the place of the pill's filter, or as a new one.
func (p *page) setFilter(column string, f market.ScreenFilter) {
	if i, ok := p.scr.filterAt(column); ok {
		p.scr.setFilter(i, f)
	} else {
		p.scr.addFilter(f)
	}
	p.reload()
}

// sortBy is a click on a column's title: the largest first, a text from A, and the reverse at the next
// click. With every row here they are put in order here; otherwise the source is asked.
func (p *page) sortBy(c market.Column) {
	if p.scr.Sort == c.ID {
		p.scr.Desc = !p.scr.Desc
	} else {
		p.scr.Sort, p.scr.Desc = c.ID, c.Kind != "text"
	}
	if p.allIn() && p.total > 0 {
		scrSortRows(p.rows, c.ID, p.scr.Desc, c.Kind == "text")
		p.table.ScrollTo(0)
		return
	}
	p.reload()
}

// saveNow saves the screen under its id, in one update.
func (p *page) saveNow() {
	p.scr = scrSave(p.env.View, p.env.Update, p.scr, p.now())
	p.base = p.scr.clone()
}

// shownFilters is how many filters the page shows.
func (p *page) shownFilters() int {
	n := 0
	for _, f := range p.scr.Filters {
		if p.scr.usable(f) {
			n++
		}
	}
	return n
}

// sectors is the sectors of the rows that are here, for the Sector pill's menu.
func (p *page) sectors() []string {
	var out []string
	for i := range p.rows {
		if s := p.rows[i].Texts["sector"]; s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	slices.Sort(out)
	return out
}

// openDialog opens the page's dialog for kind.
func (p *page) openDialog(kind scrDialog, title string) {
	p.dlgKind, p.dlg.Title, p.dlgErr, p.dlgFocus, p.dlgSubmit = kind, title, "", true, false
	p.dlg.Width = 0
	p.dlgApply.Label = applyName
	if kind == dlgSaveAs || kind == dlgRename {
		p.dlgApply.Label = saveName
	}
	if kind == dlgCustom {
		p.dlg.Width = 520
	}
	p.dlg.Open(p.host(), nil)
}

// The operators as Manual setup's select names them (P).
var scrOpNames = map[string]string{">": "Above", ">=": "Above or equal", "<": "Below", "<=": "Below or equal", "between": "Between", "is": "Is"}

// openManual opens Manual setup for the pill, on its filter when it has one.
func (p *page) openManual(d filterDef) {
	p.dlgDef = d
	p.dlgOp.Options = p.dlgOp.Options[:0]
	for _, o := range d.Ops {
		p.dlgOp.Options = append(p.dlgOp.Options, scrOpNames[o])
	}
	p.dlgOp.Value = 0
	p.dlgA.SetText("")
	p.dlgB.SetText("")
	if i, ok := p.scr.filterAt(d.Column); ok {
		f := p.scr.Filters[i]
		if at := slices.Index(d.Ops, f.Op); at >= 0 {
			p.dlgOp.Value = at
		}
		if d.Kind == "text" {
			p.dlgA.SetText(f.Text)
		} else {
			p.dlgA.SetText(scrFilterNumber(d.Kind, f.Value))
			if f.Op == "between" {
				p.dlgB.SetText(scrFilterNumber(d.Kind, f.Value2))
			}
		}
	}
	p.openDialog(dlgManual, d.Name)
}

// applyDialog is the dialog's main button, or Enter in one of its fields.
func (p *page) applyDialog() {
	switch p.dlgKind {
	case dlgManual:
		op := ""
		if v := p.dlgOp.Value; v >= 0 && v < len(p.dlgDef.Ops) {
			op = p.dlgDef.Ops[v]
		}
		f, err := p.dlgDef.manual(op, p.dlgA.Text(), p.dlgB.Text())
		if err != nil {
			p.dlgErr = err.Error()
			return
		}
		p.dlg.Close(p.host())
		p.setFilter(p.dlgDef.Column, f)
	case dlgCustom:
		f, err := scrCustomFilter(p.dlgText.Text())
		if err != nil {
			p.dlgErr = err.Error()
			return
		}
		p.dlg.Close(p.host())
		p.setFilter("", f)
	case dlgSaveAs, dlgRename:
		name := strings.TrimSpace(p.dlgA.Text())
		if name == "" {
			p.dlgErr = "Give the screen a name."
			return
		}
		p.dlg.Close(p.host())
		if p.dlgKind == dlgSaveAs {
			p.scr.ID = "" // a screen of its own, beside the one it came from
		}
		p.scr.Name = name
		p.saveNow()
	}
}

// dialogBody draws the dialog's fields.
func (p *page) dialogBody(gtx layout.Context) layout.Dimensions {
	th, fs := p.env.Theme, p.focus()
	dp := gtx.Dp
	width := gtx.Constraints.Max.X
	y := 0
	row := func(w layout.Widget) {
		t := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(width, 1<<16)}
		y += w(g).Size.Y
		t.Pop()
	}
	field := func(f *kit.TextField, placeholder string, focus bool) {
		f.Placeholder = placeholder
		if focus && p.dlgFocus {
			f.Focus(gtx)
			p.dlgFocus = false
		}
		if _, ok := f.Submitted(gtx); ok {
			p.dlgSubmit = true
			gtx.Execute(op.InvalidateCmd{})
		}
		row(func(g layout.Context) layout.Dimensions { return f.Layout(g, th, fs) })
	}
	switch p.dlgKind {
	case dlgManual:
		p.dlgOp.Kind = kit.Plain
		row(func(g layout.Context) layout.Dimensions { return p.dlgOp.Layout(g, th) })
		y += dp(12)
		between := p.dlgOp.Value >= 0 && p.dlgOp.Value < len(p.dlgDef.Ops) && p.dlgDef.Ops[p.dlgOp.Value] == "between"
		hint := "A number: 10B, 1.5M, 250"
		if p.dlgDef.Kind == "text" {
			hint = p.dlgDef.Name
		} else if p.dlgDef.Kind == "percent" || p.dlgDef.Kind == "rating" || p.dlgDef.Kind == "price" {
			hint = "A number"
		}
		field(&p.dlgA, hint, true)
		if between {
			y += dp(4)
			row(func(g layout.Context) layout.Dimensions { return th.Label(g, "and", kit.Small, th.Muted) })
			y += dp(4)
			field(&p.dlgB, hint, false)
		}
	case dlgCustom:
		row(func(g layout.Context) layout.Dimensions {
			return th.Wrapped(g, "The rule builder's format, as the strategy tester's: every rule must hold on a symbol's last daily bar.", kit.Small, th.Muted)
		})
		y += dp(8)
		// The field of several lines has no line of its own: a box around it, at least six lines high.
		pad, least := dp(10), dp(120)
		top := y
		t := op.Offset(image.Pt(pad, y+pad)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Min: image.Pt(width-2*pad, 0), Max: image.Pt(width-2*pad, 1<<16)}
		if p.dlgFocus {
			p.dlgText.Focus(gtx)
			p.dlgFocus = false
		}
		p.dlgText.Placeholder = `{"indicators": {"rsi": {"id": "rsi"}}, "rules": [{"left": "rsi", "op": "<", "right": 30}]}`
		d := p.dlgText.Layout(g, th, fs)
		t.Pop()
		y += max(d.Size.Y+2*pad, least)
		kit.Border(gtx, image.Rect(0, top, width, y), dp(8), th.Border)
	case dlgSaveAs, dlgRename:
		field(&p.dlgA, "Screen name", true)
	}
	if p.dlgErr != "" {
		y += dp(8)
		row(func(g layout.Context) layout.Dimensions { return th.Wrapped(g, p.dlgErr, kit.Small, th.Down) })
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

// events reads what the pointer and the keys did since the last frame.
func (p *page) events(gtx layout.Context) {
	h := p.host()
	// The dialog.
	if p.dlgCancel.Clicked(gtx) {
		p.dlg.Close(h)
	}
	if p.dlgApply.Clicked(gtx) || p.dlgSubmit {
		p.dlgSubmit = false
		if p.dlg.IsOpen(h) {
			p.applyDialog()
		}
	}
	// Which screener.
	if p.kindBtn.Clicked(gtx) {
		if p.kindMenu.IsOpen(h) {
			p.kindMenu.Close(h)
		} else {
			m := &p.kindMenu
			m.reset()
			for _, k := range scrKinds {
				m.add(kit.MenuItem{Label: k.title, Picked: k == p.kind}, func() { p.goTo(k.addr) })
			}
			m.add(kit.MenuItem{}, nil)
			for _, hm := range scrHeatmaps {
				m.add(kit.MenuItem{Label: hm.title}, func() { p.goTo(hm.addr) })
			}
			m.Open(h, &p.kindBtn.Button)
		}
	}
	p.kindMenu.picked(gtx)
	// The screen's menu.
	if p.nameBtn.Clicked(gtx) {
		if p.nameMenu.IsOpen(h) {
			p.nameMenu.Close(h)
		} else {
			p.openNameMenu()
		}
	}
	p.nameMenu.picked(gtx)
	if p.save.Clicked(gtx) {
		if p.scr.ID == "" {
			p.dlgA.SetText("")
			p.openDialog(dlgSaveAs, "Save screen")
		} else {
			p.saveNow()
		}
	}
	// The market.
	if p.marketSel.Changed(gtx) {
		if v := p.marketSel.Value; v >= 0 && v < len(scrStockMarkets) {
			p.setMarket(scrStockMarkets[v].id)
		}
	}
	// The overlay's Filters button shows and hides the pills.
	if p.filtersBtn.Clicked(gtx) {
		p.filtersOpen = !p.filtersOpen
	}
	// The pills.
	for _, d := range scrFiltersFor(p.scr.Market, p.lacking) {
		a := p.pillArea(d.Column)
		if !a.Clicked(gtx) {
			continue
		}
		if p.pillMenu.IsOpen(h) {
			p.pillMenu.Close(h)
			continue
		}
		p.openPillMenu(d, a)
	}
	p.pillMenu.picked(gtx)
	// The column sets.
	for _, t := range p.shownTabs() {
		if p.tabArea(t.ID).Clicked(gtx) && p.scr.shownTab() != t.ID {
			p.scr.setTab(t.ID)
			p.reload()
		}
	}
	if p.tabSel.Changed(gtx) {
		if tabs := p.shownTabs(); p.tabSel.Value >= 0 && p.tabSel.Value < len(tabs) {
			p.scr.setTab(tabs[p.tabSel.Value].ID)
			p.reload()
		}
	}
	if p.refreshBtn.Clicked(gtx) {
		p.refresh()
	}
	if p.clear.Clicked(gtx) {
		p.scr.clearFilters()
		p.reload()
	}
	if p.retry.Clicked(gtx) {
		p.reload()
	}
	if p.keyLink.Clicked(gtx) && p.opt.Settings != nil && p.missing != nil && p.missing.Provider != "" {
		p.opt.Settings(p.missing.Provider)
	}
	// The table: a sort, and a row.
	for _, c := range p.columns {
		if a := p.headers[c.ID]; a != nil && a.Clicked(gtx) {
			p.sortBy(c)
		}
	}
	for {
		i, ok := p.table.Clicked(gtx)
		if !ok {
			break
		}
		if i >= 0 && i < len(p.rows) && p.rows[i].Symbol != "" && p.env.Open != nil {
			p.env.Open(p.rows[i].Symbol)
		}
	}
}

// goTo leaves for another page.
func (p *page) goTo(addr string) {
	if p.env.Go != nil && addr != p.kind.addr {
		p.env.Go(addr)
	}
}

// openNameMenu opens the screen's menu: saving, renaming and deleting it, then the market's default
// screen and the saved ones.
func (p *page) openNameMenu() {
	m := &p.nameMenu
	m.reset()
	keeps := p.env.Update != nil
	if keeps {
		m.add(kit.MenuItem{Label: saveAsName}, func() {
			p.dlgA.SetText("")
			p.openDialog(dlgSaveAs, "Save screen")
		})
		if p.scr.ID != "" {
			m.add(kit.MenuItem{Label: renameName}, func() {
				p.dlgA.SetText(p.scr.Name)
				p.openDialog(dlgRename, "Rename screen")
			})
			m.add(kit.MenuItem{Label: deleteName}, func() {
				scrDelete(p.env.Update, p.scr.ID)
				p.show(defaultScreen(p.scr.Market))
			})
		}
		m.add(kit.MenuItem{}, nil)
	}
	def := defaultScreen(p.scr.Market)
	m.add(kit.MenuItem{Label: def.Name, Picked: p.scr.ID == ""}, func() { p.show(def) })
	for _, s := range scrSaved(p.env.View, p.scr.Market) {
		m.add(kit.MenuItem{Label: s.Name, Picked: s.ID == p.scr.ID}, func() { p.show(s) })
	}
	m.Open(p.host(), &p.nameBtn.Button)
}

// openPillMenu opens a pill's menu under it: the presets as two-line rows, Manual setup (or, for the
// custom condition, Edit as JSON), and Reset while the pill has a filter.
func (p *page) openPillMenu(d filterDef, from *kit.Area) {
	m := &p.pillMenu
	m.reset()
	at, has := p.scr.filterAt(d.Column)
	presets := d.Presets
	if d.Column == "sector" {
		for _, s := range p.sectors() {
			presets = append(presets, preset{Name: s, Filter: market.ScreenFilter{Column: "sector", Op: "is", Text: s}})
		}
	}
	for _, pr := range presets {
		picked := has && string(mustFilter(p.scr.Filters[at])) == string(mustFilter(pr.Filter))
		m.add(kit.MenuItem{Label: pr.Name, Detail: pr.Hint, Picked: picked}, func() { p.setFilter(d.Column, pr.Filter) })
	}
	if len(presets) > 0 {
		m.add(kit.MenuItem{}, nil)
	}
	if d.Column == "" {
		m.add(kit.MenuItem{Label: editName}, func() {
			text := ""
			if has {
				text = string(p.scr.Filters[at].Rules)
			}
			p.dlgText.SetText(text)
			p.openDialog(dlgCustom, customName)
		})
	} else {
		m.add(kit.MenuItem{Label: manualName}, func() { p.openManual(d) })
	}
	if has {
		m.add(kit.MenuItem{Label: resetName}, func() {
			if i, ok := p.scr.filterAt(d.Column); ok {
				p.scr.removeFilter(i)
				p.reload()
			}
		})
	}
	m.Open(p.host(), &from.Button)
}

// mustFilter is a filter as JSON, to compare two.
func mustFilter(f market.ScreenFilter) []byte {
	s := screen{Filters: []market.ScreenFilter{f}}
	return s.marshal()
}

func (p *page) pillArea(column string) *kit.Area {
	if p.pills == nil {
		p.pills = map[string]*kit.Area{}
	}
	a := p.pills[column]
	if a == nil {
		a = &kit.Area{}
		p.pills[column] = a
	}
	return a
}

func (p *page) tabArea(id string) *kit.Area {
	if p.tabs == nil {
		p.tabs = map[string]*kit.Area{}
	}
	a := p.tabs[id]
	if a == nil {
		a = &kit.Area{}
		p.tabs[id] = a
	}
	return a
}

// shownTabs is the market's column sets that have a column no answer came without.
func (p *page) shownTabs() []scrTab {
	var out []scrTab
	for _, t := range tabsOf(p.scr.Market) {
		if t.ID == tabOverview || slices.ContainsFunc(t.Columns[1:], func(id string) bool { return !p.lacking[id] }) {
			out = append(out, t)
		}
	}
	return out
}

// The head's lengths in dp. The pills' 34 with corners of 8 and 16 px text, the tabs' 34 with corners of
// 6 and the names' sizes are measured (32.5, 32.9); the paddings and the gaps between the rows are
// proposals (P).
const (
	scrPad      = 20 // left and right of the head
	scrTop      = 12
	scrKindH    = 28
	scrNameH    = 36
	scrPillH    = 34
	scrPillR    = 8
	scrPillPad  = 12
	scrPillGap  = 8
	scrTabR     = 6
	scrTabPad   = 12
	scrRowGap   = 12
	scrChevron  = 18
	scrFiltersW = 96 // the overlay's Filters button (32.5)
	scrBadge    = 14 // and its count
	scrNameSize = 24 // the screen's name on the page: 24px/28px 600
	scrNameCmp  = 20 // and in the overlay: 20px/24px 600
)

// textButton draws a clickable text with a chevron after it at at, and returns its size.
func (p *page) textButton(gtx layout.Context, a *kit.Area, at image.Point, height int, text layout.Widget) image.Point {
	th := p.env.Theme
	dp := gtx.Dp
	m := op.Record(gtx.Ops)
	d := text(gtx)
	call := m.Stop()
	size := image.Pt(d.Size.X+dp(2)+dp(scrChevron)+dp(4), height)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	if a.Hovered() || a.Open {
		kit.Fill(gtx, image.Rect(-dp(6), 0, size.X, size.Y), dp(6), th.Hover)
	}
	t := op.Offset(image.Pt(0, (height-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	c := op.Offset(image.Pt(d.Size.X+dp(2), (height-dp(scrChevron))/2)).Push(gtx.Ops)
	icons.ChevronDown.Draw(gtx, scrChevron, th.Text)
	c.Pop()
	a.Layout(gtx, th, size, 6)
	return size
}

// layoutHead draws the head from the page's top and returns its height.
func (p *page) layoutHead(gtx layout.Context, width int) int {
	th, h := p.env.Theme, p.host()
	dp := gtx.Dp
	pad := dp(scrPad)
	y := dp(scrTop)
	room := max(0, width-2*pad)

	// Which screener, with its menu.
	p.kindBtn.Label, p.kindBtn.Open = p.kind.title, p.kindMenu.IsOpen(h)
	p.textButton(gtx, &p.kindBtn, image.Pt(pad, y), dp(scrKindH), func(g layout.Context) layout.Dimensions {
		g.Constraints = layout.Constraints{Max: image.Pt(max(0, room-dp(scrChevron)-dp(8)), dp(scrKindH))}
		return th.Label(g, p.kind.title, kit.Roomy, th.Text)
	})
	y += dp(scrKindH)

	// The screen's name, with its menu, and Save while it has changes.
	size, lineH := unit.Sp(scrNameSize), dp(28)
	if p.opt.Compact {
		size, lineH = scrNameCmp, dp(24)
	}
	changed := p.env.Update != nil && !p.scr.same(p.base)
	saveW := 0
	if changed {
		saveW = dp(80)
	}
	p.nameBtn.Label, p.nameBtn.Open = p.scr.Name, p.nameMenu.IsOpen(h)
	ns := p.textButton(gtx, &p.nameBtn, image.Pt(pad, y), dp(scrNameH), func(g layout.Context) layout.Dimensions {
		g.Constraints = layout.Constraints{Max: image.Pt(max(0, room-dp(scrChevron)-dp(8)-saveW), lineH)}
		defer clip.Rect{Max: image.Pt(g.Constraints.Max.X, lineH)}.Push(g.Ops).Pop()
		d := th.Centred(g, p.scr.Name, size, font.SemiBold, lineH, th.Text)
		d.Size = image.Pt(min(d.Size.X, g.Constraints.Max.X), lineH)
		return d
	})
	if changed {
		t := op.Offset(image.Pt(pad+ns.X+dp(12), y+(dp(scrNameH)-dp(28))/2)).Push(gtx.Ops)
		p.save.Layout(gtx, th)
		t.Pop()
	}
	y += dp(scrNameH) + dp(8)

	if p.opt.Compact {
		// The overlay: Filters, the column sets' dropdown, and at the right the line and the refresh button
		// (32.5); the pills under them while Filters is on.
		x := p.layoutFiltersButton(gtx, image.Pt(pad, y)) + dp(scrPillGap)
		sel := &p.tabSel
		sel.Kind = kit.Plain
		sel.Options = sel.Options[:0]
		for i, t := range p.shownTabs() {
			sel.Options = append(sel.Options, t.Name)
			if t.ID == p.scr.shownTab() {
				sel.Value = i
			}
		}
		t := op.Offset(image.Pt(pad+x, y)).Push(gtx.Ops)
		x += sel.Layout(gtx, th).Size.X
		t.Pop()
		p.layoutLine(gtx, pad+x, y, width)
		y += dp(scrPillH) + dp(4)
		if p.filtersOpen {
			y = p.layoutPills(gtx, y+dp(4), width) + dp(4)
		}
	} else {
		// The page: the pills, then the column sets as tabs with the line and the refresh button at the right.
		y = p.layoutPills(gtx, y, width) + dp(scrRowGap)
		x := pad
		for _, tab := range p.shownTabs() {
			a := p.tabArea(tab.ID)
			a.Label = tab.Name
			on := tab.ID == p.scr.shownTab()
			st := kit.Roomy
			if on {
				st = kit.Heavy
			}
			lw := th.Measure(gtx, tab.Name, st)
			w := lw.X + 2*dp(scrTabPad)
			t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
			box := image.Rect(0, 0, w, dp(scrPillH))
			if on || a.Hovered() {
				kit.Fill(gtx, box, dp(scrTabR), th.Hover)
			}
			lt := op.Offset(image.Pt(dp(scrTabPad), (dp(scrPillH)-lw.Y)/2)).Push(gtx.Ops)
			th.Label(gtx, tab.Name, st, th.Text)
			lt.Pop()
			a.Layout(gtx, th, box.Max, scrTabR)
			t.Pop()
			x += w + dp(4)
		}
		p.layoutLine(gtx, x, y, width)
		y += dp(scrPillH) + dp(4)
	}

	// What the rows lack, when there are rows: one line, with the link to the key that would fill it.
	if m := p.missing; m != nil && p.total > 0 {
		y += dp(4)
		text := m.What
		if m.Why != "" {
			text += ": " + m.Why
		}
		linkW := 0
		if m.Provider != "" && p.opt.Settings != nil {
			p.keyLink.Kind, p.keyLink.Size, p.keyLink.Label = kit.Plain, kit.Compact, pages.KeyLink(m.Provider)
			mm := op.Record(gtx.Ops)
			d := p.keyLink.Layout(gtx, th)
			call := mm.Stop()
			linkW = d.Size.X + dp(12)
			t := op.Offset(image.Pt(width-pad-d.Size.X, y)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
		}
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(max(0, room-linkW), 1<<16)}
		t := op.Offset(image.Pt(pad, y+dp(4))).Push(gtx.Ops)
		d := th.Wrapped(lg, text, kit.Small, th.Muted)
		t.Pop()
		y += max(d.Size.Y+dp(8), dp(28))
	}
	return y
}

// layoutFiltersButton draws the overlay's Filters button at at and returns its width: 96 × 34 with corners
// of 8 and a line of 1, and the count of the screen's filters in a badge of 14 (32.5).
func (p *page) layoutFiltersButton(gtx layout.Context, at image.Point) int {
	th := p.env.Theme
	dp := gtx.Dp
	a := &p.filtersBtn
	a.Label, a.On = filtersName, p.filtersOpen
	size := image.Pt(dp(scrFiltersW), dp(scrPillH))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	box := image.Rectangle{Max: size}
	if a.Hovered() || p.filtersOpen {
		kit.Fill(gtx, box, dp(scrPillR), th.Hover)
	}
	kit.Border(gtx, box, dp(scrPillR), th.Border)
	n := p.shownFilters()
	ls := th.Measure(gtx, filtersName, kit.Roomy)
	badge := 0
	if n > 0 {
		badge = dp(scrBadge) + dp(6)
	}
	x := (size.X - ls.X - badge) / 2
	lt := op.Offset(image.Pt(x, (size.Y-ls.Y)/2)).Push(gtx.Ops)
	th.Label(gtx, filtersName, kit.Roomy, th.Text)
	lt.Pop()
	if n > 0 {
		r := image.Rect(0, 0, dp(scrBadge), dp(scrBadge)).Add(image.Pt(x+ls.X+dp(6), (size.Y-dp(scrBadge))/2))
		kit.Fill(gtx, r, dp(scrBadge)/2, th.ToggleOnBg)
		bg := gtx
		bg.Constraints = layout.Constraints{Max: r.Size()}
		m := op.Record(gtx.Ops)
		d := th.Centred(bg, strconv.Itoa(n), 10, font.Medium, r.Dy(), th.ToggleOnText)
		call := m.Stop()
		bt := op.Offset(r.Min.Add(image.Pt((r.Dx()-d.Size.X)/2, 0))).Push(gtx.Ops)
		call.Add(gtx.Ops)
		bt.Pop()
	}
	a.Layout(gtx, th, size, scrPillR)
	return size.X
}

// layoutPills draws the market switch and the pills from y down, on as many rows as they need, and returns
// where the last row ends.
func (p *page) layoutPills(gtx layout.Context, y, width int) int {
	th := p.env.Theme
	dp := gtx.Dp
	pad := dp(scrPad)
	room := max(0, width-2*pad)
	x := pad
	place := func(w int) image.Point {
		if x > pad && x+w > width-pad {
			x, y = pad, y+dp(scrPillH)+dp(scrPillGap)
		}
		at := image.Pt(x, y)
		x += w + dp(scrPillGap)
		return at
	}
	if p.kind.market == mktUS {
		sel := &p.marketSel
		sel.Kind = kit.Plain
		sel.Options = sel.Options[:0]
		for i, mk := range scrStockMarkets {
			sel.Options = append(sel.Options, mk.name)
			if mk.id == p.scr.Market {
				sel.Value = i
			}
		}
		m := op.Record(gtx.Ops)
		d := sel.Layout(gtx, th)
		call := m.Stop()
		t := op.Offset(place(d.Size.X)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
	}
	for _, d := range scrFiltersFor(p.scr.Market, p.lacking) {
		var f *market.ScreenFilter
		if i, ok := p.scr.filterAt(d.Column); ok {
			f = &p.scr.Filters[i]
		}
		label := scrPillText(d, f)
		a := p.pillArea(d.Column)
		a.Label = label
		col := th.Muted
		if f != nil {
			col = th.Text
		}
		lw := min(th.Measure(gtx, label, kit.Large).X, max(0, room-dp(scrPillPad)-dp(scrChevron)-dp(8)))
		w := dp(scrPillPad) + lw + dp(4) + dp(scrChevron) + dp(8)
		at := place(w)
		t := op.Offset(at).Push(gtx.Ops)
		box := image.Rect(0, 0, w, dp(scrPillH))
		if a.Hovered() {
			kit.Fill(gtx, box, dp(scrPillR), th.Hover)
		}
		kit.Border(gtx, box, dp(scrPillR), th.Border)
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(lw, dp(scrPillH))}
		lh := th.Measure(gtx, "", kit.Large).Y
		lt := op.Offset(image.Pt(dp(scrPillPad), (dp(scrPillH)-lh)/2)).Push(gtx.Ops)
		th.Label(lg, label, kit.Large, col)
		lt.Pop()
		ct := op.Offset(image.Pt(dp(scrPillPad)+lw+dp(4), (dp(scrPillH)-dp(scrChevron))/2)).Push(gtx.Ops)
		icons.ChevronDown.Draw(gtx, scrChevron, col)
		ct.Pop()
		a.Layout(gtx, th, box.Max, scrPillR)
		t.Pop()
	}
	return y + dp(scrPillH)
}

// layoutLine draws, in the row at y, the refresh button at the right and before it the line that says
// whose data it is, in the room after x.
func (p *page) layoutLine(gtx layout.Context, x, y, width int) {
	th := p.env.Theme
	dp := gtx.Dp
	rx := width - dp(scrPad) - dp(34)
	if rx > x {
		t := op.Offset(image.Pt(rx, y)).Push(gtx.Ops)
		bg := gtx
		bg.Constraints = layout.Exact(image.Pt(dp(34), dp(34)))
		p.refreshBtn.Layout(bg, th)
		t.Pop()
	}
	if line := p.freshLine(); line != "" && rx-dp(8)-x-dp(12) > dp(60) {
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(rx-dp(8)-x-dp(12), dp(scrPillH))}
		m := op.Record(gtx.Ops)
		d := th.Label(lg, line, kit.Small, th.Muted)
		call := m.Stop()
		t := op.Offset(image.Pt(rx-dp(8)-d.Size.X, y+(dp(scrPillH)-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
	}
}

// freshLine is the line over the table: how many symbols, whose data, how old, and when it came.
func (p *page) freshLine() string {
	if !p.loaded || p.err != "" || p.loadedAt.IsZero() || p.total == 0 {
		return ""
	}
	line := pages.Grouped(strconv.Itoa(p.total)) + " symbols"
	if p.total == 1 {
		line = "1 symbol"
	}
	if p.fresh.Source != "" {
		line += " · " + p.fresh.Source
	}
	if word := pages.FreshPill(p.fresh); word != "" {
		line += " · " + word
	}
	return line + " · as of " + p.loadedAt.Local().Format("15:04")
}

// layoutInstead draws what there is to say in the rows' place, and reports whether it did: the first
// load, a request that failed, a market with nothing and why, and filters that leave nothing.
func (p *page) layoutInstead(gtx layout.Context) bool {
	th := p.env.Theme
	size := gtx.Constraints.Max
	dp := gtx.Dp
	var lines []string
	var colours []color.NRGBA
	var buttons []*kit.Button
	switch {
	case !p.loaded:
		lines, colours = []string{loadingText}, []color.NRGBA{th.Muted}
	case p.err != "":
		lines, colours = []string{p.err}, []color.NRGBA{th.Text}
		buttons = append(buttons, &p.retry)
		if p.shownFilters() > 0 {
			buttons = append(buttons, &p.clear)
		}
	case p.total > 0:
		return false
	case p.shownFilters() > 0:
		lines, colours = []string{noMatchText}, []color.NRGBA{th.Text}
		buttons = append(buttons, &p.clear)
	case p.missing != nil:
		var settings func(string)
		m := *p.missing
		if p.opt.Settings == nil {
			m.Provider = "" // no link without a place to go
		} else {
			settings = p.opt.Settings
		}
		p.missingView.Layout(gtx, th, m, settings)
		return true
	default:
		lines, colours = []string{noRowsText}, []color.NRGBA{th.Muted}
	}
	// The lines and the buttons in the middle.
	type part struct {
		call op.CallOp
		size image.Point
	}
	var parts []part
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(max(0, min(size.X-2*dp(16), dp(420))), 1<<16)}
	for i, s := range lines {
		m := op.Record(gtx.Ops)
		d := th.Wrapped(lg, s, kit.Roomy, colours[i])
		parts = append(parts, part{m.Stop(), d.Size})
	}
	if len(buttons) > 0 {
		m := op.Record(gtx.Ops)
		x := 0
		for i, b := range buttons {
			if i > 0 {
				x += dp(8)
			}
			t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			x += b.Layout(gtx, th).Size.X
			t.Pop()
		}
		parts = append(parts, part{m.Stop(), image.Pt(x, dp(34))})
	}
	total := 0
	for _, pt := range parts {
		total += pt.size.Y + dp(12)
	}
	y := max(dp(16), (size.Y-total)/2)
	for _, pt := range parts {
		t := op.Offset(image.Pt(max(dp(16), (size.X-pt.size.X)/2), y)).Push(gtx.Ops)
		pt.call.Add(gtx.Ops)
		t.Pop()
		y += pt.size.Y + dp(12)
	}
	return true
}

// Layout draws the page in the constraints' Max.
func (p *page) Layout(gtx layout.Context) layout.Dimensions {
	th := p.env.Theme
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Constraints{Max: size} // no least size: a button is as large as it needs
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	if p.opt.Focus == nil {
		// The page's own focus set has no window that asks it each frame, so the page does: a field that
		// isn't laid out any more then counts no longer (CanEdit).
		p.ownFocus.Typing(gtx)
	}
	// The events first: a row's click was made on the rows of the last frame, which an answer taken now
	// would replace under it.
	p.events(gtx)
	p.take()
	if !p.started {
		// The first request is the first frame's: a page that isn't shown asks nothing.
		p.started = true
		p.reload()
	}
	// The rows in view are asked for again when they are a minute old, while the page is laid out.
	if p.loaded && p.err == "" && p.total > 0 && len(p.asking) == 0 && p.env.Market != nil {
		if age := p.now().Sub(later(p.loadedAt, p.askedAt)); age >= scrRefresh {
			p.refresh()
		} else {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(scrRefresh - age)})
		}
	}
	head := min(p.layoutHead(gtx, size.X), size.Y)
	p.tableRect = image.Rect(0, head, size.X, size.Y)
	p.layoutTable(gtx, p.tableRect)
	return layout.Dimensions{Size: size}
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}
