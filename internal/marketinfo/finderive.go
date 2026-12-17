package marketinfo

// The figures tradingview.com's financials have that the sources don't carry as lines, worked out from the
// lines they do carry (measurements 49.4), and the trailing twelve months each statement ends with.
//
// EBIT is operating income, as TradingView's is (AAPL FY2026: 158.06 B). Nasdaq's "Earnings Before Interest
// and Tax" is its pretax income (159.24 B), so that row takes operating income's figures. EBITDA is operating
// income with depreciation and amortization added back (171.49 B), free cash flow is the cash from operating
// activities less capital expenditures (136.06 B). A row a source carries itself (FMP's EBITDA and free cash
// flow) is left as it is, and a row whose inputs the source hasn't is left out. Total debt and net debt aren't
// worked out: TradingView's AAPL total debt (85.76 B) has the leases in it, which Nasdaq's debt lines (11.90 B
// short-term and 68.21 B long-term) haven't, so any sum of them would be another number under its name.

import (
	"context"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/market"
)

// The rows a derivation reads, by their ids as each source names them, lower-cased and without anything but
// letters and digits: SEC EDGAR's (TradingView's ids), Nasdaq's (its names), FMP's and Finnhub's (us-gaap
// concepts).
var (
	finOperatingIncome = []string{"operincome", "operatingincome", "usgaapoperatingincomeloss"}
	finDepreciation    = []string{"depreciationamortization", "depreciation", "usgaapdepreciationdepletionandamortization",
		"usgaapdepreciationamortizationandaccretionnet", "usgaapdepreciationandamortization"}
	finOperatingCash = []string{"cashfoperatingactivities", "netcashflowoperating", "operatingcashflow",
		"usgaapnetcashprovidedbyusedinoperatingactivities"}
	finCapex  = []string{"capitalexpenditures", "capitalexpenditure", "usgaappaymentstoacquirepropertyplantandequipment"}
	finEBIT   = []string{"ebit", "earningsbeforeinterestandtax"}
	finEBITDA = []string{"ebitda"}
	finFCF    = []string{"freecashflow"}
)

var finNotAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func finKey(id string) string { return finNotAlnum.ReplaceAllString(strings.ToLower(id), "") }

// finRow is the index of the statements' first row whose id is one of ids: the statement and the row, or -1.
func finRow(sts []market.Statement, ids []string) (int, int) {
	for _, id := range ids {
		for s, st := range sts {
			for r, row := range st.Rows {
				if finKey(row.Metric.ID) == id {
					return s, r
				}
			}
		}
	}
	return -1, -1
}

func finStatement(sts []market.Statement, name string) int {
	return slices.IndexFunc(sts, func(s market.Statement) bool { return s.Name == name })
}

// finValues is a row's figures in its statement's columns, nil where it has none.
func finValues(sts []market.Statement, ids []string) []*float64 {
	s, r := finRow(sts, ids)
	if s < 0 {
		return nil
	}
	return sts[s].Rows[r].Values
}

// finCombine is f of a and b in each column both have a figure in; nil when no column has.
func finCombine(a, b []*float64, n int, f func(x, y float64) float64) []*float64 {
	out := make([]*float64, n)
	any := false
	for i := range out {
		if i < len(a) && i < len(b) && a[i] != nil && b[i] != nil {
			v := f(*a[i], *b[i])
			out[i], any = &v, true
		}
	}
	if !any {
		return nil
	}
	return out
}

// finClone is a copy of sts that shares nothing with it: a source's statements may be kept in its cache.
func finClone(sts []market.Statement) []market.Statement {
	out := slices.Clone(sts)
	for i := range out {
		out[i].Columns = slices.Clone(out[i].Columns)
		out[i].Rows = slices.Clone(out[i].Rows)
		for j := range out[i].Rows {
			out[i].Rows[j].Values = slices.Clone(out[i].Rows[j].Values)
		}
	}
	return out
}

