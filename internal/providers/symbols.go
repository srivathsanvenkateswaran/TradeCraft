package providers

import (
	"context"
	"regexp"
	"strings"
	"sync"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Symbol is a resolved symbol (GET /api/resolve).
type Symbol struct {
	ID       string `json:"id"`
	Exchange string `json:"exchange"`
	Ticker   string `json:"ticker"`
}

// CryptoExchanges are the exchanges whose symbols are crypto.
var CryptoExchanges = series.CryptoExchanges

// KindOf sorts a symbol id into crypto, fx, stock or global.
func KindOf(id string) string {
	ex, _, _ := strings.Cut(id, ":")
	for _, c := range CryptoExchanges {
		if c == ex {
			return "crypto"
		}
	}
	switch ex {
	case "FX":
		return "fx"
	case "US":
		return "stock"
	}
	return "global"
}

// ---------- spreads ----------

// spread is "A op B" (TradingView's BTCUSDT/ETHUSDT or AAPL - MSFT): one operator between two
// symbols, or a symbol and a number. Canonical id: "SPREAD:<id> <op> <id>".
type spread struct{ a, op, b string }

var (
	spreadIDRe = regexp.MustCompile(`^SPREAD:(.+?) ([/*+-]) (.+)$`)
	fxSlashRe  = regexp.MustCompile(`^([A-Z]{3})/([A-Z]{3})$`)
	pairSlash  = regexp.MustCompile(`^[A-Z0-9]{2,12}/(USDT|USDC|FDUSD|BUSD|USD)$`)
	opSplit    = []*regexp.Regexp{
		regexp.MustCompile(`^(.+?)\s*([/*])\s*(.+)$`),
		regexp.MustCompile(`^(.+?)\s+([+-])\s+(.+)$`),
	}
	numStrRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
)

func isNumStr(x string) bool { return numStrRe.MatchString(strings.TrimSpace(x)) }

func parseSpread(raw string) *spread {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "SPREAD:") {
		m := spreadIDRe.FindStringSubmatch(s)
		if m == nil {
			return nil
		}
		return &spread{m[1], m[2], m[3]}
	}
	if fx := fxSlashRe.FindStringSubmatch(s); fx != nil && isFiat(fx[1]) && isFiat(fx[2]) {
		return nil // EUR/USD is a pair, not a ratio
	}
	// SOL/USDT, BTC/USD: a quote currency on the right means a trading pair, not a ratio.
	if pairSlash.MatchString(s) {
		return nil
	}
	for _, re := range opSplit {
		m := re.FindStringSubmatch(s)
		if m != nil && strings.TrimSpace(m[1]) != "" && strings.TrimSpace(m[3]) != "" {
			return &spread{strings.TrimSpace(m[1]), m[2], strings.TrimSpace(m[3])}
		}
	}
	return nil
}

// ---------- resolve ----------

var (
	tickerA       = regexp.MustCompile(`^[A-Z0-9]{2,12}$`)
	tickerB       = regexp.MustCompile(`^[A-Z0-9]{2,6}$`)
	spaceRe       = regexp.MustCompile(`\s+`)
	futRe         = regexp.MustCompile(`^(CME(?:_MINI)?:)?([A-Z]{2,3})(1!)?$`)
	perpRe        = regexp.MustCompile(`^(?:(BINANCE|BYBIT|BLOFIN):)?([A-Z0-9]{2,15}?)(USDT|USDC)?[-/]?(?:\.P|PERP)$`)
	indianRe      = regexp.MustCompile(`\.(NS|BO)$`)
	validRe       = regexp.MustCompile(`^([A-Z0-9_]{1,20}:)?[A-Z0-9][A-Z0-9.\-_^=/]{0,29}$`)
	sixLetters    = regexp.MustCompile(`^[A-Z]{6}$`)
	yahooCharsRe  = regexp.MustCompile(`[=^.]`)
	stablePairRe  = regexp.MustCompile(`^([A-Z0-9]{2,12})[-/]?(USDT|USDC|FDUSD)$`)
	usdSuffixRe   = regexp.MustCompile(`[-/]?USD$`)
	slashPairRe   = regexp.MustCompile(`^([A-Z0-9]{2,12})/([A-Z0-9]{2,6})$`)
	coinbaseIDRe  = regexp.MustCompile(`^[A-Z]{2,10}-USD$`)
	dashSlashRe   = regexp.MustCompile(`[-/]`)
	derivBareRe   = regexp.MustCompile(`^(R_\d+|1HZ\d+V|BOOM\d+N?|CRASH\d+N?|JD\d+|STPRNG\d?|RDBEAR|RDBULL|RB\d+|WLD[A-Z]{3})$`)
	derivSearchRe = regexp.MustCompile(`^(VOL|BOOM|CRASH|JUMP|STEP|RANGE|R_|1HZ)`)
)

