package shell

import (
	"image"
	"sync/atomic"
	"testing"
	"time"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// statusShell is a shell on stateJSON whose clock is the returned one, in seconds since 1970, with every chart
// loaded and no live bars.
func statusShell(t *testing.T, stateJSON string, at time.Time) (*testShell, *atomic.Int64) {
	t.Helper()
	now := &atomic.Int64{}
	now.Store(at.Unix())
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive, f.bars = true, closedBars
		cfg.Now = func() time.Time { return time.Unix(now.Load(), 0) }
	})
	waitForAll(t, ts)
	return ts, now
}

func newYork(t *testing.T, y int, m time.Month, d, h, min, s int) time.Time {
	t.Helper()
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, m, d, h, min, s, 0, ny)
}

// The market item of the legend's pill for each state: TradingView's words and its light colours for Open,
// Pre-market and Closed (measurements 32.1), #42bda8 for Open in the dark theme (section 7), and our icons.
func TestTheIconPerStatus(t *testing.T) {
	for _, c := range []struct {
		name, symbol string
		at           time.Time
		status       market.MarketStatus
		word         string
		icon         *icons.Icon
		light, dark  string
	}{
		{"open", "US:AAPL", newYork(t, 2026, 12, 15, 10, 0, 0), market.Open, "Open", icons.StatusOpen, "#056656", "#42bda8"},
		{"before the open", "US:AAPL", newYork(t, 2026, 12, 15, 5, 0, 0), market.PreMarket, "Pre-market", icons.StatusPre, "#e65100", "#ff9100"},
		{"after the close", "US:AAPL", newYork(t, 2026, 12, 15, 17, 0, 0), market.PostMarket, "Post-market", icons.StatusPost, "#1848cc", "#5b9cf6"},
		{"at night", "US:AAPL", newYork(t, 2026, 12, 15, 22, 0, 0), market.Closed, "Closed", icons.StatusClosed, "#464646", "#b8b8b8"},
		{"on Christmas Day", "US:AAPL", newYork(t, 2026, 12, 25, 10, 0, 0), market.Holiday, "Holiday", icons.StatusHoliday, "#464646", "#b8b8b8"},
		{"crypto", "BINANCE:BTCUSDT", newYork(t, 2026, 12, 25, 3, 0, 0), market.Open, "Open", icons.StatusOpen, "#056656", "#42bda8"},
	} {
		for _, th := range []string{"light", "dark"} {
			ts, _ := statusShell(t, `{"panes":[{"symbol":"`+c.symbol+`","tf":"1h"}],"settings":{"theme":"`+th+`"}}`, c.at)
			if got, _ := ts.statusFor(c.symbol, c.at); got != c.status {
				t.Errorf("%s: the status is %q, want %q", c.name, got, c.status)
			}
			r := ts.markOf(t, ts.slot, marketMark)
			if r.Dy() != 18 {
				t.Errorf("%s, %s: the item is %d high, want 18", c.name, th, r.Dy())
			}
			want := c.light
			if th == "dark" {
				want = c.dark
			}
			m := ts.slot.market
			if len(m.marks) != 1 || m.marks[0].Text != c.word || m.marks[0].Color != theme.Hex(want) || m.marks[0].Icon == nil || m.icon != c.icon {
				t.Errorf("%s, %s: the item is %+v with the icon %p; want %q in %s with %p", c.name, th, m.marks, m.icon, c.word, want, c.icon)
			}
			ts.Close()
		}
	}
	// A spread has no hours, and no item.
	ts, _ := statusShell(t, `{"panes":[{"symbol":"SPREAD:BINANCE:BTCUSDT/BINANCE:ETHUSDT","tf":"1h"}]}`, newYork(t, 2026, 12, 15, 10, 0, 0))
	if r, ok := ts.chart.LegendExtra(marketMark); ok {
		t.Errorf("a spread has a market item at %v", r)
	}
}

