package shell

import (
	"context"
	"image"
	"image/color"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
)

// The Trading panel: a tab of the bottom panel (measurements 37, decision 3) with the paper account in it,
// as TradingView's account panel (measurements 50.3): a head with the account as a pill, its six figures on
// one line and an eye that hides them; the tabs as pills with counts; and the open tab's table, with
// TradingView's columns, which moves sideways when the panel is narrower than its columns. Of TradingView's
// seven tabs: Positions, Orders, Order history, Balance history, Activity log, Trade history and Analytics
// (the last two tabs' bodies are in trpanel.go). Every figure of money is the engine's
// (paper.Account.Summary, ValueOf, CostOf, BalanceHistory, Trades, ActivityLog, Analytics). Replay Trading's tab draws the replay account with the same code
// (replaytrading.go).

// The panel's lengths in dp. The rows' 48 is TradingView's; the rest is ours.
const (
	tradingHead     unit.Dp = 44 // the row with the account and its figures
	pmHeadRow       unit.Dp = 30 // a row of the figures that don't fit beside the account
	tradingPad      unit.Dp = 12 // at the panel's sides
	tradingCellGap  unit.Dp = 20
	tradingTabsGap  unit.Dp = 6
	tradingRowActs  unit.Dp = 64 // the column of a row's buttons
	trPositionActs  unit.Dp = 96 // a position's: edit, reverse and close
	tradingEmptyTop unit.Dp = 24
	tkRowHeight     unit.Dp = 48
	tkFlexCol       unit.Dp = 100 // the least width of a table's column that takes what is left
)

// The panel's tabs.
const (
	tabPositions = iota
	tabOrders
	tabHistory // TradingView's Order history: every fill and every cancelled order
	tkTabBalance
	trTabActivity
	tkTabTrades
	trTabAnalytics
	trTabs // how many there are
)

// The names of the panel's buttons and dialogs. Close all positions and Cancel all orders are TradingView's.
const (
	resetLabel      = "Reset account…"
	commissionLabel = "Commission…"
	resetTitle      = "Reset the paper account"
	commissionTitle = "Commission settings"
	tkCloseAll      = "Close all positions"
	tkCancelAll     = "Cancel all orders"
	tkHideValues    = "Hide values"
	tkShowValues    = "Show values"
	tkHidden        = "•••••"
)

// accountView is what a panel draws an account from: the live account's, or the replay account's.
type accountView struct {
	acct   *paper.Account
	price  func(string) (float64, bool)
	mark   pmMarkFunc // what a position is valued at: price's for the replay account
	replay bool       // the replay account: no Commission and Reset dialogs of the engine's, and its own actions
	notice string     // a line under the tabs, "" for none
	// What a row's buttons do.
	close   func(symbol string)
	reverse func(symbol string)
	cancel  func(id string)
	modify  func(o paper.Order)
	// edit opens the form of symbol's position, for its take profit and stop loss; nil has no button.
	edit func(symbol string)
	// closeNow and cancelNow act at once, for Close all positions and Cancel all orders, which have asked.
	closeNow  func(symbol string)
	cancelNow func(id string)
}

// markOrPrice is v's mark, or its price for every position.
func (v accountView) markOrPrice() pmMarkFunc {
	if v.mark != nil {
		return v.mark
	}
	return pmLastMark(v.price)
}

// accountTables is a panel's tabs and tables, kept between frames.
type accountTables struct {
	tabs                                        tkPills
	positions, orders, history, balance, trades kit.Table
	activity                                    kit.Table
	side                                        [trTabs]tkSideways // each tab's table, moved sideways
	analytics                                   trAnalytics
	rowButtons                                  map[string]*kit.Button
	eye                                         kit.Button
	hidden                                      bool // the eye is shut: the head's figures don't show
	all                                         kit.Button
	confirm                                     tkConfirm
}

// tkConfirm asks before something that can't be taken back: Discard or Confirm, as TradingView's dialogs.
type tkConfirm struct {
	dialog      kit.Dialog
	text        string
	discard, ok kit.Button
	act         func()
}

// tkAsk opens c with the question, and runs act on Confirm. Enter is Discard.
func (s *Shell) tkAsk(c *tkConfirm, from kit.Anchor, title, text string, act func()) {
	if c.dialog.Body == nil {
		c.discard = kit.Button{Label: "Discard"}
		c.ok = kit.Button{Kind: kit.Primary, Label: "Confirm"}
		c.dialog = kit.Dialog{Foot: []*kit.Button{&c.discard, &c.ok}, Default: &c.discard}
		c.dialog.Body = func(gtx layout.Context) layout.Dimensions {
			switch {
			case c.discard.Clicked(gtx):
				c.dialog.Close(&s.host)
			case c.ok.Clicked(gtx):
				c.dialog.Close(&s.host)
				if c.act != nil {
					c.act()
				}
			}
			if !c.dialog.IsOpen(&s.host) {
				return layout.Dimensions{}
			}
			return s.th.Wrapped(gtx, c.text, kit.Roomy, s.th.Text)
		}
	}
	c.dialog.Title, c.text, c.act = title, text, act
	c.dialog.Open(&s.host, from)
}

// tradingPanel is what a shell keeps of its Trading panel.
type tradingPanel struct {
	accountTables
	resetBtn, commissionBtn kit.Button
	reset                   resetDialog
	commission              commissionDialog
}

// resetDialog asks before the account is emptied.
type resetDialog struct {
	dialog     kit.Dialog
	amount     kit.TextField
	cancel, ok kit.Button
	focus      bool
	refused    string
	replay     bool // it resets the replay account
}

// commissionDialog is TradingView's Commission Settings (P until TM2).
type commissionDialog struct {
	dialog     kit.Dialog
	kind       kit.Select
	value      kit.TextField
	cancel, ok kit.Button
	refused    string
}

