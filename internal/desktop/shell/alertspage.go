package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
)

// The Alerts page of the side panel, the rail's second button (measurements 6.3, 32.2). Its head is
// measured: a segmented control with the tabs Alerts and Log, and under it a row of buttons, Create Alert
// at the left and the sort button and Options at the right. A row of the list and of the log needs an
// account to see and is a proposal (P, measurements 38): the symbol and the alert's state on one line, its
// name or its condition under it.
//
// The page is each tab's own. A click on a row shows its symbol on the active chart, a double click opens
// the alert to edit (32.15), and a right click opens the row's menu: Edit, Pause or Restart, Clone, Remove.

// The page's sizes, in dp. Those of the head are measured (32.2); the rows' are (P).
const (
	alertsHeadW   = 268 // the segmented control
	alertsHeadH   = 34
	alertsHeadX   = 16 // in from the panel's left
	alertsHeadY   = 12 // under the panel's top
	alertsHeadR   = 8
	alertsTabH    = 28 // a tab, (alertsHeadH-alertsTabH)/2 inside the control
	alertsTabR    = 5
	alertsToolY   = 48 // the buttons' row, under the panel's top
	alertsTool    = 38
	alertsToolIn  = 8
	alertsRow     = 56 // a row of the list and of the log (P)
	alertsRowPad  = 16
	alertsEmptyW  = 260 // the empty page's sentence
	alertsMenuW   = 260 // the sort and Options menus
	alertsRowMenu = 200 // a row's menu (P)
)

// What the page says in our words.
const (
	alertsEmpty = "Alerts tell you the moment a price, an indicator or a drawing does what you are waiting for."
	logEmpty    = "Alerts that fire are listed here, the newest first."
)

// alertSort is an order of the list (32.2's sort menu).
type alertSort struct {
	name string
	less func(a, b *alertView) int
}

var alertSorts = []alertSort{
	{"symbol (A to Z)", func(a, b *alertView) int { return cmp.Compare(alertSymbol(a), alertSymbol(b)) }},
	{"symbol (Z to A)", func(a, b *alertView) int { return cmp.Compare(alertSymbol(b), alertSymbol(a)) }},
	{"name (A to Z)", func(a, b *alertView) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }},
	{"name (Z to A)", func(a, b *alertView) int { return cmp.Compare(strings.ToLower(b.Name), strings.ToLower(a.Name)) }},
	{"message (A to Z)", func(a, b *alertView) int { return cmp.Compare(strings.ToLower(a.Message), strings.ToLower(b.Message)) }},
	{"message (Z to A)", func(a, b *alertView) int { return cmp.Compare(strings.ToLower(b.Message), strings.ToLower(a.Message)) }},
	{"date created (oldest first)", func(a, b *alertView) int { return a.Created.Compare(b.Created) }},
	{"date created (newest first)", func(a, b *alertView) int { return b.Created.Compare(a.Created) }},
	{"time triggering (oldest first)", func(a, b *alertView) int { return a.LastFired.Compare(b.LastFired) }},
	{"time triggering (newest first)", func(a, b *alertView) int { return b.LastFired.Compare(a.LastFired) }},
}

// alertSortStart is the order the list starts in: by date created, newest first (32.2).
const alertSortStart = 7

// alertsPage is the page's state.
type alertsPage struct {
	tab      int // 0 Alerts, 1 Log
	inited   bool
	shown    bool            // the page was on screen in the last frame
	headRect image.Rectangle // the segmented control, in px of the window
	tabs     [2]kit.Area
	create   kit.Area
	sortBtn  kit.Area
	options  kit.Area
	empty    kit.Button

	list, logList kit.List
	sort          int
	show          int      // 0 all, 1 active only, 2 inactive only
	rows          []string // the ids of the alerts listed, in the list's order
	rowsOf        string   // what rows was made of
	press         byte     // the tag of the handler that sees a right click on a row
	// drawn and drawnOff are the rows and the list's offset as the last frame drew them, which a press
	// read in this frame was on.
	drawn    []string
	drawnOff int

	sortMenu, optMenu, rowMenu kit.Menu
	menuOf                     string // the alert the row menu is for
	optActs                    []func()
}

