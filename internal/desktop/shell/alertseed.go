package shell

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"tradecraft/internal/desktop/indicators"

	"tradecraft/internal/state"
)

// alertSeed is what an entry point knows of the alert it asks for: the dialog opens filled in from it, and
// writes nothing until Create.
type alertSeed struct {
	Symbol, TF string
	// Left and Right are the condition's sides as the engine reads them: "close", "ema_21.value" (with the
	// study in Indicators), {"line": {…}, "drawing": "<id>"}, {"symbol": "…", "field": "close"},
	// {"financial": "…", "period": "…"}. A nil Right is Price.
	Left, Right json.RawMessage
	Op          string  // the engine's operator; "" is the dialog's first
	Price       float64 // the right side of a price alert
	// Indicators is the alert's indicators object, by the key Left or Right names: {"ema_21": {"id": "ema",
	// "params": {…}}}, as today's browser version writes it.
	Indicators json.RawMessage
	Drawing    string // a drawing's id
	Study      string // a study's uid
	Compare    string // a compare symbol
	Watchlist  string
	// Earnings is "eps" or "revenue": the earnings alert's form, seeded from the chart's Earnings mark
	// (overview, decision 22; from TradingView's help pages, section 34.3). PR 15 fills it.
	Earnings string
}

// seedOp is the operator a seed starts with: Crossing (P until TM2: TradingView's dialog wasn't opened).
const seedOp = "crosses"

// roundTo is v with dec decimals.
func roundTo(v float64, dec int) float64 {
	p := math.Pow(10, float64(dec))
	return math.Round(v*p) / p
}

// seedBase is the seed of an alert on sl's chart: its symbol and interval, and the symbol's price on the left.
func seedBase(sl *slot) alertSeed {
	return alertSeed{Symbol: sl.shown.Symbol, TF: sl.shown.TF, Left: json.RawMessage(`"close"`), Op: seedOp}
}

// seedFromChart is a price alert on sl's symbol at price, on the price scale's tick: the chart's menu, its
// plus button, the header's button and ⌥A.
func (s *Shell) seedFromChart(sl *slot, price float64) alertSeed {
	sd := seedBase(sl)
	sd.Price = roundTo(price, sl.chart.Decimals())
	return sd
}

// alertDrawings is the drawings that take an alert, with how far their line is extended: TradingView's
// Trendline, Ray, Extended line, Horizontal line, Horizontal ray and Parallel channel (help), which are
// the ones today's browser version takes (web/js/app.js, lineOperandFor). A channel's alert is on its first line.
var alertDrawings = map[string]string{"trend": "none", "ray": "right", "extended": "both", "hline": "", "hray": "right", "channel": "none"}

// drawingOf is the drawing with the id that sl's chart shows, wherever it is kept: with the chart, the
// layout or the symbol (readDrawings).
func (s *Shell) drawingOf(sl *slot, id string) (d state.Drawing, ok bool) {
	s.cfg.State.View(func(st *state.State) {
		list, _, _ := s.readDrawings(st, sl.shown.Pane, sl.shown.Symbol)
		for _, x := range list {
			if x.ID != nil && *x.ID == id {
				d, ok = x, true
				return
			}
		}
	})
	return d, ok
}

// drawingTakesAlert is whether the drawing with the id can carry an alert.
func (s *Shell) drawingTakesAlert(sl *slot, id string) bool {
	return s.seedFromDrawing(sl, id).Drawing != ""
}

// jsNum is f as JSON writes a number.
func jsNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// seedFromDrawing is an alert on the symbol's price crossing the drawing: a Horizontal line as its price,
// a line as the operand today's browser version writes, with the drawing's id, by which the engine
// follows the drawing when it is moved. A drawing that takes no alert gives a seed without a Drawing.
func (s *Shell) seedFromDrawing(sl *slot, id string) alertSeed {
	d, ok := s.drawingOf(sl, id)
	if !ok || d.Type == nil {
		return alertSeed{}
	}
	extend, takes := alertDrawings[*d.Type]
	var pts [][2]float64
	for _, p := range d.Points {
		if p.Time != nil && p.Price != nil {
			pts = append(pts, [2]float64{*p.Time, *p.Price})
		}
	}
	if !takes || len(pts) == 0 {
		return alertSeed{}
	}
	sd := seedBase(sl)
	sd.Drawing = id
	a := pts[0]
	switch {
	case *d.Type == "hline":
		// Eight digits, as the browser's Number(price.toPrecision(8)).
		sd.Price, _ = strconv.ParseFloat(strconv.FormatFloat(a[1], 'g', 8, 64), 64)
		return sd
	case *d.Type == "hray":
		pts = [][2]float64{a, {a[0] + 1, a[1]}}
	case len(pts) < 2:
		return alertSeed{}
	}
	b := pts[1]
	idJSON, _ := json.Marshal(id)
	sd.Right = json.RawMessage(`{"line":{"t1":` + jsNum(a[0]) + `,"p1":` + jsNum(a[1]) + `,"t2":` + jsNum(b[0]) + `,"p2":` + jsNum(b[1]) +
		`,"extend":"` + extend + `"},"drawing":` + string(idJSON) + `}`)
	return sd
}