// finDerive is a copy of sts with EBIT as operating income, and EBITDA and free cash flow where the source has
// their inputs and not the rows.
func finDerive(sts []market.Statement) []market.Statement {
	sts = finClone(sts)
	inc := finStatement(sts, "Income statement")
	if inc < 0 {
		return sts
	}
	n := len(sts[inc].Columns)
	op := finValues(sts, finOperatingIncome)
	unit := "USD"
	if s, r := finRow(sts, finOperatingIncome); s >= 0 && sts[s].Rows[r].Metric.Unit != "" {
		unit = sts[s].Rows[r].Metric.Unit
	}
	add := func(st int, id, name string, vals []*float64) {
		sts[st].Rows = append(sts[st].Rows, market.StatementRow{Metric: market.Metric{ID: id, Name: name, Category: sts[st].Name, Unit: unit}, Values: vals})
	}
	if op != nil && len(op) == n {
		// EBITDA, where the source hasn't it: operating income and depreciation and amortization, which is in
		// the cash flow, when that statement has the same periods.
		if s, _ := finRow(sts, finEBITDA); s < 0 {
			if ds, _ := finRow(sts, finDepreciation); ds >= 0 && slices.Equal(sts[ds].Columns, sts[inc].Columns) {
				da := finValues(sts, finDepreciation)
				if v := finCombine(op, da, n, func(x, y float64) float64 { return x + math.Abs(y) }); v != nil {
					add(inc, "ebitda", "EBITDA", v)
				}
			}
		}
		// EBIT is operating income: Nasdaq's row of that name is its pretax income.
		if s, r := finRow(sts, finEBIT); s >= 0 {
			sts[s].Rows[r].Values = slices.Clone(op)
		} else {
			add(inc, "ebit", "EBIT", slices.Clone(op))
		}
	}
	if cf := finStatement(sts, "Cash flow"); cf >= 0 {
		if s, _ := finRow(sts, finFCF); s < 0 {
			// A capital expenditure is money out, whichever sign the source files it with.
			if v := finCombine(finValues(sts, finOperatingCash), finValues(sts, finCapex), len(sts[cf].Columns),
				func(x, y float64) float64 { return x - math.Abs(y) }); v != nil {
				add(cf, "free_cash_flow", "Free cash flow", v)
			}
		}
	}
	return sts
}

// finQuarterLabel is a quarter's column as SEC EDGAR ("Q3 FY2026"), FMP and Finnhub ("Q3 2026") write it.
var finQuarterLabel = regexp.MustCompile(`^Q([1-4]) (?:FY)?(\d{4})$`)

// finInARow is whether the newest four of cols (newest first) are four quarters one after another.
func finInARow(cols []string) bool {
	if len(cols) < 4 {
		return false
	}
	four := cols[:4]
	if finQuarterLabel.MatchString(four[0]) {
		prev := -1
		for _, c := range four {
			m := finQuarterLabel.FindStringSubmatch(c)
			if m == nil {
				return false
			}
			q, _ := strconv.Atoi(m[1])
			y, _ := strconv.Atoi(m[2])
			n := y*4 + q
			if prev >= 0 && n != prev-1 {
				return false
			}
			prev = n
		}
		return true
	}
	var prev time.Time
	for i, c := range four {
		t, err := time.Parse("1/2/2006", c)
		if err != nil {
			return false
		}
		if i > 0 {
			if d := prev.Sub(t).Hours() / 24; d < 75 || d > 105 {
				return false
			}
		}
		prev = t
	}
	return true
}

// finTTM adds to sts (any period, newest first) a first column of the trailing twelve months from the quarters q (newest
// first): the sum of the newest four quarters, for the income statement and the cash flow. A row has a
// figure there only when the quarters have it in all four, and nothing is added when the quarters aren't four
// in a row. sts is changed in place: it is finDerive's copy.
func finTTM(sts, q []market.Statement) []market.Statement {
	for i := range sts {
		qs := finStatement(q, sts[i].Name)
		if qs < 0 || !finInARow(q[qs].Columns) {
			continue
		}
		if sts[i].Name == "Balance sheet" {
			continue // a balance is at a date: tradingview.com's balance sheet has no TTM
		}
		qrows := map[string][]*float64{}
		for _, r := range q[qs].Rows {
			if _, ok := qrows[r.Metric.ID]; !ok {
				qrows[r.Metric.ID] = r.Values
			}
		}
		any := false
		vals := make([]*float64, len(sts[i].Rows))
		for j, r := range sts[i].Rows {
			v := qrows[r.Metric.ID]
			if len(v) < 4 || !finSummable(r) {
				continue
			}
			sum, all := 0.0, true
			for _, x := range v[:4] {
				if x == nil {
					all = false
					break
				}
				sum += *x
			}
			if all {
				vals[j], any = &sum, true
			}
		}
		if !any {
			continue
		}
		sts[i].Columns = append([]string{market.TTM}, sts[i].Columns...)
		for j := range sts[i].Rows {
			sts[i].Rows[j].Values = append([]*float64{vals[j]}, sts[i].Rows[j].Values...)
		}
	}
	return sts
}

// finKeys are the rows tradingview.com shows with their change (measurements 49.4), by statement, as each
// source names them.
var finKeys = map[string][]string{
	"Income statement": {"totalrevenue", "revenue", "usgaaprevenues", "usgaaprevenuefromcontractwithcustomerexcludingassessedtax",
		"grossprofit", "usgaapgrossprofit", "operincome", "operatingincome", "usgaapoperatingincomeloss",
		"earningsbeforetax", "pretaxincome", "netincome", "usgaapnetincomeloss",
		"earningspersharebasic", "earningspersharediluted", "eps", "epsdiluted", "usgaapearningspersharebasic", "usgaapearningspersharediluted",
		"ebitda", "ebit", "earningsbeforeinterestandtax"},
	"Balance sheet": {"totalassets", "usgaapassets", "totalliabilities", "usgaapliabilities", "totalequity", "totalstockholdersequity",
		"usgaapstockholdersequity"},
	"Cash flow": {"cashfoperatingactivities", "netcashflowoperating", "operatingcashflow", "usgaapnetcashprovidedbyusedinoperatingactivities",
		"netcashflowsinvesting", "usgaapnetcashprovidedbyusedininvestingactivities",
		"netcashflowsfinancing", "usgaapnetcashprovidedbyusedinfinancingactivities", "freecashflow"},
}