func init() {
	addRailPage(railPage{
		ID: "alerts", Name: "Alerts", Order: 20,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailAlerts.Draw(gtx, railIcon, c) },
		Shown:  (*Shell).hasAlerts,
		Head:   (*Shell).layoutAlertsHead,
		Layout: (*Shell).layoutAlertsBody,
		Hidden: func(s *Shell, hidden bool) {
			if !hidden {
				s.loadAlerts() // shown again: what changed elsewhere meanwhile
			}
		},
	})
}

// alertSymbol is what an alert is on: its symbol's ticker, or its watchlist's name.
func alertSymbol(a *alertView) string {
	if a.Watchlist != "" {
		return a.Watchlist
	}
	return ticker(a.Symbol)
}

// sideWords is a condition's side in words.
func sideWords(a *alertView, raw json.RawMessage) string {
	if n, ok := sideNumber(raw); ok {
		return plainNum(n)
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		if str == "close" {
			if a.Watchlist != "" {
				return "Price"
			}
			return alertSymbol(a)
		}
		key, out, _ := strings.Cut(str, ".")
		if id := parseObj(parseObj(a.Indicators).vals[key]).str("id"); id != "" {
			name := strings.ToUpper(id)
			if out != "" && out != "value" {
				name += " " + out
			}
			return name
		}
		return str
	}
	return sideName(raw)
}

// opWords is an operator's name, TradingView's.
func opWords(id string) string {
	for _, o := range append(slices.Clone(alertOps), keptOps...) {
		if o.ID == id {
			return o.Name
		}
	}
	return id
}

// alertSummary is the second line of an alert's row: its name, else its message, else its conditions in
// words.
func alertSummary(a *alertView) string {
	if a.Name != "" {
		return a.Name
	}
	if a.Message != "" {
		return a.Message
	}
	var parts []string
	for _, c := range a.Conds {
		if c.Figure != "" {
			text := "EPS"
			if c.Figure == "revenue" {
				text = "Revenue"
			}
			for _, w := range earningsWhens {
				if w.ID == c.When {
					text += " " + w.Name
				}
			}
			switch c.When {
			case "beats", "misses":
				text += " " + plainNum(c.Value) + " %"
			case "greater", "less":
				text += " " + plainNum(c.Value)
			}
			parts = append(parts, text)
			continue
		}
		text := sideWords(a, c.Left) + " " + opWords(c.Op) + " " + sideWords(a, c.Right)
		switch {
		case channelOp(c.Op):
			text += " and " + sideWords(a, c.Right2)
		case movingOp(c.Op):
			text += fmt.Sprintf(" in %d bars", c.Bars)
		}
		parts = append(parts, text)
	}
	join := " and "
	if a.Match == "any" {
		join = " or "
	}
	return strings.Join(parts, join)
}

// statusWords is an alert's state as its row says it, and whether it is active.
func statusWords(a *alertView) string {
	switch a.Status {
	case "active":
		return "Active"
	case "triggered":
		return "Triggered"
	case "expired":
		return "Expired"
	case "stale":
		return "Turned off"
	}
	return "Stopped"
}

// initAlertsPage sets the page up the first time it is laid out.
func (s *Shell) initAlertsPage() *alertsPage {
	p := &s.alertsOf().page
	if p.inited {
		return p
	}
	p.inited = true
	p.sort = alertSortStart
	p.list = kit.List{RowHeight: alertsRow, Selected: -1}
	p.logList = kit.List{RowHeight: alertsRow, Selected: -1}
	p.empty = kit.Button{Kind: kit.Primary, Label: "Create alert"}
	p.tabs[0].Label, p.tabs[1].Label = "Alerts", "Log"
	p.create.Label, p.create.Tip = "Create Alert", kit.Tip{Name: "Create Alert", Keys: s.keysOf(alertKeys)}
	p.options.Label, p.options.Tip = "Options", kit.Tip{Name: "Options"}
	p.sortMenu.MinWidth, p.optMenu.MinWidth = alertsMenuW, alertsMenuW
	p.rowMenu = kit.Menu{Context: true, MinWidth: alertsRowMenu}
	return p
}

