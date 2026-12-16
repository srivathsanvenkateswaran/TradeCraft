package kit

import (
	"image"
	"image/color"
	"io"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"golang.org/x/image/math/fixed"

	"tradecraft/internal/desktop/fonts"
	"tradecraft/internal/desktop/icons"
)

// CodeEditor is a text of many lines to write code in: line numbers at the left, JavaScript's colours from
// tokens, undo and redo, find (⌘F), Tab and ⇧Tab that indent the selected lines, and Enter that keeps the
// line's indent. It is where tradingview.com has its Pine Editor (measurements 32.4: numbers in a column 39
// wide, 13 px text on lines of 18 in a fixed-width font). The caller keeps it between frames.
//
// It keeps its text as lines and shapes, colours and draws only those in view, so that a frame of a long
// file costs what a short one's does. The font is Go Mono with every character in a cell of one width; a
// character that the font doesn't have is drawn from Inter in the same cell.
//
// While it has the keyboard every key that edits text is its own, and so are ⌘S, which SaveAsked reports,
// and ⌘F. A window with shortcuts gives it its FocusSet in Focus, whose Typing is then true, as for a text
// field; a page's copy, cut and paste events reach it through that set too.
type CodeEditor struct {
	// Focus is the window's FocusSet. The find field is laid out with it.
	Focus *FocusSet

	lines       []string
	cur, anchor cpos // the caret, and the selection's other end
	wantCol     int  // the column the arrows up and down keep, -1 for the caret's own
	ver         uint64

	ops   []editOp // what was done since SetText
	at    int      // how many of them the text has
	clean int      // at as of SetText or Saved; -1 when that text can't be come back to

	states []jsState // what each line starts in, for those before valid
	valid  int

	scrollX, scrollY int // in px
	toCaret          bool
	focused, wanted  bool
	hovered          bool
	ptr              byte
	dragging         bool
	pressAt          time.Duration
	pressPos         cpos
	clicks           int
	sc               scroller
	bar              Scrollbar
	blink            time.Time
	mark             int // the line marked as an error, from 1; 0 for none
	saveAsked        bool
	edits            []EditCommand
	replaces         []string

	find finder

	shaper *text.Shaper
	cell   fixed.Int26_6 // a character's width at cellAt px per em
	cellAt int
	ascent int

	// What the window was last told of the selection, and what it believes it to be.
	told      key.Range
	toldCaret f32.Point
	toldKey   selKey
	ime       key.Range
	echo      key.Range // the selection the window says after an edit it made itself
	snippet   key.Snippet
	offLine   int // offOf's and posOf's memory: line offLine starts at rune offAt of the text at offVer
	offAt     int
	offVer    uint64

	drawn int     // the lines the last frame drew, for tests
	disp  []byte  // a line as it is drawn: tabs as spaces
	kinds []uint8 // the kind of each of its characters
	path  []text.Glyph
}

// cpos is a place in the text: a line, and a byte of it.
type cpos struct{ line, col int }

func (a cpos) before(b cpos) bool { return a.line < b.line || a.line == b.line && a.col < b.col }

type selKey struct {
	cur, anchor cpos
	ver         uint64
}

// editOp is one edit: at at, removed went and added came. before and after are the caret and the
// selection's other end around it.
type editOp struct {
	at             cpos
	removed, added string
	before, after  [2]cpos
	typed          bool // typed text, which the next typed text joins
}

// finder is the find field and what it found.
type finder struct {
	on, want bool
	field    TextField
	close    Button
	query    string
	ver      uint64
	matches  []cmatch
	current  int
}

type cmatch struct{ line, start, end int }

// The editor's lengths in dp and sp (32.4), and what wasn't measured (P).
const (
	codeLine     = 18
	codeText     = 13
	codeGutter   = 39
	codeGutterIn = 8   // from a number's end to the column's right edge (P)
	codePad      = 8   // from the column to the text (P)
	codeTab      = 2   // a Tab's spaces, as today's browser version types
	codeTabStop  = 4   // a tab character's stops (P)
	codeFindW    = 300 // the find field's box (P)
	codeFindH    = 44
	codeBlink    = 500 * time.Millisecond
)

// SetText gives the editor a text, with the caret at its start and nothing to undo.
func (e *CodeEditor) SetText(s string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	e.lines = strings.Split(s, "\n")
	e.cur, e.anchor, e.wantCol = cpos{}, cpos{}, -1
	e.ops, e.at, e.clean = nil, 0, 0
	e.valid, e.scrollX, e.scrollY, e.mark = 0, 0, 0, 0
	e.ver++
	e.offLine, e.offAt, e.offVer = 0, 0, e.ver
}

// Text is the editor's text, its lines joined with "\n".
func (e *CodeEditor) Text() string { return strings.Join(e.lines, "\n") }

// Changed is whether the text isn't the one SetText gave or Saved last marked. Undo back to that text makes
// it false again.
func (e *CodeEditor) Changed() bool { return e.at != e.clean }

// Saved marks the text as it is as the saved one, for Changed.
func (e *CodeEditor) Saved() { e.clean = e.at }

// SaveAsked is whether ⌘S was pressed in the editor since the last call.
func (e *CodeEditor) SaveAsked() bool {
	asked := e.saveAsked
	e.saveAsked = false
	return asked
}

// Caret is the caret's line and column, both from 1; the column counts characters.
func (e *CodeEditor) Caret() (line, col int) {
	return e.cur.line + 1, utf8.RuneCountInString(e.line(e.cur.line)[:e.cur.col]) + 1
}

// SelectedText is the selected text, "" for none.
func (e *CodeEditor) SelectedText() string {
	from, to := e.selection()
	return e.textIn(from, to)
}

// Focused is whether the editor had the keyboard at its last Layout.
func (e *CodeEditor) Focused() bool { return e.focused }

// TakeFocus gives the editor the keyboard at its next Layout.
func (e *CodeEditor) TakeFocus() { e.wanted = true }

// Finding is whether the find field is open, and Matches how many places it found.
func (e *CodeEditor) Finding() bool { return e.find.on }
func (e *CodeEditor) Matches() int  { return len(e.find.matches) }

