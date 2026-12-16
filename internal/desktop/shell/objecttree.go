package shell

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The rail's third page, "Object tree and data window" (measurements 6.3, 32.3): a segmented control with
// two tabs, and under it the tree of what the active chart holds, or the values at the crosshair
// (datawindow.go).
//
// The tree lists the chart's series, its compares, the studies drawn on the price, the volume and the
// drawings of the symbol on screen, and after them each indicator pane's study with the drawings in that
// pane. A chart with an indicator pane has a row for each pane and what the pane holds under it, one level
// in; a chart of one pane has everything at the left, as tradingview.com was measured with one (P for the
// rest: section 32 was read with a series and a volume, without a compare, a drawing or a second pane).
//
// A click on a row selects it: a drawing on the chart, as a click on the drawing does, and anything else in
// the tree alone, since the chart selects no study (a difference from TradingView, whose chart does). Under
// the pointer a study, a compare and the volume have Hide and Remove, and a drawing Hide, Lock and Remove
// (the lock is a proposal: TradingView showed none on a study). The series has no button: the app can't hide
// a chart's own series. Each is the edit that the legend's or the drawing toolbar's button makes, in one
// update, with an undo entry where that one has one.
//
// TradingView's toolbar over the tree (groups, clone, move to, manage layout drawings) isn't built: visual
// order and groups are stage 7's.

// The page's id and name.
const (
	objectTreeID   = "objecttree"
	objectTreeName = "Object tree and data window"
)

// The page's lengths in dp: the head is the Alerts page's control (32.2); what is under the control wasn't
// measured without TradingView's toolbar (P).
const (
	treeXHeadPad = 12 // under the control
	treeXIcon    = 24 // a row's icon, in the tree's box of 28
)

// chartTools is what a shell keeps of the chart tools' panels: the object tree and the data window, the
// editor, the snapshot's menu and the export's dialog. It is made when it is first asked for and goes with
// the shell, so that the Shell needs no field for it.
type chartTools struct {
	tree   objectTreePage
	queue  toolsQueue
	editor editorPage
	snap   snapshotState
	export exportData
	ptq    ptqTab
}

var chartToolStates sync.Map // *Shell to *chartTools

// toolsOf is s's chart tools.
func (s *Shell) toolsOf() *chartTools {
	if v, ok := chartToolStates.Load(s); ok {
		return v.(*chartTools)
	}
	v, _ := chartToolStates.LoadOrStore(s, &chartTools{})
	return v.(*chartTools)
}

// objectTreePage is the page's state.
type objectTreePage struct {
	tab  int // 0 Object tree, 1 Data window
	tabs [2]kit.Area
	tree kit.Tree
	// selected is the id of the selected row that isn't a drawing's; a drawing's row is selected while the
	// chart has the drawing selected.
	selected string
	rows     []kit.TreeRow
	body     image.Rectangle // where the tree was drawn, in px of the window
	dw       dataWindow
}

func init() {
	addRailPage(railPage{
		ID: objectTreeID, Name: objectTreeName, Order: 30,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailObjecttree.Draw(gtx, railIcon, c) },
		Head:   (*Shell).layoutTreeHead,
		Layout: (*Shell).layoutTreeBody,
	})
	// The chart menu's row, which stage 2 has disabled.
	addMenuRow(MenuChart, menuRow{ID: "objecttree", Order: 90, Group: 4, // the placeholder's own, which count
		Row: func(*Shell, menuCtx) (kit.MenuItem, bool) { return kit.MenuItem{Label: "Object tree"}, true },
		Act: func(s *Shell, _ menuCtx) { s.openObjectTree(0) },
	})
	addShellInit("charttools", func(s *Shell) {
		s.onClose(func() {
			t := s.toolsOf()
			t.queue.close()
			t.editor.close()
			chartToolStates.Delete(s)
		})
		// Delete with a row selected that isn't a drawing's removes what the row is, while the tree has the
		// keyboard: a selected drawing is the chart's own, which the drawings' key removes.
		for _, name := range []key.Name{key.NameDeleteBackward, key.NameDeleteForward} {
			s.addBinding(binding{Name: name, Web: true, When: s.treeTakesDelete, Do: func() {
				p := &s.toolsOf().tree
				s.treeEvent(kit.TreeEvent{Row: p.selected, Button: kit.TreeRemove, Kind: kit.TreeButtonClick})
			}})
		}
	})
}

// treeTakesDelete is whether Delete is the tree's: it has the keyboard and a row selected that isn't a drawing's.
func (s *Shell) treeTakesDelete() bool {
	p := &s.toolsOf().tree
	return p.tree.Focused() && p.selected != "" && p.selected != "series" && s.treeShown()
}