// indicatorKey is the key an alert's indicators object has a study under, as today's browser version
// makes it: the id and the params' values, with what isn't a letter, a digit or "_" as "_".
func indicatorKey(id string, params json.RawMessage) string {
	key := id + "_"
	p := parseObj(params)
	vals := make([]string, 0, len(p.keys))
	for _, k := range p.keys {
		var str string
		if json.Unmarshal(p.vals[k], &str) != nil {
			str = string(compactJSON(p.vals[k]))
		}
		vals = append(vals, str)
	}
	return notKeyChar.ReplaceAllString(key+strings.Join(vals, "_"), "_")
}

// studyOperand is output out of the study ind as an alert's side, and the alert's indicators object for it.
func studyOperand(ind state.Indicator, out string) (side, indicators json.RawMessage) {
	if ind.ID == nil {
		return nil, nil
	}
	params := ind.Params
	if isNull(params) {
		params = json.RawMessage(`{}`)
	}
	key := indicatorKey(*ind.ID, params)
	side, _ = json.Marshal(key + "." + out)
	idJSON, _ := json.Marshal(*ind.ID)
	keyJSON, _ := json.Marshal(key)
	indicators = json.RawMessage(`{` + string(keyJSON) + `:{"id":` + string(idJSON) + `,"params":` + string(compactJSON(params)) + `}}`)
	return side, indicators
}

// studyOf is the study with the uid on sl's chart.
func studyOf(sl *slot, uid string) (state.Indicator, bool) {
	for _, ind := range sl.shown.Indicators {
		if ind.UID != nil && *ind.UID == uid {
			return ind, true
		}
	}
	return state.Indicator{}, false
}

// seedFromStudy is an alert on the first output of the study with the uid crossing the symbol's price (P
// until TM2). A study the chart doesn't have, or whose outputs aren't known, gives the chart's seed alone.
func (s *Shell) seedFromStudy(sl *slot, uid string) alertSeed {
	sd := seedBase(sl)
	ind, ok := studyOf(sl, uid)
	if !ok || ind.ID == nil {
		return sd
	}
	def, ok := s.indicatorDef(*ind.ID)
	if _, kind := studyKindOf(*ind.ID); !ok || kind || len(def.Outputs) == 0 { // a financial figure isn't the alerts' to compute
		return sd
	}
	sd.Study = uid
	// The first plot as the chart shows them, which is tradingview.com's: an alert on Bollinger Bands starts
	// on Basis (49.10).
	sd.Left, sd.Indicators = studyOperand(ind, indicators.Shown(def).Outputs[0].Key)
	sd.Right = json.RawMessage(`"close"`)
	return sd
}

// seedFromCompare is an alert on the compare symbol's close crossing a value, checked on sl's symbol's bars
// and interval (stage 3's "Alerts on a compare symbol").
func (s *Shell) seedFromCompare(sl *slot, sym string) alertSeed {
	sd := seedBase(sl)
	sd.Compare = sym
	symJSON, _ := json.Marshal(sym)
	sd.Left = json.RawMessage(`{"symbol":` + string(symJSON) + `,"field":"close"}`)
	if price, ok := s.prices[sym]; ok {
		sd.Price = price
	}
	return sd
}

// seedFromWatchlist is an alert on every symbol of the list, on the active chart's interval.
func (s *Shell) seedFromWatchlist(list string) alertSeed {
	sd := seedBase(s.cur())
	sd.Symbol, sd.Watchlist = "", list
	return sd
}

// seedFromEarnings is the earnings alert on sl's symbol for figure, "eps" or "revenue" ("eps" for anything
// else): the form the chart's Earnings mark opens (overview, decision 22; from TradingView's help pages,
// measurements 34.3). It has the symbol and the figure and no financial operand: the dialog's earnings
// form makes the condition.
func (s *Shell) seedFromEarnings(sl *slot, figure string) alertSeed {
	sd := seedBase(sl)
	sd.Earnings = "eps"
	if figure == "revenue" {
		sd.Earnings = figure
	}
	return sd
}
