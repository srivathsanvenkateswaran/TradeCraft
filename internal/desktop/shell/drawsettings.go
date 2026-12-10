package shell

import (
	"image"
	"image/color"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// A drawing's settings dialog (measurements 25.5): the tool's name, its tabs (Behaviour.Settings) and their
// rows, Cancel and Ok. Every change shows on the chart at once through Chart.Override and nothing is written
// while the dialog is open. Ok writes the drawing once, with an undo entry for each control changed in the
// order they were changed, as TradingView's stack has an entry for each change made in its dialog (30.6);
// each applies its key to the drawing as the state has it then, so a change made elsewhere meanwhile stays.
// Cancel, the close button, Esc, a symbol change and the drawing going close it and write nothing. Enter in
// a field applies the field; Enter elsewhere is Ok. The dialog opens on the tab last used for its tool.
//
// Not built (overview, decision 13): the Template select, the Visibility tab, the rows a tool doesn't list.

// The dialog's lengths in dp (25.5).
const (
	dsWidth      unit.Dp = 380
	dsLevelsW    unit.Dp = 457 // with a RowLevels
	dsMargin     unit.Dp = 20  // at most the window's height less 40
	dsPadY       unit.Dp = 16
	dsRowH       unit.Dp = 50
	dsHeader     unit.Dp = 32
	dsControl    unit.Dp = 34
	dsLabelGap   unit.Dp = 20
	dsCheck      unit.Dp = 18
	dsCheckGap   unit.Dp = 8
	dsSelect     unit.Dp = 180
	dsShortSel   unit.Dp = 100 // a select whose options are all under 8 characters
	dsNumber     unit.Dp = 70
	dsText       unit.Dp = 334
	dsTextH      unit.Dp = 94
	dsTextAlone  unit.Dp = 166 // the text field of a tab with no other row
	dsPointPrice unit.Dp = 100 // the price field of a point's row, and the bar number's after it, each with
	dsPointBar   unit.Dp = 100 // step buttons (compared on 2026-12-09, 30.11)
	dsPointGap   unit.Dp = 8
)

// The bar number of the last bar when the chart was loaded (30.4): the chart's first 300 bars are 0 to 299.
const lastBarNumber = 299

// drawSettings is the dialog and what the shell keeps for it.
type drawSettings struct {
	dialog kit.Dialog
	tabs   kit.Tabs
	last   map[string]int // the tab last used, by tool

	open       bool
	id, sym    string
	tool       string
	name       string // the tool's name in lower case, for the undo labels
	behaviour  *drawings.Behaviour
	orig       state.Drawing // as it was when the dialog opened
	edits      []dsEdit      // in the order they were first made
	rows       [][]*dsRow    // by tab
	cancel, ok kit.Button
	palette    kit.Palette
	paletteRow *dsRow
	paletteFor string // the key the palette's colour sets

	// The bar numbers count from the last bar's time when the shown series was loaded (30.4).
	anchorTime int64
	anchorFor  string // the series it is of: symbol and interval
}

// dsEdit is a key changed in the dialog and its value now.
type dsEdit struct {
	key  string
	v    any
	what string // what the undo label calls it (rowWhat)
}

// dsRow is a row of a tab and its controls.
type dsRow struct {
	row        drawings.Row
	swatch     kit.Button
	check      kit.Checkbox
	sel        kit.Select
	sel2       kit.Select // a RowAlign's horizontal alignment
	num        kit.TextField
	text       kit.TextField
	price, bar kit.TextField
	selValues  []any
	levels     []dsLevel         // a RowLevels' levels
	rects      []image.Rectangle // the controls, in the body's px, as laid out last
	height     int               // px
}

// dsLevel is one level of a RowLevels: its check, its value and its colour, the keys "<row key>.N.visible",
// ".value" and ".color" that the tool's own key functions read and write (drawstyle.go's toolKeyValue).
type dsLevel struct {
	check  kit.Checkbox
	value  kit.TextField
	swatch kit.Button
}

// The lengths of a RowLevels' cells, in dp (P: 25.4 has the 24 levels in two columns, not their sizes).
const (
	dsLevelRow  unit.Dp = 42
	dsLevelGap  unit.Dp = 8
	dsLevelCols unit.Dp = 20 // between the two columns
)

// shown is the rows of the tab that is shown.
func (ds *drawSettings) shown() []*dsRow {
	if ds.tabs.Selected < 0 || ds.tabs.Selected >= len(ds.rows) {
		return nil
	}
	return ds.rows[ds.tabs.Selected]
}

// openDrawSettings opens drawing id's dialog.
func (s *Shell) openDrawSettings(id string) {
	ds := &s.dset
	if ds.open {
		s.closeDrawSettings(false)
	}
	d, b, ok := s.toolbarDrawing(id)
	if !ok || len(b.Settings) == 0 {
		return
	}
	i := indexOf(s.shown.Drawings, id)
	*ds = drawSettings{last: ds.last, anchorTime: ds.anchorTime, anchorFor: ds.anchorFor}
	ds.open, ds.id, ds.sym, ds.tool, ds.behaviour = true, id, s.shown.Symbol, d.Info.ID, b
	ds.name, ds.orig = strings.ToLower(d.Info.Name), s.shown.Drawings[i]
	for _, tab := range b.Settings {
		ds.tabs.Labels = append(ds.tabs.Labels, tab.Name)
		var rows []*dsRow
		for _, r := range tab.Rows {
			rows = append(rows, s.newDSRow(&d, r))
		}
		ds.rows = append(ds.rows, rows)
	}
	ds.tabs.Selected = min(ds.last[ds.tool], len(ds.tabs.Labels)-1)
	ds.cancel = kit.Button{Label: "Cancel"}
	ds.ok = kit.Button{Kind: kit.Primary, Label: "Ok"}
	width := dsWidth
	if hasLevels(b) {
		width = dsLevelsW
	}
	ds.dialog = kit.Dialog{
		Title: d.Info.Name, Width: width, NoScrim: true, KeepTop: true, Margin: dsMargin,
		Body: s.layoutDrawSettings, Foot: []*kit.Button{&ds.cancel, &ds.ok}, Default: &ds.ok,
		OnClose: s.drawSettingsClosed,
	}
	ds.dialog.Open(&s.host, nil)
}

// openDrawSettingsFromToolbar is the toolbar's Settings button.
func (s *Shell) openDrawSettingsFromToolbar(id string) { s.openDrawSettings(id) }

// hasLevels is whether a tool's dialog has Fib's levels, which make it wider.
func hasLevels(b *drawings.Behaviour) bool {
	for _, tab := range b.Settings {
		for _, r := range tab.Rows {
			if r.Kind == drawings.RowLevels {
				return true
			}
		}
	}
	return false
}

// newDSRow is row r's controls, showing d's values.
func (s *Shell) newDSRow(d *drawings.Drawing, r drawings.Row) *dsRow {
	row := &dsRow{row: r}
	switch r.Kind {
	case drawings.RowLine, drawings.RowColor:
		row.swatch = kit.Button{Label: r.Label}
	case drawings.RowCheckColor:
		row.swatch = kit.Button{Label: r.Label + " color"}
		on, _ := styleValue(d, r.Key+"Visible").(bool)
		row.check = kit.Checkbox{Label: r.Label, Value: on}
	case drawings.RowSelect:
		cur := styleValue(d, r.Key)
		row.sel.Options = slices.Clone(r.Options)
		row.sel.Value = 0
		for i, o := range r.Options {
			var v any = o
			switch {
			case r.Key == "style.dash" && i < len(dashNames):
				v = dashNames[i]
			default:
				if f, err := strconv.ParseFloat(o, 64); err == nil {
					v = f
				}
			}
			row.selValues = append(row.selValues, v)
			if v == cur {
				row.sel.Value = i
			}
		}
		row.sel.Width = dsSelect
		if !slices.ContainsFunc(r.Options, func(o string) bool { return len([]rune(o)) >= 8 }) {
			row.sel.Width = dsShortSel
		}
	case drawings.RowLevels:
		n, _ := styleValue(d, r.Key).(int)
		row.levels = make([]dsLevel, n)
		for i := range row.levels {
			lv := &row.levels[i]
			k := r.Key + "." + strconv.Itoa(i)
			on, _ := styleValue(d, k+".visible").(bool)
			lv.check = kit.Checkbox{Label: "", Value: on}
			lv.value.Numeric, lv.value.Width = true, dsNumber
			if f, ok := styleValue(d, k+".value").(float64); ok {
				lv.value.SetText(strconv.FormatFloat(f, 'f', -1, 64))
			}
			lv.swatch = kit.Button{Label: "Level " + strconv.Itoa(i+1) + " color"}
		}
	case drawings.RowTextStyle:
		row.swatch = kit.Button{Label: "Text color"}
		row.sel.Options, row.sel.Width = slices.Clone(r.Options), dsShortSel
		size, _ := styleValue(d, "style.fontSize").(float64)
		for i, o := range r.Options {
			f, _ := strconv.ParseFloat(o, 64)
			row.selValues = append(row.selValues, f)
			if f == size {
				row.sel.Value = i
			}
		}
	case drawings.RowAlign:
		v, h := alignOf(asString(styleValue(d, r.Key)), r.Options)
		row.sel = kit.Select{Options: vAligns, Width: dsShortSel, Value: max(0, slices.Index(vAligns, v))}
		row.sel2 = kit.Select{Options: hAligns, Width: dsShortSel, Value: max(0, slices.Index(hAligns, h))}
	case drawings.RowWidth:
		row.sel.Options, row.sel.Width = []string{"1px", "2px", "3px", "4px"}, dsShortSel
		w, _ := styleValue(d, r.Key).(float64)
		row.sel.Value = max(0, min(3, int(w)-1))
		row.selValues = []any{1.0, 2.0, 3.0, 4.0}
	case drawings.RowNumber:
		row.num.Numeric, row.num.Stepper, row.num.Width = true, true, dsNumber
		row.num.SetText(formatNumber(styleValue(d, r.Key)))
	case drawings.RowText:
		row.text.Placeholder = "Add text"
		row.text.SetText(asString(styleValue(d, r.Key)))
	case drawings.RowPoint:
		row.price.Numeric, row.bar.Numeric, row.bar.Whole = true, true, true
		row.price.Stepper, row.bar.Stepper = true, true
		row.price.Width, row.bar.Width = dsPointPrice, dsPointBar
		s.fillPoint(d, row)
	}
	return row
}

// fillPoint writes a point's price and bar number into its row's fields.
func (s *Shell) fillPoint(d *drawings.Drawing, row *dsRow) {
	n := pointIndex(row.row.Key)
	if n < 0 || n >= len(d.Points) {
		return
	}
	p := d.Points[n]
	row.price.SetText(strconv.FormatFloat(p.Price, 'f', s.chart.Decimals(), 64)) // as the chart writes it
	row.bar.SetText(strconv.Itoa(s.barNumber(p.Time)))
}

// pointIndex is N of a row's key "points.N", or -1.
func pointIndex(key string) int {
	n, ok := strings.CutPrefix(key, "points.")
	if !ok {
		return -1
	}
	i, err := strconv.Atoi(n)
	if err != nil {
		return -1
	}
	return i
}

// formatNumber is a number as a field shows it.
func formatNumber(v any) string {
	f, _ := v.(float64)
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

// trackBarAnchor keeps the last bar's time of the shown series when it was loaded, from which the dialog's
// bar numbers count. It runs in every frame; a series of another symbol or interval takes its own.
func (s *Shell) trackBarAnchor() {
	data := s.chart.Data()
	if data == nil || len(data.Bars) == 0 {
		return
	}
	key := data.Symbol + "\x00" + data.Tf
	if s.dset.anchorFor != key {
		s.dset.anchorFor, s.dset.anchorTime = key, data.Bars[len(data.Bars)-1].Time
	}
}

// barStep is the series' bar spacing in seconds, from its last two bars, for the bars past either end.
func barStep(times []int64) int64 {
	if len(times) < 2 {
		return 0
	}
	return max(1, times[len(times)-1]-times[len(times)-2])
}

// barTimes is the shown series' bar times.
func (s *Shell) barTimes() []int64 {
	data := s.chart.Data()
	if data == nil {
		return nil
	}
	ts := make([]int64, len(data.Bars))
	for i, b := range data.Bars {
		ts[i] = b.Time
	}
	return ts
}

// barNumber is a time's bar number: the chart's own index of the bar that holds it, with the last bar at
// the load numbered 299, as TradingView's (30.4). A time past the last bar counts whole steps on from it,
// and one before the first back from it.
func (s *Shell) barNumber(t float64) int {
	s.trackBarAnchor()
	times := s.barTimes()
	if len(times) == 0 {
		return lastBarNumber
	}
	anchor := sort.Search(len(times), func(i int) bool { return times[i] >= s.dset.anchorTime })
	step := barStep(times)
	last := len(times) - 1
	var i int
	switch {
	case t > float64(times[last]) && step > 0:
		i = last + int(math.Round((t-float64(times[last]))/float64(step)))
	case t < float64(times[0]) && step > 0:
		i = -int(math.Round((float64(times[0]) - t) / float64(step)))
	default:
		i = sort.Search(len(times), func(i int) bool { return float64(times[i]) > t }) - 1
	}
	return lastBarNumber + i - anchor
}

// barTime is the time of bar number n, the reverse of barNumber.
func (s *Shell) barTime(n int) float64 {
	s.trackBarAnchor()
	times := s.barTimes()
	if len(times) == 0 {
		return 0
	}
	anchor := sort.Search(len(times), func(i int) bool { return times[i] >= s.dset.anchorTime })
	i := anchor + n - lastBarNumber
	step := barStep(times)
	last := len(times) - 1
	switch {
	case i > last:
		return float64(times[last] + int64(i-last)*step)
	case i < 0:
		return float64(times[0] + int64(i)*step)
	}
	return float64(times[i])
}

// dsLabel is the undo label of a key changed in the dialog: "change <name> <what>" (30.6; the words for
// each key are ours (P), as TradingView's were read for its own rows only).
func (ds *drawSettings) dsLabel(what string) string { return "change " + ds.name + " " + what }

// keyWords are our words for the keys every tool has, in an undo label: "change trendline line color".
var keyWords = map[string]string{
	"color": "line color", "style.width": "line width", "style.dash": "line style", "style.fill": "background color",
	"style.textColor": "text color", "style.fontSize": "font size", "text": "text",
	"style.stopColor": "stop color", "style.targetColor": "target color", "style.textAlign": "text alignment",
}

// rowWhat is what an undo label calls a change of key from row r: our words for a key every tool has, a
// point, Fib's levels, a check box as its row's visibility, and the row's own label for the rest. Never
// the key itself.
func rowWhat(r *dsRow, key string) string {
	label := strings.ToLower(r.row.Label)
	switch {
	case keyWords[key] != "":
		return keyWords[key]
	case strings.HasPrefix(key, "points."):
		return "point"
	case r.row.Kind == drawings.RowLevels:
		return "levels"
	case strings.HasSuffix(key, "Visible") && label != "":
		return label + " visibility"
	case label != "":
		return label
	}
	return "style"
}

// edit records a change of key in the dialog and shows the drawing with every change on the chart.
func (s *Shell) edit(r *dsRow, key string, v any) {
	ds := &s.dset
	if i := slices.IndexFunc(ds.edits, func(e dsEdit) bool { return e.key == key }); i >= 0 {
		ds.edits[i].v = v
	} else {
		ds.edits = append(ds.edits, dsEdit{key, v, rowWhat(r, key)})
	}
	raw := ds.orig
	for _, e := range ds.edits {
		raw = withStyle(raw, e.key, e.v)
	}
	if d, ok := drawings.Decode(raw); ok {
		s.chart.Override(d)
	}
}

// preview is the drawing with the dialog's changes, as the chart draws it.
func (s *Shell) dsPreview() drawings.Drawing {
	if d, ok := s.chart.OverrideDrawing(); ok && d.ID() == s.dset.id {
		return d
	}
	d, _ := drawings.Decode(s.dset.orig)
	return d
}

// closeDrawSettings closes the dialog. With ok its changes are written: one write, an entry each.
func (s *Shell) closeDrawSettings(ok bool) {
	ds := &s.dset
	if !ds.open {
		return
	}
	ds.open = false
	ds.last = keyed(ds.last, ds.tool, ds.tabs.Selected)
	if ok && len(ds.edits) > 0 && ds.sym == s.shown.Symbol {
		id := ds.id
		var steps []step
		for _, e := range ds.edits {
			steps = append(steps, step{ds.dsLabel(e.what), func(list []state.Drawing) []state.Drawing {
				if i := indexOf(list, id); i >= 0 {
					list[i] = withStyle(list[i], e.key, e.v)
				}
				return list
			}})
		}
		s.editSteps(steps...)
		for _, e := range ds.edits {
			s.rememberEdit(ds.orig, id, e.key, e.v)
		}
	}
	s.chart.ClearOverride()
	if ds.palette.IsOpen(&s.host) {
		ds.palette.Close(&s.host)
	}
	ds.dialog.Close(&s.host)
}

// keyed is m with k set to v, made when it is nil.
func keyed(m map[string]int, k string, v int) map[string]int {
	if m == nil {
		m = map[string]int{}
	}
	m[k] = v
	return m
}

// drawSettingsClosed is the dialog's OnClose: Esc, the close button and the host closing it are Cancel.
func (s *Shell) drawSettingsClosed() { s.closeDrawSettings(false) }

// drawSettingsWatch closes the dialog when its drawing isn't on the chart any more: removed elsewhere, or
// another symbol shown. It runs in every frame.
func (s *Shell) drawSettingsWatch() {
	ds := &s.dset
	if !ds.open {
		return
	}
	if ds.sym != s.shown.Symbol || indexOf(s.shown.Drawings, ds.id) < 0 {
		s.closeDrawSettings(false)
	}
}

// drawSettingsEvents does what the dialog's controls were used for. It is false once the dialog closed.
func (s *Shell) drawSettingsEvents(gtx layout.Context) bool {
	ds := &s.dset
	for ds.cancel.Clicked(gtx) {
		s.closeDrawSettings(false)
		return false
	}
	for ds.ok.Clicked(gtx) {
		s.closeDrawSettings(true)
		return false
	}
	if ds.tabs.Changed(gtx) {
		ds.last = keyed(ds.last, ds.tool, ds.tabs.Selected)
	}
	d := s.dsPreview()
	for _, tab := range ds.rows {
		for _, r := range tab {
			s.dsRowEvents(gtx, &d, r)
		}
	}
	p := &ds.palette
	for {
		c, ok := p.Picked(gtx)
		if !ok {
			break
		}
		c.A = p.Alpha
		s.edit(ds.paletteRow, ds.paletteFor, c)
	}
	for {
		c, ok := p.Added(gtx)
		if !ok {
			break
		}
		s.prefs.change(func(pr *Prefs) bool {
			hex := drawings.FormatColor(c)
			pr.Draw.Colors = append([]string{hex}, slices.DeleteFunc(pr.Draw.Colors, func(x string) bool { return x == hex })...)
			return true
		})
		c.A = p.Alpha
		s.edit(ds.paletteRow, ds.paletteFor, c)
	}
	for {
		a, _, ok := p.AlphaChanged(gtx)
		if !ok {
			break
		}
		c := p.Value
		c.A = a
		s.edit(ds.paletteRow, ds.paletteFor, c)
	}
	for {
		w, ok := p.WidthPicked(gtx)
		if !ok {
			break
		}
		s.edit(ds.paletteRow, "style.width", float64(w))
	}
	for {
		i, ok := p.DashPicked(gtx)
		if !ok {
			break
		}
		if i < len(dashNames) {
			s.edit(ds.paletteRow, "style.dash", dashNames[i])
		}
	}
	return true
}

// openRowPalette opens the colour popup of row r from its button b for key, or closes it when it is open
// from b already.
func (s *Shell) openRowPalette(d *drawings.Drawing, r *dsRow, b *kit.Button, key string) {
	ds, h := &s.dset, &s.host
	p := &ds.palette
	if p.IsOpen(h) && ds.paletteRow == r && ds.paletteFor == key {
		p.Close(h)
		return
	}
	var v color.NRGBA
	single := true
	switch x := styleValue(d, key).(type) {
	case color.NRGBA:
		v = x
	case []color.NRGBA:
		single = false
		if len(x) > 0 {
			v = x[0]
		}
	}
	*p = kit.Palette{Value: opaqueColour(v), Alpha: v.A, Opacity: single && !r.row.NoOpacity, Custom: s.customColours(), Focus: &s.focus}
	if !p.Opacity {
		p.Alpha = 255
	}
	if r.row.Kind == drawings.RowLine {
		p.Line = true
		w, _ := styleValue(d, "style.width").(float64)
		p.Width = int(w)
		p.Dash = slices.Index(dashNames[:], asString(styleValue(d, "style.dash")))
	}
	ds.paletteRow, ds.paletteFor = r, key
	p.Open(h, b)
}

// dsRowEvents does what row r's controls were used for.
func (s *Shell) dsRowEvents(gtx layout.Context, d *drawings.Drawing, r *dsRow) {
	key := r.row.Key
	for r.swatch.Clicked(gtx) {
		s.openRowPalette(d, r, &r.swatch, key)
	}
	for i := range r.levels {
		lv := &r.levels[i]
		lkey := key + "." + strconv.Itoa(i)
		for lv.swatch.Clicked(gtx) {
			s.openRowPalette(d, r, &lv.swatch, lkey+".color")
		}
		if lv.check.Changed(gtx) {
			s.edit(r, lkey+".visible", lv.check.Value)
		}
		if _, ok := lv.value.Submitted(gtx); ok || lv.value.Blurred(gtx) {
			if f, err := strconv.ParseFloat(strings.TrimSpace(lv.value.Text()), 64); err == nil {
				s.edit(r, lkey+".value", f)
			}
		}
	}
	if r.row.Kind == drawings.RowTextStyle && r.sel.Changed(gtx) && r.sel.Value >= 0 && r.sel.Value < len(r.selValues) {
		s.edit(r, "style.fontSize", r.selValues[r.sel.Value])
	}
	if r.row.Kind == drawings.RowAlign {
		a, b := r.sel.Changed(gtx), r.sel2.Changed(gtx)
		if a || b {
			s.edit(r, key, strings.ToLower(vAligns[r.sel.Value]+" "+hAligns[r.sel2.Value]))
		}
	}
	if r.row.Kind == drawings.RowCheckColor && r.check.Changed(gtx) {
		s.edit(r, key+"Visible", r.check.Value)
	}
	if (r.row.Kind == drawings.RowSelect || r.row.Kind == drawings.RowWidth) && r.sel.Changed(gtx) && r.sel.Value >= 0 && r.sel.Value < len(r.selValues) {
		s.edit(r, key, r.selValues[r.sel.Value])
	}
	if r.row.Kind == drawings.RowNumber {
		if n := r.num.Stepped(gtx); n != 0 {
			f, _ := strconv.ParseFloat(r.num.Text(), 64)
			r.num.SetText(strconv.FormatFloat(f+float64(n), 'f', -1, 64))
			s.edit(r, key, f+float64(n))
		}
		if _, ok := r.num.Submitted(gtx); ok || r.num.Blurred(gtx) {
			if f, err := strconv.ParseFloat(strings.TrimSpace(r.num.Text()), 64); err == nil {
				s.edit(r, key, f)
			}
		}
	}
	if r.row.Kind == drawings.RowText && r.text.Changed(gtx) {
		s.edit(r, key, r.text.Text())
	}
	if r.row.Kind == drawings.RowPoint {
		// A step is a tick of the price, as the chart writes it, and one bar.
		if n := r.price.Stepped(gtx); n != 0 {
			if f, err := strconv.ParseFloat(strings.TrimSpace(r.price.Text()), 64); err == nil {
				dec := s.chart.Decimals()
				f = math.Round((f+float64(n)*math.Pow(10, -float64(dec)))*math.Pow(10, float64(dec))) / math.Pow(10, float64(dec))
				r.price.SetText(strconv.FormatFloat(f, 'f', dec, 64))
				s.edit(r, key+".price", f)
			}
		}
		if n := r.bar.Stepped(gtx); n != 0 {
			if b, err := strconv.Atoi(strings.TrimSpace(r.bar.Text())); err == nil {
				r.bar.SetText(strconv.Itoa(b + n))
				s.edit(r, key+".time", s.barTime(b+n))
			}
		}
		if _, ok := r.price.Submitted(gtx); ok || r.price.Blurred(gtx) {
			if f, err := strconv.ParseFloat(strings.TrimSpace(r.price.Text()), 64); err == nil {
				s.edit(r, key+".price", f)
			}
		}
		if _, ok := r.bar.Submitted(gtx); ok || r.bar.Blurred(gtx) {
			if n, err := strconv.Atoi(strings.TrimSpace(r.bar.Text())); err == nil {
				s.edit(r, key+".time", s.barTime(n))
			}
		}
	}
}

// layoutDrawSettings is the dialog's body: the tabs, and the rows of the one that is shown.
func (s *Shell) layoutDrawSettings(gtx layout.Context) layout.Dimensions {
	ds, th := &s.dset, s.th
	if gtx.Enabled() && !s.drawSettingsEvents(gtx) {
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	tabs := ds.tabs.Layout(gtx, th).Size.Y
	y := tabs + gtx.Dp(dsPadY)
	rows := ds.shown()
	// The controls start at one x: 20 dp after the widest name of the tab (25.5).
	x := 0
	for _, r := range rows {
		switch r.row.Kind {
		case drawings.RowHeader, drawings.RowText, drawings.RowTextStyle:
		case drawings.RowCheckColor:
			x = max(x, gtx.Dp(dsCheck)+gtx.Dp(dsCheckGap)+th.Measure(gtx, r.row.Label, kit.Roomy).X)
		default:
			x = max(x, th.Measure(gtx, dsRowLabel(r.row), kit.Roomy).X)
		}
	}
	x += gtx.Dp(dsLabelGap)
	d := s.dsPreview()
	for _, r := range rows {
		y += s.layoutDSRow(gtx, th, &d, r, x, y, len(rows) == 1)
	}
	return layout.Dimensions{Size: image.Pt(width, y+gtx.Dp(dsPadY))}
}

// layoutDSRow draws row r at y with its controls from x, and returns how high it is.
func (s *Shell) layoutDSRow(gtx layout.Context, th *kit.Theme, d *drawings.Drawing, r *dsRow, x, y int, alone bool) int {
	ds := &s.dset
	row, control := gtx.Dp(dsRowH), gtx.Dp(dsControl)
	r.rects = r.rects[:0]
	place := func(at image.Point, w layout.Widget) image.Rectangle {
		t := op.Offset(at).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		dims := w(cgtx)
		t.Pop()
		rect := image.Rectangle{Min: at, Max: at.Add(dims.Size)}
		r.rects = append(r.rects, rect)
		return rect
	}
	label := func() {
		if r.row.Label == "" {
			return
		}
		name := dsRowLabel(r.row)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, x-gtx.Dp(dsLabelGap)), row)}
		m := op.Record(gtx.Ops)
		dims := th.Label(lgtx, name, kit.Roomy, th.Text)
		call := m.Stop()
		at := op.Offset(image.Pt(0, y+(row-dims.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
	}
	mid := y + (row-control)/2
	switch r.row.Kind {
	case drawings.RowLevels:
		return s.layoutLevels(gtx, th, d, r, y)
	case drawings.RowHeader:
		r.height = gtx.Dp(dsHeader)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, r.height)}
		m := op.Record(gtx.Ops)
		dims := th.Label(lgtx, strings.ToUpper(r.row.Label), kit.Tiny, th.Muted)
		call := m.Stop()
		at := op.Offset(image.Pt(0, y+(r.height-dims.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		at.Pop()
		return r.height
	case drawings.RowLine:
		label()
		c, _ := styleValue(d, r.row.Key).(color.NRGBA)
		w, _ := styleValue(d, "style.width").(float64)
		r.swatch.Open = ds.paletteRow == r && ds.palette.IsOpen(&s.host)
		place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions {
			return kit.SwatchLine(gtx, th, &r.swatch, c, unit.Dp(w))
		})
	case drawings.RowColor:
		label()
		c, _ := styleValue(d, r.row.Key).(color.NRGBA)
		r.swatch.Open = ds.paletteRow == r && ds.palette.IsOpen(&s.host)
		place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions { return kit.Swatch(gtx, th, &r.swatch, c) })
	case drawings.RowCheckColor:
		box := gtx.Dp(dsCheck)
		place(image.Pt(0, y+(row-box)/2), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = max(0, x-gtx.Dp(dsLabelGap))
			dims := r.check.Layout(gtx, th)
			return layout.Dimensions{Size: image.Pt(box, box), Baseline: dims.Baseline}
		})
		c, _ := styleValue(d, r.row.Key).(color.NRGBA)
		r.swatch.Open = ds.paletteRow == r && ds.palette.IsOpen(&s.host)
		place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions { return kit.Swatch(gtx, th, &r.swatch, c) })
	case drawings.RowSelect, drawings.RowWidth:
		label()
		place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions { return r.sel.Layout(gtx, th) })
	case drawings.RowTextStyle:
		// No name: the colour at the row's left and the size after it (compared on 2026-12-09).
		c, _ := styleValue(d, r.row.Key).(color.NRGBA)
		r.swatch.Open = ds.paletteRow == r && ds.palette.IsOpen(&s.host)
		sw := place(image.Pt(0, mid), func(gtx layout.Context) layout.Dimensions { return kit.Swatch(gtx, th, &r.swatch, c) })
		place(image.Pt(sw.Max.X+gtx.Dp(dsPointGap), mid), func(gtx layout.Context) layout.Dimensions { return r.sel.Layout(gtx, th) })
	case drawings.RowAlign:
		label()
		first := place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions { return r.sel.Layout(gtx, th) })
		place(image.Pt(first.Max.X+gtx.Dp(dsPointGap), mid), func(gtx layout.Context) layout.Dimensions { return r.sel2.Layout(gtx, th) })
	case drawings.RowNumber:
		label()
		place(image.Pt(x, mid), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(dsNumber)
			return r.num.Layout(gtx, th, &s.focus)
		})
	case drawings.RowText:
		h := gtx.Dp(dsTextH)
		if alone {
			h = gtx.Dp(dsTextAlone)
		}
		r.height = h + 2*gtx.Dp(8)
		at := image.Pt(0, y+gtx.Dp(8))
		rect := image.Rectangle{Min: at, Max: at.Add(image.Pt(gtx.Dp(dsText), h))}
		// The field is one line until the kit's field has several (Task D54); the box around it is the
		// measured one (25.5).
		line := th.Border
		if r.text.Focused(gtx) {
			line = th.Accent
		}
		kit.Border(gtx, rect, gtx.Dp(8), line)
		pad := gtx.Dp(8)
		t := op.Offset(at.Add(image.Pt(pad, (h-control)/2))).Push(gtx.Ops)
		fgtx := gtx
		fgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(dsText)-2*pad, control)}
		r.text.Bare = true
		r.text.Layout(fgtx, th, &s.focus)
		t.Pop()
		r.rects = append(r.rects, rect)
		return r.height
	case drawings.RowPoint:
		label()
		at := x
		if r.row.Part != drawings.PointBar {
			rect := place(image.Pt(at, mid), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(dsPointPrice)
				return r.price.Layout(gtx, th, &s.focus)
			})
			at = rect.Max.X + gtx.Dp(dsPointGap)
		}
		if r.row.Part != drawings.PointPrice {
			place(image.Pt(at, mid), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(dsPointBar)
				return r.bar.Layout(gtx, th, &s.focus)
			})
		}
	}
	r.height = row
	return row
}

