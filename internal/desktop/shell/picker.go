package shell

import (
	"context"
	"image"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/ta"
)

// The Indicators dialog is tradingview.com's (measurements file, section 8.5): a title, a search field, a
// column of collections at the left and, at the right, the chips of the kinds and the list. A click on a
// row adds the indicator to the chart and leaves the dialog open, with the row marked.
//
// Of TradingView's collections TradeCraft has two: its built-in indicators are "Technicals" and its custom
// ones "My scripts". Purchased, Fundamentals and the community's four have nothing in TradeCraft and aren't
// there, nor are the chips Strategies and Options. Favourites aren't built: no star on a row and no
// Favorites entry. A row has no button for a description either, as TradeCraft's indicators have none.

// The dialog's lengths in dp, measured on tradingview.com. TradingView's px are the shell's dp.
const (
	// The card is pickerWidth × pickerHeight at most, in the middle of the window, pickerMarginX from its
	// sides and pickerMarginY from its top and bottom at least. Its corners are pickerRadius.
	pickerWidth   = 840
	pickerHeight  = 638
	pickerMarginX = 10
	pickerMarginY = 20
	pickerRadius  = 12
	// In a window pickerNarrow wide or less the column at the left has only its icons.
	pickerNarrow = 768
	// The field: pickerPad from the card's sides, pickerFieldH high, a line of 1 around it with corners of
	// pickerFieldRadius. The magnifier's box is pickerIconLeft inside it and the text pickerTextLeft; the
	// cross that clears it is pickerClear across and ends pickerClearRight before the field's right edge.
	pickerPad         = 20
	pickerFieldH      = 40
	pickerFieldRadius = 8
	pickerIconLeft    = 9
	pickerIconBox     = 28
	pickerTextLeft    = 41
	pickerClear       = 18
	pickerClearRight  = 8
	pickerClearGap    = 8
	// The column at the left: its entries are pickerSideItemW wide, pickerPad from the card's left edge, with
	// pickerSideGap after them. A group has a title row of pickerSideTitleH, whose text is pickerSideTitleX
	// and pickerSideTitleY inside it, and entries of pickerSideItemH with the icon's box pickerSideIconX and
	// the name pickerSideNameX inside them. Groups are pickerSideGroupGap apart, the first pickerSideTop
	// under the field.
	pickerSideItemW    = 200
	pickerSideGap      = 10
	pickerSideTop      = 8
	pickerSideTitleH   = 30
	pickerSideTitleX   = 12
	pickerSideTitleY   = 7
	pickerSideItemH    = 40
	pickerSideIconX    = 8
	pickerSideNameX    = 44
	pickerSideRadius   = 8
	pickerSideGroupGap = 8
	// With icons only, an entry is pickerSideNarrowW wide with the icon's box pickerSideNarrowIconX inside
	// it, the first is pickerSideNarrowTop under the field, and a group has a line in a row of
	// pickerSideDivider in place of its title.
	pickerSideNarrowW     = 48
	pickerSideNarrowTop   = 20
	pickerSideNarrowIconX = 10
	pickerSideDivider     = 21
	// The chips: a row of pickerChipsH whose chips are pickerChipsTop under its top and pickerListTextX from
	// the right part's left edge. A chip is pickerChipH high with its word pickerChipPad inside it, and the
	// next pickerChipGap after it.
	pickerChipsH   = 52
	pickerChipsTop = 16
	pickerChipH    = 28
	pickerChipPad  = 12
	pickerChipGap  = 4
	// With the narrow column tradingview.com has the chips pickerNarrowChips and the headings
	// pickerNarrowHeads further right, and the rows where they are.
	pickerNarrowChips = 6
	pickerNarrowHeads = 2
	// The list: its rows are pickerListLeft inside the right part and end pickerListRight before the card's
	// edge, pickerRowH high with corners of pickerRowRadius, their text pickerRowPad inside them. A heading
	// is a row whose text is pickerHeadTop under its top. With a text in the field the list starts
	// pickerSearchTop lower.
	pickerListLeft  = 10
	pickerListRight = 20
	pickerRowH      = 32
	pickerRowPad    = 30
	pickerHeadTop   = 8
	pickerSearchTop = 8
	// The lines in the middle of the right part when it has no rows: a heading of 18 sp and a sentence of
	// 16 sp, each on a line of pickerNoteLine, pickerNoteGap apart. The sentence for a text that nothing
	// matches is pickerNoneDown under the middle, where tradingview.com has it under its drawing.
	pickerNoteLine = 24
	pickerNoteGap  = 12
	pickerNoneDown = 54
)

