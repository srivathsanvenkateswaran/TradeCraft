package shell

import (
	"context"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kept"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/theme"
)

// The header's lengths in dp, measured on tradingview.com (measurements file, sections 2 and 2.1 to 2.4).
// TradingView's px are the shell's dp.
const (
	// menuButtonWidth is the main menu's button, as high as the header; markSize is the picture in it,
	// which on TradingView is the account's.
	menuButtonWidth = 52
	markSize        = 28
	// A button's fill under the pointer is barInset inside its box, with corners of barRadius. Buttons
	// touch, so two fills are 4 apart.
	barInset  = 2
	barRadius = 6
	// The symbol button is a pill of symbolWidth × symbolHeight with symbolMargin at its sides and its
	// text symbolPad inside it.
	symbolWidth  = 128
	symbolHeight = 28
	symbolMargin = 4
	symbolPad    = 12
	// A separator is separatorWidth wide with a line of 1 × separatorLine in its middle.
	separatorWidth = 9
	separatorLine  = 22
	// An interval's button has tfPad at each side of its label. The button that opens the interval menu
	// is moreWidth wide with a chevron of chevronWidth × chevronHeight, or, when no interval is starred,
	// the current interval with tfAlonePad at each side, tfAloneWidth wide at least.
	tfPad         = 6
	tfAlonePad    = 10
	tfAloneWidth  = 37
	moreWidth     = 24
	chevronWidth  = 8
	chevronHeight = 4
	// The Indicators button: the icon's box of indsIcon is indsLeft inside it, its label indsGap after the
	// icon and indsRight before the button's right edge.
	indsLeft  = 5
	indsIcon  = 28
	indsGap   = 4
	indsRight = 10
	// scrollWidth is an arrow at the edge of a header that is wider than the window.
	scrollWidth = 24
	// The data sources' dot is statusDot across, in the middle of a box of statusWidth at the right end.
	// TradingView has nothing like it; the box is as wide as one of its icon buttons.
	statusWidth = 38
	statusDot   = 9
	// The Settings button is as wide as the header is high, as TradingView's, with the gear in its middle:
	// TradingView's drawing is 21 × 18 in its box of 28.
	settingsButtonWidth = 38
	settingsIconSize    = 20
	// Undo and Redo are 38 × 38 with an icon of 28 (measurements 2, rows 9 and 10), after the Indicators
	// button and a separator.
	undoButtonWidth = 38
	undoIconSize    = 28
)

// helpURL is what Help opens: the README, as today's browser version's Help does.
const helpURL = "https://github.com/srivathsanvenkateswaran/TradeCraft#readme"

// headerColours are the header's colours the theme has no token for, as measured: TradingView's
// container-fill-primary-neutral-light and -normal, and its scroll arrows.
type headerColours struct {
	pill, pillHover color.NRGBA // the symbol button and the current interval's button; under the pointer
	scrollFill      color.NRGBA // an arrow's ground, over the header
}

func headerColoursOf(name string) headerColours {
	if name == theme.Light.Name {
		return headerColours{
			pill: theme.Hex("#ebebeb"), pillHover: theme.Hex("#dbdbdb"),
			scrollFill: theme.RGBA(19, 19, 19, 0.6),
		}
	}
	return headerColours{
		pill: theme.Hex("#303030"), pillHover: theme.Hex("#464646"),
		scrollFill: theme.RGBA(112, 112, 112, 0.6),
	}
}

// amber is the status dot while some data source fails, as in today's browser version.
var amber = theme.Hex("#f7a600")

