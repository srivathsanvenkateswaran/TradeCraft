package shell

import (
	"context"
	"errors"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// Origin is the origin of the shell's own State.Update calls, the value state.Change.Origin documents. The
// web version passes the same word: its store adds what tells two pages apart.
const Origin = "desktop"

// Data is where the shell gets what it shows. The desktop app fills it with direct calls into
// internal/providers, the web version with the server's HTTP API (stage 1c), tests with a fake. Every
// method may block and is called on a goroutine, never in a frame. The shell copies what it is given
// before it changes it, so an implementation may hand out what its cache holds. Live is the exception: it
// returns at once and is called in a frame.
type Data interface {
	// Candles is up to limit bars of symbol on tf, the latest last. The chart's Symbol is the id the
	// symbol resolved to.
	Candles(ctx context.Context, symbol, tf string, limit int) (series.Chart, error)
	// CandlesBefore is up to limit bars of symbol on tf that opened before end (UTC seconds), the latest
	// last, for replay and compare. The chart's Reached is true when its source ran out before limit: no bars
	// and Reached is an end before the symbol's first bar. ErrNoHistory when its sources can't give older
	// bars (Kraken, BloFin, Nasdaq, Deriv): then there is only what a load brings. A bar that opened before
	// end comes whole, with the high, low and close it had after end too, so end is the open time of the
	// first bar the caller holds, never a time inside a bar.
	CandlesBefore(ctx context.Context, symbol, tf string, end int64, limit int) (series.Chart, error)
	// Search is the symbols that match q, best first.
	Search(ctx context.Context, q string) ([]Symbol, error)
	// Resolve is the id of what the user typed, such as BINANCE:BTCUSDT for btcusdt.
	Resolve(ctx context.Context, raw string) (id string, err error)
	// Quotes is the last price and the day's change of each symbol that resolves, by its id.
	Quotes(ctx context.Context, symbols []string) (map[string]Quote, error)
	// Sources is the data sources by name and whether their last request worked: providers.Health.
	Sources(ctx context.Context) (map[string]Source, error)
	// Indicators is every indicator that can be added, the built-in ones first. The picker lists them and
	// the engine looks them up. It is asked for again when the shell is told that they changed
	// (Shell.IndicatorsChanged). With an error the list may be a part, such as the built-in ones when a
	// server couldn't say which custom ones there are: a shell without a list uses the part, and asks again
	// until the whole list comes.
	Indicators(ctx context.Context) ([]ta.Def, error)
	// Compute runs one indicator on bars of the symbol and the interval on says, with params over its defaults. It may block: the web version
	// asks the server for a custom one. It must not change bars or params. The shell calls it once for
	// each indicator of a run, with the bars that indicator is computed on; stage 1c may send a server
	// only what changed since the last call, as the arguments say all there is to know.
	Compute(ctx context.Context, id string, bars []series.Candle, params map[string]any, on ta.On) (*ta.Result, error)
	// Live keeps a chart up to date: out gets new bars on the feed's goroutine until the feed is stopped.
	// provider is the data source that served the chart's load. A Data without live updates returns nil
	// (the measured shell of Task 51, the web stub).
	Live(symbol, provider, tf string, out func(live.Update)) Feed
}

// ErrNoHistory is what Data.CandlesBefore returns, on the desktop and in the page, for a symbol whose
// sources can't give bars before a time.
var ErrNoHistory = errors.New("this data source can't give older bars")

// Feed is what Live returns: *live.Feed is one.
type Feed interface {
	Stop()                 // returns at once
	Done() <-chan struct{} // closed when its goroutine has ended
}

// Symbol is a search result. Its JSON is /api/search's.
type Symbol struct {
	ID       string `json:"symbol"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Exchange string `json:"exchange"`
}

// Quote is /api/quotes' value for one symbol: a price and its change, or an error. Fresh is how current the
// price is, as its source declares it; zero when nothing said so.
type Quote struct {
	Price     float64 `json:"price"`
	ChangePct float64 `json:"changePct"`
	// PrevClose is the close the change is from when the source says it, 0 when it doesn't: the row then
	// works it back from the percent (newWlQuote).
	PrevClose float64          `json:"prevClose,omitzero"`
	Err       string           `json:"error"`
	Fresh     series.Freshness `json:"fresh,omitzero"`
	// ExtPrice is the last trade outside the regular session, 0 for none: Price and ChangePct are then the
	// regular session's close and change, as tradingview.com's row shows them, and ExtChangePct the trade's
	// change from that close. Session is "pre" or "post", which hours it is of.
	ExtPrice     float64 `json:"extPrice,omitzero"`
	ExtChangePct float64 `json:"extChangePct,omitzero"`
	Session      string  `json:"session,omitempty"`
}

// Last is the price of the last trade in any session: the extended-hours one when there is one. Paper trading
// values a position at it; what an order fills at is the engine's (tradingPrice).
func (q Quote) Last() float64 {
	if q.ExtPrice > 0 {
		return q.ExtPrice
	}
	return q.Price
}

// Source is one data source's health, as /api/health's "providers" has it.
type Source struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// State is the saved state: what state.Store has. *state.Store is one; the web version's is
// internal/state/remote's (stage 1c). Its methods may be called from any goroutine, but not from inside
// a function given to View or Update.
type State interface {
	// View calls fn with the state, which fn must not change or keep.
	View(fn func(*state.State))
	// Update calls fn to change the state; who saves it, and when, is the implementation's business.
	Update(origin string, fn func(*state.State))
	// Subscribe has fn called after every change, on any goroutine.
	Subscribe(fn func(state.Change)) (cancel func())
}

// PrefsStore keeps what one surface remembers for itself: data/desktop.json, or the browser's localStorage.
// Save is called on a goroutine of its own or by Shell.Close, never in a frame, and never twice at once.
type PrefsStore interface {
	Load() ([]byte, error) // nil and no error when there is nothing yet
	Save(b []byte) error
}

// badPrefsKeeper is a PrefsStore that can keep b, preferences that can't be read, as a copy beside its own. It is
// called before the first Save over them; one that fails keeps that Save from happening. A store without it, as the
// page's, has them written over.
type badPrefsKeeper interface {
	KeepBad(b []byte) error
}
