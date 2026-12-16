package shell

import (
	"context"
	"image"
	"image/color"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The indicator editor: the custom indicators' files (custom/), written in the app. It is in the place of
// tradingview.com's Pine Editor, a rail button that opens the overlay panel (measurements 32.4), and edits
// with the kit's code editor.
//
// Its head has the indicator's name, Save, "Save and add to chart" and a menu with New indicator, the
// folder's files and Delete, as today's browser version's tab has them. A file is written only by Save, or
// ⌘S in the editor, under the name's slug, as /api/custom names it; the file's check runs before it
// replaces the one there, and an error is shown under the editor with its line marked.
//
// A file that changes on disk (another editor, an agent, another tab) is read again: without unsaved edits
// the editor takes its text, and with them it asks first. The binary tells of a change (Custom.Changed), and
// so does every change of the list of indicators (IndicatorsChanged), which a page hears from the server.
//
// The editor is a tab's own. Its text field is in the shell's FocusSet, so no shortcut of the window fires
// while it types, and ⌘S is the editor's, not the layout's.

// The page's id, its name, which is ours ("Pine Editor" is TradingView's product), and its menu button's.
const (
	editorID       = "editor"
	editorName     = "Indicator editor"
	editorOpenName = "Open"
)

// The page's lengths in dp (P: tradingview.com's head has the script's name at 20 px over two buttons and
// "Publish script", which the app has no like of).
const (
	codeEdXPad    = 16 // at the head's and the foot's sides
	codeEdXGap    = 8  // between the head's controls
	codeEdXHead   = 46 // the head's row: a control's 34, and 12 under it
	codeEdXFoot   = 28 // the status line
	codeEdXErrMax = 4  // the most lines of an error
)

// editorHint is said under the head, in our words: what a custom indicator is allowed to do.
const editorHint = "An indicator is a program that runs on this computer with the app's access to your files. Save only code you wrote or have read."

// customTemplate is what a new indicator starts as: today's browser version's template (web/js/panels.js).
const customTemplate = `export default {
  name: 'EMA ribbon squeeze',
  overlay: true, // true = drawn on the price chart, false = its own pane
  inputs: [
    { key: 'fast', label: 'Fast EMA', type: 'int', default: 8 },
    { key: 'slow', label: 'Slow EMA', type: 'int', default: 34 },
  ],
  outputs: [
    { key: 'fast', label: 'Fast', kind: 'line', color: '#26a69a' },
    { key: 'slow', label: 'Slow', kind: 'line', color: '#ef5350' },
  ],
  // bars: [{ time, open, high, low, close, volume }], p: your inputs,
  // ta: sma, ema, rma, wma, hma, rsi, atr, stdev, highest, lowest, crossover, crossunder, source, compute(...)
  calc(bars, p, ta) {
    const close = ta.source(bars, 'close');
    const fast = ta.ema(close, p.fast), slow = ta.ema(close, p.slow);
    const up = ta.crossover(fast, slow);
    return {
      fast,
      slow,
      markers: bars.filter((b, i) => up[i]).map((b) => ({ time: b.time, position: 'belowBar', shape: 'arrowUp', color: '#26a69a', text: 'Cross' })),
    };
  },
};
`

var (
	customSlugRe = regexp.MustCompile(`[^a-z0-9]+`)
	customLineRe = regexp.MustCompile(`\(line (\d+), column \d+\)`)
	// The server's own (internal/server, routes_custom.go): a file without export default has its first
	// module.exports written as export default.
	customExportDefaultRe = regexp.MustCompile(`export` + customJSWS + `+default`)
	customModuleExportsRe = regexp.MustCompile(`module\.exports` + customJSWS + `*=`)
)

// customJSWS is the JavaScript \s class, as the server has it.
const customJSWS = `[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`

// customAsWritten is code as the server writes it (customCode there): CommonJS's module.exports as export
// default. The editor compares the disk's text with what it saved in that form, so the rewrite of its own
// save isn't taken for another program's change.
func customAsWritten(code string) string {
	if !customExportDefaultRe.MatchString(code) {
		if loc := customModuleExportsRe.FindStringIndex(code); loc != nil {
			code = code[:loc[0]] + "export default" + code[loc[1]:]
		}
	}
	return code
}

// customFileOf is the file a save under name writes: the server's slug of it (internal/server's slug: lower
// case, runs of anything but a-z and 0-9 as one "-", none at either end, at most 60 characters, "indicator"
// when nothing is left) and ".js".
func customFileOf(name string) string {
	s := strings.Trim(customSlugRe.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(s) > 60 {
		s = s[:60]
	}
	if s == "" {
		s = "indicator"
	}
	return s + ".js"
}

// editorAsk is what the editor's question is about.
type editorAsk uint8

const (
	askReload editorAsk = iota // the file changed on disk while the editor has unsaved edits
	askDelete
	askDrop    // another file or a new one while the editor has unsaved edits
	askReplace // a save under a name whose file is another indicator's
)

// editorPage is the page's state.
type editorPage struct {
	inited        bool
	code          kit.CodeEditor
	name          kit.TextField
	save, saveAdd kit.Button
	open          kit.Button
	menu          kit.Menu
	menuActs      []func()

	files  []string
	file   string // the open file, "" for a new indicator
	base   string // the open file's text as the disk had it when it was last read or saved
	err    string // why the last save failed
	saving bool

	listening bool   // Custom.Changed is taken
	stop      func() // ends it
	defsSeen  uint64 // the count of IndicatorsChanged the file was last looked at for
	reading   bool   // a look at the file is under way
	lookAgain bool   // a change was told while a look or a save was under way

	ask         kit.Dialog
	askKind     editorAsk
	askText     string // what the disk has, for askReload; the file to open, for askDrop
	askYes      kit.Button
	askNo       kit.Button
	codeRect    image.Rectangle // where the editor was drawn, in px of the window
	unsavedFile string
}

func init() {
	addRailPage(railPage{
		ID: editorID, Name: editorName, Order: 70, Overlay: true,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailEditor.Draw(gtx, railIcon, c) },
		Shown:  (*Shell).hasCustom,
		Head:   (*Shell).layoutEditorHead,
		Layout: (*Shell).layoutEditorBody,
	})
	// A panel that isn't the editor's any more stops the look at the folder.
	onSlotFrame(func(s *Shell, sl *slot, _ layout.Context, late bool) {
		if !late || sl != s.cur() {
			return
		}
		p := &s.toolsOf().editor
		if pg, ok := s.overlayPage(); p.listening && (!ok || pg.ID != editorID) {
			p.close()
		}
	})
}

// close ends the editor's listening for changes on disk.
func (p *editorPage) close() {
	if p.stop != nil {
		p.stop()
	}
	p.stop, p.listening = nil, false
}

// EditorUnsaved is the file the indicator editor has unsaved edits of, with its name as the head has it,
// and whether it has any: closing the shell's tab drops them. It is for the goroutine that lays the shell out.
func (s *Shell) EditorUnsaved() (name string, unsaved bool) {
	if !s.hasCustom() {
		return "", false
	}
	p := &s.toolsOf().editor
	if !p.inited || !p.code.Changed() {
		return "", false
	}
	return customFileOf(p.name.Text()), true
}

// initEditor sets the page up the first time it is laid out, on a new indicator.
func (s *Shell) initEditor() *editorPage {
	p := &s.toolsOf().editor
	if !p.inited {
		p.inited = true
		p.code.Focus = &s.focus
		p.name.Placeholder = "Indicator name"
		p.save = kit.Button{Label: "Save"}
		p.saveAdd = kit.Button{Label: "Save and add to chart", Kind: kit.Primary}
		p.open = kit.Button{Label: editorOpenName, Kind: kit.Bar}
		p.menu.MinWidth = 220
		p.askYes, p.askNo = kit.Button{}, kit.Button{}
		p.ask = kit.Dialog{Body: s.layoutEditorAsk}
		s.editorNew(customTemplate, "EMA ribbon squeeze")
		s.editorList()
	}
	if !p.listening {
		p.listening = true
		q := &s.toolsOf().queue
		p.stop = s.cfg.Custom.Changed(func(name string) {
			q.later(s, func(s *Shell) { s.editorLook(name) })
		})
		p.defsSeen = s.defs.asked.Load()
		s.editorLook("") // what changed while nobody listened
	}
	return p
}

// editorNew puts a new indicator in the editor.
func (s *Shell) editorNew(code, name string) {
	p := &s.toolsOf().editor
	p.code.SetText(code)
	p.name.SetText(name)
	p.file, p.base, p.err = "", "", ""
}

// editorList asks for the folder's files.
func (s *Shell) editorList() {
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		files, err := s.cfg.Custom.List(ctx)
		if err != nil {
			return nil // the menu keeps the list it has
		}
		return func(s *Shell) { s.toolsOf().editor.files = files }
	})
}

