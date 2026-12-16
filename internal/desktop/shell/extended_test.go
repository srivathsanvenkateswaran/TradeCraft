package shell

import (
	"context"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// sessionBars is Friday 2 January 2026 in New York in 5 minute bars from 04:00 to 20:00: the pre-market, the
// regular session from 09:30 to 16:00 and the post-market.
func sessionBars() []series.Candle {
	open := time.Date(2026, time.January, 2, 9, 0, 0, 0, time.UTC) // 04:00 New York
	out := make([]series.Candle, 16*12)
	for i := range out {
		p := 100 + float64(i%7)
		out[i] = series.Candle{Time: open.Add(time.Duration(i) * 5 * time.Minute).Unix(), Open: p, High: p + 1, Low: p - 1, Close: p + 0.5, Volume: 10}
	}
	return out
}

// inSession is whether a bar of sessionBars opened in the regular session.
func inSession(b series.Candle) bool {
	at := time.Unix(b.Time, 0).UTC()
	m := at.Hour()*60 + at.Minute()
	return at.Day() == 2 && m >= 14*60+30 && m < 21*60
}

func extData() *stockData {
	return &stockData{bars: map[string][]series.Candle{"* 5m": sessionBars(), "* 1D": dayBars(300, 100), "* 1h": openBars}}
}

// setExtended writes settings.extendedHours, as the Settings dialog's Ok does.
func (ts *testShell) setExtended(on bool) {
	ts.store.Update("test", func(st *state.State) {
		if st.Settings == nil {
			st.Settings = &state.Settings{}
		}
		st.Settings.ExtendedHours = &on
	})
}

// With the setting on, a US stock's bars within the day are asked for with the pre- and post-market
// sessions, in the load and in a page of older bars; with it off, as before.
func TestExtendedHoursAsksForPrePost(t *testing.T) {
	d := extData()
	ts := stockShell(t, `{"settings":{"extendedHours":true},"panes":[{"symbol":"US:AAPL","tf":"5m"}]}`, d, false)
	asks := d.loads("US:AAPL", "5m")
	if len(asks) != 1 || !asks[0].Ext {
		t.Fatalf("the load asked %+v, want one request with extended hours", asks)
	}
	if _, err := ts.bars().CandlesBefore(context.Background(), "US:AAPL", "5m", sessionBars()[50].Time, 20); err != nil {
		t.Fatal(err)
	}
	if asks = d.loads("US:AAPL", "5m"); len(asks) != 2 || !asks[1].Ext || asks[1].End == 0 {
		t.Fatalf("a page of older bars asked %+v, want it with extended hours", asks)
	}
	// A day's bars have no sessions to add.
	if _, err := ts.bars().Candles(context.Background(), "US:AAPL", "1D", 100); err != nil {
		t.Fatal(err)
	}
	if asks = d.loads("US:AAPL", "1D"); len(asks) != 1 || asks[0].Ext {
		t.Fatalf("a day's bars were asked for as %+v, want without the option", asks)
	}

	off := stockShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"5m"}]}`, extData(), false)
	if off.shown.ExtendedHours || off.optsFor("US:AAPL", "5m").ext {
		t.Fatal("extended hours are on without the setting")
	}
}

// The bars outside the regular session are shaded on a chart loaded with extended hours, and none is without.
func TestExtendedHoursShadeTheBarsOutsideTheSession(t *testing.T) {
	d := extData()
	ts := stockShell(t, `{"settings":{"extendedHours":true},"panes":[{"symbol":"US:AAPL","tf":"5m"}]}`, d, false)
	bars := ts.chart.Data().Bars
	shade := ts.chart.SessionShade()
	if len(shade) != len(bars) {
		t.Fatalf("%d bars are marked, the chart has %d", len(shade), len(bars))
	}
	// The bars before the open are the pre-market's and those from the close on the post-market's, which
	// tradingview.com shades in two colours.
	for i, b := range bars {
		at := time.Unix(b.Time, 0).UTC()
		want := chart.InSession
		switch m := at.Hour()*60 + at.Minute(); {
		case inSession(b):
		case at.Day() == 2 && m < 14*60+30:
			want = chart.PreMarket
		case at.Day() == 2:
			want = chart.PostMarket
		default:
			continue // another day's bars: before or after, by that day's session
		}
		if shade[i] != want {
			t.Fatalf("the bar of %s is marked %v, want %v", at.Format(time.DateTime), shade[i], want)
		}
	}
	if !slices.Contains(shade, chart.PreMarket) || !slices.Contains(shade, chart.PostMarket) {
		t.Fatalf("the marks have no pre-market or no post-market bar: %v", shade)
	}
	ts.setExtended(false)
	waitCompares(t, ts)
	if shade := ts.chart.SessionShade(); len(shade) != 0 {
		t.Fatalf("with the setting off %d bars are marked", len(shade))
	}
}

// Crypto has no sessions: the setting asks for nothing differently, loads nothing again and shades nothing.
func TestExtendedHoursOffOnCrypto(t *testing.T) {
	d := extData()
	ts := stockShell(t, `{"settings":{"extendedHours":true},"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"5m"}]}`, d, false)
	asks := d.loads("BINANCE:BTCUSDT", "5m")
	if len(asks) != 1 || asks[0].Ext {
		t.Fatalf("the load asked %+v, want one request without the option", asks)
	}
	if shade := ts.chart.SessionShade(); len(shade) != 0 {
		t.Errorf("%d bars of a crypto chart are marked as outside a session", len(shade))
	}
	data := ts.chart.Data()
	ts.setExtended(false)
	waitCompares(t, ts)
	ts.setExtended(true)
	waitCompares(t, ts)
	if n := len(d.loads("BINANCE:BTCUSDT", "5m")); n != 1 || ts.chart.Data() != data {
		t.Errorf("the setting loaded the crypto chart %d times more", n-1)
	}
}