func sym(exchange, ticker string) Symbol {
	return Symbol{ID: exchange + ":" + ticker, Exchange: exchange, Ticker: ticker}
}

// Resolve turns what a person types into a symbol: "btc" -> BINANCE:BTCUSDT, "aapl" -> US:AAPL,
// "eurusd" -> FX:EURUSD, "VOD.L" -> YAHOO:VOD.L, "BTCUSDT/ETHUSDT" -> a spread.
func Resolve(ctx context.Context, raw string) (Symbol, error) {
	ctx = detach(ctx)
	sp := parseSpread(raw)
	// ETH/BTC is Binance's ETHBTC pair when Binance lists it; otherwise it's a ratio.
	if sp != nil && sp.op == "/" && tickerA.MatchString(sp.a) && tickerB.MatchString(sp.b) &&
		binanceSymbolMap(ctx).has(sp.a+sp.b) {
		sp = nil
	}
	if sp != nil {
		if parseSpread(sp.a) != nil || parseSpread(sp.b) != nil {
			return Symbol{}, badInput("Use one operator per spread, like BTCUSDT/ETHUSDT")
		}
		if isNumStr(sp.a) && isNumStr(sp.b) {
			return Symbol{}, badInput("A spread needs at least one symbol")
		}
		var sides [2]string
		var errs [2]error
		var wg sync.WaitGroup
		for i, x := range []string{sp.a, sp.b} {
			wg.Go(func() {
				if isNumStr(x) {
					sides[i] = jsNumString(jsNumber(x))
					return
				}
				r, err := Resolve(ctx, x)
				sides[i], errs[i] = r.ID, err
			})
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				return Symbol{}, err
			}
		}
		t := sides[0] + " " + sp.op + " " + sides[1]
		return Symbol{ID: "SPREAD:" + t, Exchange: "SPREAD", Ticker: t}, nil
	}
	input := spaceRe.ReplaceAllString(strings.ToUpper(strings.TrimSpace(raw)), "")
	if input == "" {
		return Symbol{}, badInput("Empty symbol")
	}
	// NQ1!, CME_MINI:NQ1!, MNQ: futures. A bare root that is also a US stock ticker (ES) stays the stock.
	if fut := futRe.FindStringSubmatch(input); fut != nil {
		if _, ok := Futures[fut[2]]; ok && (fut[1] != "" || fut[3] != "" || !usTickerSet(ctx)[fut[2]]) {
			return sym("CME", fut[2]+"1!"), nil
		}
	}
	// BTCUSDT.P, BTC.P, BTCPERP, BINANCE:ETHUSDT.P: crypto perpetual futures, TradingView's ".P".
	// BYBIT: and BLOFIN: pick that exchange's own perpetual.
	if perp := perpRe.FindStringSubmatch(input); perp != nil {
		exchange := perp[1]
		if exchange == "" {
			exchange = "BINANCE"
		}
		quote := perp[3]
		if quote == "" {
			quote = "USDT"
		}
		return sym(exchange, perp[2]+quote+".P"), nil
	}
	// Tickers go into upstream URLs, so only the characters real tickers use are allowed. "&" is
	// allowed only on Indian listings (M&M.NS), which go to Yahoo, and Yahoo URL-encodes the ticker.
	check := input
	if strings.HasPrefix(check, "^") {
		check = "A" + check[1:]
	} else if i := strings.Index(check, ":^"); i >= 0 {
		check = check[:i+1] + "A" + check[i+2:]
	}
	if indianRe.MatchString(input) || strings.HasPrefix(input, "NSE:") || strings.HasPrefix(input, "BSE:") {
		check = strings.ReplaceAll(check, "&", "A")
	}
	if !validRe.MatchString(check) {
		return Symbol{}, badInput(`"%s" isn't a symbol`, jsSlice(raw, 40))
	}
	if derivBareRe.MatchString(input) {
		return sym("DERIV", input), nil
	}
	// SPX, TVC:DJI, YAHOO:^GSPC: the index under TradingView's symbol (indices.go).
	if x, ok := resolveIndex(input); ok {
		return x, nil
	}
	if strings.Contains(input, ":") {
		parts := strings.Split(input, ":")
		return sym(parts[0], parts[1]), nil
	}
	fx := strings.Replace(input, "/", "", 1)
	if sixLetters.MatchString(fx) && isFiat(fx[:3]) && isFiat(fx[3:]) {
		return sym("FX", fx), nil
	}
	if _, ok := metals[fx]; ok {
		return sym("FX", fx), nil
	}
	if yahooCharsRe.MatchString(input) {
		return sym("YAHOO", input), nil
	}
	bin := binanceSymbolMap(ctx)
	if bin.size() == 0 {
		// Binance unreachable (blocked country, firewall): recognise crypto without its symbol list,
		// so the Coinbase and Kraken fallbacks still get the request.
		if pair := stablePairRe.FindStringSubmatch(input); pair != nil {
			return sym("BINANCE", pair[1]+pair[2]), nil
		}
		base := usdSuffixRe.ReplaceAllString(input, "")
		if majorCrypto[base] {
			return sym("BINANCE", base+"USDT"), nil
		}
	}
	if sp := slashPairRe.FindStringSubmatch(input); sp != nil && bin.has(sp[1]+sp[2]) {
		return sym("BINANCE", sp[1]+sp[2]), nil
	}
	if bin.has(input) {
		return sym("BINANCE", input), nil
	}
	crypto := dashSlashRe.ReplaceAllString(input, "")
	if bin.has(crypto+"USDT") && !usTickerSet(ctx)[input] {
		return sym("BINANCE", crypto+"USDT"), nil
	}
	if coinbaseIDRe.MatchString(input) {
		return sym("COINBASE", input), nil
	}
	return sym("US", input), nil
}