// editorOpen reads file into the editor.
func (s *Shell) editorOpen(file string) {
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		code, err := s.cfg.Custom.Read(ctx, file)
		return func(s *Shell) {
			p := &s.toolsOf().editor
			if err != nil {
				s.host.Toast("Couldn't open "+file+": "+err.Error(), kit.Failure)
				return
			}
			p.code.SetText(code)
			p.name.SetText(strings.ReplaceAll(strings.TrimSuffix(file, ".js"), "-", " "))
			p.file, p.base, p.err = file, strings.ReplaceAll(code, "\r\n", "\n"), ""
			p.code.TakeFocus()
		}
	})
}

// editorSave saves the editor's text under its name, and then adds the indicator to the active chart when
// add is set. One save runs at a time.
func (s *Shell) editorSave(add bool) {
	p := &s.toolsOf().editor
	if p.saving {
		return
	}
	name := strings.TrimSpace(p.name.Text())
	if name == "" {
		name = "indicator"
	}
	file := customFileOf(name)
	if file != p.file && slices.Contains(p.files, file) {
		data := ""
		if add {
			data = "add"
		}
		s.editorAsk(askReplace, "Replace "+file+"?", "Another indicator is saved as "+file+". Saving under this name replaces it.", "Replace", "Cancel", kit.Danger, data)
		return
	}
	s.editorSaveNow(name, file, add)
}

