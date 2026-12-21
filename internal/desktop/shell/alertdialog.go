package shell

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
	"tradecraft/internal/sessions"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// The Create alert dialog, in tradingview.com's layout of 2026-12-17 (measurements 49.5 and 49.11, read signed
// in): a card 480 wide without tabs, the rows' names in a column of 132, the condition's controls, a line, and
// under it Trigger, Expiration, Message and Notifications as texts that open a menu or a view of their own.
// The names are TradingView's (the operators, "Once only", "Every time", the expiry's choices, "Alert name",
// "Webhook URL"); the sentences under them are ours. What it sends is the engine's alert (internal/alerts).
//
// What TradingView's has and this doesn't: the symbol's logo and its menu in the head and the button for a
// watchlist alert, the operators' and triggers' icons, "Send email" and the notification schedule, which the
// engine has nothing to honour with, and the "AI alerts" popover before the dialog.
//
// Opening it writes nothing. Create is one Add. Save is one Update of the keys whose controls were
// changed: the form is built once when the dialog opens and again at Save, and what differs is the patch,
// so a value the form writes another way than the alert has it isn't sent back. An alert that is open-ended
// stays so until another expiry is picked.

// The dialog's sizes, in dp (49.11).
const (
	alertDialogWidth = 480 // the card
	alertLabelCol    = 132 // a row's label; its controls have the rest
	alertHead        = 70  // the head: the title's line of 28 from 20.5, the buttons of 34 from 19
	alertFirst       = 86  // the first control's top, from the card's
	alertLineGap     = 8   // between two lines of controls
	alertControl     = 34  // a control's height, the kit's Regular
	alertAddGap      = 16  // over and under "Add condition", a line of 18
	alertTextStep    = 30  // from one of the rows under the line to the next; its text's line is 18
	alertTextPad     = 22  // from the line to the first row's text, and under the last
	alertMessageBox  = 200 // the message's box
	alertCheckStep   = 68  // from one notification to the next: the checkbox, 8, its sentence, 24
	alertDays        = 30  // a new alert expires this many days on
)

// The views of the dialog: its rows, and the two that the Message and the Notifications rows open.
const (
	alertViewMain = iota
	alertViewMessage
	alertViewNotify
)

// alertChoice is an option of a select with the engine's id.
type alertChoice struct{ ID, Name string }

// alertOps is TradingView's operators in the order of its dialog (help, P until TM2), by the engine's ids.
var alertOps = []alertChoice{
	{"crosses", "Crossing"}, {"crossesAbove", "Crossing Up"}, {"crossesBelow", "Crossing Down"},
	{">", "Greater Than"}, {"<", "Less Than"},
	{"enteringChannel", "Entering Channel"}, {"exitingChannel", "Exiting Channel"},
	{"insideChannel", "Inside Channel"}, {"outsideChannel", "Outside Channel"},
	{"movingUp", "Moving Up"}, {"movingDown", "Moving Down"}, {"movingUpPct", "Moving Up %"}, {"movingDownPct", "Moving Down %"},
}

// keptOps are the engine's operators the dialog doesn't offer: an alert that has one keeps it and shows it.
var keptOps = []alertChoice{{">=", "Greater Than Or Equal To"}, {"<=", "Less Than Or Equal To"}}

func channelOp(id string) bool { return strings.HasSuffix(id, "Channel") }
func movingOp(id string) bool  { return strings.HasPrefix(id, "moving") }

// The triggers, by the engine's ids: a price alert's two, and the four of an alert that goes by an
// interval (overview, decision 7). Every time and Once per minute are the engine's oncePerMinute. The names
// are tradingview.com's, in its sentence case (49.5); the line under each is ours.
var (
	priceTriggers    = []alertChoice{{"once", "Once only"}, {"oncePerMinute", "Every time"}}
	intervalTriggers = []alertChoice{{"once", "Once only"}, {"oncePerBar", "Once per bar"}, {"oncePerBarClose", "Once per bar close"}, {"oncePerMinute", "Once per minute"}}
	triggerNotes     = map[string]string{
		"Once only":          "Fires once, then stops",
		"Every time":         "Fires each minute the condition holds",
		"Once per bar":       "Fires at most once in each bar",
		"Once per bar close": "Fires when a bar closes with it met",
		"Once per minute":    "Fires at most once a minute",
	}
)

// alertIntervals are the intervals an alert can go by: the interval menu's, without the seconds, which are
// stage 8's.
var alertIntervals = []string{"1m", "3m", "5m", "15m", "30m", "45m", "1h", "2h", "3h", "4h", "1D", "1W", "1M"}

// alertValuation is the eleven valuation metrics an alert's side can be, by the engine's ids (overview,
// decision 22; from TradingView's help pages, section 34.3): stocks only. Statement lines, EPS and revenue
// aren't among them.
var alertValuation = []struct{ id, name string }{
	{"market_cap", "Market cap"}, {"price_earnings", "P/E"}, {"price_earnings_growth", "PEG"}, {"price_book", "P/B"},
	{"price_tangible_book", "Price to tangible book"}, {"price_sales", "P/S"}, {"price_cash_flow", "Price to cash flow"},
	{"price_free_cash_flow", "Price to free cash flow"}, {"dividend_yield", "Dividend yield %"},
	{"buyback_yield", "Buyback yield %"}, {"earnings_yield", "Earnings yield %"},
}

// alertPeriods are a financial figure's periods; the first is what a new one has (P).
var alertPeriods = []string{"TTM", "FQ", "FY"}

// The earnings alert's form (from TradingView's help pages, section 34.3), by the engine's ids.
var (
	earningsFigures = []alertChoice{{"eps", "EPS"}, {"revenue", "Revenue"}}
	earningsWhens   = []alertChoice{{"published", "Published"}, {"beats", "Beats estimates by"}, {"misses", "Misses estimates by"}, {"greater", "Greater than"}, {"less", "Less than"}}
)

// The expiry's choices, tradingview.com's six (49.5) and the earnings alert's Next report (34.3).
const (
	expiryOpen     = "open"
	expiryNext     = "next"
	expirySession  = "session"
	expirySession2 = "session2"
	expiryWeek     = "week"
	expiryMonth    = "month"
	expiryCustom   = "custom"
)

// alertExpiry is a choice of the expiry's menu: At is its moment, zero for one without a date, and Note what
// the menu writes at its right.
type alertExpiry struct {
	ID, Name, Note string
	At             time.Time
}

// alertPlaceholders is what a message may hold for the engine to fill in at a fire.
var alertPlaceholders = []string{"{{ticker}}", "{{close}}", "{{time}}"}

// alertSource is something a condition's side can be.
type alertSource struct {
	Name string
	// Kind is "price", "study", "compare", "financial", "drawing", "value" (a number typed beside it) or
	// "saved" (a side of the alert being edited that the chart doesn't offer, kept as it is).
	Kind       string
	Side       json.RawMessage // nil for "value"
	Indicators json.RawMessage // a study's entry of the alert's indicators object
	// Last is a study output's value on the chart's newest bar, when it has one: what the value box takes
	// when the output becomes the condition's left side.
	Last      float64
	HasLast   bool
	Precision int // decimals the chart's legend gives the value; 0 is the price's
}

// condForm is one condition's controls.
type condForm struct {
	lefts, rights    []alertSource
	ops              []alertChoice
	left, op, right  kit.Select
	period           kit.Select
	value, value2    kit.TextField
	bars             kit.TextField
	was              rawObj          // the condition as the alert being edited has it
	wasRight, wasR2  json.RawMessage // its numbers as it writes them, which a field that says the same sends back
	show, remove     kit.Button      // its button among several conditions, and the × beside it
	wasBars, isSaved bool
}

// alertDialog is the form.
type alertDialog struct {
	open   bool
	opened time.Time
	// clockNow is the shell's clock, for now.
	clockNow func() time.Time
	// slot is the chart it was opened for, which it keeps until it closes; nil from a watchlist and from the
	// Alerts page's rows.
	slot      *slot
	editID    string // the alert being edited, "" for a new one
	was       rawObj // that alert
	base      json.RawMessage
	symbol    string
	watchlist string
	tf        string
	dec       int     // the decimals a price is written with
	price     float64 // the symbol's price the dialog opened with, the value box's for the price on the left
	match     string  // "any" on an alert that has it
	listForm  bool    // the alert has a conditions list, as one with several conditions has
	earnings  bool
	metrics   []alertSource // the valuation figures, once the market answered for a stock

	dialog kit.Dialog
	title  string // "Create alert on" or "Edit alert on"
	// subject is what the title names after that: the symbol's ticker, or the watchlist.
	subject string
	okWord  string // the main view's button: Create or Save
	view    int    // alertViewMain, or the view a row opened
	// back and shut are the head's buttons: a view's way back, and the dialog's close button.
	back, shut kit.Area

	conds   []condForm
	cur     int // the condition whose controls show
	add     kit.Area
	addSize image.Point

	figure, when kit.Select // the earnings form
	amount       kit.TextField
	lastReport   string

	// The rows under the line: a text and a chevron that open a menu (the trigger, the interval, the expiry)
	// or a view (the message, the notifications).
	trigger, interval, expiry alertTextRow
	messageRow, notifyRow     alertTextRow
	trigID                    string
	tfs                       []string // the interval menu's, as the engine has them
	tfAt                      int

	expKind string // expiryOpen, expiryNext, or expiryCustom for a date
	// expPick is the menu's choice the date came from, which the menu marks: expiryWeek after "1 week",
	// expiryCustom for a date that was typed, saved, or is the one a new alert starts with.
	expPick string
	// expMenu is the choices the expiry's menu was opened with.
	expMenu []alertExpiry
	// wasExpires is the expiry the alert being edited has, which may be past: only another one is refused.
	wasExpires time.Time
	date       time.Time // the expiry's moment with a date; zero for none
	// custom is the popup that "Custom date" opens: a date and a time to type, a calendar, and a button that
	// sets them.
	custom      kit.Popup
	customBack  kit.Area
	customSet   kit.Area
	dateField   kit.TextField // YYYY-MM-DD
	clock       kit.TextField // its time of day, HH:MM
	cal         kit.Calendar
	pending     time.Time // the day the popup has
	name        kit.TextField
	message     kit.TextField
	placeholder kit.Select
	wasNotify   rawObj
	wasName     string // what the Message view opened with, which its Cancel puts back
	wasMessage  string
	wasChannels alertChannels // and the Notifications view

	app, toast, hook, sound, plain kit.Checkbox
	soundSel                       kit.Select
	secs                           kit.TextField
	webhook                        kit.TextField

	cancel, ok kit.Button
	busy       bool
	// seq tells this dialog from the one opened before it, for an answer that comes after it closed.
	seq uint64
	// openWatch is whether the alert is a watchlist alert without an expiry, as the browser and the command
	// line make: open-ended, which the engine lets be while it hasn't the key.
	openWatch bool
	// refusal is why the form wasn't sent or the server refused it, and refusedAt the row it is under:
	// "condition", "trigger", "expires", "message", "webhook", or "" for over the foot.
	refusal, refusedAt string
}