// commissionKinds is the dialog's choices and the engine's kind of each.
var commissionKinds = []struct{ label, kind, unit string }{
	{"None", "", ""},
	{"Percent of the order's value", "percent", "%"},
	{"Fixed per order", "fixed", ""},
	{"Per contract", "perContract", ""},
}

// tkTabNames is the panel's tabs, TradingView's names.
var tkTabNames = []string{"Positions", "Orders", "Order history", "Balance history", "Activity log", "Trade history", "Analytics"}

// init sets the tables' columns: TradingView's (measurements 50.3), less those this account has nothing
// for (Expiration date, Instruction, Level ID).
func (t *accountTables) init() {
	if t.tabs.Labels != nil {
		return
	}
	t.tabs.Labels = tkTabNames
	t.positions = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol"}, {Title: "Side", Width: 60}, {Title: "Quantity", Width: 80, Right: true}, {Title: "Avg fill price", Width: 110, Right: true},
		{Title: "Take profit", Width: 100, Right: true}, {Title: "Stop loss", Width: 100, Right: true},
		{Title: "Last price", Width: 100, Right: true}, {Title: "Unrealized PnL", Width: 130, Right: true}, {Title: "Unrealized PnL %", Width: 130, Right: true},
		{Title: "Trade value", Width: 130, Right: true}, {Title: "Market value", Width: 130, Right: true},
		{Title: "Leverage", Width: 80, Right: true}, {Title: "Margin", Width: 120, Right: true}, {Title: "", Width: trPositionActs, Right: true}}}
	t.orders = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol"}, {Title: "Side", Width: 70}, {Title: "Type", Width: 110}, {Title: "Quantity", Width: 90, Right: true},
		{Title: "Limit price", Width: 110, Right: true}, {Title: "Stop price", Width: 110, Right: true},
		{Title: "Take profit", Width: 110, Right: true}, {Title: "Stop loss", Width: 110, Right: true}, {Title: "Status", Width: 90},
		{Title: "Placing time", Width: 170}, {Title: "Order ID", Width: 110}, {Title: "Expiry", Width: 170},
		{Title: "Leverage", Width: 80, Right: true}, {Title: "Margin", Width: 120, Right: true},
		{Title: "", Width: tradingRowActs, Right: true}}}
	t.history = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol", Width: 130}, {Title: "Side", Width: 70}, {Title: "Type", Width: 110}, {Title: "Quantity", Width: 90, Right: true},
		{Title: "Fill price", Width: 110, Right: true}, {Title: "Status", Width: 90}, {Title: "Commission", Width: 110, Right: true},
		{Title: "Realized PnL", Width: 130, Right: true}, {Title: "Closing time", Width: 170}, {Title: "Order ID", Width: 110},
		{Title: "Note"}}}
	t.balance = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Time", Width: 158}, {Title: "Balance before", Width: 120, Right: true}, {Title: "Balance after", Width: 120, Right: true},
		{Title: "Realized PnL", Width: 120, Right: true}, {Title: "Action"}}}
	t.trades = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol"}, {Title: "Side", Width: 66}, {Title: "", Width: 46}, {Title: "Time", Width: 158}, {Title: "Order ID", Width: 90},
		{Title: "Price", Width: 100, Right: true}, {Title: "Size", Width: 110, Right: true}, {Title: "Net PnL", Width: 120, Right: true},
		{Title: "Return", Width: 80, Right: true}}}
	t.activity = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{{Title: "Time", Width: 190}, {Title: "Text"}}}
	for _, tb := range []*kit.Table{&t.positions, &t.orders, &t.history, &t.balance, &t.trades, &t.activity} {
		tb.Selected, tb.RowHeight = -1, tkRowHeight
	}
	t.rowButtons = map[string]*kit.Button{}
	t.eye = kit.Button{Kind: kit.Ghost, Icon: icons.Eye, Tip: kit.Tip{Name: tkHideValues}}
	t.all = kit.Button{Size: kit.Compact}
}

// tkTableWidth is the least width of a table in dp: its columns', the one that takes what is left at its
// least. A panel narrower than that moves the table sideways.
func tkTableWidth(t *kit.Table) unit.Dp {
	var w unit.Dp
	for _, c := range t.Cols {
		if c.Width > 0 {
			w += c.Width
		} else {
			w += tkFlexCol
		}
	}
	return w
}

// rowButton is the button of a row with the tooltip name, which is also its name for a screen reader.
func (t *accountTables) rowButton(name string, icon *icons.Icon) *kit.Button {
	b := t.rowButtons[name]
	if b == nil {
		b = &kit.Button{Kind: kit.Ghost, Size: kit.Mini, Icon: icon, Tip: kit.Tip{Name: name}}
		t.rowButtons[name] = b
	}
	return b
}

// showTradingTab shows the panel's tab i.
func (s *Shell) showTradingTab(i int) {
	p := &s.tradingOf().panel
	p.init()
	p.tabs.Selected = i
}

// orderTypeName is an order type as the panel and the ticket name it.
func orderTypeName(t paper.OrderType) string {
	switch t {
	case paper.Market:
		return "Market"
	case paper.Limit:
		return "Limit"
	case paper.Stop:
		return "Stop"
	case paper.StopLimit:
		return "Stop Limit"
	}
	return string(t)
}

// orderSide is a side as the panel names it.
func orderSide(sd paper.Side) string {
	if sd == paper.Sell {
		return "Sell"
	}
	return "Buy"
}

