package shell

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/market"
)

// The Create alert dialog (P: TradingView's needs an account and wasn't measured; measurements 38). What
// it is tested against, top to bottom, on the Settings tab of a price alert, then on Notifications.
var (
	alertSettingsRows      = []string{"Condition", "Trigger", "Expiration", "Alert name", "Message"}
	alertNotificationsRows = []string{"Notify in app", "Show toast notification", "Play sound", "Webhook URL", "Send plain text"}
	alertOperators         = []string{"Crossing", "Crossing Up", "Crossing Down", "Greater Than", "Less Than", "Entering Channel",
		"Exiting Channel", "Inside Channel", "Outside Channel", "Moving Up", "Moving Down", "Moving Up %", "Moving Down %"}
	valuationNames = []string{"Market cap", "P/E", "PEG", "P/B", "Price to tangible book", "P/S", "Price to cash flow",
		"Price to free cash flow", "Dividend yield %", "Buyback yield %", "Earnings yield %"}
)

// figuresMarket answers Metrics and Calendar, the two the dialog asks.
type figuresMarket struct {
	market.Source
	stocks map[string]bool
}

func (m figuresMarket) Metrics(_ context.Context, symbol string) ([]market.Metric, error) {
	if !m.stocks[symbol] {
		return nil, errors.New("not a stock")
	}
	out := []market.Metric{{ID: "total_revenue", Name: "Total revenue"}, {ID: "earnings_per_share_diluted", Name: "EPS"}}
	for _, id := range alertValuation {
		out = append(out, market.Metric{ID: id.id, Name: id.name})
	}
	return out, nil
}

func (m figuresMarket) Calendar(context.Context, market.CalendarQuery) (market.CalendarPage, error) {
	a, e := 1.64, 1.6
	return market.CalendarPage{Rows: []market.CalendarRow{{Time: testStart.Add(-24 * time.Hour), Symbol: "US:AAPL", EPSActual: &a, EPSEstimate: &e}}}, nil
}

