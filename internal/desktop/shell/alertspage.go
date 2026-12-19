package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// The Alerts page of the side panel, the rail's second button (measurements 6.3, 32.2, 50.2 and 50.8). Its
// head is a segmented control with the tabs Alerts and Log, the Log with a red count of the fires not yet
// read, and under it a row of buttons: Create Alert, Search, the sort button and Options over the alerts;
// Clear log, Mark all as read and Options over the log.
//
// An alert's row says what the alert says first, and under it the symbol's mark, its ticker, the alert's
// state and when it last fired. Under the pointer it shows three buttons: Pause or Restart, Edit and Delete.
// The log's entries are under a heading for each day, and those not yet read have a blue fill.
//
// The page is each tab's own. A click on a row selects it and shows its symbol on the active chart, a double
// click opens the alert to edit (32.15), and a right click opens the row's menu.

// The page's sizes, in dp, as measured (32.2, 50.2, 50.8).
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
	alertsRow     = 55 // an alert's row, with the line under it
	alertsRowPad  = 16
	alertsEmptyW  = 260 // the empty page's sentence
	alertsMenuW   = 260 // the sort and Options menus
	alertsRowMenu = 172 // a row's menu

	alLogRow    = 56 // a log entry, with its line
	alLogHead   = 40 // a day's heading in the log
	alSearchH   = 40 // the search row, with its line
	alRowMark   = 18 // the symbol's mark, and a row's icons
	alRowSaidY  = 9  // an alert row's first line, 18 high
	alRowLine2Y = 29 // its second line
	alLogSaidY  = 10 // a log entry's first line
	alLogLine2Y = 30 // its second line; its mark is 1 above
	alRowBtnsW  = 90 // the three buttons' box, 6 from the row's right end, 6 under its top, 22 high
	alRowBtnStp = 26 // from one button's icon to the next
	alBadge     = 14 // the Log tab's count
	alRailBadge = 16 // the rail button's count
	alListPad   = 10 // the kit's list puts a row's content this far in: the rows undo it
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
	rowActs                    []func() // what the row menu's rows do

	// Search: its button, whether its row shows, the field and the × that empties it.
	search    kit.Area
	searching bool
	focusQ    bool
	query     kit.TextField
	clearQ    kit.Area
	// The log's buttons, and the alert that is selected.
	clearLog, markRead kit.Area
	selected           string
	// rowBtns is the three buttons of each alert's row, which show under the pointer.
	rowBtns map[string]*alRowBtns
	// readAt is when the log was last marked as read: a fire after it counts as unread. It is the settings'
	// (alerts.logReadAt), which get this shell's start time when they have none.
	readAt   time.Time
	readSync uint64
	logSecs  []kit.Section
	logAt    [][]int // by section, the log's indices
	logOf    string
}

// alRowBtns is the buttons of an alert's row.
type alRowBtns struct{ toggle, edit, del kit.Area }