// A change of either setting loads every chart and every compare it counts for once more, in every chart of
// the grid, and each chart keeps the bars it showed in view.
func TestAToggleReloadsEveryChart(t *testing.T) {
	for _, tc := range []struct {
		name, tf string
		set      func(ts *testShell, on bool)
		ext      bool
	}{
		{"extended hours", "5m", (*testShell).setExtended, true},
		{"ADJ", "1D", func(ts *testShell, on bool) {
			ts.store.Update("test", func(st *state.State) {
				if st.Settings == nil {
					st.Settings = &state.Settings{}
				}
				st.Settings.Adjust = &on
			})
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := extData()
			ts := stockShell(t, `{"layout":"2h","active":0,"panes":[{"symbol":"US:AAA","tf":"`+tc.tf+`","compare":["US:BBB"]},{"symbol":"US:CCC","tf":"`+tc.tf+`"}]}`, d, false)
			symbols := []string{"US:AAA", "US:BBB", "US:CCC"}
			for _, sym := range symbols {
				if n := len(d.loads(sym, tc.tf)); n != 1 {
					t.Fatalf("%s was loaded %d times at the start", sym, n)
				}
			}
			// Each chart is moved off its first view.
			var views []shownOf
			for _, sl := range ts.slots {
				sl.chart.Pan(240)
			}
			ts.settle()
			for _, sl := range ts.slots {
				views = append(views, viewOfChart(sl))
			}
			for _, on := range []bool{true, false} {
				tc.set(ts, on)
				waitCompares(t, ts)
				for _, sym := range symbols {
					asks := d.loads(sym, tc.tf)
					want := 2
					if !on {
						want = 3
					}
					if len(asks) != want || asks[len(asks)-1].Ext != (on && tc.ext) {
						t.Fatalf("%s with the setting %v: asked %+v, want %d requests, the last with extended hours %v", sym, on, asks, want, on && tc.ext)
					}
				}
				for i, sl := range ts.slots {
					if got := viewOfChart(sl); got != views[i] {
						t.Errorf("chart %d with the setting %v shows %+v, want the view it had, %+v", i, on, got, views[i])
					}
				}
				if got := len(ts.chart.Compares()); got != 1 || len(ts.slots[0].chart.Compares()[0].Bars) == 0 {
					t.Errorf("with the setting %v the first chart has %d compares with bars", on, got)
				}
			}
		})
	}
}

// shownOf is where a chart's time scale is: the time of the bar at its right edge and the bars' spacing.
type shownOf struct {
	right   int64
	spacing float64
}

func viewOfChart(sl *slot) shownOf {
	v := sl.chart.View()
	bars := sl.chart.Data().Bars
	i := min(max(int(v.To), 0), len(bars)-1)
	return shownOf{bars[i].Time, sl.chart.Spacing()}
}

