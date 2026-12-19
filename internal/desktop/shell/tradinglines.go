package shell

import (
	"image"
	"math"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/paper"
)

// The paper-trading lines' look and the confirmations, as tradingview.com has them (measurements 50.3 and
// 50.4, items 6 to 8).
//
// The colours are TradingView's own for trading and don't follow the chart's up and down colours: a buy and
// a long are blue and a sell and a short red, a take profit green and a stop loss orange.
//
// Closing or reversing a position and cancelling an order each ask first, in a dialog with Discard and
// Confirm; Close position can close a part. An order's line that was dragged stays where it was dropped
// with a ✓ and a ↶ and sends nothing until the ✓. One-click trading (Settings › Trading, off at first)
// skips all of them. What the dialogs say beyond TradingView's own lines is TradeCraft's.

// The lines' colours and dashes (measured), the dashes in dp.
var (
	olBuy         = theme.Hex("#2962ff")
	olSell        = theme.Hex("#f23645")
	olTakeProfit  = theme.Hex("#089981")
	olStopLoss    = theme.Hex("#ff9800")
	olOrderDash   = []float32{8, 3, 1, 3}
	olBracketDash = []float32{1, 3}
)

// olQty is a position's quantity as its line's box writes it: a short's with a minus.
func olQty(signed float64) string {
	if signed < 0 {
		return "−" + qtyText(-signed)
	}
	return qtyText(signed)
}

// olState is what a shell keeps of a dragged line and of the confirmations.
type olState struct {
	drag    olDrag
	confirm olConfirm
}

// olDrag is an order's line that the pointer moved: live while it is still held, then waiting for its ✓ or
// ↶, and sent once the Modify is out and until its answer.
type olDrag struct {
	on, live, sent bool
	group          bool // the Shift key was held: the brackets that wait for the order move with it
	id             string
	replay         bool // an order of the replay account
	price          float64
}

// olDragOn is the dragged line when it is an order of the account that a chart shows, the replay's or the live one.
func (s *Shell) olDragOn(replay bool) olDrag {
	if d := s.tradingOf().ol.drag; d.on && d.replay == replay {
		return d
	}
	return olDrag{}
}

// olDragFrame forgets a dragged line whose order is no longer working: it filled or was cancelled meanwhile.
func (s *Shell) olDragFrame() {
	d := &s.tradingOf().ol.drag
	if !d.on {
		return
	}
	if _, ok := s.olOrder(d.id, d.replay); !ok {
		*d = olDrag{}
	}
}

// olAccount is the live account, or the replay's.
func (s *Shell) olAccount(replay bool) *paper.Account {
	if replay {
		return s.replayAccount()
	}
	return &s.tradingOf().acct
}

// olOrder is the working order with the id.
func (s *Shell) olOrder(id string, replay bool) (paper.Order, bool) {
	for _, o := range s.olAccount(replay).Orders {
		if o.ID == id && o.Symbol != "" && o.Qty > 0 {
			return o, true
		}
	}
	return paper.Order{}, false
}

// What a confirmation is for.
const (
	olClose   = "close"
	olReverse = "reverse"
	olCancel  = "cancel"
)

// The dialogs' names, TradingView's.
const (
	olCloseTitle   = "Close position"
	olReverseTitle = "Reverse position"
	olCancelTitle  = "Cancel order"
	olPartialLabel = "Partial close"
	olDiscardLabel = "Discard"
	olConfirmLabel = "Confirm"
)

// olConfirm is the dialog that asks before a position is closed or reversed or an order cancelled.
type olConfirm struct {
	dialog           kit.Dialog
	discard, confirm kit.Button
	partial          kit.Checkbox
	qty              kit.TextField
	kind, symbol, id string
	replay           bool
	held             float64 // the position, signed, when it was asked about
	focusQty         bool
	refused          string
}