// editorSaveNow writes the editor's text as file.
func (s *Shell) editorSaveNow(name, file string, add bool) {
	p := &s.toolsOf().editor
	code := p.code.Text()
	p.saving = true
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		err := s.cfg.Custom.Save(ctx, name, code)
		return func(s *Shell) {
			p := &s.toolsOf().editor
			p.saving = false
			if p.lookAgain {
				defer s.editorLook("")
			}
			if err != nil {
				p.err = err.Error()
				if m := customLineRe.FindStringSubmatch(p.err); m != nil {
					line, _ := strconv.Atoi(m[1])
					p.code.Mark(line)
				}
				return
			}
			p.err, p.file, p.base = "", file, customAsWritten(code)
			p.code.Mark(0)
			if p.code.Text() == code {
				p.code.Saved() // what was typed during the save is still to be saved
			}
			s.host.Toast("Saved "+file, kit.Info)
			s.IndicatorsChanged() // the list has the indicator as the file has it now
			p.defsSeen = s.defs.asked.Load()
			s.editorList()
			if add {
				if !s.onSlot(s.cur(), func() { s.addIndicator("custom:" + strings.TrimSuffix(file, ".js")) }) {
					s.addIndicator("custom:" + strings.TrimSuffix(file, ".js"))
				}
			}
		}
	})
}

// editorLook reads the open file again after name changed on disk ("" for any file), and takes its text:
// at once without unsaved edits, after a question with them.
func (s *Shell) editorLook(name string) {
	p := &s.toolsOf().editor
	if name != "" {
		s.editorList()
	}
	if p.file == "" || name != "" && name != p.file {
		return
	}
	if p.reading || p.saving {
		p.lookAgain = true
		return
	}
	p.lookAgain = false
	file := p.file
	p.reading = true
	s.toolsGo(func(ctx context.Context) func(*Shell) {
		code, err := s.cfg.Custom.Read(ctx, file)
		return func(s *Shell) {
			p := &s.toolsOf().editor
			p.reading = false
			if p.lookAgain {
				defer s.editorLook("")
			}
			code = strings.ReplaceAll(code, "\r\n", "\n")
			if err != nil || p.file != file || code == p.base {
				return // gone, or as the editor knows it: a save writes it again
			}
			if !p.code.Changed() {
				p.code.SetText(code)
				p.base = code
				return
			}
			p.base = code // asked once for this text
			s.editorAsk(askReload, file+" changed on disk", "Another program changed the file while you were editing it here.", "Reload", "Keep my edits", kit.Plain, code)
		}
	})
}

