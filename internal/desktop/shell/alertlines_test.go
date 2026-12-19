package shell

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/chart"
)

// priceAlertJSON is a price alert on sym at price, as the server has one.
func priceAlertJSON(id, sym string, price float64, more string) string {
	return fmt.Sprintf(`{"id":%q,"symbol":%q,"tf":"1m","left":"close","op":"crosses","right":%v,"trigger":"once","active":true,"fired":0,"name":"%s line"%s}`,
		id, sym, price, id, more)
}

// lineShell is a shell on stateJSON with these alerts, its first chart loaded.
func lineShell(t *testing.T, stateJSON string, alerts ...string) (*testShell, *alertsFake) {
	t.Helper()
	fa := &alertsFake{}
	fa.put(alerts...)
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Alerts = fa })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	ts.w.Frame()
	return ts, fa
}

const btcChart = `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}]`

func TestActiveAlertsDrawLines(t *testing.T) {
	ts, _ := lineShell(t, btcChart+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""), priceAlertJSON("e1", "BINANCE:ETHUSDT", 110, ""),
		`{"id":"w1","watchlist":"Main","symbol":"","left":"close","op":"crosses","right":110,"active":true}`,
		`{"id":"s1","symbol":"BINANCE:BTCUSDT","tf":"1h","left":"ema_21.value","op":"crosses","right":"close","indicators":{"ema_21":{"id":"ema","params":{"length":21}}},"active":true}`)
	lines := ts.alertLinesOf(ts.cur())
	if len(lines) != 1 {
		t.Fatalf("the chart has %d alert lines, want the one of its symbol's price alert: %+v", len(lines), lines)
	}
	l := lines[0]
	if l.ID != "a1" || l.Price != 110 || l.Color != alLineColor(ts.th) || !l.Draggable || !l.Alert || l.Pane != 0 || !slices.Equal(l.Dash, []float32{5, 6}) || l.Label != "BTCUSDT Crossing 110.00" {
		t.Errorf("the line is %+v", l)
	}
	// It is on the chart, with its label's box on the line: the chart's own tests have the tag on the scale.
	if box, ok := ts.chart.PriceLineBox(alertLinesOwner, "a1"); !ok || box.Empty() {
		t.Fatalf("the chart drew the line's box at %v", box)
	}
	// In the Settings colour.
	patch(t, ts, "settings", `{"alerts":{"lineColor":"#00ff00"}}`)
	ts.w.Frame()
	if c := ts.alertLinesOf(ts.cur())[0].Color; c.R != 0 || c.G != 0xff || c.B != 0 {
		t.Errorf("with a colour set the line is %v", c)
	}
}

// A channel between two prices has a line at each.
func TestAChannelsAlertDrawsBothBounds(t *testing.T) {
	ts, fa := lineShell(t, btcChart+`}`, `{"id":"c1","symbol":"BINANCE:BTCUSDT","left":"close","op":"insideChannel","right":112,"right2":108,"active":true,"fired":0}`)
	lines := ts.alertLinesOf(ts.cur())
	if len(lines) != 2 || lines[0].Price != 112 || lines[1].Price != 108 || lines[0].ID == lines[1].ID {
		t.Fatalf("the channel's lines are %+v", lines)
	}
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: lines[1].ID, Kind: "drop", Price: 107})
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update c1 {"right2":107}` {
		t.Errorf("a drop of the lower bound asked %q", calls)
	}
}

func TestTwoChartsOfOneSymbolDrawTheLine(t *testing.T) {
	ts, _ := lineShell(t, `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"}]}`,
		priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	if len(ts.slots) != 2 {
		t.Fatalf("%d charts", len(ts.slots))
	}
	for i, sl := range ts.slots {
		if lines := ts.alertLinesOf(sl); len(lines) != 1 || lines[0].ID != "a1" {
			t.Errorf("chart %d has the lines %+v", i, lines)
		}
	}
}

func TestASymbolChangeMovesTheLines(t *testing.T) {
	for _, synced := range []bool{false, true} {
		js := `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"},{"symbol":"BINANCE:BTCUSDT","tf":"4h"}]`
		if synced {
			js += `,"settings":{"syncSymbol":true}`
		}
		ts, _ := lineShell(t, js+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""), priceAlertJSON("e1", "BINANCE:ETHUSDT", 111, ""))
		ts.within(ts.cur(), func() { ts.setSymbol("BINANCE:ETHUSDT") })
		ts.w.Frame() // the one frame after the change
		want := []string{"e1", "a1"}
		if synced {
			want = []string{"e1", "e1"}
		}
		for i, sl := range ts.slots {
			if sl.shown.Symbol != map[string]string{"e1": "BINANCE:ETHUSDT", "a1": "BINANCE:BTCUSDT"}[want[i]] {
				t.Fatalf("synced %v: chart %d shows %s", synced, i, sl.shown.Symbol)
			}
			if got := ts.alertsOf().lines.set[sl.id]; len(got) != 1 || got[0].ID != want[i] {
				t.Errorf("synced %v: after the change chart %d was given the lines %+v, want %s's", synced, i, got, want[i])
			}
		}
	}
}

func TestOnlyActiveHidesStopped(t *testing.T) {
	stopped := strings.Replace(priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""), `"active":true`, `"active":false`, 1)
	ts, _ := lineShell(t, btcChart+`}`, stopped)
	if n := len(ts.alertLinesOf(ts.cur())); n != 0 {
		t.Fatalf("with Only active alerts on, a stopped alert draws %d lines", n)
	}
	patch(t, ts, "settings", `{"alerts":{"onlyActive":false}}`)
	ts.w.Frame()
	if lines := ts.alertLinesOf(ts.cur()); len(lines) != 1 || lines[0].Color.A == 0xff {
		t.Errorf("with it off the stopped alert's lines are %+v, want one, fainter than an active one's", lines)
	}
}

