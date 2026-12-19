package shell

import (
	"context"
	"image"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/paper"
)

// The Trading panel: a tab of the bottom panel (measurements 37, decision 3) with the paper account in it.
// TradingView's panel needs an account and wasn't measured, so what is here is a proposal (P) in the kit's
// own sizes: a head with the broker's name, the account summary and the account's two dialogs, then the
// tabs Positions, Orders and History over a table. Replay Trading's tab draws the replay account with the
// same code (replaytrading.go).

// The panel's lengths in dp (P).
const (
	tradingHead     unit.Dp = 52 // the row with the summary
	pmHeadRow       unit.Dp = 44 // the summary's own row, when it doesn't fit beside the name
	pmCellGapMin    unit.Dp = 16 // the least room between two of the summary's cells
	tradingPad      unit.Dp = 12 // at the panel's sides, and between two cells of the summary
	tradingCellGap  unit.Dp = 28
	tradingTabsGap  unit.Dp = 4
	tradingRowActs  unit.Dp = 96 // the column of a row's buttons
	tradingEmptyTop unit.Dp = 24
)

// The panel's tabs.
const (
	tabPositions = iota
	tabOrders
	tabHistory
)

// The names of the panel's buttons and dialogs (ours; TradingView's weren't seen).
const (
	resetLabel      = "Reset account…"
	commissionLabel = "Commission…"
	resetTitle      = "Reset the paper account"
	commissionTitle = "Commission settings"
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
	tabs                       kit.Tabs
	positions, orders, history kit.Table
	rowButtons                 map[string]*kit.Button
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

// init sets the tables' columns.
func (t *accountTables) init() {
	if t.tabs.Labels != nil {
		return
	}
	t.tabs.Labels = []string{"Positions", "Orders", "History"}
	t.positions = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol"}, {Title: "Side", Width: 80}, {Title: "Qty", Width: 100, Right: true}, {Title: "Avg Fill Price", Width: 130, Right: true},
		{Title: "Last Price", Width: 120, Right: true}, {Title: "Unrealized P&L", Width: 150, Right: true},
		{Title: "Leverage", Width: 80, Right: true}, {Title: "Margin", Width: 120, Right: true}, {Title: "", Width: tradingRowActs, Right: true}}}
	t.orders = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Symbol"}, {Title: "Side", Width: 80}, {Title: "Type", Width: 110}, {Title: "Qty", Width: 100, Right: true},
		{Title: "Limit Price", Width: 120, Right: true}, {Title: "Stop Price", Width: 120, Right: true}, {Title: "Placed", Width: 170},
		{Title: "", Width: tradingRowActs, Right: true}}}
	t.history = kit.Table{Header: true, SortBy: -1, Cols: []kit.Col{
		{Title: "Time", Width: 170}, {Title: "Symbol"}, {Title: "Side", Width: 70}, {Title: "Qty", Width: 100, Right: true},
		{Title: "Fill Price", Width: 120, Right: true}, {Title: "Commission", Width: 110, Right: true}, {Title: "Realized P&L", Width: 130, Right: true},
		{Title: "Note", Width: 220}}}
	for _, tb := range []*kit.Table{&t.positions, &t.orders, &t.history} {
		tb.Selected = -1
	}
	t.rowButtons = map[string]*kit.Button{}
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
		close:   func(sym string) { s.olAsk(olClose, sym, "", false) },
		reverse: func(sym string) { s.olAsk(olReverse, sym, "", false) },
		cancel:  func(id string) { s.olAsk(olCancel, "", id, false) },
		modify:  func(o paper.Order) { s.openTicketOn(o, false) },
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

