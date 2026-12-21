package paper

import (
	"fmt"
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

// Terms is how a symbol trades on the account: the currency its prices are in ("" is the account's), the
// leverage its market is given (the margin is the value over it; 0 is 1), and its point value, what a move of
// 1 in its price is worth for one unit (a futures contract's multiplier: 50 for ES; 0 is 1, and
// UnknownPointValue a futures contract whose multiplier TradeCraft doesn't know, which isn't traded).
type Terms struct {
	Currency   string
	Leverage   float64
	PointValue float64
}

// UnknownPointValue is the PointValue of a futures symbol whose contract multiplier isn't known.
const UnknownPointValue = -1

// pointValues are the futures contracts' multipliers by root: what a move of 1 in the price is worth for one
// contract, in the contract's currency, as TradingView's paper ticket counts them (measurements 50.7).
var pointValues = map[string]float64{
	"ES": 50, "MES": 5, "NQ": 20, "MNQ": 2, "YM": 5, "MYM": 0.5, "RTY": 50, "M2K": 5,
	"CL": 1000, "MCL": 100, "QM": 500, "NG": 10000, "QG": 2500, "RB": 42000, "HO": 42000,
	"GC": 100, "MGC": 10, "SI": 5000, "SIL": 1000, "HG": 25000, "PL": 50, "PA": 100,
	"ZB": 1000, "ZN": 1000, "ZF": 1000, "ZT": 2000, "UB": 1000,
	"ZC": 50, "ZS": 50, "ZW": 50, "ZL": 600, "ZM": 100, "LE": 400, "HE": 400, "GF": 500,
	"6E": 125000, "6J": 12500000, "6B": 62500, "6A": 100000, "6C": 100000, "6S": 125000,
	"BTC": 5, "MBT": 0.1, "ETH": 50, "MET": 0.1,
}

// futuresRoot is a futures ticker's root: ES of ES1!, ES2! or Yahoo's ES=F.
func futuresRoot(ticker string) string {
	if r, ok := strings.CutSuffix(ticker, "=F"); ok {
		return r
	}
	return strings.TrimRight(strings.TrimSuffix(ticker, "!"), "0123456789")
}

// futures is the terms of a futures contract with this ticker, priced in dollars.
func futures(ticker string) Terms {
	pv, ok := pointValues[futuresRoot(ticker)]
	if !ok {
		pv = UnknownPointValue
	}
	return Terms{Currency: AccountCurrency, Leverage: FuturesLeverage, PointValue: pv}
}

// pointValue is t's point value: 1 where it has none. An unknown one is 1 too: no order opens a position in
// such a symbol (afford), so only a position saved before point values can hold one, and it goes on as it
// was counted.
func (t Terms) pointValue() float64 {
	if t.PointValue <= 0 {
		return 1
	}
	return t.PointValue
}

// Rate is what one of a currency is worth in the account's currency, read at Time (Unix ms) from Source.
type Rate struct {
	Rate   float64 `json:"rate"`
	Time   int64   `json:"time,omitempty"`
	Source string  `json:"source,omitempty"`
}

// Price is what the market offers for a symbol: its last trade, and its bid and ask when a source gives a
// quote (0 when none does). Waits is a market that is closed (overnight, a weekend, a holiday): a market order
// placed then waits, and fills at the first price of the next session (Account.OnOpen), as TradingView's paper
// account does with a US stock; Last is then only what the order is checked against for buying power.
type Price struct {
	Last, Bid, Ask float64
	Waits          bool
	// Why is what the market waits for, said in the Activity log of an order that waits ("the market is
	// closed", "Nasdaq has no pre-market trade of US:AAPL yet").
	Why string
}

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
// (2x)") and its Orders tab's Leverage column (measurements 50.1 and 50.6): crypto 2x (BINANCE:BTCUSDT,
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

// NonTradable is what TradingView's paper account says of a symbol it doesn't trade (NSE:RELIANCE: measurements
// 50.1).
const NonTradable = "Non-tradable symbol"

// Tradable is whether TradingView's paper account trades symbol: NSE's symbols it shows only with delayed data,
// and Yahoo's .NS tickers are the same shares.
func Tradable(symbol string) bool {
	ex, ticker, _ := strings.Cut(symbol, ":")
	return ex != "NSE" && !(strings.EqualFold(ex, "YAHOO") && strings.HasSuffix(strings.ToUpper(ticker), ".NS"))
}

// openTol is how much of an order past the position it closes is rounding, as a fraction of the position:
// 1.0000001 of 1 held closes it.
const openTol = 1e-9

// untradable is whether the account refuses to open symbol: it has a Tradable and symbol isn't.
func (a *Account) untradable(symbol string) bool { return a.Tradable != nil && !a.Tradable(symbol) }

// refuseOpening is the refusal of an order on side of qty that would open or add to a position in a symbol the
// account doesn't trade, or nil: an order that only closes what is held goes through, past it by no more than
// rounding.
func (a *Account) refuseOpening(symbol string, side Side, qty float64) error {
	if a.untradable(symbol) && a.opening(symbol, side, qty) > openTol*math.Abs(a.Positions[symbol].Qty) {
		return fmt.Errorf("%w: %s: %s", ErrRejected, NonTradable, symbol)
	}
	return nil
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
	if series.WorldIndices[symbol] { // NASDAQ:NDX is an index, as SP:SPX is, not a Nasdaq share
		return Terms{Currency: Unknown, Leverage: 1}
	}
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
	case ex == "FX" || ex == "OANDA" || ex == "FX_IDC" || ex == "FXCM":
		return forex(strings.ReplaceAll(ticker, "_", "")) // OANDA's EUR_USD is EURUSD
	case ex == "YAHOO" && strings.HasSuffix(ticker, "=X"):
		// Yahoo's pairs: EURJPY=X, USDJPY=X, and JPY=X for dollars in yen.
		t := strings.TrimSuffix(ticker, "=X")
		if len(t) == 3 {
			t = "USD" + t
		}
		return forex(t)
	case ex == "US" || ex == "NASDAQ" || ex == "NYSE" || ex == "AMEX" || ex == "ARCA" || ex == "BATS" || ex == "OTC":
		return usd(StockLeverage)
	case ex == "CME" || ex == "CME_MINI" || ex == "CBOT" || ex == "CBOT_MINI" || ex == "NYMEX" || ex == "COMEX":
		return futures(ticker)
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
			return futures(ticker)
		}
		return usd(StockLeverage) // a US listing
	}
	if strings.HasSuffix(ticker, "!") || strings.HasSuffix(ticker, "=F") {
		// A futures contract on an exchange the table doesn't cover (CBOE:VX1!, EUREX:FDAX1!): its multiplier and
		// currency are unknown, so it isn't traded and the tester says it counts 1 a point, rather than counting
		// it as a share in silence.
		return Terms{Currency: Unknown, Leverage: FuturesLeverage, PointValue: UnknownPointValue}
	}
	return Terms{Currency: Unknown, Leverage: 1}
}

