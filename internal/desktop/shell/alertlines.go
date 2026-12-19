package shell

import (
	"encoding/json"
	"fmt"
	"image/color"
	"strconv"
	"strings"

	"gioui.org/layout"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
)

// Alert lines on the chart. Each chart draws the price alerts of its own symbol through the chart's price
// lines (owner "alerts"): an alert of the symbol's price against a value is a line at that value, and one
// against a channel of two values a line at each. An alert on an indicator, a drawing, a compare symbol,
// a figure or a watchlist has no price of the chart's own and draws none. Settings › Alerts says whether
// lines show, in which colour, and whether only active alerts have one.
//
// A line is tradingview.com's (measurements 50.2 and 50.8): #dbdbdb, dashed 5 on and 6 off, across the plot
// to a small arrow on the price axis, with no tag there. Its label, what the alert says, shows only while the
// pointer is on the line, in the middle of the plot, with a bin that asks before it deletes the alert.
//
// The lines are a chart's (slot): two charts of one symbol both draw them, and a drag on either sends one
// PATCH of the price, and nothing else of the alert, at the drop. A chart in replay keeps its lines (P):
// the alerts are checked on live prices. A drag is no undo entry: the alert isn't the chart's (P until
// TradingView's undo is checked against it).

// alertLinesOwner is the chart's owner name of the alerts' lines.
const alertLinesOwner = "alerts"

// alertLineDash is an alert line's dashes, in dp (50.2).
var alertLineDash = []float32{5, 6}

// alertLineLabel is how many characters of what an alert says a line's box has at most (P).
const alertLineLabel = 64

// alLineColor is the colour of an alert's line until Settings › Alerts has another: #dbdbdb in the dark
// theme (50.2); the light theme's wasn't measured and has the same step from its background (P).
func alLineColor(th *kit.Theme) color.NRGBA {
	if th.Name == "light" {
		return color.NRGBA{R: 0x24, G: 0x24, B: 0x24, A: 0xff}
	}
	return color.NRGBA{R: 0xdb, G: 0xdb, B: 0xdb, A: 0xff}
}

// alertLineState is what the shell keeps of the lines it gave the charts.
type alertLineState struct {
	of   map[uint64]string            // by slot id: what the lines given last were made of
	set  map[uint64][]chart.PriceLine // and the lines
	sets int                          // how often a chart was given lines
}

// priceOf is the price an alert's side is, when the alert is one of the symbol's price against values.
func priceLineOf(a *alertView) (right, right2 float64, channel, ok bool) {
	if a.Watchlist != "" || len(a.Conds) != 1 {
		return 0, 0, false, false
	}
	c := a.Conds[0]
	if c.Figure != "" || string(compactJSON(c.Left)) != `"close"` || movingOp(c.Op) {
		return 0, 0, false, false
	}
	right, ok = sideNumber(c.Right)
	if !ok {
		return 0, 0, false, false
	}
	if channelOp(c.Op) {
		if right2, ok = sideNumber(c.Right2); !ok {
			return 0, 0, false, false
		}
		return right, right2, true, true
	}
	return right, 0, false, true
}

// alertLinesOf is the lines sl's chart draws: those of the alerts on its symbol, as Settings › Alerts has
// them.
func (s *Shell) alertLinesOf(sl *slot) []chart.PriceLine {
	set := s.alertSettings()
	if !s.hasAlerts() || !set.lines {
		return nil
	}
	col := s.alertLineColor()
	var lines []chart.PriceLine
	st := s.alertsOf()
	for i := range st.list {
		a := &st.list[i]
		if a.Symbol != sl.shown.Symbol || set.onlyActive && !a.Active {
			continue
		}
		right, right2, channel, ok := priceLineOf(a)
		if !ok {
			continue
		}
		c := col
		if !a.Active {
			c.A = uint8(int(c.A) / 2) // a stopped alert's line is fainter (P)
		}
		label := alertSaid(a)
		if r := []rune(label); len(r) > alertLineLabel {
			label = string(r[:alertLineLabel-1]) + "…"
		}
		lines = append(lines, chart.PriceLine{ID: a.ID, Price: right, Color: c, Dash: alertLineDash, Label: label, Draggable: true, Alert: true})
		if channel {
			lines = append(lines, chart.PriceLine{ID: a.ID + alertBound2, Price: right2, Color: c, Dash: alertLineDash, Label: label, Draggable: true, Alert: true})
		}
	}
	return lines
}