// Mark draws line, counted from 1, as the place of an error, and brings it into view; 0 marks none.
func (e *CodeEditor) Mark(line int) {
	if line < 0 || line > len(e.lines) {
		line = 0
	}
	if e.mark = line; line > 0 {
		e.cur = cpos{line - 1, 0}
		e.anchor, e.toCaret = e.cur, true
	}
}

// Marked is the line Mark was given.
func (e *CodeEditor) Marked() int { return e.mark }

func (e *CodeEditor) line(i int) string {
	if i < 0 || i >= len(e.lines) {
		return ""
	}
	return e.lines[i]
}

// selection is the selection's ends in the text's order.
func (e *CodeEditor) selection() (from, to cpos) {
	if e.cur.before(e.anchor) {
		return e.cur, e.anchor
	}
	return e.anchor, e.cur
}

// textIn is the text from from to before to.
func (e *CodeEditor) textIn(from, to cpos) string {
	if from.line == to.line {
		return e.line(from.line)[from.col:to.col]
	}
	var b strings.Builder
	b.WriteString(e.line(from.line)[from.col:])
	for i := from.line + 1; i < to.line; i++ {
		b.WriteByte('\n')
		b.WriteString(e.lines[i])
	}
	b.WriteByte('\n')
	b.WriteString(e.line(to.line)[:to.col])
	return b.String()
}

// endOf is where a text that starts at at ends.
func endOf(at cpos, s string) cpos {
	if n := strings.Count(s, "\n"); n > 0 {
		return cpos{at.line + n, len(s) - strings.LastIndexByte(s, '\n') - 1}
	}
	return cpos{at.line, at.col + len(s)}
}

// put replaces the text from from to before to with s and returns where s ends. It records nothing.
func (e *CodeEditor) put(from, to cpos, s string) cpos {
	head, tail := e.line(from.line)[:from.col], e.line(to.line)[to.col:]
	end := endOf(from, s)
	if from.line == to.line && end.line == from.line {
		e.lines[from.line] = head + s + tail
	} else {
		parts := strings.Split(s, "\n")
		parts[0] = head + parts[0]
		parts[len(parts)-1] += tail
		e.lines = slices.Replace(e.lines, from.line, to.line+1, parts...)
	}
	e.ver++
	e.valid = min(e.valid, from.line+1)
	if from.line < e.offLine {
		e.offLine, e.offAt = 0, 0
	}
	e.offVer = e.ver
	if e.mark > 0 {
		e.mark = 0 // the error was of the text before
	}
	return end
}

// edit replaces from to before to with s as one step of undo, and puts the caret after it.
func (e *CodeEditor) edit(from, to cpos, s string, typed bool) {
	if from == to && s == "" {
		return
	}
	op := editOp{at: from, removed: e.textIn(from, to), added: s, before: [2]cpos{e.cur, e.anchor}, typed: typed}
	end := e.put(from, to, s)
	e.cur, e.anchor, e.wantCol, e.toCaret = end, end, -1, true
	op.after = [2]cpos{end, end}
	e.record(op)
}

// record adds op to what undo takes back. Typed text joins the typed text right before it, unless it
// starts a word or that text is the saved one's last step. Typed text that replaces the end of the typed
// text right before it, as an input method replaces what it composes ("n", then "に"), joins it too.
func (e *CodeEditor) record(op editOp) {
	if e.clean > e.at {
		e.clean = -1
	}
	e.ops = e.ops[:e.at]
	if n := len(e.ops); n > 0 && op.typed && op.removed != "" && e.clean != e.at {
		last := &e.ops[n-1]
		if last.typed && op.at.line == last.at.line && op.at.col >= last.at.col && !strings.Contains(last.added, "\n") &&
			!strings.Contains(op.removed, "\n") && op.at.col+len(op.removed) == last.at.col+len(last.added) {
			last.added = last.added[:op.at.col-last.at.col] + op.added
			last.after = op.after
			return
		}
	}
	if n := len(e.ops); n > 0 && op.typed && op.removed == "" && e.clean != e.at {
		last := &e.ops[n-1]
		if last.typed && last.removed == "" && endOf(last.at, last.added) == op.at &&
			!strings.ContainsAny(op.added, " \t\n") && !strings.Contains(last.added, "\n") {
			last.added += op.added
			last.after = op.after
			return
		}
	}
	e.ops = append(e.ops, op)
	e.at = len(e.ops)
}

// undo takes the last step back, or with redo does the next one again.
func (e *CodeEditor) undo(redo bool) {
	if redo {
		if e.at >= len(e.ops) {
			return
		}
		op := &e.ops[e.at]
		e.put(op.at, endOf(op.at, op.removed), op.added)
		e.cur, e.anchor = op.after[0], op.after[1]
		e.at++
	} else {
		if e.at == 0 {
			return
		}
		e.at--
		op := &e.ops[e.at]
		e.put(op.at, endOf(op.at, op.added), op.removed)
		e.cur, e.anchor = op.before[0], op.before[1]
	}
	e.wantCol, e.toCaret = -1, true
}

// insert types s in the place of the selection.
func (e *CodeEditor) insert(s string, typed bool) {
	from, to := e.selection()
	e.edit(from, to, strings.ReplaceAll(s, "\r\n", "\n"), typed)
}

// offOf is how many characters of the text are before p, a line's end counting as one.
func (e *CodeEditor) offOf(p cpos) int {
	if e.offVer != e.ver || p.line < e.offLine {
		e.offLine, e.offAt, e.offVer = 0, 0, e.ver
	}
	for e.offLine < p.line && e.offLine < len(e.lines) {
		e.offAt += utf8.RuneCountInString(e.lines[e.offLine]) + 1
		e.offLine++
	}
	return e.offAt + utf8.RuneCountInString(e.line(p.line)[:p.col])
}