func init() {
	onSlotDialogsClose(func(s *Shell, sl *slot) {
		if !s.hasAlerts() {
			return
		}
		if d := &s.alertsOf().dialog; d.open && d.slot == sl {
			s.closeAlertDialog()
		}
	})
}

// decimalsOf is how many decimals a price of a symbol no chart shows is written with: those it has, two at
// least and eight at most.
func decimalsOf(v float64) int {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if _, frac, ok := strings.Cut(text, "."); ok {
		return min(max(len(frac), 2), 8)
	}
	return 2
}

// fmtNum is v with dec decimals.
func fmtNum(v float64, dec int) string { return strconv.FormatFloat(v, 'f', dec, 64) }

// plainNum is v as it is typed: no more decimals than it has.
func plainNum(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// sideNumber is the number a side is, when it is one: a JSON number, or a string that is a number, as
// today's browser version may write it.
func sideNumber(raw json.RawMessage) (float64, bool) {
	var f float64
	if json.Unmarshal(raw, &f) == nil && !isNull(raw) {
		return f, true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

// sameSide is whether two sides are the same thing: a drawing by its id, wherever its line is now, and
// anything else by its JSON.
func sameSide(a, b json.RawMessage) bool {
	if da, db := parseObj(a).str("drawing"), parseObj(b).str("drawing"); da != "" || db != "" {
		return da == db
	}
	return string(compactJSON(a)) == string(compactJSON(b))
}

// sideName is what a side the chart doesn't offer is called.
func sideName(raw json.RawMessage) string {
	o := parseObj(raw)
	switch {
	case o.has("line"):
		return "Drawn line"
	case o.has("symbol"):
		return ticker(o.str("symbol"))
	case o.has("financial"):
		for _, v := range alertValuation {
			if v.id == o.str("financial") {
				return v.name
			}
		}
		return o.str("financial")
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(compactJSON(raw))
}

// priceName is what the symbol's price is called in the lists: the ticker, or "Price" on a watchlist.
func (d *alertDialog) priceName() string {
	if d.watchlist != "" {
		return "Price"
	}
	return ticker(d.symbol)
}

// chartSources is the sides d's chart offers: its studies' outputs, its compares, and its drawings that
// carry an alert. It runs within the dialog's slot.
func (s *Shell) chartSources(sl *slot) (studies, compares, lines []alertSource) {
	names := map[string]string{}
	for _, st := range sl.chart.Studies() {
		names[st.ID] = strings.TrimSpace(st.Name + " " + st.Args)
	}
	for _, ind := range sl.shown.Indicators {
		if ind.ID == nil || ind.UID == nil {
			continue
		}
		def, ok := s.indicatorDef(*ind.ID)
		if _, kind := studyKindOf(*ind.ID); !ok || kind { // the alerts' checks compute only the library's studies
			continue
		}
		name := names[*ind.UID]
		if name == "" {
			name = indicators.ShortName(def)
		}
		// Listed in the order and by the names the chart shows (indicators.Shown); each side goes by its key.
		for k, out := range indicators.Shown(def).Outputs {
			side, inds := studyOperand(ind, out.Key)
			n := name
			if len(def.Outputs) > 1 {
				n += ": " + cmpOr(out.Label, out.Key)
			}
			last, prec, has := studyLast(sl.chart, *ind.UID, out, k)
			studies = append(studies, alertSource{Name: n, Kind: "study", Side: side, Indicators: inds, Last: last, HasLast: has, Precision: prec})
		}
	}
	for _, sym := range sl.shown.Compares {
		compares = append(compares, alertSource{Name: ticker(sym), Kind: "compare", Side: s.seedFromCompare(sl, sym).Left})
	}
	var ids []string
	types := map[string]string{}
	s.cfg.State.View(func(st *state.State) {
		list, _, _ := s.readDrawings(st, sl.shown.Pane, sl.shown.Symbol)
		for _, x := range list {
			if x.ID != nil && x.Type != nil {
				ids, types[*x.ID] = append(ids, *x.ID), *x.Type
			}
		}
	})
	for _, id := range ids {
		sd := s.seedFromDrawing(sl, id)
		if sd.Drawing == "" || sd.Right == nil {
			continue // a Horizontal line is its price: a value
		}
		name := types[id]
		if info, ok := drawings.InfoOf(name); ok {
			name = info.Name
		}
		lines = append(lines, alertSource{Name: name, Kind: "drawing", Side: sd.Right})
	}
	return studies, compares, lines
}

// studyLast is the value on the chart's newest bar of the output out (the k-th shown) of the study with the
// uid, and the decimals the legend gives it: its series by the output's name, or by its place when the names
// differ. A series can run past the last bar (an output shifted forward), so it is read at the newest bar and
// only looks back from there for a value.
func studyLast(c *chart.Chart, uid string, out ta.Output, k int) (v float64, precision int, ok bool) {
	bars := 0
	if d := c.Data(); d != nil {
		bars = len(d.Bars)
	}
	for _, st := range c.Studies() {
		if st.ID != uid {
			continue
		}
		at := slices.IndexFunc(st.Series, func(sr chart.Series) bool { return sr.Label != "" && sr.Label == cmpOr(out.Label, out.Key) })
		if at < 0 {
			at = k
		}
		if at >= len(st.Series) {
			return 0, 0, false
		}
		vs := st.Series[at].Values
		if bars > 0 && bars < len(vs) {
			vs = vs[:bars]
		}
		for i := len(vs) - 1; i >= 0; i-- {
			if v := vs[i]; !math.IsNaN(v) && !math.IsInf(v, 0) {
				return v, st.Precision, true
			}
		}
	}
	return 0, 0, false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sources makes the lists of what a condition's sides can be, from the dialog's chart as it is now.
func (d *alertDialog) sources(s *Shell) (lefts, rights []alertSource) {
	price := alertSource{Name: d.priceName(), Kind: "price", Side: json.RawMessage(`"close"`)}
	lefts = []alertSource{price}
	rights = []alertSource{{Name: "Value", Kind: "value"}, price}
	if d.slot != nil && s.hasSlot(d.slot) {
		studies, compares, lines := s.chartSources(d.slot)
		lefts = append(append(lefts, studies...), compares...)
		rights = append(append(rights, studies...), lines...)
	}
	lefts = append(lefts, d.metrics...)
	return lefts, rights
}

// indexOfSide is where side is in list, adding it as a saved one when it isn't there.
func indexOfSide(list *[]alertSource, side json.RawMessage) int {
	for i, x := range *list {
		if x.Side != nil && sameSide(x.Side, side) {
			return i
		}
	}
	*list = append(*list, alertSource{Name: sideName(side), Kind: "saved", Side: side})
	return len(*list) - 1
}

// newCond makes a condition's controls for left, op and right as the engine has them. A nil right is price.
func (d *alertDialog) newCond(s *Shell, left json.RawMessage, opID string, right, right2 json.RawMessage, bars int, price float64) condForm {
	c := condForm{ops: slices.Clone(alertOps)}
	c.lefts, c.rights = d.sources(s)
	if isNull(left) {
		left = json.RawMessage(`"close"`)
	}
	c.left.Value = indexOfSide(&c.lefts, left)
	if o := parseObj(left); o.has("financial") {
		c.period.Value = max(0, slices.Index(alertPeriods, o.str("period")))
	}
	at := slices.IndexFunc(c.ops, func(o alertChoice) bool { return o.ID == opID })
	if at < 0 {
		k := slices.IndexFunc(keptOps, func(o alertChoice) bool { return o.ID == opID })
		if k < 0 {
			at = 0
		} else {
			c.ops = append(c.ops, keptOps[k])
			at = len(c.ops) - 1
		}
	}
	c.op.Value = at
	for _, f := range []*kit.TextField{&c.value, &c.value2} {
		f.Numeric = true
	}
	c.bars.Numeric, c.bars.Whole = true, true
	c.bars.SetText("10") // (P)
	if bars > 0 {
		c.bars.SetText(strconv.Itoa(bars))
		c.wasBars = true
	}
	if n, ok := sideNumber(right); ok {
		c.value.SetText(plainNum(n))
		c.wasRight = right
	} else if isNull(right) {
		if price != 0 { // a watchlist has no price of its own: the field starts empty
			c.value.SetText(fmtNum(price, d.dec))
		}
	} else {
		c.right.Value = indexOfSide(&c.rights, right)
	}
	if n, ok := sideNumber(right2); ok {
		c.value2.SetText(plainNum(n))
		c.wasR2 = right2
	}
	c.remove = kit.Button{Kind: kit.Ghost, Label: "×", Tip: kit.Tip{Name: "Remove condition"}}
	return c
}

// setLeft, setOp and setRight are a pick in the condition's selects.
func (d *alertDialog) setLeft(i, k int) {
	d.conds[i].left.Value = k
	d.leftPicked(i)
	d.sidesChanged()
}

// leftPicked gives condition i's value box what a number beside the new left side is: the symbol's price
// for its price, an indicator's current value for an indicator, and nothing for a side whose scale isn't
// known here, so that the alert is refused until a number is typed rather than saved with a price that
// can never be reached (an RSI crossing 45,992).
func (d *alertDialog) leftPicked(i int) {
	c := &d.conds[i]
	if op := c.ops[min(c.op.Value, len(c.ops)-1)].ID; c.rights[c.right.Value].Kind != "value" || channelOp(op) || movingOp(op) {
		return
	}
	text := ""
	switch left := c.lefts[c.left.Value]; {
	case left.Kind == "price" && d.price != 0:
		text = fmtNum(d.price, d.dec)
	case left.Kind == "study" && left.HasLast:
		dec := left.Precision
		if dec == 0 {
			dec = max(d.dec, 2)
		}
		text = fmtNum(left.Last, dec)
	}
	c.value.SetText(text)
	c.value.Invalid = false
}

func (d *alertDialog) setOp(i int, id string) {
	c := &d.conds[i]
	if k := slices.IndexFunc(c.ops, func(o alertChoice) bool { return o.ID == id }); k >= 0 {
		c.op.Value = k
	}
	d.sidesChanged()
}

func (d *alertDialog) setRight(i, k int) {
	d.conds[i].right.Value = k
	d.sidesChanged()
}

// sidesChanged keeps the trigger among those the alert may have now, and takes a refusal away. A channel's
// bounds and a move's size are values, whatever the right side was before.
func (d *alertDialog) sidesChanged() {
	d.refusal, d.refusedAt = "", ""
	for i := range d.conds {
		c := &d.conds[i]
		if op := c.ops[min(c.op.Value, len(c.ops)-1)].ID; channelOp(op) || movingOp(op) {
			c.right.Value = 0
		}
	}
	d.trigID = possibleTrigger(d.triggers(), d.trigID)
}

// possibleTrigger is id when it is one of ts, the triggers the alert can have. One that isn't becomes the
// nearest that is: Once per bar and Once per bar close, which a price alert can't have, become its repeating
// trigger, Every time, so that an alert that fired again and again doesn't turn into one that fires once.
// Anything else becomes the first, Once only.
func possibleTrigger(ts []alertChoice, id string) string {
	has := func(id string) bool { return slices.ContainsFunc(ts, func(t alertChoice) bool { return t.ID == id }) }
	switch {
	case has(id):
		return id
	case (id == "oncePerBar" || id == "oncePerBarClose") && has("oncePerMinute"):
		return "oncePerMinute"
	}
	return ts[0].ID
}

// priceAlert is whether the alert is the symbol's price against a value, which goes by no interval: the
// engine's rule (alerts.IntervalDependent).
func (d *alertDialog) priceAlert() bool {
	if d.earnings || len(d.conds) != 1 {
		return false
	}
	c := &d.conds[0]
	return c.lefts[c.left.Value].Kind == "price" && c.rights[c.right.Value].Kind == "value"
}

// triggers is the triggers the alert may have.
func (d *alertDialog) triggers() []alertChoice {
	if d.priceAlert() {
		return priceTriggers
	}
	return intervalTriggers
}

func (d *alertDialog) setTrigger(id string) { d.trigID = id }

// showsInterval is whether the alert goes by an interval, which the dialog then shows: every alert but a
// price alert, and a price alert that moves within a number of bars.
func (d *alertDialog) showsInterval() bool {
	if d.earnings {
		return false
	}
	return !d.priceAlert() || movingOp(d.conds[0].ops[d.conds[0].op.Value].ID)
}

// canAddCondition is whether "Add condition" is offered: up to five, on one symbol; not on a watchlist (P
// until TM4) and not on an earnings alert (from TradingView's help pages, section 34.3).
func (d *alertDialog) canAddCondition() bool {
	return !d.earnings && d.watchlist == "" && len(d.conds) < 5
}

// addCondition adds a condition on the symbol's price and shows its controls.
func (d *alertDialog) addCondition() {
	if !d.canAddCondition() {
		return
	}
	first := &d.conds[0]
	c := condForm{ops: slices.Clone(alertOps), lefts: slices.Clone(first.lefts), rights: slices.Clone(first.rights)}
	c.lefts = slices.DeleteFunc(c.lefts, func(x alertSource) bool { return x.Kind == "saved" })
	c.rights = slices.DeleteFunc(c.rights, func(x alertSource) bool { return x.Kind == "saved" })
	c.value.Numeric, c.value2.Numeric = true, true
	c.bars.Numeric, c.bars.Whole = true, true
	c.bars.SetText("10")
	c.value.SetText(first.value.Text())
	c.remove = kit.Button{Kind: kit.Ghost, Label: "×", Tip: kit.Tip{Name: "Remove condition"}}
	d.conds = append(d.conds, c)
	d.cur = len(d.conds) - 1
	d.sidesChanged()
}

// sessionEnds are the ends of the symbol's trading session that is on or comes next after now, and of the
// one after it: the regular session's close, as tradingview.com's "End of trading session" (49.5: 16:00 in New
// York for a US stock before the open). ok is false for a symbol whose exchange has no hours here.
func sessionEnds(symbol string, now time.Time) (first, second time.Time, ok bool) {
	ex := sessions.For(symbol)
	if !ex.HasHours() {
		return first, second, false
	}
	for t := now; t.Before(now.AddDate(0, 0, 21)); t = t.Add(time.Hour) {
		day, has := ex.DayAt(t)
		if has && !day.Known {
			// Past the exchange's tables a holiday or an early close isn't known: no session end is offered.
			return time.Time{}, time.Time{}, false
		}
		if !has || !day.Close.After(now) {
			continue
		}
		switch {
		case first.IsZero():
			first = day.Close
		case day.Close.After(first):
			return first, day.Close, true
		}
	}
	return first, second, false
}

// expiryChoices is the expiry menu's options: tradingview.com's six, without Open-ended on a watchlist alert
// (from TradingView's help pages, section 34.1) and without the sessions' ends where the alert has no one
// symbol with hours; Next report or Open-ended on an earnings alert (34.3).
func (d *alertDialog) expiryChoices() []alertExpiry {
	open := alertExpiry{ID: expiryOpen, Name: "Open-ended", Note: "Won't expire"}
	if d.earnings {
		return []alertExpiry{{ID: expiryNext, Name: "Next report"}, open}
	}
	now := d.now()
	dated := func(id, name string, at time.Time) alertExpiry {
		at = at.In(now.Location())
		return alertExpiry{ID: id, Name: name, Note: at.Format("Jan 2, 15:04"), At: at}
	}
	var out []alertExpiry
	if d.watchlist == "" || d.openWatch {
		out = append(out, open)
	}
	if first, second, ok := sessionEnds(d.symbol, now); ok && d.watchlist == "" {
		out = append(out, dated(expirySession, "End of trading session", first), dated(expirySession2, "End of next trading session", second))
	}
	return append(out, dated(expiryWeek, "1 week", now.AddDate(0, 0, 7)), dated(expiryMonth, "1 month", now.AddDate(0, 1, 0)),
		alertExpiry{ID: expiryCustom, Name: "Custom date"})
}

// expiryIDs is the ids of expiryChoices.
func (d *alertDialog) expiryIDs() []string {
	var out []string
	for _, c := range d.expiryChoices() {
		out = append(out, c.ID)
	}
	return out
}

// pickExpiry is a pick in the expiry's menu: a choice with a date makes it the alert's, and Custom date
// leaves the alert's as it is for the popup to set, starting at 30 days on for an alert that had none.
func (d *alertDialog) pickExpiry(id string) {
	for _, c := range d.expiryChoices() {
		if c.ID == id {
			d.setExpiry(c)
		}
	}
}

// setExpiry makes the choice c the alert's expiry, with the date c has.
func (d *alertDialog) setExpiry(c alertExpiry) {
	d.refusal, d.refusedAt = "", ""
	switch {
	case !c.At.IsZero():
		d.expKind, d.expPick = expiryCustom, c.ID
		d.pickDate(c.At)
	case c.ID == expiryCustom:
		d.expKind, d.expPick = expiryCustom, expiryCustom
		if d.date.IsZero() {
			d.pickDate(d.defaultExpiry())
		}
	default:
		d.expKind = c.ID
	}
}

// defaultExpiry is the expiry a new alert starts with: 30 days on at the minute it is, as tradingview.com's
// (49.5: "January 16, 2027 at 16:07" on 17 December).
func (d *alertDialog) defaultExpiry() time.Time {
	return d.now().AddDate(0, 0, alertDays).Truncate(time.Minute)
}

// expiryText is the Expiration row's text.
func (d *alertDialog) expiryText() string {
	switch {
	case d.expKind == expiryNext:
		return "Next report"
	case d.expKind == expiryOpen:
		return "Open-ended"
	case d.date.IsZero():
		return "Pick a date"
	}
	// The zone after it, as the bottom bar's clock names it: the date is in the chart's zone.
	return d.date.Format("January 2, 2006 at 15:04") + " " + zoneLabel(d.date)
}

// now is the moment it is, in the zone the dialog shows times in: the menu's dates and what counts as past
// go by it, not by when the dialog opened.
func (d *alertDialog) now() time.Time {
	if d.clockNow == nil {
		return d.opened
	}
	return d.clockNow().In(d.opened.Location())
}

// pickDate makes t the expiry.
func (d *alertDialog) pickDate(t time.Time) {
	d.date = t
	d.refusal, d.refusedAt = "", ""
}

// whenChanged gives the earnings form's amount its start: 1 % for a beat or a miss (help, 34.3).
func (d *alertDialog) whenChanged() {
	switch earningsWhens[d.when.Value].ID {
	case "beats", "misses":
		d.amount.SetText("1")
	case "published":
		d.amount.SetText("")
	}
	d.refusal, d.refusedAt = "", ""
}

// zone is the zone the chart shows times in.
func (s *Shell) alertZone() *time.Location {
	if s.cur().shown.UTC {
		return time.UTC
	}
	return time.Local
}

// alertPrice is the price the dialog's value box takes when the left side is the dialog's symbol's price. A
// seed that is a price alert gives the level it was made at (a click on the chart, the last price); any other
// seed's Price is its own side's (a compare symbol's), so the symbol's is the chart's last close, or the
// watchlist's last price, and 0, an empty box, when neither is known.
func (s *Shell) alertPrice(d *alertDialog, seed alertSeed) float64 {
	if sd := string(compactJSON(seed.Left)); sd == `"close"` && seed.Price != 0 {
		return seed.Price
	}
	if d.slot != nil && s.hasSlot(d.slot) {
		if p := s.lastCloseOf(d.slot); p != 0 {
			return p
		}
	}
	return s.prices[d.symbol]
}

// openAlertDialog opens the dialog filled in from seed, for the chart the shell works on; a seed with a
// watchlist has no chart. It writes nothing.
func (s *Shell) openAlertDialog(seed alertSeed) {
	if !s.hasAlerts() || seed.Symbol == "" && seed.Watchlist == "" {
		return
	}
	d := s.resetAlertDialog()
	d.symbol, d.watchlist, d.tf = seed.Symbol, seed.Watchlist, seed.TF
	switch {
	case seed.Watchlist != "":
		d.symbol = ""
	case s.slot.shown.Symbol == seed.Symbol:
		// The chart's studies, compares and drawings are sides of an alert on its own symbol only.
		d.slot = s.slot
		d.dec = s.slot.chart.Decimals()
	default:
		d.dec = decimalsOf(seed.Price)
	}
	d.price = s.alertPrice(d, seed)
	d.earnings = seed.Earnings != "" && d.watchlist == ""
	d.conds = []condForm{d.newCond(s, seed.Left, cmpOr(seed.Op, seedOp), seed.Right, nil, 0, seed.Price)}
	if d.earnings {
		d.figure.Value = max(0, slices.IndexFunc(earningsFigures, func(c alertChoice) bool { return c.ID == seed.Earnings }))
	}
	d.trigID = "once"
	// A new alert expires 30 days on, as tradingview.com's (49.5); an earnings alert at its next report.
	d.expKind = expiryNext
	if !d.earnings {
		d.expKind, d.expPick = expiryCustom, expiryCustom
		d.pickDate(d.defaultExpiry())
	}
	d.app.Value, d.toast.Value = true, true
	if names := s.soundNames(); len(names) > 0 {
		d.sound.Value = true
	}
	d.secs.SetText("2") // (P)
	s.showAlertDialog("Create alert on", "Create")
}

// editAlert opens the dialog on the alert with the id, to save what is changed in it.
func (s *Shell) editAlert(id string) {
	if !s.hasAlerts() {
		return
	}
	a, ok := s.alertsOf().alertByID(id)
	if !ok {
		return
	}
	d := s.resetAlertDialog()
	d.editID, d.was = id, parseObj(a.Raw)
	d.symbol, d.watchlist, d.tf, d.match = a.Symbol, a.Watchlist, a.TF, a.Match
	if a.Watchlist != "" {
		d.symbol = ""
		d.openWatch = !d.was.has("expires")
	}
	// The chart that shows the alert's symbol gives the lists its studies and drawings: the active one first.
	for _, sl := range append([]*slot{s.cur()}, s.slots...) {
		if d.watchlist == "" && sl.shown.Symbol == a.Symbol {
			d.slot, d.dec = sl, sl.chart.Decimals()
			break
		}
	}
	d.price = s.alertPrice(d, alertSeed{})
	var rawConds []json.RawMessage
	json.Unmarshal(d.was.vals["conditions"], &rawConds)
	d.listForm = len(rawConds) > 0
	d.earnings = len(a.Conds) == 1 && a.Conds[0].Figure != ""
	for i, c := range a.Conds {
		f := d.newCond(s, c.Left, c.Op, c.Right, c.Right2, c.Bars, 0)
		if d.listForm {
			f.was = parseObj(rawConds[i])
		}
		d.conds = append(d.conds, f)
	}
	if d.earnings {
		c := a.Conds[0]
		d.figure.Value = max(0, slices.IndexFunc(earningsFigures, func(x alertChoice) bool { return x.ID == c.Figure }))
		d.when.Value = max(0, slices.IndexFunc(earningsWhens, func(x alertChoice) bool { return x.ID == c.When }))
		if c.When != "published" {
			d.amount.SetText(plainNum(c.Value))
		}
	}
	d.trigID = a.Trigger
	d.sidesChanged()
	// The expiry as it is saved: an alert without one is open-ended and stays so.
	switch {
	case a.NextReport:
		d.expKind = expiryNext
	case !a.Expires.IsZero():
		d.expKind, d.expPick = expiryCustom, expiryCustom
		d.pickDate(a.Expires.In(s.alertZone()))
		d.wasExpires = d.date
	case d.watchlist != "" && !d.openWatch:
		d.expKind = expiryCustom // an expiry that can't be read: a date is to be picked
	default:
		d.expKind = expiryOpen
	}
	d.name.SetText(a.Name)
	d.message.SetText(a.Message)
	n := parseObj(a.Notify)
	d.wasNotify = n
	d.app.Value, d.toast.Value = true, true
	if n.has("app") {
		json.Unmarshal(n.vals["app"], &d.app.Value)
	}
	if n.has("toast") {
		json.Unmarshal(n.vals["toast"], &d.toast.Value)
	}
	json.Unmarshal(n.vals["plainText"], &d.plain.Value)
	d.secs.SetText("2")
	if n.has("soundSecs") {
		d.secs.SetText(plainNum(n.num("soundSecs")))
	}
	if name := n.str("sound"); name != "" {
		d.sound.Value = true
		d.soundSel.Options = s.soundNames()
		at := slices.IndexFunc(d.soundSel.Options, func(o string) bool { return strings.EqualFold(o, name) })
		if at < 0 { // a sound this surface doesn't have is kept
			d.soundSel.Options = append(slices.Clone(d.soundSel.Options), name)
			at = len(d.soundSel.Options) - 1
		}
		d.soundSel.Value = at
	}
	d.webhook.SetText(a.Webhook)
	d.hook.Value = a.Webhook != ""
	s.showAlertDialog("Edit alert on", "Save")
	d.base, _ = d.build()
	if d.base == nil { // a field the form can't read: what is changed is told from the alert as it is
		d.base = d.was.bytes()
		d.refusal, d.refusedAt = "", ""
	}
	if d.was.has("trigger") {
		// The base has the trigger as it is saved, which the one shown may not be: a price alert saved with
		// oncePerBar, which the engine no longer takes for one, shows Every time, its repeating trigger. So
		// a save sends the one shown, also when nothing else was changed.
		b := parseObj(d.base)
		b.setRaw("trigger", d.was.vals["trigger"])
		d.base = b.bytes()
	}
}

// resetAlertDialog closes the dialog if it is open and gives back an empty one.
func (s *Shell) resetAlertDialog() *alertDialog {
	d := &s.alertsOf().dialog
	if d.open {
		s.closeAlertDialog()
	}
	*d = alertDialog{dec: 2, opened: s.cfg.Now().In(s.alertZone()), clockNow: s.cfg.Now, seq: d.seq + 1}
	return d
}

// showAlertDialog opens the dialog that open or edit filled in, and asks the market what the symbol has.
func (s *Shell) showAlertDialog(title, ok string) {
	d := &s.alertsOf().dialog
	d.open = true
	name := d.watchlist
	if name == "" {
		name = ticker(d.symbol)
	}
	for _, f := range []*kit.TextField{&d.amount, &d.secs} {
		f.Numeric = true
	}
	d.message.Lines = true
	d.webhook.Placeholder = "https://"
	d.dateField.Placeholder = "YYYY-MM-DD"
	d.app.Label, d.toast.Label, d.hook.Label, d.sound.Label, d.plain.Label = "Notify in app", "Show toast notification", "Webhook URL", "Play sound", "Send plain text"
	if d.soundSel.Options == nil {
		d.soundSel.Options = s.soundNames()
	}
	d.figure.Options, d.when.Options = choiceLabels(earningsFigures), choiceLabels(earningsWhens)
	d.tfs = slices.Clone(alertIntervals)
	if !slices.Contains(d.tfs, d.tf) && d.tf != "" { // an interval the list hasn't is kept
		d.tfs = append(d.tfs, d.tf)
	}
	d.tfAt = max(0, slices.Index(d.tfs, d.tf))
	d.placeholder = kit.Select{Label: "Add placeholder", Options: alertPlaceholders, Value: -1, Size: kit.Compact}
	d.title, d.okWord, d.subject = title, ok, name
	d.back.Label, d.back.Tip = "Back", kit.Tip{Name: "Back"}
	d.shut.Label, d.shut.Tip = "Close", kit.Tip{Name: "Close"}
	d.customBack.Label, d.customBack.Tip = "Back", kit.Tip{Name: "Back"}
	d.add.Label = "Add condition"
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary, Label: ok}
	d.dialog = kit.Dialog{
		Title: title + " " + name, Width: alertDialogWidth, NoScrim: true, KeepTop: true, HideTitle: true,
		Body: s.layoutAlertDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok, OnClose: s.alertDialogClosed,
	}
	d.dialog.Open(&s.host, nil)
	s.askMarketForAlert()
	s.cfg.Wake()
}

func choiceLabels(cs []alertChoice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	return out
}

// askMarketForAlert asks which valuation figures the symbol has (a stock's; nothing else has any), and for
// an earnings alert the last report's actual and estimate. The answers are for the dialog that asked.
func (s *Shell) askMarketForAlert() {
	d := &s.alertsOf().dialog
	if !s.hasMarket() || d.symbol == "" {
		return
	}
	mk, symbol, id, now := s.cfg.Market, d.symbol, d.editID, s.cfg.Now()
	still := func(s *Shell) *alertDialog {
		if d := &s.alertsOf().dialog; d.open && d.symbol == symbol && d.editID == id {
			return d
		}
		return nil
	}
	if d.earnings {
		s.askAlerts(func(ctx context.Context) func(*Shell) {
			page, err := mk.Calendar(ctx, market.CalendarQuery{Kind: market.EarningsCalendar, From: now.AddDate(0, -6, 0), To: now, Symbols: []string{symbol}})
			return func(s *Shell) {
				if d := still(s); d != nil && err == nil {
					d.lastReport = lastReportLine(page.Rows)
				}
			}
		})
		return
	}
	s.askAlerts(func(ctx context.Context) func(*Shell) {
		ms, err := mk.Metrics(ctx, symbol)
		return func(s *Shell) {
			d := still(s)
			if d == nil || err != nil {
				return
			}
			d.metrics = d.metrics[:0]
			for _, v := range alertValuation {
				if slices.ContainsFunc(ms, func(m market.Metric) bool { return m.ID == v.id }) {
					d.metrics = append(d.metrics, alertSource{Name: v.name, Kind: "financial", Side: json.RawMessage(`{"financial":"` + v.id + `"}`)})
				}
			}
			for i := range d.conds {
				c := &d.conds[i]
				c.lefts = slices.DeleteFunc(c.lefts, func(x alertSource) bool { return x.Kind == "financial" })
				sel := c.lefts[min(c.left.Value, len(c.lefts)-1)]
				for _, m := range d.metrics {
					// A figure the alert has already, kept as a saved side, becomes the list's own.
					if at := slices.IndexFunc(c.lefts, func(x alertSource) bool {
						return x.Kind == "saved" && parseObj(x.Side).str("financial") == parseObj(m.Side).str("financial")
					}); at >= 0 {
						c.lefts[at].Kind = "financial"
						c.lefts[at].Name = m.Name
						continue
					}
					c.lefts = append(c.lefts, m)
				}
				c.left.Value = max(0, slices.IndexFunc(c.lefts, func(x alertSource) bool { return x.Name == sel.Name }))
			}
		}
	})
}

// lastReportLine says the newest report's actual and estimate (our words); "" without one.
func lastReportLine(rows []market.CalendarRow) string {
	var last *market.CalendarRow
	for i := range rows {
		if r := &rows[i]; (r.EPSActual != nil || r.RevenueActual != nil) && (last == nil || r.Time.After(last.Time)) {
			last = r
		}
	}
	if last == nil {
		return ""
	}
	part := func(name string, actual, est *float64) string {
		if actual == nil {
			return ""
		}
		text := name + " " + plainNum(*actual)
		if est != nil {
			text += " against an estimate of " + plainNum(*est)
		}
		return text
	}
	parts := slices.DeleteFunc([]string{part("EPS", last.EPSActual, last.EPSEstimate), part("revenue", last.RevenueActual, last.RevenueEstimate)},
		func(s string) bool { return s == "" })
	return "Last report, " + last.Time.UTC().Format("2 Jan 2006") + ": " + strings.Join(parts, ", ")
}

// closeAlertDialog closes the dialog and writes nothing.
func (s *Shell) closeAlertDialog() {
	s.alertsOf().dialog.dialog.Close(&s.host)
}

// alertDialogClosed is the dialog's OnClose, however it closed.
func (s *Shell) alertDialogClosed() {
	d := &s.alertsOf().dialog
	d.open = false
	s.host.Close(&d.custom)
	s.stopSound()
}

// number reads a field's number, and marks the field when it has none.
func fieldNumber(f *kit.TextField) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(f.Text()), 64)
	f.Invalid = err != nil || math.IsNaN(v) || math.IsInf(v, 0)
	return v, !f.Invalid
}

// numberOr is v as JSON, or was when was says the same number.
func numberOr(v float64, was json.RawMessage) json.RawMessage {
	if n, ok := sideNumber(was); ok && n == v {
		return was
	}
	return json.RawMessage(plainNum(v))
}

// condObject is condition i as the engine reads it, and the entry of the alert's indicators it needs.
func (d *alertDialog) condObject(i int) (o rawObj, inds []json.RawMessage, ok bool) {
	c := &d.conds[i]
	o = rawObj{vals: map[string]json.RawMessage{}}
	for _, k := range c.was.keys {
		o.setRaw(k, c.was.vals[k])
	}
	ok = true
	left := c.lefts[c.left.Value]
	side := left.Side
	if left.Kind == "financial" {
		f := parseObj(side)
		f.set("period", alertPeriods[c.period.Value])
		side = f.bytes()
	}
	o.setRaw("left", side)
	inds = append(inds, left.Indicators)
	opID := c.ops[c.op.Value].ID
	o.set("op", opID)
	c.value.Invalid, c.value2.Invalid, c.bars.Invalid = false, false, false
	right := c.rights[c.right.Value]
	if right.Kind == "value" || channelOp(opID) || movingOp(opID) {
		v, good := fieldNumber(&c.value)
		ok = ok && good
		o.setRaw("right", numberOr(v, c.wasRight))
	} else {
		o.setRaw("right", right.Side)
		inds = append(inds, right.Indicators)
	}
	switch {
	case channelOp(opID):
		v, good := fieldNumber(&c.value2)
		ok = ok && good
		o.setRaw("right2", numberOr(v, c.wasR2))
	case o.has("right2") && !isNull(o.vals["right2"]):
		o.setRaw("right2", json.RawMessage("null"))
	}
	if movingOp(opID) {
		n, good := fieldNumber(&c.bars)
		if good = good && n >= 1 && n <= 5000 && n == math.Trunc(n); !good {
			c.bars.Invalid = true
		}
		ok = ok && good
		o.set("bars", n)
	}
	return o, inds, ok
}

// preview is condition i in words, for its button among several.
func (d *alertDialog) preview(i int) string {
	c := &d.conds[i]
	op := c.ops[c.op.Value]
	text := c.lefts[c.left.Value].Name + " " + op.Name + " "
	if r := c.rights[c.right.Value]; r.Kind == "value" || channelOp(op.ID) || movingOp(op.ID) {
		text += alGroupedText(c.value.Text())
	} else {
		text += r.Name
	}
	switch {
	case channelOp(op.ID):
		text += " and " + alGroupedText(c.value2.Text())
	case movingOp(op.ID):
		text += " in " + c.bars.Text() + " bars"
	}
	return text
}

// refuse says why the form isn't sent, under the row at.
func (d *alertDialog) refuse(at, why string) (json.RawMessage, bool) {
	d.refusal, d.refusedAt = why, at
	return nil, false
}

// build is the alert as the form has it: the alert being edited with the form's keys set, or a new one.
// It is false, with the reason as the refusal, when a field can't be read.
func (d *alertDialog) build() (json.RawMessage, bool) {
	d.refusal, d.refusedAt = "", ""
	a := rawObj{vals: map[string]json.RawMessage{}}
	for _, k := range d.was.keys {
		a.setRaw(k, d.was.vals[k])
	}
	if d.editID == "" {
		if d.watchlist != "" {
			a.set("watchlist", d.watchlist)
		} else {
			a.set("symbol", d.symbol)
		}
	}
	inds := parseObj(d.was.vals["indicators"])
	if d.earnings {
		c := rawObj{vals: map[string]json.RawMessage{}}
		for _, k := range d.conds[0].was.keys {
			c.setRaw(k, d.conds[0].was.vals[k])
		}
		when := earningsWhens[d.when.Value].ID
		c.set("figure", earningsFigures[d.figure.Value].ID)
		c.set("when", when)
		d.amount.Invalid = false
		if when != "published" {
			v, ok := fieldNumber(&d.amount)
			if !ok {
				return d.refuse("condition", "Type the number the figure is compared with.")
			}
			c.set("value", v)
		}
		a.setRaw("conditions", json.RawMessage("["+string(c.bytes())+"]"))
	} else {
		var list []string
		for i := range d.conds {
			o, need, ok := d.condObject(i)
			if !ok {
				d.cur = i
				return d.refuse("condition", "Type a number in the marked field.")
			}
			for _, n := range need {
				for _, k := range parseObj(n).keys {
					inds.setRaw(k, parseObj(n).vals[k])
				}
			}
			list = append(list, string(o.bytes()))
			if i == 0 && !d.listForm && len(d.conds) == 1 {
				for _, k := range []string{"left", "op", "right", "right2", "bars"} {
					if o.has(k) {
						a.setRaw(k, o.vals[k])
					}
				}
			}
		}
		if d.listForm || len(d.conds) > 1 {
			a.setRaw("conditions", json.RawMessage("["+strings.Join(list, ",")+"]"))
		}
		if len(inds.keys) > 0 || a.has("indicators") {
			a.setRaw("indicators", inds.bytes())
		}
		if d.showsInterval() {
			tf := d.tf
			if d.tfAt < len(d.tfs) {
				tf = d.tfs[d.tfAt]
			}
			a.set("tf", tf)
		}
		a.set("trigger", d.trigID)
	}
	if name := strings.TrimSpace(d.name.Text()); name != "" || a.has("name") {
		a.set("name", name)
	}
	if msg := d.message.Text(); msg != "" || a.has("message") {
		a.set("message", msg)
	}
	switch d.expKind {
	case expiryNext:
		a.set("expires", "nextReport")
	case expiryOpen:
		if d.watchlist != "" {
			a.drop("expires") // without the key, as it was made: null would be refused
		} else {
			a.setRaw("expires", json.RawMessage("null"))
		}
	default:
		if d.date.IsZero() {
			return d.refuse("expires", "Pick the date the alert expires on: a watchlist alert can't be open-ended.")
		}
		// A moment that is past would stop the alert at once. The one an alert being edited has stays as it is.
		if !d.date.After(d.now()) && !d.date.Equal(d.wasExpires) {
			return d.refuse("expires", "Pick a date and a time that are still to come.")
		}
		a.set("expires", d.date.UTC().Format(time.RFC3339))
	}
	n := rawObj{vals: map[string]json.RawMessage{}}
	for _, k := range d.wasNotify.keys {
		n.setRaw(k, d.wasNotify.vals[k])
	}
	n.set("app", d.app.Value)
	n.set("toast", d.toast.Value)
	sound := ""
	if d.sound.Value && d.soundSel.Value < len(d.soundSel.Options) {
		sound = d.soundSel.Options[d.soundSel.Value]
	}
	n.set("sound", sound)
	secs, ok := fieldNumber(&d.secs)
	if !ok || secs < 0 {
		secs = 0
	}
	d.secs.Invalid = false
	n.set("soundSecs", secs)
	hook := "" // without its checkbox the alert has none
	if d.hook.Value {
		hook = strings.TrimSpace(d.webhook.Text())
	}
	n.set("webhook", hook)
	if d.was.str("webhook") != "" { // today's browser version's own, which the engine falls back to
		a.set("webhook", hook)
	}
	n.set("plainText", d.plain.Value)
	a.setRaw("notify", n.bytes())
	return a.bytes(), true
}

// refusedRow is the row a server's refusal is about, by its words.
func refusedRow(msg string) string {
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "webhook"):
		return "webhook"
	case strings.Contains(low, "expir"):
		return "expires"
	case strings.Contains(low, "message"):
		return "message"
	case strings.Contains(low, "trigger") || strings.Contains(low, "once per bar"):
		return "trigger"
	case strings.Contains(low, "operator") || strings.Contains(low, "operand") || strings.Contains(low, "compare against") ||
		strings.Contains(low, "channel") || strings.Contains(low, "bars") || strings.Contains(low, "financial") || strings.Contains(low, "earnings"):
		return "condition"
	}
	return ""
}