// dialogShell is a shell on the seeds' state with fa's alerts, two sounds and a market that knows US:AAPL as a stock.
func dialogShell(t *testing.T, fa *alertsFake, more ...func(*Config)) (*testShell, *fakeNotifier) {
	t.Helper()
	n := &fakeNotifier{}
	ts := openTestShellWith(t, seedState, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Alerts, c.Notifier = fa, n
		c.Market = figuresMarket{stocks: map[string]bool{"US:AAPL": true}}
		for _, f := range more {
			f(c)
		}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	waitForStudies(t, ts)
	return ts, n
}

func (ts *testShell) alertDialog() *alertDialog { return &ts.alertsOf().dialog }

// open opens the dialog from seed and lays it out.
func (ts *testShell) openAlert(t *testing.T, seed alertSeed) *alertDialog {
	t.Helper()
	ts.openAlertDialog(seed)
	ts.w.Frame()
	ts.settleAlerts(t)
	d := ts.alertDialog()
	if !d.open {
		t.Fatal("the dialog didn't open")
	}
	return d
}

// dialogLabels is the texts the dialog shows, top to bottom and left to right.
func (ts *testShell) dialogLabels() []string {
	r := ts.alertDialog().dialog.Rect()
	var texts []kittest.Text
	for _, x := range ts.w.Texts() {
		if x.Bounds.In(r) {
			texts = append(texts, x)
		}
	}
	slices.SortStableFunc(texts, func(a, b kittest.Text) int {
		if a.Bounds.Min.Y != b.Bounds.Min.Y {
			return a.Bounds.Min.Y - b.Bounds.Min.Y
		}
		return a.Bounds.Min.X - b.Bounds.Min.X
	})
	var out []string
	for _, x := range texts {
		out = append(out, x.Text)
	}
	return out
}

// inOrder is whether want's strings are in got, in that order.
func inOrder(got, want []string) bool {
	i := 0
	for _, g := range got {
		if i < len(want) && g == want[i] {
			i++
		}
	}
	return i == len(want)
}

// prefixed is whether list has, in this order, an entry starting with each of want.
func prefixed(list []string, want ...string) bool {
	i := 0
	for _, g := range list {
		if i < len(want) && strings.HasPrefix(g, want[i]) {
			i++
		}
	}
	return i == len(want)
}

func choiceNames(cs []alertChoice) (out []string) {
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func sourceNames(ss []alertSource) (out []string) {
	for _, x := range ss {
		out = append(out, x.Name)
	}
	return out
}

func built(t *testing.T, d *alertDialog) map[string]any {
	t.Helper()
	raw, ok := d.build()
	if !ok {
		t.Fatalf("the form can't be sent: %q", d.refusal)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestTheDialogsControlsInOrder(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 101.5))
	got := ts.dialogLabels()
	want := slices.Concat([]string{"Create alert on BTCUSDT", "Settings", "Notifications"}, alertSettingsRows, []string{"Cancel", "Create"})
	if !inOrder(got, want) {
		t.Fatalf("the dialog shows %q, want in order %q", got, want)
	}
	if !slices.Contains(got, "BTCUSDT") || !slices.Contains(got, "Crossing") || !slices.Contains(got, "Value") || !slices.Contains(got, "Only Once") || !slices.Contains(got, "Open-ended alert") {
		t.Errorf("the price alert's controls aren't shown as seeded: %q", got)
	}
	if got := d.conds[0].value.Text(); got != fmtNum(101.5, ts.chart.Decimals()) {
		t.Errorf("the value field has %q", got)
	}
	d.tabs.Selected = 1
	ts.w.Frame()
	if got := ts.dialogLabels(); !inOrder(got, alertNotificationsRows) {
		t.Errorf("Notifications shows %q, want in order %q", got, alertNotificationsRows)
	}
	if w := d.dialog.Rect().Dx(); w != alertDialogWidth {
		t.Errorf("the dialog is %d wide, want %d", w, alertDialogWidth)
	}
}

func TestTheConditionSourceLists(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 101.5))
	c := &d.conds[0]
	// The left side: the symbol's price, each study's outputs, the compares. BTCUSDT isn't a stock: no figures.
	left := sourceNames(c.lefts)
	if !prefixed(left, "BTCUSDT", "EMA", "MACD", "MACD", "MACD", "MSFT") || !slices.ContainsFunc(left, func(s string) bool { return strings.HasSuffix(s, ": Signal") }) {
		t.Errorf("the left side offers %q", left)
	}
	for _, n := range valuationNames {
		if slices.Contains(left, n) {
			t.Errorf("a crypto pair is offered %q", n)
		}
	}
	// The right side: a value, the price's other fields aside, the studies' outputs and each drawing that can
	// carry an alert, by its tool's name.
	right := sourceNames(c.rights)
	if !prefixed(right, "Value", "BTCUSDT", "EMA", "MACD", "Trendline", "Ray", "Extended line", "Horizontal ray", "Parallel channel") {
		t.Errorf("the right side offers %q", right)
	}
	// A Text takes no alert, and a Horizontal line is its price: a value, not a line.
	if slices.Contains(right, "Text") || slices.Contains(right, "Horizontal line") {
		t.Errorf("a Text or a Horizontal line is offered as a line: %q", right)
	}
}

func TestFinancialOperandListsOnlyValuationMetrics(t *testing.T) {
	stock := strings.Replace(seedState, `"symbol":"BINANCE:BTCUSDT","tf":"1h","watch`, `"symbol":"US:AAPL","tf":"1D","watch`, 1)
	stock = strings.Replace(stock, `"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"`, `"panes":[{"symbol":"US:AAPL","tf":"1D"`, 1)
	n := &fakeNotifier{}
	ts := openTestShellWith(t, stock, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Alerts, c.Notifier, c.Market = &alertsFake{}, n, figuresMarket{stocks: map[string]bool{"US:AAPL": true}}
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.settleAlerts(t)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 200))
	left := sourceNames(d.conds[0].lefts)
	var figures []string
	for _, x := range d.conds[0].lefts {
		if x.Kind == "financial" {
			figures = append(figures, x.Name)
		}
	}
	if !slices.Equal(figures, valuationNames) {
		t.Fatalf("a stock is offered the figures %q, want the eleven %q", figures, valuationNames)
	}
	for _, no := range []string{"Total revenue", "EPS", "Revenue"} {
		if slices.Contains(left, no) {
			t.Errorf("%q is offered as an operand", no)
		}
	}
	d.setLeft(0, slices.Index(left, "P/E"))
	a := built(t, d)
	if l, _ := json.Marshal(a["left"]); string(l) != `{"financial":"price_earnings","period":"TTM"}` {
		t.Errorf("P/E is sent as %s", l)
	}
	if got := choiceNames(d.triggers()); len(got) != 4 {
		t.Errorf("an alert on a figure has the triggers %q", got)
	}
}

