package webclient

import (
	"context"
	"encoding/json"
	"reflect"
	"sync"
	"testing"
	"time"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
)

// ethServer is /api/live/subscribe keeping, for each request, which of its subs asked for extended hours.
type ethServer struct {
	mu   sync.Mutex
	subs [][]bool
	came chan struct{}
}

func (s *ethServer) Do(_ context.Context, r Request) (int, []byte, error) {
	if r.Path != "/api/live/subscribe" {
		return 404, []byte(`{"error":"no such route in this test"}`), nil
	}
	var body struct {
		Subs []struct {
			Symbol string `json:"symbol"`
			Eth    bool   `json:"eth"`
		} `json:"subs"`
	}
	if err := json.Unmarshal(r.Body, &body); err != nil {
		return 400, []byte(`{"error":"bad body"}`), nil
	}
	var eth []bool
	for _, b := range body.Subs {
		eth = append(eth, b.Eth)
	}
	s.mu.Lock()
	s.subs = append(s.subs, eth)
	s.mu.Unlock()
	s.came <- struct{}{}
	return 200, []byte(`{"unreachable":[]}`), nil
}

// A chart loaded with extended hours has a stream of its own beside the same symbol's without them: the page
// asks the server for both, the one with "eth", and each chart gets its own stream's bars.
func TestLiveWithExtendedHoursIsItsOwnStream(t *testing.T) {
	srv := &ethServer{came: make(chan struct{}, 100)}
	c := &Client{Fetch: srv, ClientID: "page1"}
	var _ shell.ExtendedLive = c
	var reg, ext taken
	fr := c.Live("US:AAPL", "Yahoo", "5m", reg.out)
	fe := c.LiveExtended("US:AAPL", "Yahoo", "5m", ext.out)
	defer fr.Stop()
	defer fe.Stop()
	c.LiveOpened()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case <-srv.came:
		case <-deadline:
			t.Fatal("the page didn't subscribe to both")
		}
		srv.mu.Lock()
		last := srv.subs[len(srv.subs)-1]
		srv.mu.Unlock()
		if reflect.DeepEqual(last, []bool{false, true}) {
			break
		}
	}
	pre := series.Candle{Time: 300, Open: 1, High: 2, Low: 1, Close: 2}
	js, _ := json.Marshal([]series.Candle{pre})
	c.LiveEvent([]byte(`{"symbol":"US:AAPL","provider":"Yahoo","tf":"5m","eth":true,"kind":"bars","state":"polling","poll":true,"source":"Yahoo","bars":` + string(js) + `}`))
	want := []live.Update{{State: live.Connecting}, {State: live.Polling, Poll: true, Source: "Yahoo", Bars: []series.Candle{pre}}}
	if got := ext.all(); !reflect.DeepEqual(got, want) {
		t.Errorf("the chart with extended hours got %+v, want %+v", got, want)
	}
	if got := reg.all(); !reflect.DeepEqual(got, []live.Update{{State: live.Connecting}}) {
		t.Errorf("the chart without them got %+v, want no bar of the other stream", got)
	}
}