// submitAlertDialog sends the form: one Add for a new alert, one Update of what changed for an edit. The
// dialog closes when the server took it, and says the refusal under the row it names when it didn't.
func (s *Shell) submitAlertDialog() {
	d := &s.alertsOf().dialog
	if !d.open || d.busy {
		return
	}
	now, ok := d.build()
	if !ok {
		d.showRefusal()
		return
	}
	seq := d.seq
	done := func(refused string) {
		d := &s.alertsOf().dialog
		if !d.open || d.seq != seq {
			return
		}
		d.busy = false
		if refused == "" {
			s.closeAlertDialog()
			return
		}
		d.refusal, d.refusedAt = refused, refusedRow(refused)
		d.showRefusal()
	}
	id := d.editID
	if id == "" {
		d.busy = true
		s.createAlert(now, done)
		return
	}
	patch := alertPatch(d.base, now)
	if patch == nil {
		s.closeAlertDialog()
		return
	}
	d.busy = true
	s.patchAlert(id, patch, done)
}

// showRefusal shows the view the refusal's row is in.
func (d *alertDialog) showRefusal() {
	why, at := d.refusal, d.refusedAt
	view := alertViewMain
	switch at {
	case "webhook":
		view = alertViewNotify
	case "message":
		view = alertViewMessage
	}
	if view != d.view {
		if view == alertViewMain {
			d.view = view
		} else {
			// As the row would open it: the view keeps what it opens with, for its Cancel and its back
			// button to put back, which is what was sent and refused.
			d.enterView(view)
		}
	}
	if at == "webhook" {
		d.hook.Value = true // its field shows the refusal under it
	}
	d.refusal, d.refusedAt = why, at
}

