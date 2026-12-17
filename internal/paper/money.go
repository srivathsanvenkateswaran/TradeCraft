package paper

import (
	"math"
	"slices"
	"strings"

	"tradecraft/internal/series"
)

// The account's money, as TradingView's paper account counts it (measurements 50.1): the account is in US
// dollars; a symbol priced in another currency (USDT, EUR, INR) has its P&L, trade value and margin turned
// into dollars at that currency's rate, and the rate is written into the history entry of each fill. Opening
// a position moves no money: the balance changes by what is realized, fees taken off, and the equity adds
// what the open positions gain or lose. Each market trades on margin: crypto at 2x, as measured.

// AccountCurrency is the currency of the paper account, TradingView's.
const AccountCurrency = "USD"

// Unknown is the Currency of a symbol whose prices' currency TradeCraft can't tell from its id.
const Unknown = "?"

// Terms is how a symbol trades on the account: the currency its prices are in ("" is the account's) and the
// leverage its market is given (the margin is the value over it; 0 is 1).
type Terms struct {
	Currency string
	Leverage float64
}

// Rate is what one of a currency is worth in the account's currency, read at Time (Unix ms) from Source.
type Rate struct {
	Rate   float64 `json:"rate"`
	Time   int64   `json:"time,omitempty"`
	Source string  `json:"source,omitempty"`
}

// Price is what the market offers for a symbol: its last trade, and its bid and ask when a source gives a
// quote (0 when none does).
type Price struct{ Last, Bid, Ask float64 }

// Quoted is whether p has a usable bid and ask.
func (p Price) Quoted() bool { return p.Bid > 0 && p.Ask >= p.Bid }

// For is the price an order on side fills at, and which price it is: the ask for a buy and the bid for a sell
// when there is a quote, else the last price ("last").
func (p Price) For(side Side) (float64, string) {
	switch {
	case p.Quoted() && side == Buy:
		return p.Ask, "ask"
	case p.Quoted():
		return p.Bid, "bid"
	}
	return p.Last, "last"
}

// Mark is what a position of qty is valued at: a long at the bid and a short at the ask when there is a
// quote, else the last price; as TradingView values them.
func (p Price) Mark(qty float64) (float64, string) {
	if qty > 0 {
		return p.For(Sell)
	}
	return p.For(Buy)
}

// The leverage of each market on TradingView's paper account, as its order ticket says it ("Trade value
// (2x)") and its Orders tab's Leverage column (measurements 50.1 and 50.5): crypto 2x (BINANCE:BTCUSDT,
// BINANCE:ETHBTC), stocks 1x (NASDAQ:AAPL, NYSE:BRK.B), forex 20x (FX:EURUSD, FX:USDJPY), futures 10x
// (CME_MINI:ES1!).
const (
	CryptoLeverage  = 2
	StockLeverage   = 1
	ForexLeverage   = 20
	FuturesLeverage = 10
)

// stableQuotes are the quote currencies a crypto pair's ticker can end with, the longer first.
var cryptoQuotes = []string{"FDUSD", "USDT", "USDC", "BUSD", "TUSD", "USDE", "DAI", "USD", "EUR", "GBP", "TRY", "BRL", "JPY", "AUD", "BTC", "ETH", "BNB"}

// yahooSuffixes are the currencies of Yahoo's listings by their ticker's suffix.
var yahooSuffixes = map[string]string{
	".L": "GBX", ".DE": "EUR", ".F": "EUR", ".PA": "EUR", ".AS": "EUR", ".MI": "EUR", ".MC": "EUR", ".BR": "EUR",
	".LS": "EUR", ".VI": "EUR", ".HE": "EUR", ".IR": "EUR", ".SW": "CHF", ".T": "JPY", ".HK": "HKD", ".TO": "CAD",
	".V": "CAD", ".AX": "AUD", ".NZ": "NZD", ".KS": "KRW", ".KQ": "KRW", ".SS": "CNY", ".SZ": "CNY", ".SI": "SGD",
	".NS": "INR", ".BO": "INR", ".ST": "SEK", ".OL": "NOK", ".CO": "DKK", ".SA": "BRL", ".MX": "MXN", ".JO": "ZAC",
	".TW": "TWD",
}