// treeShown is whether the page is on screen.
func (s *Shell) treeShown() bool {
	return !s.regions.side.Empty() && s.sidePage().ID == objectTreeID
}

// openObjectTree opens the page on a tab: 0 the tree, 1 the data window.
func (s *Shell) openObjectTree(tab int) {
	s.toolsOf().tree.tab = tab
	s.openRailPage(objectTreeID)
}

// layoutTreeHead draws the page's head: the control with its two tabs, as the Alerts page has it (32.2).
func (s *Shell) layoutTreeHead(gtx layout.Context) layout.Dimensions {
	p, th, dp := &s.toolsOf().tree, s.th, gtx.Dp
	p.tabs[0].Label, p.tabs[1].Label = "Object tree", "Data window"
	p.tabs[1].Tip = kit.Tip{Name: "Data window", Keys: s.keysOf(dataWindowKeys)}
	for i := range p.tabs {
		if p.tabs[i].Clicked(gtx) {
			p.tab = i
		}
	}
	width := gtx.Constraints.Max.X
	track := image.Rect(dp(alertsHeadX), dp(alertsHeadY), dp(alertsHeadX)+dp(alertsHeadW), dp(alertsHeadY)+dp(alertsHeadH))
	track.Max.X = min(track.Max.X, width-dp(alertsHeadX))
	kit.Fill(gtx, track, dp(alertsHeadR), th.Hover)
	in := (dp(alertsHeadH) - dp(alertsTabH)) / 2
	tabW := (track.Dx() - 3*in) / 2
	for i := range p.tabs {
		r := image.Rect(track.Min.X+in+i*(tabW+in), track.Min.Y+in, track.Min.X+in+i*(tabW+in)+tabW, track.Max.Y-in)
		col := th.Text
		if th.Name == "light" {
			col = color.NRGBA{0x46, 0x46, 0x46, 0xff}
		}
		if i == p.tab {
			surface := color.NRGBA{0x46, 0x46, 0x46, 0xff}
			col = th.Strong
			if th.Name == "light" {
				surface = th.Bg
			}
			kit.Fill(gtx, r, dp(alertsTabR), surface)
		}
		at := op.Offset(r.Min).Push(gtx.Ops)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: r.Size()}
		m := op.Record(gtx.Ops)
		d := th.Centred(lgtx, p.tabs[i].Label, 14, font.Medium, gtx.Sp(18), col)
		text := m.Stop()
		t := op.Offset(image.Pt((r.Dx()-d.Size.X)/2, (r.Dy()-d.Size.Y)/2)).Push(gtx.Ops)
		text.Add(gtx.Ops)
		t.Pop()
		p.tabs[i].Layout(gtx, th, r.Size(), alertsTabR)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, track.Max.Y+dp(treeXHeadPad))}
}