func TestTheEarningsAlertForm(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	sd := seedBase(ts.cur())
	sd.Symbol, sd.Earnings = "US:AAPL", "eps"
	d := ts.openAlert(t, sd)
	if !d.earnings || !slices.Equal(d.figure.Options, []string{"EPS", "Revenue"}) ||
		!slices.Equal(d.when.Options, []string{"Published", "Beats estimates by", "Misses estimates by", "Greater than", "Less than"}) {
		t.Fatalf("the earnings form is %v %q %q", d.earnings, d.figure.Options, d.when.Options)
	}
	if got := d.expiryNames(); !slices.Equal(got, []string{"Next report", "Open-ended alert"}) {
		t.Errorf("its expiry offers %q", got)
	}
	if d.canAddCondition() {
		t.Error("an earnings alert is offered Add condition")
	}
	if a := built(t, d); a["expires"] != "nextReport" || a["symbol"] != "US:AAPL" {
		t.Errorf("Published sends %v", a)
	} else if c, _ := json.Marshal(a["conditions"]); string(c) != `[{"figure":"eps","when":"published"}]` {
		t.Errorf("Published sends the condition %s", c)
	}
	d.figure.Value, d.when.Value = 1, 1
	d.whenChanged()
	if got := d.amount.Text(); got != "1" {
		t.Errorf("Beats estimates by starts at %q %%, want 1", got)
	}
	d.amount.SetText("2.5")
	d.expiry.Value = 1
	a := built(t, d)
	if c, _ := json.Marshal(a["conditions"]); string(c) != `[{"figure":"revenue","value":2.5,"when":"beats"}]` || a["expires"] != nil {
		t.Errorf("Revenue beating by 2.5 %% sends %s expiring %v", c, a["expires"])
	}
	ts.w.Frame()
	if got := ts.dialogLabels(); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "1.64") && strings.Contains(s, "1.6") }) {
		t.Errorf("the last report's actual and estimate aren't shown: %q", got)
	}
	ts.closeAlertDialog()
	// Not on a watchlist.
	wl := ts.seedFromWatchlist("Main")
	wl.Earnings = "eps"
	if d := ts.openAlert(t, wl); d.earnings {
		t.Error("a watchlist alert has the earnings form")
	}
}

func TestTheOperatorsAreTradingViews(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 101.5))
	if got := choiceNames(d.conds[0].ops); !slices.Equal(got, alertOperators) {
		t.Errorf("the operators are %q, want %q", got, alertOperators)
	}
	for _, c := range d.conds[0].ops {
		if c.ID == ">=" || c.ID == "<=" {
			t.Errorf("%s is offered", c.ID)
		}
	}
}

func TestAChannelOperatorAsksTwoValues(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.setOp(0, "insideChannel")
	ts.w.Frame()
	if got := ts.dialogLabels(); !inOrder(got, []string{"Upper bound", "Lower bound"}) {
		t.Fatalf("a channel shows %q", got)
	}
	c := &d.conds[0]
	c.value.SetText("110")
	c.value2.SetText("90")
	a := built(t, d)
	if a["op"] != "insideChannel" || a["right"] != 110.0 || a["right2"] != 90.0 {
		t.Errorf("the channel is sent as %v", a)
	}
	c.value2.SetText("")
	if _, ok := d.build(); ok || !c.value2.Invalid {
		t.Error("a channel without its other bound was sent")
	}
}