// layoutLevels draws a RowLevels at y: each level's check, value and colour, two levels to a row, and
// returns how high it is.
func (s *Shell) layoutLevels(gtx layout.Context, th *kit.Theme, d *drawings.Drawing, r *dsRow, y int) int {
	ds := &s.dset
	rowH, gap, box := gtx.Dp(dsLevelRow), gtx.Dp(dsLevelGap), gtx.Dp(dsCheck)
	cell := box + gap + gtx.Dp(dsNumber) + gap + gtx.Dp(dsControl)
	place := func(at image.Point, w layout.Widget) {
		t := op.Offset(at).Push(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints.Min = image.Point{}
		dims := w(cgtx)
		t.Pop()
		r.rects = append(r.rects, image.Rectangle{Min: at, Max: at.Add(dims.Size)})
	}
	for i := range r.levels {
		lv := &r.levels[i]
		k := r.row.Key + "." + strconv.Itoa(i)
		x0 := (i % 2) * (cell + gtx.Dp(dsLevelCols))
		top := y + (i/2)*rowH
		mid := top + (rowH-gtx.Dp(dsControl))/2
		place(image.Pt(x0, top+(rowH-box)/2), func(gtx layout.Context) layout.Dimensions {
			lv.check.Layout(gtx, th)
			return layout.Dimensions{Size: image.Pt(box, box)}
		})
		place(image.Pt(x0+box+gap, mid), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = gtx.Dp(dsNumber)
			return lv.value.Layout(gtx, th, &s.focus)
		})
		c, _ := styleValue(d, k+".color").(color.NRGBA)
		lv.swatch.Open = ds.paletteFor == k+".color" && ds.palette.IsOpen(&s.host)
		place(image.Pt(x0+box+gap+gtx.Dp(dsNumber)+gap, mid), func(gtx layout.Context) layout.Dimensions {
			return kit.Swatch(gtx, th, &lv.swatch, c)
		})
	}
	r.height = (len(r.levels) + 1) / 2 * rowH
	return r.height
}

// The choices of Text alignment (RowAlign), as TradingView names them.
var (
	vAligns = []string{"Top", "Middle", "Bottom"}
	hAligns = []string{"Left", "Center", "Right"}
)

// alignOf reads a saved alignment, "top center", into its two choices; what isn't saved is the row's
// defaults, the vertical one first.
func alignOf(saved string, defaults []string) (v, h string) {
	if len(defaults) > 0 {
		v = defaults[0]
	}
	if len(defaults) > 1 {
		h = defaults[1]
	}
	for _, w := range strings.Fields(saved) {
		w = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		switch {
		case slices.Contains(vAligns, w):
			v = w
		case slices.Contains(hAligns, w):
			h = w
		}
	}
	return v, h
}

// dsRowLabel is a row's name as the dialog writes it: a point's says what its fields are, "#1 (price, bar)",
// as TradingView's (compared on 2026-12-09); "(price)" and "(bar)" for a point of one part (P).
func dsRowLabel(r drawings.Row) string {
	if r.Kind != drawings.RowPoint {
		return r.Label
	}
	switch r.Part {
	case drawings.PointPrice:
		return r.Label + " (price)"
	case drawings.PointBar:
		return r.Label + " (bar)"
	}
	return r.Label + " (price, bar)"
}