// The dialog's words. The sentences are TradeCraft's own.
const (
	pickerTitle       = "Indicators"
	pickerPlaceholder = "Search"
	pickerNoMatch     = "No indicators matched your criteria"
	pickerNoScripts   = "No personal scripts, yet"
	pickerScriptsHint = "Custom indicators written in the indicator editor are listed here."
	pickerNoList      = "The list of indicators couldn't be read."
)

// pickerCat is a collection of the column at the left.
type pickerCat uint8

const (
	catScripts    pickerCat = iota // the custom indicators
	catTechnicals                  // the built-in ones
	pickerCats
)

var pickerCatNames = [pickerCats]string{catScripts: "My scripts", catTechnicals: "Technicals"}

// pickerCatHeads is a collection's name over its matches, when the field has a text.
var pickerCatHeads = [pickerCats]string{catScripts: "MY SCRIPTS", catTechnicals: "TECHNICALS"}

var pickerCatIcons = [pickerCats]*icons.Icon{catScripts: icons.Scripts, catTechnicals: icons.IndicatorsBar}

// pickerKind is a chip of the built-in indicators.
type pickerKind uint8

const (
	kindIndicators pickerKind = iota
	kindProfiles
	kindPatterns
	pickerKinds
)

var pickerKindNames = [pickerKinds]string{kindIndicators: "Indicators", kindProfiles: "Profiles", kindPatterns: "Patterns"}

// pickerKindOf is the chip of the built-in indicators that aren't under Indicators, as tradingview.com
// sorts its own: the volume profiles and the candlestick patterns. Its Williams fractal is an indicator.
var pickerKindOf = map[string]pickerKind{
	"vpvr": kindProfiles, "svp": kindProfiles, "frvp": kindProfiles,
	"patterns": kindPatterns,
}

// pickerHeads is the heading over a chip's rows.
var pickerHeads = [pickerKinds]string{
	kindIndicators: "SCRIPT NAME", kindProfiles: "SCRIPT NAME", kindPatterns: "CANDLESTICK PATTERNS",
}

// catOf is the collection indicator d is in: a custom one has the id the server gives its file.
func catOf(d ta.Def) pickerCat {
	if strings.HasPrefix(d.ID, "custom:") {
		return catScripts
	}
	return catTechnicals
}

// kindOf is the chip of the built-in indicator d.
func kindOf(d ta.Def) pickerKind { return pickerKindOf[d.ID] }

// pickerRow is a row of the list: a heading, or an indicator with the part of its name that the field's
// text is, in runes from from to before to.
type pickerRow struct {
	heading  string
	def      ta.Def
	from, to int
	// src is the id of the registered source the row is an item of, "" for an indicator: def then has
	// only the item's id and name (pickersources.go).
	src string
}