func TestAMovingOperatorAsksBars(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.setOp(0, "movingUpPct")
	ts.w.Frame()
	if got := ts.dialogLabels(); !inOrder(got, []string{"Value", "Bars"}) {
		t.Fatalf("a moving operator shows %q", got)
	}
	c := &d.conds[0]
	c.value.SetText("5")
	c.bars.SetText("10")
	a := built(t, d)
	if a["op"] != "movingUpPct" || a["right"] != 5.0 || a["bars"] != 10.0 {
		t.Errorf("the move is sent as %v", a)
	}
	// The engine counts the price moving by a value as a price alert, with its two triggers; the bars are
	// of an interval, which the dialog shows and sends.
	if got := choiceNames(d.triggers()); len(got) != 2 || !d.showsInterval() || a["tf"] != "1h" {
		t.Errorf("its triggers are %q, the interval shown: %v, sent: %v", got, d.showsInterval(), a["tf"])
	}
}

func TestPriceAlertTriggers(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	if got := choiceNames(d.triggers()); !slices.Equal(got, []string{"Only Once", "Every Time"}) {
		t.Errorf("a price alert's triggers are %q", got)
	}
	if d.showsInterval() {
		t.Error("a price alert shows an interval")
	}
	d.setTrigger("oncePerMinute")
	a := built(t, d)
	if _, has := a["tf"]; has || a["trigger"] != "oncePerMinute" {
		t.Errorf("Every Time is sent as %v", a)
	}
}

func TestIntervalAlertTriggers(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	for what, sd := range map[string]alertSeed{"study": ts.seedFromStudy(ts.cur(), "u1"), "drawing": ts.seedFromDrawing(ts.cur(), "t1")} {
		d := ts.openAlert(t, sd)
		if got := choiceNames(d.triggers()); !slices.Equal(got, []string{"Only Once", "Once Per Bar", "Once Per Bar Close", "Once Per Minute"}) {
			t.Errorf("from a %s the triggers are %q", what, got)
		}
		if !d.showsInterval() || d.interval.Options[d.interval.Value] != "1 hour" {
			t.Errorf("from a %s the interval is %v %q", what, d.showsInterval(), d.interval.Options[d.interval.Value])
		}
		d.setTrigger("oncePerBarClose")
		if a := built(t, d); a["tf"] != "1h" || a["trigger"] != "oncePerBarClose" {
			t.Errorf("from a %s it is sent as %v", what, a)
		}
		ts.closeAlertDialog()
		ts.w.Frame()
	}
}

func TestAddConditionUpToFive(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	for i := 0; i < 4; i++ {
		if !d.canAddCondition() {
			t.Fatalf("with %d conditions another isn't offered", len(d.conds))
		}
		d.addCondition()
	}
	if len(d.conds) != 5 || d.canAddCondition() {
		t.Fatalf("there are %d conditions and a sixth is offered: %v", len(d.conds), d.canAddCondition())
	}
	if got := choiceNames(d.triggers()); len(got) != 4 {
		t.Errorf("with several conditions the triggers are %q", got)
	}
	ts.w.Frame()
	// Each is a button with its preview, which opens it again.
	labels := ts.dialogLabels()
	if n := len(slices.DeleteFunc(slices.Clone(labels), func(s string) bool { return !strings.HasPrefix(s, "BTCUSDT Crossing") })); n != 5 {
		t.Fatalf("%d conditions are shown by their preview: %q", n, labels)
	}
	r, ok := ts.w.Find("BTCUSDT Crossing " + fmtNum(100, ts.chart.Decimals()))
	if !ok {
		t.Fatalf("the first condition's button isn't shown: %q", labels)
	}
	ts.w.Click(float32(r.Min.X+4), float32(r.Min.Y+4))
	ts.w.Frame()
	if d.cur != 0 {
		t.Errorf("a click on the first condition's button opens condition %d", d.cur)
	}
	a := built(t, d)
	conds, _ := a["conditions"].([]any)
	if len(conds) != 5 || a["tf"] != "1h" {
		t.Errorf("five conditions are sent as %v", a)
	}
	if _, has := a["match"]; has {
		t.Errorf("a new alert says how its conditions match: %v", a["match"])
	}
}

