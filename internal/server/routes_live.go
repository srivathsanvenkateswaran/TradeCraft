package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/hub"
	"tradecraft/internal/jsonx"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// Live prices for pages (internal/hub): the app holds each upstream stream once, and a page subscribes
// to those of its charts on the event stream it has open already.
//
//	GET  /api/events?client=<id>   the page's one stream; "live" events carry its subscriptions' updates
//	POST /api/live/subscribe       { client, subs: [{ symbol, provider, tf, kind, priority }] } sets the
//	                               client's subscriptions; answers { unreachable: ["binance"] }. kind is
//	                               "bars" (the default), "trades", or "quote": a watchlist row's price and
//	                               the day's change, without tf, as "live" events with a "quote"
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
	// Join is a number the page changes when another of its charts joins the stream: the last bars are
	// sent again, as every chart gets them that joins a stream in the desktop app.
	Join int `json:"join,omitempty"`
	// Eth is for a chart loaded with the pre- and post-market sessions (/api/candles' eth=1): a stream of its
	// own, whose last bars are asked for with them.
	Eth bool `json:"eth,omitempty"`
}

// liveWant is what a page asks for one stream.
type liveWant struct {
	prio providers.Priority
	join int
}

// liveHeld is one subscription a page has, and what it asked for it last.
type liveHeld struct {
	*hub.Subscription
	liveWant
}

// liveClients is the pages' subscriptions, by client id.
type liveClients struct {
	mu      sync.Mutex
	clients map[string]*liveClient
}

type liveClient struct {
	gen  uint64 // the event stream the subscriptions belong to
	subs map[hub.Sub]*liveHeld
}

func init() {
	register(func(s *Server) {
		s.live.clients = map[string]*liveClient{}
		s.events.gone = s.live.gone
		s.events.owner = s.ownerOf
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
	want := map[hub.Sub]liveWant{}
	for _, b := range body.Subs {
		if b.Symbol == "" || len(b.Symbol) > 200 || len(b.Provider) > 100 {
			return nil, Errorf(400, "A live stream needs a symbol")
		}
		if b.Kind == "" {
			b.Kind = "bars"
		}
		if b.Kind != "bars" && b.Kind != "trades" && b.Kind != hub.QuoteKind {
			return nil, Errorf(400, "kind must be bars, trades or quote")
		}
		if b.Kind == hub.QuoteKind {
			b.TF, b.Eth = "", false // a quote has no interval
		} else if _, err := series.ParseTf(b.TF); err != nil {
			return nil, Errorf(400, "%s", err.Error())
		}
		p := providers.PriorityLive
		switch b.Priority {
		case "", "chart":
		case "watchlist":
			p = providers.PriorityWatchlist
		default:
			return nil, Errorf(400, "priority must be chart or watchlist")
		}
		key := hub.Sub{Symbol: b.Symbol, TF: b.TF, Provider: b.Provider, Kind: b.Kind, Extended: b.Eth}
		if old, ok := want[key]; ok {
			p, b.Join = min(p, old.prio), max(b.Join, old.join)
		}
		want[key] = liveWant{p, b.Join}
	}
	gen, owner := s.events.currentOf(body.Client)
	if gen == 0 {
		return nil, Errorf(409, "Open /api/events?client=%s first: live prices arrive on that stream", body.Client)
	}
	if owner != s.ownerOf(r) {
		return nil, Errorf(409, "The event stream of client %s was opened by another browser", body.Client)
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
// wants and doesn't have start, and those it has take the priority asked for now, and the last bars again
// when their join number changed. A stream that has ended meanwhile gets none: its end has been told
// (gone), or will find nothing to end. Events.mu is taken under l.mu here, and gone takes l.mu without it.
func (l *liveClients) set(s *Server, client string, gen uint64, want map[hub.Sub]liveWant) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// First whether the request is for the stream the id has now: a late one for a stream that ended must
	// not end what the next stream has subscribed.
	if s.events.current(client) != gen {
		return
	}
	c := l.clients[client]
	if c != nil && c.gen != gen {
		// Of a stream that has ended, whose end hasn't been told yet.
		for _, sub := range c.subs {
			sub.Cancel()
		}
		delete(l.clients, client)
		c = nil
	}
	if c == nil {
		c = &liveClient{gen: gen, subs: map[hub.Sub]*liveHeld{}}
		l.clients[client] = c
	}
	for key, sub := range c.subs {
		if _, ok := want[key]; !ok {
			sub.Cancel()
			delete(c.subs, key)
			s.events.drop(client, gen, liveKey(key)) // what still waits for the page
		}
	}
	for key, w := range want {
		if have, ok := c.subs[key]; ok {
			if have.prio != w.prio {
				have.SetPriority(w.prio)
			}
			if have.join != w.join {
				have.Again() // a chart that joins has missed nothing: no Gap
			}
			have.liveWant = w
			continue
		}
		name := liveKey(key)
		// The subscription is known only once Subscribe has returned, and its first update may come before.
		var sub *hub.Subscription
		ready := make(chan struct{})
		sub = s.hub.Subscribe(key, w.prio, func(u hub.Update) {
			<-ready
			s.events.send(client, gen, name, u, sub.Resync)
		})
		close(ready)
		c.subs[key] = &liveHeld{sub, w}
	}
	if len(c.subs) == 0 {
		delete(l.clients, client)
	}
}

// ownerOf is who r comes from, for the client ids: the machine the server runs on, or one paired browser.
// A client id belongs to the one that opened its event stream.
func (s *Server) ownerOf(r *http.Request) string {
	if fromHost(r) {
		return "host"
	}
	if b := s.pairing.paired(r); b != nil {
		return "browser:" + b.ID
	}
	return ""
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
	key := strings.Join([]string{s.Symbol, s.TF, s.Provider, s.Kind}, "\x00")
	if s.Extended {
		key += "\x00eth"
	}
	return key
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
		Quote  *liveQuote       `json:"quote,omitempty"`
	}{liveSub{Symbol: u.Sub.Symbol, Provider: u.Sub.Provider, TF: u.Sub.TF, Kind: u.Sub.Kind, Eth: u.Sub.Extended}, state, u.Bars, u.Poll, u.Source, u.Fresh, u.Gap, quoteOf(u)})
	return []byte(fmt.Sprintf("event: live\ndata: %s\n\n", data))
}

// liveQuote is a "quote" subscription's price and the day's change, as /api/quotes has them: a change that
// isn't known (NaN, a Binance pair whose daily bars failed) is null, which encoding/json can't write of a float.
type liveQuote struct {
	Price     jsonx.F `json:"price"`
	ChangePct jsonx.F `json:"changePct"`
	PrevClose jsonx.F `json:"prevClose,omitzero"` // the close the change is from, when the source says it
	// The trade outside the regular session, when there is one, as /api/quotes has it.
	ExtPrice     jsonx.F `json:"extPrice,omitzero"`
	ExtChangePct jsonx.F `json:"extChangePct,omitzero"`
	Session      string  `json:"session,omitempty"`
}

func quoteOf(u hub.Update) *liveQuote {
	if u.Quote == nil {
		return nil
	}
	q := &liveQuote{Price: jsonx.F(u.Quote.Price), ChangePct: jsonx.F(u.Quote.ChangePct), PrevClose: jsonx.F(u.Quote.PrevClose)}
	if u.Quote.ExtPrice > 0 {
		q.ExtPrice, q.ExtChangePct, q.Session = jsonx.F(u.Quote.ExtPrice), jsonx.F(u.Quote.ExtChangePct), u.Quote.Session
	}
	return q
}