// finMarkKeys marks sts' main rows: the first of each id in its statement.
func finMarkKeys(sts []market.Statement) []market.Statement {
	for i := range sts {
		seen := map[string]bool{}
		for j := range sts[i].Rows {
			k := finKey(sts[i].Rows[j].Metric.ID)
			if slices.Contains(finKeys[sts[i].Name], k) && !seen[k] {
				sts[i].Rows[j].Key, seen[k] = true, true
			}
		}
	}
	return sts
}

// finQuarterly is how a source's quarterly statements are, by provider id. "discrete": each column is that
// quarter alone (SEC EDGAR's quarters are picked by their length, Nasdaq's and FMP's are three months). Finnhub's
// are as filed: a 10-Q's cash flow runs from the year's start, and its fourth quarter is the 10-K's year, so
// nothing is summed or combined across its quarters.
var finQuarterly = map[string]string{"sec": "discrete", "nasdaq": "discrete", "fmp": "discrete"}

// finAsFiled is the note under a source's quarters that are as filed.
const finAsFiled = "Quarters as filed: a 10-Q's cash flow is the fiscal year so far, and a 10-K's figures are the full year."

// finFreeQuarters is the sources whose quarters cost nothing more to ask for in the annual view: SEC EDGAR's
// come with the same filings, Nasdaq has no quota. FMP's 250 requests a day aren't spent on a TTM column there.
var finFreeQuarters = map[string]bool{"sec": true, "nasdaq": true}

// finShape is the statements source by gave for period, as the page shows them: EBIT as operating income,
// EBITDA and free cash flow worked out, the trailing twelve months first, the main lines marked. quarters
// asks the same source for its quarterly statements, for the annual view's TTM. Of a source whose quarters
// aren't discrete, the quarterly statements are shown as filed, with nothing worked out from them.
func finShape(ctx context.Context, by, period string, sts []market.Statement, quarters func(context.Context) ([]market.Statement, error)) []market.Statement {
	discrete := finQuarterly[by] == "discrete"
	if period == "FQ" && !discrete {
		return finMarkKeys(finClone(sts))
	}
	out := finDerive(sts)
	switch {
	case period == "FQ":
		out = finTTM(out, out)
	case discrete && finFreeQuarters[by]:
		if q, err := quarters(ctx); err == nil {
			out = finTTM(out, finDerive(q))
		}
	}
	return finMarkKeys(out)
}

// finSummable is whether a row's four quarters add up to its twelve months: a flow of money, or earnings per
// share (tradingview.com's TTM diluted EPS for AAPL is the four quarters' sum, 8.97, beside the year's 8.98).
// Not a count of shares, a ratio or another per-share figure, or a balance at a date such as the cash at the
// end of the period.
func finSummable(r market.StatementRow) bool {
	words := " " + finWords(r.Metric.ID) + " " + finWords(r.Metric.Name) + " "
	unit := strings.ToLower(r.Metric.Unit)
	if strings.Contains(words, " earnings per share ") || slices.Contains([]string{"eps", "epsdiluted", "epsbasic"}, finKey(r.Metric.ID)) {
		return true
	}
	if strings.Contains(unit, "share") || strings.Contains(unit, "/") || unit == "pure" || unit == "%" {
		return false
	}
	// The cash a period ends with, as us-gaap names it (CashCashEquivalentsRestrictedCashAndRestrictedCash
	// Equivalents, CashAndCashEquivalentsAtCarryingValue), is a balance; the change in it and the effect of
	// exchange rates on it are flows.
	if strings.Contains(words, " cash ") && strings.Contains(words, " equivalents ") &&
		!strings.Contains(words, " increase ") && !strings.Contains(words, " decrease ") && !strings.Contains(words, " effect ") {
		return false
	}
	// Whole words, so that "operations" and "separation" aren't a ratio.
	for _, w := range []string{"shares", "outstanding", "per share", "ratio", "margin", "end of period", "beginning of period",
		"end of year", "beginning of year"} {
		if strings.Contains(words, " "+w+" ") {
			return false
		}
	}
	return true
}

var (
	finCamel   = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	finNonWord = regexp.MustCompile(`[^a-z0-9]+`)
)

// finWords is an id or a name as lower-case words between single spaces: "Net Income-Cont. Operations" is
// "net income cont operations", "us-gaap_CashAtEndOfPeriod" "us gaap cash at end of period".
func finWords(s string) string {
	s = strings.ToLower(finCamel.ReplaceAllString(s, "$1 $2"))
	return strings.TrimSpace(finNonWord.ReplaceAllString(s, " "))
}