// P until TM4: the multi-condition help page doesn't mention watchlists; TradingView's blog says they can't have one.
func TestNoAddConditionOnAWatchlist(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromWatchlist("Main"))
	if d.canAddCondition() {
		t.Error("a watchlist alert is offered Add condition")
	}
	if got := ts.dialogLabels(); slices.Contains(got, "Add condition") || !slices.Contains(got, "Create alert on Main") {
		t.Errorf("the watchlist's dialog shows %q", got)
	}
}

const anyAlert = `{"id":"any1","symbol":"BINANCE:BTCUSDT","tf":"1h","left":"close","op":">","right":1,
	"conditions":[{"left":"close","op":">","right":1},{"left":"close","op":"<=","right":9}],"match":"any","indicators":{},
	"trigger":"oncePerBar","webhook":"","message":"","active":true,"fired":3}`

func TestAnAnyAlertKeepsAny(t *testing.T) {
	fa := &alertsFake{}
	fa.put(anyAlert)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("any1")
	ts.w.Frame()
	d := ts.alertDialog()
	if !d.open || len(d.conds) != 2 {
		t.Fatalf("the dialog has %d conditions", len(d.conds))
	}
	if got := ts.dialogLabels(); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "any of") }) || !slices.Contains(got, "Edit alert on BTCUSDT") {
		t.Errorf("the dialog doesn't say that any condition fires it: %q", got)
	}
	// Its <= is kept and shown, though a new alert isn't offered it.
	if op := d.conds[1].ops[d.conds[1].op.Value]; op.ID != "<=" {
		t.Errorf("the second condition's operator is %+v", op)
	}
	d.name.SetText("renamed")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	calls := fa.said()
	if len(calls) != 1 || calls[0] != `update any1 {"name":"renamed"}` {
		t.Fatalf("the save asked %q", calls)
	}
	if v, _ := ts.alertsOf().alertByID("any1"); v.Match != "any" || v.Conds[1].Op != "<=" {
		t.Errorf("after the save the alert is %s", v.Raw)
	}
}

func TestExpirationOpenEndedForOtherAlerts(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	if got := d.expiryNames(); !slices.Equal(got, []string{"Open-ended alert", "On a date"}) || d.expiry.Value != 0 {
		t.Fatalf("a chart alert's expiry offers %q and starts on %d", got, d.expiry.Value)
	}
	if a := built(t, d); a["expires"] != nil {
		t.Errorf("open-ended is sent as %v", a["expires"])
	} else if _, has := a["expires"]; !has {
		t.Error("open-ended isn't said")
	}
	d.setExpiry(1)
	want := testStart.AddDate(0, 1, 0)
	if !d.date.Equal(want) {
		t.Errorf("a date starts a month from now: %v, want %v", d.date, want)
	}
	if a := built(t, d); a["expires"] != want.UTC().Format(time.RFC3339) {
		t.Errorf("the date is sent as %v", a["expires"])
	}
}

func TestWatchlistExpirationHasNoOpenEnded(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromWatchlist("Main"))
	if got := d.expiryNames(); !slices.Equal(got, []string{"On a date"}) {
		t.Fatalf("a watchlist alert's expiry offers %q", got)
	}
	if !d.date.IsZero() {
		t.Fatalf("it starts with the date %v", d.date)
	}
	d.conds[0].value.SetText("100") // a list has no price to start from
	if _, ok := d.build(); ok || d.refusedAt != "expires" {
		t.Errorf("a watchlist alert without a date was sent (refusal at %q)", d.refusedAt)
	}
	d.pickDate(testStart.AddDate(0, 0, 7))
	a := built(t, d)
	if a["watchlist"] != "Main" || a["expires"] == nil {
		t.Errorf("with a date it is sent as %v", a)
	}
}