// ---------- symbol lists ----------

type binSym struct{ base, quote string }

// binanceMap is Binance's trading pairs in its own order (search ranks ties by it).
type binanceMap struct {
	m     map[string]binSym
	order []string
}

func (b *binanceMap) has(t string) bool {
	if b == nil {
		return false
	}
	_, ok := b.m[t]
	return ok
}

func (b *binanceMap) size() int {
	if b == nil {
		return 0
	}
	return len(b.order)
}

var (
	binanceSymsMu   sync.Mutex
	binanceSymsLast *binanceMap
)

func binanceSymbolMap(ctx context.Context) *binanceMap {
	if httpx.Offline {
		return &binanceMap{
			m:     map[string]binSym{"BTCUSDT": {"BTC", "USDT"}, "ETHUSDT": {"ETH", "USDT"}},
			order: []string{"BTCUSDT", "ETHUSDT"},
		}
	}
	m, err := cached("binance:symbols", sixHours, func() (*binanceMap, error) {
		raw, err := binanceGet(ctx, "/api/v3/exchangeInfo")
		if err != nil {
			return nil, err
		}
		var info struct {
			Symbols []struct {
				Symbol     string `json:"symbol"`
				Status     string `json:"status"`
				BaseAsset  string `json:"baseAsset"`
				QuoteAsset string `json:"quoteAsset"`
			} `json:"symbols"`
		}
		if err := jsonUnmarshal(raw, &info); err != nil {
			return nil, err
		}
		out := &binanceMap{m: make(map[string]binSym, len(info.Symbols))}
		for _, s := range info.Symbols {
			if s.Status != "TRADING" {
				continue
			}
			if _, dup := out.m[s.Symbol]; !dup {
				out.order = append(out.order, s.Symbol)
			}
			out.m[s.Symbol] = binSym{s.BaseAsset, s.QuoteAsset}
		}
		binanceSymsMu.Lock()
		binanceSymsLast = out
		binanceSymsMu.Unlock()
		return out, nil
	})
	if err != nil {
		binanceSymsMu.Lock()
		defer binanceSymsMu.Unlock()
		if binanceSymsLast != nil {
			return binanceSymsLast
		}
		return &binanceMap{m: map[string]binSym{}}
	}
	return m
}

var (
	usTickersMu sync.Mutex
	usTickers   map[string]bool
)

// usTickerSet is every US stock ticker, loaded once. A failed load is remembered as an empty set,
// as in the Node app.
func usTickerSet(ctx context.Context) map[string]bool {
	usTickersMu.Lock()
	defer usTickersMu.Unlock()
	if usTickers != nil {
		return usTickers
	}
	rows, err := nasdaqScreener(ctx, "stocks")
	set := map[string]bool{}
	if err == nil {
		for _, r := range rows {
			set[r.Ticker] = true
		}
	}
	usTickers = set
	return usTickers
}