// Stock is whether symbol is a share, by its id alone: a listing of a stock exchange that is no index (NASDAQ:NDX,
// BSE:SENSEX), or one of Yahoo's that is no pair, future, index or coin. TradingView's ticket counts those in
// "Shares" and the rest in "Units".
func Stock(symbol string) bool {
	ex, ticker, ok := strings.Cut(symbol, ":")
	if !ok || series.IsIndex(symbol) {
		return false
	}
	ticker = strings.ToUpper(ticker)
	switch ex {
	case "US", "NASDAQ", "NYSE", "AMEX", "ARCA", "BATS", "OTC", "NSE", "BSE":
		return true
	case "YAHOO":
		return !strings.HasPrefix(ticker, "^") && !strings.HasSuffix(ticker, "=X") && !strings.HasSuffix(ticker, "=F") && !strings.Contains(ticker, "-")
	}
	return false
}

// forex is the terms of a currency pair's ticker, EURUSD: priced in its second currency.
func forex(pair string) Terms {
	if len(pair) == 6 {
		return Terms{Currency: pair[3:], Leverage: ForexLeverage}
	}
	return Terms{Currency: Unknown, Leverage: ForexLeverage}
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
	if p, ok := a.Positions[symbol]; ok && p.Qty != 0 {
		// A position keeps the terms it was opened on until it is closed: one opened before currencies,
		// leverage and point values has its stored currency (or the account's), 1x and a point value of 1.
		return a.normal(Terms{Currency: p.Currency, Leverage: p.Leverage, PointValue: p.PointValue})
	}
	return a.MarketTerms(symbol)
}

