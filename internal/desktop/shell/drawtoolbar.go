package shell

import (
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The selected drawing's toolbar (measurements 25.2): a floating card over the chart with the grip, the
// tool's own controls (Behaviour.Toolbar), Settings, Lock and Remove. It shows while a drawing is selected
// and none is being placed, at the window's middle 10 dp under the chart's top until its grip moves it; the
// place it is moved to is kept in Prefs.Draw.ToolbarAt. It isn't a popup of the host, so the window's keys,
// ⌫ among them, go on working while it shows. Its colour popup and its menus are popups that hang from its
// buttons, 2 dp under the card.
//
// Each pick is one edit (editDrawings), one undo entry, labelled as TradingView's stack (30.6): "change line
// tool(s) color" for a colour, "change line tool(s) line style" for the style, "change <name>" for the rest
// (P: not read). The opacity slider shows its steps through Chart.Override and writes at its release.

// Lengths of the toolbar's buttons, in dp (25.2).
const (
	tbButton      unit.Dp = 38 // an icon button and a colour button are square
	tbIcon        unit.Dp = 28
	tbIconAt      unit.Dp = 5
	tbHover       unit.Dp = 34 // the square under the pointer, 2 dp in
	tbHoverRadius unit.Dp = 6
	tbColourIcon  unit.Dp = 16
	tbColourX     unit.Dp = 11
	tbColourY     unit.Dp = 7
	tbBarW        unit.Dp = 22
	tbBarH        unit.Dp = 4
	tbBarY        unit.Dp = 27 // 4 dp under the icon (measured 2026-12-09, 30.11)
	tbBarRadius   unit.Dp = 2
	tbWidthW      unit.Dp = 70 // the width's button with its number
	tbPadLeft     unit.Dp = 10
	tbPadRight    unit.Dp = 11
	tbSample      unit.Dp = 18 // the width's line
	tbSampleGap   unit.Dp = 7  // between the line and the number
	tbTop         unit.Dp = 10 // from the chart's top to the card's
	tbPopupGap    unit.Dp = 2  // from the card to its popups
	tbWidthMenu   unit.Dp = 80
	tbStyleMenu   unit.Dp = 138
	tbFontMenu    unit.Dp = 49
	tbTipGap      unit.Dp = 2 // from a tooltip to the card
)

// The names of the toolbar's own buttons: TradingView's tooltips.
const (
	tbSettings = "Settings"
	tbLock     = "Lock"
	tbUnlock   = "Unlock"
	tbRemove   = "Remove"
)

// The undo labels of the toolbar's edits (measurements 30.6).
const (
	colourLabel = "change line tool(s) color"
	dashLabel   = "change line tool(s) line style"
)

// fontSizes are the Font size menu's (25.2).
var fontSizes = []float64{8, 10, 11, 12, 14, 16, 18, 20, 22, 24, 28, 32, 40}

// dashIcons are the Style button's and the Style menu's icons, by drawings.Dash.
var dashIcons = [...]*icons.Icon{icons.LineSolid, icons.LineDashed, icons.LineDotted}

// widthIcons are the width menu's lines, 1 to 4 px.
var widthIcons = [...]*icons.Icon{icons.Width1, icons.Width2, icons.Width3, icons.Width4}

// drawToolbar is the toolbar's state.
type drawToolbar struct {
	card     kit.Floating
	shown    bool
	id       string           // the drawing it shows
	controls []toolbarControl // as the last frame laid them out
	areas    map[string]*kit.Area

	palette    kit.Palette
	paletteKey string // the style key the palette sets
	menu       kit.Menu
	menuKey    string // the control whose menu is open
	menuKind   drawings.ControlKind

	overriding bool // the chart draws the opacity's preview
	overrides  int  // how often it was given one, for tests
}

// toolbarControl is a button of the toolbar in a frame.
type toolbarControl struct {
	key      string // "c0", "c1" … for the tool's controls; "settings", "lock", "remove"
	ctl      drawings.Control
	area     *kit.Area
	value    any           // what styleValue reads for it
	colour   color.NRGBA   // a colour button's
	gradient []color.NRGBA // a colour button's over several colours, whose bar is their gradient
	text     string        // the width's number, the font size
	rect     image.Rectangle
}

// area is the toolbar's area for key, kept between frames.
func (t *drawToolbar) area(key string) *kit.Area {
	if t.areas == nil {
		t.areas = map[string]*kit.Area{}
	}
	a, ok := t.areas[key]
	if !ok {
		a = &kit.Area{}
		t.areas[key] = a
	}
	return a
}

// toolbarDrawing is drawing id of the shown symbol, decoded, and its tool's Behaviour.
func (s *Shell) toolbarDrawing(id string) (drawings.Drawing, *drawings.Behaviour, bool) {
	if id == "" {
		return drawings.Drawing{}, nil, false
	}
	i := indexOf(s.shown.Drawings, id)
	if i < 0 {
		return drawings.Drawing{}, nil, false
	}
	d, ok := drawings.Decode(s.shown.Drawings[i])
	if !ok {
		return drawings.Drawing{}, nil, false
	}
	b, ok := drawings.BehaviourOf(d.Info.ID)
	return d, b, ok
}

// drawToolbarEvents does what the toolbar's buttons, its popups and its grip were used for in the frame
// before. It runs before the chart is laid out, which then draws what they changed.
func (s *Shell) drawToolbarEvents(gtx layout.Context) {
	t := &s.tbar
	if at, ok := t.card.Moved(gtx); ok {
		s.keepToolbarAt(gtx, at)
	}
	for _, c := range t.controls {
		for c.area.Clicked(gtx) {
			s.toolbarClicked(c)
		}
	}
	s.toolbarPopupEvents(gtx)
	s.drawMenuEvents(gtx)
}

// toolbarClicked is a click on the toolbar's button c.
func (s *Shell) toolbarClicked(c toolbarControl) {
	t, h := &s.tbar, &s.host
	switch c.key {
	case "settings":
		s.closeToolbarPopups()
		s.openDrawSettingsFromToolbar(t.id)
		return
	case "lock", "remove":
		s.closeToolbarPopups()
		s.toolbarAction(c.key, t.id)
		return
	case "alert":
		s.closeToolbarPopups()
		s.openAlertDialog(s.seedFromDrawing(s.slot, t.id))
		return
	case "order":
		s.closeToolbarPopups()
		s.createLimitOrder(s.slot, t.id)
		return
	}
	d, _, ok := s.toolbarDrawing(t.id)
	if !ok {
		return
	}
	switch c.ctl.Kind {
	case drawings.LineColor, drawings.FillColor, drawings.TextColor, drawings.StopColor, drawings.TargetColor:
		if t.palette.IsOpen(h) && t.paletteKey == c.ctl.Key {
			t.palette.Close(h)
			return
		}
		s.closeToolbarPopups()
		// A control over several colours shows the first, opaque, and its popup has no opacity, as Fib
		// retracement's (30.4): its pick sets them all. (A field on drawings.Control would say so too, but
		// track B's tool files write their controls without field names.)
		var v color.NRGBA
		single := true
		switch x := styleValue(&d, c.ctl.Key).(type) {
		case color.NRGBA:
			v = x
		case []color.NRGBA:
			single = false
			if len(x) > 0 {
				v = x[0]
			}
			v.A = 255
		}
		p := &t.palette
		p.Value, p.Alpha, p.Opacity, p.Gap, p.Focus = opaqueColour(v), v.A, single, tbPopupGap, &s.focus
		if !p.Opacity {
			p.Alpha = 255
		}
		p.Custom = s.customColours()
		t.paletteKey = c.ctl.Key
		p.Open(h, c.area)
	case drawings.WidthMenu, drawings.WidthMenuNarrow, drawings.StyleMenu, drawings.FontSizeMenu:
		if t.menu.IsOpen(h) && t.menuKey == c.key {
			t.menu.Close(h)
			return
		}
		s.closeToolbarPopups()
		t.menu = kit.Menu{Gap: tbPopupGap, Context: true} // hung from the button: 25.2's look, rows of 32, the icon at 8, the label at 40 (kit.Menu.rightClick)
		t.menuKey, t.menuKind = c.key, c.ctl.Kind
		switch c.ctl.Kind {
		case drawings.StyleMenu:
			t.menu.MinWidth = tbStyleMenu
			dash := styleValue(&d, c.ctl.Key)
			for i, name := range []string{"Line", "Dashed line", "Dotted line"} {
				t.menu.Items = append(t.menu.Items, kit.MenuItem{Label: name, Icon: dashIcons[i], Picked: dash == dashNames[i]})
			}
		case drawings.FontSizeMenu:
			t.menu.MinWidth = tbFontMenu
			size := styleValue(&d, c.ctl.Key)
			for _, f := range fontSizes {
				t.menu.Items = append(t.menu.Items, kit.MenuItem{Label: strconv.FormatFloat(f, 'f', -1, 64), Picked: size == f})
			}
		default:
			t.menu.MinWidth = tbWidthMenu
			width := styleValue(&d, c.ctl.Key)
			for i := range 4 {
				t.menu.Items = append(t.menu.Items, kit.MenuItem{Label: strconv.Itoa(i+1) + "px", Icon: widthIcons[i], Picked: width == float64(i+1)})
			}
		}
		t.menu.Open(h, c.area)
	}
}

// opaqueColour is c without its alpha.
func opaqueColour(c color.NRGBA) color.NRGBA {
	c.A = 255
	return c
}

// customColours is the user's own colours, Prefs.Draw.Colors, that parse.
func (s *Shell) customColours() []color.NRGBA {
	var out []color.NRGBA
	s.prefs.view(func(p *Prefs) {
		for _, c := range p.Draw.Colors {
			if col, ok := drawings.ParseColor(c); ok {
				out = append(out, opaqueColour(col))
			}
		}
	})
	return out
}

// toolbarPopupEvents does what the colour popup and the menus were used for.
func (s *Shell) toolbarPopupEvents(gtx layout.Context) {
	t := &s.tbar
	p := &t.palette
	for {
		c, ok := p.Picked(gtx)
		if !ok {
			break
		}
		c.A = p.Alpha
		s.setToolbarStyle(t.paletteKey, c)
	}
	for {
		c, ok := p.Added(gtx)
		if !ok {
			break
		}
		s.prefs.change(func(pr *Prefs) bool {
			hex := drawings.FormatColor(c)
			pr.Draw.Colors = slices.DeleteFunc(pr.Draw.Colors, func(x string) bool { return x == hex })
			pr.Draw.Colors = append([]string{hex}, pr.Draw.Colors...)
			return true
		})
		c.A = p.Alpha
		s.setToolbarStyle(t.paletteKey, c)
	}
	for {
		a, done, ok := p.AlphaChanged(gtx)
		if !ok {
			break
		}
		c := p.Value
		c.A = a
		if done {
			s.setToolbarStyle(t.paletteKey, c)
		} else {
			s.previewToolbarStyle(t.paletteKey, c)
		}
	}
	for {
		i, ok := t.menu.Picked(gtx)
		if !ok {
			break
		}
		key := ""
		for _, c := range t.controls {
			if c.key == t.menuKey {
				key = c.ctl.Key
			}
		}
		switch t.menuKind {
		case drawings.StyleMenu:
			if i < len(dashNames) {
				s.setToolbarStyle(key, dashNames[i])
			}
		case drawings.FontSizeMenu:
			if i < len(fontSizes) {
				s.setToolbarStyle(key, fontSizes[i])
			}
		default:
			s.setToolbarStyle(key, float64(i+1))
		}
	}
}

// styleLabel is the undo label of a change of key (30.6).
func styleLabel(key string, raw state.Drawing, v any) string {
	if _, ok := v.(color.NRGBA); ok {
		return colourLabel // any colour control's, also one over several colours
	}
	if key == "style.dash" {
		return dashLabel
	}
	return "change " + toolName(raw)
}

// withStyle is raw with key set to v: a line colour as setLineColor writes it, the rest as setStyle.
func withStyle(raw state.Drawing, key string, v any) state.Drawing {
	if c, ok := v.(color.NRGBA); ok && key == "color" {
		setLineColor(&raw, c)
	} else {
		setStyle(&raw, key, v)
	}
	return raw
}

// setToolbarStyle writes key of the toolbar's drawing in one edit, and ends a preview.
func (s *Shell) setToolbarStyle(key string, v any) {
	t := &s.tbar
	id := t.id
	if key == "" || id == "" {
		return
	}
	i := indexOf(s.shown.Drawings, id)
	if i < 0 {
		return
	}
	before := s.shown.Drawings[i]
	s.editDrawings(styleLabel(key, before, v), func(list []state.Drawing) []state.Drawing {
		if i := indexOf(list, id); i >= 0 {
			list[i] = withStyle(list[i], key, v)
		}
		return list
	})
	s.rememberEdit(before, id, key, v)
	s.endToolbarPreview()
}

// previewToolbarStyle shows key set to v on the chart, and writes nothing.
func (s *Shell) previewToolbarStyle(key string, v any) {
	t := &s.tbar
	i := indexOf(s.shown.Drawings, t.id)
	if i < 0 {
		return
	}
	d, ok := drawings.Decode(withStyle(s.shown.Drawings[i], key, v))
	if !ok {
		return
	}
	s.chart.Override(d)
	t.overriding = true
	t.overrides++
}

// endToolbarPreview has the chart draw the saved drawing again.
func (s *Shell) endToolbarPreview() {
	if s.tbar.overriding {
		s.chart.ClearOverride()
		s.tbar.overriding = false
	}
}

// closeToolbarPopups closes the colour popup and the menu.
func (s *Shell) closeToolbarPopups() {
	t, h := &s.tbar, &s.host
	if t.palette.IsOpen(h) {
		t.palette.Close(h)
	}
	if t.menu.IsOpen(h) {
		t.menu.Close(h)
	}
	s.endToolbarPreview()
}

// keepToolbarAt keeps where the grip has put the card, in dp from the chart's top left corner.
func (s *Shell) keepToolbarAt(gtx layout.Context, at image.Point) {
	c := s.rect.Min
	ppdp := max(gtx.Metric.PxPerDp, 1e-6)
	dp := [2]int{int(float32(at.X-c.X)/ppdp + 0.5), int(float32(at.Y-c.Y)/ppdp + 0.5)}
	s.prefs.change(func(p *Prefs) bool {
		if p.Draw.ToolbarAt != nil && *p.Draw.ToolbarAt == dp {
			return false
		}
		p.Draw.ToolbarAt = &dp
		return true
	})
}

// toolbarAt is where the card goes, in px of the window: where it was moved to, or its left edge on the
// window's middle and its top 10 dp under the chart's.
func (s *Shell) toolbarAt(gtx layout.Context) image.Point {
	c := s.rect.Min
	var at *[2]int
	s.prefs.view(func(p *Prefs) { at = p.Draw.ToolbarAt })
	if at != nil {
		return c.Add(image.Pt(gtx.Dp(unit.Dp(at[0])), gtx.Dp(unit.Dp(at[1]))))
	}
	return image.Pt(gtx.Constraints.Max.X/2, c.Y+gtx.Dp(tbTop))
}

// layoutDrawToolbar draws the toolbar over the chart for the selected drawing, or nothing. What hangs from
// it closes when the drawing it was opened for isn't the one shown any more.
func (s *Shell) layoutDrawToolbar(gtx layout.Context) {
	s.trackBarAnchor()
	s.drawSettingsWatch()
	s.drawMenuWatch()
	t := &s.tbar
	id, _ := s.chart.Selected()
	d, b, ok := s.toolbarDrawing(id)
	show := ok && !s.chart.Placing()
	if !show || id != t.id {
		s.closeToolbarPopups()
	}
	// The colour popup closed without the slider's release, as at Esc while it was held: what it previewed
	// isn't kept.
	if t.overriding && !t.palette.IsOpen(&s.host) {
		s.endToolbarPreview()
	}
	t.shown = show
	if !show {
		t.id, t.controls = "", t.controls[:0]
		return
	}
	t.id = id
	t.controls = s.toolbarControls(&d, b)
	th := s.th
	t.card.Content = func(gtx layout.Context) layout.Dimensions {
		x := 0
		for i := range t.controls {
			c := &t.controls[i]
			at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			size := s.layoutToolbarButton(gtx, th, c)
			at.Pop()
			c.rect = image.Rectangle{Min: image.Pt(x, 0), Max: image.Pt(x, 0).Add(size)}
			x += size.X
		}
		return layout.Dimensions{Size: image.Pt(x, gtx.Dp(tbButton))}
	}
	t.card.Layout(gtx, th, s.toolbarAt(gtx), s.rect)
	// The buttons' places in the window, for tests and for what hangs from them.
	grip := t.card.Rect().Min.Add(image.Pt(gtx.Dp(24), 0))
	for i := range t.controls {
		t.controls[i].rect = t.controls[i].rect.Add(grip)
	}
}

// toolbarControls is the buttons of drawing d of a tool with Behaviour b, left to right.
func (s *Shell) toolbarControls(d *drawings.Drawing, b *drawings.Behaviour) []toolbarControl {
	t := &s.tbar
	out := t.controls[:0]
	for i, ctl := range b.Toolbar {
		key := "c" + strconv.Itoa(i)
		c := toolbarControl{key: key, ctl: ctl, area: t.area(key), value: styleValue(d, ctl.Key)}
		switch v := c.value.(type) {
		case color.NRGBA:
			c.colour = v
		case []color.NRGBA:
			c.gradient = v
			if len(v) > 0 {
				c.colour = v[0]
			}
		case float64:
			c.text = strconv.FormatFloat(v, 'f', -1, 64)
			if ctl.Kind == drawings.WidthMenu {
				c.text += "px"
			}
		case string:
			c.text = v
		}
		c.area.Label = ctl.Name
		out = append(out, c)
	}
	lock := tbLock
	if d.Locked() {
		lock = tbUnlock // shown pressed (25.1)
	}
	for _, k := range [...]struct{ key, name string }{{"order", createLimitOrder}, {"settings", tbSettings}, {"alert", tbAddAlert}, {"lock", lock}, {"remove", tbRemove}} {
		// Add alert is on a drawing that takes one, in a shell with alerts (alertentries.go).
		if k.key == "alert" && !(s.hasAlerts() && d.Raw.ID != nil && s.drawingTakesAlert(s.slot, *d.Raw.ID)) {
			continue
		}
		// Create limit order is on a Long or Short position, in a shell with a paper account
		// (tradingmenus.go): TradingView's, left of Settings (25.2).
		if k.key == "order" {
			if !s.hasTrading() || d.Raw.ID == nil {
				continue
			}
			if _, ok := s.positionLevels(s.slot, *d.Raw.ID); !ok {
				continue
			}
		}
		c := toolbarControl{key: k.key, area: t.area(k.key)}
		c.area.Label, c.area.On = k.name, k.key == "lock" && d.Locked()
		out = append(out, c)
	}
	return out
}

// layoutToolbarButton draws button c at the origin and returns its size.
func (s *Shell) layoutToolbarButton(gtx layout.Context, th *kit.Theme, c *toolbarControl) image.Point {
	t := &s.tbar
	a := c.area
	// Above the card, 2 dp over it, also where that covers the header, as TradingView's (25.2; 30.11).
	a.Tip = kit.Tip{Name: a.Label, Side: kit.Above, Gap: tbTipGap}
	a.Open = c.key == t.menuKey && t.menu.IsOpen(&s.host) || c.ctl.Key == t.paletteKey && c.key[0] == 'c' && t.palette.IsOpen(&s.host)
	h := gtx.Dp(tbButton)
	w := h
	switch c.ctl.Kind {
	case drawings.WidthMenu:
		if c.key[0] == 'c' {
			w = gtx.Dp(tbWidthW)
		}
	case drawings.FontSizeMenu:
		if c.key[0] == 'c' {
			w = gtx.Dp(tbPadLeft) + th.Measure(gtx, c.text, kit.Roomy).X + gtx.Dp(tbPadRight)
		}
	}
	size := image.Pt(w, h)
	in := gtx.Dp((tbButton - tbHover) / 2)
	if a.Hovered() || a.Open || a.On {
		kit.Fill(gtx, image.Rect(in, in, w-in, h-in), gtx.Dp(tbHoverRadius), th.Hover)
	}
	icon := func(ic *icons.Icon) {
		at := op.Offset(image.Pt(gtx.Dp(tbIconAt), gtx.Dp(tbIconAt))).Push(gtx.Ops)
		ic.Draw(gtx, tbIcon, th.Text)
		at.Pop()
	}
	if ic := toolbarIcon(c.key, a.Label == tbUnlock); ic != nil {
		icon(ic)
	} else {
		s.layoutControl(gtx, th, c, size)
	}
	at := op.Offset(image.Point{}).Push(gtx.Ops)
	a.Layout(gtx, th, size, tbHoverRadius)
	at.Pop()
	return size
}

// toolbarIcon is the icon of the toolbar's own button key, of the toolbar's family (the 28 box), or nil for
// a control of the tool's.
func toolbarIcon(key string, unlock bool) *icons.Icon {
	switch key {
	case "settings":
		return icons.Gear
	case "lock":
		if unlock {
			return icons.LockOpen
		}
		return icons.Lock
	case "remove":
		return icons.Bin
	case "alert":
		return icons.Alert
	case "order":
		return icons.Trade
	}
	return nil
}

// layoutControl draws a control of the tool's own on a button of size.
func (s *Shell) layoutControl(gtx layout.Context, th *kit.Theme, c *toolbarControl, size image.Point) {
	switch c.ctl.Kind {
	case drawings.LineColor, drawings.FillColor, drawings.TextColor, drawings.StopColor, drawings.TargetColor:
		ic := icons.StyleLine
		switch c.ctl.Kind {
		case drawings.TextColor:
			ic = icons.StyleText
		case drawings.FillColor, drawings.StopColor, drawings.TargetColor:
			ic = icons.StyleFill
		}
		at := op.Offset(image.Pt(gtx.Dp(tbColourX), gtx.Dp(tbColourY))).Push(gtx.Ops)
		ic.Draw(gtx, tbColourIcon, th.Text)
		at.Pop()
		bar := colourBar(gtx, size)
		if len(c.gradient) > 1 {
			gradientBar(gtx, bar, gtx.Dp(tbBarRadius), c.gradient)
		} else {
			kit.Fill(gtx, bar, gtx.Dp(tbBarRadius), c.colour)
		}
	case drawings.WidthMenu, drawings.WidthMenuNarrow:
		width, _ := c.value.(float64)
		thick := max(1, gtx.Dp(unit.Dp(width)))
		x, y := gtx.Dp(tbPadLeft), (size.Y-thick)/2
		if c.ctl.Kind == drawings.WidthMenuNarrow {
			x = (size.X - gtx.Dp(tbSample)) / 2
		}
		kit.Fill(gtx, image.Rect(x, y, x+gtx.Dp(tbSample), y+thick), 0, th.Text)
		if c.ctl.Kind == drawings.WidthMenu {
			s.toolbarText(gtx, th, c.text, x+gtx.Dp(tbSample)+gtx.Dp(tbSampleGap), size.Y)
		}
	case drawings.StyleMenu:
		ic := dashIcons[0]
		if i := slices.Index(dashNames[:], c.text); i >= 0 {
			ic = dashIcons[i]
		}
		at := op.Offset(image.Pt(gtx.Dp(tbIconAt), gtx.Dp(tbIconAt))).Push(gtx.Ops)
		ic.Draw(gtx, tbIcon, th.Text)
		at.Pop()
	case drawings.FontSizeMenu:
		s.toolbarText(gtx, th, c.text, gtx.Dp(tbPadLeft), size.Y)
	}
}

// toolbarText draws s in 14 sp at x, in the middle of a button h px high.
func (s *Shell) toolbarText(gtx layout.Context, th *kit.Theme, text string, x, h int) {
	m := op.Record(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(100), h)}
	d := th.Label(lgtx, text, kit.Roomy, th.Text)
	call := m.Stop()
	at := op.Offset(image.Pt(x, (h-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
}

// toolbarAction is the Lock and Remove buttons. Lock is Unlock on a locked drawing; Remove removes it, as ⌫
// does, also a locked one (25.1, 25.2).
func (s *Shell) toolbarAction(key, id string) {
	switch key {
	case "lock":
		d, _, ok := s.toolbarDrawing(id)
		if ok {
			s.setLocked(id, !d.Locked())
		}
	case "remove":
		s.removeDrawing(id)
	}
}

// setLocked locks or unlocks drawing id in one edit, "lock trendline" or "unlock trendline" (30.6). Locking
// writes "locked": true; unlocking takes the key away, so that a drawing unlocked reads as one never
// locked.
func (s *Shell) setLocked(id string, on bool) {
	i := indexOf(s.shown.Drawings, id)
	if i < 0 {
		return
	}
	label := "lock " + toolName(s.shown.Drawings[i])
	if !on {
		label = "un" + label
	}
	s.editDrawings(label, func(list []state.Drawing) []state.Drawing {
		if i := indexOf(list, id); i >= 0 {
			if on {
				list[i].Locked = new(true)
			} else {
				list[i].Locked = nil
			}
		}
		return list
	})
}

// colourBar is where a colour button of size has the bar in its colour: 22 × 4 in the middle of its width,
// under the icon (25.2).
func colourBar(gtx layout.Context, size image.Point) image.Rectangle {
	x, y := (size.X-gtx.Dp(tbBarW))/2, gtx.Dp(tbBarY)
	return image.Rect(x, y, x+gtx.Dp(tbBarW), y+gtx.Dp(tbBarH))
}

// gradientBar fills r, its corners round by radius, with cs from left to right, each blending into the next.
func gradientBar(gtx layout.Context, r image.Rectangle, radius int, cs []color.NRGBA) {
	defer kept.RRect(clip.UniformRRect(r, radius)).Push(gtx.Ops).Pop()
	n := len(cs) - 1
	for i := range n {
		x0 := r.Min.X + i*r.Dx()/n
		x1 := r.Min.X + (i+1)*r.Dx()/n
		seg := clip.Rect(image.Rect(x0, r.Min.Y, x1, r.Max.Y)).Push(gtx.Ops)
		paint.LinearGradientOp{
			Stop1: f32.Pt(float32(x0), 0), Color1: cs[i],
			Stop2: f32.Pt(float32(x1), 0), Color2: cs[i+1],
		}.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		seg.Pop()
	}
}
