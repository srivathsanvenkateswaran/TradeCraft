package shell

import (
	"encoding/json"
	"testing"
)

const seedState = `{"symbol":"BINANCE:BTCUSDT","tf":"1h","watchlists":{"Main":["BINANCE:BTCUSDT","BINANCE:ETHUSDT"]},"activeWatchlist":"Main",
	"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"id":"ema","params":{"length":21},"uid":"u1"},{"id":"macd","uid":"u2"}],"compares":["NASDAQ:MSFT"]}],
	"drawings":{"BINANCE:BTCUSDT":[
		{"id":"t1","type":"trend","points":[{"time":1700000000,"price":98.5},{"time":1700086400,"price":101}]},
		{"id":"r1","type":"ray","points":[{"time":1700000000,"price":98.5},{"time":1700086400,"price":101}]},
		{"id":"x1","type":"extended","points":[{"time":1700000000,"price":98.5},{"time":1700086400,"price":101}]},
		{"id":"h1","type":"hline","points":[{"time":1700000000,"price":123.456789012}]},
		{"id":"j1","type":"hray","points":[{"time":1700000000,"price":99}]},
		{"id":"c1","type":"channel","points":[{"time":1700000000,"price":98.5},{"time":1700086400,"price":101},{"time":1700000000,"price":90}]},
		{"id":"w1","type":"text","points":[{"time":1700000000,"price":98.5}],"text":"hi"}]}}`

func seedShell(t *testing.T) *testShell {
	t.Helper()
	return alertShell(t, seedState, &alertsFake{})
}

// From the chart: the symbol's price crossing the clicked price, on the scale's tick (P until TM2).
func TestSeedFromChartIsCrossingThePrice(t *testing.T) {
	ts := seedShell(t)
	sd := ts.seedFromChart(ts.cur(), 101.23456789)
	if sd.Symbol != "BINANCE:BTCUSDT" || sd.TF != "1h" || string(sd.Left) != `"close"` || sd.Op != "crosses" {
		t.Errorf("the seed is %+v", sd)
	}
	dec := ts.chart.Decimals()
	if want := roundTo(101.23456789, dec); sd.Price != want || dec > 6 {
		t.Errorf("the price is %v, want %v (%d decimals)", sd.Price, want, dec)
	}
}

// A Trendline's operand is the line as today's browser writes it, with the drawing's id for the server to
// follow it by.
func TestSeedFromATrendline(t *testing.T) {
	ts := seedShell(t)
	for id, extend := range map[string]string{"t1": "none", "r1": "right", "x1": "both", "c1": "none"} {
		sd := ts.seedFromDrawing(ts.cur(), id)
		want := `{"line":{"t1":1700000000,"p1":98.5,"t2":1700086400,"p2":101,"extend":"` + extend + `"},"drawing":"` + id + `"}`
		if string(sd.Right) != want || sd.Drawing != id || string(sd.Left) != `"close"` || sd.Op != "crosses" || sd.Symbol != "BINANCE:BTCUSDT" {
			t.Errorf("%s seeds %+v with %s, want %s", id, sd, sd.Right, want)
		}
	}
	if sd := ts.seedFromDrawing(ts.cur(), "j1"); string(sd.Right) != `{"line":{"t1":1700000000,"p1":99,"t2":1700000001,"p2":99,"extend":"right"},"drawing":"j1"}` {
		t.Errorf("a horizontal ray seeds %s", sd.Right)
	}
	for _, id := range []string{"w1", "gone"} {
		if sd := ts.seedFromDrawing(ts.cur(), id); sd.Drawing != "" || sd.Right != nil {
			t.Errorf("%s, which takes no alert, seeds %+v", id, sd)
		}
	}
	if !ts.drawingTakesAlert(ts.cur(), "t1") || ts.drawingTakesAlert(ts.cur(), "w1") {
		t.Error("a Trendline takes an alert and a Text doesn't")
	}
}

// A Horizontal line is its price: a price alert, with the browser's eight digits.
func TestSeedFromAHorizontalLineIsItsPrice(t *testing.T) {
	ts := seedShell(t)
	sd := ts.seedFromDrawing(ts.cur(), "h1")
	if sd.Price != 123.45679 || sd.Right != nil || sd.Drawing != "h1" || sd.Op != "crosses" {
		t.Errorf("the seed is %+v", sd)
	}
}

// A study's seed is its first output, with the study among the alert's indicators.
func TestSeedFromAStudyIsItsFirstOutput(t *testing.T) {
	ts := seedShell(t)
	sd := ts.seedFromStudy(ts.cur(), "u1")
	if sd.Study != "u1" || sd.Symbol != "BINANCE:BTCUSDT" || sd.TF != "1h" {
		t.Fatalf("the seed is %+v", sd)
	}
	var inds map[string]struct {
		ID     string         `json:"id"`
		Params map[string]any `json:"params"`
	}
	if err := json.Unmarshal(sd.Indicators, &inds); err != nil || len(inds) != 1 {
		t.Fatalf("the indicators are %s: %v", sd.Indicators, err)
	}
	for key, ind := range inds {
		def, _ := ts.indicatorDef("ema")
		out := def.Outputs[0].Key
		if ind.ID != "ema" || ind.Params["length"] != 21.0 || string(sd.Left) != `"`+key+"."+out+`"` {
			t.Errorf("the left side is %s for %q: %+v", sd.Left, key, ind)
		}
	}
	if string(sd.Right) != `"close"` || sd.Op != "crosses" {
		t.Errorf("the right side is %s %s", sd.Op, sd.Right)
	}
}

func TestSeedFromACompare(t *testing.T) {
	ts := seedShell(t)
	sd := ts.seedFromCompare(ts.cur(), "NASDAQ:MSFT")
	if string(sd.Left) != `{"symbol":"NASDAQ:MSFT","field":"close"}` || sd.Compare != "NASDAQ:MSFT" || sd.Symbol != "BINANCE:BTCUSDT" || sd.TF != "1h" {
		t.Errorf("the seed is %+v with %s", sd, sd.Left)
	}
}

func TestSeedFromAWatchlist(t *testing.T) {
	ts := seedShell(t)
	sd := ts.seedFromWatchlist("Main")
	if sd.Watchlist != "Main" || sd.Symbol != "" || string(sd.Left) != `"close"` || sd.TF != "1h" {
		t.Errorf("the seed is %+v", sd)
	}
}