// header is the top bar: the main menu's button, which stays at the left, and after it the symbol, the
// intervals, the chart type and, at the right end, the data sources' dot. What comes in later stages
// isn't there and leaves no gap.
type header struct {
	menu, symbol, more kit.Area
	kind               kit.Area        // the chart-type button (charttype.go)
	settings           kit.Area        // opens the Settings dialog (settings.go)
	inds               kit.Area        // the Indicators button (picker.go)
	undo, redo         kit.Area        // Undo and Redo (undo.go)
	left, right        kit.Area        // the arrows of a header wider than the window
	dot                kit.Hint        // the data sources' dot: a tooltip, and no stop for Tab
	dotRect            image.Rectangle // where the dot's box was drawn last, in px of the window

	tfs      map[string]*tfButton // by interval; a button keeps its place in memory while it is shown or not
	shownTfs []*tfButton          // of the last layout, left to right
	// extra is the last interval chosen that isn't starred. It has a button after the starred ones until
	// another takes its place, as on tradingview.com, which forgets it when the page is loaded again.
	extra string

	scroll, most int  // how far the content is moved to the left, and how far it can be, in px
	over         bool // the pointer is over the header right of the menu's button; also the handler's tag

	moreTf   string // the interval the menu's button says while nothing is starred
	onSymbol func() // what a click on the symbol button does: Task 26's symbol search

	// focused is the button that has the keyboard's focus, which is scrolled into view when it gets it.
	focused *kit.Area

	// checks asks the data sources how they are, after each load; sources is the last answer, if any.
	checks    loader.Loader[sourceStatus]
	sources   sourceStatus
	hasSource bool

	// items is the buttons that files add for themselves, by group and order (headeritems.go).
	items []*headerItem
}

// tfButton is an interval's button in the header.
type tfButton struct {
	tf    string
	area  kit.Area
	width int // of the last layout, in px
}

// sourceLevel is what the data sources' dot says.
type sourceLevel uint8

const (
	sourcesUnknown sourceLevel = iota // not asked yet
	sourcesOK
	sourcesFailing // some fail, and fallbacks are in use
	sourcesDown    // they couldn't be asked
)

// sourceStatus is the data sources' state and the dot's tooltip.
type sourceStatus struct {
	level sourceLevel
	tip   string
}

// sourcesTimeout bounds one question to the data sources.
const sourcesTimeout = 15 * time.Second

// status is the data sources' state as of the last answer.
func (h *header) status() sourceStatus {
	if h.hasSource {
		return h.sources
	}
	return sourceStatus{sourcesUnknown, "Checking the data sources"}
}

// statusOf is what Data.Sources' answer means. The sentences are today's browser version's.
func statusOf(sources map[string]Source, err error) sourceStatus {
	if err != nil {
		return sourceStatus{sourcesDown, "The local server is not responding. Is it still running?"}
	}
	var failing []string
	for name, src := range sources {
		if !src.OK {
			failing = append(failing, name)
		}
	}
	if len(failing) == 0 {
		return sourceStatus{sourcesOK, "All data sources responding"}
	}
	slices.Sort(failing)
	return sourceStatus{sourcesFailing, "Some sources are failing (" + strings.Join(failing, ", ") + "); fallbacks are in use."}
}

// checkSources asks the data sources how they are, on a goroutine of its own whose wake shows the answer.
// It is called when a load's result has been shown, so the question doesn't hold the chart back, also
// when Data answers over HTTP (stage 1c). The browser asks every 60 s instead, which here would be a
// frame a minute in an idle window.
func (s *Shell) checkSources() {
	data := s.cfg.Data
	s.header.checks.Start("sources", func(ctx context.Context) (sourceStatus, error) {
		return statusOf(data.Sources(ctx)), nil
	})
}

// takeSources keeps the data sources' answer, when one has come.
func (s *Shell) takeSources() {
	if r, ok := s.header.checks.Take(); ok {
		s.header.sources, s.header.hasSource = r.Val, true
	}
}

// statusColour is the dot's colour.
func (s *Shell) statusColour() color.NRGBA {
	switch s.header.status().level {
	case sourcesOK:
		return s.th.Up
	case sourcesFailing:
		return amber
	case sourcesDown:
		return s.th.Down
	}
	return s.th.Muted
}

// tfButtons is the header's interval buttons for the state on screen: the starred ones in the order of
// their length, then the extra one.
func (s *Shell) tfButtons() []*tfButton {
	h := &s.header
	favs := s.favourites()
	// The interval on screen has a button, whoever chose it: a row of the menu, the change-interval box
	// or a browser tab.
	if !slices.Contains(favs, s.shown.TF) {
		h.extra = s.shown.TF
	}
	if h.tfs == nil {
		h.tfs = map[string]*tfButton{}
	}
	shown := h.shownTfs[:0]
	add := func(tf string) {
		b := h.tfs[tf]
		if b == nil {
			b = &tfButton{tf: tf}
			b.area.Label, b.area.Tip = tfLabel(tf), kit.Tip{Name: tfName(tf)}
			h.tfs[tf] = b
		}
		b.area.On = tf == s.shown.TF
		shown = append(shown, b)
	}
	for _, tf := range favs {
		add(tf)
	}
	if h.extra != "" && !slices.Contains(favs, h.extra) && len(favs) > 0 {
		add(h.extra)
	}
	h.shownTfs = shown
	return shown
}

