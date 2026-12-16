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

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
	"tradecraft/internal/state"
)

// The Create alert dialog. TradingView's needs an account and wasn't measured, so its look is a proposal
// (P, measurements 38) in the form of the indicator settings: the kit's dialog with the tabs Settings and
// Notifications. Its names are TradingView's (the operators, the triggers, "Open-ended alert", "Alert
// name", "Webhook URL"); the sentences are ours. What it sends is the engine's alert (internal/alerts).
//
// Opening it writes nothing. Create is one Add. Save is one Update of the keys whose controls were
// changed: the form is built once when the dialog opens and again at Save, and what differs is the patch,
// so a value the form writes another way than the alert has it isn't sent back.

// The dialog's sizes, in dp (P).
const (
	alertDialogWidth = 460 // the card
	alertLabelCol    = 112 // a row's label; its controls have the rest
	alertRowGap      = 12  // between two rows
	alertLineGap     = 8   // between two lines of controls of one row
	alertControl     = 34  // a control's height, the kit's Regular
	alertMessageMin  = 64  // the message's box at least
	alertCheckRow    = 38  // a row of Notifications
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
// interval (overview, decision 7). Every Time and Once Per Minute are the engine's oncePerMinute.
var (
	priceTriggers    = []alertChoice{{"once", "Only Once"}, {"oncePerMinute", "Every Time"}}
	intervalTriggers = []alertChoice{{"once", "Only Once"}, {"oncePerBar", "Once Per Bar"}, {"oncePerBarClose", "Once Per Bar Close"}, {"oncePerMinute", "Once Per Minute"}}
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

// The expiry's choices.
const (
	expiryOpen = "Open-ended alert"
	expiryDate = "On a date"
	expiryNext = "Next report"
)

// alertPlaceholders names what a message may hold for the engine to fill in at a fire (P).
const alertPlaceholders = "The alert fills in {{ticker}}, {{close}} and {{time}}."

// alertSource is something a condition's side can be.
type alertSource struct {
	Name string
	// Kind is "price", "study", "compare", "financial", "drawing", "value" (a number typed beside it) or
	// "saved" (a side of the alert being edited that the chart doesn't offer, kept as it is).
	Kind       string
	Side       json.RawMessage // nil for "value"
	Indicators json.RawMessage // a study's entry of the alert's indicators object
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
	// slot is the chart it was opened for, which it keeps until it closes; nil from a watchlist and from the
	// Alerts page's rows.
	slot      *slot
	editID    string // the alert being edited, "" for a new one
	was       rawObj // that alert
	base      json.RawMessage
	symbol    string
	watchlist string
	tf        string
	dec       int    // the decimals a price is written with
	match     string // "any" on an alert that has it
	listForm  bool   // the alert has a conditions list, as one with several conditions has
	earnings  bool
	metrics   []alertSource // the valuation figures, once the market answered for a stock

	dialog kit.Dialog
	tabs   kit.Tabs

	conds []condForm
	cur   int // the condition whose controls show
	add   kit.Button

	figure, when kit.Select // the earnings form
	amount       kit.TextField
	lastReport   string

	trigger  kit.Select
	trigID   string
	interval kit.Select

	expiry    kit.Select
	date      time.Time // the expiry's moment; zero for none yet
	dateBtn   kit.Button
	clock     kit.TextField // its time of day, HH:MM
	cal       kit.Calendar
	calOpen   bool
	name      kit.TextField
	message   kit.TextField
	wasNotify rawObj

	app, toast, sound, plain kit.Checkbox
	soundSel                 kit.Select
	secs                     kit.TextField
	webhook                  kit.TextField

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
		for _, out := range def.Outputs {
			side, inds := studyOperand(ind, out.Key)
			n := name
			if len(def.Outputs) > 1 {
				n += ": " + cmpOr(out.Label, out.Key)
			}
			studies = append(studies, alertSource{Name: n, Kind: "study", Side: side, Indicators: inds})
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
	d.sidesChanged()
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
	ts := d.triggers()
	if !slices.ContainsFunc(ts, func(t alertChoice) bool { return t.ID == d.trigID }) {
		d.trigID = ts[0].ID
	}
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

// expiryNames is the expiry select's options: no Open-ended on a watchlist alert (from TradingView's help
// pages, section 34.1), and Next report or Open-ended on an earnings alert (34.3).
func (d *alertDialog) expiryNames() []string {
	switch {
	case d.earnings:
		return []string{expiryNext, expiryOpen}
	case d.watchlist != "" && d.openWatch:
		return []string{expiryOpen, expiryDate}
	case d.watchlist != "":
		return []string{expiryDate}
	}
	return []string{expiryOpen, expiryDate}
}

// setExpiry picks option k of the expiry: a date starts a month from now (P).
func (d *alertDialog) setExpiry(k int) {
	d.expiry.Value = k
	if d.expiryNames()[k] == expiryDate && d.date.IsZero() {
		d.pickDate(d.now().AddDate(0, 1, 0))
	}
}

// now is the moment the dialog opened at, in the zone it shows times in.
func (d *alertDialog) now() time.Time { return d.opened }

// pickDate makes t the expiry.
func (d *alertDialog) pickDate(t time.Time) {
	d.date = t
	d.clock.SetText(t.Format("15:04"))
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
	d.earnings = seed.Earnings != "" && d.watchlist == ""
	d.conds = []condForm{d.newCond(s, seed.Left, cmpOr(seed.Op, seedOp), seed.Right, nil, 0, seed.Price)}
	if d.earnings {
		d.figure.Value = max(0, slices.IndexFunc(earningsFigures, func(c alertChoice) bool { return c.ID == seed.Earnings }))
	}
	d.trigID = "once"
	d.app.Value, d.toast.Value = true, true
	if names := s.soundNames(); len(names) > 0 {
		d.sound.Value = true
	}
	d.secs.SetText("2") // (P)
	s.showAlertDialog("Create alert on ", "Create")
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
	names := d.expiryNames()
	switch {
	case a.NextReport:
		d.expiry.Value = slices.Index(names, expiryNext)
	case !a.Expires.IsZero():
		d.expiry.Value = slices.Index(names, expiryDate)
		d.pickDate(a.Expires.In(s.alertZone()))
	default:
		d.expiry.Value = slices.Index(names, expiryOpen)
	}
	d.expiry.Value = max(0, d.expiry.Value)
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
	s.showAlertDialog("Edit alert on ", "Save")
	d.base, _ = d.build()
	if d.base == nil { // a field the form can't read: what is changed is told from the alert as it is
		d.base = d.was.bytes()
		d.refusal, d.refusedAt = "", ""
	}
	if d.was.has("trigger") {
		// The trigger as saved, which the one shown may not be (a price alert's oncePerBar from before the
		// engine refused it): a save sends the one shown.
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
	*d = alertDialog{dec: 2, opened: s.cfg.Now().In(s.alertZone()), seq: d.seq + 1}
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
	d.name.Placeholder = "Add a name"
	d.webhook.Placeholder = "https://"
	d.app.Label, d.toast.Label, d.sound.Label, d.plain.Label = "Notify in app", "Show toast notification", "Play sound", "Send plain text"
	if d.soundSel.Options == nil {
		d.soundSel.Options = s.soundNames()
	}
	d.figure.Options, d.when.Options = choiceLabels(earningsFigures), choiceLabels(earningsWhens)
	d.interval.Value = max(0, slices.Index(alertIntervals, d.tf))
	for _, tf := range alertIntervals {
		d.interval.Options = append(d.interval.Options, tfName(tf))
	}
	if !slices.Contains(alertIntervals, d.tf) && d.tf != "" { // an interval the list hasn't is kept
		d.interval.Options = append(d.interval.Options, tfName(d.tf))
		d.interval.Value = len(d.interval.Options) - 1
	}
	d.add = kit.Button{Label: "Add condition"}
	d.cancel = kit.Button{Label: "Cancel"}
	d.ok = kit.Button{Kind: kit.Primary, Label: ok}
	d.tabs.Labels = []string{"Settings", "Notifications"}
	d.dialog = kit.Dialog{
		Title: title + name, Width: alertDialogWidth, NoScrim: true, KeepTop: true,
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
		text += c.value.Text()
	} else {
		text += r.Name
	}
	switch {
	case channelOp(op.ID):
		text += " and " + c.value2.Text()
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
			if d.interval.Value < len(alertIntervals) {
				tf = alertIntervals[d.interval.Value]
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
	switch d.expiryNames()[min(d.expiry.Value, len(d.expiryNames())-1)] {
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
		at, err := time.Parse("15:04", strings.TrimSpace(d.clock.Text()))
		if d.clock.Invalid = err != nil; err != nil {
			return d.refuse("expires", "Type the time as hours and minutes, 14:30.")
		}
		y, m, day := d.date.Date()
		when := time.Date(y, m, day, at.Hour(), at.Minute(), d.date.Second(), 0, d.date.Location())
		if d.date.Hour() != at.Hour() || d.date.Minute() != at.Minute() {
			when = time.Date(y, m, day, at.Hour(), at.Minute(), 0, 0, d.date.Location())
		}
		a.set("expires", when.UTC().Format(time.RFC3339))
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
	n.set("webhook", strings.TrimSpace(d.webhook.Text()))
	if d.was.str("webhook") != "" { // today's browser version's own, which the engine falls back to
		a.set("webhook", strings.TrimSpace(d.webhook.Text()))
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

// showRefusal shows the tab the refusal's row is on.
func (d *alertDialog) showRefusal() {
	switch d.refusedAt {
	case "webhook":
		d.tabs.Selected = 1
	case "":
	default:
		d.tabs.Selected = 0
	}
}

// alertVolume is the alert volume of Settings › Alerts as a factor.
func (s *Shell) alertVolume() float64 {
	return min(max(s.alertSettings().volume/100, 0), 1)
}

// alertDialogEvents reads what was done in the dialog since the last frame; false when that closed it.
func (s *Shell) alertDialogEvents(gtx layout.Context) bool {
	d := &s.alertsOf().dialog
	d.tabs.Changed(gtx)
	for d.cancel.Clicked(gtx) {
		s.closeAlertDialog()
		return false
	}
	for d.ok.Clicked(gtx) {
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
		if c.left.Changed(gtx) || c.op.Changed(gtx) || c.right.Changed(gtx) {
			d.sidesChanged()
		}
		c.period.Changed(gtx)
		if d.trigger.Changed(gtx) {
			d.trigID = d.triggers()[d.trigger.Value].ID
		}
		d.interval.Changed(gtx)
	}
	if d.expiry.Changed(gtx) {
		d.setExpiry(d.expiry.Value)
	}
	for d.dateBtn.Clicked(gtx) {
		d.calOpen = !d.calOpen
		if d.calOpen && !d.date.IsZero() {
			d.cal.Day = d.date
			d.cal.Show(d.date)
		}
	}
	if day, ok := d.cal.Picked(gtx); ok {
		at := d.date
		if at.IsZero() {
			at = d.now()
		}
		d.pickDate(time.Date(day.Year(), day.Month(), day.Day(), at.Hour(), at.Minute(), 0, 0, at.Location()))
		d.cal.Day, d.calOpen = day, false
	}
	d.app.Changed(gtx)
	d.toast.Changed(gtx)
	d.plain.Changed(gtx)
	// A sound that is picked plays once, at the alert volume.
	if on := d.sound.Changed(gtx); on && !d.sound.Value {
		s.stopSound()
	} else if picked := d.soundSel.Changed(gtx); (on || picked) && d.soundSel.Value < len(d.soundSel.Options) {
		s.previewSound(Notification{Sound: d.soundSel.Options[d.soundSel.Value], Volume: s.alertVolume()})
	}
	return true
}

// layoutAlertDialog is the dialog's body: the tabs, and the rows of the selected one.
func (s *Shell) layoutAlertDialog(gtx layout.Context) layout.Dimensions {
	d, th := &s.alertsOf().dialog, s.th
	if sd, ok := s.onSlotLayout(d.slot, gtx, s.layoutAlertDialog); ok {
		return sd
	}
	if gtx.Enabled() && !s.alertDialogEvents(gtx) {
		return layout.Dimensions{}
	}
	d.ok.Disabled = d.busy // until the server has answered
	width := gtx.Constraints.Max.X
	y := d.tabs.Layout(gtx, th).Size.Y + gtx.Dp(setPadY)
	f := alertForm{s: s, gtx: gtx, width: width, y: y}
	if d.tabs.Selected == 1 {
		s.layoutAlertNotifications(&f)
	} else {
		s.layoutAlertSettings(&f)
	}
	if d.refusal != "" && d.refusedAt == "" {
		f.note(0, d.refusal, th.Down)
	}
	return layout.Dimensions{Size: image.Pt(width, f.y+gtx.Dp(setPadY)-gtx.Dp(alertRowGap))}
}

// alertForm lays the dialog's rows out from the top down.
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

// label draws a row's label at the row's first line.
func (f *alertForm) label(text string) {
	gtx, th := f.gtx, f.s.th
	x, _ := f.col()
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(x-gtx.Dp(8), gtx.Dp(alertControl))}
	m := op.Record(gtx.Ops)
	dims := th.Label(lgtx, text, kit.Roomy, th.Text)
	drawn := m.Stop()
	at := op.Offset(image.Pt(0, f.y+(gtx.Dp(alertControl)-dims.Size.Y)/2)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	at.Pop()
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

// end ends a row: the gap between rows in place of the one between lines.
func (f *alertForm) end() { f.y += f.gtx.Dp(alertRowGap) - f.gtx.Dp(alertLineGap) }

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

// refusalUnder says the dialog's refusal under the row named row.
func (f *alertForm) refusalUnder(row string) {
	if d := &f.s.alertsOf().dialog; d.refusal != "" && d.refusedAt == row {
		x, _ := f.col()
		f.note(x, d.refusal, f.s.th.Down)
	}
}

func sourceLabels(list []alertSource) []string {
	out := make([]string, len(list))
	for i, x := range list {
		out[i] = x.Name
	}
	return out
}

// layoutAlertSettings is the Settings tab.
func (s *Shell) layoutAlertSettings(f *alertForm) {
	d, th, gtx := &s.alertsOf().dialog, s.th, f.gtx
	x, w := f.col()
	ctl, gap := gtx.Dp(alertControl), gtx.Dp(8)
	half := (w - gap) / 2

	f.label("Condition")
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
		if d.canAddCondition() {
			f.at(x, w, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return d.add.Layout(gtx, th)
			})
			f.line(ctl)
		}
	}
	f.refusalUnder("condition")
	f.end()

	if !d.earnings {
		f.label("Trigger")
		ts := d.triggers()
		d.trigger.Value = max(0, slices.IndexFunc(ts, func(t alertChoice) bool { return t.ID == d.trigID }))
		if d.showsInterval() {
			f.sel(x, half, &d.trigger, choiceLabels(ts))
			f.sel(x+half+gap, w-half-gap, &d.interval, d.interval.Options)
		} else {
			f.sel(x, w, &d.trigger, choiceLabels(ts))
		}
		f.line(ctl)
		f.refusalUnder("trigger")
		f.end()
	}

	f.label("Expiration")
	names := d.expiryNames()
	dated := names[min(d.expiry.Value, len(names)-1)] == expiryDate
	if len(names) > 1 || !dated {
		f.sel(x, w, &d.expiry, names)
		f.line(ctl)
	}
	if dated {
		cw := gtx.Dp(72)
		d.dateBtn.Label = "Pick a date"
		if !d.date.IsZero() {
			d.dateBtn.Label = d.date.Format("Mon 2 Jan 2006")
		}
		f.at(x, w-cw-gap, func(gtx layout.Context) layout.Dimensions { return d.dateBtn.Layout(gtx, th) })
		f.field(x+w-cw, cw, &d.clock)
		f.line(ctl)
		if d.calOpen {
			d.cal.Min = s.today()
			dims := f.at(x, w, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return d.cal.Layout(gtx, th, s.today())
			})
			f.line(dims.Size.Y)
		}
	}
	f.refusalUnder("expires")
	f.end()

	f.label("Alert name")
	f.field(x, w, &d.name)
	f.line(ctl)
	f.end()

	f.label("Message")
	d.message.Placeholder = d.defaultMessage()
	pad := gtx.Dp(8)
	m := op.Record(gtx.Ops)
	dims := f.at(x+pad, w-2*pad, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return d.message.Layout(gtx, th, &s.focus)
	})
	text := m.Stop()
	h := max(gtx.Dp(alertMessageMin), dims.Size.Y+2*pad)
	box := image.Rect(x, f.y, x+w, f.y+h)
	kit.Border(gtx, box, gtx.Dp(8), th.Border)
	t := op.Offset(image.Pt(0, pad)).Push(gtx.Ops)
	text.Add(gtx.Ops)
	t.Pop()
	f.line(h)
	f.note(x, alertPlaceholders, th.Muted)
	f.refusalUnder("message")
	f.end()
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

// layoutAlertNotifications is the Notifications tab.
func (s *Shell) layoutAlertNotifications(f *alertForm) {
	d, th, gtx := &s.alertsOf().dialog, s.th, f.gtx
	row, ctl, gap := gtx.Dp(alertCheckRow), gtx.Dp(alertControl), gtx.Dp(8)
	check := func(c *kit.Checkbox) int {
		dims := f.at(0, f.width, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			defer op.Offset(image.Pt(0, (ctl-gtx.Dp(18))/2)).Push(gtx.Ops).Pop()
			return c.Layout(gtx, th)
		})
		return dims.Size.X
	}
	check(&d.app)
	f.y += row
	check(&d.toast)
	f.y += row
	if len(d.soundSel.Options) > 0 {
		used := check(&d.sound) + 2*gap
		if d.sound.Value {
			sw := gtx.Dp(64)
			f.sel(used, f.width-used-sw-gap, &d.soundSel, d.soundSel.Options)
			d.secs.Suffix = "s"
			f.field(f.width-sw, sw, &d.secs)
		}
		f.y += row
	}
	f.y += gtx.Dp(4)
	x, w := f.col()
	f.label("Webhook URL")
	f.field(x, w, &d.webhook)
	f.line(ctl)
	f.refusalUnder("webhook")
	check(&d.plain)
	f.y += row
	f.y += gtx.Dp(alertRowGap)
}