func TestTheNameAndMessage(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	got := ts.dialogLabels()
	if !slices.ContainsFunc(got, func(s string) bool {
		return strings.Contains(s, "{{ticker}}") && strings.Contains(s, "{{close}}") && strings.Contains(s, "{{time}}")
	}) {
		t.Errorf("the message's placeholders aren't named: %q", got)
	}
	d.name.SetText(" BTC at 100 ")
	d.message.SetText("{{ticker}} is at {{close}}")
	a := built(t, d)
	if a["name"] != "BTC at 100" || a["message"] != "{{ticker}} is at {{close}}" {
		t.Errorf("the name and message are sent as %q and %q", a["name"], a["message"])
	}
}

func TestNotificationsDefaults(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	a := built(t, d)
	n, _ := json.Marshal(a["notify"])
	if string(n) != `{"app":true,"plainText":false,"sound":"Bell","soundSecs":2,"toast":true,"webhook":""}` {
		t.Errorf("the notifications start as %s", n)
	}
	d.sound.Value = false
	d.webhook.SetText("https://example.com/hook")
	d.plain.Value = true
	a = built(t, d)
	n, _ = json.Marshal(a["notify"])
	if string(n) != `{"app":true,"plainText":true,"sound":"","soundSecs":2,"toast":true,"webhook":"https://example.com/hook"}` {
		t.Errorf("changed, they are %s", n)
	}
}

func TestCreateIsOneAdd(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	ts.openAlertDialog(ts.seedFromChart(ts.cur(), 100))
	ts.w.Frame()
	if calls := fa.said(); len(calls) != 0 {
		t.Fatalf("opening the dialog asked %q", calls)
	}
	r, ok := ts.w.FindButton("Create")
	if !ok {
		t.Fatal("no Create button")
	}
	ts.w.Click(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2))
	ts.w.Frame()
	ts.settleAlerts(t)
	calls := fa.said()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], `add {"symbol":"BINANCE:BTCUSDT","left":"close","op":"crosses","right":100,`) {
		t.Fatalf("Create asked %q", calls)
	}
	if ts.alertDialog().open || len(ts.alertsOf().list) != 1 {
		t.Errorf("after Create the dialog is open: %v, and the list has %d", ts.alertDialog().open, len(ts.alertsOf().list))
	}
}

func TestSaveIsOneUpdateOfTheChange(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"p1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"match":"all","indicators":{},
		"trigger":"once","webhook":"","message":"","active":true,"fired":4,"expires":null,"later":[1,2],
		"notify":{"app":true,"toast":true,"sound":"Chime","soundSecs":5,"webhook":"","plainText":false,"mine":1}}`)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("p1")
	ts.w.Frame()
	d := ts.alertDialog()
	if got := ts.dialogLabels(); !inOrder(got, []string{"Edit alert on BTCUSDT", "Cancel", "Save"}) {
		t.Fatalf("the edit dialog shows %q", got)
	}
	if d.soundSel.Options[d.soundSel.Value] != "Chime" || d.secs.Text() != "5" {
		t.Errorf("the alert's sound isn't shown: %q for %q s", d.soundSel.Options[d.soundSel.Value], d.secs.Text())
	}
	// Saved as it is: nothing is sent.
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 0 {
		t.Fatalf("a save without a change asked %q", calls)
	}
	ts.editAlert("p1")
	ts.w.Frame()
	d = ts.alertDialog()
	d.conds[0].value.SetText("105")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update p1 {"right":105}` {
		t.Fatalf("the save asked %q", calls)
	}
	if v, _ := ts.alertsOf().alertByID("p1"); v.Fired != 4 || !strings.Contains(string(v.Raw), `"later":[1,2]`) || !strings.Contains(string(v.Raw), `"mine":1`) {
		t.Errorf("after the save the alert is %s", v.Raw)
	}
}