// editorAsk opens the editor's question.
func (s *Shell) editorAsk(kind editorAsk, title, text, yes, no string, yesKind kit.ButtonKind, data string) {
	p := &s.toolsOf().editor
	if p.ask.IsOpen(&s.host) {
		p.ask.Close(&s.host)
	}
	p.askKind, p.askText = kind, data
	p.unsavedFile = text
	p.askYes.Label, p.askYes.Kind, p.askNo.Label = yes, yesKind, no
	p.ask.Title, p.ask.Foot, p.ask.Default = title, []*kit.Button{&p.askNo, &p.askYes}, &p.askNo
	p.ask.Open(&s.host, nil)
}

// layoutEditorAsk is the question's body, its sentence, and its buttons' clicks.
func (s *Shell) layoutEditorAsk(gtx layout.Context) layout.Dimensions {
	p := &s.toolsOf().editor
	switch {
	case p.askNo.Clicked(gtx):
		p.ask.Close(&s.host)
	case p.askYes.Clicked(gtx):
		p.ask.Close(&s.host)
		switch p.askKind {
		case askReload:
			p.code.SetText(p.askText)
			p.base, p.err = p.askText, ""
		case askDelete:
			file := p.askText
			s.toolsGo(func(ctx context.Context) func(*Shell) {
				err := s.cfg.Custom.Delete(ctx, file)
				return func(s *Shell) {
					p := &s.toolsOf().editor
					if err != nil {
						s.host.Toast("Couldn't delete "+file+": "+err.Error(), kit.Failure)
						return
					}
					p.files = slices.DeleteFunc(p.files, func(f string) bool { return f == file })
					if p.file == file {
						s.editorNew(strings.Replace(customTemplate, "'EMA ribbon squeeze'", "'My indicator'", 1), "My indicator")
					}
					s.host.Toast("Deleted "+file, kit.Info)
					s.IndicatorsChanged()
					p.defsSeen = s.defs.asked.Load()
					s.editorList()
				}
			})
		case askDrop:
			s.editorGo(p.askText)
		case askReplace:
			name := strings.TrimSpace(p.name.Text())
			if name == "" {
				name = "indicator"
			}
			s.editorSaveNow(name, customFileOf(name), p.askText == "add")
		}
	}
	return s.th.Wrapped(gtx, p.unsavedFile, kit.Roomy, s.th.Text)
}

// editorGo opens file, or a new indicator for "".
func (s *Shell) editorGo(file string) {
	if file == "" {
		s.editorNew(strings.Replace(customTemplate, "'EMA ribbon squeeze'", "'My indicator'", 1), "My indicator")
		return
	}
	s.editorOpen(file)
}

// editorPick is a pick of the menu's New indicator or of a file: with unsaved edits it asks first.
func (s *Shell) editorPick(file string) {
	p := &s.toolsOf().editor
	if !p.code.Changed() {
		s.editorGo(file)
		return
	}
	s.editorAsk(askDrop, "Drop your changes?", "The editor has changes that aren't saved. Opening another indicator drops them.", "Drop them", "Cancel", kit.Danger, file)
}

// editorMenu is the menu's rows: New indicator, the files, and Delete for the open one.
func (s *Shell) editorMenu() ([]kit.MenuItem, []func()) {
	p := &s.toolsOf().editor
	items := []kit.MenuItem{{Label: "New indicator"}}
	acts := []func(){func() { s.editorPick("") }}
	if len(p.files) > 0 {
		items, acts = append(items, kit.MenuItem{}), append(acts, nil)
	}
	for _, f := range p.files {
		items = append(items, kit.MenuItem{Label: f, Checked: f == p.file})
		acts = append(acts, func() { s.editorPick(f) })
	}
	if p.file != "" {
		file := p.file
		items = append(items, kit.MenuItem{}, kit.MenuItem{Label: "Delete " + file + "…"})
		acts = append(acts, nil, func() {
			s.editorAsk(askDelete, "Delete "+file+"?", "The file goes from the custom folder, and its indicator from every chart's list. Charts that have it say that it is missing.", "Delete", "Cancel", kit.Danger, file)
		})
	}
	return items, acts
}