// headerEvents does what the clicks and the wheel on the header ask for, before it is drawn.
func (s *Shell) headerEvents(gtx layout.Context) {
	h := &s.header
	for h.menu.Clicked(gtx) {
		s.toggleMainMenu()
	}
	for h.symbol.Clicked(gtx) {
		if h.onSymbol != nil {
			h.onSymbol()
		}
	}
	for h.more.Clicked(gtx) {
		s.toggleTfMenu()
	}
	for h.kind.Clicked(gtx) {
		s.toggleTypeMenu(gtx)
	}
	for h.inds.Clicked(gtx) {
		s.openPicker()
	}
	for h.undo.Clicked(gtx) {
		s.undo()
	}
	for h.redo.Clicked(gtx) {
		s.redo()
	}
	for h.settings.Clicked(gtx) {
		s.openChartSettings()
	}
	picked := ""
	for _, b := range h.shownTfs {
		for b.area.Clicked(gtx) {
			picked = b.tf
		}
	}
	if picked != "" {
		s.pickTf(picked)
	}
	// An arrow moves the header by what shows of it between the arrows.
	page := max(1, s.regions.header.Dx()-gtx.Dp(menuButtonWidth)-2*gtx.Dp(scrollWidth))
	for h.left.Clicked(gtx) {
		h.scroll -= page
	}
	for h.right.Clicked(gtx) {
		h.scroll += page
	}
	if !gtx.Enabled() {
		h.over = false
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &h.over, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -h.scroll, Max: h.most - h.scroll},
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			h.over = true
		case pointer.Leave, pointer.Cancel:
			h.over = false
		case pointer.Scroll:
			h.scroll += int(math.Round(float64(e.Scroll.X)))
		}
	}
}