func TestAServerRefusalShowsInTheDialog(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.webhook.SetText("ftp://nowhere")
	fa.fail = errors.New("Webhook must be an http(s) URL")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	ts.w.Frame()
	if !d.open || d.refusal != "Webhook must be an http(s) URL" || d.refusedAt != "webhook" || d.tabs.Selected != 1 {
		t.Fatalf("after the refusal: open %v, %q at %q, tab %d", d.open, d.refusal, d.refusedAt, d.tabs.Selected)
	}
	labels := ts.dialogLabels()
	at, said := slices.Index(labels, "Webhook URL"), slices.Index(labels, "Webhook must be an http(s) URL")
	if said < at || said < 0 {
		t.Errorf("the refusal isn't under its field: %q", labels)
	}
	if len(ts.alertsOf().list) != 0 {
		t.Error("the refused alert is listed")
	}
	// One that names no field is said over the foot, on the tab that was open.
	d.tabs.Selected = 0
	fa.fail = errors.New("Couldn't write alerts.json")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if d.refusedAt != "" || d.tabs.Selected != 0 || !slices.Contains(ts.dialogLabels(), "Couldn't write alerts.json") {
		t.Errorf("a refusal without a field: at %q on tab %d, shown %q", d.refusedAt, d.tabs.Selected, ts.dialogLabels())
	}
}

func TestEscCancelsTheAlertDialog(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.name.SetText("typed")
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	ts.settleAlerts(t)
	if d.open || len(fa.said()) != 0 {
		t.Errorf("after Esc the dialog is open: %v, and it asked something", d.open)
	}
}

const twoChartAlerts = `{"layout":"2v","panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h","indicators":[{"id":"ema","params":{"length":21},"uid":"u1"}]},
		{"symbol":"BINANCE:ETHUSDT","tf":"4h","indicators":[{"id":"rsi","params":{"length":14},"uid":"u9"}]}]}`

func TestTheAlertDialogKeepsItsChart(t *testing.T) {
	fa := &alertsFake{}
	ts := alertShell(t, twoChartAlerts, fa)
	if len(ts.slots) != 2 {
		t.Fatalf("the grid has %d charts", len(ts.slots))
	}
	// Both charts' bars: alertShell waited for the active chart's, and the other's may have come with them,
	// its wake taken by then. waitForLoad would wait for a wake that has already come.
	waitForAll(t, ts)
	first, second := ts.slots[0], ts.slots[1]
	ts.activate(second)
	ts.w.Frame()
	var d *alertDialog
	ts.within(second, func() { d = ts.openAlert(t, ts.seedFromChart(second, 100)) })
	ts.activate(first)
	ts.w.Frame()
	if ts.cur() != first {
		t.Fatal("the first chart didn't become active")
	}
	if left := sourceNames(d.conds[0].lefts); !prefixed(left, "ETHUSDT", "RSI") || slices.ContainsFunc(left, func(s string) bool { return strings.HasPrefix(s, "EMA") }) {
		t.Errorf("with the first chart active the dialog's sources are %q", left)
	}
	if d.slot != second || !d.open {
		t.Fatal("the dialog left its chart")
	}
	// The grid made smaller so that its chart goes: it closes and writes nothing.
	ts.setGrid("1")
	ts.w.Frame()
	ts.w.Frame()
	if d.open || len(fa.said()) != 0 {
		t.Errorf("after its chart went the dialog is open: %v", d.open)
	}
}

// patchOf is the one update the save asked, read.
func patchOf(t *testing.T, fa *alertsFake, id string) map[string]any {
	t.Helper()
	calls := fa.said()
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "update "+id+" ") {
		t.Fatalf("the save asked %q", calls)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimPrefix(calls[0], "update "+id+" ")), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Today's browser version writes an alert's webhook at the top, which the engine falls back to: clearing it
