package alerts_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/alerts"
	"tradecraft/internal/backtest"
	"tradecraft/internal/series"
	"tradecraft/internal/store"
)

// daily is a bar a day at each close, the last one today's.
func daily(closes ...float64) []series.Candle {
	out := make([]series.Candle, len(closes))
	for i, c := range closes {
		out[i] = series.Candle{Time: 1700000000 + int64(i)*86400, Open: c, High: c, Low: c, Close: c, Volume: 1}
	}
	return out
}

// on has m's every symbol give bars.
func on(m *alerts.Manager, bars []series.Candle) {
	m.Candles = func(context.Context, string, string, int) ([]series.Candle, error) { return bars, nil }
}

// fires is whether the alert in body fires on bars.
func fires(t *testing.T, bars []series.Candle, body string) bool {
	t.Helper()
	m := setup(t)
	on(m, bars)
	a := add(t, m, body)
	evaluate(t, m)
	if e := backtest.Prop(m.List()[0], "error"); e != backtest.Undefined {
		t.Errorf("%s: error %v", body, e)
	}
	return len(firedFor(m, a)) > 0
}

// crossFires is whether the price alert in body, which goes from one price to the next, fires on the last of
// bars: it is checked first with the bar before as the forming one, as a price alert sees the price before.
func crossFires(t *testing.T, bars []series.Candle, body string) bool {
	t.Helper()
	for range 3 { // a check needs three bars
		b := bars[0]
		b.Time -= 86400
		bars = append([]series.Candle{b}, bars...)
	}
	m := setup(t)
	on(m, bars[:len(bars)-1])
	a := add(t, m, body)
	evaluate(t, m)
	if len(firedFor(m, a)) > 0 {
		t.Fatalf("%s: fired on its first price", body)
	}
	on(m, bars)
	evaluate(t, m)
	if e := backtest.Prop(m.List()[0], "error"); e != backtest.Undefined {
		t.Errorf("%s: error %v", body, e)
	}
	return len(firedFor(m, a)) > 0
}

func TestOldAlertsReadAsBefore(t *testing.T) {
	m := setup(t)
	a, _ := os.ReadFile("testdata/alerts-today.json")
	l, _ := os.ReadFile("testdata/alert-log-today.json")
	os.WriteFile(store.Path("alerts"), a, 0o600)
	os.WriteFile(store.Path("alert-log"), l, 0o600)
	m.Load()
	on(m, daily(1, 1, 1)) // the watchlist has no symbols here, and the other alert is stopped: nothing fires
	evaluate(t, m)
	if b, _ := os.ReadFile(store.Path("alerts")); string(b) != string(a) {
		t.Errorf("alerts.json changed:\n%s", b)
	}
	if b, _ := os.ReadFile(store.Path("alert-log")); string(b) != string(l) {
		t.Errorf("alert-log.json changed:\n%s", b)
	}
}

func TestEnteringChannel(t *testing.T) {
	ch := `"left":"close","op":"enteringChannel","right":100,"right2":110`
	if !crossFires(t, daily(120, 115, 105), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("from above 110 into 100 to 110: no fire")
	}
	if !crossFires(t, daily(90, 95, 101), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("from below 100 into it: no fire")
	}
	if crossFires(t, daily(100, 105, 106), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("inside to inside fired")
	}
	if !crossFires(t, daily(90, 120, 105), `{"symbol":"X","tf":"1D","left":"close","op":"enteringChannel","right":110,"right2":100}`) {
		t.Error("the bounds in either order")
	}
}

func TestExitingChannel(t *testing.T) {
	ch := `"left":"close","op":"exitingChannel","right":100,"right2":110`
	if !crossFires(t, daily(105, 105, 111), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("inside to above: no fire")
	}
	if !crossFires(t, daily(105, 105, 99), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("inside to below: no fire")
	}
	if crossFires(t, daily(120, 121, 122), `{"symbol":"X","tf":"1D",`+ch+`}`) {
		t.Error("outside to outside fired")
	}
}