// layoutHeader draws the header in r, which is at the window's top left.
//
// Narrower than its content it does what tradingview.com's does: nothing is left out, the content moves
// sideways with the wheel, and while the pointer is over it an arrow at each edge that has more behind it
// moves it by a page. The main menu's button stays where it is.
func (s *Shell) layoutHeader(gtx layout.Context, r image.Rectangle) {
	h, th := &s.header, s.th
	paint.FillShape(gtx.Ops, th.Bg, clip.Rect(r).Op())
	s.headerEvents(gtx)
	if r.Empty() {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	cols := headerColoursOf(th.Name)
	height := r.Dy()
	dp := gtx.Dp
	bold := *th
	bold.Font.Weight = font.SemiBold

	// The main menu's button.
	menuW := min(dp(menuButtonWidth), r.Dx())
	menuRect := image.Rect(0, 0, menuW, height)
	h.menu.Label, h.menu.Open = "Main menu", s.mainMenu.menu.IsOpen(&s.host)
	barFill(gtx, th, menuRect, &h.menu, false, cols)
	mark := dp(markSize)
	Logo(gtx, image.Pt((menuW-mark)/2, (height-mark)/2), mark)
	h.menu.Layout(gtx, th, menuRect.Size(), barRadius)

	// Where the rest is, from the content's left edge. The registered buttons lose their labels first when
	// the header is narrower than its content (measurements 2.2), and then it scrolls.
	room := r.Dx() - menuW
	buttons := s.tfButtons()
	full := h.itemsWidth(gtx, afterSymbol, false) + h.itemsWidth(gtx, afterIndicators, false) + h.itemsWidth(gtx, rightGroup, false) + h.itemsWidth(gtx, afterSettings, false)
	narrowed := h.itemsWidth(gtx, afterSymbol, true) + h.itemsWidth(gtx, afterIndicators, true) + h.itemsWidth(gtx, rightGroup, true) + h.itemsWidth(gtx, afterSettings, true)
	narrow := false
	symbolX := dp(symbolMargin)
	x := symbolX + dp(symbolWidth) + dp(symbolMargin)
	symItemsX := x
	x += h.itemsWidth(gtx, afterSymbol, narrow)
	separatorX := x
	x += dp(separatorWidth)
	tfX := x
	for _, b := range buttons {
		b.width = th.Measure(gtx, b.area.Label, kit.Roomy).X + 2*dp(tfPad)
		x += b.width
	}
	moreX, moreW := x, dp(moreWidth)
	h.more.Open = s.tfMenu.menu.IsOpen(&s.host)
	if len(buttons) == 0 {
		// Nothing is starred: the button says the interval on screen.
		if h.moreTf != s.shown.TF || h.more.Label == "" {
			h.moreTf = s.shown.TF
			h.more.Label, h.more.Tip = tfLabel(s.shown.TF), kit.Tip{Name: tfName(s.shown.TF)}
		}
		moreW = max(th.Measure(gtx, h.more.Label, kit.Roomy).X+2*dp(tfAlonePad), dp(tfAloneWidth))
	} else {
		h.more.Label, h.more.Tip = "", kit.Tip{Name: "Chart interval"}
	}
	x += moreW
	typeSeparatorX := x
	x += dp(separatorWidth)
	typeX := x
	x += dp(typeButtonWidth)
	indsSeparatorX := x
	x += dp(separatorWidth)
	indsX := x
	indsW := dp(indsLeft) + dp(indsIcon) + dp(indsGap) + th.Measure(gtx, indsLabel, kit.Roomy).X + dp(indsRight)
	x += indsW
	indItemsX := x
	x += h.itemsWidth(gtx, afterIndicators, narrow)
	undoSeparatorX := x
	x += dp(separatorWidth)
	undoX := x
	x += 2 * dp(undoButtonWidth)
	content := x + h.itemsWidth(gtx, rightGroup, narrow) + dp(settingsButtonWidth) + h.itemsWidth(gtx, afterSettings, narrow) + dp(statusWidth)
	if content > room && narrowed < full {
		// The same with the labels left out: every x after the first group moves left by what it gave up.
		narrow = true
		d0 := h.itemsWidth(gtx, afterSymbol, false) - h.itemsWidth(gtx, afterSymbol, true)
		d1 := d0 + h.itemsWidth(gtx, afterIndicators, false) - h.itemsWidth(gtx, afterIndicators, true)
		separatorX -= d0
		tfX -= d0
		moreX -= d0
		typeSeparatorX -= d0
		typeX -= d0
		indsSeparatorX -= d0
		indsX -= d0
		indItemsX -= d0
		undoSeparatorX -= d1
		undoX -= d1
		content -= full - narrowed
	}
	h.most = max(0, content-room)
	h.scroll = max(0, min(h.scroll, h.most))
	statusX := max(room, content) - dp(statusWidth)
	// What is registered right of Settings (the snapshot, Trade) is between it and the dot.
	afterX := statusX - h.itemsWidth(gtx, afterSettings, narrow)
	settingsX := afterX - dp(settingsButtonWidth)
	rightX := settingsX - h.itemsWidth(gtx, rightGroup, narrow)

	strip := image.Rect(menuW, 0, r.Dx(), height)
	defer clip.Rect(strip).Push(gtx.Ops).Pop()
	moved := op.Offset(image.Pt(menuW-h.scroll, 0)).Push(gtx.Ops)
	at := func(x, y int, draw func()) {
		t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		draw()
		t.Pop()
	}
	// A button that Tab has reached is moved into view, once, when it gets the focus: after that the
	// wheel and the arrows move the header as before. It is kept clear of the arrows, which cover the
	// header's edges while the pointer is over it; at either end there is no arrow, and the clamp to the
	// header's ends gives the button that room back.
	var focused *kit.Area
	reveal := func(a *kit.Area, x, w int) {
		if !a.Focused() {
			return
		}
		focused = a
		if h.focused == a {
			return
		}
		edge := dp(scrollWidth)
		if to := max(min(h.scroll, x-edge), x+w-room+edge); to != h.scroll && h.most > 0 {
			h.scroll = max(0, min(to, h.most))
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	// The symbol.
	pill := image.Pt(dp(symbolWidth), dp(symbolHeight))
	at(symbolX, (height-pill.Y)/2, func() {
		name := ticker(s.shown.Symbol)
		h.symbol.Label, h.symbol.Tip = name, kit.Tip{Name: "Symbol search"}
		fill := cols.pill
		if h.symbol.Hovered() && !h.symbol.Pressed() { // pressed, TradingView's has the fill it has at rest
			fill = cols.pillHover
		}
		kit.Fill(gtx, image.Rectangle{Max: pill}, pill.Y/2, fill)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, pill.X-2*dp(symbolPad)), pill.Y)}
		line := bold.Measure(gtx, "", kit.Roomy).Y
		t := op.Offset(image.Pt(dp(symbolPad), (pill.Y-line)/2)).Push(gtx.Ops)
		bold.Label(lgtx, name, kit.Roomy, th.Text)
		t.Pop()
		h.symbol.Layout(gtx, th, pill, symbolHeight/2)
	})
	reveal(&h.symbol, symbolX, pill.X)

	// The registered buttons, each group in its place, laid out in the order they are seen so that Tab
	// goes through them in that order.
	off := menuW - h.scroll
	seps := []int{separatorX, typeSeparatorX, indsSeparatorX, undoSeparatorX}
	seps = append(seps, h.layoutItems(gtx, afterSymbol, symItemsX, height, off, narrow, at)...)

	// The intervals, and the button that opens their menu.
	x = tfX
	for _, b := range buttons {
		w := b.width
		at(x, 0, func() {
			box := image.Rect(0, 0, w, height)
			barFill(gtx, th, box, &b.area, b.area.On, cols)
			barLabel(gtx, th, box, b.area.Label)
			b.area.Layout(gtx, th, box.Size(), barRadius)
		})
		reveal(&b.area, x, w)
		x += w
	}
	at(moreX, 0, func() {
		box := image.Rect(0, 0, moreW, height)
		barFill(gtx, th, box, &h.more, false, cols)
		if h.more.Label != "" {
			barLabel(gtx, th, box, h.more.Label)
		} else {
			chevron(gtx, box, h.more.Open, th.Text)
		}
		h.more.Layout(gtx, th, box.Size(), barRadius)
	})
	reveal(&h.more, moreX, moreW)

	// The chart type.
	at(typeX, 0, func() { s.layoutTypeButton(gtx, image.Pt(dp(typeButtonWidth), height), cols) })
	reveal(&h.kind, typeX, dp(typeButtonWidth))

	// The indicators.
	at(indsX, 0, func() { s.layoutIndsButton(gtx, image.Pt(indsW, height), cols) })
	reveal(&h.inds, indsX, indsW)

	seps = append(seps, h.layoutItems(gtx, afterIndicators, indItemsX, height, off, narrow, at)...)

	// Undo and Redo.
	for i, a := range [...]*kit.Area{&h.undo, &h.redo} {
		back := i == 0
		x := undoX + i*dp(undoButtonWidth)
		at(x, 0, func() { s.layoutUndoButton(gtx, a, back, image.Pt(dp(undoButtonWidth), height), cols) })
		reveal(a, x, dp(undoButtonWidth))
	}

	seps = append(seps, h.layoutItems(gtx, rightGroup, rightX, height, off, narrow, at)...)
	if len(h.shownItems(rightGroup)) > 0 {
		seps = append(seps, settingsX-dp(separatorWidth))
	}

	// The separators: after the symbol, after the intervals, after the chart type, before Undo, and those of
	// the registered buttons.
	line := image.Rect(0, 0, max(1, dp(1)), dp(separatorLine))
	for _, x := range seps {
		paint.FillShape(gtx.Ops, th.Border, clip.Rect(line.Add(image.Pt(x+(dp(separatorWidth)-line.Dx())/2, (height-line.Dy())/2))).Op())
	}

	// Settings, at the right as on TradingView, before the dot.
	at(settingsX, 0, func() {
		a := &h.settings
		if a.Label == "" {
			a.Label, a.Tip = settingsName, kit.Tip{Name: settingsName}
		}
		box := image.Rect(0, 0, dp(settingsButtonWidth), height)
		barFill(gtx, th, box, a, false, cols)
		px := dp(settingsIconSize)
		t := op.Offset(image.Pt((box.Dx()-px)/2, (height-px)/2)).Push(gtx.Ops)
		icons.Settings.Draw(gtx, settingsIconSize, th.Text)
		t.Pop()
		a.Layout(gtx, th, box.Size(), barRadius)
	})
	reveal(&h.settings, settingsX, dp(settingsButtonWidth))
	for _, x := range h.layoutItems(gtx, afterSettings, afterX, height, off, narrow, at) {
		paint.FillShape(gtx.Ops, th.Border, clip.Rect(line.Add(image.Pt(x+(dp(separatorWidth)-line.Dx())/2, (height-line.Dy())/2))).Op())
	}

	// The data sources' dot.
	at(statusX, 0, func() {
		if tip := h.status().tip; h.dot.Tip.Name != tip {
			h.dot.Tip = kit.Tip{Name: tip}
		}
		d := dp(statusDot)
		box := image.Pt(dp(statusWidth), height)
		kit.Fill(gtx, image.Rectangle{Max: image.Pt(d, d)}.Add(image.Pt((box.X-d)/2, (height-d)/2)), (d+1)/2, s.statusColour())
		h.dot.Layout(gtx, th, box)
		h.dotRect = image.Rectangle{Max: box}.Add(image.Pt(menuW-h.scroll+statusX, 0))
	})
	moved.Pop()
	h.focused = focused

	// The arrows, over the content's edges.
	h.left.Label, h.right.Label = "Scroll left", "Scroll right"
	arrow := image.Pt(dp(scrollWidth), height)
	if h.over && h.scroll > 0 {
		at(menuW, 0, func() { scrollArrow(gtx, th, &h.left, arrow, -1, cols.scrollFill) })
	}
	if h.over && h.scroll < h.most {
		at(r.Dx()-arrow.X, 0, func() { scrollArrow(gtx, th, &h.right, arrow, 1, cols.scrollFill) })
	}
	// What says that the pointer is over the header, and takes the wheel, is on top of the buttons and
	// the arrows and lets everything through to them.
	if gtx.Enabled() {
		pass := pointer.PassOp{}.Push(gtx.Ops)
		over := clip.Rect(strip).Push(gtx.Ops)
		event.Op(gtx.Ops, &h.over)
		over.Pop()
		pass.Pop()
	}
}

