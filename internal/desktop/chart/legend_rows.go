package chart

import (
	"image"
	"image/color"
	"strconv"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
)

// The indicators' rows, the button that hides them and the notes, in dp. The rows and the button are
// TradingView's (measurements file, section 7.1); the notes are the browser version's (.legend .note of
// web/css/app.css).
const (
	legendArgsGap = 3.0 // between an indicator's name and its inputs
	legendButtonW = 28.0
	legendButtonH = 22.0
	legendButtonR = 2.0 // of the fill under a button
	legendIcon    = 18.0
	legendButtons = 4 // Hide, Settings, Remove, and More on a compare's row; the volume's row has no Settings
	// The box of the buttons is n buttons wide, then 1 dp of margin after the last one and the border.
	legendBoxExtra = 2

	toggleX      = 5.0 // from the rows' left edge
	toggleGap    = 3.0 // above and below the button
	toggleW      = 29.0
	toggleH      = 21.0
	toggleRadius = 3.0
	toggleIcon   = 15.0
	toggleArrowW = 19.0 // the arrow's part of the button while the rows are hidden, before their number
	toggleNumPad = 4.0  // after the number
	noteText     = 11   // sp
	noteRowH     = 20.0
	noteWidth    = 420.0
)

// rowSpec is a row of the legend that is laid out as an indicator's: the volume's, or a study's.
type rowSpec struct {
	id     string       // what its LegendEvents have as Study; without one the row has no buttons
	parts  []legendPart // the name, the inputs if args, and then the values
	args   bool
	hidden bool // the first button is Show, and stays on the row
	// noSettings leaves Settings out of the buttons: the volume's row, whose volume has no settings yet.
	noSettings bool
	loading    bool // loading dots follow
	// compare is a compare's row (measurements 31.6): its exchange in the name's colour, the More button after
	// the others, and under the pointer the title and the buttons on the pane's fill with no border.
	compare bool
	// more is an indicator's row with the More button (Chart.StudyMore).
	more bool
}

// hasRow is whether s has a row in the legend. Every study has one, also while it is hidden, failed or
// waiting for its values, except an overlay line that isn't drawn for want of a value for each bar.
func (c *Chart) hasRow(s *Study) bool {
	if s.exact {
		for i := range s.Series {
			if len(s.Series[i].Values) != len(c.disp.bars) {
				return false
			}
		}
	}
	return true
}

// studySpecs appends the row of each study of the pane, for display bar bar.
func (c *Chart) studySpecs(dst []rowSpec, f *frame, pane, bar int) []rowSpec {
	for k := range c.studies {
		if s := &c.studies[k]; s.Pane == pane && c.hasRow(s) {
			dst = append(dst, rowSpec{
				id: s.ID, parts: c.studyParts(nil, s, bar, f.studyDecimals(pane)), args: s.Args != "",
				hidden: s.Hidden, loading: s.Pending && !s.Hidden && s.Err == "", more: c.StudyMore,
			})
		}
	}
	return dst
}

// compareSpecs appends the row of each compare of the pane, for display bar bar.
func (c *Chart) compareSpecs(dst []rowSpec, f *frame, pane, bar int) []rowSpec {
	for k := range c.compares {
		if c.comparePane(k) == pane {
			cs := &c.compares[k]
			dst = append(dst, rowSpec{
				id: comparePrefix + cs.Symbol, parts: c.compareParts(nil, k, bar, pointed(f)), args: compareExchange(cs.Symbol) != "",
				hidden: cs.Hidden, compare: true,
			})
		}
	}
	return dst
}

// studyParts appends to dst what s's row says for display bar bar: the name, the inputs if it has any,
// and then each series' value in its colour and its study's precision, dec being the symbol's, or "∅" without one, as TradingView has it. A study that
// failed has its error for the values, and one that is hidden or waits for its values has none.
func (c *Chart) studyParts(dst []legendPart, s *Study, bar, dec int) []legendPart {
	th := &c.Theme
	part := func(str string, col color.NRGBA) legendPart {
		return legendPart{text: str, col: col, size: legendText, weight: font.Normal}
	}
	value := func(str string, col color.NRGBA) legendPart {
		p := part(str, col)
		p.perBar = true
		return p
	}
	nameCol, argsCol := th.Legend, th.LegendArgs
	if s.Hidden {
		nameCol, argsCol = th.LegendOff, th.LegendOff
	}
	dst = append(dst, part(s.Name, nameCol))
	if s.Args != "" {
		dst = append(dst, part(s.Args, argsCol))
	}
	switch {
	case s.Hidden:
	case s.Err != "":
		dst = append(dst, part(s.Err, th.Down))
	case s.Pending:
	default:
		for k := range s.Series {
			sr := &s.Series[k]
			if bar >= len(sr.Values) || !finite(sr.Values[bar]) {
				dst = append(dst, value(noValue, th.Legend))
				continue
			}
			col := sr.Color
			if sr.Kind == HistogramSeries {
				col = sr.colorAt(bar)
			}
			dst = append(dst, value(studyLabel(s.VolumeFormat, s.Precision, dec, sr.Values[bar]), withAlpha(col, 255)))
		}
	}
	return dst
}