func TestInsideAndOutsideChannel(t *testing.T) {
	in := `"left":"close","op":"insideChannel","right":100,"right2":110`
	out := `"left":"close","op":"outsideChannel","right":100,"right2":110`
	if !fires(t, daily(105, 105, 105), `{"symbol":"X","tf":"1D",`+in+`}`) || fires(t, daily(105, 105, 111), `{"symbol":"X","tf":"1D",`+in+`}`) {
		t.Error("inside")
	}
	if !fires(t, daily(105, 105, 111), `{"symbol":"X","tf":"1D",`+out+`}`) || fires(t, daily(105, 105, 100), `{"symbol":"X","tf":"1D",`+out+`}`) {
		t.Error("outside: 100 is on the channel's edge, which is inside")
	}
}

func TestMovingUpByAValueWithinBars(t *testing.T) {
	if !fires(t, daily(100, 102, 104, 106), `{"symbol":"X","tf":"1D","left":"close","op":"movingUp","right":5,"bars":3}`) {
		t.Error("100 to 106 within 3 bars, by 5: no fire")
	}
	if fires(t, daily(100, 102, 104, 106), `{"symbol":"X","tf":"1D","left":"close","op":"movingUp","right":7,"bars":3}`) {
		t.Error("by 7 fired on a move of 6")
	}
	if fires(t, daily(100, 106, 106, 106, 106), `{"symbol":"X","tf":"1D","left":"close","op":"movingUp","right":5,"bars":2}`) {
		t.Error("a move older than the window fired")
	}
}

func TestMovingDownPct(t *testing.T) {
	if !fires(t, daily(100, 98, 95), `{"symbol":"X","tf":"1D","left":"close","op":"movingDownPct","right":4,"bars":2}`) {
		t.Error("100 to 95 within 2 bars, by 4 %: no fire")
	}
	if fires(t, daily(100, 98, 95), `{"symbol":"X","tf":"1D","left":"close","op":"movingDownPct","right":6,"bars":2}`) {
		t.Error("by 6 % fired on a fall of 5 %")
	}
	if !fires(t, daily(100, 98, 97), `{"symbol":"X","tf":"1D","left":"close","op":"movingDown","right":3,"bars":2}`) {
		t.Error("moving down by a value")
	}
	if !fires(t, daily(100, 102, 103), `{"symbol":"X","tf":"1D","left":"close","op":"movingUpPct","right":3,"bars":2}`) {
		t.Error("moving up by a percentage")
	}
}

func TestOncePerMinute(t *testing.T) {
	m := setup(t)
	now := time.Date(2027, 1, 4, 10, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return now }
	a := add(t, m, `{"symbol":"X","tf":"1m","left":"close","op":">","right":1,"trigger":"oncePerMinute"}`)
	evaluate(t, m)
	now = now.Add(30 * time.Second)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 1 {
		t.Errorf("two crossings 30 s apart fired %d times", n)
	}
	now = now.Add(31 * time.Second)
	evaluate(t, m)
	if n := len(firedFor(m, a)); n != 2 {
		t.Errorf("61 s after the first: %d fires", n)
	}
	if m.ActiveCount() != 1 {
		t.Error("once per minute stays on")
	}
}

func refused(t *testing.T, m *alerts.Manager, body, want string) {
	t.Helper()
	_, err := m.Add(obj(t, body))
	var ae *alerts.Error
	if !errors.As(err, &ae) || ae.Status != 400 || !strings.Contains(ae.Msg, want) {
		t.Errorf("%s: %v, want a 400 saying %q", body, err, want)
	}
}