// listed is the alerts the page lists: those its Options show, in its order.
func (s *Shell) listedAlerts() []string {
	st := s.alertsOf()
	p := &st.page
	key := fmt.Sprint(st.rev, p.sort, p.show)
	if p.rowsOf == key && p.rows != nil {
		return p.rows
	}
	shown := make([]*alertView, 0, len(st.list))
	for i := range st.list {
		a := &st.list[i]
		if p.show == 1 && !a.Active || p.show == 2 && a.Active {
			continue
		}
		shown = append(shown, a)
	}
	slices.SortStableFunc(shown, alertSorts[p.sort].less)
	p.rows = make([]string, len(shown))
	for i, a := range shown {
		p.rows[i] = a.ID
	}
	p.rowsOf = key
	return p.rows
}

// alertsPageEvents does what was clicked on the page since the last frame.
func (s *Shell) alertsPageEvents(gtx layout.Context) {
	st := s.alertsOf()
	p := &st.page
	for i := range p.tabs {
		for p.tabs[i].Clicked(gtx) {
			p.tab = i
		}
	}
	for p.create.Clicked(gtx) {
		s.addAlertOnChart()
	}
	for p.empty.Clicked(gtx) {
		s.addAlertOnChart()
	}
	for p.sortBtn.Clicked(gtx) {
		if p.sortMenu.IsOpen(&s.host) {
			p.sortMenu.Close(&s.host)
			continue
		}
		p.sortMenu.Items = p.sortMenu.Items[:0]
		for i, o := range alertSorts {
			p.sortMenu.Items = append(p.sortMenu.Items, kit.MenuItem{Label: strings.ToUpper(o.name[:1]) + o.name[1:], Picked: i == p.sort})
		}
		p.sortMenu.Open(&s.host, &p.sortBtn.Button)
	}
	if i, ok := p.sortMenu.Picked(gtx); ok && i < len(alertSorts) {
		p.sort = i
	}
	for p.options.Clicked(gtx) {
		if p.optMenu.IsOpen(&s.host) {
			p.optMenu.Close(&s.host)
			continue
		}
		s.buildAlertOptions()
		p.optMenu.Open(&s.host, &p.options.Button)
	}
	if i, ok := p.optMenu.Picked(gtx); ok && i < len(p.optActs) && p.optActs[i] != nil {
		p.optActs[i]()
	}
	if i, ok := p.rowMenu.Picked(gtx); ok && i < len(p.rowMenu.Items) {
		s.alertRowAction(p.menuOf, p.rowMenu.Items[i].Label)
	}
	if p.tab == 0 {
		rows := s.listedAlerts()
		if i, ok := p.list.DoubleClicked(gtx); ok && i < len(rows) {
			s.editAlert(rows[i])
		} else if i, ok := p.list.Clicked(gtx); ok && i < len(rows) {
			if a, ok := st.alertByID(rows[i]); ok && a.Symbol != "" && a.Watchlist == "" {
				s.ShowSymbol(a.Symbol)
			}
		}
	} else if i, ok := p.logList.Clicked(gtx); ok && i < len(st.log) {
		if sym := st.log[i].Symbol; strings.Contains(sym, ":") {
			s.ShowSymbol(sym)
		}
	}
}

