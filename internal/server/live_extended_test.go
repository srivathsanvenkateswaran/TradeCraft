package server

import (
	"strings"
	"testing"

	"tradecraft/internal/hub/hubtest"
)

// A subscription with eth is a stream of its own, and its events say eth, so that a page with the same
// symbol on two charts, one with extended hours and one without, gives each its own bars.
func TestALiveStreamWithExtendedHoursSaysSo(t *testing.T) {
	s, _, c := hubServer(t)
	c.Set("US:AAPL", hubtest.Bar(0, 1))
	h := host
	w, _, _ := h.stream(t, s, "p1")
	body := `{"client":"p1","subs":[{"symbol":"US:AAPL","provider":"Yahoo","tf":"5m"},{"symbol":"US:AAPL","provider":"Yahoo","tf":"5m","eth":true}]}`
	if got := h.do(s, "POST", "/api/live/subscribe", body, "x-qt", "1", "Content-Type", "application/json"); got.Code != 200 {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	count := func(eth bool) int {
		n := 0
		for _, e := range w.got() {
			if strings.HasPrefix(e, "live") && strings.Contains(e, `"symbol":"US:AAPL"`) && strings.Contains(e, `"eth":true`) == eth {
				n++
			}
		}
		return n
	}
	waitFor(t, "an event of each stream", func() bool { return count(false) >= 1 && count(true) >= 1 })
	s.live.mu.Lock()
	n := len(s.live.clients["p1"].subs)
	s.live.mu.Unlock()
	if n != 2 {
		t.Errorf("the page has %d subscriptions, want the two streams apart", n)
	}
}
