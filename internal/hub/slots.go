package hub

import (
	"slices"
	"sync"
)

// Want is why a symbol wants one of a provider's scarce sockets.
type Want uint8

const (
	WantAlert Want = iota // an alert, which runs unattended
	WantChart             // a chart on screen
	WantRow               // a watchlist row on screen
)

// Slots hands out the symbols a provider streams at once when it streams only so many (Alpaca 30, Finnhub
// 50; providers.Declaration.Sockets): alerts first, up to half of them, then charts on screen, then
// watchlist rows on screen, then the alerts that are left. What gets no slot is polled, and its freshness
// says so. Within each kind the symbol that asked first comes first.
//
// A slot can move: a chart opened while every slot is taken gets that of the last row or the last alert past
// the half. Has says who holds one now, and OnChange is told when that changed.
type Slots struct {
	mu     sync.Mutex
	limit  map[string]int
	asks   map[string][]*slotAsk // by provider, in the order they asked
	change func(provider string)
}

type slotAsk struct {
	symbol string
	want   Want
}

// NewSlots makes the slots. change, when not nil, is called without the lock after a provider's holders
// may have changed.
func NewSlots(change func(provider string)) *Slots {
	return &Slots{limit: map[string]int{}, asks: map[string][]*slotAsk{}, change: change}
}

// Set gives provider n slots; 0 or less means it has no such limit, and every symbol holds one.
func (s *Slots) Set(provider string, n int) {
	s.mu.Lock()
	changed := s.limit[provider] != n
	s.limit[provider] = n
	s.mu.Unlock()
	if changed && s.change != nil {
		s.change(provider)
	}
}

// Ask has symbol want one of provider's slots until release. A symbol may be asked for several times: by an
// alert and a chart, or by two charts.
func (s *Slots) Ask(provider, symbol string, w Want) (release func()) {
	a := &slotAsk{symbol, w}
	s.mu.Lock()
	s.asks[provider] = append(s.asks[provider], a)
	s.mu.Unlock()
	if s.change != nil {
		s.change(provider)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.asks[provider] = slices.DeleteFunc(s.asks[provider], func(x *slotAsk) bool { return x == a })
			if len(s.asks[provider]) == 0 {
				delete(s.asks, provider)
			}
			s.mu.Unlock()
			if s.change != nil {
				s.change(provider)
			}
		})
	}
}

// Granted is the symbols that hold one of provider's slots, in the order they were handed out.
func (s *Slots) Granted(provider string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.grantedLocked(provider)
}

// Has is whether symbol holds one of provider's slots.
func (s *Slots) Has(provider, symbol string) bool {
	return slices.Contains(s.Granted(provider), symbol)
}

func (s *Slots) grantedLocked(provider string) []string {
	asks, n := s.asks[provider], s.limit[provider]
	var out []string
	take := func(w Want, most int) {
		for _, a := range asks {
			if len(out) >= most {
				return
			}
			if a.want == w && !slices.Contains(out, a.symbol) {
				out = append(out, a.symbol)
			}
		}
	}
	if n <= 0 {
		n = len(asks)
		take(WantAlert, n)
	} else {
		take(WantAlert, n/2)
	}
	take(WantChart, n)
	take(WantRow, n)
	take(WantAlert, n)
	return out
}