// buildAlertOptions makes the Options menu of the tab that shows (32.2): for the alerts, the three actions
// on all of them, which of them show, with their counts, and Alerts settings…; for the log, its download.
// TradingView's filters by symbol, interval and type and its choice of what a row shows aren't built.
func (s *Shell) buildAlertOptions() {
	st := s.alertsOf()
	p := &st.page
	p.optMenu.Items, p.optActs = p.optMenu.Items[:0], p.optActs[:0]
	add := func(it kit.MenuItem, act func()) {
		p.optMenu.Items, p.optActs = append(p.optMenu.Items, it), append(p.optActs, act)
	}
	if p.tab == 1 {
		add(kit.MenuItem{Label: "Download log as CSV", Disabled: !s.hasFiles() || len(st.log) == 0}, s.downloadAlertLog)
		return
	}
	active := 0
	for i := range st.list {
		if st.list[i].Active {
			active++
		}
	}
	inactive := len(st.list) - active
	each := func(want bool, do func(id string)) func() {
		return func() {
			for _, a := range slices.Clone(st.list) {
				if a.Active == want {
					do(a.ID)
				}
			}
		}
	}
	add(kit.MenuItem{Label: "Restart all inactive", Disabled: inactive == 0}, each(false, func(id string) { s.alertRowAction(id, "Restart") }))
	add(kit.MenuItem{Label: "Pause all", Disabled: active == 0}, each(true, func(id string) { s.alertRowAction(id, "Pause") }))
	add(kit.MenuItem{Label: "Delete all inactive", Disabled: inactive == 0}, each(false, s.removeAlert))
	add(kit.MenuItem{}, nil)
	add(kit.MenuItem{Header: "SHOW ALERTS"}, nil)
	for i, name := range []string{fmt.Sprintf("All (%d)", len(st.list)), fmt.Sprintf("Active only (%d)", active), fmt.Sprintf("Inactive only (%d)", inactive)} {
		add(kit.MenuItem{Label: name, Radio: true, Checked: p.show == i}, func() { p.show = i })
	}
	add(kit.MenuItem{}, nil)
	add(kit.MenuItem{Label: "Alerts settings…"}, func() { s.openSettingsOn("alerts") })
}

// downloadAlertLog saves the log as a CSV file, and a toast names where it went.
func (s *Shell) downloadAlertLog() {
	st := s.alertsOf()
	var b strings.Builder
	b.WriteString("time,symbol,interval,text,price,webhook\n")
	q := func(v string) string { return `"` + strings.ReplaceAll(v, `"`, `""`) + `"` }
	for _, e := range st.log {
		price := ""
		if e.Price != 0 {
			price = plainNum(e.Price)
		}
		b.WriteString(strings.Join([]string{e.At.UTC().Format(time.RFC3339), q(e.Symbol), q(e.TF), q(e.Text), price, q(e.Webhook)}, ",") + "\n")
	}
	files, data := s.cfg.Files, []byte(b.String())
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		where, err := files.Save(ctx, "alert-log.csv", data)
		return func(s *Shell) {
			if err != nil {
				s.host.Toast("Couldn't save the alert log: "+err.Error(), kit.Failure)
				return
			}
			s.host.Toast("Saved the alert log as "+where, kit.Info)
		}
	})
}

// openAlertRowMenu opens the menu of the alert with the id at at, in px of the window: Edit, Pause or
// Restart, Clone, Remove (P: TradingView's order wasn't seen).
func (s *Shell) openAlertRowMenu(id string, at image.Point) {
	st := s.alertsOf()
	p := s.initAlertsPage()
	a, ok := st.alertByID(id)
	if !ok {
		return
	}
	toggle := "Restart"
	if a.Active {
		toggle = "Pause"
	}
	p.menuOf = id
	p.rowMenu.Items = []kit.MenuItem{{Label: "Edit"}, {Label: toggle}, {Label: "Clone"}, {Label: "Remove"}}
	p.rowMenu.OpenAt(&s.host, image.Rectangle{Min: at, Max: at})
}

// clonedKeys are the keys of an alert that the server writes itself: a clone has none of them.
var serverAlertKeys = []string{"id", "active", "createdAt", "editedAt", "lastBar", "lastBars", "fired", "lastFiredAt",
	"checkedTo", "checkedToBySymbol", "stopReason", "error", "pairedEdit"}