// picker is the dialog's state, kept while the window is open.
type picker struct {
	slot   *slot // the chart it was opened for, which it keeps until it closes (onSlot)
	dialog kit.Dialog
	field  kit.TextField
	list   kit.List
	clear  kit.Area
	side   [pickerCats]kit.Area
	// stars is the rows' stars by indicator id, and favs the favourite indicators as of the frame (favourites.go).
	stars map[string]*kit.Area
	favs  []string
	chips [pickerKinds]kit.Area

	cat  pickerCat
	kind pickerKind
	// source is the id of the registered source on screen, "" while it is one of the two built-in
	// collections (cat). sources is the sources the column lists, extra their buttons, and srcRows what
	// buildRows adds for them; srcVersion counts the changes of their items (pickersources.go).
	source     string
	sources    []*pickerSource
	extra      map[string]*kit.Area
	srcRows    func(query string) []pickerRow
	srcVersion uint64

	// defs is the indicators as of version of the shell's list, in the order of their names; rows is the
	// list for built, which says what it was made from.
	defs []ta.Def
	// libNames is each indicator's own name in small letters, by its id: a text that fits it finds the
	// indicator too ("rma", "%r", "zig zag"), whatever the dialog lists it as.
	libNames map[string]string
	version  uint64
	rows     []pickerRow
	built    pickerBuilt
	// has is which chips there are: those with an indicator.
	has [pickerKinds]bool

	narrow bool // of the last layout: the column at the left has only its icons
	// query is the field's text of this frame, trimmed and in small letters, and typed whether the field
	// has any.
	query string
	typed bool
	// listed is whether the shell has a whole list of indicators, and failed whether the last ask for one
	// went wrong. Without a whole list the dialog shows the part there is, and where that has nothing to
	// show it says nothing while it waits, and that the list couldn't be read after.
	listed, failed bool
	// bold is the theme with its font semi-bold, for the name of the collection on screen: kept here so
	// that a frame doesn't make one.
	bold kit.Theme
	// row draws a row of the list: layoutPickerRow, kept so that a frame makes no closure for it.
	row   func(gtx layout.Context, i int, st kit.RowState) layout.Dimensions
	focus bool // the field takes the keyboard in the next layout
	// triedFor is the count of IndicatorsChanged, plus 1, that the list was last asked for from here: it
	// isn't asked for twice for one.
	triedFor uint64
	// pickAnchor starts picking the anchor of the indicator uid on the chart, for one with a time input
	// (Task 42). nil does nothing.
	pickAnchor func(uid string)
}

// pickerBuilt is what a list of rows was made from.
type pickerBuilt struct {
	version uint64
	source  string
	srcs    uint64
	cat     pickerCat
	kind    pickerKind
	query   string
	made    bool
}

// initPicker makes the header's Indicators button and "/" open the dialog. New calls it.
func (s *Shell) initPicker() {
	p := &s.picker
	p.dialog = kit.Dialog{
		Title: pickerTitle, Fitted: true, Flush: true, Radius: pickerRadius, Margin: pickerMarginX, Fit: pickerSize,
		Body: s.layoutPicker,
	}
	p.field.Size, p.field.Bare, p.field.Placeholder = kit.Search, true, pickerPlaceholder
	p.list.Selected, p.list.RowHeight, p.list.Pad = -1, pickerRowH, pickerRowPad
	p.list.Heading = func(i int) bool { return i < len(p.rows) && p.rows[i].heading != "" }
	p.clear.Label = "Clear"
	p.row = s.layoutPickerRow
	p.srcRows = s.sourceRows
	for c := range p.side {
		p.side[c].Label = pickerCatNames[c]
	}
	for k := range p.chips {
		p.chips[k].Label = pickerKindNames[k]
	}
}

// openPicker opens the dialog on the built-in indicators, with an empty field that has the keyboard.
func (s *Shell) openPicker() {
	p := &s.picker
	p.cat, p.kind, p.source = catTechnicals, kindIndicators, ""
	p.field.SetText("")
	p.list.Selected, p.built, p.triedFor = -1, pickerBuilt{}, 0
	p.list.ScrollTo(0)
	p.focus, p.slot = true, s.slot
	p.dialog.Open(&s.host, &s.header.inds.Button)
}

// pickerSize is the card's size in a window of window px.
func pickerSize(gtx layout.Context, window image.Point) image.Point {
	return image.Pt(
		min(gtx.Dp(pickerWidth), window.X-2*gtx.Dp(pickerMarginX)),
		min(gtx.Dp(pickerHeight), window.Y-2*gtx.Dp(pickerMarginY)),
	)
}