// olAsk closes or reverses symbol's position, or cancels the order with the id, after its dialog; with
// One-click trading at once.
func (s *Shell) olAsk(kind, symbol, id string, replay bool) {
	if s.tradingSettings().oneClick {
		s.olDo(kind, symbol, id, replay, 0)
		return
	}
	d := &s.tradingOf().ol.confirm
	if d.dialog.Body == nil {
		d.discard = kit.Button{Label: olDiscardLabel}
		d.confirm = kit.Button{Kind: kit.Primary, Label: olConfirmLabel}
		d.partial = kit.Checkbox{Label: olPartialLabel}
		d.qty = kit.TextField{Numeric: true}
		d.dialog = kit.Dialog{Body: s.olLayoutConfirm, Foot: []*kit.Button{&d.discard, &d.confirm}, Default: &d.confirm}
	}
	d.kind, d.symbol, d.id, d.replay, d.refused, d.focusQty = kind, symbol, id, replay, "", false
	d.partial.Value = false
	switch kind {
	case olCancel:
		o, ok := s.olOrder(id, replay)
		if !ok {
			return
		}
		d.symbol, d.dialog.Title = o.Symbol, olCancelTitle
	default:
		pos := s.olAccount(replay).Positions[symbol]
		if pos.Qty == 0 {
			return
		}
		d.held = pos.Qty
		d.qty.SetText(qtyText(math.Abs(pos.Qty)))
		d.dialog.Title = olCloseTitle
		if kind == olReverse {
			d.dialog.Title = olReverseTitle
		}
	}
	d.dialog.Open(&s.host, nil)
}

// olDo is what a confirmation confirms: one Close of qty (all of the position for 0), one Reverse or one
// Cancel, on the live account or the replay's.
func (s *Shell) olDo(kind, symbol, id string, replay bool, qty float64) {
	switch {
	case kind == olClose && replay:
		s.replayClose(symbol, qty)
	case kind == olClose:
		s.closePosition(symbol, qty)
	case kind == olReverse && replay:
		s.replayReverse(symbol)
	case kind == olReverse:
		s.reversePosition(symbol)
	case kind == olCancel && replay:
		s.replayCancel(id)
	case kind == olCancel:
		s.cancelOrder(id)
	}
}

// olPosition is the position the open dialog asks about, while it is still what it was when it was asked
// about: a fill that added to it, closed a part of it or turned it makes the dialog's lines untrue.
func (s *Shell) olPosition() (paper.Position, bool) {
	d := &s.tradingOf().ol.confirm
	pos := s.olAccount(d.replay).Positions[d.symbol]
	return pos, pos.Qty != 0 && pos.Qty == d.held
}

// olChanged closes the dialog of a position that changed under it, and says so.
func (s *Shell) olChanged() {
	d := &s.tradingOf().ol.confirm
	d.dialog.Close(&s.host)
	s.host.Toast("The position in "+ticker(d.symbol)+" changed: nothing was sent", kit.Failure)
}

// olPartialQty is how much of a position of held the dialog's Partial close closes: what its field has,
// which must be above 0 and no more than the position.
func olPartialQty(text string, held float64) (float64, string) {
	q, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || !(q > 0) || q > held {
		return 0, "Enter a quantity above 0 and up to " + qtyText(held)
	}
	return q, ""
}

// olConfirmed is the dialog's Confirm. A position that grew, shrank, closed or turned while the dialog was
// open isn't touched: what was asked about is no longer what is there.
func (s *Shell) olConfirmed() {
	d := &s.tradingOf().ol.confirm
	qty := 0.0
	if d.kind != olCancel {
		pos, ok := s.olPosition()
		if !ok {
			s.olChanged()
			return
		}
		if d.kind == olClose && d.partial.Value {
			q, refused := olPartialQty(d.qty.Text(), math.Abs(pos.Qty))
			if refused != "" {
				d.refused = refused
				return
			}
			qty = q
		}
	}
	d.dialog.Close(&s.host)
	s.olDo(d.kind, d.symbol, d.id, d.replay, qty)
}

