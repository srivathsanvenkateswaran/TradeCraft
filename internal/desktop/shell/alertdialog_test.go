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
	alertSettingsRows = []string{"Condition", "Add condition", "Trigger", "Expiration", "Message", "Notifications"}
	// tradingview.com's order (49.5), without Send email and the schedule, which the engine can't honour.
	alertNotificationsRows = []string{"Notify in app", "Show toast notification", "Webhook URL", "Play sound", "Send plain text"}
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
	want := slices.Concat([]string{"Create alert on"}, alertSettingsRows, []string{"Cancel", "Create"})
	if !inOrder(got, want) {
		t.Fatalf("the dialog shows %q, want in order %q", got, want)
	}
	// It starts as tradingview.com's (49.5): Crossing the price, Once only, an expiry 30 days on at the minute
	// it is, the message the condition in words, and the app and a toast for a fire.
	expires := testStart.In(ts.alertZone()).AddDate(0, 0, 30).Truncate(time.Minute)
	for _, text := range []string{"BTCUSDT", "Crossing", "Value", "Once only", expires.Format("January 2, 2006 at 15:04") + " " + zoneLabel(expires), "BTCUSDT Crossing " + alGroupedText(fmtNum(101.5, ts.chart.Decimals())), "App, Toasts, Sound"} {
		if !slices.Contains(got, text) {
			t.Errorf("the dialog doesn't show %q: %q", text, got)
		}
	}
	if slices.Contains(got, "Settings") || d.expKind != expiryCustom || !d.date.Equal(expires) {
		t.Errorf("tabs shown: %v; the expiry is %q at %v, want %v", slices.Contains(got, "Settings"), d.expKind, d.date, expires)
	}
	if got := d.conds[0].value.Text(); got != fmtNum(101.5, ts.chart.Decimals()) {
		t.Errorf("the value field has %q", got)
	}
	if w := d.dialog.Rect().Dx(); w != 480 {
		t.Errorf("the dialog is %d wide, want 480", w)
	}
	// The Notifications row opens its view, whose button is Apply.
	ts.clickText(t, "App, Toasts, Sound")
	if got := ts.dialogLabels(); d.view != alertViewNotify || !inOrder(got, slices.Concat([]string{"Notifications"}, alertNotificationsRows, []string{"Cancel", "Apply"})) {
		t.Errorf("Notifications (view %d) shows %q, want in order %q", d.view, got, alertNotificationsRows)
	}
	for _, not := range []string{"Send email", "Notification schedule"} {
		if slices.Contains(ts.dialogLabels(), not) {
			t.Errorf("the view offers %q, which nothing honours", not)
		}
	}
}