// legendRow draws the row of spec with its top at y: the name, the inputs, the values 6 dp apart, and
// the loading dots of a row that waits for its values. Behind them is a veil of the pane's colour.
//
// Under the pointer the name is in a box with a border, and the buttons Hide, Settings and Remove are in
// another one beside it, over the values. A hidden row has the first of them, Show, away from the pointer
// too. A row without an id has no buttons and doesn't take the pointer.
//
// Where the row doesn't fit in area its texts are cut off with "…" and the values that don't fit whole are left
// out.
func (c *Chart) legendRow(gtx layout.Context, f *frame, spec *rowSpec, area image.Rectangle, y int) {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	x0, h := f.px(legendX), f.px(legendRowH)
	hovered := spec.id != "" && l.hover.ok && l.hover.study == spec.id

	// The texts are laid out before anything is drawn, as their fill goes under them.
	var buf [8]piece
	pieces := buf[:0]
	for _, p := range c.fitRow(gtx, f, spec, area.Max.X) {
		pieces = append(pieces, c.partPiece(gtx, &p))
	}
	put := func(p piece, x int) int {
		l.drew(p, image.Pt(x, y+(h-p.size.Y)/2))
		drawAt(ops, p.call, image.Pt(x, y+(h-p.size.Y)/2))
		return x + p.size.X
	}
	name, values := pieces[0], pieces[1:]
	titleEnd := x0 + f.px(legendPad) + name.size.X
	var args piece
	if spec.args {
		args, values = values[0], values[1:]
		titleEnd += f.px(legendArgsGap) + args.size.X
	}
	titleEnd += f.px(legendTitlePad)
	gap, step := f.px(legendValueGap), f.px(legendValueStep)
	end := titleEnd
	if len(values) > 0 {
		end += 2*gap + (len(values)-1)*step
		for _, v := range values {
			end += v.size.X
		}
	}
	if spec.loading {
		end += f.px(loadingGap + 2*loadingPitch + loadingDot + legendValueGap)
	}
	var actsBuf [legendButtons]legendAction
	acts := actsBuf[:0]
	eye := icons.Eye
	if spec.hidden {
		eye = icons.EyeOff
	}
	acts = append(acts, legendAction{ActHide, eye})
	if !spec.noSettings {
		acts = append(acts, legendAction{ActSettings, icons.Settings})
	}
	acts = append(acts, legendAction{ActRemove, icons.Close})
	if spec.compare || spec.more {
		acts = append(acts, legendAction{ActMore, icons.More})
	}
	buttons := image.Rectangle{}
	switch {
	case spec.id == "":
	case hovered:
		buttons = image.Rect(titleEnd, y, titleEnd+f.px(legendButtonW*float64(len(acts))+legendBoxExtra), y+h)
	case spec.hidden:
		buttons = image.Rect(titleEnd, y, titleEnd+f.px(legendButtonW), y+h)
	}
	row := image.Rect(x0, y, max(end, buttons.Max.X), y+h)

	// The fills: a veil of the pane's colour under the text, and under the pointer the title's box.
	title := image.Rect(x0, y, titleEnd, y+h)
	line, rad := f.lineWidth(), f.px(legendRadius)
	switch {
	case hovered && spec.compare:
		paint.FillShape(ops, th.LegendVeil, clip.Rect(image.Rect(titleEnd, y, row.Max.X, y+h)).Op())
		paint.FillShape(ops, th.Bg, kept.RRect(clip.RRect{Rect: title, NW: rad, SW: rad}))
		l.fills = append(l.fills, legendFill{title, th.Bg})
	case hovered:
		paint.FillShape(ops, th.LegendVeil, clip.Rect(image.Rect(titleEnd, y, row.Max.X, y+h)).Op())
		paint.FillShape(ops, th.LegendBorder, kept.RRect(clip.RRect{Rect: title, NW: rad, SW: rad}))
		in := image.Rect(title.Min.X+line, title.Min.Y+line, title.Max.X, title.Max.Y-line)
		paint.FillShape(ops, th.Bg, kept.RRect(clip.RRect{Rect: in, NW: rad - line, SW: rad - line}))
	default:
		paint.FillShape(ops, th.LegendVeil, clip.Rect(row).Op())
	}

	x := put(name, x0+f.px(legendPad))
	if spec.args {
		put(args, x+f.px(legendArgsGap))
	}
	x = titleEnd + gap
	for _, v := range values {
		x = put(v, x) + step
	}
	if spec.loading {
		c.loadingDots(gtx, f, titleEnd, y+h/2)
	}

	if spec.id == "" {
		return
	}
	l.hit(legendTarget{act: actRow, study: spec.id, ok: true}, row.Intersect(area))
	if buttons.Empty() {
		return
	}
	switch {
	case hovered && spec.compare:
		paint.FillShape(ops, th.Bg, kept.RRect(clip.RRect{Rect: buttons, NE: rad, SE: rad}))
		l.fills = append(l.fills, legendFill{buttons, th.Bg})
	case hovered:
		paint.FillShape(ops, th.LegendBorder, kept.RRect(clip.RRect{Rect: buttons, NE: rad, SE: rad}))
		in := image.Rect(buttons.Min.X, buttons.Min.Y+line, buttons.Max.X-line, buttons.Max.Y-line)
		paint.FillShape(ops, th.Bg, kept.RRect(clip.RRect{Rect: in, NE: rad - line, SE: rad - line}))
	}
	for k, b := range acts {
		r := image.Rect(titleEnd+f.px(legendButtonW*float64(k)), y, titleEnd+f.px(legendButtonW*float64(k+1)), y+h)
		if r.Min.X >= buttons.Max.X {
			break // a hidden study's row has only the first until the pointer is on it
		}
		t := legendTarget{act: b.act, study: spec.id, ok: true}
		c.legendButton(gtx, f, t, r, b.icon, legendIcon, th.Legend)
		l.hit(t, r.Intersect(area))
	}
}