// olLines is what the open dialog says: TradingView's lines, and under them what else goes with the
// confirmation.
func (s *Shell) olLines() (lines []string, ok bool) {
	d := &s.tradingOf().ol.confirm
	a := s.olAccount(d.replay)
	if d.kind == olCancel {
		o, ok := s.olOrder(d.id, d.replay)
		if !ok || o.Price == nil {
			return nil, false
		}
		name := orderTypeName(o.Type)
		if o.Note == "stop loss" || o.Note == "take profit" {
			name = strings.ToUpper(o.Note[:1]) + o.Note[1:]
		}
		lines = []string{o.Symbol, orderSide(o.Side) + " " + name + " " + qtyText(o.Qty) + " @ " + s.priceLabel(o.Symbol, *o.Price)}
		for _, c := range a.Orders {
			if c.Parent == o.ID {
				return append(lines, "Its take profit and stop loss are cancelled with it."), true
			}
		}
		return lines, true
	}
	pos, ok := s.olPosition()
	if !ok {
		return nil, false
	}
	side, back := "Long", paper.Sell
	if pos.Qty < 0 {
		side, back = "Short", paper.Buy
	}
	held := side + " " + qtyText(math.Abs(pos.Qty)) + " @ " + s.priceLabel(d.symbol, pos.Avg)
	if d.kind == olClose {
		return []string{d.symbol, held}, true
	}
	lines = []string{"Reverse " + d.symbol + " position?", held,
		"One market order to " + strings.ToLower(orderSide(back)) + " " + qtyText(2*math.Abs(pos.Qty)) + "."}
	for _, o := range a.Orders {
		if o.Symbol == d.symbol && o.Parent == "" && (o.IsBracket || o.Note == "take profit" || o.Note == "stop loss") {
			return append(lines, "The position's take profit and stop loss are cancelled."), true
		}
	}
	return lines, true
}

// olLayoutConfirm is the dialog's body.
func (s *Shell) olLayoutConfirm(gtx layout.Context) layout.Dimensions {
	d, th := &s.tradingOf().ol.confirm, s.th
	if d.partial.Changed(gtx) {
		d.refused, d.focusQty = "", d.partial.Value
	}
	switch {
	case d.qty.Escaped(gtx), d.discard.Clicked(gtx):
		d.dialog.Close(&s.host)
	case d.confirm.Clicked(gtx):
		s.olConfirmed()
	}
	if _, ok := d.qty.Submitted(gtx); ok && d.dialog.IsOpen(&s.host) {
		s.olConfirmed()
	}
	lines, ok := s.olLines()
	if !ok && d.dialog.IsOpen(&s.host) {
		// What it asked about is gone or no longer the same: there is nothing left to confirm.
		if d.kind == olCancel {
			d.dialog.Close(&s.host)
		} else {
			s.olChanged()
		}
	}
	if !d.dialog.IsOpen(&s.host) {
		return layout.Dimensions{}
	}
	y := 0
	put := func(gap int, w layout.Widget) {
		y += gap
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		y += w(gtx).Size.Y
		at.Pop()
	}
	for i, text := range lines {
		col, gap := th.Text, gtx.Dp(4)
		switch {
		case i == 0:
			gap = 0
		case i > 1:
			col, gap = th.Muted, gtx.Dp(8)
		}
		put(gap, func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, text, kit.Roomy, col) })
	}
	if d.kind == olClose {
		put(gtx.Dp(14), func(gtx layout.Context) layout.Dimensions { return d.partial.Layout(gtx, th) })
		if d.partial.Value {
			if d.focusQty {
				d.focusQty = false
				d.qty.Focus(gtx)
				d.qty.SelectAll()
			}
			put(gtx.Dp(10), func(gtx layout.Context) layout.Dimensions {
				return kit.Field(gtx, th, "Quantity", func(gtx layout.Context) layout.Dimensions { return d.qty.Layout(gtx, th, &s.focus) })
			})
		}
	}
	if d.refused != "" {
		put(gtx.Dp(8), func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, d.refused, kit.Small, th.Down) })
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
}