// alertBound2 ends the id of a channel's second line.
const alertBound2 = "\x00right2"

// alertsFrame is the alerts' part of a frame, before the charts are laid out: the answers and fires that
// came, a press on a toast, and each chart's lines when what they are made of has changed.
func (s *Shell) alertsFrame(gtx layout.Context) {
	if !s.hasAlerts() {
		return
	}
	s.takeAlerts()
	s.alertToastEvents()
	st := s.alertsOf()
	// The page opened: what was added or changed elsewhere meanwhile (today's browser version, the command
	// line) is asked for, since only fires are told.
	if shown := !s.regions.side.Empty() && s.sidePage().ID == "alerts"; shown != st.page.shown {
		if st.page.shown = shown; shown && st.loaded {
			s.loadAlerts()
		}
	}
	ls := &st.lines
	if ls.of == nil {
		ls.of, ls.set = map[uint64]string{}, map[uint64][]chart.PriceLine{}
	}
	for id := range ls.of {
		if s.slotByID(id) == nil {
			delete(ls.of, id)
			delete(ls.set, id)
		}
	}
	set := s.alertSettings()
	for _, sl := range s.slots {
		of := fmt.Sprint(st.rev, sl.shown.Symbol, set.lines, set.onlyActive, colorKey(s.alertLineColor()), sl.chart.Decimals())
		if ls.of[sl.id] == of {
			continue
		}
		lines := s.alertLinesOf(sl)
		sl.chart.SetPriceLines(alertLinesOwner, lines)
		ls.of[sl.id], ls.set[sl.id] = of, lines
		ls.sets++
	}
}

func colorKey(c color.NRGBA) string { return fmt.Sprint(c.R, c.G, c.B, c.A) }

// alertLineEvents reads what the pointer did to the price lines of the chart the shell works on: the alerts'
// and, as the chart hands out every owner's events in one call, the orders' (orderlines.go).
func (s *Shell) alertLineEvents() {
	for _, e := range s.chart.PriceLineEvents() {
		if s.hasAlerts() {
			s.alertLineEvent(e)
		}
		s.orderLineEvent(e)
	}
}

// alertLineEvent does what one event of a price line asks, when the line is an alert's: a drop moves the
// alert to the price, and a click on the line or its box opens the alert to edit (P).
func (s *Shell) alertLineEvent(e chart.PriceLineEvent) {
	if e.Owner != alertLinesOwner {
		return
	}
	id, second := strings.CutSuffix(e.ID, alertBound2)
	switch e.Kind {
	case "drop":
		s.moveAlertLine(id, second, e.Price)
	case "click":
		s.editAlert(id)
	case "close": // the label's bin
		s.alAskDelete(id)
	}
}

// moveAlertLine sends the alert's new price: one PATCH of the side the line is, and of nothing else, so
// that a fire the server wrote meanwhile stays. The chart holds the line where it was dropped until its
// lines are set again: with the answer, or, when the server refused, with the alert as it is.
func (s *Shell) moveAlertLine(id string, second bool, price float64) {
	st := s.alertsOf()
	a, ok := st.alertByID(id)
	if !ok {
		return
	}
	key := "right"
	if second {
		key = "right2"
	}
	// Written as the chart writes its prices, to the symbol's tick: 101.3, not a float's 101.30000000000001.
	value := json.RawMessage(tickNum(price, s.chart.Decimals()))
	patch := rawObj{vals: map[string]json.RawMessage{}}
	var conds []json.RawMessage
	if json.Unmarshal(parseObj(a.Raw).vals["conditions"], &conds); len(conds) > 0 {
		// The alert's conditions are a list: its one condition is sent whole, with its other keys.
		c := parseObj(conds[0])
		c.setRaw(key, value)
		patch.setRaw("conditions", json.RawMessage("["+string(c.bytes())+"]"))
	} else {
		patch.setRaw(key, value)
	}
	s.patchAlert(id, patch.bytes(), func(refused string) {
		// Either way the charts get their lines again: from the answer, or back where the alert is.
		clear(s.alertsOf().lines.of)
		if refused != "" {
			s.host.Toast(refused, kit.Failure)
		}
	})
}

// tickNum is v with at most dec decimals, as a decimal number without trailing zeros.
func tickNum(v float64, dec int) string {
	text := strconv.FormatFloat(v, 'f', max(dec, 0), 64)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if text == "-0" {
		text = "0"
	}
	return text
}