// tradeTime is a fill's or an order's time as the panel writes it, in the chart's zone.
func (s *Shell) tradeTime(ms int64) string {
	if ms == 0 {
		return ""
	}
	t := time.UnixMilli(ms)
	if s.cur().shown.UTC {
		t = t.UTC()
	}
	return t.Format("2006-01-02 15:04:05")
}

// liveAccountView is the live account as the Trading panel draws it.
func (s *Shell) liveAccountView() accountView {
	st := s.tradingOf()
	return accountView{
		acct: &st.acct, price: s.tradingPrice, mark: s.pmMark,
		close:    func(sym string) { s.olAsk(olClose, sym, "", false) },
		reverse:  func(sym string) { s.olAsk(olReverse, sym, "", false) },
		cancel:   func(id string) { s.olAsk(olCancel, "", id, false) },
		closeNow: func(sym string) { s.closePosition(sym, 0) }, cancelNow: s.cancelOrder,
		modify: func(o paper.Order) { s.openTicketOn(o, false) },
		edit:   func(sym string) { s.trOpenPosition(sym, false) },
	}
}

// layoutTradingPanel is the Trading tab's body.
func (s *Shell) layoutTradingPanel(gtx layout.Context) layout.Dimensions {
	p := &s.tradingOf().panel
	p.init()
	if p.resetBtn.Label == "" {
		p.resetBtn = kit.Button{Label: resetLabel, Size: kit.Compact}
		p.commissionBtn = kit.Button{Label: commissionLabel, Size: kit.Compact}
	}
	for p.resetBtn.Clicked(gtx) {
		s.openResetDialog()
	}
	for p.commissionBtn.Clicked(gtx) {
		s.openCommissionDialog()
	}
	_, canCommission := s.cfg.Trading.(commissionSetter)
	buttons := []*kit.Button{&p.resetBtn}
	if canCommission {
		buttons = []*kit.Button{&p.commissionBtn, &p.resetBtn}
	}
	return s.layoutAccount(gtx, &p.accountTables, s.liveAccountView(), paperName, buttons)
}