// posOf is the place that has off characters before it.
func (e *CodeEditor) posOf(off int) cpos {
	if e.offVer != e.ver || off < e.offAt {
		e.offLine, e.offAt, e.offVer = 0, 0, e.ver
	}
	for e.offLine < len(e.lines)-1 {
		n := utf8.RuneCountInString(e.lines[e.offLine]) + 1
		if e.offAt+n > off {
			break
		}
		e.offAt += n
		e.offLine++
	}
	line := e.line(e.offLine)
	col := 0
	for k := off - e.offAt; k > 0 && col < len(line); k-- {
		_, n := utf8.DecodeRuneInString(line[col:])
		col += n
	}
	return cpos{e.offLine, col}
}

func normRange(r key.Range) key.Range {
	if r.Start > r.End {
		r.Start, r.End = r.End, r.Start
	}
	return r
}

// visCol is the column a place is drawn in: a tab goes to the next stop.
func visCol(line string, col int) int {
	v := 0
	for i := 0; i < col && i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		if r == '\t' {
			v += codeTabStop - v%codeTabStop
		} else {
			v++
		}
		i += n
	}
	return v
}

// colAt is the byte of line that is drawn nearest to column v.
func colAt(line string, v int) int {
	at := 0
	for i := 0; i < len(line); {
		r, n := utf8.DecodeRuneInString(line[i:])
		w := 1
		if r == '\t' {
			w = codeTabStop - at%codeTabStop
		}
		if at+w > v {
			if 2*(v-at) >= w {
				return i + n
			}
			return i
		}
		at += w
		i += n
	}
	return len(line)
}

func wordByte(c byte) bool { return identPart(c) }

// wordLeft and wordRight are where a word's move from col goes in line.
func wordLeft(line string, col int) int {
	for col > 0 && !wordByte(line[col-1]) {
		col--
	}
	for col > 0 && wordByte(line[col-1]) {
		col--
	}
	return col
}

func wordRight(line string, col int) int {
	for col < len(line) && !wordByte(line[col]) {
		col++
	}
	for col < len(line) && wordByte(line[col]) {
		col++
	}
	return col
}

// left and right are the place one character before and after p.
func (e *CodeEditor) left(p cpos) cpos {
	if p.col > 0 {
		_, n := utf8.DecodeLastRuneInString(e.line(p.line)[:p.col])
		return cpos{p.line, p.col - n}
	}
	if p.line > 0 {
		return cpos{p.line - 1, len(e.lines[p.line-1])}
	}
	return p
}

func (e *CodeEditor) right(p cpos) cpos {
	if line := e.line(p.line); p.col < len(line) {
		_, n := utf8.DecodeRuneInString(line[p.col:])
		return cpos{p.line, p.col + n}
	}
	if p.line < len(e.lines)-1 {
		return cpos{p.line + 1, 0}
	}
	return p
}

// move puts the caret at p, and the selection's other end too unless extend.
func (e *CodeEditor) move(p cpos, extend bool) {
	e.cur = p
	if !extend {
		e.anchor = p
	}
	e.toCaret = true
}

// vertical moves the caret by lines, keeping its column.
func (e *CodeEditor) vertical(by int, extend bool) {
	if e.wantCol < 0 {
		e.wantCol = visCol(e.line(e.cur.line), e.cur.col)
	}
	want := e.wantCol
	line := min(max(e.cur.line+by, 0), len(e.lines)-1)
	p := cpos{line, colAt(e.lines[line], want)}
	if e.cur.line+by < 0 {
		p.col = 0
	} else if e.cur.line+by > len(e.lines)-1 {
		p.col = len(e.lines[line])
	}
	e.move(p, extend)
	e.wantCol = want
}