// TermsOf is symbol's terms on TradingView's paper account, from its id alone: the currency its prices are in
// (Unknown when the id doesn't say) and its market's leverage.
func TermsOf(symbol string) Terms {
	ex, ticker, ok := strings.Cut(symbol, ":")
	if !ok {
		return Terms{Currency: Unknown, Leverage: 1}
	}
	ticker = strings.ToUpper(ticker)
	usd := func(lev float64) Terms { return Terms{Currency: AccountCurrency, Leverage: lev} }
	switch {
	case slices.Contains(series.CryptoExchanges, ex):
		t := strings.NewReplacer("-", "", "/", "").Replace(strings.TrimSuffix(ticker, ".P"))
		if ex == "KRAKEN" {
			t = strings.Replace(t, "XBT", "BTC", 1)
		}
		for _, q := range cryptoQuotes {
			if len(t) > len(q) && strings.HasSuffix(t, q) {
				return Terms{Currency: q, Leverage: CryptoLeverage}
			}
		}
		return Terms{Currency: Unknown, Leverage: CryptoLeverage}
	case ex == "FX" || ex == "OANDA" || ex == "FX_IDC":
		if len(ticker) == 6 {
			return Terms{Currency: ticker[3:], Leverage: ForexLeverage}
		}
		return Terms{Currency: Unknown, Leverage: ForexLeverage}
	case ex == "US" || ex == "NASDAQ" || ex == "NYSE" || ex == "AMEX" || ex == "ARCA" || ex == "BATS" || ex == "OTC":
		return usd(StockLeverage)
	case ex == "CME" || ex == "CME_MINI" || ex == "CBOT" || ex == "NYMEX" || ex == "COMEX":
		return usd(FuturesLeverage)
	case ex == "NSE" || ex == "BSE":
		return Terms{Currency: "INR", Leverage: StockLeverage}
	case ex == "DERIV":
		return usd(1) // Deriv prices its synthetic markets in dollars
	case ex == "YAHOO" && !strings.HasPrefix(ticker, "^"):
		if i := strings.LastIndex(ticker, "."); i > 0 {
			if c, ok := yahooSuffixes[ticker[i:]]; ok {
				return Terms{Currency: c, Leverage: StockLeverage}
			}
			return Terms{Currency: Unknown, Leverage: StockLeverage}
		}
		if strings.HasSuffix(ticker, "=F") {
			return usd(FuturesLeverage)
		}
		return usd(StockLeverage) // a US listing
	}
	return Terms{Currency: Unknown, Leverage: 1}
}

// currency is the account's currency: an account from before currencies is in dollars.
func (a *Account) currency() string {
	if a.Currency == "" {
		return AccountCurrency
	}
	return a.Currency
}

// TermsFor is how symbol trades on a: by its Market when it has one, else by the terms its position was
// opened with, else in the account's currency at 1x (an account without markets: the replay account, a test's).
func (a *Account) TermsFor(symbol string) Terms {
	var t Terms
	switch p, ok := a.Positions[symbol]; {
	case a.Market != nil:
		t = a.Market(symbol)
	case ok && p.Currency != "":
		t = Terms{Currency: p.Currency, Leverage: p.Leverage}
	}
	if t.Currency == a.currency() {
		t.Currency = ""
	}
	if !(t.Leverage > 0) {
		t.Leverage = 1
	}
	return t
}

// RateOf is what one of currency is worth in the account's currency: 1 for the account's own ("" too), the
// account's last rate for another, and false when it has none.
func (a *Account) RateOf(currency string) (float64, bool) {
	if currency == "" || currency == a.currency() {
		return 1, true
	}
	if r, ok := a.Rates[currency]; ok && r.Rate > 0 && !math.IsInf(r.Rate, 0) {
		return r.Rate, true
	}
	return 0, false
}

// SetRate keeps r as currency's rate.
func (a *Account) SetRate(currency string, r Rate) {
	if currency == "" || currency == a.currency() || !(r.Rate > 0) {
		return
	}
	if a.Rates == nil {
		a.Rates = map[string]Rate{}
	}
	a.Rates[currency] = r
}