// fitRow is spec's parts as they fit before x1.
func (c *Chart) fitRow(gtx layout.Context, f *frame, spec *rowSpec, x1 int) []legendPart {
	parts := spec.parts
	x := f.px(legendX) + f.px(legendPad)
	names := 1
	if spec.args {
		names = 2
	}
	width := func(k int) int { return c.partPiece(c.measuring(gtx), &parts[k]).size.X }
	var cut []legendPart // a copy, once something is cut
	for k := range parts {
		end := x1
		switch {
		case k == names:
			x += f.px(legendTitlePad) + f.px(legendValueGap)
		case k > names:
			x += f.px(legendValueStep)
		case k == 1:
			x += f.px(legendArgsGap)
		}
		if k < names {
			end -= f.px(legendTitlePad)
		}
		w := width(k)
		if x+w <= end {
			x += w
			continue
		}
		cut = append([]legendPart(nil), parts[:k]...)
		p := parts[k]
		switch {
		case k < names || !p.perBar: // a name, the inputs or an error
			p = c.elided(gtx, p, end-x)
		default:
			p.text, p.perBar, p.col = ellipsis, false, c.Theme.Legend
			p = c.elided(gtx, p, end-x)
		}
		if p.text != "" || k < names {
			cut = append(cut, p)
		}
		if k == 0 && spec.args { // the row needs its inputs, which have no room
			p.text = ""
			cut = append(cut, p)
		}
		return cut
	}
	return parts
}

// legendAction is a button of a legend row: what it reports and its icon.
type legendAction struct {
	act  LegendAct
	icon *icons.Icon
}

// legendButton draws a button of a row in r, a row high: under the pointer it has a fill, which is 1 dp
// less high than the row at each end, and another one while it is pressed.
func (c *Chart) legendButton(gtx layout.Context, f *frame, t legendTarget, r image.Rectangle, ic *icons.Icon, size float64, col color.NRGBA) {
	th, l := &c.Theme, &c.leg
	if l.hover == t {
		fill := th.LegendButtonHover
		if l.press == t {
			fill = th.LegendButtonDown
		}
		top := r.Min.Y + (r.Dy()-f.px(legendButtonH))/2
		in := image.Rect(r.Min.X, top, r.Max.X, top+f.px(legendButtonH))
		paint.FillShape(gtx.Ops, fill, kept.RRect(clip.UniformRRect(in, f.px(legendButtonR))))
		l.fills = append(l.fills, legendFill{in, fill})
	}
	if ic == nil {
		return
	}
	px := f.px(size)
	o := op.Offset(image.Pt(r.Min.X+(r.Dx()-px)/2, r.Min.Y+(r.Dy()-px)/2)).Push(gtx.Ops)
	ic.Draw(gtx, unit.Dp(size), col)
	o.Pop()
}