func TestPriceAlertsTakeTwoTriggers(t *testing.T) {
	m := setup(t)
	price := `"symbol":"X","tf":"1h","left":"close","op":"crossesAbove","right":100`
	add(t, m, `{`+price+`,"trigger":"once"}`)
	add(t, m, `{`+price+`,"trigger":"oncePerMinute"}`)
	refused(t, m, `{`+price+`,"trigger":"oncePerBar"}`, "A price alert fires Only Once or Every Time")
	refused(t, m, `{`+price+`,"trigger":"oncePerBarClose"}`, "A price alert fires Only Once or Every Time")
	rsi := `"symbol":"X","tf":"1h","left":"rsi","op":">","right":70,"indicators":{"rsi":{"id":"rsi"}}`
	for _, tr := range []string{"once", "oncePerBar", "oncePerBarClose", "oncePerMinute"} {
		add(t, m, `{`+rsi+`,"trigger":"`+tr+`"}`)
	}
	if !alerts.IntervalDependent(obj(t, `{`+rsi+`}`)) || alerts.IntervalDependent(obj(t, `{`+price+`}`)) {
		t.Error("IntervalDependent")
	}
	if !alerts.IntervalDependent(obj(t, `{"symbol":"X","left":"high","op":">","right":1}`)) {
		t.Error("a field other than close isn't the price")
	}
	// An alert saved before has the trigger it has: a PATCH of something else keeps it.
	old := add(t, m, `{`+rsi+`,"trigger":"oncePerBar"}`)
	if _, err := m.Update(id(old), obj(t, `{"left":"close","right":100,"op":">","indicators":{}}`)); err != nil {
		t.Errorf("a PATCH that leaves the trigger: %v", err)
	}
}

func TestUpToFiveConditionsAllMustHold(t *testing.T) {
	five := `"conditions":[{"left":"close","op":">","right":1},{"left":"close","op":">","right":2},{"left":"close","op":">","right":3},{"left":"close","op":">","right":4},{"left":"close","op":">","right":5}]`
	if !fires(t, daily(10, 10, 10), `{"symbol":"X","tf":"1D",`+five+`}`) {
		t.Error("all five hold: no fire")
	}
	if fires(t, daily(10, 10, 4.5), `{"symbol":"X","tf":"1D",`+five+`}`) {
		t.Error("one of five is false: fired")
	}
	m := setup(t)
	refused(t, m, `{"symbol":"X","conditions":[{"left":"close","op":">","right":1},{"left":"close","op":">","right":1},{"left":"close","op":">","right":1},{"left":"close","op":">","right":1},{"left":"close","op":">","right":1},{"left":"close","op":">","right":1}]}`, "up to 5 conditions")
	// A saved alert with Any keeps it.
	os.WriteFile(store.Path("alerts"), []byte(`[{"id":"any","symbol":"X","tf":"1D","conditions":[{"left":"close","op":">","right":1000},{"left":"close","op":">","right":1}],"match":"any","indicators":{},"trigger":"once","webhook":"","message":"","active":true,"createdAt":"2026-12-01T00:00:00.000Z","lastBar":null,"fired":0}]`), 0o600)
	m.Load()
	evaluate(t, m)
	if len(m.History()) != 1 {
		t.Error("a saved Any alert didn't fire on one condition of two")
	}
}

func TestDescribeUsesTradingViewsWords(t *testing.T) {
	for body, want := range map[string]string{
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"crossesAbove","right":100000}`:                               "BTCUSDT 1h: close Crossing Up 100000",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"crossesBelow","right":1}`:                                    "BTCUSDT 1h: close Crossing Down 1",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"crosses","right":1}`:                                         "BTCUSDT 1h: close Crossing 1",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":">","right":1}`:                                               "BTCUSDT 1h: close Greater Than 1",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"<","right":1}`:                                               "BTCUSDT 1h: close Less Than 1",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"enteringChannel","right":1,"right2":2}`:                      "BTCUSDT 1h: close Entering Channel 1 and 2",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"movingUpPct","right":3,"bars":5}`:                            "BTCUSDT 1h: close Moving Up % 3 within 5 bars",
		`{"symbol":"BTCUSDT","tf":"1h","left":"close","op":"crossesAbove","right":{"symbol":"US:MSFT","field":"close"}}`: "BTCUSDT 1h: close Crossing Up US:MSFT close",
	} {
		if d := alerts.Describe(obj(t, body), "BTCUSDT"); d != want {
			t.Errorf("%s: %q, want %q", body, d, want)
		}
	}
}