// layoutAccount draws an account: the head with name, the summary and buttons, the tabs and the open tab's
// table.
func (s *Shell) layoutAccount(gtx layout.Context, t *accountTables, v accountView, name string, buttons []*kit.Button) layout.Dimensions {
	th, dp := s.th, gtx.Dp
	size := gtx.Constraints.Max
	pad := dp(tradingPad)
	t.tabs.Changed(gtx)

	// The head: the broker's name, then the summary's cells, and the buttons at the right.
	head := dp(tradingHead)
	x := pad
	nameSize := th.Measure(gtx, name, kit.Roomy)
	at := op.Offset(image.Pt(x, (head-nameSize.Y)/2)).Push(gtx.Ops)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: nameSize}
	th.Label(lgtx, name, kit.Roomy, th.Text)
	at.Pop()
	x += nameSize.X + dp(tradingCellGap)
	right := size.X - pad
	for i := len(buttons) - 1; i >= 0; i-- {
		b := buttons[i]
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
	sum := sumsOf(v.acct, v.markOrPrice())
	type cell struct {
		label, value string
		col          color.NRGBA
	}
	cells := []cell{
		{"Account balance", amount(sum.Balance), th.Text},
		{"Equity", amount(sum.Equity), th.Text},
		{"Realized P&L", gain(sum.Realized), gainColour(th, sum.Realized)},
		{"Unrealized P&L", gain(sum.Unrealized), gainColour(th, sum.Unrealized)},
	}
	if !v.replay {
		// The live account is in dollars and trades on margin (measurements 50.1): what the positions hold,
		// and what is left for new ones.
		// What is left for new positions comes before the P&L, which the Positions tab has row by row too,
		// so that a narrow panel cuts the realized P&L first; and what a rate is still wanting for, kept in
		// its own currency, comes right after the balance.
		cells[0].value = pmMoneyOf(v.acct, sum.Balance)
		head := []cell{cells[0]}
		for _, c := range slices.Sorted(maps.Keys(sum.Other)) {
			if round8(sum.Other[c]) == 0 {
				continue
			}
			head = append(head, cell{"Not in " + sum.Currency + " (no rate)", pmInCurrency(round8(sum.Other[c]), c), gainColour(th, sum.Other[c])})
		}
		cells = append(head, cells[1], cell{"Account margin", amount(sum.Margin), th.Text}, cell{"Available funds", amount(sum.Available), th.Text},
			cells[3], cells[2])
	}
	// Every figure shows (measurements 50.7): the cells share the room beside the name, closer together when
	// it is short, and go to a row of their own under it when even that is too little.
	widths, total := make([]int, len(cells)), 0
	for i, c := range cells {
		widths[i] = max(th.Measure(gtx, c.label, kit.Tiny).X, th.Measure(gtx, c.value, kit.Roomy).X)
		total += widths[i]
	}
	gap, row := dp(tradingCellGap), 0
	if n := len(cells) - 1; n > 0 && x+total+n*gap > right {
		gap = max(dp(pmCellGapMin), (right-x-total)/n)
		if x+total+n*gap > right {
			// A row of their own, under the name and the buttons.
			x, row, gap = pad, dp(pmHeadRow), dp(tradingCellGap)
			if total+n*gap > size.X-2*pad {
				gap = max(dp(pmCellGapMin), (size.X-2*pad-total)/n)
			}
		}
	}
	for i, c := range cells {
		ls, vs := th.Measure(gtx, c.label, kit.Tiny), th.Measure(gtx, c.value, kit.Roomy)
		w := widths[i]
		if x+w > size.X-pad {
			break
		}
		top := row + (head-ls.Y-vs.Y-dp(2))/2
		if row > 0 {
			top = head - dp(6) + (row-ls.Y-vs.Y-dp(2))/2
		}
		at := op.Offset(image.Pt(x, top)).Push(gtx.Ops)
		cg := gtx
		cg.Constraints = layout.Constraints{Max: ls}
		th.Label(cg, c.label, kit.Tiny, th.Muted)
		at.Pop()
		at = op.Offset(image.Pt(x, top+ls.Y+dp(2))).Push(gtx.Ops)
		cg.Constraints = layout.Constraints{Max: vs}
		th.Label(cg, c.value, kit.Roomy, c.col)
		at.Pop()
		x += w + gap
	}

	// The tabs.
	y := head
	if row > 0 {
		y += row - dp(6)
	}
	tg := gtx
	tg.Constraints = layout.Exact(image.Pt(max(0, size.X-2*pad), 0))
	tg.Constraints.Min.Y = 0
	tg.Constraints.Max.Y = size.Y
	at = op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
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

	// The table.
	if size.Y <= y {
		return layout.Dimensions{Size: size}
	}
	bg := gtx
	bg.Constraints = layout.Exact(image.Pt(size.X, size.Y-y))
	bg.Constraints.Min = image.Point{}
	at = op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	switch t.tabs.Selected {
	case tabOrders:
		s.layoutOrdersTable(bg, t, v)
	case tabHistory:
		s.layoutHistoryTable(bg, t, v)
	default:
		s.layoutPositionsTable(bg, t, v)
	}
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

func (s *Shell) layoutPositionsTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := positionRowsOf(v.acct, s.cur().shown.Symbol, v.markOrPrice())
	t.positions.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		switch c {
		case 0:
			return cellText(gtx, th, ticker(r.Symbol), th.Text)
		case 1:
			col := th.Up
			if r.Side == "Short" {
				col = th.Down
			}
			return cellText(gtx, th, r.Side, col)
		case 2:
			return cellText(gtx, th, qtyText(r.Qty), th.Text)
		case 3:
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Avg), th.Text)
		case 4:
			if !r.HasLast {
				return cellText(gtx, th, "—", th.Muted)
			}
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Last), th.Text)
		case 5:
			if !r.HasLast {
				return cellText(gtx, th, "—", th.Muted)
			}
			if v.replay {
				return cellText(gtx, th, gain(r.PnL), gainColour(th, r.PnL))
			}
			if !r.Converted {
				return cellText(gtx, th, pmInCurrency(r.PnL, r.Currency), gainColour(th, r.PnL))
			}
			return cellText(gtx, th, pmGainOf(v.acct, r.PnL), gainColour(th, r.PnL))
		case 6:
			return cellText(gtx, th, strconv.FormatFloat(r.Leverage, 'f', -1, 64)+"x", th.Text)
		case 7:
			if !r.Converted {
				return cellText(gtx, th, "—", th.Muted)
			}
			return cellText(gtx, th, amount(r.Margin), th.Text)
		}
		sym := r.Symbol
		buttons := []*kit.Button{t.rowButton("Close position "+ticker(sym), icons.Close)}
		acts := []func(){func() { v.close(sym) }}
		if s.tradingSettings().reverse {
			buttons = append([]*kit.Button{t.rowButton("Reverse position "+ticker(sym), icons.Undo)}, buttons...)
			acts = append([]func(){func() { v.reverse(sym) }}, acts...)
		}
		return rowActs(gtx, th, buttons, acts)
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No open positions")
	}
}