// layoutAccount draws an account: the head with name, the figures and buttons, the tabs and the open tab's
// table.
func (s *Shell) layoutAccount(gtx layout.Context, t *accountTables, v accountView, name string, buttons []*kit.Button) layout.Dimensions {
	th, dp := s.th, gtx.Dp
	size := gtx.Constraints.Max
	pad := dp(tradingPad)
	t.tabs.Changed(gtx)
	for t.eye.Clicked(gtx) {
		t.hidden = !t.hidden
	}
	t.eye.Icon, t.eye.Tip.Name = icons.Eye, tkHideValues
	if t.hidden {
		t.eye.Icon, t.eye.Tip.Name = icons.EyeOff, tkShowValues
	}
	sum := sumsOf(v.acct, v.markOrPrice())
	// shown is a figure of the head, or dots while the eye is shut.
	shown := func(text string) string {
		if t.hidden {
			return tkHidden
		}
		return text
	}

	// The head: the account, a pill with its name and, for the live account, its balance; then the figures;
	// and the eye and the buttons at the right.
	head := dp(tradingHead)
	x := pad
	nameSize := th.Measure(gtx, name, kit.Heavy)
	if v.replay {
		tkText(gtx, th, x, (head-nameSize.Y)/2, name, kit.Heavy, th.Text)
		x += nameSize.X + dp(tradingCellGap)
	} else {
		bal := shown(pmMoneyOf(v.acct, sum.Balance))
		bs := th.Measure(gtx, bal, kit.Body)
		pill := image.Rect(x, (head-dp(28))/2, x+nameSize.X+bs.X+dp(8)+2*dp(12), (head+dp(28))/2)
		kit.Border(gtx, pill, dp(14), th.Border)
		tkText(gtx, th, pill.Min.X+dp(12), (head-nameSize.Y)/2, name, kit.Heavy, th.Text)
		tkText(gtx, th, pill.Min.X+dp(12)+nameSize.X+dp(8), (head-bs.Y)/2, bal, kit.Body, th.Muted)
		x = pill.Max.X + dp(tradingCellGap)
	}
	right := size.X - pad
	for i := len(buttons) - 1; i >= -1; i-- {
		b := &t.eye // the eye is left of the buttons, after the figures
		if i >= 0 {
			b = buttons[i]
		}
		m := op.Record(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		d := b.Layout(bgtx, th)
		drawn := m.Stop()
		right -= d.Size.X
		at := op.Offset(image.Pt(right, (head-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
		right -= dp(8)
	}
	type cell struct {
		label, value string
		col          color.NRGBA
	}
	var cells []cell
	if v.replay {
		// The replay account counts every symbol in its own money at 1x: a balance and no margin.
		cells = []cell{
			{"Account balance", amount(sum.Balance), th.Text},
			{"Equity", amount(sum.Equity), th.Text},
			{"Realized PnL", gain(sum.Realized), gainColour(th, sum.Realized)},
			{"Unrealized PnL", gain(sum.Unrealized), gainColour(th, sum.Unrealized)},
		}
	} else {
		// What a rate is still wanting for, kept in its own currency, comes first: it isn't in the figures.
		for _, c := range slices.Sorted(maps.Keys(sum.Other)) {
			if round8(sum.Other[c]) == 0 {
				continue
			}
			cells = append(cells, cell{"Not in " + sum.Currency + " (no rate)", pmInCurrency(round8(sum.Other[c]), c), gainColour(th, sum.Other[c])})
		}
		// TradingView's six, in its order (measurements 50.3).
		cells = append(cells,
			cell{"Unrealized PnL", gain(sum.Unrealized), gainColour(th, sum.Unrealized)},
			cell{"Realized PnL", gain(sum.Realized), gainColour(th, sum.Realized)},
			cell{"Equity", amount(sum.Equity), th.Text},
			cell{"Account margin", amount(sum.Margin), th.Text},
			cell{"Available funds", amount(sum.Available), th.Text},
			cell{"Margin buffer", strconv.FormatFloat(sum.Buffer, 'f', 2, 64) + "%", th.Text})
	}
	for i := range cells {
		if t.hidden {
			cells[i].value, cells[i].col = tkHidden, th.Text
		}
	}
	// Every figure shows (measurements 50.7): a name and its figure side by side, the cells on one line beside
	// the account while they fit there, and those that don't on rows of their own under it.
	inCell, gap := dp(6), dp(tradingCellGap)
	rows, end := 0, right
	for _, c := range cells {
		ls, vs := th.Measure(gtx, c.label, kit.Body), th.Measure(gtx, c.value, kit.Emphasis)
		w := ls.X + inCell + vs.X
		if x+w > end && x > pad {
			rows++
			x, end = pad, size.X-pad
		}
		top := (head - ls.Y) / 2
		if rows > 0 {
			top = head - dp(4) + (rows-1)*dp(pmHeadRow) + (dp(pmHeadRow)-ls.Y)/2
		}
		tkText(gtx, th, x, top, c.label, kit.Body, th.Muted)
		tkText(gtx, th, x+ls.X+inCell, top, c.value, kit.Emphasis, c.col)
		x += w + gap
	}

	// The tabs, with how many positions and orders there are, and what acts on all of the open tab's rows.
	y := head + rows*dp(pmHeadRow)
	positions, orders := positionRowsOf(v.acct, s.cur().shown.Symbol, v.markOrPrice()), orderRowsOf(v.acct)
	t.tabs.Counts = []int{len(positions), len(orders), -1, -1, -1, -1, -1}
	for i, n := range t.tabs.Counts {
		if n == 0 {
			t.tabs.Counts[i] = -1 // a tab without rows has no count
		}
	}
	allW := 0
	t.all.Label = ""
	switch {
	case t.tabs.Selected == tabPositions && len(positions) > 0:
		t.all.Label = tkCloseAll
	case t.tabs.Selected == tabOrders && len(orders) > 0:
		t.all.Label = tkCancelAll
	}
	if t.all.Label != "" {
		for t.all.Clicked(gtx) {
			if t.tabs.Selected == tabPositions {
				s.tkAsk(&t.confirm, &t.all, tkCloseAll, "Close all "+strconv.Itoa(len(positions))+" open positions at the market?", func() {
					for _, r := range positions {
						v.closeNow(r.Symbol)
					}
				})
			} else {
				s.tkAsk(&t.confirm, &t.all, tkCancelAll, "Cancel all "+strconv.Itoa(len(orders))+" working orders?", func() {
					for _, o := range orders {
						// A bracket that waits for an entry goes with it.
						if o.Parent == "" || !slices.ContainsFunc(orders, func(x paper.Order) bool { return x.ID == o.Parent }) {
							v.cancelNow(o.ID)
						}
					}
				})
			}
		}
		m := op.Record(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints.Min = image.Point{}
		d := t.all.Layout(bgtx, th)
		drawn := m.Stop()
		allW = d.Size.X + dp(8)
		at := op.Offset(image.Pt(size.X-pad-d.Size.X, y+(dp(tkPillHeight)-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
	}
	tg := gtx
	tg.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad-allW), size.Y)}
	at := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
	y += t.tabs.Layout(tg, th).Size.Y + dp(tradingTabsGap)
	at.Pop()

	if v.notice != "" {
		ns := th.Measure(gtx, v.notice, kit.Roomy)
		at := op.Offset(image.Pt(pad, y+dp(4))).Push(gtx.Ops)
		ng := gtx
		ng.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*pad), ns.Y)}
		th.Label(ng, v.notice, kit.Roomy, th.Muted)
		at.Pop()
		y += ns.Y + dp(10)
	}

	// The table, as wide as its columns need: a narrower panel moves it sideways.
	if size.Y <= y {
		return layout.Dimensions{Size: size}
	}
	tab := min(max(t.tabs.Selected, 0), len(t.side)-1)
	table := []*kit.Table{&t.positions, &t.orders, &t.history, &t.balance, &t.activity, &t.trades, nil}[tab]
	least := dp(trAnalyticsLeast)
	if table != nil {
		least = dp(tkTableWidth(table))
	}
	bg := gtx
	bg.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y-y)}
	at = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	t.side[tab].Layout(bg, least, func(gtx layout.Context) {
		switch tab {
		case trTabActivity:
			s.trLayoutActivity(gtx, t, v)
		case trTabAnalytics:
			s.trLayoutAnalytics(gtx, t, v)
		case tabOrders:
			s.layoutOrdersTable(gtx, t, v, orders)
		case tabHistory:
			s.layoutHistoryTable(gtx, t, v)
		case tkTabBalance:
			s.layoutBalanceTable(gtx, t, v)
		case tkTabTrades:
			s.layoutTradesTable(gtx, t, v)
		default:
			s.layoutPositionsTable(gtx, t, v, positions)
		}
	})
	at.Pop()
	return layout.Dimensions{Size: size}
}

// gainColour is the colour of a gain or a loss.
func gainColour(th *kit.Theme, v float64) color.NRGBA {
	switch {
	case v > 0 && amount(v) != "0.00":
		return th.Up
	case v < 0 && amount(v) != "0.00":
		return th.Down
	}
	return th.Text
}

// cellText draws a cell's text.
func cellText(gtx layout.Context, th *kit.Theme, text string, col color.NRGBA) layout.Dimensions {
	return th.Label(gtx, text, kit.Roomy, col)
}

// tkDash is a cell that has nothing to say.
func tkDash(gtx layout.Context, th *kit.Theme) layout.Dimensions {
	return cellText(gtx, th, "—", th.Muted)
}