// Settings › Symbol has "Extended trading hours": Ok writes settings.extendedHours in the dialog's one write
// and the chart is loaded again with it; Cancel writes nothing.
func TestSettingsExtendedTradingHours(t *testing.T) {
	d := extData()
	ts := stockShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"5m"}]}`, d, false)
	dlg := &ts.chartSettings
	open := func() {
		press(t, ts.w, settingsName)
		ts.w.Frame()
		ts.section(t, "Symbol")
	}
	open()
	if dlg.extended.Value {
		t.Fatal("Extended trading hours is ticked at the start")
	}
	press(t, ts.w, extendedName)
	if !dlg.extended.Value || !dlg.draft.ExtendedHours {
		t.Fatal("a click didn't tick Extended trading hours")
	}
	press(t, ts.w, "Cancel")
	waitCompares(t, ts)
	if ts.setting(t, "extendedHours") != "" || len(d.loads("US:AAPL", "5m")) != 1 {
		t.Fatalf("Cancel left settings.extendedHours %q and %d loads", ts.setting(t, "extendedHours"), len(d.loads("US:AAPL", "5m")))
	}
	open()
	press(t, ts.w, extendedName)
	if n := len(d.loads("US:AAPL", "5m")); n != 1 {
		t.Errorf("the tick loaded the chart before Ok (%d loads)", n)
	}
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	press(t, ts.w, "Ok")
	waitCompares(t, ts)
	asks := d.loads("US:AAPL", "5m")
	if writes != 1 || ts.setting(t, "extendedHours") != "true" || len(asks) != 2 || !asks[1].Ext {
		t.Fatalf("after Ok: %d writes, settings.extendedHours %q, loads %+v", writes, ts.setting(t, "extendedHours"), asks)
	}
	if !slices.ContainsFunc(ts.chart.SessionShade(), func(p chart.SessionPart) bool { return p != chart.InSession }) {
		t.Error("no bar is shaded after Ok")
	}
}

// The session's button is tradingview.com's (measurements 48): on a chart of bars within the day of a US stock
// it is right after the clock and reads RTH, its menu is headed Session with Regular marked, and a pick of
// Extended writes settings.extendedHours once, loads the chart with the pre- and post-market bars and makes
// the button read ETH. A crypto chart and a daily chart have none.
func TestTheSessionButtonPicksExtendedHours(t *testing.T) {
	d := extData()
	ts := stockShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"5m"}]}`, d, false)
	b := &ts.bottom.sess
	clock, sess := button(t, ts.w, clockName), button(t, ts.w, sessRegularName)
	if sess.Min.X != clock.Max.X || sess.Dy() != 38 {
		t.Errorf("RTH is at %v and the clock at %v: want it right after the clock, 38 high", sess, clock)
	}
	writes := 0
	defer ts.store.Subscribe(func(state.Change) { writes++ })()
	press(t, ts.w, sessRegularName)
	if items := b.menu.Items; !b.menu.IsOpen(&ts.host) || len(items) != 3 || items[0].Header != "Session" ||
		items[1].Label != "Regular" || !items[1].Picked || items[2].Label != "Extended" || items[2].Picked {
		t.Fatalf("the menu is open %v with %+v", b.menu.IsOpen(&ts.host), items)
	}
	pick := func(row string) {
		t.Helper()
		if !b.menu.IsOpen(&ts.host) {
			press(t, ts.w, sessLabel(ts.shown.ExtendedHours))
		}
		r, ok := findIn(ts.w, b.menu.Rect(), row)
		if !ok {
			t.Fatalf("the menu has no row %q", row)
		}
		ts.w.Click(centre(r))
		ts.w.Frame()
	}
	pick("Regular")
	if writes != 0 {
		t.Fatalf("a pick of the row in use wrote %d times", writes)
	}
	pick("Extended")
	waitCompares(t, ts)
	ts.w.Frame()
	asks := d.loads("US:AAPL", "5m")
	if writes != 1 || ts.setting(t, "extendedHours") != "true" || len(asks) != 2 || !asks[1].Ext {
		t.Fatalf("after Extended: %d writes, settings.extendedHours %q, loads %+v", writes, ts.setting(t, "extendedHours"), asks)
	}
	if _, ok := ts.w.FindButton(sessExtendedName); !ok {
		t.Error("the button doesn't read ETH with extended trading hours")
	}
	pick("Regular")
	waitCompares(t, ts)
	if writes != 2 || ts.setting(t, "extendedHours") != "false" {
		t.Errorf("after Regular: %d writes, settings.extendedHours %q", writes, ts.setting(t, "extendedHours"))
	}

	for _, state := range []string{`{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"5m"}]}`, `{"panes":[{"symbol":"US:AAPL","tf":"1D"}]}`} {
		ts := stockShell(t, state, extData(), false)
		for _, name := range []string{sessRegularName, sessExtendedName} {
			if _, ok := ts.w.FindButton(name); ok {
				t.Errorf("%s: the bar has the button %s", state, name)
			}
		}
	}
}