// pickerDefs brings the dialog's list up to the shell's. When the shell has no list as new as the last
// IndicatorsChanged, it asks Data for one, once for each change and once more when the dialog is opened
// again; indicatorDefs makes one question of that and a run's.
func (s *Shell) pickerDefs() {
	p, st := &s.picker, &s.studies
	want := st.asked.Load()
	st.defsMu.Lock()
	fresh := st.defsOK && st.defsAsOf >= want
	p.listed, p.failed = st.defsOK, !fresh && st.defsFailedFor == want+1
	if p.version != st.defsVersion || p.defs == nil {
		p.version = st.defsVersion
		p.defs = slices.Clone(st.defsList)
		if p.defs == nil {
			p.defs = []ta.Def{}
		}
		// The dialog lists each by TradingView's name for it, in sentence case (measurements 49.2): the names
		// are this copy's, and the search and the order go by them. An abbreviation the library's name ends
		// with ("RSI") still finds its indicator by the id.
		p.libNames = make(map[string]string, len(p.defs))
		for i := range p.defs {
			p.libNames[p.defs[i].ID] = strings.ToLower(p.defs[i].Name)
			p.defs[i].Name = indicators.Title(p.defs[i])
		}
		slices.SortStableFunc(p.defs, func(a, b ta.Def) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		p.has = [pickerKinds]bool{kindIndicators: true}
		for _, d := range p.defs {
			if catOf(d) == catTechnicals {
				p.has[kindOf(d)] = true
			}
		}
	}
	st.defsMu.Unlock()
	if !fresh && p.triedFor != want+1 {
		p.triedFor = want + 1
		go func() {
			ctx, cancel := context.WithTimeout(st.defsCtx, runTimeout)
			defer cancel()
			s.indicatorDefs(ctx, true)
			s.cfg.Wake()
		}()
	}
}

// pickerMatch is how well indicator d fits the text q, which is in small letters, or -1 when it doesn't.
// As on tradingview.com, the text fits a name that has it, and one whose words start with its letters one
// after the other ("ma" fits Moving Average Ribbon). 0 is a name that starts with it either way, 1 one in
// which a word does, 2 a name that has it inside a word, and 3 an indicator of which only the id has it
// ("willr" for Williams %R). TradeCraft's groups aren't looked in: tradingview.com's search is by name.
func pickerMatch(d ta.Def, q string) int {
	name := strings.ToLower(d.Name)
	at := strings.Index(name, q)
	if at == 0 {
		return 0
	}
	initials := pickerInitials(name)
	first := strings.Index(initials, q)
	if first == 0 && len(q) > 1 {
		return 0
	}
	if at > 0 {
		if r, _ := utf8.DecodeLastRuneInString(name[:at]); !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return 1
		}
	}
	if first > 0 && len(q) > 1 {
		return 1
	}
	if at > 0 {
		return 2
	}
	if strings.Contains(strings.ToLower(d.ID), q) {
		return 3
	}
	return -1
}

// pickerInitials is the first letter or digit of each word of name.
func pickerInitials(name string) string {
	var b strings.Builder
	inWord := false
	for _, r := range name {
		word := unicode.IsLetter(r) || unicode.IsDigit(r)
		if word && !inWord {
			b.WriteRune(r)
		}
		inWord = word
	}
	return b.String()
}

// buildRows makes the list's rows when what they are made from has changed.
//
// Without a text they are the collection's, or the chip's of the built-in ones, under a heading. With one
// they are every indicator that the text fits (pickerMatch), the collections one after the other under
// their names, the best fit first.
//
// When only the list of indicators has changed, the marked row is the same indicator's after it, wherever
// that is now, and none when it is gone.
func (p *picker) buildRows() {
	query := p.query
	if !p.has[p.kind] {
		p.kind = kindIndicators
	}
	want := pickerBuilt{version: p.version, source: p.source, srcs: p.srcVersion, cat: p.cat, kind: p.kind, query: query, made: true}
	if want == p.built {
		return
	}
	marked := ""
	if want.cat != p.built.cat || want.source != p.built.source || want.kind != p.built.kind || want.query != p.built.query || !p.built.made {
		p.list.ScrollTo(0)
	} else if i := p.list.Selected; i >= 0 && i < len(p.rows) {
		marked = p.rows[i].def.ID
	}
	p.built = want
	p.rows = p.rows[:0]
	defer func() {
		p.list.Selected = -1
		if marked != "" {
			p.list.Selected = slices.IndexFunc(p.rows, func(r pickerRow) bool { return r.heading == "" && r.def.ID == marked })
		}
	}()
	if p.srcRows != nil && (query != "" || p.source != "") {
		// The registered sources' rows: the selected one's, or with a text every source's matches after
		// the built-in collections'.
		defer func() { p.rows = append(p.rows, p.srcRows(query)...) }()
		if query == "" {
			return
		}
	}
	if query == "" {
		var rows []pickerRow
		for _, d := range p.defs {
			if catOf(d) == p.cat && (p.cat != catTechnicals || kindOf(d) == p.kind) {
				rows = append(rows, pickerRow{def: d})
			}
		}
		if len(rows) > 0 {
			head := pickerHeads[kindIndicators]
			if p.cat == catTechnicals {
				head = pickerHeads[p.kind]
			}
			p.rows = append(append(p.rows, pickerRow{heading: head}), rows...)
		}
		return
	}
	for c := pickerCat(0); c < pickerCats; c++ {
		type ranked struct {
			row  pickerRow
			rank int
		}
		var found []ranked
		for _, d := range p.defs {
			if catOf(d) != c {
				continue
			}
			rank := pickerMatch(d, query)
			if old := p.libNames[d.ID]; rank < 0 && old != "" && old != strings.ToLower(d.Name) {
				if pickerMatch(ta.Def{ID: d.ID, Name: old}, query) >= 0 {
					rank = 3 // after the names that have the text, with those found by their id
				}
			}
			if rank >= 0 {
				from, to := matchIn(d.Name, query)
				found = append(found, ranked{pickerRow{def: d, from: from, to: to}, rank})
			}
		}
		if len(found) == 0 {
			continue
		}
		slices.SortStableFunc(found, func(a, b ranked) int { return a.rank - b.rank })
		p.rows = append(p.rows, pickerRow{heading: pickerCatHeads[c]})
		for _, f := range found {
			p.rows = append(p.rows, f.row)
		}
	}
}

