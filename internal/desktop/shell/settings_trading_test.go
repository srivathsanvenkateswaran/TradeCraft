package shell

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/paper"
)

// Settings › Trading's rows (measurements 23.7), top to bottom.
var settingsTradingRows = []string{"GENERAL", "Buy/sell buttons", "One-click trading", "Execution sound", "Show only rejection notifications",
	"APPEARANCE", "Positions and orders", "Reverse position button", "Trading controls", "Project order for market orders",
	"Profit and loss value", "Positions", "Brackets", "Execution marks", "Execution labels",
	"Extended price lines across the entire chart width", "Order and position alignment",
	"Orders, executions, and positions in chart snapshots"}

// tradeSettingsShell is a shell on the bracketed account with a notifier.
func tradeSettingsShell(t *testing.T) (*testShell, *tradingFake, *fakeNotifier) {
	t.Helper()
	ft := bracketed(t)
	n := &fakeNotifier{}
	ts := openTestShellWith(t, btcChart+`}`, &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Trading, c.Notifier = ft, n })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ft.price(btc, ts.lastClose())
	ts.settleTrading(t)
	return ts, ft, n
}

func TestSettingsTradingRows(t *testing.T) {
	ts, _, _ := tradeSettingsShell(t)
	ts.openSettingsOn("trading")
	ts.w.Frame()
	if !ts.chartSettings.dialog.IsOpen(&ts.host) {
		t.Fatal("Settings didn't open")
	}
	var got []string
	for _, x := range ts.w.Texts() {
		got = append(got, x.Text)
	}
	// The dialog scrolls: the rows that are in view are in their order, and the section has them all.
	sec := &ts.tradingOf().sect
	if !inOrder(sec.rowNames(), settingsTradingRows) || !inOrder(got, settingsTradingRows[:6]) {
		t.Fatalf("the section's rows are %q and it shows %q, want in order %q", sec.rowNames(), got, settingsTradingRows)
	}
	// 23.7's start values.
	v := sec.draft()
	want := tradingValues{buySell: true, positions: true, reverse: true, controls: "hover", project: true, pnl: true,
		pnlPositionsOn: true, pnlPositions: "money", pnlBracketsOn: true, pnlBrackets: "money", marks: true, extended: true, align: "right"}
	if v != want {
		t.Errorf("the section starts with\n%+v\nwant\n%+v", v, want)
	}
	if got := sec.controls.Options[sec.controls.Value]; got != "Visible on mouse over" {
		t.Errorf("Trading controls shows %q", got)
	}
	if got := sec.align.Options[sec.align.Value]; got != "Right" {
		t.Errorf("the alignment shows %q", got)
	}
	// Ok with nothing changed writes nothing.
	ts.clickButton(t, "Ok")
	if js := alertStateJSON(ts); strings.Contains(js, `"trading"`) {
		t.Errorf("Ok without a change wrote %s", js)
	}
	ts.openSettingsOn("trading")
	ts.w.Frame()
	sec.oneClick.Value = true
	sec.align.Value = 0
	ts.clickButton(t, "Ok")
	if js := alertStateJSON(ts); !strings.Contains(js, `"trading":{"oneClick":true,"align":"left"}`) {
		t.Errorf("after Ok the state is %s", js)
	}
	plain := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	plain.openChartSettings()
	plain.w.Frame()
	if slices.Contains(plain.chartSettings.tabs.Labels, "Trading") {
		t.Error("a shell without trading lists the section")
	}
}

