package marketinfo

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/providers"
)

// Stat is one key figure: "Market cap" -> "$41.38B".
type Stat struct {
	Label any `json:"label,omitempty"`
	Value any `json:"value"`
}

// Table is a financial statement: one column per period, one row per line item.
type Table struct {
	Periods []any      `json:"periods"`
	Rows    []TableRow `json:"rows"`
}

// TableRow is one line item and its value in each period.
type TableRow struct {
	Label  any   `json:"label,omitempty"`
	Values []any `json:"values"`
}

// Financials is GET /api/financials: a US company's statements and key stats from Nasdaq, or a
// coin's market stats from CoinGecko (Kind "crypto", no statements).
type Financials struct {
	Symbol       string `json:"symbol"`
	Frequency    string `json:"frequency"`
	Kind         string `json:"kind,omitempty"`
	Coin         string `json:"coin,omitempty"`
	Stats        []Stat `json:"stats"`
	NextEarnings string `json:"nextEarnings"`
	Income       *Table `json:"income"`
	Balance      *Table `json:"balance"`
	Cashflow     *Table `json:"cashflow"`
	Ratios       *Table `json:"ratios"`
	Note         string `json:"note"`
	Source       string `json:"source"`

	refused bool // Nasdaq's statements failed to come, where a fund's have none
}

func statusError(status int, msg string) error { return &httpx.Error{Msg: msg, Status: status} }