// indent gives the selected lines codeTab more spaces at their start, or with out takes as many away, as
// one step of undo. The selection stays on the same text.
func (e *CodeEditor) indent(out bool) {
	from, to := e.selection()
	last := to.line
	if to.col == 0 && to.line > from.line {
		last-- // a selection that ends at a line's start doesn't have that line
	}
	pad := strings.Repeat(" ", codeTab)
	var b strings.Builder
	shift := func(p cpos, line int, by int) cpos {
		if p.line == line {
			p.col = max(0, p.col+by)
		}
		return p
	}
	cur, anchor := e.cur, e.anchor
	for i := from.line; i <= last; i++ {
		line := e.lines[i]
		by := 0
		switch {
		case !out:
			if line != "" {
				line, by = pad+line, codeTab
			}
		case strings.HasPrefix(line, "\t"):
			line, by = line[1:], -1
		default:
			n := 0
			for n < codeTab && n < len(line) && line[n] == ' ' {
				n++
			}
			line, by = line[n:], -n
		}
		cur, anchor = shift(cur, i, by), shift(anchor, i, by)
		if i > from.line {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	start, end := cpos{from.line, 0}, cpos{last, len(e.lines[last])}
	if b.String() == e.textIn(start, end) {
		return
	}
	op := editOp{at: start, removed: e.textIn(start, end), added: b.String(), before: [2]cpos{e.cur, e.anchor}, after: [2]cpos{cur, anchor}}
	e.put(start, end, op.added)
	e.cur, e.anchor, e.wantCol, e.toCaret = cur, anchor, -1, true
	e.record(op)
}

// key does what a key asks of the text.
func (e *CodeEditor) key(gtx layout.Context, k key.Event, mac bool, mod key.Modifiers) {
	shift := k.Modifiers.Contain(key.ModShift)
	cmd := k.Modifiers.Contain(mod)
	word := k.Modifiers.Contain(key.ModAlt)
	if !mac {
		word = k.Modifiers.Contain(key.ModCtrl)
	}
	lineEnds := mac && cmd // ⌘← and ⌘→ are a line's ends on a Mac, ⌘↑ and ⌘↓ the text's
	from, to := e.selection()
	selected := from != to
	if k.Name != key.NameUpArrow && k.Name != key.NameDownArrow && k.Name != key.NamePageUp && k.Name != key.NamePageDown {
		e.wantCol = -1
	}
	switch k.Name {
	case key.NameLeftArrow:
		switch {
		case lineEnds:
			e.move(e.lineStart(e.cur), shift)
		case word:
			p := e.cur
			if p.col == 0 {
				p = e.left(p)
			} else {
				p.col = wordLeft(e.lines[p.line], p.col)
			}
			e.move(p, shift)
		case selected && !shift:
			e.move(from, false)
		default:
			e.move(e.left(e.cur), shift)
		}
	case key.NameRightArrow:
		switch {
		case lineEnds:
			e.move(cpos{e.cur.line, len(e.line(e.cur.line))}, shift)
		case word:
			p := e.cur
			if p.col == len(e.line(p.line)) {
				p = e.right(p)
			} else {
				p.col = wordRight(e.lines[p.line], p.col)
			}
			e.move(p, shift)
		case selected && !shift:
			e.move(to, false)
		default:
			e.move(e.right(e.cur), shift)
		}
	case key.NameUpArrow:
		if lineEnds {
			e.move(cpos{}, shift)
		} else {
			e.vertical(-1, shift)
		}
	case key.NameDownArrow:
		if lineEnds {
			e.move(e.end(), shift)
		} else {
			e.vertical(1, shift)
		}
	case key.NamePageUp:
		e.vertical(-e.page(gtx), shift)
	case key.NamePageDown:
		e.vertical(e.page(gtx), shift)
	case key.NameHome:
		if cmd || k.Modifiers.Contain(key.ModCtrl) {
			e.move(cpos{}, shift)
		} else {
			e.move(e.lineStart(e.cur), shift)
		}
	case key.NameEnd:
		if cmd || k.Modifiers.Contain(key.ModCtrl) {
			e.move(e.end(), shift)
		} else {
			e.move(cpos{e.cur.line, len(e.line(e.cur.line))}, shift)
		}
	case key.NameReturn, key.NameEnter:
		line := e.line(from.line)
		n := 0
		for n < len(line) && n < from.col && (line[n] == ' ' || line[n] == '\t') {
			n++
		}
		e.edit(from, to, "\n"+line[:n], false)
	case key.NameDeleteBackward:
		if !selected {
			switch {
			case lineEnds:
				from = cpos{to.line, 0}
			case word && to.col > 0:
				from = cpos{to.line, wordLeft(e.lines[to.line], to.col)}
			default:
				from = e.left(to)
			}
		}
		e.edit(from, to, "", false)
	case key.NameDeleteForward:
		if !selected {
			if word && from.col < len(e.line(from.line)) {
				to = cpos{from.line, wordRight(e.lines[from.line], from.col)}
			} else {
				to = e.right(from)
			}
		}
		e.edit(from, to, "", false)
	case key.NameTab:
		switch {
		case shift:
			e.indent(true)
		case from.line != to.line:
			e.indent(false)
		default:
			v := visCol(e.line(from.line), from.col)
			e.edit(from, to, strings.Repeat(" ", codeTab-v%codeTab), false)
		}
	case "A":
		e.anchor, e.cur = cpos{}, e.end()
	case "Z":
		e.undo(shift)
	case "Y":
		e.undo(true)
	case "C", "X":
		e.do(gtx, map[key.Name]EditCommand{"C": EditCopy, "X": EditCut}[k.Name])
	case "V":
		e.do(gtx, EditPaste)
	case "S":
		e.saveAsked = true
	case "F":
		e.find.on, e.find.want = true, true
		if sel := e.SelectedText(); sel != "" && !strings.Contains(sel, "\n") {
			e.find.field.SetText(sel)
		}
	}
}

// do is a command of the Edit menu, or the key that stands for it.
func (e *CodeEditor) do(gtx layout.Context, c EditCommand) {
	switch c {
	case EditCopy, EditCut:
		sel := e.SelectedText()
		if sel == "" {
			return
		}
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(sel))})
		if c == EditCut {
			e.insert("", false)
		}
	case EditPaste:
		gtx.Execute(clipboard.ReadCmd{Tag: e})
	case EditSelectAll:
		e.anchor, e.cur = cpos{}, e.end()
	case EditUndo, EditRedo:
		e.undo(c == EditRedo)
	}
}

func (e *CodeEditor) end() cpos {
	last := len(e.lines) - 1
	return cpos{last, len(e.lines[last])}
}

// lineStart is the line's first character that isn't a space, or its start when the caret is there already.
func (e *CodeEditor) lineStart(p cpos) cpos {
	line := e.line(p.line)
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	if p.col == n {
		n = 0
	}
	return cpos{p.line, n}
}

// page is how many lines a page up or down moves.
func (e *CodeEditor) page(gtx layout.Context) int {
	return max(1, gtx.Constraints.Max.Y/max(1, gtx.Dp(codeLine))-1)
}