// Each row does what its name says for the paper account.
func TestEachRowActs(t *testing.T) {
	set := func(ts *testShell, js string) {
		t.Helper()
		patch(t, ts, "settings", `{"trading":`+js+`}`)
		ts.w.Frame()
	}
	t.Run("Positions and orders", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		if len(ts.orderLines(ts.cur())) != 4 {
			t.Fatal("the fixture's lines")
		}
		set(ts, `{"positions":false}`)
		if lines := ts.orderLines(ts.cur()); len(lines) != 0 || len(ts.tradingOf().lines.set[ts.cur().id]) != 0 {
			t.Errorf("with Positions and orders off the chart has %+v", lines)
		}
	})
	t.Run("Reverse position button", func(t *testing.T) {
		ts, ft, _ := tradeSettingsShell(t)
		ts.openBottom(tradingTab)
		ts.w.Frame()
		b, ok := ts.w.FindButton("Reverse position " + ticker(btc))
		if !ok {
			t.Fatal("a position's row has no reverse button")
		}
		ts.w.Click(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2))
		ts.olPress(t, olConfirmLabel)
		if calls := ft.said(); len(calls) != 1 || calls[0] != "reverse "+btc {
			t.Fatalf("the button asked %q", calls)
		}
		set(ts, `{"reverse":false}`)
		ts.w.Frame()
		if _, ok := ts.w.FindButton("Reverse position " + ticker(btc)); ok {
			t.Error("with the row off the button is still there")
		}
	})
	t.Run("Trading controls", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		// The position's × and ⇅ are round buttons beside its box, and an order's × is in its box.
		lines := ts.orderLines(ts.cur())
		if l := lineByID(t, lines, positionLineID); len(l.Buttons) != 2 || !l.Buttons[0].OnHover || !l.Buttons[1].OnHover {
			t.Errorf("at the start the position's buttons are %+v, want both on hover only", l.Buttons)
		}
		for _, l := range lines {
			if l.ID != positionLineID && (!l.Close || !l.CloseOnHover) {
				t.Errorf("at the start the × of %s is %v, on hover only %v", l.ID, l.Close, l.CloseOnHover)
			}
		}
		set(ts, `{"controls":"always"}`)
		lines = ts.orderLines(ts.cur())
		if l := lineByID(t, lines, positionLineID); len(l.Buttons) != 2 || l.Buttons[0].OnHover || l.Buttons[1].OnHover {
			t.Errorf("always visible, the position's buttons are %+v", l.Buttons)
		}
		for _, l := range lines {
			if l.ID != positionLineID && (!l.Close || l.CloseOnHover) {
				t.Errorf("always visible, the × of %s is %v, on hover only %v", l.ID, l.Close, l.CloseOnHover)
			}
		}
	})
	t.Run("Project order for market orders", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		ts.openTicket(btc, paper.Buy, paper.Market, 0, "")
		ts.w.Frame()
		l := lineByID(t, ts.orderLines(ts.cur()), projectLineID)
		if l.Price != ts.lastClose() || l.Draggable || l.Close || l.Head != "1" || l.Label != "Buy market" || len(l.Dash) == 0 {
			t.Errorf("the projected order's line is %+v", l)
		}
		set(ts, `{"project":false}`)
		if slices.ContainsFunc(ts.orderLines(ts.cur()), func(l chart.PriceLine) bool { return l.ID == projectLineID }) {
			t.Error("with the row off the market order is still projected")
		}
	})
	t.Run("Profit and loss value", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		last := ts.lastClose()
		set(ts, `{"pnlPositions":"percent","pnlBrackets":"ticks"}`)
		lines := ts.orderLines(ts.cur())
		if l := lineByID(t, lines, positionLineID); l.Head != "2" || l.Label != pct(last/100-1) {
			t.Errorf("in percent the position is labelled %q", l.Label)
		}
		// A tick is the last decimal of the chart's prices.
		wantTicks := fmt.Sprintf("+%.0f ticks", 20*math.Pow(10, float64(ts.chart.Decimals())))
		for _, l := range lines {
			if l.Color == olTakeProfit && l.Label != wantTicks {
				t.Errorf("in ticks the take profit is labelled %q", l.Label)
			}
		}
		set(ts, `{"pnlPositionsOn":false,"pnlBracketsOn":false}`)
		for _, l := range ts.orderLines(ts.cur()) {
			if l.Label != "Long" && l.Label != "TP" && l.Label != "SL" && l.Label != "Buy limit" {
				t.Errorf("without P&L a line is labelled %q", l.Label)
			}
		}
		set(ts, `{"pnlPositionsOn":true,"pnlBracketsOn":true,"pnl":false}`)
		if l := lineByID(t, ts.orderLines(ts.cur()), positionLineID); l.Label != "Long" {
			t.Errorf("with Profit and loss value off the position is labelled %q", l.Label)
		}
	})
	t.Run("Execution marks", func(t *testing.T) {
		ts, ft, _ := tradeSettingsShell(t)
		ft.mu.Lock()
		ft.acct.History[0].Time = openBarTime(450) * 1000
		a := *ft.acct.Clone()
		ft.mu.Unlock()
		ts.setAccount(a)
		ts.w.Frame()
		marks := ts.executionMarks(ts.cur())
		if len(marks) != 1 || !marks[0].Up || marks[0].Time != openBarTime(450) || marks[0].Price != 100 || marks[0].Label != "" || marks[0].Color != ts.th.Up {
			t.Fatalf("the marks are %+v, want the buy at 100 without a label", marks)
		}
		set(ts, `{"markLabels":true}`)
		if m := ts.executionMarks(ts.cur()); len(m) != 1 || m[0].Label != "Buy 2 @ "+ts.priceLabel(btc, 100) {
			t.Errorf("with Execution labels the marks are %+v", m)
		}
		set(ts, `{"marks":false}`)
		if m := ts.executionMarks(ts.cur()); len(m) != 0 {
			t.Errorf("with Execution marks off the marks are %+v", m)
		}
	})
	t.Run("Extended price lines and alignment", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		if l := lineByID(t, ts.orderLines(ts.cur()), positionLineID); l.Short || l.Align != chart.AlignRight {
			t.Errorf("at the start the position's line is short %v, aligned %v", l.Short, l.Align)
		}
		set(ts, `{"extended":false,"align":"center"}`)
		for _, l := range ts.orderLines(ts.cur()) {
			if !l.Short || l.Align != chart.AlignCenter {
				t.Errorf("the line %q is short %v, aligned %v", l.Label, l.Short, l.Align)
			}
		}
		set(ts, `{"align":"left"}`)
		if l := lineByID(t, ts.orderLines(ts.cur()), positionLineID); l.Align != chart.AlignLeft {
			t.Errorf("aligned left the position's line is %v", l.Align)
		}
	})
	t.Run("Execution sound", func(t *testing.T) {
		ts, _, n := tradeSettingsShell(t)
		ts.openSettingsOn("trading")
		ts.w.Frame()
		sec := &ts.tradingOf().sect
		if sec.sound.Value || len(sec.soundName.Options) == 0 {
			t.Fatalf("Execution sound starts %v with the sounds %q", sec.sound.Value, sec.soundName.Options)
		}
		sec.sound.Value = true
		sec.soundName.Value = 1
		ts.clickButton(t, "Ok")
		want := n.Sounds()[1]
		if v := ts.tradingSettings(); v.execSound != want {
			t.Errorf("the settings' execution sound is %q, want %q", v.execSound, want)
		}
		if js := alertStateJSON(ts); !strings.Contains(js, `"execSound":"`+want+`"`) {
			t.Errorf("the state is %s", js)
		}
	})
	t.Run("In chart snapshots", func(t *testing.T) {
		ts, _, _ := tradeSettingsShell(t)
		if ts.tradingSettings().inSnapshots {
			t.Error("it starts on")
		}
		set(ts, `{"inSnapshots":true}`)
		if !ts.tradingSettings().inSnapshots {
			t.Error("the shell doesn't read it")
		}
	})
}