func (s *Shell) layoutOrdersTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := orderRowsOf(v.acct)
	t.orders.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		o := rows[i]
		limit, stop := o.Price, o.StopPrice
		if o.Type == paper.Stop {
			limit, stop = nil, o.Price
		}
		price := func(p *float64) layout.Dimensions {
			if p == nil {
				return cellText(gtx, th, "—", th.Muted)
			}
			return cellText(gtx, th, s.priceLabel(o.Symbol, *p), th.Text)
		}
		switch c {
		case 0:
			return cellText(gtx, th, ticker(o.Symbol), th.Text)
		case 1:
			col := th.Up
			if o.Side == paper.Sell {
				col = th.Down
			}
			return cellText(gtx, th, orderSide(o.Side), col)
		case 2:
			name := orderTypeName(o.Type)
			if o.Note == "stop loss" || o.Note == "take profit" {
				name = strings.ToUpper(o.Note[:1]) + o.Note[1:]
			}
			return cellText(gtx, th, name, th.Text)
		case 3:
			return cellText(gtx, th, qtyText(o.Qty), th.Text)
		case 4:
			return price(limit)
		case 5:
			return price(stop)
		case 6:
			return cellText(gtx, th, s.tradeTime(o.Placed), th.Muted)
		}
		return rowActs(gtx, th,
			[]*kit.Button{t.rowButton("Modify order "+o.ID, icons.Edit), t.rowButton("Cancel order "+o.ID, icons.Close)},
			[]func(){func() { v.modify(o) }, func() { v.cancel(o.ID) }})
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No working orders")
	}
}

func (s *Shell) layoutHistoryTable(gtx layout.Context, t *accountTables, v accountView) {
	th := s.th
	rows := historyRowsOf(v.acct)
	t.history.Layout(gtx, th, len(rows), func(gtx layout.Context, i, c int, _ kit.RowState) layout.Dimensions {
		r := rows[i]
		switch c {
		case 0:
			return cellText(gtx, th, s.tradeTime(r.Time), th.Muted)
		case 1:
			return cellText(gtx, th, ticker(r.Symbol), th.Text)
		case 2:
			col := th.Up
			if r.Side == paper.Sell {
				col = th.Down
			}
			return cellText(gtx, th, orderSide(r.Side), col)
		case 3:
			return cellText(gtx, th, qtyText(r.Qty), th.Text)
		case 4:
			if r.Cancelled { // no fill: the note says why
				return cellText(gtx, th, "—", th.Muted)
			}
			return cellText(gtx, th, s.priceLabel(r.Symbol, r.Price), th.Text)
		case 5:
			return cellText(gtx, th, amount(r.Fee), th.Text)
		case 6:
			if r.Currency != "" && r.Rate == 0 { // no rate: in the symbol's currency
				return cellText(gtx, th, pmInCurrency(r.Realized, r.Currency), gainColour(th, r.Realized))
			}
			return cellText(gtx, th, gain(r.Realized), gainColour(th, r.Realized))
		}
		return cellText(gtx, th, r.Note, th.Muted)
	})
	if len(rows) == 0 {
		s.emptyRow(gtx, "No fills yet")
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