// update reads the keyboard and the clipboard.
func (e *CodeEditor) update(gtx layout.Context, th *Theme) {
	mac, mod := th.Host.goos() == "darwin", key.ModCtrl
	if mac {
		mod = key.ModCommand
	}
	moves := key.ModShift | key.ModAlt | key.ModCtrl | key.ModCommand
	filters := []event.Filter{
		key.FocusFilter{Target: e},
		transfer.TargetFilter{Target: e, Type: "application/text"},
		key.Filter{Focus: e, Name: key.NameLeftArrow, Optional: moves}, key.Filter{Focus: e, Name: key.NameRightArrow, Optional: moves},
		key.Filter{Focus: e, Name: key.NameUpArrow, Optional: moves}, key.Filter{Focus: e, Name: key.NameDownArrow, Optional: moves},
		key.Filter{Focus: e, Name: key.NameHome, Optional: moves}, key.Filter{Focus: e, Name: key.NameEnd, Optional: moves},
		key.Filter{Focus: e, Name: key.NamePageUp, Optional: key.ModShift}, key.Filter{Focus: e, Name: key.NamePageDown, Optional: key.ModShift},
		key.Filter{Focus: e, Name: key.NameReturn}, key.Filter{Focus: e, Name: key.NameEnter},
		key.Filter{Focus: e, Name: key.NameDeleteBackward, Optional: moves}, key.Filter{Focus: e, Name: key.NameDeleteForward, Optional: moves},
		key.Filter{Focus: e, Name: key.NameTab, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "A", Required: mod}, key.Filter{Focus: e, Name: "Z", Required: mod, Optional: key.ModShift},
		key.Filter{Focus: e, Name: "S", Required: mod}, key.Filter{Focus: e, Name: "F", Required: mod},
	}
	if !mac {
		filters = append(filters, key.Filter{Focus: e, Name: "Y", Required: mod})
	}
	// In a page the browser's copy, cut and paste events do these, through the FocusSet (paste_js.go).
	if runtime.GOOS != "js" {
		filters = append(filters, key.Filter{Focus: e, Name: "C", Required: mod}, key.Filter{Focus: e, Name: "X", Required: mod}, key.Filter{Focus: e, Name: "V", Required: mod})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e.blink = gtx.Now
		switch ev := ev.(type) {
		case key.FocusEvent:
			e.focused = ev.Focus
			e.toldKey = selKey{ver: ^uint64(0)} // tell the window where the caret is
			if ev.Focus {
				showKeyboard(gtx)
			}
		case key.Event:
			if ev.State == key.Press {
				if th.Host != nil {
					th.Host.HideTip()
				}
				e.key(gtx, ev, mac, mod)
			}
		case key.EditEvent:
			e.typed(ev)
		case key.SelectionEvent:
			r := key.Range(ev)
			if r == e.echo {
				e.ime, e.echo = r, key.Range{Start: -1, End: -1}
				break
			}
			e.ime = r
			e.anchor, e.cur = e.posOf(max(r.Start, 0)), e.posOf(max(r.End, 0))
			e.toCaret, e.wantCol = true, -1
		case key.SnippetEvent:
			e.tellSnippet(gtx, key.Range(ev))
		case transfer.DataEvent:
			if rc := ev.Open(); rc != nil {
				b, err := io.ReadAll(rc)
				rc.Close()
				if err == nil {
					e.insert(string(b), false)
				}
			}
		}
	}
	for _, c := range e.edits {
		e.do(gtx, c)
	}
	e.edits = e.edits[:0]
	for _, s := range e.replaces {
		e.insert(s, false)
	}
	e.replaces = e.replaces[:0]
}

// typed is text from the keyboard or an input method. The window says which characters it replaces, by
// what it believes the selection to be: when that is what it was last told, the text takes the selection's
// place as the editor has it now, which may have moved since (Enter's indent, in the same frame). Another
// range is an input method's, replacing what it composed.
func (e *CodeEditor) typed(ev key.EditEvent) {
	r := normRange(ev.Range)
	n := utf8.RuneCountInString(ev.Text)
	if r == normRange(e.ime) || r.Start < 0 {
		e.insert(ev.Text, true)
	} else {
		e.edit(e.posOf(r.Start), e.posOf(r.End), strings.ReplaceAll(ev.Text, "\r\n", "\n"), true)
	}
	// The window puts its selection after the text and says so next.
	e.echo = key.Range{Start: r.Start + n, End: r.Start + n}
	e.ime = e.echo
}

// tellSnippet gives the window the text around the caret that it asks for.
func (e *CodeEditor) tellSnippet(gtx layout.Context, r key.Range) {
	r = normRange(r)
	r.Start = max(r.Start, 0)
	from, to := e.posOf(r.Start), e.posOf(max(r.End, r.Start))
	sn := key.Snippet{Range: key.Range{Start: e.offOf(from), End: e.offOf(to)}, Text: e.textIn(from, to)}
	if sn != e.snippet {
		e.snippet = sn
		gtx.Execute(key.SnippetCmd{Tag: e, Snippet: sn})
	}
}

// readPointer reads the presses and drags on the text, whose top left is at origin in the editor.
func (e *CodeEditor) readPointer(gtx layout.Context, origin image.Point, lineH int) {
	at := func(p f32.Point) cpos {
		line := min(max((int(p.Y)-origin.Y+e.scrollY)/max(lineH, 1), 0), len(e.lines)-1)
		v := int(math.Round(float64(float32(int(p.X)-origin.X+e.scrollX) * 64 / float32(max(e.cell, 1)))))
		return cpos{line, colAt(e.lines[line], max(v, 0))}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &e.ptr, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Enter | pointer.Leave})
		if !ok {
			break
		}
		pe, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch pe.Kind {
		case pointer.Enter:
			e.hovered = true
		case pointer.Leave:
			e.hovered = false
		case pointer.Cancel:
			e.dragging, e.hovered = false, false
		case pointer.Press:
			if pe.Buttons != pointer.ButtonPrimary {
				break
			}
			if !e.focused {
				gtx.Execute(key.FocusCmd{Tag: e})
				showKeyboard(gtx)
			}
			p := at(pe.Position)
			if pe.Time-e.pressAt < 400*time.Millisecond && p == e.pressPos {
				e.clicks++
			} else {
				e.clicks = 1
			}
			e.pressAt, e.pressPos, e.dragging, e.blink, e.wantCol = pe.Time, p, true, gtx.Now, -1
			switch e.clicks {
			case 1:
				e.move(p, pe.Modifiers.Contain(key.ModShift))
			case 2:
				line := e.lines[p.line]
				start, end := p.col, p.col
				for start > 0 && wordByte(line[start-1]) {
					start--
				}
				for end < len(line) && wordByte(line[end]) {
					end++
				}
				e.anchor, e.cur = cpos{p.line, start}, cpos{p.line, end}
			default:
				e.anchor, e.cur = cpos{p.line, 0}, cpos{p.line, len(e.lines[p.line])}
			}
		case pointer.Drag:
			if e.dragging && e.clicks == 1 {
				e.move(at(pe.Position), true)
			}
		case pointer.Release:
			e.dragging = false
		}
	}
}

// measure finds the font's cell for the frame's scale.
func (e *CodeEditor) measure(gtx layout.Context) {
	if e.shaper == nil {
		e.shaper = text.NewShaper(text.NoSystemFonts(), text.WithCollection(fonts.Mono()))
	}
	px := gtx.Sp(codeText)
	if e.cellAt == px && e.cell > 0 {
		return
	}
	e.shaper.LayoutString(e.params(gtx), "0")
	e.cell, e.ascent = 0, 0
	for g, ok := e.shaper.NextGlyph(); ok; g, ok = e.shaper.NextGlyph() {
		if e.cell == 0 {
			e.cell, e.ascent = g.Advance, g.Ascent.Ceil()
		}
	}
	e.cellAt = px
}