// alertVolume is the alert volume of Settings › Alerts as a factor.
func (s *Shell) alertVolume() float64 {
	return min(max(s.alertSettings().volume/100, 0), 1)
}

// alertTextRow is one of the rows under the line: a text with a chevron after it, which is a button, and the
// menu it opens when it has one.
type alertTextRow struct {
	area kit.Area
	menu kit.Menu
}

// alertChannels is the Notifications view's controls as values.
type alertChannels struct {
	app, toast, hook, sound, plain bool
	soundAt                        int
	secs, webhook                  string
}

func (d *alertDialog) channels() alertChannels {
	return alertChannels{d.app.Value, d.toast.Value, d.hook.Value, d.sound.Value, d.plain.Value, d.soundSel.Value, d.secs.Text(), d.webhook.Text()}
}

// channelsText is the Notifications row's text: what is on, in tradingview.com's words and order (49.5: "App,
// Toasts", and "Sound" after them; the webhook's and the plain text's are ours).
func (d *alertDialog) channelsText() string {
	var on []string
	for _, c := range []struct {
		on   bool
		name string
	}{
		{d.app.Value, "App"}, {d.toast.Value, "Toasts"}, {d.hook.Value, "Webhook"},
		{d.sound.Value && len(d.soundSel.Options) > 0, "Sound"}, {d.plain.Value, "Plain text"},
	} {
		if c.on {
			on = append(on, c.name)
		}
	}
	if len(on) == 0 {
		return "None"
	}
	return strings.Join(on, ", ")
}