func init() {
	addRailPage(railPage{
		ID: "alerts", Name: "Alerts", Order: 20,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailAlerts.Draw(gtx, railIcon, c) },
		Shown:  (*Shell).hasAlerts,
		Badge:  (*Shell).alRailBadge,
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
		return alNum(n)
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

// statusWords is an alert's state as its row says it (50.2): "Active", "Stopped — Triggered" for a Once
// only alert that fired, "Stopped manually". TradingView's words for one that expired weren't seen (P), and
// "Turned off" is ours for one the engine stopped after a year.
func statusWords(a *alertView) string {
	switch a.Status {
	case "active":
		return "Active"
	case "triggered":
		return "Stopped — Triggered"
	case "expired":
		return "Stopped — Expired"
	case "stale":
		return "Stopped — Turned off"
	}
	return "Stopped manually"
}

// alStatusColour is the state's colour: the up colour while active, orange for what the engine stopped, the
// muted one for what the user stopped.
func alStatusColour(th *kit.Theme, a *alertView) color.NRGBA {
	switch a.Status {
	case "active":
		return th.Up
	case "stopped":
		return th.Muted
	}
	return th.Warning
}

// alFiredAt is a fire's time as an alert's row writes it, in the chart's zone: "Fri 18 Dec '26   02:33:24".
const alFiredAt = "Mon 2 Jan '06   15:04:05"

// initAlertsPage sets the page up the first time it is laid out.
func (s *Shell) initAlertsPage() *alertsPage {
	p := &s.alertsOf().page
	if p.inited {
		return p
	}
	p.inited = true
	p.sort = alertSortStart
	p.list = kit.List{RowHeight: alertsRow, Selected: -1, SelectedFill: s.th.RowSelected}
	p.logList = kit.List{RowHeight: alLogRow, HeadHeight: alLogHead, Selected: -1}
	p.query = kit.TextField{Bare: true}
	p.search.Label, p.search.Tip = "Search", kit.Tip{Name: "Search"}
	p.clearQ.Label = "Clear"
	p.clearLog.Label, p.clearLog.Tip = "Clear log", kit.Tip{Name: "Clear log"}
	p.markRead.Label, p.markRead.Tip = "Mark all as read", kit.Tip{Name: "Mark all as read"}
	p.rowBtns = map[string]*alRowBtns{}
	p.readAt = s.cfg.Now()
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
	query := ""
	if p.searching {
		query = strings.ToLower(strings.TrimSpace(p.query.Text()))
	}
	key := fmt.Sprint(st.rev, p.sort, p.show, "\x00", query)
	if p.rowsOf == key && p.rows != nil {
		return p.rows
	}
	shown := make([]*alertView, 0, len(st.list))
	for i := range st.list {
		a := &st.list[i]
		if p.show == 1 && !a.Active || p.show == 2 && a.Active {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(alertSaid(a)+"\n"+a.Name+"\n"+a.Symbol+"\n"+a.Watchlist), query) {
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
	if i, ok := p.rowMenu.Picked(gtx); ok && i < len(p.rowActs) && p.rowActs[i] != nil {
		p.rowActs[i]()
	}
	for p.search.Clicked(gtx) {
		if p.searching = !p.searching; p.searching {
			p.focusQ = true
		} else {
			p.query.SetText("")
		}
	}
	for p.clearQ.Clicked(gtx) {
		p.query.SetText("")
		p.focusQ = true
	}
	if p.searching && p.query.Escaped(gtx) {
		p.searching = false
		p.query.SetText("")
	}
	for p.clearLog.Clicked(gtx) {
		s.alAskClearLog()
	}
	for p.markRead.Clicked(gtx) {
		s.alMarkLogRead()
	}
	for id, b := range p.rowBtns {
		a, ok := st.alertByID(id)
		if !ok {
			delete(p.rowBtns, id)
			continue
		}
		for b.toggle.Clicked(gtx) {
			if a.Active {
				s.alertRowAction(id, "Pause")
			} else {
				s.alertRowAction(id, "Restart")
			}
		}
		for b.edit.Clicked(gtx) {
			s.editAlert(id)
		}
		for b.del.Clicked(gtx) {
			s.alAskDelete(id)
		}
	}
	if p.tab == 0 {
		rows := s.listedAlerts()
		if i, ok := p.list.DoubleClicked(gtx); ok && i < len(rows) {
			s.editAlert(rows[i])
		} else if i, ok := p.list.Clicked(gtx); ok && i < len(rows) {
			p.selected = rows[i]
			if a, ok := st.alertByID(rows[i]); ok && a.Symbol != "" && a.Watchlist == "" {
				s.ShowSymbol(a.Symbol)
			}
		}
	} else if flat, ok := p.logList.Clicked(gtx); ok {
		if sec, i := p.logList.SectionOf(flat); sec >= 0 && sec < len(p.logAt) && i >= 0 && i < len(p.logAt[sec]) {
			if at := p.logAt[sec][i]; at < len(st.log) {
				if sym := st.log[at].Symbol; strings.Contains(sym, ":") {
					s.ShowSymbol(sym)
				}
			}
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
		add(kit.MenuItem{Label: "Mark all as read", Disabled: s.alUnread() == 0}, s.alMarkLogRead)
		add(kit.MenuItem{Label: "Clear log", Disabled: !s.alCanClearLog() || len(st.log) == 0}, s.alAskClearLog)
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
	add(kit.MenuItem{Label: "Delete all inactive", Disabled: inactive == 0}, s.alAskDeleteInactive)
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

// openAlertRowMenu opens the menu of the alert with the id at at, in px of the window (50.2): Pause or
// Restart, Edit…, Clone, Delete, and under a line the three actions on all alerts.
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
	p.menuOf = id
	p.selected = id
	p.rowMenu.Items, p.rowActs = p.rowMenu.Items[:0], p.rowActs[:0]
	add := func(it kit.MenuItem, act func()) {
		p.rowMenu.Items, p.rowActs = append(p.rowMenu.Items, it), append(p.rowActs, act)
	}
	add(kit.MenuItem{Label: toggle}, func() { s.alertRowAction(id, toggle) })
	add(kit.MenuItem{Label: "Edit…"}, func() { s.editAlert(id) })
	add(kit.MenuItem{Label: "Clone"}, func() { s.alertRowAction(id, "Clone") })
	add(kit.MenuItem{Label: "Delete"}, func() { s.alAskDelete(id) })
	add(kit.MenuItem{}, nil)
	add(kit.MenuItem{Label: "Restart all inactive", Disabled: inactive == 0}, each(false, func(id string) { s.alertRowAction(id, "Restart") }))
	add(kit.MenuItem{Label: "Pause all", Disabled: active == 0}, each(true, func(id string) { s.alertRowAction(id, "Pause") }))
	add(kit.MenuItem{Label: "Delete all inactive", Disabled: inactive == 0}, s.alAskDeleteInactive)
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
		if n := s.alUnread(); i == 1 && n > 0 {
			// The count of unread fires, 4 after the word (50.8).
			alBadgeAt(gtx, th, image.Pt((r.Dx()+d.Size.X)/2+dp(4), (r.Dy()-dp(alBadge))/2), alBadge, 10, n)
		}
		p.tabs[i].Layout(gtx, th, r.Size(), alertsTabR)
		at.Pop()
	}
	// The buttons. Over the alerts: Create Alert at the left; Search, the sort button and Options at the
	// right. Over the log: Clear log and Mark all as read at the left, Options at the right.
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
	p.options.Open = p.optMenu.IsOpen(&s.host)
	button(width-dp(alertsToolIn)-size, &p.options, icons.More)
	if p.tab == 0 {
		button(dp(alertsToolIn), &p.create, icons.Plus)
		tip := "Sorted by " + alertSorts[p.sort].name
		p.sortBtn.Label, p.sortBtn.Tip, p.sortBtn.Open = tip, kit.Tip{Name: tip}, p.sortMenu.IsOpen(&s.host)
		button(width-dp(alertsToolIn)-2*size, &p.sortBtn, icons.ArrowUp)
		p.search.Open = p.searching
		button(width-dp(alertsToolIn)-3*size, &p.search, icons.Search)
	} else {
		p.clearLog.Disabled = !s.alCanClearLog() || len(s.alertsOf().log) == 0
		p.markRead.Disabled = s.alUnread() == 0
		button(dp(alertsToolIn), &p.clearLog, icons.Eraser)
		button(dp(alertsToolIn)+size, &p.markRead, icons.Check)
	}
	// The line under the buttons' row, and the search row under that.
	line := max(1, dp(1))
	h := y + size
	kit.Fill(gtx, image.Rect(0, h, width, h+line), 0, th.Hover)
	h += line
	if p.tab == 0 && p.searching {
		s.alLayoutSearch(gtx, h, width)
		h += dp(alSearchH)
	}
	return layout.Dimensions{Size: image.Pt(width, h)}
}

// alLayoutSearch draws the search row at y (50.8): a field 34 high, 2 in from the panel's sides, with a
// loupe, the text and an × that empties it; the focus has a ring of 2 in the accent colour around it. Under
// it is the row's line.
func (s *Shell) alLayoutSearch(gtx layout.Context, y, width int) {
	p, th, dp := &s.alertsOf().page, s.th, gtx.Dp
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	rowH := dp(alSearchH)
	line := max(1, dp(1))
	kit.Fill(gtx, image.Rect(0, rowH-line, width, rowH), 0, th.Hover)
	if p.focusQ {
		p.focusQ = false
		p.query.Focus(gtx)
	}
	if p.query.Focused(gtx) {
		ring := image.Rect(dp(1), dp(1), width-dp(1), dp(1)+dp(36))
		kit.Fill(gtx, ring, dp(8), th.Accent)
		kit.Fill(gtx, ring.Inset(dp(2)), dp(6), th.Bg)
	}
	at := op.Offset(image.Pt(dp(18), dp(11))).Push(gtx.Ops)
	icons.Search.Draw(gtx, alRowMark, th.Text)
	at.Pop()
	has := p.query.Text() != ""
	right := width - dp(8)
	if has {
		right = width - dp(36) - dp(4)
	}
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(max(right-dp(44), 0), dp(34))}
	at = op.Offset(image.Pt(dp(44), dp(3))).Push(gtx.Ops)
	p.query.Layout(fgtx, th, &s.focus)
	at.Pop()
	if has {
		at = op.Offset(image.Pt(width-dp(36), dp(11))).Push(gtx.Ops)
		icons.Close.Draw(gtx, alRowMark, th.Muted)
		at.Pop()
		at = op.Offset(image.Pt(width-dp(40), dp(7))).Push(gtx.Ops)
		p.clearQ.Layout(gtx, th, image.Pt(dp(26), dp(26)), 4)
		at.Pop()
	}
}

// alBadgeAt draws a count in a red disc of size dp at at, its figures in white at sp: the fires not yet
// read, on the Log tab and on the rail's button (50.8).
func alBadgeAt(gtx layout.Context, th *kit.Theme, at image.Point, size unit.Dp, sp unit.Sp, n int) {
	text := strconv.Itoa(n)
	if n > 99 {
		text = "99+"
	}
	d := gtx.Dp(size)
	weight := font.Medium
	if sp >= 12 {
		weight = font.Normal
	}
	tw := th.LineWidth(gtx, text, sp, weight)
	w := max(d, tw+2*gtx.Dp(4))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	kit.Fill(gtx, image.Rect(0, 0, w, d), d/2, th.Down)
	t := op.Offset(image.Pt((w-tw)/2, 0)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(tw, 1), d)}
	th.Line(lgtx, text, sp, weight, d, th.OnDanger)
	t.Pop()
}

// alRailBadge draws the unread count on the rail's Alerts button, whose box is at the origin (50.8).
func (s *Shell) alRailBadge(gtx layout.Context) {
	if n := s.alUnread(); n > 0 {
		alBadgeAt(gtx, s.th, image.Pt(gtx.Dp(24), gtx.Dp(3)), alRailBadge, 12, n)
	}
}

// alReadAt is when the log was last marked as read: the settings' alerts.logReadAt. Settings without one get
// this shell's start time written the first time it is asked for, so that every window, and the app after a
// restart, counts the same fires as unread.
func (s *Shell) alReadAt() time.Time {
	p := s.initAlertsPage()
	if p.readSync != s.syncs+1 {
		p.readSync = s.syncs + 1
		found := false
		s.cfg.State.View(func(st *state.State) {
			if st.Settings == nil || st.Settings.Alerts == nil {
				return
			}
			var text string
			if json.Unmarshal(st.Settings.Alerts.Extra[alLogReadKey], &text) == nil {
				if t, err := time.Parse(time.RFC3339Nano, text); err == nil {
					p.readAt, found = t, true
				}
			}
		})
		if !found {
			s.alWriteReadAt(p.readAt)
		}
	}
	return p.readAt
}

// alLogReadKey is the settings' key, under alerts, of when the log was last marked as read.
const alLogReadKey = "logReadAt"

// alUnread is how many fires the log has that came after it was last marked as read.
func (s *Shell) alUnread() int {
	if !s.hasAlerts() {
		return 0
	}
	at := s.alReadAt()
	n := 0
	for i := range s.alertsOf().log {
		if e := &s.alertsOf().log[i]; e.StopReason == "" && e.At.After(at) {
			n++
		}
	}
	return n
}

// alMarkLogRead marks every entry of the log as read: the time goes into the settings, for every window.
func (s *Shell) alMarkLogRead() {
	p := s.initAlertsPage()
	now := s.cfg.Now()
	for i := range s.alertsOf().log {
		if at := s.alertsOf().log[i].At; at.After(now) {
			now = at // a server's clock ahead of this one
		}
	}
	p.readAt = now
	s.alWriteReadAt(now)
}

// alWriteReadAt writes when the log was last read into the settings, for every window.
func (s *Shell) alWriteReadAt(at time.Time) {
	text, _ := json.Marshal(at.UTC().Format(time.RFC3339Nano))
	s.cfg.State.Update(Origin, func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		if st.Settings.Alerts == nil {
			st.Settings.Alerts = &state.AlertSettings{}
		}
		if st.Settings.Alerts.Extra == nil {
			st.Settings.Alerts.Extra = map[string]json.RawMessage{}
		}
		st.Settings.Alerts.Extra[alLogReadKey] = text
	})
}

// alLogClearer is an AlertsData that can empty the log (DELETE /api/alerts/log).
type alLogClearer interface {
	ClearLog(ctx context.Context) error
}

// alLogWatcher is an AlertsData that tells when the log was emptied, by any window or page.
type alLogWatcher interface {
	LogCleared(fn func()) (stop func())
}

// alCanClearLog is whether the shell's alerts can empty the log.
func (s *Shell) alCanClearLog() bool {
	_, ok := s.cfg.Alerts.(alLogClearer)
	return ok
}

// alClearLog empties the log.
func (s *Shell) alClearLog() {
	data, ok := s.cfg.Alerts.(alLogClearer)
	if !ok {
		return
	}
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		err := data.ClearLog(ctx)
		return func(s *Shell) {
			if err != nil {
				s.alertFailed(err, nil)
				return
			}
			st := s.alertsOf()
			st.log = st.log[:0]
			st.rev++
		}
	})
}