// layoutTreeBody draws the open tab under the head, for the active chart.
func (s *Shell) layoutTreeBody(gtx layout.Context) layout.Dimensions {
	p := &s.toolsOf().tree
	size := gtx.Constraints.Max
	head := s.regions.side.Dy() - size.Y
	p.body = image.Rectangle{Min: s.regions.side.Min.Add(image.Pt(0, head)), Max: s.regions.side.Max}
	draw := func() {
		if p.tab == 1 {
			s.layoutDataWindow(gtx)
			return
		}
		for _, e := range p.tree.Events() {
			s.treeEvent(e)
		}
		was := s.treeTakesDelete()
		p.rows = s.treeRows(p.rows[:0])
		p.tree.Layout(gtx, s.th, p.rows)
		if s.treeTakesDelete() != was {
			s.keyFiltersChanged()
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if !s.onSlot(s.cur(), draw) {
		draw()
	}
	return layout.Dimensions{Size: size}
}

// treeIcon draws ic in the middle of a row's icon box, and treeButtonIcon in a button's.
func treeIcon(ic *icons.Icon) func(layout.Context, color.NRGBA) {
	if ic == nil {
		return nil
	}
	return func(gtx layout.Context, c color.NRGBA) {
		in := gtx.Dp(unit.Dp(kit.TreeIconBox-treeXIcon) / 2)
		defer op.Offset(image.Pt(in, in)).Push(gtx.Ops).Pop()
		ic.Draw(gtx, treeXIcon, c)
	}
}

func treeButtonIcon(ic *icons.Icon) func(layout.Context, color.NRGBA) {
	return func(gtx layout.Context, c color.NRGBA) { ic.Draw(gtx, kit.TreeButtonIcon, c) }
}

// The rows' buttons.
// treeEye is a row's eye: the row's own hidden state, which a click toggles. A mode that hides the row's kind
// anyway (Hide all drawings, Hide indicators) dims the row and is named in the tip, since the eye doesn't
// stand for it: a click under it hides or shows the row itself (P).
func treeEye(hidden bool, mode string) kit.TreeButton {
	if hidden {
		return kit.TreeButton{ID: "hide", Icon: treeButtonIcon(icons.EyeOff), Tip: "Show", On: true}
	}
	return kit.TreeButton{ID: "hide", Icon: treeButtonIcon(icons.Eye), Tip: treeModeTip("Hide", mode)}
}

// treeLock is a drawing's lock, its own as the eye is; Lock all drawings is named in the tip.
func treeLock(locked bool, mode string) kit.TreeButton {
	if locked {
		return kit.TreeButton{ID: "lock", Icon: treeButtonIcon(icons.Lock), Tip: "Unlock", On: true}
	}
	return kit.TreeButton{ID: "lock", Icon: treeButtonIcon(icons.LockOpen), Tip: treeModeTip("Lock", mode)}
}

// treeModeTip is a button's tip with the mode that acts on the row anyway, "" for none.
func treeModeTip(tip, mode string) string {
	if mode == "" {
		return tip
	}
	return tip + " (" + mode + ")"
}

// treeMode is mode's words when on is set, else "".
func treeMode(on bool, mode string) string {
	if !on {
		return ""
	}
	return mode
}

func treeBin() kit.TreeButton {
	return kit.TreeButton{ID: kit.TreeRemove, Icon: treeButtonIcon(icons.Trash), Tip: "Remove"}
}

// seriesTitle is the series' name in the tree: the symbol, its exchange and the interval (32.3: "AAPL ·
// NASDAQ, 1D").
func seriesTitle(sym, tf string) string {
	name := ticker(sym)
	if exch, _, ok := strings.Cut(strings.TrimPrefix(sym, "SPREAD:"), ":"); ok && !strings.HasPrefix(sym, "SPREAD:") {
		name += " · " + exch
	}
	return name + ", " + tfLabel(tf)
}

// treeRows is the tree of the chart the shell works on, added to rows.
func (s *Shell) treeRows(rows []kit.TreeRow) []kit.TreeRow {
	p := &s.toolsOf().tree
	v := &s.shown
	hideDrawings, hideStudies := s.hiding()
	lockAll := s.drawMode().LockAll
	sel, _ := s.chart.Selected()

	// The panes: the price pane, then each pane a study of the chart has, in the chart's order.
	paneOf := map[string]int{} // by a study's uid
	for _, st := range s.chart.Studies() {
		if st.ID != "" {
			paneOf[st.ID] = st.Pane
		}
	}
	var panes []int
	for _, in := range v.Indicators {
		if in.UID == nil {
			continue
		}
		if n := paneOf[*in.UID]; n > 0 && !slices.Contains(panes, n) {
			panes = append(panes, n)
		}
	}
	slices.Sort(panes)
	depth := 0
	if len(panes) > 0 {
		depth = 1
	}
	row := func(r kit.TreeRow) {
		r.Depth = depth
		switch {
		case strings.HasPrefix(r.ID, "drawing:"):
			r.Selected = sel != "" && r.ID == "drawing:"+sel
		default:
			r.Selected = sel == "" && r.ID == p.selected
		}
		rows = append(rows, r)
	}
	drawingsIn := func(uid string) {
		for _, d := range v.Drawings {
			if d.ID == nil || d.Odd != nil {
				continue
			}
			pane := ""
			if d.Pane != nil {
				pane = *d.Pane
			}
			if pane != uid {
				continue
			}
			name, typ := "Drawing", ""
			if d.Type != nil {
				typ = *d.Type
				if info, ok := drawings.InfoOf(typ); ok {
					name = info.Name
				}
			}
			hidden := d.Hidden != nil && *d.Hidden
			locked := d.Locked != nil && *d.Locked
			hint := ""
			if d.Text != nil {
				hint, _, _ = strings.Cut(*d.Text, "\n")
			}
			row(kit.TreeRow{ID: "drawing:" + *d.ID, Icon: treeIcon(toolIcons[typ]), Text: name, Hint: hint, Dim: hidden || hideDrawings,
				Buttons: []kit.TreeButton{treeEye(hidden, treeMode(hideDrawings, "all drawings are hidden")), treeLock(locked, treeMode(lockAll, "all drawings are locked")), treeBin()}})
		}
	}
	study := func(in state.Indicator) {
		uid := *in.UID
		name, args := "", ""
		for _, st := range s.chart.Studies() {
			if st.ID == uid {
				name, args = st.Name, st.Args
			}
		}
		if name == "" && in.ID != nil {
			name = s.defName(*in.ID)
		}
		hidden := in.Hidden != nil && *in.Hidden
		row(kit.TreeRow{ID: "study:" + uid, Icon: treeIcon(icons.Indicators), Text: name, Hint: args, Dim: hidden || hideStudies,
			Buttons: []kit.TreeButton{treeEye(hidden, treeMode(hideStudies, "indicators are hidden")), treeBin()}})
	}

	if len(panes) > 0 {
		rows = append(rows, kit.TreeRow{ID: "pane:0", Text: "Main pane"})
	}
	row(kit.TreeRow{ID: "series", Icon: treeIcon(icons.TypeCandles), Text: seriesTitle(v.Symbol, v.TF), Bold: true})
	for _, sym := range v.Compares {
		o := v.CompareOpts[sym]
		hidden := o.Hidden != nil && *o.Hidden
		row(kit.TreeRow{ID: "compare:" + sym, Icon: treeIcon(icons.Compare), Text: ticker(sym), Dim: hidden,
			Buttons: []kit.TreeButton{treeEye(hidden, ""), treeBin()}})
	}
	for _, in := range v.Indicators {
		if in.UID != nil && paneOf[*in.UID] <= 0 {
			study(in)
		}
	}
	if v.Volume || s.studies.volumeRow {
		row(kit.TreeRow{ID: "volume", Icon: treeIcon(icons.Indicators), Text: "Vol", Dim: !v.Volume || hideStudies,
			Buttons: []kit.TreeButton{treeEye(!v.Volume, treeMode(hideStudies, "indicators are hidden")), treeBin()}})
	}
	drawingsIn("")
	for k, n := range panes {
		rows = append(rows, kit.TreeRow{ID: "pane:" + strconv.Itoa(k+1), Text: "Pane " + strconv.Itoa(k+2)})
		for _, in := range v.Indicators {
			if in.UID != nil && paneOf[*in.UID] == n {
				study(in)
				drawingsIn(*in.UID)
			}
		}
	}
	return rows
}

// treeEvent does what was done to a row, on the chart the shell works on.
func (s *Shell) treeEvent(e kit.TreeEvent) {
	p := &s.toolsOf().tree
	sl := s.slot
	kind, id, _ := strings.Cut(e.Row, ":")
	switch e.Kind {
	case kit.TreeSelect:
		switch kind {
		case "pane":
		case "drawing":
			p.selected = ""
			s.chart.Select(id)
		default:
			p.selected = e.Row
			s.chart.Select("")
		}
		s.keyFiltersChanged()
	case kit.TreeButtonClick:
		switch kind {
		case "drawing":
			i := indexOf(s.shown.Drawings, id)
			if i < 0 {
				return
			}
			d := s.shown.Drawings[i]
			switch e.Button {
			case "hide":
				s.setDrawingHidden(sl, id, !(d.Hidden != nil && *d.Hidden))
			case "lock":
				s.setLocked(id, !(d.Locked != nil && *d.Locked))
			case kit.TreeRemove:
				s.removeDrawing(id)
			}
		case "study":
			if e.Button == "hide" {
				s.toggleIndicator(id)
			} else if e.Button == kit.TreeRemove {
				s.removeIndicator(id)
			}
		case "volume":
			if e.Button == "hide" {
				s.toggleVolume()
			} else if e.Button == kit.TreeRemove {
				s.removeVolume()
			}
		case "compare":
			if e.Button == "hide" {
				s.setCompareOpt(sl, id, func(o *state.CompareOpt) {
					h := !(o.Hidden != nil && *o.Hidden)
					o.Hidden = &h
				})
			} else if e.Button == kit.TreeRemove {
				s.removeCompare(sl, id)
			}
		}
		if e.Button == kit.TreeRemove && p.selected == e.Row {
			p.selected = ""
			s.keyFiltersChanged()
		}
	}
}

// setDrawingHidden hides drawing id of sl's chart, or shows it again, in one edit with an undo entry, "hide
// trendline" or "show trendline" (P: TradingView's labels weren't read). The drawing stays in the list it is
// kept in, so one that is the layout's or global is hidden on every chart that draws it, and one of the
// chart's own there alone. Hiding writes "hidden": true; showing takes the key away, as unlocking does.
func (s *Shell) setDrawingHidden(sl *slot, id string, hidden bool) {
	edit := func() {
		i := indexOf(s.shown.Drawings, id)
		if i < 0 {
			return
		}
		label := "show " + toolName(s.shown.Drawings[i])
		if hidden {
			label = "hide " + toolName(s.shown.Drawings[i])
		}
		s.editDrawings(label, func(list []state.Drawing) []state.Drawing {
			if i := indexOf(list, id); i >= 0 {
				if hidden {
					list[i].Hidden = new(true)
				} else {
					list[i].Hidden = nil
				}
			}
			return list
		})
	}
	if !s.onSlot(sl, edit) && sl == s.slot {
		edit()
	}
}