// messageText is the Message row's text: the alert's name, a full stop, and its message, or what it says
// without one (49.5: "zz name. AAPL Crossing 326.57").
func (d *alertDialog) messageText() string {
	msg := strings.Join(strings.Fields(d.message.Text()), " ")
	if msg == "" {
		msg = d.defaultMessage()
	}
	if name := strings.TrimSpace(d.name.Text()); name != "" {
		return name + ". " + msg
	}
	return msg
}

// enterView shows the Message or the Notifications view, and keeps what it opens with for its Cancel.
func (d *alertDialog) enterView(view int) {
	d.view = view
	d.wasName, d.wasMessage, d.wasChannels = d.name.Text(), d.message.Text(), d.channels()
	d.dialog.ScrollTo(0)
}

// leaveView shows the dialog's rows again: with what the view changed, as its Apply, or with what it opened
// with, as its Cancel and its back button.
func (d *alertDialog) leaveView(keep bool) {
	switch {
	case keep:
	case d.view == alertViewMessage:
		d.name.SetText(d.wasName)
		d.message.SetText(d.wasMessage)
	case d.view == alertViewNotify:
		c := d.wasChannels
		d.app.Value, d.toast.Value, d.hook.Value, d.sound.Value, d.plain.Value = c.app, c.toast, c.hook, c.sound, c.plain
		d.soundSel.Value = c.soundAt
		d.secs.SetText(c.secs)
		d.webhook.SetText(c.webhook)
	}
	d.view = alertViewMain
	d.refusal, d.refusedAt = "", ""
	d.dialog.ScrollTo(0)
}