// indsLabel is the Indicators button's word, and its name in its tooltip. TradingView's tooltip is
// "Indicators, metrics, and strategies", of which TradeCraft has the first.
const indsLabel = "Indicators"

// layoutIndsButton draws the Indicators button in a box of size at the origin: the icon and the word.
func (s *Shell) layoutIndsButton(gtx layout.Context, size image.Point, cols headerColours) {
	a, th := &s.header.inds, s.th
	dp := gtx.Dp
	if a.Label == "" {
		a.Label, a.Tip = indsLabel, kit.Tip{Name: indsLabel, Keys: indicatorsKeys}
	}
	barFill(gtx, th, image.Rectangle{Max: size}, a, false, cols)
	t := op.Offset(image.Pt(dp(indsLeft), (size.Y-dp(indsIcon))/2)).Push(gtx.Ops)
	icons.IndicatorsBar.Draw(gtx, indsIcon, th.Text)
	t.Pop()
	x := dp(indsLeft) + dp(indsIcon) + dp(indsGap)
	barLabel(gtx, th, image.Rect(x, 0, size.X-dp(indsRight), size.Y), indsLabel)
	a.Layout(gtx, th, size, barRadius)
}

// barFill draws what is behind a header button in box: nothing; the fill under the pointer; the whole box
// while its menu is open; or, for the interval on screen (on), the symbol button's fill, which is a step
// stronger under the pointer as that one's is.
func barFill(gtx layout.Context, th *kit.Theme, box image.Rectangle, a *kit.Area, on bool, cols headerColours) {
	inner, radius := box.Inset(gtx.Dp(barInset)), gtx.Dp(barRadius)
	switch {
	case a.Open:
		paint.FillShape(gtx.Ops, th.Hover, clip.Rect(box).Op())
	case on && a.Hovered():
		kit.Fill(gtx, inner, radius, cols.pillHover)
	case on:
		kit.Fill(gtx, inner, radius, cols.pill)
	case a.Hovered():
		kit.Fill(gtx, inner, radius, th.Hover)
	}
}