func (e *CodeEditor) params(gtx layout.Context) text.Parameters {
	return text.Parameters{
		Font: font.Font{Typeface: fonts.MonoTypeface}, PxPerEm: fixed.I(gtx.Sp(codeText)),
		MaxLines: 1, MaxWidth: 1 << 24, Locale: gtx.Locale,
	}
}

// x is where column v is drawn, in px from the text's left.
func (e *CodeEditor) x(v int) int { return (fixed.Int26_6(v) * e.cell).Round() }

// stateAt is what line i starts in.
func (e *CodeEditor) stateAt(i int) jsState {
	if len(e.states) < len(e.lines)+1 {
		e.states = append(e.states, make([]jsState, len(e.lines)+1-len(e.states))...)
	}
	if e.valid == 0 {
		e.states[0], e.valid = jsCode, 1
	}
	for e.valid <= i {
		_, e.states[e.valid] = tokens(e.lines[e.valid-1], e.states[e.valid-1])
		e.valid++
	}
	return e.states[i]
}

// codeColours is the colours of the kinds of token: the theme's own, which the editor's are proposals of (P).
func codeColours(th *Theme) [6]color.NRGBA {
	return [6]color.NRGBA{tokPlain: th.Text, tokKeyword: th.Accent, tokString: th.Up, tokNumber: th.Warning, tokComment: th.Muted, tokRegex: th.Warning}
}

// drawLine draws line i with its baseline at base, its first column at the origin's x.
func (e *CodeEditor) drawLine(gtx layout.Context, cols [6]color.NRGBA, i, base int) {
	line := e.lines[i]
	if line == "" {
		return
	}
	toks, _ := tokens(line, e.stateAt(i))
	e.disp, e.kinds = e.disp[:0], e.kinds[:0]
	v := 0
	for _, tk := range toks {
		for _, r := range line[tk.start:tk.end] {
			if r == '\t' {
				for n := codeTabStop - v%codeTabStop; n > 0; n-- {
					e.disp, e.kinds = append(e.disp, ' '), append(e.kinds, uint8(tk.kind))
					v++
				}
				continue
			}
			e.disp, e.kinds = utf8.AppendRune(e.disp, r), append(e.kinds, uint8(tk.kind))
			v++
		}
	}
	e.shaper.LayoutString(e.params(gtx), string(e.disp))
	path := e.path[:0]
	kind, runes, start := uint8(0), 0, 0
	flush := func() {
		if len(path) > 0 {
			// Every character in its cell, whatever font it came from.
			at := f32.Pt(float32(e.x(start)), float32(base))
			t := op.Affine(f32.AffineId().Offset(at)).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, cols[kind], clip.Outline{Path: e.shaper.Shape(path)}.Op())
			t.Pop()
		}
		path = path[:0]
	}
	for g, ok := e.shaper.NextGlyph(); ok; g, ok = e.shaper.NextGlyph() {
		k := uint8(0)
		if runes < len(e.kinds) {
			k = e.kinds[runes]
		}
		if len(path) == 0 {
			kind, start = k, runes
		} else if k != kind || len(path) == 32 {
			flush()
			kind, start = k, runes
		}
		if g.Bounds.Max.X > g.Bounds.Min.X { // a space draws nothing
			path = append(path, g)
		} else if len(path) == 0 {
			start = runes + int(g.Runes)
		}
		if g.Flags&text.FlagClusterBreak != 0 {
			runes += int(g.Runes)
		}
	}
	flush()
	e.path = path
}

// drawText draws s in one colour with its first character's cell at x and its baseline at base.
func (e *CodeEditor) drawText(gtx layout.Context, s string, x, base int, col color.NRGBA) {
	e.shaper.LayoutString(e.params(gtx), s)
	path := e.path[:0]
	for g, ok := e.shaper.NextGlyph(); ok; g, ok = e.shaper.NextGlyph() {
		path = append(path, g)
	}
	if len(path) > 0 {
		t := op.Affine(f32.AffineId().Offset(f32.Pt(float32(x), float32(base)))).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, col, clip.Outline{Path: e.shaper.Shape(path)}.Op())
		t.Pop()
	}
	e.path = path
}

// search finds the field's text in the lines again when either has changed, without regard to case.
func (e *CodeEditor) search() (again bool) {
	f := &e.find
	q := strings.ToLower(f.field.Text())
	if q == f.query && f.ver == e.ver {
		return false
	}
	changed := q != f.query
	f.query, f.ver = q, e.ver
	f.matches = f.matches[:0]
	if q == "" {
		return changed
	}
	for i, line := range e.lines {
		low := strings.ToLower(line)
		if len(low) != len(line) {
			low = line // a letter whose small form is longer: found by its own case
		}
		for from := 0; ; {
			k := strings.Index(low[from:], q)
			if k < 0 {
				break
			}
			f.matches = append(f.matches, cmatch{i, from + k, from + k + len(q)})
			from += k + len(q)
		}
	}
	return changed
}

// showMatch selects match i.
func (e *CodeEditor) showMatch(i int) {
	f := &e.find
	if len(f.matches) == 0 {
		return
	}
	f.current = (i%len(f.matches) + len(f.matches)) % len(f.matches)
	m := f.matches[f.current]
	e.anchor, e.cur, e.toCaret, e.wantCol = cpos{m.line, m.start}, cpos{m.line, m.end}, true, -1
}