// Currencies is the currencies other than the account's that the positions and working orders are priced in.
func (a *Account) Currencies() []string {
	var out []string
	add := func(sym string) {
		if c := a.TermsFor(sym).Currency; c != "" && c != Unknown {
			out = append(out, c)
		}
	}
	for s, p := range a.Positions {
		if p.Qty != 0 {
			add(s)
		}
	}
	for i := range a.Orders {
		if o := &a.Orders[i]; known(o) {
			add(o.Symbol)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Summary is the account's head, as TradingView's account panel has it, in the account's currency.
type Summary struct {
	Currency string
	// Balance is the starting balance and everything realized, fees taken off; Realized that less the start.
	Balance, Realized float64
	// Unrealized is what the open positions gain or lose at their marks; Equity the balance and that.
	Unrealized, Equity float64
	// Margin is what the open positions hold (their value over their market's leverage), Available the
	// equity less it: what new positions can take.
	Margin, Available float64
	// Other is, by currency, what can't be counted in the account's for want of a rate: the realized
	// amounts kept in it and the open positions' P&L.
	Other map[string]float64
}

// PositionValue is a position's figures at mark: its P&L and the margin it holds in the account's currency
// (OK), or, without a rate, its P&L in its own currency (OK false).
type PositionValue struct {
	Currency      string  // the symbol's currency, "" for the account's
	Rate          float64 // to the account's, 0 when there is none
	PnL, PnLQuote float64 // in the account's currency (0 without a rate) and in the symbol's
	Value, Margin float64 // its market value and margin in the account's currency (0 without a rate)
	Leverage      float64
	OK            bool
}

// ValueOf is symbol's position valued at mark.
func (a *Account) ValueOf(symbol string, mark float64) PositionValue {
	p := a.Positions[symbol]
	t := a.TermsFor(symbol)
	v := PositionValue{Currency: t.Currency, Leverage: t.Leverage, PnLQuote: p.Qty * (mark - p.Avg)}
	if r, ok := a.RateOf(t.Currency); ok && t.Currency != Unknown {
		v.Rate, v.OK = r, true
		v.PnL = v.PnLQuote * r
		// TradingView's Market value: the trade value (what it cost) and its P&L, which for a long is its
		// size at the mark and for a short as much more as it gained (measurements 50.5).
		v.Value = math.Abs(p.Qty)*p.Avg*r + v.PnL
		v.Margin = v.Value / t.Leverage
	}
	return v
}

// Summary is a's head with each position marked by mark (its average price where mark has none).
func (a *Account) Summary(mark func(symbol string, qty float64) (float64, bool)) Summary {
	s := Summary{Currency: a.currency(), Balance: a.Balance, Realized: a.Balance - a.Initial}
	for c, v := range a.Unconverted {
		if v != 0 {
			if s.Other == nil {
				s.Other = map[string]float64{}
			}
			s.Other[c] += v
		}
	}
	for sym, p := range a.Positions {
		if p.Qty == 0 {
			continue
		}
		px, ok := mark(sym, p.Qty)
		if !ok || !(px > 0) {
			px = p.Avg
		}
		v := a.ValueOf(sym, px)
		if !v.OK {
			if s.Other == nil {
				s.Other = map[string]float64{}
			}
			s.Other[v.Currency] += v.PnLQuote
			continue
		}
		s.Unrealized += v.PnL
		s.Margin += v.Margin
	}
	s.Equity = s.Balance + s.Unrealized
	s.Available = s.Equity - s.Margin
	return s
}

// buyingPower is what new positions can take, at the positions' average prices: the balance less the margin
// they hold. A position without a rate holds what can't be counted, and is left out.
func (a *Account) buyingPower() float64 {
	return a.Summary(func(string, float64) (float64, bool) { return 0, false }).Available
}

// marginOf is the margin that q of symbol at px takes, and the fee of its fill, in the account's currency;
// false when the symbol's currency has no rate.
func (a *Account) marginOf(symbol string, q, px float64) (margin, fee float64, ok bool) {
	t := a.TermsFor(symbol)
	r, ok := a.RateOf(t.Currency)
	if !ok || t.Currency == Unknown {
		return 0, 0, false
	}
	feeQ, feeA := a.feeParts(q, px)
	return q * px * r / t.Leverage, feeQ*r + feeA, true
}

// feeParts is the commission of a fill: the part in the symbol's currency (a percent of its value) and the
// part in the account's (a fixed amount an order, or an amount a unit).
func (a *Account) feeParts(qty, px float64) (quote, account float64) {
	if c := a.Commission; c != nil {
		switch c.Kind {
		case "percent":
			return math.Abs(qty*px) * c.Value / 100, 0
		case "fixed":
			return 0, c.Value
		case "perContract":
			return 0, math.Abs(qty) * c.Value
		}
		return 0, 0
	}
	return math.Abs(qty*px) * (a.FeePct / 100), 0
}

// InAccount is amount, in symbol's currency, in the account's at the rate it has; amount as it is and false
// when there is none.
func (a *Account) InAccount(symbol string, amount float64) (float64, bool) {
	t := a.TermsFor(symbol)
	if r, ok := a.RateOf(t.Currency); ok && t.Currency != Unknown {
		return amount * r, true
	}
	return amount, false
}

// InAccountOr is InAccount's amount, whether or not there was a rate.
func (a *Account) InAccountOr(symbol string, amount float64) float64 {
	v, _ := a.InAccount(symbol, amount)
	return v
}