// Our tooltip says what the market does and when that changes, as of the moment the pointer is on the item.
func TestTheTooltipSaysWhenItChanges(t *testing.T) {
	ts, now := statusShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}]}`, newYork(t, 2026, 12, 15, 13, 45, 0))
	hover := func() {
		t.Helper()
		ts.w.Move(600, 500)
		ts.w.Advance(time.Second)
		r := ts.markOf(t, ts.slot, marketMark)
		ts.w.Move(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
		ts.w.Advance(600 * time.Millisecond)
	}
	hover()
	if want := "Market open. Closes in 2 h 15 min"; !shows(ts, want) {
		t.Errorf("no tooltip %q: %v", want, ts.w.Texts())
	}
	// Twenty minutes on, with no change of the status in between, the tooltip counts from then.
	now.Add(20 * 60)
	hover()
	if want := "Market open. Closes in 1 h 55 min"; !shows(ts, want) {
		t.Errorf("twenty minutes later, no tooltip %q: %v", want, ts.w.Texts())
	}

	us := newYork(t, 2026, 12, 15, 0, 0, 0)
	for _, c := range []struct {
		symbol string
		at     time.Time
		want   string
	}{
		{"US:AAPL", us.Add(5 * time.Hour), "Pre-market. The market opens in 4 h 30 min"},
		{"US:AAPL", us.Add(15*time.Hour + 59*time.Minute + 30*time.Second), "Market open. Closes in less than a minute"},
		{"US:AAPL", us.Add(17 * time.Hour), "Post-market. Ends in 3 h"},
		{"US:AAPL", us.Add(22 * time.Hour), "Market closed. Pre-market opens in 6 h"},
		{"US:AAPL", newYork(t, 2026, 12, 25, 10, 0, 0), "Market closed for Christmas Day. Pre-market opens in 2 d 18 h"},
		{"NSE:RELIANCE", time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC), "Market closed. Opens in 15 h 30 min"},
		{"BINANCE:BTCUSDT", us, "Market open. It trades around the clock"},
	} {
		if got := ts.statusTip(c.symbol, c.at); got != c.want {
			t.Errorf("%s at %s: %q, want %q", c.symbol, c.at.Format(time.RFC3339), got, c.want)
		}
	}
}

// The item changes when the session does, with no data arriving: a second before New York's close the window
// is asked for a frame at the close, and that frame shows the next state.
func TestTheIconChangesOnTime(t *testing.T) {
	for _, c := range []struct {
		symbol       string
		at           time.Time
		before, then string
	}{
		{"US:AAPL", newYork(t, 2026, 12, 15, 15, 59, 59), "Open", "Post-market"}, // US stocks trade on after the close
		{"NSE:RELIANCE", time.Date(2026, 12, 15, 9, 59, 59, 0, time.UTC), "Open", "Closed"},
		{"CME:NQ1!", newYork(t, 2026, 12, 15, 16, 59, 59), "Open", "Closed"}, // the daily break, at 16:00 in Chicago
	} {
		ts, now := statusShell(t, `{"panes":[{"symbol":"`+c.symbol+`","tf":"1h"}]}`, c.at)
		if got := ts.slot.market.marks[0].Text; got != c.before {
			t.Fatalf("%s: a second before, the item says %q, want %q", c.symbol, got, c.before)
		}
		ts.w.Frame()
		due, ok := ts.w.Wakeup()
		if want := ts.w.Now().Add(time.Second); !ok || !due.Equal(want) {
			t.Fatalf("%s: the next frame is asked for %v (%v), want %v: the moment the session changes", c.symbol, due, ok, want)
		}
		now.Add(1)
		ts.w.Advance(time.Second)
		if got := ts.slot.market.marks[0].Text; got != c.then {
			t.Errorf("%s: at the change the item says %q, want %q", c.symbol, got, c.then)
		}
		ts.Close()
	}
}

// The frame asked for at the change shows it, also when the shell's clock reads a little behind the window's
// there (it is read later in the frame than the window's moment, or is another clock): the item doesn't stay
// and ask for a few more frames a moment apart.
func TestTheChangeShowsOnTheFrameAskedFor(t *testing.T) {
	at := newYork(t, 2026, 12, 15, 15, 59, 59)
	now := &atomic.Int64{}
	now.Store(at.UnixNano())
	ts := openTestShellWith(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}]}`, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive, f.bars = true, closedBars
		cfg.Now = func() time.Time { return time.Unix(0, now.Load()) }
	})
	waitForAll(t, ts)
	ts.w.Frame()
	due, ok := ts.w.Wakeup()
	if want := ts.w.Now().Add(time.Second); !ok || !due.Equal(want) {
		t.Fatalf("the next frame is asked for %v (%v), want %v", due, ok, want)
	}
	now.Add(int64(time.Second - 3*time.Millisecond)) // 3 ms behind the window's clock
	ts.w.Advance(time.Second)
	if got := ts.slot.market.marks[0].Text; got != "Post-market" {
		t.Errorf("on the frame asked for the item says %q, want Post-market", got)
	}
	if due, ok := ts.w.Wakeup(); ok && due.Sub(ts.w.Now()) < time.Second {
		t.Errorf("another frame is asked for %v after it", due.Sub(ts.w.Now()))
	}
}