// table turns one of Nasdaq's statement tables into periods and rows; nil when it's missing.
func table(t any) (*Table, error) {
	headers, rows := opt(t, "headers"), opt(t, "rows")
	if !truthy(headers) || !truthy(rows) {
		return nil, nil
	}
	var ks []string
	for _, k := range keys(headers) {
		if k != "value1" {
			ks = append(ks, k)
		}
	}
	out := &Table{Periods: []any{}, Rows: []TableRow{}}
	for _, k := range ks {
		v, _ := prop(headers, k)
		out.Periods = append(out.Periods, v)
	}
	list, ok := rows.([]any)
	if !ok {
		return nil, errString("t.rows.map is not a function")
	}
	for _, r := range list {
		label, err := prop(r, "value1")
		if err != nil {
			return nil, err
		}
		row := TableRow{Label: label, Values: []any{}}
		for _, k := range ks {
			v, _ := prop(r, k)
			if v == nil || v == Null {
				v = ""
			}
			row.Values = append(row.Values, v)
		}
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

var coinQuoteRe = regexp.MustCompile(`^(.+?)(USDT|USDC|FDUSD|BUSD|TUSD|USD|EUR|GBP|BTC|ETH)$`)

// CoinOf is the coin behind a crypto pair: SOLUSDT, SOL-USD, SOLUSD, SOLUSDT.P -> SOL. It is
// "" when nothing is left (JavaScript's null).
func CoinOf(ticker string) string {
	s := strings.TrimSuffix(strings.ToUpper(ticker), ".P")
	s = strings.NewReplacer("-", "", "/", "").Replace(s)
	if m := coinQuoteRe.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	return s
}

// ---------- coin stats ----------

func bigUSD(v any) any {
	if v == nil || v == Null {
		return nil
	}
	x := toNumber(v)
	switch {
	case x >= 1e12:
		return "$" + toFixed(x/1e12, 2) + "T"
	case x >= 1e9:
		return "$" + toFixed(x/1e9, 2) + "B"
	case x >= 1e6:
		return "$" + toFixed(x/1e6, 2) + "M"
	}
	return "$" + locale(jsRound(x), 0)
}

func count(v any) any {
	if v == nil || v == Null {
		return nil
	}
	return locale(jsRound(toNumber(v)), 0)
}

func usd(v any) any {
	if v == nil || v == Null {
		return nil
	}
	switch x := v.(type) {
	case Num:
		return "$" + locale(float64(x), 6)
	case string:
		return "$" + x // String#toLocaleString ignores the options
	}
	return "$" + toString(v)
}

func pct(v any) (any, error) {
	if v == nil || v == Null {
		return nil, nil
	}
	x, ok := v.(Num)
	if !ok {
		return nil, errString("v.toFixed is not a function")
	}
	return toFixed(float64(x), 1) + "%", nil
}

func dayOf(d any) string {
	if !truthy(d) {
		return ""
	}
	return sliceUTF16(toString(d), 10)
}

// coinFinancials is a coin's market stats in place of company statements: market cap,
// supply, volume, all-time high. Cached per coin for 10 minutes (whatever the frequency).
func coinFinancials(ctx context.Context, sym providers.Symbol, frequency string) (*Financials, error) {
	coin := CoinOf(sym.Ticker)
	return cached("fin:coin:"+coin, 10*time.Minute, func() (*Financials, error) {
		var b json.RawMessage
		if err := providers.CoinGecko(ctx, CoinGeckoAPI+"/api/v3/coins/markets?vs_currency=usd&symbols="+encodeURIComponent(strings.ToLower(coin)), &b); err != nil {
			return nil, err
		}
		rows, err := parseJSON(b)
		if err != nil {
			return nil, err
		}
		list, _ := rows.([]any)
		list = append([]any{}, list...)
		if len(list) > 1 {
			caps := map[int]float64{}
			for i, x := range list {
				mc, err := prop(x, "market_cap")
				if err != nil {
					return nil, err
				}
				caps[i] = toNumber(or(mc, Num(0)))
			}
			idx := make([]int, len(list))
			for i := range idx {
				idx[i] = i
			}
			sort.SliceStable(idx, func(a, b int) bool { return caps[idx[b]]-caps[idx[a]] < 0 })
			sorted := make([]any, len(list))
			for i, j := range idx {
				sorted[i] = list[j]
			}
			list = sorted
		}
		if len(list) == 0 || !truthy(list[0]) {
			return nil, statusError(404, "CoinGecko has no stats for "+coin+".")
		}
		c := list[0]
		get := func(k string) any { v, _ := prop(c, k); return v }
		and := func(cond any, f func() any) any {
			if !truthy(cond) {
				return cond
			}
			return f()
		}
		change24h, err := pct(get("price_change_percentage_24h"))
		if err != nil {
			return nil, err
		}
		fromATH, err := pct(get("ath_change_percentage"))
		if err != nil {
			return nil, err
		}
		maxSupply := any("No cap")
		if truthy(get("max_supply")) {
			maxSupply = count(get("max_supply"))
		}
		pairs := []struct {
			label string
			value any
		}{
			{"Name", get("name")},
			{"Market cap rank", and(get("market_cap_rank"), func() any { return "#" + toString(get("market_cap_rank")) })},
			{"Market cap", bigUSD(get("market_cap"))},
			{"Fully diluted value", bigUSD(get("fully_diluted_valuation"))},
			{"24h volume", bigUSD(get("total_volume"))},
			{"Price", usd(get("current_price"))},
			{"24h change", change24h},
			{"Circulating supply", count(get("circulating_supply"))},
			{"Total supply", count(get("total_supply"))},
			{"Max supply", maxSupply},
			{"All-time high", and(get("ath"), func() any { return toString(usd(get("ath"))) + " (" + dayOf(get("ath_date")) + ")" })},
			{"From all-time high", fromATH},
			{"All-time low", and(get("atl"), func() any { return toString(usd(get("atl"))) + " (" + dayOf(get("atl_date")) + ")" })},
		}
		stats := []Stat{}
		for _, p := range pairs {
			if truthy(p.value) {
				stats = append(stats, Stat{Label: p.label, Value: p.value})
			}
		}
		return &Financials{
			Symbol:       sym.ID,
			Frequency:    frequency,
			Kind:         "crypto",
			Coin:         coin,
			Stats:        stats,
			NextEarnings: "",
			Note:         "Coins don't file income statements or balance sheets, so these are the coin's market stats in US dollars.",
			Source:       "CoinGecko",
		}, nil
	})
}

// ---------- company statements ----------

// GetFinancials is a US company's income statement, balance sheet, cash flow and ratios
// (frequency "quarterly", else annual) with its key stats and next earnings date, or a coin's
// market stats for a crypto pair. It is nil when offline. The Node app's frequency defaults
// to "annual" when the query leaves it out; the route does that.
func GetFinancials(ctx context.Context, symbol, frequency string) (*Financials, error) {
	if offline() {
		return nil, nil
	}
	ctx = context.WithoutCancel(ctx)
	sym, err := providers.Resolve(ctx, symbol)
	if err != nil {
		return nil, err
	}
	if providers.KindOf(sym.ID) == "crypto" && CoinOf(sym.Ticker) != "" {
		return coinFinancials(ctx, sym, frequency)
	}
	if sym.Exchange != "US" {
		return nil, statusError(422, "Financial statements are for US-listed stocks.")
	}
	f := 1
	if frequency == "quarterly" {
		f = 2
	}
	out, err := cached("fin:"+sym.Ticker+":"+strconv.Itoa(f), 6*time.Hour, func() (*Financials, error) {
		urls := []string{
			NasdaqAPI + "/api/company/" + sym.Ticker + "/financials?frequency=" + strconv.Itoa(f),
			NasdaqAPI + "/api/quote/" + sym.Ticker + "/summary?assetclass=stocks",
			NasdaqAPI + "/api/analyst/" + sym.Ticker + "/earnings-date",
		}
		got := make([]any, len(urls))
		refused := false // the statements' ask failed: not the same as a fund that has none
		var wg sync.WaitGroup
		for i, u := range urls {
			wg.Go(func() {
				v, err := getJSON(ctx, u, providers.NQ)
				if err != nil {
					v = Null
					// Nasdaq's 404 is a symbol it has nothing for; anything else (no answer, a 403, a 5xx) is a
					// refusal that the next ask may not get.
					var he *httpx.Error
					if i == 0 && !(errors.As(err, &he) && he.Status == 404) {
						refused = true
					}
				}
				got[i] = v
			})
		}
		wg.Wait()
		fin, sum, ed := got[0], got[1], got[2]

		d := or(opt(fin, "data"), newObject())
		stats := []Stat{}
		for _, x := range values(or(opt(sum, "data", "summaryData"), newObject())) {
			lv, err := fields(x, "label", "value")
			if err != nil {
				return nil, err
			}
			if truthy(lv[1]) && lv[1] != "N/A" {
				stats = append(stats, Stat{Label: lv[0], Value: lv[1]})
			}
		}
		reportText := or(opt(ed, "data", "reportText"), "")
		text, ok := reportText.(string)
		if !ok {
			return nil, errString(`(ed?.data?.reportText || "").replace is not a function`)
		}
		out := &Financials{
			Symbol:       sym.ID,
			Frequency:    frequency,
			Stats:        stats,
			NextEarnings: trim(collapseSpace(text)),
			Note:         "Statement figures are in thousands of US dollars, as Nasdaq reports them.",
			Source:       "Nasdaq",
		}
		for _, t := range []struct {
			key string
			dst **Table
		}{
			{"incomeStatementTable", &out.Income},
			{"balanceSheetTable", &out.Balance},
			{"cashFlowTable", &out.Cashflow},
			{"financialRatiosTable", &out.Ratios},
		} {
			v, _ := prop(d, t.key)
			tbl, err := table(v)
			if err != nil {
				return nil, err
			}
			*t.dst = tbl
		}
		if out.Income == nil && len(stats) == 0 && refused {
			return nil, finRefusedError(sym.Ticker)
		}
		if out.Income == nil && len(stats) == 0 {
			return nil, statusError(404, "Nasdaq has no financials for "+sym.Ticker+" (ETFs and funds don't file them).")
		}
		if refused {
			// Shown, but not kept: the next ask tries the statements again.
			out.refused = true
			return out, errFinRefused
		}
		return out, nil
	})
	if errors.Is(err, errFinRefused) {
		if out == nil {
			// One who joined the refused ask gets the error alone (httpx.Cached passes no value with an error).
			return nil, finRefusedError(sym.Ticker)
		}
		return out, nil
	}
	return out, err
}

// finRefusedError is what a refusal of ticker's statements says.
func finRefusedError(ticker string) error {
	return statusError(502, "Nasdaq didn't send "+ticker+"'s financials.")
}

// errFinRefused marks Nasdaq's answer without the statements it failed to send, so that the cache doesn't keep it.
var errFinRefused = errors.New("nasdaq refused the statements")