// openMenu opens a row's menu under its text, or closes it when it is open.
func (s *Shell) openAlertMenu(r *alertTextRow, items []kit.MenuItem, width unit.Dp) {
	if r.menu.IsOpen(&s.host) {
		r.menu.Close(&s.host)
		return
	}
	// tradingview.com's card: corners of 10 on #131313, 1 under the text's box (49.11).
	r.menu.Items, r.menu.MinWidth, r.menu.ToolCard, r.menu.Gap = items, width, true, 1
	r.menu.Open(&s.host, &r.area.Button)
}

// openAlertCustomDate opens the popup that sets a date and a time, on the alert's or, for one without, 30
// days on.
func (s *Shell) openAlertCustomDate() {
	d := &s.alertsOf().dialog
	at := d.date
	if at.IsZero() {
		at = d.defaultExpiry()
	}
	d.pending = time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC)
	d.dateField.SetText(at.Format(time.DateOnly))
	d.clock.SetText(at.Format("15:04"))
	d.dateField.Invalid, d.clock.Invalid = false, false
	d.cal.Day = d.pending
	d.cal.Show(d.pending)
	if !s.host.IsOpen(&d.custom) {
		d.custom = kit.Popup{From: &d.expiry.area.Button, Place: kit.Below, Gap: 1, Content: s.layoutAlertCustomDate}
	}
	s.host.Open(&d.custom)
}

// setCustomDate makes the popup's date and time the alert's expiry; false, with the field marked, when one of
// them can't be read.
func (d *alertDialog) setCustomDate() bool {
	day, err := time.Parse(time.DateOnly, strings.TrimSpace(d.dateField.Text()))
	d.dateField.Invalid = err != nil
	at, err2 := time.Parse("15:04", strings.TrimSpace(d.clock.Text()))
	d.clock.Invalid = err2 != nil
	if err != nil || err2 != nil {
		return false
	}
	d.expKind, d.expPick = expiryCustom, expiryCustom
	d.pickDate(time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, d.now().Location()))
	return true
}

// alertDialogEvents reads what was done in the dialog since the last frame; false when that closed it.
func (s *Shell) alertDialogEvents(gtx layout.Context) bool {
	d := &s.alertsOf().dialog
	for d.shut.Clicked(gtx) {
		s.closeAlertDialog()
		return false
	}
	leave := func(keep bool) {
		if d.view == alertViewNotify && !keep {
			s.stopSound()
		}
		d.leaveView(keep)
	}
	for d.back.Clicked(gtx) {
		leave(false)
	}
	for d.cancel.Clicked(gtx) {
		if d.view != alertViewMain {
			leave(false)
			continue
		}
		s.closeAlertDialog()
		return false
	}
	for d.ok.Clicked(gtx) {
		if d.view != alertViewMain {
			leave(true)
			continue
		}
		s.submitAlertDialog()
		if !d.open {
			return false
		}
	}
	for d.add.Clicked(gtx) {
		d.addCondition()
	}
	for i := 0; i < len(d.conds); i++ {
		c := &d.conds[i]
		for c.show.Clicked(gtx) {
			d.cur = i
		}
		for c.remove.Clicked(gtx) {
			if len(d.conds) > 1 {
				d.conds = slices.Delete(d.conds, i, i+1)
				d.cur = min(d.cur, len(d.conds)-1)
				d.sidesChanged()
				return true // the next frame reads the others
			}
		}
	}
	if d.earnings {
		d.figure.Changed(gtx)
		if d.when.Changed(gtx) {
			d.whenChanged()
		}
	} else {
		c := &d.conds[d.cur]
		left := c.left.Changed(gtx)
		if left {
			d.leftPicked(d.cur)
		}
		if op, right := c.op.Changed(gtx), c.right.Changed(gtx); left || op || right {
			d.sidesChanged()
		}
		c.period.Changed(gtx)
	}

	// The rows under the line.
	for d.trigger.area.Clicked(gtx) {
		var items []kit.MenuItem
		for _, t := range d.triggers() {
			items = append(items, kit.MenuItem{Label: t.Name, Detail: triggerNotes[t.Name], Picked: t.ID == d.trigID})
		}
		s.openAlertMenu(&d.trigger, items, 283)
	}
	if at, ok := d.trigger.menu.Picked(gtx); ok {
		if ts := d.triggers(); at < len(ts) {
			d.setTrigger(ts[at].ID)
		}
	}
	for d.interval.area.Clicked(gtx) {
		var items []kit.MenuItem
		for i, tf := range d.tfs {
			items = append(items, kit.MenuItem{Label: tfName(tf), Picked: i == d.tfAt})
		}
		s.openAlertMenu(&d.interval, items, 0)
	}
	if at, ok := d.interval.menu.Picked(gtx); ok && at < len(d.tfs) {
		d.tfAt = at
	}
	for d.expiry.area.Clicked(gtx) {
		if s.host.IsOpen(&d.custom) {
			s.host.Close(&d.custom)
			continue
		}
		// The marked row is the choice the expiry came from; a date that was typed, saved or started with,
		// or whose choice isn't offered any more, is the custom one.
		// The list is kept as it opens: a pick is one of the rows that were shown, whatever the clock says by then.
		d.expMenu = d.expiryChoices()
		choices := d.expMenu
		pick := d.expKind
		if pick == expiryCustom {
			pick = d.expPick
			if !slices.ContainsFunc(choices, func(c alertExpiry) bool { return c.ID == pick }) {
				pick = expiryCustom
			}
		}
		var items []kit.MenuItem
		for _, c := range choices {
			items = append(items, kit.MenuItem{Label: c.Name, Keys: kit.Shortcut{Key: c.Note}, Picked: c.ID == pick})
		}
		s.openAlertMenu(&d.expiry, items, 313)
	}
	if at, ok := d.expiry.menu.Picked(gtx); ok {
		if cs := d.expMenu; at < len(cs) {
			if c := cs[at]; c.ID == expiryCustom {
				s.openAlertCustomDate() // the alert's expiry is the popup's to set
			} else {
				d.setExpiry(c)
			}
		}
	}
	for d.messageRow.area.Clicked(gtx) {
		d.enterView(alertViewMessage)
	}
	for d.notifyRow.area.Clicked(gtx) {
		d.enterView(alertViewNotify)
	}

	// The Message view.
	if d.placeholder.Changed(gtx) {
		if at := d.placeholder.Value; at >= 0 && at < len(alertPlaceholders) {
			d.message.Insert(alertPlaceholders[at])
		}
		d.placeholder.Value = -1
	}

	// The Notifications view.
	d.app.Changed(gtx)
	d.toast.Changed(gtx)
	d.hook.Changed(gtx)
	d.plain.Changed(gtx)
	// A sound that is picked plays once, at the alert volume.
	if on := d.sound.Changed(gtx); on && !d.sound.Value {
		s.stopSound()
	} else if picked := d.soundSel.Changed(gtx); (on || picked) && d.soundSel.Value < len(d.soundSel.Options) {
		s.previewSound(Notification{Sound: d.soundSel.Options[d.soundSel.Value], Volume: s.alertVolume()})
	}
	return true
}

// layoutAlertDialog is the dialog's body: the head, and the rows of the view that shows.
func (s *Shell) layoutAlertDialog(gtx layout.Context) layout.Dimensions {
	d := &s.alertsOf().dialog
	if sd, ok := s.onSlotLayout(d.slot, gtx, s.layoutAlertDialog); ok {
		return sd
	}
	if gtx.Enabled() && !s.alertDialogEvents(gtx) {
		return layout.Dimensions{}
	}
	d.ok.Disabled = d.busy // until the server has answered
	d.ok.Label = d.okWord
	if d.view != alertViewMain {
		d.ok.Label = "Apply"
	}
	width := gtx.Constraints.Max.X
	f := alertForm{s: s, gtx: gtx, width: width, y: gtx.Dp(alertFirst)}
	switch d.view {
	case alertViewMessage:
		s.layoutAlertMessage(&f)
	case alertViewNotify:
		s.layoutAlertNotifications(&f)
	default:
		s.layoutAlertSettings(&f)
	}
	return layout.Dimensions{Size: image.Pt(width, f.y)}
}

// alertForm lays the dialog's rows out from the top down: y is where the next one starts, from the card's top.
type alertForm struct {
	s     *Shell
	gtx   layout.Context
	width int
	y     int
}

// col is where the controls' column starts, and how wide it is.
func (f *alertForm) col() (x, w int) {
	x = f.gtx.Dp(alertLabelCol)
	return x, f.width - x
}