// Of the charts of a grid, the soonest change is the frame the window is asked for.
func TestTheSoonestChartsChangeIsAskedFor(t *testing.T) {
	at := time.Date(2026, 12, 15, 9, 59, 0, 0, time.UTC) // NSE closes in a minute, New York's pre-market is hours away
	ts, _ := statusShell(t, `{"layout":"2v","panes":[{"symbol":"US:AAPL","tf":"1h"},{"symbol":"NSE:RELIANCE","tf":"1h"}]}`, at)
	ts.w.Frame()
	due, ok := ts.w.Wakeup()
	if want := ts.w.Now().Add(time.Minute); !ok || !due.Equal(want) {
		t.Errorf("the next frame is asked for %v (%v), want %v", due, ok, want)
	}
}

// Settings › Status line › Open market status (measurements 23.7): off hides the market item, at once as a
// preview and for good after Ok, in the chart's own look.
func TestOpenMarketStatusSettingHidesIt(t *testing.T) {
	ts, _ := statusShell(t, `{"panes":[{"symbol":"US:AAPL","tf":"1h"}]}`, newYork(t, 2026, 12, 15, 10, 0, 0))
	has := func() bool {
		ts.w.Frame()
		_, ok := ts.chart.LegendExtra(marketMark)
		return ok
	}
	if !has() {
		t.Fatal("the legend has no market item at the start")
	}
	d := &ts.chartSettings
	press(t, ts.w, settingsName)
	ts.w.Frame()
	ts.section(t, "Status line")
	if !d.marketStatus.Value {
		t.Fatal("Open market status isn't ticked at the start")
	}
	press(t, ts.w, "Open market status")
	if has() {
		t.Error("the item is still there while the dialog previews the setting off")
	}
	press(t, ts.w, "Cancel")
	if !has() {
		t.Error("Cancel didn't bring the item back")
	}
	press(t, ts.w, settingsName)
	ts.w.Frame()
	ts.section(t, "Status line")
	press(t, ts.w, "Open market status")
	press(t, ts.w, "Ok")
	if has() {
		t.Error("the item is there after Ok")
	}
	if !ts.sameLook(t, `{"legendMarketStatus":false}`) {
		t.Errorf("the chart's look is %s, want legendMarketStatus false", ts.lookJSON(t))
	}

	// Another shell on the same state finds it off, and ticking it again takes the key away.
	other := openShellOn(t, ts.store, &memPrefs{}, image.Pt(1280, 800), 1, func(f *fakeData, cfg *Config) {
		f.noLive, f.bars = true, closedBars
		cfg.Now = func() time.Time { return newYork(t, 2026, 12, 15, 10, 0, 0) }
	})
	waitForAll(t, other)
	if _, ok := other.chart.LegendExtra(marketMark); ok {
		t.Error("a shell opened on the saved state shows the item")
	}
	press(t, ts.w, settingsName)
	ts.w.Frame()
	ts.section(t, "Status line")
	if d.marketStatus.Value {
		t.Error("the dialog shows the setting ticked after it was saved off")
	}
	press(t, ts.w, "Open market status")
	press(t, ts.w, "Ok")
	if !has() || ts.lookJSON(t) != "null" {
		t.Errorf("ticked again: the item is there: %v, the chart's look %s", has(), ts.lookJSON(t))
	}
}

// A tab that was hidden while the session changed asks for nothing meanwhile, and is right in the first frame
// after it shows.
func TestAHiddenTabsItemIsRightWhenItShows(t *testing.T) {
	ts, now := statusShell(t, `{"panes":[{"symbol":"NSE:RELIANCE","tf":"1h"}]}`, time.Date(2026, 12, 15, 9, 59, 59, 0, time.UTC))
	if got := ts.slot.market.marks[0].Text; got != "Open" {
		t.Fatalf("before: %q", got)
	}
	ts.SetHidden(true)
	now.Add(3600)
	ts.SetHidden(false)
	ts.w.Frame()
	if got := ts.slot.market.marks[0].Text; got != "Closed" {
		t.Errorf("the first frame after the tab shows says %q, want Closed", got)
	}
}

// statusFor is the market's state at a moment and when it changes: nothing changes for crypto, and a symbol
// without hours is unknown.
func TestStatusForSaysWhatTheMarketDoes(t *testing.T) {
	at := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) // NSE has closed
	if got, next := (&Shell{}).statusFor("NSE:RELIANCE", at); got != market.Closed || !next.After(at) {
		t.Errorf("NSE at noon UTC is %q until %v", got, next)
	}
	if got, next := (&Shell{}).statusFor("BINANCE:BTCUSDT", at); got != market.Open || !next.IsZero() {
		t.Errorf("crypto is %q until %v, want open with no change", got, next)
	}
	if got, _ := (&Shell{}).statusFor("SPREAD:A/B", at); got != market.StatusUnknown {
		t.Errorf("a spread is %q", got)
	}
}