// alertRowAction does what a row of an alert's menu is for: Edit opens the dialog, Pause and Restart are
// one PATCH of active, Clone is one Add of the same alert, Remove removes it.
func (s *Shell) alertRowAction(id, action string) {
	a, ok := s.alertsOf().alertByID(id)
	if !ok {
		return
	}
	switch action {
	case "Edit":
		s.editAlert(id)
	case "Pause":
		s.patchAlert(id, json.RawMessage(`{"active":false}`), nil)
	case "Restart":
		// As today's browser version: the bars it fired in are forgotten, so that it can fire in them again.
		s.patchAlert(id, json.RawMessage(`{"active":true,"lastBar":null,"lastBars":{}}`), nil)
	case "Clone":
		o := parseObj(a.Raw)
		for _, k := range serverAlertKeys {
			o.drop(k)
		}
		s.createAlert(o.bytes(), nil)
	case "Remove":
		s.removeAlert(id)
	}
}

// layoutAlertsHead is the page's head: the segmented control and the row of buttons under it.
func (s *Shell) layoutAlertsHead(gtx layout.Context) layout.Dimensions {
	p, th, dp := s.initAlertsPage(), s.th, gtx.Dp
	s.alertsPageEvents(gtx)
	width := gtx.Constraints.Max.X
	// The control: a track with the two tabs inside it, the selected one on a surface of its own.
	track := image.Rect(dp(alertsHeadX), dp(alertsHeadY), dp(alertsHeadX)+dp(alertsHeadW), dp(alertsHeadY)+dp(alertsHeadH))
	track.Max.X = min(track.Max.X, width-dp(alertsHeadX))
	p.headRect = track.Add(s.regions.side.Min)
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
			// The selected tab's surface (31.8): #464646 with white text in the dark theme; in the light one
			// the panel's white with black text (P).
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
	// The buttons: Create Alert at the left; the sort button, on Alerts, and Options at the right.
	y, size := dp(alertsToolY), dp(alertsTool)
	button := func(x int, a *kit.Area, ic *icons.Icon) {
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		box := image.Rectangle{Max: image.Pt(size, size)}
		barFill(gtx, th, box, a, false, headerColoursOf(th.Name))
		t := op.Offset(image.Pt((size-dp(indsIcon))/2, (size-dp(indsIcon))/2)).Push(gtx.Ops)
		ic.Draw(gtx, indsIcon, th.Text)
		t.Pop()
		a.Layout(gtx, th, box.Max, barRadius)
		at.Pop()
	}
	button(dp(alertsToolIn), &p.create, icons.Plus)
	p.options.Open = p.optMenu.IsOpen(&s.host)
	button(width-dp(alertsToolIn)-size, &p.options, icons.More)
	if p.tab == 0 {
		tip := "Sorted by " + alertSorts[p.sort].name
		p.sortBtn.Label, p.sortBtn.Tip, p.sortBtn.Open = tip, kit.Tip{Name: tip}, p.sortMenu.IsOpen(&s.host)
		button(width-dp(alertsToolIn)-2*size, &p.sortBtn, icons.ArrowUp)
	}
	return layout.Dimensions{Size: image.Pt(width, y+size)}
}

