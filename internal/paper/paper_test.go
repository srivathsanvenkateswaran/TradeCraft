package paper

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"tradecraft/internal/series"
)

const btc = "BINANCE:BTCUSDT"

func f64(x float64) *float64 { return &x }

func near(t *testing.T, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9*math.Max(1, math.Abs(want)) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func mustPlace(t *testing.T, a *Account, o Order, last float64, at int64) []Execution {
	t.Helper()
	ex, err := a.Place(o, last, at, series.Freshness{})
	if err != nil {
		t.Fatalf("Place(%+v): %v", o, err)
	}
	return ex
}

func market(sym string, side Side, qty float64) Order {
	return Order{Symbol: sym, Side: side, Type: Market, Qty: qty}
}

func TestTheBrowsersAccountRoundTrips(t *testing.T) {
	raw, err := os.ReadFile("testdata/browser-account.json")
	if err != nil {
		t.Fatal(err)
	}
	var a Account
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	if a.FeePct != 0.05 || a.Initial != 100000 || len(a.Orders) != 5 || len(a.History) != 2 || len(a.Positions) != 2 {
		t.Fatalf("read %+v", a)
	}
	if o := a.Orders[1]; o.Type != Stop || !o.IsBracket || o.OCO == "" || o.Note != "stop loss" || o.Price == nil || *o.Price != 91200 {
		t.Errorf("the stop loss read as %+v", o)
	}
	out, err := json.Marshal(&a)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	json.Unmarshal(raw, &want)
	json.Unmarshal(out, &got)
	if !reflect.DeepEqual(want, got) {
		t.Errorf("written back as\n%s\nwant\n%s", out, raw)
	}
	// A clone writes the same, and shares nothing.
	c := a.Clone()
	c.Orders[4].Extra["trail"] = json.RawMessage("9")
	c.Positions["US:AAPL"].Extra["opened"] = json.RawMessage("1")
	out2, _ := json.Marshal(&a)
	if string(out2) != string(out) {
		t.Errorf("changing a clone changed the account")
	}
}

func TestFillIsTodaysFill(t *testing.T) {
	a := Fresh(100000)
	a.FeePct = 0.1
	steps := []struct {
		side           Side
		qty, px        float64
		qtyAfter, avg  float64
		cash, realized float64
		fee            float64
	}{
		{Buy, 10, 100, 10, 100, 98999, -1, 1},           // opening
		{Buy, 10, 110, 20, 105, 97897.9, -1.1, 1.1},     // adding
		{Sell, 5, 120, 15, 105, 98497.3, 74.4, 0.6},     // reducing
		{Sell, 25, 100, -10, 100, 100994.8, -77.5, 2.5}, // flipping
		{Buy, 10, 90, 0, 0, 100093.9, 99.1, 0.9},        // closing
	}
	for i, s := range steps {
		mustPlace(t, a, market(btc, s.side, s.qty), s.px, int64(1000+i))
		pos := a.Positions[btc]
		near(t, "qty", pos.Qty, s.qtyAfter)
		near(t, "avg", pos.Avg, s.avg)
		near(t, "cash", a.Cash, s.cash)
		h := a.History[0]
		near(t, "realized", h.Realized, s.realized)
		near(t, "fee", h.Fee, s.fee)
		if h.Time != int64(1000+i) || h.Side != s.side || h.Qty != s.qty || h.Price != s.px || h.Symbol != btc {
			t.Errorf("step %d's history entry is %+v", i, h)
		}
	}
	if _, ok := a.Positions[btc]; ok {
		t.Errorf("a closed position is still there: %+v", a.Positions)
	}
	if len(a.History) != 5 {
		t.Errorf("history has %d entries", len(a.History))
	}
	// The history keeps 500.
	for i := range 600 {
		mustPlace(t, a, market(btc, Buy, 0.001), 100, int64(i))
	}
	if len(a.History) != 500 {
		t.Errorf("history has %d entries, want 500", len(a.History))
	}
	// Closing by ClosePosition says "closed".
	ex, err := a.ClosePosition(btc, 0, 100, 5, series.Freshness{})
	if err != nil || len(ex) != 1 || ex[0].Note != "closed" || ex[0].Side != Sell {
		t.Errorf("ClosePosition: %+v, %v", ex, err)
	}
}

func TestCommissionKinds(t *testing.T) {
	for _, c := range []struct {
		com  *Commission
		fee  float64
		name string
	}{
		{&Commission{Kind: "percent", Value: 0.2}, 2, "percent"},
		{&Commission{Kind: "fixed", Value: 5}, 5, "fixed"},
		{&Commission{Kind: "perContract", Value: 0.5}, 5, "per contract"},
		{nil, 1, "feePct"},
	} {
		a := Fresh(100000)
		a.FeePct = 0.1
		a.Commission = c.com
		ex := mustPlace(t, a, market(btc, Buy, 10), 100, 1)
		near(t, c.name+" fee", ex[0].Fee, c.fee)
		near(t, c.name+" cash", a.Cash, 100000-1000-c.fee)
	}
}

func TestRejectedWithoutEnoughCash(t *testing.T) {
	a := Fresh(1000)
	if _, err := a.Place(market(btc, Buy, 20), 100, 1, series.Freshness{}); !errors.Is(err, ErrRejected) {
		t.Fatalf("buying 2000 with 1000: %v", err)
	}
	if a.Cash != 1000 || len(a.History) != 0 || len(a.Positions) != 0 {
		t.Fatalf("a rejected order changed the account: %+v", a)
	}
	if _, err := a.Place(Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 20, Price: f64(90)}, 100, 1, series.Freshness{}); !errors.Is(err, ErrRejected) {
		t.Errorf("a limit over the buying power: %v", err)
	}
	mustPlace(t, a, market(btc, Buy, 5), 100, 2)
	mustPlace(t, a, market(btc, Sell, 5), 100, 3) // reducing is always accepted
	mustPlace(t, a, market(btc, Sell, 9), 100, 4) // a short of 900 of 1000
	if _, err := a.Place(market(btc, Sell, 2), 100, 5, series.Freshness{}); !errors.Is(err, ErrRejected) {
		t.Errorf("a short over the buying power: %v", err)
	}
	if _, err := a.Place(market(btc, Buy, 0), 100, 5, series.Freshness{}); err == nil || errors.Is(err, ErrRejected) {
		t.Errorf("a quantity of 0: %v", err)
	}
}