// A fill is a toast in the shown tab, in tradingview.com's words (50.3) and in the alert toast's frame; a
// hidden tab shows none, now or later.
func TestAnExecutionToastAndSound(t *testing.T) {
	ts, ft, _ := tradeSettingsShell(t)
	ft.price(btc, 101)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 3}))
	ts.settleTrading(t)
	title, ok1 := ts.w.Find("Market order executed on")
	tag, ok2 := ts.w.Find("Buy 3")
	at, ok3 := ts.w.Find("at " + ts.priceLabel(btc, 101))
	if !ok1 || !ok2 || !ok3 || ts.host.ToastCards(alOrderGroup) != 1 {
		t.Fatalf("the fill's toast isn't shown: %q", toastTexts(ts))
	}
	if left := ts.regions.chart.Min.X + 8 + 62; title.Min.X != left || tag.Min.X != left+6 || tag.Min.Y <= title.Min.Y || at.Min.X <= tag.Max.X || at.Min.Y != tag.Min.Y {
		t.Errorf("the toast's title is at %v, its tag at %v and its price at %v", title, tag, at)
	}
	hidden, hf, _ := tradeSettingsShell(t)
	hidden.SetHidden(true)
	hf.price(btc, 101)
	must(t)(hf.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Sell, Type: paper.Market, Qty: 1}))
	hidden.SetHidden(false)
	hidden.settleTrading(t)
	if hidden.saw("order executed on") || hidden.host.ToastCards(alOrderGroup) != 0 {
		t.Error("a tab that was hidden at the fill shows its toast")
	}
	if hidden.account().Positions[btc].Qty != 1 {
		t.Error("but it didn't take the account either")
	}
	// The sound and the system's notification are the process's and the page's (the desktop's
	// notify_events.go, the page's wire_trading.go): what they play is ExecutionNotice's.
	x := paper.Execution{Symbol: btc, Side: paper.Sell, Qty: 1, Price: 101}
	if text, sound, show := ExecutionNoticeFrom(x, []byte(`{"settings":{"trading":{"execSound":"Chime"}}}`)); text != "Sold 1 BTCUSDT at 101" || sound != "Chime" || !show {
		t.Errorf("a fill is told as %q with %q, shown %v", text, sound, show)
	}
	if _, sound, show := ExecutionNoticeFrom(x, []byte(`{"settings":{"trading":{"onlyRejections":true,"execSound":"Chime"}}}`)); sound != "" || show {
		t.Errorf("with only rejections a fill is told with %q, shown %v", sound, show)
	}
	if _, sound, show := ExecutionNoticeFrom(x, nil); sound != "" || !show {
		t.Errorf("without settings a fill is told with %q, shown %v", sound, show)
	}
}

// With Show only rejection notifications a fill has no toast, and a rejection still has one.
func TestOnlyRejections(t *testing.T) {
	ts, ft, _ := tradeSettingsShell(t)
	patch(t, ts, "settings", `{"trading":{"onlyRejections":true}}`)
	ts.w.Frame()
	ft.price(btc, 101)
	must(t)(ft.Place(context.Background(), paper.Order{Symbol: btc, Side: paper.Buy, Type: paper.Market, Qty: 3}))
	ts.settleTrading(t)
	if ts.saw("Bought 3 ") {
		t.Error("with only rejections a fill has a toast")
	}
	ft.fail = errors.New("order rejected: it needs 500000.00 and the account's buying power is 99000.00")
	ts.closePosition(btc, 0)
	ts.settleTrading(t)
	if !ts.saw("It needs 500000.00") {
		t.Errorf("the rejection has no toast: %q", toastTexts(ts))
	}
}

func toastTexts(ts *testShell) []string {
	var out []string
	for _, x := range ts.w.Texts() {
		out = append(out, x.Text)
	}
	return out
}