// layoutAlertsBody is the page under its head: the alerts or the log, or what an empty one says.
func (s *Shell) layoutAlertsBody(gtx layout.Context) layout.Dimensions {
	st := s.alertsOf()
	p, th, dp := s.initAlertsPage(), s.th, gtx.Dp
	size := gtx.Constraints.Max
	if p.tab == 1 {
		if len(st.log) == 0 {
			s.layoutAlertsEmpty(gtx, logEmpty, false)
			return layout.Dimensions{Size: size}
		}
		zone := s.alertZone()
		p.logList.Layout(gtx, th, len(st.log), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
			e := &st.log[i]
			sym := e.Symbol
			if strings.Contains(sym, ":") {
				sym = ticker(sym)
			}
			return s.layoutAlertRow(gtx, sym, e.At.In(zone).Format("2 Jan 2006 15:04"), th.Muted, strings.TrimPrefix(e.Text, "Alert: "))
		})
		return layout.Dimensions{Size: size}
	}
	rows := s.listedAlerts()
	if len(rows) == 0 {
		text := alertsEmpty
		if len(st.list) > 0 {
			text = "None of your alerts is shown: Options has which of them are."
		}
		s.layoutAlertsEmpty(gtx, text, len(st.list) == 0)
		return layout.Dimensions{Size: size}
	}
	p.list.Layout(gtx, th, len(rows), func(gtx layout.Context, i int, _ kit.RowState) layout.Dimensions {
		a, _ := st.alertByID(rows[i])
		col := th.Muted
		if a.Active {
			col = th.Up
		}
		return s.layoutAlertRow(gtx, alertSymbol(&a), statusWords(&a), col, alertSummary(&a))
	})
	// A right click on a row opens its menu. The handler is over the list and lets the list have the
	// pointer too.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.press)
	pass.Pop()
	area.Pop()
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &p.press, Kinds: pointer.Press})
		if !ok {
			break
		}
		e, isPointer := ev.(pointer.Event)
		if !isPointer || !e.Buttons.Contain(pointer.ButtonSecondary) {
			continue
		}
		if i := (int(e.Position.Y) + p.drawnOff) / max(dp(alertsRow), 1); i >= 0 && i < len(p.drawn) {
			origin := s.regions.side.Max.Sub(size) // the body is the panel's foot
			s.openAlertRowMenu(p.drawn[i], origin.Add(image.Pt(int(e.Position.X), int(e.Position.Y))))
		}
	}
	p.drawn, p.drawnOff = rows, p.list.Offset()
	return layout.Dimensions{Size: size}
}

// layoutAlertRow draws a row: name with note at its right on the first line, text under them.
func (s *Shell) layoutAlertRow(gtx layout.Context, name, note string, noteCol color.NRGBA, text string) layout.Dimensions {
	th, dp := s.th, gtx.Dp
	width, pad := gtx.Constraints.Max.X, dp(alertsRowPad)
	noteW := th.Measure(gtx, note, kit.Small).X
	line := func(y int, x, w int, draw func(gtx layout.Context)) {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(w, 0), dp(alertsRow))}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		draw(lgtx)
		at.Pop()
	}
	line(dp(9), pad, width-2*pad-noteW-dp(8), func(gtx layout.Context) { th.Label(gtx, name, kit.Heavy, th.Text) })
	line(dp(11), width-pad-noteW, noteW, func(gtx layout.Context) { th.Label(gtx, note, kit.Small, noteCol) })
	line(dp(31), pad, width-2*pad, func(gtx layout.Context) { th.Label(gtx, text, kit.Body, th.Muted) })
	return layout.Dimensions{Size: image.Pt(width, dp(alertsRow))}
}

// layoutAlertsEmpty draws what an empty page says (32.2): a sentence of 16 sp in lines of 24, centred in
// 260 dp, and under it, with create, the Create alert button.
func (s *Shell) layoutAlertsEmpty(gtx layout.Context, text string, create bool) {
	p, th, dp := &s.alertsOf().page, s.th, gtx.Dp
	size := gtx.Constraints.Max
	w := min(dp(alertsEmptyW), size.X-2*dp(alertsRowPad))
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(w, size.Y)}
	m := op.Record(gtx.Ops)
	d := th.Centred(lgtx, text, 16, font.Normal, gtx.Sp(24), th.Text)
	sentence := m.Stop()
	y := max(dp(24), size.Y/3-d.Size.Y/2)
	at := op.Offset(image.Pt((size.X-d.Size.X)/2, y)).Push(gtx.Ops)
	sentence.Add(gtx.Ops)
	at.Pop()
	if !create {
		return
	}
	bgtx := gtx
	bgtx.Constraints = layout.Constraints{Max: image.Pt(size.X, dp(unit.Dp(alertControl)))}
	m = op.Record(gtx.Ops)
	b := p.empty.Layout(bgtx, th)
	btn := m.Stop()
	at = op.Offset(image.Pt((size.X-b.Size.X)/2, y+d.Size.Y+dp(16))).Push(gtx.Ops)
	btn.Add(gtx.Ops)
	at.Pop()
}
