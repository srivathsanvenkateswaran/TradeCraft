package shell

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/kit"
)

// The drawing column at the window's left edge (measurements 24.1 and 24.2): a button per group that has a
// built tool, then Measure, Zoom in and Zoom out, then the toggles, then Remove, with a line before each group
// after the first. A tool that isn't built has no button and leaves no gap. In a window too low for the
// column the wheel over it scrolls it. A narrow window keeps it (30.8).

// The column's groups.
const (
	barTools   = iota // the cursors and the groups of tools
	barSingles        // Measure, Zoom in, Zoom out
	barToggles        // Magnet, Keep drawing, Lock, Hide (Tasks D24 and D25)
	barRemove         // Remove (Task D25)
)

// drawBar is the column's state.
type drawBar struct {
	buttons map[string]*kit.ToolButton // by barItem.key; a button keeps its state between frames
	items   []barItem                  // as the last frame laid them out
	scroll  int                        // px the buttons are moved up
	most    int                        // how far they can be
	wheel   bool                       // the tag of the column's handler of the wheel
	menu    barMenu                    // drawflyouts.go
}

// barItem is a button of the column in a frame.
type barItem struct {
	key   string // "cursor", "group:trend", a tool's id, "magnet", …
	group int
	b     *kit.ToolButton
	click func()          // the button's part
	arrow func()          // the strip; nil for a button without one
	rect  image.Rectangle // in the window, as laid out

	top, line int // px in the column before it is scrolled: the button's top, and the line above it, or -1
}

// button is the column's button for key.
func (d *drawBar) button(key string) *kit.ToolButton {
	if d.buttons == nil {
		d.buttons = map[string]*kit.ToolButton{}
	}
	b, ok := d.buttons[key]
	if !ok {
		b = &kit.ToolButton{}
		d.buttons[key] = b
	}
	return b
}

// columnWidth is how wide the column and its gap are in dp. A window of any width has them: tradingview.com's
// column stays at 600, 480 and 360 px, where the rail has gone (30.8, which overturns the overview's
// decision 22).
func columnWidth() int { return leftToolbarWidth + leftGap }

// columnRegions puts the column and its gap at the left of r's middle row, under the header's gap and down
// to the window's bottom, and moves the chart and the bottom bar right of them.
func columnRegions(gtx layout.Context, r *regions, size image.Point, top int) {
	w := min(gtx.Dp(leftToolbarWidth), size.X)
	x := min(w+gtx.Dp(leftGap), size.X)
	r.tools = image.Rect(0, top, w, size.Y)
	r.toolsGap = image.Rect(w, top, x, size.Y)
	r.chart.Min.X, r.bottom.Min.X = x, x
	r.chart.Max.X, r.bottom.Max.X = max(x, r.chart.Max.X), max(x, r.bottom.Max.X)
}

// barItems is the column's buttons in the frame's state, in their order.
func (s *Shell) barItems() []barItem {
	d := &s.bar
	items := d.items[:0]
	armed := s.chart.Tool()
	armedGroup := drawings.GroupNone
	if info, ok := drawings.InfoOf(armed); ok {
		armedGroup = info.Group
	}

	cur := crossCursor
	b := d.button("cursor")
	b.Icon, b.Tip, b.Active = cur.icon, kit.Tip{Name: cur.name, Desc: cur.desc}, armed == ""
	items = append(items, barItem{key: "cursor", group: barTools, b: b, click: func() { s.chart.ArmTool("") }})

	for g := drawings.GroupTrend; g < drawings.GroupNone; g++ {
		_, shown := s.groupOf(g)
		if shown == nil {
			continue
		}
		key := "group:" + groupNames[g]
		b := d.button(key)
		b.Icon, b.Tip, b.Active = toolIcon(shown.ID), s.toolTip(shown), armedGroup == g
		b.ArrowTip, b.Open = kit.Tip{Name: groupTips[g]}, s.barMenuOpen(key)
		id, group := shown.ID, g
		items = append(items, barItem{key: key, group: barTools, b: b, click: func() { s.armTool(id) },
			arrow: func() {
				s.toggleBarMenu(key, true, func() ([]kit.MenuItem, []barMenuRow) { return s.flyoutRows(group) })
			}})
	}

	for _, info := range drawings.Catalogue() {
		if info.Group != drawings.GroupNone || !s.toolShown(info.ID) {
			continue
		}
		in, _ := drawings.InfoOf(info.ID)
		b := d.button(info.ID)
		b.Icon, b.Tip, b.Active = toolIcon(in.ID), s.toolTip(in), armed == in.ID
		id := in.ID
		items = append(items, barItem{key: id, group: barSingles, b: b, click: func() { s.useTool(id) }})
	}
	return items
}