// tkTwoLines draws a cell of a row of two lines, one over the other, at the cell's right for a column of
// numbers.
func tkTwoLines(gtx layout.Context, th *kit.Theme, right bool, top, bottom string, topCol, bottomCol color.NRGBA) layout.Dimensions {
	ts, bs := th.Measure(gtx, top, kit.Roomy), th.Measure(gtx, bottom, kit.Roomy)
	w := min(max(ts.X, bs.X), gtx.Constraints.Max.X)
	for i, l := range []struct {
		text string
		size image.Point
		col  color.NRGBA
	}{{top, ts, topCol}, {bottom, bs, bottomCol}} {
		x := 0
		if right {
			x = max(0, w-l.size.X)
		}
		at := op.Offset(image.Pt(x, i*ts.Y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(w, l.size.Y)}
		th.Label(g, l.text, kit.Roomy, l.col)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(w, ts.Y+bs.Y)}
}

// tkSideColour is the colour of a side as TradingView's panel writes it: a buy and a long blue, a sell and a
// short red.
func tkSideColour(sell bool) color.NRGBA {
	if sell {
		return buySellSell
	}
	return buySellBuy
}

// emptyRow says what a tab without rows has to say, under the titles.
func (s *Shell) emptyRow(gtx layout.Context, text string) {
	th := s.th
	sz := th.Measure(gtx, text, kit.Roomy)
	at := op.Offset(image.Pt(gtx.Dp(tradingPad), gtx.Dp(28)+gtx.Dp(tradingEmptyTop))).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: sz}
	th.Label(g, text, kit.Roomy, th.Muted)
	at.Pop()
}

// rowActs draws a row's buttons from the cell's left, and does what a clicked one is for.
func rowActs(gtx layout.Context, th *kit.Theme, buttons []*kit.Button, acts []func()) layout.Dimensions {
	x, h := 0, 0
	for i, b := range buttons {
		for b.Clicked(gtx) {
			acts[i]()
			gtx.Execute(op.InvalidateCmd{})
		}
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		d := b.Layout(gtx, th)
		at.Pop()
		x += d.Size.X + gtx.Dp(6)
		h = max(h, d.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(max(0, x-gtx.Dp(6)), h)}
}

// tkPinned draws a row's buttons, the last column of tb, where they can be reached whatever the table is
// moved to: hidden px left of their place, which is the right edge of what shows, over the cells that are
// there. They cover whole columns: a cell they would cut is hidden whole, so no part of a number shows beside
// them ("36" of 36,799.77, dogfood 2026-12-21).
func tkPinned(gtx layout.Context, th *kit.Theme, tb *kit.Table, hidden int, st kit.RowState, buttons layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := buttons(gtx)
	drawn := m.Stop()
	defer op.Offset(image.Pt(-hidden, 0)).Push(gtx.Ops).Pop()
	if hidden > 0 {
		pad := gtx.Dp(8)
		x := tb.CellX(gtx, len(tb.Cols)-1, d.Size.X) - hidden // where the buttons are, from the table's left
		left := tkPinCover(tb.Edges(), x-pad) - x
		under := image.Rect(left, -pad, d.Size.X+pad, d.Size.Y+pad)
		kit.Fill(gtx, under, 0, th.Bg)
		if st.Hovered || st.Selected {
			kit.Fill(gtx, under, 0, th.Hover)
		}
	}
	drawn.Add(gtx.Ops)
	return d
}

// tkPinCover is where the cover of a table's pinned buttons starts, in px from the table's left, for a cover
// that would start at x: at the left edge of the column x is in, so that a column is covered whole or not at
// all. In the buttons' own column, or left of the table, it is x.
func tkPinCover(edges []int, x int) int {
	if len(edges) < 3 {
		return x
	}
	for j := len(edges) - 3; j >= 0; j-- { // edges[len-2] starts the buttons' column
		if edges[j] <= x && x < edges[j+1] {
			return edges[j]
		}
	}
	return x
}

// tkMoney is an amount of v's account in a table: with the currency's code for the live account, bare for
// the replay's, which counts in each symbol's own money.
func tkMoney(v accountView, x float64, signed bool) string {
	text := amount(x)
	if signed {
		text = gain(x)
	}
	if v.replay {
		return text
	}
	return text + " " + pmCurrencyOf(v.acct)
}

func (s *Shell) layoutPositionsTable(gtx layout.Context, t *accountTables, v accountView, rows []positionRow) {
	th := s.th
	pin := t.side[tabPositions].Hidden()
	t.positions.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, st kit.RowState) layout.Dimensions {
		r := rows[i]
		price := func(p *float64) layout.Dimensions {
			if p == nil {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, s.priceLabel(r.Symbol, *p), th.Text)
		}
		// counted is a figure in the account's currency, which a position without a rate doesn't have.
		counted := func(x float64) layout.Dimensions {
			if !r.Converted {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, tkMoney(v, x, false), th.Text)
		}
		switch c {
		case 0:
			return cellText(gtx, th, ticker(r.Symbol), th.Text)
		case 1:
			return cellText(gtx, th, r.Side, tkSideColour(r.Side == "Short"))
		case 2:
			return cellText(gtx, th, qtyText(r.Qty), th.Text)
		case 3:
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Avg), th.Text)
		case 4:
			return price(r.TakeProfit)
		case 5:
			return price(r.StopLoss)
		case 6:
			if !r.HasLast {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Last), th.Text)
		case 7:
			switch {
			case !r.HasLast:
				return tkDash(gtx, th)
			case v.replay:
				return cellText(gtx, th, gain(r.PnL), gainColour(th, r.PnL))
			case !r.Converted:
				return cellText(gtx, th, pmInCurrency(r.PnL, r.Currency), gainColour(th, r.PnL))
			}
			return cellText(gtx, th, pmGainOf(v.acct, r.PnL), gainColour(th, r.PnL))
		case 8:
			if !r.HasLast {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, tkPercent(r.PnLPct), gainColour(th, r.PnL))
		case 9:
			return counted(r.Trade)
		case 10:
			return counted(r.Value)
		case 11:
			return cellText(gtx, th, strconv.FormatFloat(r.Leverage, 'f', -1, 64)+"x", th.Text)
		case 12:
			return counted(r.Margin)
		}
		sym := r.Symbol
		buttons := []*kit.Button{t.rowButton("Close position "+ticker(sym), icons.Close)}
		acts := []func(){func() { v.close(sym) }}
		if s.tradingSettings().reverse {
			buttons = append([]*kit.Button{t.rowButton("Reverse position "+ticker(sym), icons.Undo)}, buttons...)
			acts = append([]func(){func() { v.reverse(sym) }}, acts...)
		}
		if v.edit != nil {
			buttons = append([]*kit.Button{t.rowButton(trEditPosition+" "+ticker(sym), icons.Edit)}, buttons...)
			acts = append([]func(){func() { v.edit(sym) }}, acts...)
		}
		return tkPinned(gtx, th, &t.positions, pin, st, func(gtx layout.Context) layout.Dimensions { return rowActs(gtx, th, buttons, acts) })
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No open positions")
	}
}