// legendToggle draws the button under the price pane's rows that hides them and shows them again, 3 dp
// below y, and returns where what follows it starts. While the rows are hidden its arrow points down and
// it says how many there are.
func (c *Chart) legendToggle(gtx layout.Context, f *frame, area image.Rectangle, y int, collapsed bool, folded int) int {
	if !collapsed {
		folded = 0
	}
	return c.toggleButton(gtx, f, legendTarget{act: ActCollapse, ok: true}, area, f.px(legendX+toggleX), y, folded)
}

// toggleButton draws legendToggle's button for t with its left edge at x, with the number of hidden rows, or 0 while they show.
func (c *Chart) toggleButton(gtx layout.Context, f *frame, t legendTarget, area image.Rectangle, x, y, hidden int) int {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	collapsed := hidden > 0
	top, h := y+f.px(toggleGap), f.px(toggleH)
	line := f.lineWidth()
	w, arrowW, icon := f.px(toggleW), f.px(toggleW)-2*line, icons.ChevronUp
	var num op.CallOp
	var numSize image.Point
	if collapsed {
		num, numSize = c.text(gtx, strconv.Itoa(hidden), legendText, th.Legend, font.Normal)
		arrowW, icon = f.px(toggleArrowW), icons.ChevronDown
		w = 2*line + arrowW + numSize.X + f.px(toggleNumPad)
	}
	r := image.Rect(x, top, x+w, top+h)
	shape := clip.UniformRRect(r, f.px(toggleRadius))
	paint.FillShape(ops, th.LegendToggle, kept.RRect(shape))
	arrow := th.Legend
	if l.hover == t {
		paint.FillShape(ops, th.LegendToggleHover, kept.RRect(shape))
		arrow = th.LegendToggleArrow
	}
	// The border is the half of a line twice its width that is inside the button.
	in := kept.RRect(shape).Push(ops)
	paint.FillShape(ops, th.LegendBorder, clip.Stroke{Path: kept.RRectPath(shape), Width: float32(2 * line)}.Op())
	in.Pop()

	px := f.px(toggleIcon)
	o := op.Offset(image.Pt(x+line+(arrowW-px)/2, top+(h-px)/2)).Push(ops)
	icon.Draw(gtx, toggleIcon, arrow)
	o.Pop()
	if collapsed {
		drawAt(ops, num, image.Pt(x+line+arrowW, top+(h-numSize.Y)/2))
	}
	l.hit(t, r.Intersect(area))
	return top + h + f.px(toggleGap)
}

// chipText is the chip for n rows that don't fit, and chipWidth how wide it is with the legend's paddings.
func chipText(n int) string { return "+" + strconv.Itoa(n) }

func (c *Chart) chipWidth(gtx layout.Context, f *frame, n int) int {
	return c.measuredText(gtx, chipText(n)) + f.px(legendPad+legendTitlePad)
}

// measuredText is how wide s is in the legend's rows.
func (c *Chart) measuredText(gtx layout.Context, s string) int {
	_, size := c.text(c.measuring(gtx), s, legendText, c.Theme.Legend, font.Normal)
	return size.X
}

// measuring is gtx for texts that are only measured: their ops go nowhere.
func (c *Chart) measuring(gtx layout.Context) layout.Context {
	c.leg.scratch.Reset()
	gtx.Ops = &c.leg.scratch
	return gtx
}

// legendChip draws the chip for the n rows that aren't shown, in a row at (x, y): "+2", as an indicator's name
// is written, with the fill of a button under the pointer.
func (c *Chart) legendChip(gtx layout.Context, f *frame, t legendTarget, n int, area image.Rectangle, x, y int) {
	th, l, ops := &c.Theme, &c.leg, gtx.Ops
	r := image.Rect(x, y, x+c.chipWidth(gtx, f, n), y+f.px(legendRowH))
	fill := th.LegendVeil
	if l.hover == t {
		fill = th.LegendButtonHover
		if l.press == t {
			fill = th.LegendButtonDown
		}
	}
	in := image.Rect(r.Min.X, r.Min.Y+f.px(1), r.Max.X, r.Min.Y+f.px(1+legendButtonH))
	paint.FillShape(ops, fill, kept.RRect(clip.UniformRRect(in, f.px(legendButtonR))))
	call, size := c.text(gtx, chipText(n), legendText, th.Legend, font.Normal)
	at := image.Pt(x+f.px(legendPad), y+(r.Dy()-size.Y)/2)
	l.drew(piece{call, size, chipText(n)}, at)
	drawAt(ops, call, at)
	l.hit(t, r.Intersect(area))
}

