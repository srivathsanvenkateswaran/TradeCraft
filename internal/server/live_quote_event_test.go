package server

import (
	"math"
	"strings"
	"testing"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
)

// A quote whose change isn't known (a Binance pair whose daily bars failed) is still an event, with a null
// change: encoding/json refuses a NaN, which left the event empty and the page's row without its price.
func TestAQuoteWithoutAChangeIsAnEvent(t *testing.T) {
	q := providers.Quote{Price: 45870.41, ChangePct: math.NaN()}
	ev := string(liveEvent(hub.Update{Sub: hub.Sub{Symbol: "BINANCE:BTCUSDT", Provider: "Binance", Kind: hub.QuoteKind}, State: live.Streaming, Quote: &q}))
	if !strings.Contains(ev, `"quote":{"price":45870.41,"changePct":null}`) {
		t.Errorf("the event is %q", ev)
	}
	q.ChangePct = -1.44
	ev = string(liveEvent(hub.Update{Sub: hub.Sub{Symbol: "BINANCE:BTCUSDT", Kind: hub.QuoteKind}, State: live.Streaming, Quote: &q}))
	if !strings.Contains(ev, `"quote":{"price":45870.41,"changePct":-1.44}`) {
		t.Errorf("the event is %q", ev)
	}
	// The close the change is from goes with it when the source said it.
	q.PrevClose = 46442.97
	ev = string(liveEvent(hub.Update{Sub: hub.Sub{Symbol: "BINANCE:BTCUSDT", Kind: hub.QuoteKind}, State: live.Streaming, Quote: &q}))
	if !strings.Contains(ev, `"quote":{"price":45870.41,"changePct":-1.44,"prevClose":46442.97}`) {
		t.Errorf("the event is %q", ev)
	}
	// Outside regular hours the trade after them goes in fields of its own, as /api/quotes has it.
	pre := providers.Quote{Price: 337.76, ChangePct: 2.75, PrevClose: 328.73, ExtPrice: 337.67, ExtChangePct: -0.03, Session: "pre"}
	ev = string(liveEvent(hub.Update{Sub: hub.Sub{Symbol: "US:AAPL", Kind: hub.QuoteKind}, State: live.Polling, Quote: &pre}))
	if !strings.Contains(ev, `"quote":{"price":337.76,"changePct":2.75,"prevClose":328.73,"extPrice":337.67,"extChangePct":-0.03,"session":"pre"}`) {
		t.Errorf("the pre-market event is %q", ev)
	}
}
