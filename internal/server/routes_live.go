package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// Live prices for pages (internal/hub): the app holds each upstream stream once, and a page subscribes
// to those of its charts on the event stream it has open already.
//
//	GET  /api/events?client=<id>   the page's one stream; "live" events carry its subscriptions' updates
//	POST /api/live/subscribe       { client, subs: [{ symbol, provider, tf, kind, priority }] } sets the
//	                               client's subscriptions; answers { unreachable: ["binance"] }
//
// The subscriptions belong to the stream: when it ends they go, and the page sends them again when the
// next one is open.

// maxLiveSubs is how many live streams one page may have: sixteen charts with their compares and a long
// watchlist are far below it.
const maxLiveSubs = 1024

// liveSub is one subscription as a page names it, and a "live" event's head.
type liveSub struct {
	Symbol   string `json:"symbol"`
	Provider string `json:"provider"`
	TF       string `json:"tf"`
	Kind     string `json:"kind,omitempty"`     // "bars" when left out
	Priority string `json:"priority,omitempty"` // "chart" when left out, or "watchlist"
}

// liveClients is the pages' subscriptions, by client id.
type liveClients struct {
	mu      sync.Mutex
	clients map[string]*liveClient
}

type liveClient struct {
	gen  uint64 // the event stream the subscriptions belong to
	subs map[hub.Sub]*hub.Subscription
}

func init() {
	register(func(s *Server) {
		s.live.clients = map[string]*liveClient{}
		s.events.gone = s.live.gone
		s.OnHealth(func(h map[string]any) { h["live"] = s.hub.Stats() })
		s.api("POST /api/live/subscribe", s.liveSubscribe)
	})
}

func (s *Server) liveSubscribe(r *http.Request) (any, error) {
	var body struct {
		Client string    `json:"client"`
		Subs   []liveSub `json:"subs"`
	}
	if err := ReadBody(r, 1e6, &body); err != nil {
		return nil, err
	}
	if body.Client == "" {
		body.Client = r.Header.Get("x-tc-client")
	}
	if !clientIDRe.MatchString(body.Client) {
		return nil, Errorf(400, "client must be the id of your event stream: 1 to 32 letters, digits, _ or -")
	}
	if len(body.Subs) > maxLiveSubs {
		return nil, Errorf(400, "At most %d live streams for one page", maxLiveSubs)
	}
	want := map[hub.Sub]providers.Priority{}
	for _, b := range body.Subs {
		if b.Symbol == "" || len(b.Symbol) > 200 || len(b.Provider) > 100 {
			return nil, Errorf(400, "A live stream needs a symbol")
		}
		if _, err := series.ParseTf(b.TF); err != nil {
			return nil, Errorf(400, "%s", err.Error())
		}
		if b.Kind == "" {
			b.Kind = "bars"
		}
		if b.Kind != "bars" && b.Kind != "trades" {
			return nil, Errorf(400, "kind must be bars or trades")
		}
		p := providers.PriorityLive
		switch b.Priority {
		case "", "chart":
		case "watchlist":
			p = providers.PriorityWatchlist
		default:
			return nil, Errorf(400, "priority must be chart or watchlist")
		}
		key := hub.Sub{Symbol: b.Symbol, TF: b.TF, Provider: b.Provider, Kind: b.Kind}
		if old, ok := want[key]; !ok || p < old {
			want[key] = p
		}
	}
	gen := s.events.current(body.Client)
	if gen == 0 {
		return nil, Errorf(409, "Open /api/events?client=%s first: live prices arrive on that stream", body.Client)
	}
	s.live.set(s, body.Client, gen, want)
	unreachable := []string{}
	for _, source := range []string{"binance", "binance-futures"} {
		if !s.hub.Reachable(source) {
			unreachable = append(unreachable, source)
		}
	}
	return map[string]any{"unreachable": unreachable}, nil
}

// set makes want the subscriptions of client's stream gen: those it has and doesn't want end, those it
// wants and doesn't have start.
func (l *liveClients) set(s *Server, client string, gen uint64, want map[hub.Sub]providers.Priority) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.clients[client]
	if c != nil && c.gen != gen {
		// Of a stream that has ended, whose end hasn't been told yet.
		for _, sub := range c.subs {
			sub.Cancel()
		}
		c = nil
	}
	if c == nil {
		c = &liveClient{gen: gen, subs: map[hub.Sub]*hub.Subscription{}}
		l.clients[client] = c
	}
	for key, sub := range c.subs {
		if _, ok := want[key]; !ok {
			sub.Cancel()
			delete(c.subs, key)
		}
	}
	for key, prio := range want {
		if _, ok := c.subs[key]; ok {
			continue
		}
		name := liveKey(key)
		// The subscription is known only once Subscribe has returned, and its first update may come before.
		var sub *hub.Subscription
		ready := make(chan struct{})
		sub = s.hub.Subscribe(key, prio, func(u hub.Update) {
			<-ready
			s.events.send(client, gen, name, u, sub.Resync)
		})
		close(ready)
		c.subs[key] = sub
	}
	if len(c.subs) == 0 {
		delete(l.clients, client)
	}
}

// gone ends the subscriptions of client's stream gen, which has ended.
func (l *liveClients) gone(client string, gen uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.clients[client]
	if c == nil || c.gen != gen {
		return
	}
	for _, sub := range c.subs {
		sub.Cancel()
	}
	delete(l.clients, client)
}

// count is how many subscriptions the pages have.
func (l *liveClients) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, c := range l.clients {
		n += len(c.subs)
	}
	return n
}

func liveKey(s hub.Sub) string {
	return strings.Join([]string{s.Symbol, s.TF, s.Provider, s.Kind}, "\x00")
}

// liveEvent is one update as a "live" event: the subscription it belongs to as the page named it, the
// state ("connecting", "streaming" or "polling"), and when it has bars: the bars, whether they are a poll's
// last bars (poll) and from which source (source), how current they are (fresh), and whether the page may
// have missed some before them (gap).
func liveEvent(u hub.Update) []byte {
	state := "connecting"
	switch u.State {
	case live.Streaming:
		state = "streaming"
	case live.Polling:
		state = "polling"
	}
	data, _ := json.Marshal(struct {
		liveSub
		State  string           `json:"state"`
		Bars   []series.Candle  `json:"bars,omitempty"`
		Poll   bool             `json:"poll,omitempty"`
		Source string           `json:"source,omitempty"`
		Fresh  series.Freshness `json:"fresh,omitzero"`
		Gap    bool             `json:"gap,omitempty"`
	}{liveSub{Symbol: u.Sub.Symbol, Provider: u.Sub.Provider, TF: u.Sub.TF, Kind: u.Sub.Kind}, state, u.Bars, u.Poll, u.Source, u.Fresh, u.Gap})
	return []byte(fmt.Sprintf("event: live\ndata: %s\n\n", data))
}