// OldTerms is whether symbol's open position was opened on other terms than a new one has: before
// leverage or point values applied. Such a position can be closed or reversed, not added to.
func (a *Account) OldTerms(symbol string) bool {
	p, ok := a.Positions[symbol]
	if !ok || p.Qty == 0 {
		return false
	}
	held, now := a.TermsFor(symbol), a.MarketTerms(symbol)
	return held.Leverage != now.Leverage || held.pointValue() != now.pointValue()
}

// MarketTerms is how a new position in symbol trades: by the account's Market, or in its currency at 1x.
func (a *Account) MarketTerms(symbol string) Terms {
	var t Terms
	if a.Market != nil {
		t = a.Market(symbol)
	}
	return a.normal(t)
}

// normal is t with the account's currency as "" and a leverage of at least 1.
func (a *Account) normal(t Terms) Terms {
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
	// What was realized in this currency while it had no rate goes into the balance at the rate now had.
	// The history says so, at the rate's time, so that the Balance history accounts for every move of the
	// balance and the Trade history can count those trades in the account's currency.
	if v, ok := a.Unconverted[currency]; ok {
		delete(a.Unconverted, currency)
		if v != 0 {
			a.Balance += v * r.Rate
			after := a.Balance
			a.History = append([]Execution{{Time: r.Time, Currency: currency, Rate: r.Rate, Conversion: v, Realized: v * r.Rate, Balance: &after,
				Note: fmt.Sprintf("%s realized without a rate, counted at %.6f", currency, r.Rate)}}, a.History...)
			if len(a.History) > maxHistory {
				a.History = a.History[:maxHistory]
			}
		}
	}
}

// MaxRateAge is how old a currency's rate may be for an order that opens a position in it: older, and the
// order is refused until the rate is renewed.
const MaxRateAge = 30 * 60 * 1000 // Unix ms

// Age is a duration in Unix ms as a reader says it: "45 s", "12 min", "3 h".
func Age(ms int64) string {
	switch {
	case ms < 60_000:
		return fmt.Sprintf("%d s", max(ms, 0)/1000)
	case ms < 3_600_000:
		return fmt.Sprintf("%d min", ms/60_000)
	}
	return fmt.Sprintf("%d h", ms/3_600_000)
}

// RateAge is how old currency's rate is at time at (Unix ms): -1 for the account's own currency or a rate
// without a time.
func (a *Account) RateAge(currency string, at int64) int64 {
	r, ok := a.Rates[currency]
	if !ok || r.Time == 0 || currency == "" || currency == a.currency() {
		return -1
	}
	return at - r.Time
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
	// Buffer is TradingView's Margin buffer in percent: the part of the equity that no position holds, 100
	// with none open and 0 when the margin is all of it. An account without equity has none.
	Buffer float64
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
	Value, Margin float64 // its market value (trade value and P&L) and margin in the account's currency (0 without a rate)
	Trade         float64 // its trade value, what it cost at its average price, in the account's currency (0 without a rate)
	PnLPct        float64 // its P&L as a percent of its trade value
	Leverage      float64
	PointValue    float64 // what a move of 1 in the price is worth for one unit
	OK            bool
}