func TestTheConditionSourceLists(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 101.5))
	c := &d.conds[0]
	// The left side: the symbol's price, each study's outputs, the compares. BTCUSDT isn't a stock: no figures.
	left := sourceNames(c.lefts)
	if !prefixed(left, "BTCUSDT", "EMA", "MACD", "MACD", "MACD", "MSFT") || !slices.ContainsFunc(left, func(s string) bool { return strings.HasSuffix(s, ": Signal line") }) {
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
	if got := d.conds[0].value.Text(); got != "" {
		t.Errorf("after picking P/E the value box holds %q, the price it had; want it empty", got)
	}
	d.conds[0].value.SetText("25")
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
	if got := d.expiryIDs(); !slices.Equal(got, []string{expiryNext, expiryOpen}) || d.expKind != expiryNext || d.expiryText() != "Next report" {
		t.Errorf("its expiry offers %q and starts on %q", got, d.expKind)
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
	d.pickExpiry(expiryOpen)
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
	if got := choiceNames(d.triggers()); !slices.Equal(got, []string{"Once only", "Every time"}) {
		t.Errorf("a price alert's triggers are %q", got)
	}
	if d.showsInterval() {
		t.Error("a price alert shows an interval")
	}
	d.setTrigger("oncePerMinute")
	a := built(t, d)
	if _, has := a["tf"]; has || a["trigger"] != "oncePerMinute" {
		t.Errorf("Every time is sent as %v", a)
	}
}

func TestIntervalAlertTriggers(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	for what, sd := range map[string]alertSeed{"study": ts.seedFromStudy(ts.cur(), "u1"), "drawing": ts.seedFromDrawing(ts.cur(), "t1")} {
		d := ts.openAlert(t, sd)
		if got := choiceNames(d.triggers()); !slices.Equal(got, []string{"Once only", "Once per bar", "Once per bar close", "Once per minute"}) {
			t.Errorf("from a %s the triggers are %q", what, got)
		}
		if !d.showsInterval() || d.tfs[d.tfAt] != "1h" || !slices.Contains(ts.dialogLabels(), "1 hour") {
			t.Errorf("from a %s the interval is %v %q, shown %q", what, d.showsInterval(), d.tfs[d.tfAt], ts.dialogLabels())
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
	if n := len(slices.DeleteFunc(slices.Clone(labels), func(s string) bool { return !strings.HasPrefix(s, "BTCUSDT Crossing") || strings.Contains(s, " and ") })); n != 5 {
		t.Fatalf("%d conditions are shown by their preview: %q", n, labels)
	}
	r, ok := ts.w.Find("BTCUSDT Crossing " + alGroupedText(fmtNum(100, ts.chart.Decimals())))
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

// The expiry's choices are tradingview.com's six (49.5), each with its date; a new alert starts 30 days on,
// and Open-ended is there to pick.
func TestTheExpirysChoices(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	now := testStart.In(ts.alertZone())
	if got := d.expiryIDs(); !slices.Equal(got, []string{expiryOpen, expirySession, expirySession2, expiryWeek, expiryMonth, expiryCustom}) {
		t.Fatalf("a chart alert's expiry offers %q", got)
	}
	var names, notes []string
	for _, c := range d.expiryChoices() {
		names, notes = append(names, c.Name), append(notes, c.Note)
	}
	if !slices.Equal(names, []string{"Open-ended", "End of trading session", "End of next trading session", "1 week", "1 month", "Custom date"}) {
		t.Errorf("they are named %q", names)
	}
	// Crypto's session is the UTC day.
	midnight := testStart.UTC().Truncate(24 * time.Hour).Add(24 * time.Hour).In(ts.alertZone())
	wantNotes := []string{"Won't expire", midnight.Format("Jan 2, 15:04"), midnight.AddDate(0, 0, 1).Format("Jan 2, 15:04"),
		now.AddDate(0, 0, 7).Format("Jan 2, 15:04"), now.AddDate(0, 1, 0).Format("Jan 2, 15:04"), ""}
	if !slices.Equal(notes, wantNotes) {
		t.Errorf("their dates are %q, want %q", notes, wantNotes)
	}
	want := now.AddDate(0, 0, 30).Truncate(time.Minute)
	if a := built(t, d); a["expires"] != want.UTC().Format(time.RFC3339) {
		t.Errorf("a new alert expires at %v, want 30 days on, %v", a["expires"], want.UTC().Format(time.RFC3339))
	}
	d.pickExpiry(expiryOpen)
	if a := built(t, d); a["expires"] != nil || d.expiryText() != "Open-ended" {
		t.Errorf("open-ended is sent as %v and shown as %q", a["expires"], d.expiryText())
	} else if _, has := a["expires"]; !has {
		t.Error("open-ended isn't said")
	}
	d.pickExpiry(expiryWeek)
	if a := built(t, d); a["expires"] != now.AddDate(0, 0, 7).UTC().Format(time.RFC3339) {
		t.Errorf("1 week is sent as %v", a["expires"])
	}
	d.pickExpiry(expirySession)
	if a := built(t, d); a["expires"] != midnight.UTC().Format(time.RFC3339) {
		t.Errorf("End of trading session is sent as %v, want %v", a["expires"], midnight.UTC())
	}
}

// A US stock's session ends with the regular session: 16:00 in New York, before the open and in the session
// alike, and the next day's once it is over (49.5).
func TestASessionsEndIsTheRegularClose(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	for at, want := range map[string][2]string{
		"2026-12-17 05:45": {"2026-12-17 16:00", "2026-12-18 16:00"}, // Thursday, before the open
		"2026-12-17 12:00": {"2026-12-17 16:00", "2026-12-18 16:00"},
		"2026-12-17 17:00": {"2026-12-18 16:00", "2026-12-21 16:00"}, // after the close: Friday, then Monday
	} {
		now, _ := time.ParseInLocation("2006-01-02 15:04", at, ny)
		first, second, ok := sessionEnds("NASDAQ:AAPL", now)
		if got := [2]string{first.In(ny).Format("2006-01-02 15:04"), second.In(ny).Format("2006-01-02 15:04")}; !ok || got != want {
			t.Errorf("at %s the sessions end %v (%v), want %v", at, got, ok, want)
		}
	}
}

// The menu's choices set the date, and Custom date opens a popup whose button sets what it shows.
func TestTheCustomDatePopup(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	was := d.date
	ts.clickText(t, d.expiryText())
	if !d.expiry.menu.IsOpen(&ts.host) {
		t.Fatal("the Expiration row didn't open its menu")
	}
	ts.clickText(t, "Custom date")
	if !ts.host.IsOpen(&d.custom) || !d.date.Equal(was) {
		t.Fatalf("Custom date: popup open %v, the date %v (was %v)", ts.host.IsOpen(&d.custom), d.date, was)
	}
	if _, ok := ts.w.Find("Set custom date"); !ok {
		t.Error("the popup has no title")
	}
	if got := d.dateField.Text() + " " + d.clock.Text(); got != was.Format("2006-01-02 15:04") {
		t.Errorf("the popup starts on %q, want the alert's %v", got, was)
	}
	d.dateField.SetText("2030-02-03")
	d.clock.SetText("09:30")
	ts.w.Frame()
	ts.clickText(t, "Set 2030-02-03")
	want := time.Date(2030, 2, 3, 9, 30, 0, 0, ts.alertZone())
	if ts.host.IsOpen(&d.custom) || !d.date.Equal(want) || d.expiryText() != "February 3, 2030 at 09:30 "+zoneLabel(want) {
		t.Errorf("after Set: popup open %v, the date %v, shown %q", ts.host.IsOpen(&d.custom), d.date, d.expiryText())
	}
	// A date that can't be read stays in the popup, marked.
	ts.openAlertCustomDate()
	ts.w.Frame()
	d.clock.SetText("9.30")
	if d.setCustomDate() || !d.clock.Invalid || !d.date.Equal(want) {
		t.Errorf("a time that can't be read: invalid %v, the date %v", d.clock.Invalid, d.date)
	}
}

func TestWatchlistExpirationHasNoOpenEnded(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromWatchlist("Main"))
	if got := d.expiryIDs(); !slices.Equal(got, []string{expiryWeek, expiryMonth, expiryCustom}) {
		t.Fatalf("a watchlist alert's expiry offers %q", got)
	}
	if want := testStart.In(ts.alertZone()).AddDate(0, 0, 30).Truncate(time.Minute); !d.date.Equal(want) {
		t.Fatalf("it starts with the date %v, want %v", d.date, want)
	}
	d.conds[0].value.SetText("100") // a list has no price to start from
	d.date = time.Time{}
	if _, ok := d.build(); ok || d.refusedAt != "expires" {
		t.Errorf("a watchlist alert without a date was sent (refusal at %q)", d.refusedAt)
	}
	d.pickDate(testStart.AddDate(0, 0, 7))
	a := built(t, d)
	if a["watchlist"] != "Main" || a["expires"] == nil {
		t.Errorf("with a date it is sent as %v", a)
	}
}

// An alert saved without an expiry is open-ended: the dialog shows it so, and a save of something else leaves
// its expiry alone.
func TestAStoredOpenEndedAlertStaysOpenEnded(t *testing.T) {
	for _, expires := range []string{`,"expires":null`, ``} {
		fa := &alertsFake{}
		fa.put(`{"id":"o1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once","active":true,"fired":0` + expires + `}`)
		ts, _ := dialogShell(t, fa)
		ts.editAlert("o1")
		ts.w.Frame()
		d := ts.alertDialog()
		if d.expKind != expiryOpen || d.expiryText() != "Open-ended" || !slices.Contains(ts.dialogLabels(), "Open-ended") {
			t.Fatalf("an alert saved with %q shows the expiry %q (%q): %q", expires, d.expKind, d.expiryText(), ts.dialogLabels())
		}
		d.name.SetText("renamed")
		ts.submitAlertDialog()
		ts.settleAlerts(t)
		if p := patchOf(t, fa, "o1"); len(p) != 1 || p["name"] != "renamed" {
			t.Errorf("renaming an alert saved with %q sent %v", expires, p)
		}
	}
}

// The Message row opens "Edit message": the alert's name, its message and the placeholders to add. Apply
// keeps what was typed and Cancel doesn't; the row shows the name, a full stop and the message (49.5).
func TestTheNameAndMessage(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	usual := d.messageText()
	ts.clickText(t, usual)
	got := ts.dialogLabels()
	if d.view != alertViewMessage || !inOrder(got, []string{"Edit message", "Alert name", "Message", "Add placeholder", "Cancel", "Apply"}) {
		t.Fatalf("the Message row opened view %d: %q", d.view, got)
	}
	if !slices.Equal(d.placeholder.Options, []string{"{{ticker}}", "{{close}}", "{{time}}"}) {
		t.Errorf("the placeholders are %q", d.placeholder.Options)
	}
	d.name.SetText("thrown away")
	ts.clickText(t, "Cancel")
	if d.view != alertViewMain || d.name.Text() != "" || !d.open {
		t.Fatalf("after Cancel: view %d, the name %q, open %v", d.view, d.name.Text(), d.open)
	}
	ts.clickText(t, usual)
	d.name.SetText(" BTC at 100 ")
	d.message.SetText("{{ticker}} is at {{close}}")
	ts.w.Frame()
	ts.clickText(t, "Apply")
	if d.view != alertViewMain || !slices.Contains(ts.dialogLabels(), "BTC at 100. {{ticker}} is at {{close}}") {
		t.Errorf("after Apply: view %d, shown %q", d.view, ts.dialogLabels())
	}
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
	d.webhook.SetText("https://example.com/hook") // without its checkbox it isn't the alert's
	if n, _ := built(t, d)["notify"].(map[string]any); n["webhook"] != "" {
		t.Errorf("a webhook whose checkbox is off is sent: %v", n)
	}
	d.hook.Value = true
	d.plain.Value = true
	if got := d.channelsText(); got != "App, Toasts, Webhook, Plain text" {
		t.Errorf("the row says %q", got)
	}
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
	d.hook.Value = true
	d.webhook.SetText("ftp://nowhere")
	fa.fail = errors.New("Webhook must be an http(s) URL")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	ts.w.Frame()
	if !d.open || d.refusal != "Webhook must be an http(s) URL" || d.refusedAt != "webhook" || d.view != alertViewNotify {
		t.Fatalf("after the refusal: open %v, %q at %q, view %d", d.open, d.refusal, d.refusedAt, d.view)
	}
	labels := ts.dialogLabels()
	at, said := slices.Index(labels, "Webhook URL"), slices.Index(labels, "Webhook must be an http(s) URL")
	if said < at || said < 0 {
		t.Errorf("the refusal isn't under its field: %q", labels)
	}
	if len(ts.alertsOf().list) != 0 {
		t.Error("the refused alert is listed")
	}
	// One that names no field is said over the foot, among the dialog's rows.
	fa.fail = errors.New("Couldn't write alerts.json")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	ts.w.Frame()
	if d.refusedAt != "" || d.view != alertViewMain || !slices.Contains(ts.dialogLabels(), "Couldn't write alerts.json") {
		t.Errorf("a refusal without a field: at %q in view %d, shown %q", d.refusedAt, d.view, ts.dialogLabels())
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
	if !d.hook.Value {
		t.Fatal("the webhook's checkbox is off")
	}
	d.hook.Value = false // the field keeps its text; the checkbox says whether the alert has it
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
	if d.expKind != expiryOpen || !slices.Contains(d.expiryIDs(), expiryOpen) {
		t.Errorf("its expiry shows %q of %q", d.expKind, d.expiryIDs())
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
	if got := ts.alertDialog().expiryIDs(); slices.Contains(got, expiryOpen) || ts.alertDialog().expKind != expiryCustom {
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

// A price alert saved with Once per bar or Once per bar close, from before the engine had a price alert's two
// triggers, shows its repeating trigger, Every time, and a save sends that: it doesn't become a fire-once alert
// behind a rename. A trigger nobody knows becomes Once only.
func TestAnOldPerBarPriceAlertSavesEveryTime(t *testing.T) {
	for saved, want := range map[string]string{"oncePerBar": "oncePerMinute", "oncePerBarClose": "oncePerMinute", "whenever": "once"} {
		fa := &alertsFake{}
		fa.put(`{"id":"o1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"` + saved + `",
		"webhook":"","message":"","active":true,"fired":0}`)
		ts, _ := dialogShell(t, fa)
		ts.editAlert("o1")
		ts.w.Frame()
		d := ts.alertDialog()
		shown := "Once only"
		if want == "oncePerMinute" {
			shown = "Every time"
		}
		if d.trigID != want || !slices.Contains(ts.dialogLabels(), shown) {
			t.Fatalf("saved with %q it shows the trigger %q: %q", saved, d.trigID, ts.dialogLabels())
		}
		d.name.SetText("renamed")
		ts.submitAlertDialog()
		ts.settleAlerts(t)
		if p := patchOf(t, fa, "o1"); p["trigger"] != want || p["name"] != "renamed" {
			t.Errorf("saved with %q, the save sent %v", saved, p)
		}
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

// The Trigger row opens a menu of the triggers in tradingview.com's names, each with a line about it under
// the name, and a pick is the row's text (49.5).
func TestTheTriggerMenu(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	ts.clickText(t, "Once only")
	ts.w.Frame()
	if !d.trigger.menu.IsOpen(&ts.host) {
		t.Fatal("the Trigger row didn't open its menu")
	}
	for _, c := range priceTriggers {
		note := triggerNotes[c.Name]
		if _, ok := ts.w.Find(note); !ok || note == "" {
			t.Errorf("%q has no line under it (%q)", c.Name, note)
		}
	}
	ts.clickText(t, "Every time")
	ts.w.Frame()
	if d.trigID != "oncePerMinute" || d.trigger.menu.IsOpen(&ts.host) || !slices.Contains(ts.dialogLabels(), "Every time") {
		t.Errorf("after the pick the trigger is %q, shown %q", d.trigID, ts.dialogLabels())
	}
	for _, c := range intervalTriggers {
		if triggerNotes[c.Name] == "" {
			t.Errorf("%q has no line", c.Name)
		}
	}
}

// The dialog's lengths are tradingview.com's (49.11): a card 480 by 473 for a price alert, the names 20 in
// and the controls 132 after them, the first control 86 down, "Add condition" 16 under the third, the line 16
// under that, and the rows under it 30 apart with 22 over the first text and under the last.
func TestTheAlertDialogsLengths(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	card := d.dialog.Rect()
	if card.Dx() != 480 || card.Dy() != 473 {
		t.Errorf("the card is %v, want 480 by 473", card.Size())
	}
	at := func(text string) image.Rectangle {
		r, ok := ts.w.Find(text)
		if !ok {
			t.Fatalf("nothing says %q", text)
		}
		return r.Sub(card.Min)
	}
	mid := func(text string) int { r := at(text); return (r.Min.Y + r.Max.Y) / 2 }
	if x := at("Condition").Min.X; x != 20 {
		t.Errorf("the names start %d in, want 20", x)
	}
	if x := at("Once only").Min.X; x != 152 {
		t.Errorf("the rows' texts start %d in, want 152", x)
	}
	for text, want := range map[string]int{
		"Condition": 86 + 17, "Crossing": 128 + 17, "Value": 170 + 17, "Add condition": 220 + 9,
		"Trigger": 277 + 9, "Expiration": 307 + 9, "Message": 337 + 9, "Notifications": 367 + 9, "Cancel": 423 + 17,
	} {
		if got := mid(text); got != want {
			t.Errorf("%q has its middle %d down, want %d", text, got, want)
		}
	}
	// The two views: "Edit message" is 506 high with a box of 200, and a notification is 68 under the one before.
	d.enterView(alertViewMessage)
	ts.w.Frame()
	ts.w.Frame()
	if got := d.dialog.Rect().Dy(); got != 506 {
		t.Errorf("Edit message is %d high, want 506", got)
	}
	card = d.dialog.Rect()
	if got, want := mid("Alert name"), 86+9; got != want {
		t.Errorf("Alert name is %d down, want %d", got, want)
	}
	if x := at("Edit message").Min.X; x != 70 {
		t.Errorf("a view's title starts %d in, want 70", x)
	}
	d.leaveView(false)
	d.enterView(alertViewNotify)
	ts.w.Frame()
	ts.w.Frame()
	card = d.dialog.Rect()
	if a, b := mid("Notify in app"), mid("Show toast notification"); a != 94+9 || b-a != 68 {
		t.Errorf("Notify in app is %d down and the next %d under it, want 103 and 68", a, b-a)
	}
	// One that is on with a control under it takes 42 more.
	if a, b := mid("Play sound"), mid("Send plain text"); b-a != 68+42 {
		t.Errorf("Send plain text is %d under Play sound, want %d", b-a, 68+42)
	}
}

// A refusal that shows a view opens it as its row does: Back and Cancel there put back what was sent, not
// nothing, and a save after them keeps the alert's channels, name and message.
func TestBackAfterARefusalKeepsWhatWasSent(t *testing.T) {
	fa := &alertsFake{}
	ts, _ := dialogShell(t, fa)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.name.SetText("kept")
	d.message.SetText("{{ticker}} moved")
	d.hook.Value = true
	d.webhook.SetText("ftp://nowhere")
	sent := d.channels()
	fa.fail = errors.New("Webhook must be an http(s) URL")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	ts.w.Frame()
	if d.view != alertViewNotify || d.refusedAt != "webhook" {
		t.Fatalf("after the refusal: view %d, at %q", d.view, d.refusedAt)
	}
	d.leaveView(false) // the back button, and Cancel
	if got := d.channels(); got != sent || !d.app.Value || !d.toast.Value || !d.sound.Value || d.webhook.Text() != "ftp://nowhere" {
		t.Fatalf("Back put back %+v, what was sent is %+v", got, sent)
	}
	if d.name.Text() != "kept" || d.message.Text() != "{{ticker}} moved" {
		t.Errorf("Back left the name %q and the message %q", d.name.Text(), d.message.Text())
	}
	d.webhook.SetText("https://example.com/hook")
	fa.fail = nil
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	list := ts.alertsOf().list
	if len(list) != 1 {
		t.Fatalf("the save made %d alerts", len(list))
	}
	n := parseObj(list[0].Notify)
	var app, toast bool
	json.Unmarshal(n.vals["app"], &app)
	json.Unmarshal(n.vals["toast"], &toast)
	if !app || !toast || n.str("sound") != "Bell" || n.str("webhook") != "https://example.com/hook" || list[0].Name != "kept" || list[0].Message != "{{ticker}} moved" {
		t.Errorf("the alert was saved as %s", list[0].Raw)
	}
	// The same for a refusal about the message.
	d = ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.name.SetText("named")
	d.message.SetText("too long")
	fa.fail = errors.New("The message is too long")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if d.view != alertViewMessage {
		t.Fatalf("a refusal about the message shows view %d", d.view)
	}
	d.leaveView(false)
	if d.name.Text() != "named" || d.message.Text() != "too long" || !d.app.Value {
		t.Errorf("Back after it left the name %q, the message %q, app %v", d.name.Text(), d.message.Text(), d.app.Value)
	}
}

// An expiry that is past is refused under its row. The one an alert being edited has stays as it is, so
// that an expired alert can still be renamed.
func TestAPastExpiryIsRefused(t *testing.T) {
	fa := &alertsFake{}
	fa.put(`{"id":"x1","symbol":"BINANCE:BTCUSDT","tf":"1m","left":"close","op":"crosses","right":100,"trigger":"once","active":false,"fired":0,"expires":"2020-01-01T00:00:00Z"}`)
	ts, _ := dialogShell(t, fa)
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	d.pickDate(testStart.Add(-time.Minute))
	if _, ok := d.build(); ok || d.refusedAt != "expires" {
		t.Errorf("an expiry a minute ago was sent (refusal at %q)", d.refusedAt)
	}
	d.pickDate(testStart.Add(time.Minute))
	if _, ok := d.build(); !ok {
		t.Errorf("an expiry a minute on is refused: %q", d.refusal)
	}
	ts.closeAlertDialog()
	ts.editAlert("x1")
	ts.w.Frame()
	d = ts.alertDialog()
	d.name.SetText("renamed")
	ts.submitAlertDialog()
	ts.settleAlerts(t)
	if p := patchOf(t, fa, "x1"); len(p) != 1 || p["name"] != "renamed" {
		t.Errorf("renaming an expired alert sent %v (refusal %q)", p, d.refusal)
	}
}

// The menu's dates go by the clock, not by when the dialog opened, and the row it marks is the choice the
// expiry came from. Past the exchange's tables no session end is offered.
func TestTheExpiryMenuGoesByTheClock(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 100))
	later := testStart.Add(3 * time.Hour)
	d.clockNow = func() time.Time { return later }
	for _, c := range d.expiryChoices() {
		if c.ID == expiryWeek && !c.At.Equal(later.AddDate(0, 0, 7)) {
			t.Errorf("three hours after opening, 1 week is %v, want %v", c.At, later.AddDate(0, 0, 7))
		}
	}
	picked := func() string {
		ts.clickText(t, d.expiryText())
		ts.w.Frame()
		defer func() { d.expiry.menu.Close(&ts.host); ts.w.Frame() }()
		for _, it := range d.expiry.menu.Items {
			if it.Picked {
				return it.Label
			}
		}
		return ""
	}
	if got := picked(); got != "Custom date" {
		t.Errorf("a new alert's menu marks %q", got)
	}
	d.pickExpiry(expiryWeek)
	ts.w.Frame()
	if got := picked(); got != "1 week" {
		t.Errorf("after 1 week the menu marks %q", got)
	}
	d.pickExpiry(expiryOpen)
	ts.w.Frame()
	if got := picked(); got != "Open-ended" {
		t.Errorf("after Open-ended the menu marks %q", got)
	}
	// A pick is the row that was shown, with its date, though the clock has moved on since the menu opened.
	ts.clickText(t, d.expiryText())
	ts.w.Frame()
	shown := later.AddDate(0, 0, 7)
	later = later.Add(48 * time.Hour)
	ts.clickText(t, "1 week")
	ts.w.Frame()
	if !d.date.Equal(shown) {
		t.Errorf("1 week, picked two days after the menu opened, is %v, the row said %v", d.date, shown)
	}
	if _, _, ok := sessionEnds("NASDAQ:AAPL", time.Date(2090, 6, 1, 12, 0, 0, 0, time.UTC)); ok {
		t.Error("a session end is offered for a year the exchange's tables don't cover")
	}
}

// An alert's value box follows the left side: an indicator's own current value, not the price that was
// there for the symbol (tradingview.com's behaviour, S2-3 of the 2026-12-21 dogfood).
func TestSwitchingToAnIndicatorTakesItsCurrentValue(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromChart(ts.cur(), 200))
	c := &d.conds[0]
	at := slices.IndexFunc(c.lefts, func(x alertSource) bool { return x.Kind == "study" })
	if at < 0 {
		t.Fatalf("no study among the left sides %q", sourceNames(c.lefts))
	}
	if !c.lefts[at].HasLast {
		t.Fatalf("the study %q has no current value", c.lefts[at].Name)
	}
	want := fmtNum(c.lefts[at].Last, max(d.dec, 2))
	d.setLeft(0, at)
	if got := c.value.Text(); got != want || got == fmtNum(200, d.dec) {
		t.Errorf("after picking the indicator the value box is %q, want its value %q", got, want)
	}
	d.setLeft(0, 0)
	if got := c.value.Text(); got != fmtNum(200, d.dec) {
		t.Errorf("back on the price the value box is %q, want %s", got, fmtNum(200, d.dec))
	}
}

// An alert that opened on a compare symbol (its seed's price is the compare's) and goes back to the chart's
// own price gets the chart's price, not the compare's: "BTCUSDT Crossing 400" can never fire.
func TestBackToThePriceFromACompareTakesTheChartsPrice(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	sd := seedBase(ts.cur())
	sd.Left = json.RawMessage(`{"symbol":"NASDAQ:MSFT","field":"close"}`)
	sd.Price = 400
	d := ts.openAlert(t, sd)
	want := fmtNum(ts.lastCloseOf(ts.cur()), d.dec)
	if want == fmtNum(0, d.dec) || want == fmtNum(400, d.dec) {
		t.Fatalf("the chart's price is %s", want)
	}
	if got := d.conds[0].value.Text(); got != fmtNum(400, d.dec) {
		t.Fatalf("the compare's alert opens with %q, want 400", got)
	}
	d.setLeft(0, 0)
	if got := d.conds[0].value.Text(); got != want {
		t.Errorf("back on the chart's price the value box is %q, want %s", got, want)
	}
}

// A study seed has a price to go back to, and an
// indicator's value has the decimals of the legend, not of the price.
func TestAStudysValueHasTheLegendsDecimals(t *testing.T) {
	ts, _ := dialogShell(t, &alertsFake{})
	d := ts.openAlert(t, ts.seedFromStudy(ts.cur(), "u1"))
	if d.price == 0 {
		t.Errorf("an alert from a study has no price to go back to")
	}
	c := &d.conds[0]
	for _, x := range c.lefts {
		if x.Kind == "study" && x.Precision != 0 && x.HasLast {
			d.setLeft(0, slices.IndexFunc(c.lefts, func(y alertSource) bool { return y.Name == x.Name }))
			if got, want := c.value.Text(), fmtNum(x.Last, x.Precision); got != want {
				t.Errorf("%s fills %q, want %q", x.Name, got, want)
			}
		}
	}
}