func TestADelayedFillSaysSo(t *testing.T) {
	a := Fresh(100000)
	delayed := series.Freshness{Kind: series.Delayed, DelayMin: 15, Source: "Yahoo"}
	ex, err := a.Place(market("US:AAPL", Buy, 1), 200, 1, delayed)
	if err != nil {
		t.Fatal(err)
	}
	if ex[0].Fresh.Kind != series.Delayed {
		t.Errorf("the execution's freshness is %+v", ex[0].Fresh)
	}
	b, _ := json.Marshal(a.History[0])
	if !strings.Contains(string(b), `"delayed":true`) || !strings.Contains(string(b), `"delayMin":15`) {
		t.Errorf("a delayed fill is written as %s", b)
	}
	a.Place(market("US:AAPL", Buy, 1), 200, 2, series.Freshness{Kind: series.Live})
	b, _ = json.Marshal(a.History[0])
	if strings.Contains(string(b), "delayed") || strings.Contains(string(b), "fresh") {
		t.Errorf("a live fill is written as %s", b)
	}
}

func TestEquity(t *testing.T) {
	a := Fresh(100000)
	mustPlace(t, a, market(btc, Buy, 2), 100, 1)
	mustPlace(t, a, market("US:AAPL", Sell, 10), 50, 1)
	eq := a.Equity(func(s string) (float64, bool) {
		if s == btc {
			return 110, true
		}
		return 0, false
	})
	near(t, "equity", eq, 100000+2*10) // AAPL at its average
}

func TestResetKeepsTheFeePctOfAnOldAccount(t *testing.T) {
	raw, _ := os.ReadFile("testdata/browser-account.json")
	var a Account
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatal(err)
	}
	a.Reset(50000)
	if a.Initial != 50000 || a.Cash != 50000 || a.FeePct != 0.05 || len(a.Orders)+len(a.History)+len(a.Positions) != 0 {
		t.Errorf("reset to %+v", a)
	}
	b, _ := json.Marshal(&a)
	if !strings.Contains(string(b), `"orders":[]`) || !strings.Contains(string(b), `"positions":{}`) || !strings.Contains(string(b), `"history":[]`) {
		t.Errorf("a reset account is written as %s", b)
	}
	f := Fresh(0)
	if f.Initial != 100000 || f.Cash != 100000 || f.FeePct != 0 || f.Commission != nil {
		t.Errorf("Fresh(0) is %+v", f)
	}
}

func TestACIDIsOneOrder(t *testing.T) {
	a := Fresh(100000)
	o := Order{Symbol: btc, Side: Buy, Type: Limit, Qty: 1, Price: f64(90), CID: "c1"}
	mustPlace(t, a, o, 100, 1)
	ex := mustPlace(t, a, o, 100, 2)
	if len(a.Orders) != 1 || len(ex) != 0 {
		t.Fatalf("two places of one cid: %d orders", len(a.Orders))
	}
	m := market(btc, Buy, 1)
	m.CID = "c2"
	if ex := mustPlace(t, a, m, 100, 3); len(ex) != 1 || ex[0].CID != "c2" {
		t.Fatalf("the market order filled as %+v", ex)
	}
	if ex := mustPlace(t, a, m, 101, 4); len(ex) != 0 || len(a.History) != 1 {
		t.Errorf("a retried market order filled again: %+v", a.History)
	}
}