// ValueOf is symbol's position valued at mark.
func (a *Account) ValueOf(symbol string, mark float64) PositionValue {
	p := a.Positions[symbol]
	t := a.TermsFor(symbol)
	pv := t.pointValue()
	v := PositionValue{Currency: t.Currency, Leverage: t.Leverage, PointValue: pv, PnLQuote: p.Qty * (mark - p.Avg) * pv}
	if r, ok := a.RateOf(t.Currency); ok && t.Currency != Unknown {
		v.Rate, v.OK = r, true
		v.PnL = v.PnLQuote * r
		// TradingView's Market value: the trade value (what it cost) and its P&L, which for a long is its
		// size at the mark and for a short as much more as it gained (measurements 50.6).
		v.Trade = math.Abs(p.Qty) * p.Avg * pv * r
		v.Value = v.Trade + v.PnL
		v.Margin = v.Value / t.Leverage
	}
	if cost := math.Abs(p.Qty) * p.Avg * pv; cost > 0 {
		v.PnLPct = v.PnLQuote / cost * 100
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
	if s.Equity > 0 {
		s.Buffer = math.Max(0, s.Available/s.Equity*100)
	}
	return s
}

// buyingPower is what new positions can take, at the positions' average prices: the balance less the margin
// they hold. A position without a rate holds what can't be counted, and is left out.
func (a *Account) buyingPower() float64 {
	return a.Available()
}

// Available is the account's Available funds, what new positions can take: its equity less the margin
// its positions hold, each at its mark (Marks; its average price without one), as TradingView counts them.
// The panel shows the same figure.
func (a *Account) Available() float64 {
	mark := a.Marks
	if mark == nil {
		mark = func(string, float64) (float64, bool) { return 0, false }
	}
	return a.Summary(mark).Available
}

// marginOf is the margin that q of symbol at px takes, and the fee of its fill, in the account's currency;
// false when the symbol's currency has no rate.
func (a *Account) marginOf(symbol string, q, px float64) (margin, fee float64, ok bool) {
	t := a.MarketTerms(symbol) // what is opened is on today's terms
	r, ok := a.RateOf(t.Currency)
	if !ok || t.Currency == Unknown {
		return 0, 0, false
	}
	pv := t.pointValue()
	feeQ, feeA := a.feeParts(q, px*pv)
	return q * px * pv * r / t.Leverage, feeQ*r + feeA, true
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

// InAccount is points, a quantity times a price or a move of it, as money in the account's currency: times
// symbol's point value and the rate the account has for its currency. Without a rate it is that money in the
// symbol's currency, and false.
func (a *Account) InAccount(symbol string, points float64) (float64, bool) {
	t := a.TermsFor(symbol)
	amount := points * t.pointValue()
	if r, ok := a.RateOf(t.Currency); ok && t.Currency != Unknown {
		return amount * r, true
	}
	return amount, false
}

// MoneyPerPoint is what a move of 1 in symbol's price is worth for one unit of a new position, in the
// account's currency: the market's point value (50 for ES, 2 for MNQ, 1 for a symbol without one) at the
// rate of the symbol's currency, and whether there is one. It is the market's terms, not those of a
// position held from before point values: an order only adds to a position on today's terms (afford), so
// what an order's exit protects is counted on them. False while the currency has no rate, or isn't known.
func (a *Account) MoneyPerPoint(symbol string) (float64, bool) {
	t := a.MarketTerms(symbol)
	if t.Currency == Unknown {
		return 0, false
	}
	r, ok := a.RateOf(t.Currency)
	if !ok {
		return 0, false
	}
	return t.pointValue() * r, true
}

// InAccountOr is InAccount's amount, whether or not there was a rate.
func (a *Account) InAccountOr(symbol string, amount float64) float64 {
	v, _ := a.InAccount(symbol, amount)
	return v
}
