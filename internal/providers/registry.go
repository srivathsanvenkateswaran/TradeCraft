package providers

// The registry: every data source is a Provider that declares what it serves, how current its answers are,
// its limits and its terms (the data design's "How paid providers plug in"). The chains in candles.go,
// quotes.go, screener.go and search.go are built from these declarations (chain.go); each source's own
// requests stay in its file (crypto.go, yahoo.go, nasdaq.go, deriv.go, feeds.go). The declarations are in
// the declare_<source>.go files.

import (
	"context"
	"fmt"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// AssetClass is a kind of instrument a chain is built for.
type AssetClass string

const (
	Crypto     AssetClass = "crypto"      // spot pairs
	CryptoPerp AssetClass = "crypto-perp" // perpetual futures
	USStock    AssetClass = "us-stock"    // US stocks and ETFs
	USIndex    AssetClass = "us-index"    // the world's main indices under TradingView's symbols (indices.go): SP:SPX, XETR:DAX
	INStock    AssetClass = "in-stock"    // NSE and BSE listings
	Forex      AssetClass = "forex"       // currency pairs and spot metals
	CMEFutures AssetClass = "futures"     // CME futures (Futures is the roots TradeCraft charts)
	Economic   AssetClass = "economic"    // economic series and calendars
	CSV        AssetClass = "csv"         // the user's own files
	Synthetic  AssetClass = "synthetic"   // Deriv's synthetic indices and its own markets
	Global     AssetClass = "global"      // anything else Yahoo lists: world indices, non-US stocks
)

// Kind is a kind of data a provider serves.
type Kind string

const (
	Bars         Kind = "bars"
	Trades       Kind = "trades"
	Quotes       Kind = "quotes"
	Fundamentals Kind = "fundamentals"
	News         Kind = "news"
	Calendar     Kind = "calendar"
	Options      Kind = "options"
	Screener     Kind = "screener"
	Catalogue    Kind = "catalogue" // symbol search and lists
)

// Capability is one class and kind a provider serves, and how current its answers are.
type Capability struct {
	Class AssetClass
	Kind  Kind
	Fresh series.Freshness
	// Rank, when not zero, is the provider's place in this capability's chain instead of Declaration.Rank.
	Rank int
	// Tf narrows a bars capability to "intraday" or "daily" timeframes; "" serves both.
	Tf string
	// Exchanges narrows a capability to the symbols of these exchanges among the class's; nil serves them all.
	// A failed chart names a source without its key only where it would serve the symbol (triedOf).
	Exchanges []string
}

// Limit is one of a provider's limits, set below the published one.
type Limit struct {
	Per    time.Duration // second, minute, half hour, hour, day, month
	N      int
	PerKey bool // counted per key, not per IP
	Weight bool // Binance: counted in request weight
	Budget bool // kept across restarts in usage.json (a day's or a month's)
	// Symbols: N counts the distinct symbols asked for in the month (Tiingo's 500), as withSymbol names them.
	Symbols bool
	// Burst is the most requests at once, N when zero. A source that rejects whatever is over its published
	// number in any window has N and Burst add up to it: the bucket lets a burst through and N more after it.
	Burst int
	Bytes bool // N counts bytes received, not requests (Tiingo's 1 GB, FMP's 500 MB a month)
}

// Terms are what the provider's terms ask of the app.
type Terms struct {
	PersonalOnly, DeleteOnRemoval bool
	Attribution                   string
}

// KeyField is one thing a provider's settings row asks for.
type KeyField struct {
	Name, Label string
	Secret      bool
	// Options are a setting's values ("iex", "sip"), the first the one it has when it isn't set. A field with
	// options is no part of the key: it may be left out, and is shown as it is. Every other one is masked.
	Options []string
}

// Plan is the user's plan with a provider, as its key's settings say: "feed": "sip", "plan": "stocks-basic".
type Plan map[string]string

// Declaration is what a provider serves on a plan.
type Declaration struct {
	Name        string // shown in Settings and freshness: "Alpaca"
	Serves      []Capability
	Limits      []Limit
	Terms       Terms
	Interactive bool // false: fills the store in the background only
	Rank        int  // lower first: paid live, free live, delayed, end of day; official before unofficial
	Headers     httpx.Headers
	SignUp      string // the provider's sign-up page
	Adds        string // one line for Settings: what the key adds
	// Hosts are the provider's API hosts, so that a request made without the provider on its context (a
	// symbol list fetched while resolving, a panel's request) still waits on the provider's limiter.
	Hosts []string
	// Within names the provider whose link asks this one's hosts (Binance.US inside Binance's): it has its
	// own limits but no place of its own in a chain.
	Within string
	// RestByHost: a refusal (Retry-After, a 418) rests the host that answered, and the provider's other
	// hosts go on serving (Binance's main host and its market-data mirror). Otherwise the whole provider
	// rests, as for Yahoo, whose limit is the address's.
	RestByHost bool
	// Sockets is how many symbols the provider streams at once on the user's plan (Alpaca's free feed 30,
	// Finnhub 50), 0 for a provider without a stream or without such a limit. The hub hands them out
	// (hub.Slots).
	Sockets int
}

// Provider is one data source.
type Provider interface {
	ID() string
	Declare(Plan) Declaration
	Fields() []KeyField // nil for a keyless source
	Probe(ctx context.Context) error
}

// source is a Provider built from functions, which is what every declare_<source>.go registers.
type source struct {
	id      string
	declare func(Plan) Declaration
	fields  []KeyField
	probe   func(ctx context.Context) error
	// keySet reports whether the user's key is set; nil for a keyless source.
	keySet func() bool
	// plan is the user's plan with the provider, from its key's settings; nil for none.
	plan func() Plan
	// bars are the provider's links in a chart's chain for one request, none when it doesn't serve the
	// symbol (chain.go).
	bars func(a barsAsk) []link
	// login is the daily login a key needs besides its fields; nil for none.
	login *dailyLogin
}

// dailyLogin is a login that a provider asks for every day (logins.go).
type dailyLogin struct {
	DailyLogin
	expires func() time.Time // when the last one ends, zero when there was none
	ask     string           // what to do once it has
}

func (s *source) ID() string                 { return s.id }
func (s *source) Declare(p Plan) Declaration { return s.declare(p) }
func (s *source) Fields() []KeyField         { return s.fields }

func (s *source) Probe(ctx context.Context) error {
	if s.probe == nil {
		return nil
	}
	return s.probe(ctx)
}

var (
	registryMu sync.RWMutex
	registry   []Provider
	byID       = map[string]Provider{}
)

// Register adds p to the registry. A repeated id is a programming error.
func Register(p Provider) {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, ok := byID[p.ID()]; ok {
		panic(fmt.Sprintf("providers: %q registered twice", p.ID()))
	}
	registry = append(registry, p)
	byID[p.ID()] = p
	redactRe.Store(nil) // its key fields join the redacted names
	hostSources.Store(nil)
}

// unregister takes id out of the registry again (for tests that register a provider of their own).
func unregister(id string) {
	registryMu.Lock()
	defer registryMu.Unlock()
	delete(byID, id)
	redactRe.Store(nil)
	hostSources.Store(nil)
	for i, p := range registry {
		if p.ID() == id {
			registry = append(registry[:i:i], registry[i+1:]...)
			break
		}
	}
}

// All is every registered provider, in registration order.
func All() []Provider {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return append([]Provider(nil), registry...)
}

// lookup is the provider registered as id, or nil.
func lookup(id string) Provider {
	registryMu.RLock()
	defer registryMu.RUnlock()
	return byID[id]
}

// planOf is the user's plan with p, nil when p has none.
func planOf(p Provider) Plan {
	if s, ok := p.(*source); ok && s.plan != nil {
		return s.plan()
	}
	return nil
}

// keyed reports whether p can be asked: a keyless source always, a keyed one when its key is set.
func keyed(p Provider) bool {
	if s, ok := p.(*source); ok && s.keySet != nil {
		return s.keySet()
	}
	return len(p.Fields()) == 0
}

// declared is p's declaration on the user's plan.
func declared(p Provider) Declaration { return p.Declare(planOf(p)) }