func TestLinesOffHidesThem(t *testing.T) {
	ts, _ := lineShell(t, btcChart+`,"settings":{"alerts":{"lines":false}}}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	if n := len(ts.alertLinesOf(ts.cur())); n != 0 {
		t.Errorf("with Alert lines off the chart has %d", n)
	}
	if _, ok := ts.chart.PriceLineBox(alertLinesOwner, "a1"); ok {
		t.Error("and one is on screen")
	}
}

func TestDraggingALineMovesTheAlert(t *testing.T) {
	ts, fa := lineShell(t, btcChart+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, `,"later":1`))
	box, ok := ts.chart.PriceLineBox(alertLinesOwner, "a1")
	if !ok {
		t.Fatal("the line isn't on the chart")
	}
	box = box.Add(ts.cur().rect.Min)
	x, y := float32(box.Min.X+box.Dx()/2), float32(box.Min.Y+box.Dy()/2)
	ts.w.Drag(x, y, x, y-60, 6)
	ts.w.Frame()
	ts.settleAlerts(t)
	calls := fa.said()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], `update a1 {"right":`) || strings.Contains(calls[0], ",") {
		t.Fatalf("the drop asked %q, want one PATCH of the price alone", calls)
	}
	v, _ := ts.alertsOf().alertByID("a1")
	price, _ := sideNumber(v.Conds[0].Right)
	if price <= 110 {
		t.Errorf("a drag upwards left the alert at %v", price)
	}
	if got := ts.alertLinesOf(ts.cur()); len(got) != 1 || got[0].Price != price {
		t.Errorf("the line is at %+v, the alert at %v", got, price)
	}
	// An alert whose conditions are a list has its price there.
	fa.put(`{"id":"l1","symbol":"BINANCE:BTCUSDT","left":"close","op":"crosses","right":108,"conditions":[{"left":"close","op":"crosses","right":108,"mine":true}],"active":true}`)
	ts.loadAlerts()
	ts.settleAlerts(t)
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "l1", Kind: "drop", Price: 109})
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update l1 {"conditions":[{"left":"close","op":"crosses","right":109,"mine":true}]}` {
		t.Errorf("the drop of a listed condition's line asked %q", calls)
	}
}

// The server fires and stops the alert while its line is dragged: the drop sends the price and nothing
// else, so the fire stays.
func TestADropDuringAFireKeepsTheFire(t *testing.T) {
	ts, fa := lineShell(t, btcChart+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	fa.mu.Lock()
	fa.list[0] = []byte(strings.NewReplacer(`"active":true`, `"active":false,"stopReason":"triggered"`, `"fired":0`, `"fired":1`).Replace(string(fa.list[0])))
	fa.mu.Unlock()
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "a1", Kind: "drop", Price: 112})
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update a1 {"right":112}` {
		t.Fatalf("the drop asked %q", calls)
	}
	v, _ := ts.alertsOf().alertByID("a1")
	if v.Fired != 1 || v.Active || v.Status != "triggered" {
		t.Errorf("after the drop the alert is %s", v.Raw)
	}
}

// A dropped price is written to the symbol's tick, as the chart writes its prices, not with a float's tail.
func TestADroppedPriceIsADecimal(t *testing.T) {
	fa := &alertsFake{}
	fa.put(priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(d *fakeData, c *Config) {
		c.Alerts = fa
		d.bars = slices.Clone(d.bars) // the bars are shared with the other tests
		for i := range d.bars {
			d.bars[i].Close += 0.1 // a tick of 0.1
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	ts.w.Frame()
	if dec := ts.chart.Decimals(); dec != 1 {
		t.Fatalf("the chart writes %d decimals", dec)
	}
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "a1", Kind: "drop", Price: 101.30000000000001})
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update a1 {"right":101.3}` {
		t.Fatalf("the drop asked %q", calls)
	}
}

// A refused drop puts the line back where the alert is.
func TestARefusedDropPutsTheLineBack(t *testing.T) {
	ts, fa := lineShell(t, btcChart+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	fa.fail = fmt.Errorf("No such alert")
	was := ts.alertsOf().lines.sets
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "a1", Kind: "drop", Price: 112.5})
	ts.settleAlerts(t)
	ts.settleAlerts(t)
	if ts.alertsOf().lines.sets == was {
		t.Error("the chart wasn't given the lines again after the refusal")
	}
}

// An alert isn't the chart's: dragging its line adds nothing to undo (P until TradingView's is checked).
func TestAnAlertDragIsNotAnUndoEntry(t *testing.T) {
	ts, _ := lineShell(t, btcChart+`}`, priceAlertJSON("a1", "BINANCE:BTCUSDT", 110, ""))
	ts.w.Press("L", key.ModAlt) // the chart's last change: the log scale
	ts.w.Frame()
	before := ts.undoLabel()
	if before == "" {
		t.Fatal("the scale change left nothing to undo")
	}
	ts.alertLineEvent(chart.PriceLineEvent{Owner: alertLinesOwner, ID: "a1", Kind: "drop", Price: 112.5})
	ts.settleAlerts(t)
	if got := ts.undoLabel(); got != before {
		t.Errorf("after the drag undo is %q, want still %q", got, before)
	}
}