// drawBarEvents does what the column's buttons were clicked for in the frame before. It runs before the
// chart is laid out, which then shows the tool the click armed.
func (s *Shell) drawBarEvents(gtx layout.Context) {
	s.barMenuEvents(gtx)
	for _, it := range s.bar.items {
		for it.b.Clicked(gtx) {
			// A click on a button closes the column's menu, as one on its strip does when it opened it.
			s.closeBarMenu()
			it.click()
		}
		for it.b.ArrowClicked(gtx) {
			if it.arrow != nil {
				it.arrow()
			}
		}
	}
}

// layoutDrawBar draws the column and its gap where s.regions has them. It runs after the chart's events,
// so its buttons show the tool the chart has armed or disarmed in this frame.
func (s *Shell) layoutDrawBar(gtx layout.Context) {
	r, d, th := s.regions.tools, &s.bar, s.th
	if r.Empty() {
		d.items = d.items[:0]
		return
	}
	paint.FillShape(gtx.Ops, th.Page, clip.Rect(s.regions.toolsGap).Op())
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect(r).Op())

	// The wheel over the column scrolls it while it is taller than the window has room for.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -d.scroll, Max: d.most - d.scroll}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			d.scroll += int(e.Scroll.Y)
		}
	}

	items := s.barItems()
	area := clip.Rect(r).Push(gtx.Ops)
	if gtx.Enabled() {
		event.Op(gtx.Ops, &d.wheel)
	}
	// Where each button goes, in the column's own px, and how high they all are.
	y, prev := gtx.Dp(barPad), -1
	for i := range items {
		it := &items[i]
		it.line = -1
		if prev >= 0 && it.group != prev {
			y += gtx.Dp(barPad)
			it.line = y
			y += gtx.Dp(barLine) + gtx.Dp(barPad)
		}
		prev = it.group
		it.top = y
		y += gtx.Dp(barButton)
	}
	height := y + gtx.Dp(barPad)
	d.most = max(0, height-r.Dy())
	d.scroll = max(0, min(d.scroll, d.most))

	bgtx := gtx
	bgtx.Constraints = layout.Constraints{Max: image.Pt(r.Dx(), gtx.Dp(barButton))}
	for i := range items {
		it := &items[i]
		if it.line >= 0 {
			x, ly := r.Min.X+gtx.Dp(barLineX), r.Min.Y+it.line-d.scroll
			kit.Fill(gtx, image.Rect(x, ly, x+gtx.Dp(barLineWidth), ly+gtx.Dp(barLine)), 0, th.Border)
		}
		at := image.Pt(r.Min.X, r.Min.Y+it.top-d.scroll)
		t := op.Offset(at).Push(gtx.Ops)
		size := it.b.Layout(bgtx, th).Size
		t.Pop()
		it.rect = image.Rectangle{Min: at, Max: at.Add(size)}
	}
	area.Pop()
	roundTopCorners(gtx.Ops, r, gtx.Dp(toolbarRadius), th.Page, false, true)
	d.items = items
}

// barItemFor is the column's button for key as the last frame laid it out.
func (s *Shell) barItemFor(key string) (barItem, bool) {
	for _, it := range s.bar.items {
		if it.key == key {
			return it, true
		}
	}
	return barItem{}, false
}