// in the dialog clears that one too.
func TestClearingAnOldWebhookStopsIt(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"w1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once",
		"webhook":"https://example.invalid/hook","message":"","active":true,"fired":0}`)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("w1")
	ts.w.Frame()
	d := ts.alertDialog()
	if d.webhook.Text() != "https://example.invalid/hook" {
		t.Fatalf("the dialog shows the webhook %q", d.webhook.Text())
	}
	d.webhook.SetText("")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	p := patchOf(t, fa, "w1")
	if w, has := p["webhook"]; !has || w != "" {
		t.Errorf("clearing the webhook sent %v", p)
	}
	if n, _ := p["notify"].(map[string]any); n["webhook"] != "" {
		t.Errorf("clearing the webhook sent the notify %v", p["notify"])
	}
}

// A watchlist alert the browser or the command line made has no expiry: it is open-ended, which the engine
// lets be. The dialog shows it so and saves only what was changed.
func TestAnOpenEndedWatchlistAlertSaves(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"wl1","watchlist":"Main","tf":"1h","left":"close","op":">","right":100,"trigger":"once","webhook":"","message":"",
		"active":true,"fired":2,"createdAt":"2026-01-01T00:00:00.000Z","lastBars":{"BINANCE:BTCUSDT":1767600000}}`)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("wl1")
	ts.w.Frame()
	d := ts.alertDialog()
	if d.refusal != "" {
		t.Errorf("opening it says %q", d.refusal)
	}
	if names := d.expiryNames(); names[min(d.expiry.Value, len(names)-1)] != expiryOpen {
		t.Errorf("its expiry shows %q of %q", names[d.expiry.Value], names)
	}
	d.name.SetText("renamed")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if calls := fa.said(); len(calls) != 1 || calls[0] != `update wl1 {"name":"renamed"}` {
		t.Fatalf("the save asked %q", calls)
	}
	// One with a date isn't offered open-ended, and a new one neither.
	fa.put(`{"id":"wl2","watchlist":"Main","tf":"1h","left":"close","op":">","right":100,"trigger":"once","active":true,"fired":0,
		"expires":"2027-01-01T00:00:00Z"}`)
	ts.loadAlerts()
	ts.settleAlerts(t)
	ts.editAlert("wl2")
	if got := ts.alertDialog().expiryNames(); !slices.Equal(got, []string{expiryDate}) {
		t.Errorf("a dated watchlist alert's expiry offers %q", got)
	}
}

// When the form can't be read at opening, a save still sends only what was changed, never the whole alert.
func TestAnUnreadableFormSavesOnlyTheChange(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"wl3","watchlist":"Main","tf":"1h","left":"close","op":">","right":100,"trigger":"once","active":true,"fired":2,
		"expires":"not a time","createdAt":"2026-01-01T00:00:00.000Z"}`)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("wl3")
	ts.w.Frame()
	d := ts.alertDialog()
	if d.base == nil {
		t.Fatal("the edit has no base")
	}
	d.pickDate(testStart.AddDate(0, 0, 7))
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	p := patchOf(t, fa, "wl3")
	for _, k := range []string{"id", "fired", "active", "createdAt", "watchlist"} {
		if _, has := p[k]; has {
			t.Errorf("the save sent %q: %v", k, p)
		}
	}
	if _, has := p["expires"]; !has {
		t.Errorf("the save didn't send the date: %v", p)
	}
}

// A price alert saved before the engine had its two triggers shows Only Once; a save sends it.
func TestAnOldPerBarPriceAlertSavesOnlyOnce(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"o1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"oncePerBar",
		"webhook":"","message":"","active":true,"fired":0}`)
	ts, _ := dialogShell(t, fa)
	ts.editAlert("o1")
	ts.w.Frame()
	d := ts.alertDialog()
	if d.trigID != "once" {
		t.Fatalf("it shows the trigger %q", d.trigID)
	}
	d.name.SetText("renamed")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if p := patchOf(t, fa, "o1"); p["trigger"] != "once" || p["name"] != "renamed" {
		t.Errorf("the save sent %v", p)
	}
}

// A create's answer closes the dialog it was for, not another opened meanwhile.
func TestACreatesAnswerClosesOnlyItsDialog(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	fa.mu.Lock() // the answer waits until the second dialog is open
	ts.submitAlertDialog()
	ts.closeAlertDialog()
	ts.openAlertDialog(ts.seedFromChart(ts.cur(), 120))
	fa.mu.Unlock()
	ts.settleAlerts(t)
	if d := ts.alertDialog(); !d.open {
		t.Error("the first create's answer closed the second dialog")
	}
}

// The alert dialog's market has no details and no news.
func (figuresMarket) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, errNoAnswer
}

func (figuresMarket) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{}, errNoAnswer
}