// pickerAdd adds the indicator of row i to the chart and marks the row. The dialog stays open, except for
// an indicator with a time input, whose anchor is picked on the chart next.
func (s *Shell) pickerAdd(i int) {
	p := &s.picker
	if i < 0 || i >= len(p.rows) || p.rows[i].heading != "" {
		return
	}
	d := p.rows[i].def
	if id := p.rows[i].src; id != "" {
		if src, ok := pickerSources.find(id); ok && src.Add != nil {
			src.Add(s, pickerItem{ID: d.ID, Name: d.Name})
		}
		p.list.Selected, p.focus = i, true
		return
	}
	if d.ID == "volume" && !s.shown.Volume {
		// TradingView's Volume is the overlay, which Remove on its row turned off: it comes back. The
		// browser adds a pane of volume either way; with the overlay on, so does this.
		s.setVolume(true, false)
		s.host.Toast("Added "+s.defName(d.ID), kit.Info)
		p.list.Selected, p.focus = i, true
		return
	}
	uid := s.addIndicator(d.ID)
	if slices.ContainsFunc(d.Inputs, func(in ta.Input) bool { return in.Type == "time" }) {
		p.dialog.Close(&s.host)
		if p.pickAnchor != nil {
			p.pickAnchor(uid)
		}
		return
	}
	p.list.Selected = i
	p.focus = true // the press on the row took the keyboard from the field
}

// pickerEvents reads the dialog's keys and clicks.
//
// Down and Up are read first, as symbol search's are: the field's editor takes them while it has the
// keyboard. The first Down marks the first row, Up stops at it, and Enter adds the marked row.
func (s *Shell) pickerEvents(gtx layout.Context) {
	p := &s.picker
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameDownArrow}, key.Filter{Name: key.NameUpArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && len(p.rows) > 0 {
			delta := 1
			if e.Name == key.NameUpArrow {
				delta = -1
			}
			p.list.Move(delta, len(p.rows))
		}
	}
	if p.focus {
		p.focus = false
		text := p.field.Text()
		p.field.Focus(gtx)
		p.field.SetText(text) // unselected, the caret at its end
	}
	if p.field.Escaped(gtx) {
		p.dialog.Close(&s.host) // at once, also with a text in the field, as on tradingview.com
		return
	}
	if _, ok := p.field.Submitted(gtx); ok {
		s.pickerAdd(p.list.Selected)
	}
	for {
		i, ok := p.list.Clicked(gtx)
		if !ok {
			break
		}
		s.pickerAdd(i)
	}
	for p.clear.Clicked(gtx) {
		p.field.SetText("")
		p.focus = true
		gtx.Execute(op.InvalidateCmd{})
	}
	for _, src := range s.shownSources() {
		for p.sourceArea(src).Clicked(gtx) {
			// A collection picked while the field has a text shows that collection, as on tradingview.com.
			if src.builtin {
				p.cat, p.source = src.cat, ""
			} else {
				p.source = src.ID
			}
			p.field.SetText("")
			p.focus = true
		}
	}
	for k := range p.chips {
		for p.chips[k].Clicked(gtx) {
			p.kind, p.focus = pickerKind(k), true
		}
	}
	p.field.Changed(gtx)
}