// tkPercent is a percent with its sign and two decimals: "−0.04%".
func tkPercent(v float64) string {
	text := strconv.FormatFloat(math.Abs(v), 'f', 2, 64)
	switch {
	case text == "0.00":
		return "0.00%"
	case v < 0:
		return "−" + text + "%"
	}
	return "+" + text + "%"
}

// tkOrderType is a working order's type as TradingView's Orders tab names it: Limit, Stop, Stop Loss, Take
// Profit.
func tkOrderType(o paper.Order) string {
	switch o.Note {
	case "stop loss":
		return "Stop Loss"
	case "take profit":
		return "Take Profit"
	}
	return orderTypeName(o.Type)
}

func (s *Shell) layoutOrdersTable(gtx layout.Context, t *accountTables, v accountView, rows []paper.Order) {
	th := s.th
	pin := t.side[tabOrders].Hidden()
	t.orders.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, st kit.RowState) layout.Dimensions {
		o := rows[i]
		limit, stop := o.Price, o.StopPrice
		if o.Type == paper.Stop {
			limit, stop = nil, o.Price
		}
		price := func(p *float64) layout.Dimensions {
			if p == nil {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, s.priceLabel(o.Symbol, *p), th.Text)
		}
		switch c {
		case 0:
			return cellText(gtx, th, ticker(o.Symbol), th.Text)
		case 1:
			return cellText(gtx, th, orderSide(o.Side), tkSideColour(o.Side == paper.Sell))
		case 2:
			return cellText(gtx, th, tkOrderType(o), th.Text)
		case 3:
			return cellText(gtx, th, qtyText(o.Qty), th.Text)
		case 4:
			return price(limit)
		case 5:
			return price(stop)
		case 6, 7:
			tp, sl := v.acct.BracketsOf(o.ID)
			if c == 6 {
				return price(tp)
			}
			return price(sl)
		case 8:
			// Past its time in force it is cancelled at its symbol's next price; until that comes it is said.
			if o.Expiry > 0 && !v.replay && s.cfg.Now().UnixMilli() >= o.Expiry {
				return cellText(gtx, th, "Expired", th.Muted)
			}
			// A take profit or a stop loss whose entry hasn't filled waits for it.
			if v.acct.Waiting(o.ID) {
				return cellText(gtx, th, "Inactive", th.Muted)
			}
			return cellText(gtx, th, "Working", th.Text)
		case 9:
			return cellText(gtx, th, s.tradeTime(o.Placed), th.Text)
		case 10:
			return cellText(gtx, th, o.ID, th.Text)
		case 11:
			if o.Expiry == 0 {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, s.tradeTime(o.Expiry), th.Text)
		case 12, 13:
			// What it would take when it fills, as the engine counts a new position; an exit takes none.
			if o.IsBracket || o.Price == nil {
				return tkDash(gtx, th)
			}
			cost := v.acct.CostOf(o.Symbol, o.Qty, *o.Price, v.markOrPrice())
			if c == 12 {
				return cellText(gtx, th, strconv.FormatFloat(cost.Leverage, 'f', -1, 64)+"x", th.Text)
			}
			if !cost.OK {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, tkMoney(v, round8(cost.Margin), false), th.Text)
		}
		return tkPinned(gtx, th, &t.orders, pin, st, func(gtx layout.Context) layout.Dimensions {
			return rowActs(gtx, th,
				[]*kit.Button{t.rowButton("Modify order "+o.ID, icons.Edit), t.rowButton("Cancel order "+o.ID, icons.Close)},
				[]func(){func() { v.modify(o) }, func() { v.cancel(o.ID) }})
		})
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No working orders")
	}
}

// tkFillType is what a history entry was, as the Order history's Type: the engine's note says which order
// filled, and a fill without one was a market order.
func tkFillType(note string) string {
	n := strings.ToLower(note)
	switch {
	case strings.Contains(n, "stop loss"):
		return "Stop Loss"
	case strings.Contains(n, "take profit"):
		return "Take Profit"
	case strings.Contains(n, "stop limit"):
		return "Stop Limit"
	case strings.Contains(n, "limit"):
		return "Limit"
	case strings.Contains(n, "stop"):
		return "Stop"
	}
	return "Market"
}