// layoutEditorHead draws the head: the name, Save, Save and add to chart, and the menu's button.
func (s *Shell) layoutEditorHead(gtx layout.Context) layout.Dimensions {
	p, th, dp := s.initEditor(), s.th, gtx.Dp
	if p.save.Clicked(gtx) || p.code.SaveAsked() {
		s.editorSave(false)
	}
	if p.saveAdd.Clicked(gtx) {
		s.editorSave(true)
	}
	if p.open.Clicked(gtx) {
		if p.menu.IsOpen(&s.host) {
			p.menu.Close(&s.host)
		} else {
			p.menu.Items, p.menuActs = s.editorMenu()
			p.menu.Open(&s.host, &p.open)
		}
	}
	if i, ok := p.menu.Picked(gtx); ok && i < len(p.menuActs) && p.menuActs[i] != nil {
		p.menuActs[i]()
	}
	// A change of the list of indicators may be a change of the open file: a page hears of every one so.
	if n := s.defs.asked.Load(); n != p.defsSeen {
		p.defsSeen = n
		s.editorLook("")
	}
	width := gtx.Constraints.Max.X
	pad, gap, h := dp(codeEdXPad), dp(codeEdXGap), dp(34)
	x := width - pad
	place := func(b *kit.Button) {
		bgtx := gtx
		bgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, x-pad), h)}
		m := op.Record(gtx.Ops)
		d := b.Layout(bgtx, th)
		c := m.Stop()
		x -= d.Size.X
		at := op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		at.Pop()
		x -= gap
	}
	p.save.Disabled, p.saveAdd.Disabled = p.saving, p.saving
	p.open.Open = p.menu.IsOpen(&s.host)
	place(&p.open)
	place(&p.saveAdd)
	place(&p.save)
	if w := x - pad; w > dp(60) {
		ngtx := gtx
		ngtx.Constraints = layout.Exact(image.Pt(w, h))
		at := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
		p.name.Layout(ngtx, th, &s.focus)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, dp(codeEdXHead))}
}

// layoutEditorBody draws the page under its head: the hint, the editor, an error and the status line.
func (s *Shell) layoutEditorBody(gtx layout.Context) layout.Dimensions {
	p, th, dp := s.initEditor(), s.th, gtx.Dp
	size := gtx.Constraints.Max
	pad := dp(codeEdXPad)
	inner := max(0, size.X-2*pad)
	// The hint, over the editor.
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(inner, size.Y)}
	at := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	top := th.Wrapped(hgtx, editorHint, kit.Small, th.Muted).Size.Y + dp(codeEdXGap)
	at.Pop()
	// The foot: the error over the status line.
	foot := dp(codeEdXFoot)
	errH := 0
	var errOps op.CallOp
	if p.err != "" {
		egtx := gtx
		lineH := th.Measure(gtx, "", kit.Body).Y
		egtx.Constraints = layout.Constraints{Max: image.Pt(inner, codeEdXErrMax*lineH)}
		m := op.Record(gtx.Ops)
		d := th.Wrapped(egtx, p.err, kit.Body, th.Down)
		errOps = m.Stop()
		errH = min(d.Size.Y, codeEdXErrMax*lineH) + dp(codeEdXGap)
	}
	codeH := max(0, size.Y-top-foot-errH)
	p.codeRect = image.Rect(0, top, size.X, top+codeH).Add(s.over.rect.Min).Add(image.Pt(0, s.over.rect.Dy()-size.Y))
	cgtx := gtx
	cgtx.Constraints = layout.Exact(image.Pt(size.X, codeH))
	at = op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	kit.Fill(gtx, image.Rect(0, -1, size.X, 0), 0, th.Border)
	p.code.Layout(cgtx, th)
	at.Pop()
	y := top + codeH
	kit.Fill(gtx, image.Rect(0, y, size.X, y+max(1, dp(1))), 0, th.Border)
	if p.err != "" {
		at := op.Offset(image.Pt(pad, y+dp(codeEdXGap))).Push(gtx.Ops)
		cl := clip.Rect{Max: image.Pt(inner, errH)}.Push(gtx.Ops)
		errOps.Add(gtx.Ops)
		cl.Pop()
		at.Pop()
		y += errH
	}
	line, col := p.code.Caret()
	status := "Line " + strconv.Itoa(line) + ", Col " + strconv.Itoa(col)
	switch {
	case p.saving:
		status += " · saving"
	case p.code.Changed():
		status += " · not saved"
	}
	lineH := th.Measure(gtx, "", kit.Small).Y
	at = op.Offset(image.Pt(pad, y+(foot-lineH)/2)).Push(gtx.Ops)
	sgtx := gtx
	sgtx.Constraints = layout.Constraints{Max: image.Pt(inner, lineH)}
	th.Label(sgtx, status, kit.Small, th.Muted)
	at.Pop()
	return layout.Dimensions{Size: size}
}