// text draws s on one line from x with its middle at mid, cut off at w, and returns how wide it is.
func (f *alertForm) text(x, mid, w int, s string, st kit.TextStyle, col color.NRGBA) int {
	gtx, th := f.gtx, f.s.th
	h := th.Measure(gtx, "", st).Y
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, w), h)}
	defer op.Offset(image.Pt(x, mid-h/2)).Push(gtx.Ops).Pop()
	return th.Label(gtx, s, st, col).Size.X
}

// label draws a row's name in the labels' column, with its middle at mid.
func (f *alertForm) label(s string, mid int) {
	x, _ := f.col()
	f.text(0, mid, x-f.gtx.Dp(10), s, kit.Roomy, f.s.th.Muted)
}

// titled draws s at size in semi-bold on one line of lineHeight dp from at, cut off at w, and returns its width.
func (f *alertForm) titled(at image.Point, w int, s string, size unit.Sp, weight font.Weight, lineHeight unit.Dp, col color.NRGBA) int {
	gtx, th := f.gtx, f.s.th
	line := gtx.Dp(lineHeight)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(max(0, w), line)}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<16, line)}
	return min(th.Centred(gtx, s, size, weight, line, col).Size.X, max(0, w))
}

// iconButton draws one of the head's buttons at at: an icon of 18 in a box of 34, which has the hover's fill
// under the pointer.
func (f *alertForm) iconButton(a *kit.Area, at image.Point, ic *icons.Icon) {
	gtx, th := f.gtx, f.s.th
	side, icon := gtx.Dp(34), gtx.Dp(18)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	if a.Hovered() || a.Pressed() {
		kit.Fill(gtx, image.Rect(0, 0, side, side), gtx.Dp(8), th.Hover)
	}
	t := op.Offset(image.Pt((side-icon)/2, (side-icon)/2)).Push(gtx.Ops)
	ic.Draw(gtx, 18, th.Text)
	t.Pop()
	a.Layout(gtx, th, image.Pt(side, side), 8)
}

// head draws the dialog's head: the title, in the main view with what the alert is on after it, the close
// button, and in a view the back button before the title (49.11).
func (f *alertForm) head(title, subject string, back bool) {
	gtx, th, d := f.gtx, f.s.th, &f.s.alertsOf().dialog
	btn := gtx.Dp(34)
	x, top := 0, gtx.Dp(unit.Dp(20.5))
	if back {
		f.iconButton(&d.back, image.Pt(0, gtx.Dp(18)), icons.ChevronLeft)
		x, top = gtx.Dp(50), gtx.Dp(21)
	}
	f.iconButton(&d.shut, image.Pt(f.width-btn, gtx.Dp(19)), icons.Close)
	room := f.width - btn - gtx.Dp(12) - x
	w := f.titled(image.Pt(x, top), room, title, 20, font.SemiBold, 28, th.Text)
	if subject != "" {
		// The symbol, 16 sp, where TradingView's follows its logo (P: the gap; the dialog has no logo).
		gap := gtx.Dp(10)
		f.titled(image.Pt(x+w+gap, gtx.Dp(24)), room-w-gap, subject, 16, font.SemiBold, 24, th.Text)
	}
}

// at draws w at x in the controls' line at f.y, wd wide.
func (f *alertForm) at(x, wd int, w layout.Widget) layout.Dimensions {
	gtx := f.gtx
	gtx.Constraints = layout.Constraints{Min: image.Pt(wd, 0), Max: image.Pt(wd, 1<<20)}
	defer op.Offset(image.Pt(x, f.y)).Push(gtx.Ops).Pop()
	return w(gtx)
}

// line ends a line of controls h high.
func (f *alertForm) line(h int) { f.y += h + f.gtx.Dp(alertLineGap) }

// note draws a small text at x under the last line, and ends that line.
func (f *alertForm) note(x int, text string, col color.NRGBA) {
	gtx, th := f.gtx, f.s.th
	gtx.Constraints = layout.Constraints{Max: image.Pt(f.width-x, 1<<20)}
	at := op.Offset(image.Pt(x, f.y)).Push(gtx.Ops)
	h := th.Wrapped(gtx, text, kit.Small, col).Size.Y
	at.Pop()
	f.line(h)
}

// sel draws a select with options, wd wide.
func (f *alertForm) sel(x, wd int, sl *kit.Select, options []string) {
	sl.Options = options
	sl.Value = min(max(sl.Value, 0), max(len(options)-1, 0))
	sl.Width = unit.Dp(float32(wd) / f.gtx.Metric.PxPerDp)
	f.at(x, wd, func(gtx layout.Context) layout.Dimensions { return sl.Layout(gtx, f.s.th) })
}

// field draws a text field, wd wide.
func (f *alertForm) field(x, wd int, tf *kit.TextField) {
	tf.Width = unit.Dp(float32(wd) / f.gtx.Metric.PxPerDp)
	f.at(x, wd, func(gtx layout.Context) layout.Dimensions { return tf.Layout(gtx, f.s.th, &f.s.focus) })
}

// refused is the dialog's refusal when it is about the row named row, or "".
func (f *alertForm) refused(row string) string {
	if d := &f.s.alertsOf().dialog; d.refusedAt == row {
		return d.refusal
	}
	return ""
}

// refusalUnder says the dialog's refusal under the controls of the row named row.
func (f *alertForm) refusalUnder(row string) {
	if why := f.refused(row); why != "" {
		x, _ := f.col()
		f.note(x, why, f.s.th.Down)
	}
}

// textRow draws one of the rows under the line, its text's line of 18 from f.y: the row's name, and its text
// with a chevron after it, which together are the button. A refusal about the row is under it.
func (f *alertForm) textRow(name, value string, r *alertTextRow, chevron *icons.Icon, row string) {
	gtx, th := f.gtx, f.s.th
	x, w := f.col()
	mid := f.y + gtx.Dp(9)
	f.label(name, mid)
	icon, gap, pad := gtx.Dp(18), gtx.Dp(2), gtx.Dp(8)
	room := w - gap - icon
	tw := min(th.Measure(gtx, value, kit.Roomy).X, room)
	box := image.Rect(x-pad, mid-gtx.Dp(12), x+tw+gap+icon+gtx.Dp(3), mid+gtx.Dp(12))
	if r.area.Hovered() || r.area.Pressed() || r.menu.IsOpen(&f.s.host) {
		kit.Fill(gtx, box, gtx.Dp(4), th.Hover)
	}
	f.text(x, mid, room, value, kit.Roomy, th.Text)
	at := op.Offset(image.Pt(x+tw+gap, mid-icon/2)).Push(gtx.Ops)
	chevron.Draw(gtx, 18, th.Text)
	at.Pop()
	at = op.Offset(box.Min).Push(gtx.Ops)
	r.area.Label = name + ": " + value
	r.area.Layout(gtx, th, box.Size(), 4)
	at.Pop()
	f.y += gtx.Dp(alertTextStep)
	if why := f.refused(row); why != "" && row != "" {
		f.y -= gtx.Dp(8)
		f.note(x, why, th.Down)
		f.y += gtx.Dp(4)
	}
}

func sourceLabels(list []alertSource) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = x.Name
	}
	return out
}

// alertLink is the colour of "Add condition": tradingview.com's #5b9cf6 in the dark theme (49.11), and the
// accent in the light one (P: read in the dark theme only).
func (s *Shell) alertLink() color.NRGBA {
	if s.themeIndex() == 1 {
		return theme.Hex("#5b9cf6")
	}
	return s.th.Accent
}

// layoutAlertSettings is the dialog's main view: the condition, a line, and the rows under it.
func (s *Shell) layoutAlertSettings(f *alertForm) {
	d, th, gtx := &s.alertsOf().dialog, s.th, f.gtx
	f.head(d.title, d.subject, false)
	x, w := f.col()
	ctl, gap := gtx.Dp(alertControl), gtx.Dp(8)
	half := (w - gap) / 2

	f.label("Condition", f.y+ctl/2)
	if d.earnings {
		f.sel(x, half, &d.figure, d.figure.Options)
		f.sel(x+half+gap, w-half-gap, &d.when, d.when.Options)
		f.line(ctl)
		if when := earningsWhens[d.when.Value].ID; when != "published" {
			d.amount.Suffix = ""
			if when == "beats" || when == "misses" {
				d.amount.Suffix = "%"
			}
			f.field(x, half, &d.amount)
			f.line(ctl)
		}
		if d.lastReport != "" {
			f.note(x, d.lastReport, th.Muted)
		}
	} else {
		if len(d.conds) > 1 {
			// Each condition is a button with its preview, which shows its controls again.
			rm := gtx.Dp(28)
			for i := range d.conds {
				c := &d.conds[i]
				c.show.Label, c.show.On, c.show.Kind = d.preview(i), i == d.cur, kit.Toggle
				f.at(x, w-rm-gap, func(gtx layout.Context) layout.Dimensions { return c.show.Layout(gtx, th) })
				f.at(x+w-rm, rm, func(gtx layout.Context) layout.Dimensions { return c.remove.Layout(gtx, th) })
				f.line(ctl)
			}
		}
		d.cur = min(d.cur, len(d.conds)-1)
		c := &d.conds[d.cur]
		left := c.lefts[min(c.left.Value, len(c.lefts)-1)]
		if left.Kind == "financial" {
			pw := gtx.Dp(84)
			f.sel(x, w-pw-gap, &c.left, sourceLabels(c.lefts))
			f.sel(x+w-pw, pw, &c.period, alertPeriods)
		} else {
			f.sel(x, w, &c.left, sourceLabels(c.lefts))
		}
		f.line(ctl)
		f.sel(x, w, &c.op, choiceLabels(c.ops))
		f.line(ctl)
		opID := c.ops[c.op.Value].ID
		small := func(text string, x int) {
			at := op.Offset(image.Pt(x, f.y)).Push(gtx.Ops)
			th.Label(gtx, text, kit.Small, th.Muted)
			at.Pop()
		}
		// The two fields are 150 wide with 8 between them (49.11), which the column's halves are.
		switch {
		case channelOp(opID):
			small("Upper bound", x)
			small("Lower bound", x+half+gap)
			f.line(gtx.Sp(12) + gtx.Dp(2))
			f.field(x, half, &c.value)
			f.field(x+half+gap, w-half-gap, &c.value2)
		case movingOp(opID):
			small("Value", x)
			small("Bars", x+half+gap)
			f.line(gtx.Sp(12) + gtx.Dp(2))
			c.value.Suffix = ""
			if strings.HasSuffix(opID, "Pct") {
				c.value.Suffix = "%"
			}
			f.field(x, half, &c.value)
			f.field(x+half+gap, w-half-gap, &c.bars)
		default:
			c.value.Suffix = ""
			if c.rights[min(c.right.Value, len(c.rights)-1)].Kind == "value" {
				f.sel(x, half, &c.right, sourceLabels(c.rights))
				f.field(x+half+gap, w-half-gap, &c.value)
			} else {
				f.sel(x, w, &c.right, sourceLabels(c.rights))
			}
		}
		f.line(ctl)
		if d.match == "any" {
			f.note(x, "This alert fires when any of its conditions holds, as it was made. Alerts made here need all of theirs.", th.Muted)
		}
	}
	f.refusalUnder("condition")
	f.y += gtx.Dp(alertAddGap) - gtx.Dp(alertLineGap)

	if d.canAddCondition() {
		// "Add condition": a plus of 18 and the words 4 after it, in the link's colour (49.11).
		link, icon := s.alertLink(), gtx.Dp(18)
		at := op.Offset(image.Pt(x, f.y)).Push(gtx.Ops)
		icons.Plus.Draw(gtx, 18, link)
		at.Pop()
		tw := f.text(x+icon+gtx.Dp(4), f.y+icon/2, w-icon-gtx.Dp(4), "Add condition", kit.Roomy, link)
		at = op.Offset(image.Pt(x, f.y)).Push(gtx.Ops)
		d.add.Layout(gtx, th, image.Pt(icon+gtx.Dp(4)+tw, icon), 4)
		at.Pop()
		f.y += icon + gtx.Dp(alertAddGap)
	}
	line := max(1, gtx.Dp(1))
	kit.Fill(gtx, image.Rect(0, f.y, f.width, f.y+line), 0, th.Hover)
	f.y += line + gtx.Dp(alertTextPad)

	if !d.earnings {
		// The trigger shown is the one that is sent: one the alert can't have now, after its sides changed
		// under it (the market's figures came), becomes the nearest it can (possibleTrigger).
		ts := d.triggers()
		d.trigID = possibleTrigger(ts, d.trigID)
		name := ts[slices.IndexFunc(ts, func(t alertChoice) bool { return t.ID == d.trigID })].Name
		f.textRow("Trigger", name, &d.trigger, icons.ChevronDown, "trigger")
		if d.showsInterval() {
			f.textRow("Interval", tfName(d.tfs[min(d.tfAt, len(d.tfs)-1)]), &d.interval, icons.ChevronDown, "")
		}
	}
	f.textRow("Expiration", d.expiryText(), &d.expiry, icons.ChevronDown, "expires")
	f.textRow("Message", d.messageText(), &d.messageRow, icons.ChevronRight, "")
	f.textRow("Notifications", d.channelsText(), &d.notifyRow, icons.ChevronRight, "")
	if d.refusal != "" && d.refusedAt == "" {
		f.y -= gtx.Dp(8)
		f.note(0, d.refusal, th.Down)
		f.y += gtx.Dp(4)
	}
	// The last row's text ends 12 above where the next would start, and the body 22 under it.
	f.y += gtx.Dp(alertTextPad) - (gtx.Dp(alertTextStep) - gtx.Dp(18))
}