func (s *Shell) layoutHistoryTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := historyRowsOf(v.acct)
	t.history.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		switch c {
		case 0:
			return cellText(gtx, th, ticker(r.Symbol), th.Text)
		case 1:
			return cellText(gtx, th, orderSide(r.Side), tkSideColour(r.Side == paper.Sell))
		case 2:
			return cellText(gtx, th, tkFillType(r.Execution.Note), th.Text)
		case 3:
			return cellText(gtx, th, qtyText(r.Qty), th.Text)
		case 4:
			if r.Cancelled { // no fill: the note says why
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Price), th.Text)
		case 5:
			if r.Cancelled {
				return cellText(gtx, th, "Cancelled", th.Muted)
			}
			return cellText(gtx, th, "Filled", th.Text)
		case 6:
			return cellText(gtx, th, amount(r.Fee), th.Text)
		case 7:
			if r.Currency != "" && r.Rate == 0 { // no rate: in the symbol's currency
				return cellText(gtx, th, pmInCurrency(r.Realized, r.Currency), gainColour(th, r.Realized))
			}
			return cellText(gtx, th, gain(r.Realized), gainColour(th, r.Realized))
		case 8:
			return cellText(gtx, th, s.tradeTime(r.Time), th.Text)
		case 9:
			if r.OrderID == "" {
				return tkDash(gtx, th)
			}
			return cellText(gtx, th, r.OrderID, th.Text)
		}
		return cellText(gtx, th, r.Note, th.Muted)
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No fills yet")
	}
}

// layoutBalanceTable is the Balance history: each move of the balance, with TradingView's sentence that
// says what moved it and the rate it was counted at.
func (s *Shell) layoutBalanceTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := v.acct.BalanceHistory()
	t.balance.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		switch c {
		case 0:
			return cellText(gtx, th, s.tradeTime(r.Time), th.Text)
		case 1:
			return cellText(gtx, th, amount(round8(r.Before)), th.Text)
		case 2:
			return cellText(gtx, th, amount(round8(r.After)), th.Text)
		case 3:
			return cellText(gtx, th, tkMoney(v, round8(r.Realized), true), gainColour(th, r.Realized))
		}
		// The sentence on as many lines as the row has room for.
		g := gtx
		g.Constraints.Max.Y = gtx.Dp(tkRowHeight) - gtx.Dp(2)
		defer clip.Rect{Max: g.Constraints.Max}.Push(gtx.Ops).Pop()
		return th.Wrapped(g, r.Action, kit.Tiny, th.Text)
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "Nothing has moved the balance yet")
	}
}

// tkCompact is a value as the Trade history's Size writes it under the quantity: "45.76 K", "1.20 M".
func tkCompact(v float64) string {
	switch a := math.Abs(v); {
	case a >= 1e9:
		return strconv.FormatFloat(v/1e9, 'f', 2, 64) + " B"
	case a >= 1e6:
		return strconv.FormatFloat(v/1e6, 'f', 2, 64) + " M"
	case a >= 1e3:
		return strconv.FormatFloat(v/1e3, 'f', 2, 64) + " K"
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// layoutTradesTable is the Trade history: each round trip on two lines, the exit over the entry.
func (s *Shell) layoutTradesTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := v.acct.Trades()
	or := func(text string) string {
		if text == "" {
			return "—"
		}
		return text
	}
	t.trades.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		// in is the currency the trade's money is in: the account's, or the symbol's where there was no rate.
		in := ""
		switch {
		case !r.Converted && r.Currency == paper.Unknown:
			in = " (symbol's currency)"
		case !r.Converted:
			in = " " + r.Currency
		case !v.replay:
			in = " " + pmCurrencyOf(v.acct)
		}
		switch c {
		case 0:
			return cellText(gtx, th, ticker(r.Symbol), th.Text)
		case 1:
			if r.Long {
				return cellText(gtx, th, "LONG", tkSideColour(false))
			}
			return cellText(gtx, th, "SHORT", tkSideColour(true))
		case 2:
			return tkTwoLines(gtx, th, false, "Exit", "Entry", th.Muted, th.Muted)
		case 3:
			return tkTwoLines(gtx, th, false, s.tradeTime(r.ExitTime), or(s.tradeTime(r.EntryTime)), th.Text, th.Text)
		case 4:
			return tkTwoLines(gtx, th, false, or(r.ExitOrder), or(r.EntryOrder), th.Text, th.Text)
		case 5:
			entry := "—"
			if r.EntryPrice > 0 {
				entry = s.priceLabel(r.Symbol, r.EntryPrice)
			}
			return tkTwoLines(gtx, th, true, s.priceLabel(r.Symbol, r.ExitPrice), entry, th.Text, th.Text)
		case 6:
			value := "—"
			if r.Value > 0 {
				value = tkCompact(r.Value) + in
			}
			return tkTwoLines(gtx, th, true, qtyText(r.Qty), value, th.Text, th.Muted)
		case 7:
			return cellText(gtx, th, gain(round8(r.Net))+in, gainColour(th, r.Net))
		}
		if !(r.Value > 0) {
			return tkDash(gtx, th)
		}
		return cellText(gtx, th, tkPercent(r.Return), gainColour(th, r.Net))
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No closed trades yet")
	}
}

// openResetDialog opens the dialog that asks before the live account is emptied, with the starting balance
// (P: TradingView's 100,000).
func (s *Shell) openResetDialog() { s.openResetFor(false) }