// legendNotes draws the notes from y down, each on as many lines as it needs to stay within 420 dp and
// within the legend's area.
func (c *Chart) legendNotes(gtx layout.Context, f *frame, area image.Rectangle, y int) {
	x, h := f.px(legendX+legendPad), f.px(noteRowH)
	width := min(f.px(noteWidth), area.Max.X-x)
	for _, note := range c.Notes {
		y += h * c.wrapped(gtx, note, noteText, c.Theme.LegendNote, width, h, image.Pt(x, y))
	}
}

// wrapped draws s from at down on as many lines as it needs to stay within width, broken between words,
// each line lineH high with its text in the middle, and returns how many lines there are.
func (c *Chart) wrapped(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, width, lineH int, at image.Point) int {
	fnt := c.Theme.Font
	fnt.Weight = c.Theme.SmallWeight
	c.shaper.LayoutString(text.Parameters{Font: fnt, PxPerEm: fixed.I(gtx.Sp(size)), MaxWidth: max(width, 1), Locale: gtx.Locale}, s)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	line, top, base := 0, -1, 0
	var buf [32]text.Glyph
	path := buf[:0]
	flush := func() {
		if len(path) > 0 {
			o := op.Affine(f32.AffineId().Offset(f32.Pt(float32(path[0].X)/64, float32(line*lineH+top+base)))).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, col, clip.Outline{Path: c.shaper.Shape(path)}.Op())
			o.Pop()
			path = path[:0]
		}
	}
	for g, ok := c.shaper.NextGlyph(); ok; g, ok = c.shaper.NextGlyph() {
		if top < 0 {
			base = g.Ascent.Ceil()
			top = (lineH - base - g.Descent.Ceil()) / 2
		}
		path = append(path, g)
		end := g.Flags&text.FlagLineBreak != 0
		if end || len(path) == cap(path) {
			flush()
		}
		if end {
			line++
		}
	}
	if len(path) > 0 {
		flush()
		line++
	}
	return line
}

// valueText is Chart.text for a value of the legend that is another one for each bar.
//
// Gio keeps the path of a run of glyphs, and builds a new one for a text it hasn't drawn yet, which is
// what a price or an indicator's value is each time the crosshair moves to another bar: 40 KB or so for
// each. So a value is painted glyph by glyph, each from a path that is kept: the glyph after a space, at
// one of eight places between two pixels. The place is in the path because Gio's renderer keeps a path's
// pixels whatever its offset is (v0.10.3, gpu.go), so the offsets here are whole pixels. A glyph is at
// most 1/16 px from where the shaper put it.
func (c *Chart) valueText(gtx layout.Context, s string, size unit.Sp, col color.NRGBA, w font.Weight) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	fnt := c.Theme.Font
	fnt.Weight = w
	params := text.Parameters{Font: fnt, PxPerEm: fixed.I(gtx.Sp(size)), MaxLines: 1, MaxWidth: 1 << 20, Locale: gtx.Locale}
	space := c.spaceGlyph(params)
	c.shaper.LayoutString(params, s)
	var box image.Rectangle
	for g, more := c.shaper.NextGlyph(); more; g, more = c.shaper.NextGlyph() {
		r := image.Rect(g.X.Floor(), int(g.Y)-g.Ascent.Ceil(), (g.X + g.Advance).Ceil(), int(g.Y)+g.Descent.Ceil())
		if box == (image.Rectangle{}) {
			box = r
		}
		box = box.Union(r)
		whole, phase := g.X.Floor(), (int(g.X&63)+4)/8
		if phase == 8 {
			whole, phase = whole+1, 0
		}
		pair := [2]text.Glyph{{ID: space}, {ID: g.ID, X: fixed.Int26_6(phase * 8), Offset: g.Offset}}
		at := op.Offset(image.Pt(whole, int(g.Y))).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: c.shaper.Shape(pair[:])}.Op())
		at.Pop()
	}
	return m.Stop(), box.Size()
}

// spaceKey is a size and weight of text, for the space's glyph in it.
type spaceKey struct {
	ppem   fixed.Int26_6
	weight font.Weight
}