// layoutPicker is the dialog's body: the field, and under it the column of collections and the list. It has
// all of the card's width and its height under the head.
func (s *Shell) layoutPicker(gtx layout.Context) layout.Dimensions {
	if d, ok := s.onSlotLayout(s.picker.slot, gtx, s.layoutPicker); ok {
		return d
	}
	p := &s.picker
	size := gtx.Constraints.Max
	s.pickerEvents(gtx)
	p.favs = s.favIndicators()
	if !p.dialog.IsOpen(&s.host) {
		return layout.Dimensions{Size: size}
	}
	s.pickerDefs()
	text := p.field.Text()
	p.typed, p.query = text != "", strings.ToLower(strings.TrimSpace(text))
	p.buildRows()
	dp := gtx.Dp

	field := image.Rect(dp(pickerPad), 0, size.X-dp(pickerPad), dp(pickerFieldH))
	s.layoutPickerField(gtx, field)

	// The window's width says whether the column has its names: the card's own doesn't change at that
	// width.
	p.narrow = size.X+2*dp(pickerMarginX) <= dp(pickerNarrow)
	sideW := dp(pickerPad) + dp(pickerSideItemW) + dp(pickerSideGap)
	if p.narrow {
		sideW = dp(pickerPad) + dp(pickerSideNarrowW) + dp(pickerSideGap)
	}
	sideW = min(sideW, size.X)
	top := field.Max.Y
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(sideW, max(0, size.Y-top))}
	t := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	s.layoutPickerSide(lgtx)
	t.Pop()
	lgtx.Constraints = layout.Constraints{Max: image.Pt(size.X-sideW, max(0, size.Y-top))}
	t = op.Offset(image.Pt(sideW, top)).Push(gtx.Ops)
	s.layoutPickerContent(lgtx)
	t.Pop()
	return layout.Dimensions{Size: size}
}

// layoutPickerField draws the field in r: its line, the magnifier, the text and the cross that clears it.
func (s *Shell) layoutPickerField(gtx layout.Context, r image.Rectangle) {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	kit.Border(gtx, r, dp(pickerFieldRadius), th.Border)
	box := dp(pickerIconBox)
	t := op.Offset(image.Pt(r.Min.X+dp(pickerIconLeft), r.Min.Y+(r.Dy()-box)/2)).Push(gtx.Ops)
	icons.Search.Draw(gtx, pickerIconBox, th.Muted)
	t.Pop()

	right := r.Max.X - dp(pickerClearRight)
	if p.typed {
		c := dp(pickerClear)
		cr := image.Rect(right-c, r.Min.Y+(r.Dy()-c)/2, right, r.Min.Y+(r.Dy()+c)/2)
		t := op.Offset(cr.Min).Push(gtx.Ops)
		col := th.Muted
		if p.clear.Hovered() {
			col = th.Text
		}
		icons.Close.Draw(gtx, pickerClear, col)
		p.clear.Layout(gtx, th, cr.Size(), pickerClear/2)
		t.Pop()
		right = cr.Min.X - dp(pickerClearGap)
	}
	left := r.Min.X + dp(pickerTextLeft)
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, right-left), r.Dy())}
	t = op.Offset(image.Pt(left, r.Min.Y)).Push(gtx.Ops)
	p.field.Layout(fgtx, th, &s.focus)
	t.Pop()
}