// alLogSections puts the log's entries under a heading for each day of the chart's zone, newest first.
func (s *Shell) alLogSections() []kit.Section {
	st := s.alertsOf()
	p := &st.page
	zone := s.alertZone()
	key := fmt.Sprint(st.rev, len(st.log), zone.String(), s.th.Name)
	if p.logOf == key && p.logSecs != nil {
		return p.logSecs
	}
	p.logOf, p.logSecs, p.logAt = key, p.logSecs[:0], p.logAt[:0]
	day := ""
	for i := range st.log {
		d := st.log[i].At.In(zone).Format("January 2")
		if d != day || len(p.logSecs) == 0 {
			day = d
			name := strings.ToUpper(d)
			p.logSecs = append(p.logSecs, kit.Section{Head: func(gtx layout.Context) layout.Dimensions { return s.alLayoutLogHead(gtx, name) }})
			p.logAt = append(p.logAt, nil)
		}
		p.logSecs[len(p.logSecs)-1].Rows++
		p.logAt[len(p.logAt)-1] = append(p.logAt[len(p.logAt)-1], i)
	}
	return p.logSecs
}

// alLayoutLogHead draws a day's heading: its name in capitals, 11 sp in a line of 16, 16 in and 16 down
// (50.2, 50.8).
func (s *Shell) alLayoutLogHead(gtx layout.Context, name string) layout.Dimensions {
	th, dp := s.th, gtx.Dp
	size := image.Pt(gtx.Constraints.Max.X, dp(alLogHead))
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	at := op.Offset(image.Pt(dp(alertsRowPad), dp(16))).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-2*dp(alertsRowPad), 0), dp(16))}
	th.Line(lgtx, name, 11, font.Normal, dp(16), th.Muted)
	at.Pop()
	return layout.Dimensions{Size: size}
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
		zone, readAt := s.alertZone(), s.alReadAt()
		secs := s.alLogSections()
		p.logList.LayoutSections(gtx, th, secs, func(gtx layout.Context, sec, i int, rs kit.RowState) layout.Dimensions {
			if sec >= len(p.logAt) || i >= len(p.logAt[sec]) || p.logAt[sec][i] >= len(st.log) {
				return layout.Dimensions{}
			}
			e := &st.log[p.logAt[sec][i]]
			sym := e.Symbol
			if strings.Contains(sym, ":") {
				sym = ticker(sym)
			}
			row := alRow{said: s.alEventText(e), saidCol: th.Text, sym: sym, symCol: th.Text, height: alLogRow, saidY: alLogSaidY, line2Y: alLogLine2Y, line2H: 16,
				parts: []alPart{{e.At.In(zone).Format("15:04:05"), th.Muted}}}
			if e.StopReason == "" && parseObj(e.Raw).has("price") {
				// The price it fired at: after a gap it isn't the alert's level, and it is what was traded at.
				row.parts = append(row.parts, alPart{alNum(e.Price), th.Muted})
			}
			if e.StopReason == "" && e.At.After(readAt) && !rs.Hovered {
				row.fill = th.AccentSoft
			}
			return s.alLayoutRow(gtx, &row, rs, nil, false)
		})
		return layout.Dimensions{Size: size}
	}
	rows := s.listedAlerts()
	if len(rows) == 0 {
		text := alertsEmpty
		switch {
		case len(st.list) > 0 && p.searching && strings.TrimSpace(p.query.Text()) != "":
			s.alLayoutCount(gtx, 0)
			return layout.Dimensions{Size: size}
		case len(st.list) > 0:
			text = "None of your alerts is shown: Options has which of them are."
		}
		s.layoutAlertsEmpty(gtx, text, len(st.list) == 0)
		return layout.Dimensions{Size: size}
	}
	zone := s.alertZone()
	p.list.Selected = slices.Index(rows, p.selected)
	p.list.SelectedFill = th.RowSelected
	p.list.Layout(gtx, th, len(rows), func(gtx layout.Context, i int, rs kit.RowState) layout.Dimensions {
		a, _ := st.alertByID(rows[i])
		text := th.Text
		if !a.Active {
			text = th.Muted // a stopped alert's row is quieter (50.2)
		}
		row := alRow{said: alertSummary(&a), saidCol: text, sym: alertSymbol(&a), symCol: text, height: alertsRow, saidY: alRowSaidY, line2Y: alRowLine2Y, line2H: 18,
			parts: []alPart{{statusWords(&a), alStatusColour(th, &a)}}}
		if !a.LastFired.IsZero() {
			row.parts = append(row.parts, alPart{a.LastFired.In(zone).Format(alFiredAt), th.Muted})
		}
		b := p.rowBtns[a.ID]
		if b == nil {
			b = &alRowBtns{}
			p.rowBtns[a.ID] = b
		}
		return s.alLayoutRow(gtx, &row, rs, b, a.Active)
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

// alLayoutCount says how many alerts a search found when it found none, as tradingview.com's "0 alerts":
// 14 sp in a line of 18, 16 in and 8 down.
func (s *Shell) alLayoutCount(gtx layout.Context, n int) {
	at := op.Offset(image.Pt(gtx.Dp(alertsRowPad), gtx.Dp(8))).Push(gtx.Ops)
	s.th.Line(gtx, fmt.Sprintf("%d alerts", n), 14, font.Normal, gtx.Dp(18), s.th.Muted)
	at.Pop()
}

// alRow is a row of the list or of the log: what it says, then the symbol's mark, its ticker and parts
// with a dot between them.
type alRow struct {
	said    string
	saidCol color.NRGBA
	sym     string
	symCol  color.NRGBA
	parts   []alPart
	fill    color.NRGBA // behind the row; zero for none
	height  unit.Dp
	// saidY and line2Y are where the two lines start, and line2H how high the second one's line is.
	saidY, line2Y, line2H unit.Dp
}

// alPart is a text of a row's second line and its colour.
type alPart struct {
	text string
	col  color.NRGBA
}

// alLayoutRow draws a row in the kit's list, which puts a row's content alListPad in: the row undoes that
// and draws from edge to edge. b, when not nil and the pointer is on the row, are an alert's three buttons
// at its right: Pause or Restart, Edit and Delete (50.2).
func (s *Shell) alLayoutRow(gtx layout.Context, r *alRow, rs kit.RowState, b *alRowBtns, active bool) layout.Dimensions {
	th, dp := s.th, gtx.Dp
	in := dp(alListPad)
	width, height := gtx.Constraints.Max.X+2*in, dp(r.height)
	defer op.Offset(image.Pt(-in, 0)).Push(gtx.Ops).Pop()
	pad := dp(alertsRowPad)
	// The row's fill is from side to side with square corners (50.2), over the list's rounded one.
	fill := r.fill
	switch {
	case rs.Selected:
		fill = th.RowSelected
	case rs.Hovered:
		fill = th.Hover
	}
	if fill.A != 0 {
		kit.Fill(gtx, image.Rect(0, 0, width, height), 0, fill)
	}
	line := max(1, dp(1))
	kit.Fill(gtx, image.Rect(0, height-line, width, height), 0, th.Hover)
	put := func(x, y, w, h int, draw func(gtx layout.Context) layout.Dimensions) int {
		if w <= 0 {
			return 0
		}
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(w, h)}
		at := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		d := draw(lgtx)
		at.Pop()
		return d.Size.X
	}
	right := width - pad
	put(pad, dp(r.saidY), right-pad, dp(18), func(gtx layout.Context) layout.Dimensions {
		return th.Line(gtx, r.said, 14, font.Normal, dp(18), r.saidCol)
	})
	// The second line: the mark, the ticker, and each part after a dot with 6 at its sides.
	mark := dp(alRowMark)
	y2, h2 := dp(r.line2Y), dp(r.line2H)
	at := op.Offset(image.Pt(pad, y2-(mark-h2)/2-(mark-h2)%2)).Push(gtx.Ops)
	kit.SymbolMark(gtx, th, r.sym, mark)
	at.Pop()
	x := pad + mark + dp(4)
	clipLine := clip.Rect(image.Rect(x, y2, right, y2+h2)).Push(gtx.Ops)
	x += put(x, y2, right-x, h2, func(gtx layout.Context) layout.Dimensions {
		return th.Line(gtx, r.sym, 12, font.Normal, h2, r.symCol)
	})
	for _, part := range r.parts {
		// The dot: 3 across in a space of 6, with 6 at its sides, which is what tradingview.com's "•" takes
		// (5.67 and 6, 50.8).
		x += dp(6)
		dot := dp(3)
		at := image.Pt(x+(dp(6)-dot)/2, y2+(h2-dot)/2)
		paint.FillShape(gtx.Ops, th.Muted, clip.Ellipse{Min: at, Max: at.Add(image.Pt(dot, dot))}.Op(gtx.Ops))
		x += dp(6) + dp(6)
		x += put(x, y2, 1<<16, h2, func(gtx layout.Context) layout.Dimensions {
			return th.Line(gtx, part.text, 12, font.Normal, h2, part.col)
		})
	}
	clipLine.Pop()
	if b != nil && rs.Hovered {
		// The buttons' box has the row's fill, so that the text ends under it.
		fill := th.Hover
		if rs.Selected {
			fill = th.RowSelected
		}
		box := image.Rect(width-dp(6)-dp(alRowBtnsW), dp(6), width-dp(6), dp(6)+dp(22))
		kit.Fill(gtx, box, 0, fill)
		toggle, name := icons.ReplayPause, "Pause"
		if !active {
			toggle, name = icons.ReplayPlay, "Restart"
		}
		for i, it := range []struct {
			a    *kit.Area
			ic   *icons.Icon
			name string
		}{{&b.toggle, toggle, name}, {&b.edit, icons.Settings, "Edit"}, {&b.del, icons.Bin, "Delete"}} {
			ix := box.Min.X + dp(18) + i*dp(alRowBtnStp)
			col := th.Muted
			if it.a.Hovered() {
				col = th.Text
			}
			at := op.Offset(image.Pt(ix, dp(8))).Push(gtx.Ops)
			it.ic.Draw(gtx, alRowMark, col)
			at.Pop()
			it.a.Label, it.a.Tip = it.name, kit.Tip{Name: it.name}
			at = op.Offset(image.Pt(ix-dp(2), dp(6))).Push(gtx.Ops)
			it.a.Layout(gtx, th, image.Pt(dp(22), dp(22)), 4)
			at.Pop()
		}
	}
	return layout.Dimensions{Size: image.Pt(width-2*in, height)}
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