// barLabel draws a header button's text in the middle of box.
func barLabel(gtx layout.Context, th *kit.Theme, box image.Rectangle, text string) {
	size := th.Measure(gtx, text, kit.Roomy)
	defer op.Offset(image.Pt(box.Min.X+(box.Dx()-size.X)/2, box.Min.Y+(box.Dy()-size.Y)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: size}
	th.Label(gtx, text, kit.Roomy, th.Text)
}

// chevron draws the mark of a button that opens a menu in the middle of box: a V, upside down while the
// menu is open.
func chevron(gtx layout.Context, box image.Rectangle, open bool, col color.NRGBA) {
	w, h := float32(gtx.Dp(chevronWidth)), float32(gtx.Dp(chevronHeight))
	left, top := float32(box.Min.X)+(float32(box.Dx())-w)/2, float32(box.Min.Y)+(float32(box.Dy())-h)/2
	tip, ends := top+h, top
	if open {
		tip, ends = top, top+h
	}
	stroke(gtx, col, 1.2, f32.Pt(left, ends), f32.Pt(left+w/2, tip), f32.Pt(left+w, ends))
}

// stroke draws a line through pts, at most 4 of them, width dp wide, with round ends and joins.
func stroke(gtx layout.Context, col color.NRGBA, width unit.Dp, pts ...f32.Point) {
	var k strokeLine
	k.n = copy(k.pts[:], pts)
	path := strokeLines.Path(k, func(o *op.Ops) clip.PathSpec {
		var p clip.Path
		p.Begin(o)
		p.MoveTo(k.pts[0])
		for _, pt := range k.pts[1:k.n] {
			p.LineTo(pt)
		}
		return p.End()
	})
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path, Width: max(1, float32(width)*gtx.Metric.PxPerDp)}.Op())
}