// Layout draws the editor in all of gtx.Constraints.Max.
func (e *CodeEditor) Layout(gtx layout.Context, th *Theme) layout.Dimensions {
	if len(e.lines) == 0 {
		e.lines = []string{""}
	}
	size := gtx.Constraints.Max
	dp := gtx.Dp
	e.measure(gtx)
	lineH := dp(codeLine)
	fs := e.Focus
	if fs != nil {
		fs.addCode(gtx, e)
	}
	digits := len(strconv.Itoa(len(e.lines)))
	gutter := max(dp(codeGutter), e.x(digits)+2*dp(codeGutterIn))
	origin := image.Pt(gutter+dp(codePad), 0)

	if gtx.Enabled() {
		if e.wanted {
			e.wanted = false
			gtx.Execute(key.FocusCmd{Tag: e})
			showKeyboard(gtx)
		}
		e.update(gtx, th)
		e.readPointer(gtx, origin, lineH)
		e.layoutFindEvents(gtx)
	}
	// The caret stays in the text, whatever SetText or an undo left it.
	clampPos := func(p cpos) cpos {
		p.line = min(max(p.line, 0), len(e.lines)-1)
		p.col = min(max(p.col, 0), len(e.lines[p.line]))
		return p
	}
	e.cur, e.anchor = clampPos(e.cur), clampPos(e.anchor)

	// Scrolling: the wheel, the bar, and the caret into view.
	content := len(e.lines)*lineH + lineH
	most := max(0, content-size.Y)
	if gtx.Enabled() {
		e.scrollY += e.sc.update(gtx, e.scrollY, most-e.scrollY)
	}
	barM := op.Record(gtx.Ops)
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(size.X, size.Y))
	barD := Scroll(bgtx, th, &e.bar, e.hovered, float32(e.scrollY)/float32(max(content, 1)), float32(e.scrollY+size.Y)/float32(max(content, 1)))
	barOps := barM.Stop()
	if d := e.bar.ScrollDistance(); d != 0 {
		e.scrollY += int(d * float32(content))
	}
	textW := max(0, size.X-origin.X)
	if e.toCaret {
		e.toCaret = false
		top := e.cur.line * lineH
		if e.find.on {
			top -= dp(codeFindH) // not under the find field
		}
		e.scrollY = min(e.scrollY, max(top, 0))
		e.scrollY = max(e.scrollY, (e.cur.line+1)*lineH-size.Y)
		cx := e.x(visCol(e.lines[e.cur.line], e.cur.col))
		e.scrollX = min(e.scrollX, cx)
		e.scrollX = max(e.scrollX, cx+e.x(2)-textW)
	}
	e.scrollY = min(max(e.scrollY, 0), most)
	e.scrollX = max(e.scrollX, 0)

	area := clip.Rect{Max: size}.Push(gtx.Ops)
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect{Max: size}.Op())
	if gtx.Enabled() {
		event.Op(gtx.Ops, e)
		event.Op(gtx.Ops, &e.ptr)
		e.sc.add(gtx.Ops)
	}
	key.InputHintOp{Tag: e, Hint: key.HintAny}.Add(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)

	first := e.scrollY / max(lineH, 1)
	end := min(len(e.lines), (e.scrollY+size.Y)/max(lineH, 1)+1)
	e.drawn = max(0, end-first)
	from, to := e.selection()
	cols := codeColours(th)
	top := func(i int) int { return i*lineH - e.scrollY }
	base := (lineH-e.ascent)/2 + e.ascent - max(1, lineH/12)

	// Under the text: the error's line, the found places, the selection.
	tc := clip.Rect{Min: image.Pt(gutter, 0), Max: size}.Push(gtx.Ops)
	off := op.Offset(image.Pt(origin.X-e.scrollX, 0)).Push(gtx.Ops)
	if m := e.mark - 1; m >= first && m < end {
		paint.FillShape(gtx.Ops, mixed(th.Down, th.Bg, 0.2), clip.Rect{Min: image.Pt(-origin.X, top(m)), Max: image.Pt(size.X+e.scrollX, top(m)+lineH)}.Op())
	}
	if e.find.on {
		for _, m := range e.find.matches {
			if m.line < first || m.line >= end {
				continue
			}
			l := e.lines[m.line]
			r := image.Rect(e.x(visCol(l, m.start)), top(m.line), e.x(visCol(l, m.end)), top(m.line)+lineH)
			paint.FillShape(gtx.Ops, mixed(th.Warning, th.Bg, 0.3), clip.Rect(r).Op())
		}
	}
	if from != to {
		for i := max(from.line, first); i <= to.line && i < end; i++ {
			l := e.lines[i]
			x0, x1 := 0, e.x(visCol(l, len(l))+1)
			if i == from.line {
				x0 = e.x(visCol(l, from.col))
			}
			if i == to.line {
				x1 = e.x(visCol(l, to.col))
			}
			paint.FillShape(gtx.Ops, th.Selection, clip.Rect(image.Rect(x0, top(i), x1, top(i)+lineH)).Op())
		}
	}
	for i := first; i < end; i++ {
		e.drawLine(gtx, cols, i, top(i)+base)
	}
	caret := image.Pt(e.x(visCol(e.lines[e.cur.line], e.cur.col)), top(e.cur.line))
	if e.focused && gtx.Enabled() {
		phase := gtx.Now.Sub(e.blink) / codeBlink
		if phase%2 == 0 {
			w := max(1, dp(1))
			paint.FillShape(gtx.Ops, th.Text, clip.Rect(image.Rect(caret.X, caret.Y+dp(1), caret.X+w, caret.Y+lineH-dp(1))).Op())
		}
		gtx.Execute(op.InvalidateCmd{At: e.blink.Add((phase + 1) * codeBlink)})
	}
	off.Pop()
	tc.Pop()

	// The column of numbers, the caret's line in the text's colour.
	gc := clip.Rect{Max: image.Pt(gutter, size.Y)}.Push(gtx.Ops)
	for i := first; i < end; i++ {
		n := strconv.Itoa(i + 1)
		col := th.Muted
		switch {
		case i == e.mark-1:
			col = th.Down
		case i == e.cur.line:
			col = th.Text
		}
		e.drawText(gtx, n, gutter-dp(codeGutterIn)-e.x(len(n)), top(i)+base, col)
	}
	gc.Pop()

	// The bar at the right edge, over the text.
	bar := op.Offset(image.Pt(size.X-barD.Size.X, 0)).Push(gtx.Ops)
	barOps.Add(gtx.Ops)
	bar.Pop()
	area.Pop()

	e.layoutFind(gtx, th, size)
	if gtx.Enabled() {
		e.tellSelection(gtx, image.Pt(origin.X-e.scrollX+caret.X, caret.Y+base), lineH)
	}
	if fs != nil {
		fs.laidOutCode(gtx, e)
	}
	return layout.Dimensions{Size: size}
}