// defaultMessage is what the alert says when it has no message: its conditions in words, as the engine's.
func (d *alertDialog) defaultMessage() string {
	if d.earnings {
		return earningsFigures[d.figure.Value].Name + " " + earningsWhens[d.when.Value].Name
	}
	parts := make([]string, len(d.conds))
	for i := range d.conds {
		parts[i] = d.preview(i)
	}
	join := " and "
	if d.match == "any" {
		join = " or "
	}
	return strings.Join(parts, join)
}

// layoutAlertMessage is the view the Message row opens, "Edit message": the alert's name, its message in a
// box of 200, and the placeholders to add (49.11).
func (s *Shell) layoutAlertMessage(f *alertForm) {
	d, th, gtx := &s.alertsOf().dialog, s.th, f.gtx
	f.head("Edit message", "", true)
	ctl := gtx.Dp(alertControl)
	f.text(0, f.y+gtx.Dp(9), f.width, "Alert name", kit.Roomy, th.Muted)
	f.y += gtx.Dp(26)
	f.field(0, f.width, &d.name)
	f.y += ctl + gtx.Dp(16)
	f.text(0, f.y+gtx.Dp(9), f.width, "Message", kit.Roomy, th.Muted)
	f.y += gtx.Dp(26)

	d.message.Placeholder = d.defaultMessage()
	padX, padY := gtx.Dp(8), gtx.Dp(5)
	m := op.Record(gtx.Ops)
	dims := f.at(padX, f.width-2*padX, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return d.message.Layout(gtx, th, &s.focus)
	})
	text := m.Stop()
	h := max(gtx.Dp(alertMessageBox), dims.Size.Y+2*padY)
	kit.Border(gtx, image.Rect(0, f.y, f.width, f.y+h), gtx.Dp(8), th.Border)
	t := op.Offset(image.Pt(0, padY)).Push(gtx.Ops)
	text.Add(gtx.Ops)
	t.Pop()
	f.y += h + gtx.Dp(8)
	if why := f.refused("message"); why != "" {
		f.note(0, why, th.Down)
	}
	sel := f.at(0, f.width, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return d.placeholder.Layout(gtx, th)
	})
	f.y += sel.Size.Y + gtx.Dp(16)
}

// layoutAlertNotifications is the view the Notifications row opens: each way an alert tells of a fire as a
// checkbox with a line about it under it, in tradingview.com's order (49.5), and under one that is on what
// it needs. Send email and the schedule, which the engine can't honour, aren't there.
func (s *Shell) layoutAlertNotifications(f *alertForm) {
	d, th, gtx := &s.alertsOf().dialog, s.th, f.gtx
	f.head("Notifications", "", true)
	f.y = gtx.Dp(94)
	ctl := gtx.Dp(alertControl)
	row := func(c *kit.Checkbox, about string, controls func()) {
		f.at(0, f.width, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return c.Layout(gtx, th)
		})
		f.text(0, f.y+gtx.Dp(35), f.width, about, kit.Body, th.Muted)
		f.y += gtx.Dp(44)
		if c.Value && controls != nil {
			f.y += gtx.Dp(8)
			controls()
		}
		f.y += gtx.Dp(alertCheckStep - 44)
	}
	row(&d.app, "Shows the alert in the app when it fires.", nil)
	row(&d.toast, "Shows a card in the corner of the window.", nil)
	row(&d.hook, "Sends a POST request to this address when the alert fires.", func() {
		f.field(0, f.width, &d.webhook)
		f.y += ctl
		if why := f.refused("webhook"); why != "" {
			f.y += gtx.Dp(4)
			f.note(0, why, th.Down)
			f.y -= gtx.Dp(alertLineGap)
		}
	})
	if len(d.soundSel.Options) > 0 {
		row(&d.sound, "Plays a sound when the alert fires.", func() {
			// The sound, 150 wide, and 8 after it for how long it plays (TradingView's second is how often).
			sw := gtx.Dp(150)
			f.sel(0, sw, &d.soundSel, d.soundSel.Options)
			d.secs.Suffix = "s"
			f.field(sw+gtx.Dp(8), gtx.Dp(64), &d.secs)
			f.y += ctl
		})
	}
	row(&d.plain, "The webhook gets the message alone, as text.", nil)
	f.y -= gtx.Dp(alertCheckStep-44) - gtx.Dp(16)
}

// layoutAlertCustomDate is the popup "Custom date" opens (49.11): a back button and "Set custom date", the
// date and the time to type, the calendar, and a button that sets them.
func (s *Shell) layoutAlertCustomDate(gtx layout.Context) layout.Dimensions {
	d, th := &s.alertsOf().dialog, s.th
	dp := gtx.Dp
	pad, w := dp(12), dp(263)
	size := image.Pt(w+2*pad, dp(488))
	if gtx.Enabled() {
		for d.customBack.Clicked(gtx) {
			s.host.Close(&d.custom)
			return layout.Dimensions{Size: size}
		}
		if day, ok := d.cal.Picked(gtx); ok {
			d.pending, d.cal.Day = day, day
			d.dateField.SetText(day.Format(time.DateOnly))
			d.dateField.Invalid = false
		}
		// A day that is typed is the calendar's as soon as it reads as one.
		if day, err := time.Parse(time.DateOnly, strings.TrimSpace(d.dateField.Text())); err == nil && !day.Equal(d.pending) {
			d.pending, d.cal.Day = day, day
			d.cal.Show(day)
			d.dateField.Invalid = false
		}
		set := false
		for d.customSet.Clicked(gtx) {
			set = true
		}
		if _, ok := d.dateField.Submitted(gtx); ok {
			set = true
		}
		if _, ok := d.clock.Submitted(gtx); ok {
			set = true
		}
		if set && d.setCustomDate() {
			s.host.Close(&d.custom)
			return layout.Dimensions{Size: size}
		}
	}
	card, rad := image.Rectangle{Max: size}, dp(10)
	kit.Shadow(gtx, th, card, rad, th.Bg)
	kit.Fill(gtx, card, rad, th.FlyoutBg)
	if th.MenuEdge != th.MenuBg {
		kit.Border(gtx, card, rad, th.MenuEdge)
	}
	f := alertForm{s: s, gtx: gtx, width: w}
	origin := op.Offset(image.Pt(pad, 0)).Push(gtx.Ops)
	defer origin.Pop()
	f.iconButton(&d.customBack, image.Pt(0, pad), icons.ChevronLeft)
	f.titled(image.Pt(dp(38), dp(15)), w-dp(38), "Set custom date", 16, font.SemiBold, 28, th.Text)
	// The two fields, 125 wide with 13 between them.
	f.y = dp(66)
	fw := dp(125)
	f.field(0, fw, &d.dateField)
	f.field(w-fw, fw, &d.clock)
	now := d.now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	d.cal.Min = today
	f.y = dp(112)
	f.at(0, w, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return d.cal.Layout(gtx, th, today)
	})
	// The button: 40 high, in the main button's fill, "Set" and the day.
	f.y = dp(430)
	btn := image.Rect(0, f.y, w, f.y+dp(40))
	fill := th.ToggleOnBg
	if d.customSet.Hovered() || d.customSet.Pressed() {
		fill = th.PrimaryHover
	}
	kit.Fill(gtx, btn, dp(8), fill)
	word := "Set " + d.pending.Format(time.DateOnly)
	m := op.Record(gtx.Ops)
	tw := f.titled(image.Point{}, w, word, 16, font.Medium, 24, th.ToggleOnText)
	label := m.Stop()
	at := op.Offset(image.Pt((w-tw)/2, f.y+dp(8))).Push(gtx.Ops)
	label.Add(gtx.Ops)
	at.Pop()
	at = op.Offset(btn.Min).Push(gtx.Ops)
	d.customSet.Label = word
	d.customSet.Layout(gtx, th, btn.Size(), 8)
	at.Pop()
	return layout.Dimensions{Size: size}
}
