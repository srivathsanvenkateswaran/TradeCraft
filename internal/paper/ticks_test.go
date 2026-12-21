package paper

import "testing"

// A futures contract steps by its exchange's tick, not by its last decimal: ES in quarters (review of
// fix/trading-ticket, should-fix 4). Other symbols have no tick of their own here.
func TestTickOf(t *testing.T) {
	for sym, want := range map[string]float64{
		"CME_MINI:ES1!": 0.25, "CME_MINI:MES2!": 0.25, "YAHOO:ES=F": 0.25, "CBOT:ZB1!": 1.0 / 32,
		"CBOT_MINI:YM1!": 1, "NYMEX:CL1!": 0.01, "BINANCE:BTCUSDT": 0, "NASDAQ:AAPL": 0, "CME:XX1!": 0, "ES1!": 0,
	} {
		if got := TickOf(sym); got != want {
			t.Errorf("TickOf(%s) = %v, want %v", sym, got, want)
		}
	}
}