func (s *Shell) openResetFor(replay bool) {
	p := &s.tradingOf().panel
	d := &p.reset
	if d.dialog.Body == nil {
		d.cancel = kit.Button{Label: "Cancel"}
		d.ok = kit.Button{Kind: kit.Danger, Label: "Reset"}
		d.amount = kit.TextField{Numeric: true}
		// Enter is Cancel: a key held a moment too long empties no account.
		d.dialog = kit.Dialog{Title: resetTitle, Body: s.layoutResetDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.cancel}
	}
	d.replay, d.refused, d.focus = replay, "", true
	d.amount.SetText(strconv.FormatFloat(paper.DefaultInitial, 'f', -1, 64))
	d.dialog.Open(&s.host, &p.resetBtn)
}

// confirmReset is the dialog's Reset: one Reset with the amount in the field. A refusal stays in the dialog.
func (s *Shell) confirmReset() {
	d := &s.tradingOf().panel.reset
	amount, err := strconv.ParseFloat(strings.TrimSpace(d.amount.Text()), 64)
	if err != nil || !(amount > 0) {
		d.refused = "Enter a starting balance above 0"
		return
	}
	if d.replay {
		s.resetReplayAccount(amount)
		d.dialog.Close(&s.host)
		return
	}
	s.tradingCall(func(ctx context.Context, data TradingData) (paper.Account, error) { return data.Reset(ctx, amount) },
		func(refused string) {
			d.refused = refused
			if refused == "" {
				d.dialog.Close(&s.host)
			}
		})
}

func (s *Shell) layoutResetDialog(gtx layout.Context) layout.Dimensions {
	d, th := &s.tradingOf().panel.reset, s.th
	if d.focus {
		d.focus = false
		d.amount.Focus(gtx)
	}
	switch {
	case d.amount.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		s.confirmReset()
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	lines := []string{"Every position, working order and fill of the account goes.", "Starting balance"}
	y := 0
	for i, text := range lines {
		col, st := th.Text, kit.Roomy
		if i == 1 {
			col, st = th.Muted, kit.Tiny
			y += gtx.Dp(14)
		}
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		y += th.Label(gtx, text, st, col).Size.Y + gtx.Dp(4)
		at.Pop()
	}
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	y += d.amount.Layout(gtx, th, &s.focus).Size.Y
	at.Pop()
	if d.refused != "" {
		at := op.Offset(image.Pt(0, y+gtx.Dp(8))).Push(gtx.Ops)
		y += th.Label(gtx, d.refused, kit.Small, th.Down).Size.Y + gtx.Dp(8)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
}

// openCommissionDialog opens Commission Settings on the account's commission. An account of today's
// browser version has a fee in percent (feePct), which shows as a percent.
func (s *Shell) openCommissionDialog() {
	p := &s.tradingOf().panel
	d := &p.commission
	if d.dialog.Body == nil {
		d.cancel = kit.Button{Label: "Cancel"}
		d.ok = kit.Button{Kind: kit.Primary, Label: "Save"}
		d.value = kit.TextField{Numeric: true}
		d.kind = kit.Select{Kind: kit.Plain}
		for _, k := range commissionKinds {
			d.kind.Options = append(d.kind.Options, k.label)
		}
		d.dialog = kit.Dialog{Title: commissionTitle, Body: s.layoutCommissionDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok}
	}
	a := s.account()
	kind, value := "", 0.0
	switch c := a.Commission; {
	case c != nil && c.Value > 0:
		kind, value = c.Kind, c.Value
	case c == nil && a.FeePct > 0:
		kind, value = "percent", a.FeePct
	}
	d.kind.Value = 0
	for i, k := range commissionKinds {
		if k.kind == kind {
			d.kind.Value = i
		}
	}
	d.value.SetText(strconv.FormatFloat(value, 'f', -1, 64))
	d.refused = ""
	d.dialog.Open(&s.host, &p.commissionBtn)
}

// confirmCommission is the dialog's Save: the commission as the dialog has it. None is a commission of 0,
// which also takes the place of an old account's fee.
func (s *Shell) confirmCommission() {
	d := &s.tradingOf().panel.commission
	setter, ok := s.cfg.Trading.(commissionSetter)
	if !ok {
		return
	}
	c := &paper.Commission{Kind: "percent"}
	if k := commissionKinds[min(max(d.kind.Value, 0), len(commissionKinds)-1)]; k.kind != "" {
		v, err := strconv.ParseFloat(strings.TrimSpace(d.value.Text()), 64)
		if err != nil || v < 0 {
			d.refused = "Enter an amount of 0 or more"
			return
		}
		c = &paper.Commission{Kind: k.kind, Value: v}
	}
	s.tradingCall(func(ctx context.Context, _ TradingData) (paper.Account, error) { return setter.SetCommission(ctx, c) },
		func(refused string) {
			d.refused = refused
			if refused == "" {
				d.dialog.Close(&s.host)
			}
		})
}

func (s *Shell) layoutCommissionDialog(gtx layout.Context) layout.Dimensions {
	d, th := &s.tradingOf().panel.commission, s.th
	d.kind.Changed(gtx)
	switch {
	case d.value.Escaped(gtx), d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.ok.Clicked(gtx):
		s.confirmCommission()
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	y := 0
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	y += kit.Field(gtx, th, "Commission", func(gtx layout.Context) layout.Dimensions { return d.kind.Layout(gtx, th) }).Size.Y
	at.Pop()
	if k := commissionKinds[min(max(d.kind.Value, 0), len(commissionKinds)-1)]; k.kind != "" {
		d.value.Suffix = k.unit
		y += gtx.Dp(12)
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		y += kit.Field(gtx, th, "Amount", func(gtx layout.Context) layout.Dimensions { return d.value.Layout(gtx, th, &s.focus) }).Size.Y
		at.Pop()
	}
	if d.refused != "" {
		at := op.Offset(image.Pt(0, y+gtx.Dp(8))).Push(gtx.Ops)
		y += th.Label(gtx, d.refused, kit.Small, th.Down).Size.Y + gtx.Dp(8)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
}