// tellSelection tells the window what is selected and where the caret is, when either has changed: an input
// method composes there, and a page's text area types there.
func (e *CodeEditor) tellSelection(gtx layout.Context, caret image.Point, lineH int) {
	if !e.focused {
		return
	}
	k := selKey{e.cur, e.anchor, e.ver}
	at := layout.FPt(caret)
	if k == e.toldKey && at == e.toldCaret {
		return
	}
	r := key.Range{Start: e.offOf(e.anchor), End: e.offOf(e.cur)}
	if r.Start > r.End {
		// The ends in order: a page puts what is typed after the first of them (paste_js.go).
		r.Start, r.End = r.End, r.Start
	}
	e.toldKey, e.toldCaret = k, at
	if r == e.told && r == e.ime && e.echo.Start < 0 {
		return
	}
	e.told, e.ime, e.echo = r, r, key.Range{Start: -1, End: -1}
	gtx.Execute(key.SelectionCmd{Tag: e, Range: r, Caret: key.Caret{Pos: at, Ascent: float32(e.ascent), Descent: float32(lineH - e.ascent)}})
}

// layoutFindEvents reads the find field: what was typed in it, Enter for the next place, Esc to close it.
func (e *CodeEditor) layoutFindEvents(gtx layout.Context) {
	f := &e.find
	if !f.on || e.Focus == nil {
		f.on = f.on && e.Focus != nil
		return
	}
	if f.want {
		f.want = false
		f.field.Focus(gtx)
		f.query = "\x00" // found again, from the caret
	}
	if f.close.Clicked(gtx) || f.field.Escaped(gtx) {
		f.on = false
		gtx.Execute(key.FocusCmd{Tag: e})
		showKeyboard(gtx)
		return
	}
	f.field.Changed(gtx)
	if e.search() {
		// The first place from the selection's start on.
		from, _ := e.selection()
		next := 0
		for i, m := range f.matches {
			if !(cpos{m.line, m.start}).before(from) {
				next = i
				break
			}
		}
		e.showMatch(next)
	}
	if _, ok := f.field.Submitted(gtx); ok {
		e.showMatch(f.current + 1)
	}
}

// layoutFind draws the find field at the editor's top right: the field, how many places were found and
// which of them is selected, and a button that closes it.
func (e *CodeEditor) layoutFind(gtx layout.Context, th *Theme, size image.Point) {
	f := &e.find
	if !f.on || e.Focus == nil {
		return
	}
	dp := gtx.Dp
	w, h := min(dp(codeFindW), size.X), dp(codeFindH)
	r := image.Rect(size.X-w-dp(scrollbarWidth), 0, size.X-dp(scrollbarWidth), h)
	Shadow(gtx, th, r, dp(4), th.MenuBg)
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	Fill(gtx, image.Rectangle{Max: r.Size()}, dp(4), th.MenuBg)
	pad := dp(8)
	f.field.Size, f.field.Placeholder = Compact, "Find"
	fieldW := w - 2*pad - dp(28) - dp(70)
	fgtx := gtx
	fgtx.Constraints = layout.Exact(image.Pt(max(fieldW, 0), dp(28)))
	at := op.Offset(image.Pt(pad, (h-dp(28))/2)).Push(gtx.Ops)
	f.field.Layout(fgtx, th, e.Focus)
	at.Pop()
	count := ""
	switch {
	case f.query == "" || f.query == "\x00":
	case len(f.matches) == 0:
		count = "No results"
	default:
		count = strconv.Itoa(f.current+1) + " of " + strconv.Itoa(len(f.matches))
	}
	lineH := th.Measure(gtx, "", Small).Y
	at = op.Offset(image.Pt(pad+fieldW+dp(6), (h-lineH)/2)).Push(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(dp(64), lineH)}
	th.Label(cgtx, count, Small, th.Muted)
	at.Pop()
	f.close.Kind, f.close.Icon, f.close.Tip = Bar, icons.Close, Tip{Name: "Close"}
	bgtx := gtx
	bgtx.Constraints = layout.Exact(image.Pt(dp(28), dp(28)))
	at = op.Offset(image.Pt(w-pad-dp(28), (h-dp(28))/2)).Push(gtx.Ops)
	f.close.Layout(bgtx, th)
	at.Pop()
}

// addCode is called by a code editor in its Layout: it is the one the set asks about.
func (fs *FocusSet) addCode(gtx layout.Context, e *CodeEditor) {
	fs.begin(gtx, false)
	fs.code = e
	fs.handCode(gtx, e)
}

// codeTyping is whether the code editor has the keyboard, which it then gets what Replace was given.
func (fs *FocusSet) codeTyping(gtx layout.Context) bool {
	e := fs.code
	if e == nil || !gtx.Focused(e) {
		return false
	}
	fs.handCode(gtx, e)
	return true
}

// handCode gives an editor with the keyboard what Replace was given, as hand does a field.
func (fs *FocusSet) handCode(gtx layout.Context, e *CodeEditor) {
	if !gtx.Focused(e) {
		return
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	if len(fs.texts) == 0 {
		return
	}
	gtx.Execute(op.InvalidateCmd{})
	for _, r := range fs.texts {
		e.replaces = append(e.replaces, r.text)
	}
	fs.texts = nil
}

// laidOutCode is called by an editor at the end of its Layout: one with the keyboard is what Selected is about.
func (fs *FocusSet) laidOutCode(gtx layout.Context, e *CodeEditor) {
	if !gtx.Focused(e) {
		return
	}
	fs.mu.Lock()
	fs.typingCode = e
	fs.mu.Unlock()
}