// layoutPickerSide draws the column of collections: with their names under their groups' titles, or, narrow,
// as icons with a line between the groups. The collection on screen has a fill, unless the field has a text:
// the list is then of all of them.
func (s *Shell) layoutPickerSide(gtx layout.Context) {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	narrow, searching := p.narrow, p.query != ""
	p.bold = *th
	p.bold.Font.Weight = font.SemiBold
	x, y := dp(pickerPad), dp(pickerSideTop)
	width := dp(pickerSideItemW)
	if narrow {
		y, width = dp(pickerSideNarrowTop), dp(pickerSideNarrowW)
	}
	group, g := "", -1
	for _, src := range s.shownSources() {
		if src.Group != group || g < 0 {
			group = src.Group
			g++
			if g > 0 {
				y += dp(pickerSideGroupGap)
			}
			switch {
			case !narrow:
				t := op.Offset(image.Pt(x+dp(pickerSideTitleX), y+dp(pickerSideTitleY))).Push(gtx.Ops)
				pickerCaps(gtx, th, group)
				t.Pop()
				y += dp(pickerSideTitleH)
			case g > 0:
				line := max(1, dp(1))
				mid := y + (dp(pickerSideDivider)-line)/2
				kit.Fill(gtx, image.Rect(x, mid, x+width, mid+line), 0, th.Border)
				y += dp(pickerSideDivider)
			}
		}
		a := p.sourceArea(src)
		box := image.Pt(width, dp(pickerSideItemH))
		on := !searching && (src.builtin && p.source == "" && src.cat == p.cat || !src.builtin && p.source == src.ID)
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		switch {
		case on:
			kit.Fill(gtx, image.Rectangle{Max: box}, dp(pickerSideRadius), th.Border)
		case a.Hovered():
			kit.Fill(gtx, image.Rectangle{Max: box}, dp(pickerSideRadius), th.Hover)
		}
		iconX := dp(pickerSideIconX)
		if narrow {
			iconX = dp(pickerSideNarrowIconX)
		}
		if src.Icon != nil {
			it := op.Offset(image.Pt(iconX, (box.Y-dp(pickerIconBox))/2)).Push(gtx.Ops)
			src.Icon.Draw(gtx, pickerIconBox, th.Text)
			it.Pop()
		}
		if !narrow {
			lth := th
			if on {
				lth = &p.bold
			}
			lgtx := gtx
			lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, box.X-dp(pickerSideNameX)-dp(pickerSideIconX)), box.Y)}
			line := lth.Measure(gtx, "", kit.Roomy).Y
			nt := op.Offset(image.Pt(dp(pickerSideNameX), (box.Y-line)/2)).Push(gtx.Ops)
			lth.Label(lgtx, src.Name, kit.Roomy, th.Text)
			nt.Pop()
			a.Tip = kit.Tip{}
		} else if a.Tip.Name == "" {
			a.Tip = kit.Tip{Name: src.Name, Side: kit.RightOf}
		}
		a.On = on
		a.Layout(gtx, th, box, pickerSideRadius)
		t.Pop()
		y += box.Y
	}
}

// pickerCaps draws a heading, which is in capitals: 11 sp with its letters apart, in Muted.
func pickerCaps(gtx layout.Context, th *kit.Theme, title string) {
	line := th.Measure(gtx, "", kit.Tiny).Y
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, line+gtx.Dp(4))}
	// ListGroup puts its text 4 dp above the bottom of what it is given.
	kit.ListGroup(gtx, th, title, th.Muted)
}

// layoutPickerContent draws the right part: the chips, when the built-in indicators are on screen and the
// field is empty, and the list, or the lines that say why there is none.
func (s *Shell) layoutPickerContent(gtx layout.Context) {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	searching := p.query != ""
	top := 0
	switch {
	case searching:
		top = dp(pickerSearchTop)
	case p.cat == catTechnicals && p.source == "":
		s.layoutPickerChips(gtx)
		top = dp(pickerChipsH)
	}
	if len(p.rows) == 0 {
		s.layoutPickerNote(gtx, searching)
		return
	}
	left := dp(pickerListLeft)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-left-dp(pickerListRight)), max(0, size.Y-top))}
	t := op.Offset(image.Pt(left, top)).Push(gtx.Ops)
	p.list.Layout(lgtx, th, len(p.rows), p.row)
	t.Pop()
}

// layoutPickerChips draws the chips of the kinds that have an indicator. The one on screen has the inverted
// fill.
func (s *Shell) layoutPickerChips(gtx layout.Context) {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	x, y, h := dp(pickerListLeft)+dp(pickerRowPad), dp(pickerChipsTop), dp(pickerChipH)
	if p.narrow {
		x += dp(pickerNarrowChips)
	}
	for k := range p.chips {
		if !p.has[k] {
			continue
		}
		a := &p.chips[k]
		name := pickerKindNames[k]
		word := th.Measure(gtx, name, kit.Roomy)
		box := image.Pt(word.X+2*dp(pickerChipPad), h)
		fill, text := th.Hover, th.Text
		switch {
		case pickerKind(k) == p.kind:
			fill, text = th.ToggleOnBg, th.ToggleOnText
		case a.Hovered():
			fill, text = th.Border, th.Strong
		}
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		kit.Fill(gtx, image.Rectangle{Max: box}, h/2, fill)
		w := op.Offset(image.Pt(dp(pickerChipPad), (h-word.Y)/2)).Push(gtx.Ops)
		th.Label(gtx, name, kit.Roomy, text)
		w.Pop()
		a.On = pickerKind(k) == p.kind
		a.Layout(gtx, th, box, unit.Dp(pickerChipH)/2)
		t.Pop()
		x += box.X + dp(pickerChipGap)
	}
}