// strokeLine is the points of a line that stroke draws.
type strokeLine struct {
	n   int
	pts [4]f32.Point
}

// strokeLines are the kept paths of the lines that stroke draws: the menu buttons' chevrons and the tabs'
// arrows, which stay where they are.
var strokeLines = kept.New[strokeLine](256)

// scrollArrow draws an arrow button of size at the origin, pointing left (dir -1) or right (1).
func scrollArrow(gtx layout.Context, th *kit.Theme, a *kit.Area, size image.Point, dir float32, fill color.NRGBA) {
	paint.FillShape(gtx.Ops, fill, clip.Rect{Max: size}.Op())
	// TradingView's arrow is 10 × 20 of which the stroke is about 5 × 10, in white in both themes.
	w, h := float32(gtx.Dp(5)), float32(gtx.Dp(10))
	cx, cy := float32(size.X)/2, float32(size.Y)/2
	stroke(gtx, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 1.5,
		f32.Pt(cx-dir*w/2, cy-h/2), f32.Pt(cx+dir*w/2, cy), f32.Pt(cx-dir*w/2, cy+h/2))
	a.Layout(gtx, th, size, 0)
}

// layoutUndoButton draws Undo (back) or Redo in a box of size at the origin: disabled, its icon at half
// opacity, while there is nothing to undo or redo (the top bar's disabled button, "Colours").
func (s *Shell) layoutUndoButton(gtx layout.Context, a *kit.Area, back bool, size image.Point, cols headerColours) {
	th := s.th
	_, can := s.undos.CanRedo()
	icon := icons.Redo
	if back {
		_, can = s.canUndo()
		icon = icons.Undo
	}
	a.Disabled, a.Tip = !can, s.undoTip(back)
	box := image.Rectangle{Max: size}
	col := th.Text
	if a.Disabled {
		half := th.Text
		half.A = 128
		col = theme.ForLinearBlend(half, th.Bg)
	} else {
		barFill(gtx, th, box, a, false, cols)
	}
	px := gtx.Dp(undoIconSize)
	t := op.Offset(image.Pt((size.X-px)/2, (size.Y-px)/2)).Push(gtx.Ops)
	icon.Draw(gtx, undoIconSize, col)
	t.Pop()
	a.Layout(gtx, th, size, barRadius)
}