// layoutPickerNote draws what the right part says when it has no rows: that nothing matches the field's
// text, or that there are no custom indicators. While the shell has no whole list it says neither:
// nothing while the list is on its way, and that it couldn't be read when it didn't come.
func (s *Shell) layoutPickerNote(gtx layout.Context, searching bool) {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	size := gtx.Constraints.Max
	line := dp(pickerNoteLine)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*dp(pickerRowPad)-dp(pickerListLeft)), size.Y)}
	centred := func(y int, text string, sp unit.Sp, weight font.Weight) int {
		m := op.Record(gtx.Ops)
		d := th.Centred(lgtx, text, sp, weight, line, th.Text)
		c := m.Stop()
		t := op.Offset(image.Pt((size.X-d.Size.X)/2, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		t.Pop()
		return d.Size.Y
	}
	if !p.listed {
		if p.failed {
			centred(max(0, (size.Y-line)/2), pickerNoList, 16, font.Normal)
		}
		return
	}
	if p.cat == catTechnicals && !searching {
		return // a list without built-in indicators of this kind
	}
	if searching {
		y := size.Y/2 + dp(pickerNoneDown)
		if y+line > size.Y {
			y = max(0, (size.Y-line)/2)
		}
		centred(y, pickerNoMatch, 16, font.Normal)
		return
	}
	// The heading and the sentence, in the middle together. The sentence may take two lines.
	m := op.Record(gtx.Ops)
	hint := th.Centred(lgtx, pickerScriptsHint, 16, font.Normal, line, th.Text).Size.Y
	m.Stop()
	y := max(0, (size.Y-line-dp(pickerNoteGap)-hint)/2)
	y += centred(y, pickerNoScripts, 18, font.SemiBold) + dp(pickerNoteGap)
	centred(y, pickerScriptsHint, 16, font.Normal)
}

// layoutPickerRow draws row i of the list: a heading, or an indicator's name with the field's text in it in
// the accent colour. The list gives it the row less pickerRowPad at each side. The marked row, which the
// arrows moved to or which was added last, has the fill of tradingview.com's selected row over the list's
// own.
func (s *Shell) layoutPickerRow(gtx layout.Context, i int, st kit.RowState) layout.Dimensions {
	p, th := &s.picker, s.th
	dp := gtx.Dp
	size := image.Pt(gtx.Constraints.Max.X, dp(pickerRowH))
	if i >= len(p.rows) {
		return layout.Dimensions{Size: size}
	}
	row := p.rows[i]
	if row.heading != "" {
		x := 0
		if p.narrow {
			x = dp(pickerNarrowHeads)
		}
		t := op.Offset(image.Pt(x, dp(pickerHeadTop))).Push(gtx.Ops)
		pickerCaps(gtx, th, row.heading)
		t.Pop()
		return layout.Dimensions{Size: size}
	}
	if st.Selected {
		pad := dp(pickerRowPad)
		kit.Fill(gtx, image.Rect(-pad, 0, size.X+pad, size.Y), dp(pickerRowRadius), th.AccentSoft)
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: size}
	line := th.Measure(gtx, "", kit.Roomy).Y
	t := op.Offset(image.Pt(0, (size.Y-line)/2)).Push(gtx.Ops)
	th.Marked(lgtx, row.def.Name, kit.Roomy, th.Text, row.from, row.to, th.Accent)
	t.Pop()
	if row.src == "" {
		s.layoutPickerStar(gtx, row.def.ID, st.Hovered, size) // an indicator's: a registered source's rows have none
	}
	return layout.Dimensions{Size: size}
}

// pickerRowRadius is the corners of a row's fill: the kit's list's.
const pickerRowRadius = 8
