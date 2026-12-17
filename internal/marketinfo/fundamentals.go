package marketinfo

// Fundamentals: a US company's statements from the chain SEC EDGAR (with the user's contact), Finnhub's filed
// figures (key), FMP (key), then Nasdaq's; its figures over time, for financials drawn on the chart, from SEC
// EDGAR, the one source with each report's filing date; a coin's figures from CoinGecko. India has none yet.
//
// SEC EDGAR has every figure of every filing, so a period is in many: its own report, and each later one that
// compares against it. A period's figure is the latest filing's (a restated year takes its restatement), its
// date and fiscal label the first filing's: its own report, which is when the figure became known and which
// names it as the company does (Apple's year ends in September: "FY2025", "Q1 FY2025" ends in December 2024).
// A line filed under two concepts (revenue) is one figure a period. Six- and nine-month figures aren't
// quarters; a fourth quarter that isn't filed on its own is the year less its first three.

import (
	"cmp"
	"context"
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
	"tradecraft/internal/series"
)

// metricDef is one of the figures SEC EDGAR serves, under TradingView's id for it.
type metricDef struct {
	market.Metric
	line    string // providers' SEC line
	instant bool   // a balance at a date, not a flow over a period
	sign    float64
}

var metricDefs = []metricDef{
	{market.Metric{ID: "total_revenue", Name: "Total revenue", Category: "Income statement", Unit: "USD"}, "revenue", false, 1},
	{market.Metric{ID: "gross_profit", Name: "Gross profit", Category: "Income statement", Unit: "USD"}, "grossProfit", false, 1},
	{market.Metric{ID: "oper_income", Name: "Operating income", Category: "Income statement", Unit: "USD"}, "operatingIncome", false, 1},
	{market.Metric{ID: "net_income", Name: "Net income", Category: "Income statement", Unit: "USD"}, "netIncome", false, 1},
	{market.Metric{ID: "earnings_per_share_basic", Name: "Basic EPS", Category: "Income statement", Unit: "USD"}, "epsBasic", false, 1},
	{market.Metric{ID: "earnings_per_share_diluted", Name: "Diluted EPS", Category: "Income statement", Unit: "USD"}, "epsDiluted", false, 1},
	{market.Metric{ID: "total_assets", Name: "Total assets", Category: "Balance sheet", Unit: "USD"}, "assets", true, 1},
	{market.Metric{ID: "total_liabilities", Name: "Total liabilities", Category: "Balance sheet", Unit: "USD"}, "liabilities", true, 1},
	{market.Metric{ID: "total_equity", Name: "Total equity", Category: "Balance sheet", Unit: "USD"}, "equity", true, 1},
	{market.Metric{ID: "cash_f_operating_activities", Name: "Cash from operating activities", Category: "Cash flow", Unit: "USD"}, "operatingCashFlow", false, 1},
	{market.Metric{ID: "depreciation_amortization", Name: "Depreciation & amortization", Category: "Cash flow", Unit: "USD"}, "depreciation", false, 1},
	// Filed as a payment, a positive number; TradingView shows capital expenditures as money going out.
	{market.Metric{ID: "capital_expenditures", Name: "Capital expenditures", Category: "Cash flow", Unit: "USD"}, "capex", false, -1},
}

var statementNames = []string{"Income statement", "Balance sheet", "Cash flow"}

// secPoint is one period's figure: when it was first filed, its fiscal label, and its end.
type secPoint struct {
	Start, End string // Start is "" for a balance
	Time       int64  // the first filing's date, UTC seconds
	Value      float64
	Label      string
	First      float64 // the figure as first filed
	Derived    bool    // a fourth quarter worked out from its year and three quarters
}

// secCompany is a company's figures by metric id and period ("FQ", "FY"), the oldest first.
type secCompany struct {
	Series map[string]map[string][]secPoint
}

// Metrics is the figures that can be drawn for symbol: a US company's statement lines.
func (l *Local) Metrics(ctx context.Context, symbol string) ([]market.Metric, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	_, class, err := resolve(ctx, symbol)
	if err != nil {
		return nil, err
	}
	out := []market.Metric{}
	if class == providers.USStock {
		for _, m := range metricDefs {
			out = append(out, m.Metric)
		}
	}
	return out, nil
}

// MetricSeries is metric's values for period ("FQ", "FY" or "TTM"), stepping at report dates.
func (l *Local) MetricSeries(ctx context.Context, symbol, metric, period string) (market.MetricSeries, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	sym, class, err := resolve(ctx, symbol)
	if err != nil {
		return market.MetricSeries{}, err
	}
	i := slices.IndexFunc(metricDefs, func(m metricDef) bool { return m.ID == metric })
	if i < 0 {
		return market.MetricSeries{}, statusError(404, "There is no figure "+strconv.Quote(metric))
	}
	if period == "" {
		period = "FQ"
	}
	if period != "FQ" && period != "FY" && period != "TTM" {
		return market.MetricSeries{}, statusError(400, "The period is FQ, FY or TTM")
	}
	def := metricDefs[i]
	out := market.MetricSeries{Metric: def.Metric, Period: period, Points: []market.MetricPoint{}}
	if class != providers.USStock {
		out.Missing = &market.Missing{What: "Financial figures for " + sym.ID, Why: "Only US companies' figures come from a free official source."}
		return out, nil
	}
	got := askSEC(ctx, sym.Ticker)
	if got.by == "" {
		out.Missing = got.missing("Financials on the chart", "Financial figures on the chart come from SEC EDGAR, the one free source with each report's date. "+
			"It asks for your contact (an email address), which only the SEC gets.", "sec")
		return out, nil
	}
	out.Fresh = sourced(got.by, providers.Fundamentals)
	pts := got.value.Series[def.ID]["FQ"]
	if period == "FY" {
		pts = got.value.Series[def.ID]["FY"]
	} else if period == "TTM" {
		pts = trailing(pts, def.instant)
	}
	for _, p := range pts {
		out.Points = append(out.Points, market.MetricPoint{Time: p.Time, Value: p.Value, Label: p.Label, Derived: p.Derived})
	}
	return out, nil
}

// askSEC is ticker's figures from SEC EDGAR, when its contact is set.
func askSEC(ctx context.Context, ticker string) served[secCompany] {
	return ask(ctx, chainOf(providers.USStock, providers.Fundamentals, true), map[string]func(context.Context) (secCompany, error){
		"sec": func(ctx context.Context) (secCompany, error) {
			return refCached(ctx, "sec", "figures:"+ticker, fundamentalsAge, func(ctx context.Context) (secCompany, error) {
				facts, err := providers.SECFacts(ctx, ticker)
				if err != nil {
					return secCompany{}, err
				}
				c := secCompany{Series: map[string]map[string][]secPoint{}}
				for _, m := range metricDefs {
					fq, fy := secSeries(facts.Facts(m.line), m.instant)
					for i := range fq {
						fq[i].Value *= m.sign
					}
					for i := range fy {
						fy[i].Value *= m.sign
					}
					c.Series[m.ID] = map[string][]secPoint{"FQ": fq, "FY": fy}
				}
				return c, nil
			})
		},
	}, func(c secCompany) bool {
		return len(c.Series["total_revenue"]["FY"]) == 0 && len(c.Series["total_assets"]["FY"]) == 0
	})
}

// sourced is provider id's freshness for kind of US stocks, naming it even where its declaration says nothing
// more.
func sourced(id string, kind providers.Kind) series.Freshness {
	f := providers.FreshnessOf(id, providers.USStock, kind)
	if f.Source == "" {
		f.Source = providers.NameOf(id)
	}
	return f
}

func days(start, end string) int {
	a, err1 := time.Parse("2006-01-02", start)
	b, err2 := time.Parse("2006-01-02", end)
	if err1 != nil || err2 != nil {
		return -1
	}
	return int(b.Sub(a).Hours()/24) + 1
}

// A quarter is 80 to 120 days: a 16-week first quarter (Kroger's 16, 12, 12, 12) is one, a half year isn't.
func isQuarter(n int) bool { return n >= 80 && n <= 120 }
func isYear(n int) bool    { return n >= 350 && n <= 380 }

func unixDay(s string) int64 {
	t, _ := time.Parse("2006-01-02", s)
	return t.Unix()
}

// nextDay is the day after d (YYYY-MM-DD).
func nextDay(d string) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

// secSeries is a line's quarters and years: each period's latest figure, at the date of its own report (the
// filing whose latest period it is), under that report's fiscal label. A period whose own report isn't there
// (the year before a company's first 10-K) is labelled by counting back from the report that has it.
func secSeries(facts []providers.Fact, instant bool) (fq, fy []secPoint) {
	// The period each filing reports on: the latest end among its figures of this line.
	ownEnd := map[string]string{}
	for _, f := range facts {
		if f.Accn != "" && f.End > ownEnd[f.Accn] {
			ownEnd[f.Accn] = f.End
		}
	}
	own := func(f providers.Fact) bool { return f.Accn == "" || ownEnd[f.Accn] == f.End }
	type seen struct {
		latest, first, report providers.Fact
		hasReport             bool
	}
	byPeriod := map[[2]string]*seen{}
	var order [][2]string
	for _, f := range facts {
		k := [2]string{f.Start, f.End}
		s, ok := byPeriod[k]
		if !ok {
			s = &seen{latest: f, first: f}
			byPeriod[k] = s
			order = append(order, k)
		}
		if f.Filed > s.latest.Filed {
			s.latest = f
		}
		if f.Filed < s.first.Filed {
			s.first = f
		}
		if own(f) && (!s.hasReport || f.Filed < s.report.Filed) {
			s.report, s.hasReport = f, true
		}
	}
	for _, k := range order {
		s := byPeriod[k]
		r := s.report
		fiscal, quarter := r.FY, r.FP
		if !s.hasReport {
			// Count back from the filing that has it as a comparative to the period's own year.
			r = s.first
			back := int(math.Round(float64(unixDay(ownEnd[r.Accn])-unixDay(k[1])) / (365.25 * 86400)))
			fiscal, quarter = r.FY-back, ""
		}
		if quarter == "FY" {
			quarter = "Q4"
		}
		p := secPoint{Start: k[0], End: k[1], Time: unixDay(r.Filed), Value: s.latest.Value, First: r.Value}
		label := "FY" + strconv.Itoa(fiscal)
		switch n := days(k[0], k[1]); {
		case instant && k[0] == "":
			if r.FP == "FY" || !s.hasReport {
				p.Label = label
				fy = append(fy, p)
			}
			if quarter != "" {
				p.Label = quarter + " " + label
				fq = append(fq, p)
			}
		case isYear(n):
			p.Label = label
			fy = append(fy, p)
		case isQuarter(n) && quarter != "":
			p.Label = quarter + " " + label
			fq = append(fq, p)
		}
	}
	byEnd := func(a, b secPoint) int {
		return cmp.Or(strings.Compare(a.End, b.End), strings.Compare(a.Start, b.Start))
	}
	slices.SortFunc(fq, byEnd)
	slices.SortFunc(fy, byEnd)
	if !instant {
		fq = fourthQuarters(fq, fy)
	}
	return fq, fy
}

// fourthQuarters adds to quarters each year's fourth that wasn't filed on its own: the year as first reported
// less the three quarters inside it as first reported, so that a year recast later (a business sold) isn't
// set against quarters that weren't. It runs from the day after the third ends, at the year's date, and is
// marked as worked out: for EPS, whose shares change through the year, it is near the reported figure, not it.
func fourthQuarters(quarters, years []secPoint) []secPoint {
	for _, y := range years {
		if slices.ContainsFunc(quarters, func(q secPoint) bool { return q.End == y.End }) {
			continue
		}
		var in []secPoint
		for _, q := range quarters {
			if q.Start >= y.Start && q.End < y.End {
				in = append(in, q)
			}
		}
		if len(in) != 3 {
			continue
		}
		q4 := secPoint{Start: nextDay(in[2].End), End: y.End, Time: y.Time, Value: y.First, First: y.First, Label: "Q4 " + y.Label, Derived: true}
		for _, q := range in {
			q4.Value -= q.First
		}
		q4.First = q4.Value
		quarters = append(quarters, q4)
	}
	slices.SortFunc(quarters, func(a, b secPoint) int { return strings.Compare(a.End, b.End) })
	return quarters
}

// trailing is the trailing twelve months at each quarter that ends four in a row: their sum, or for a balance
// the quarter's own figure.
func trailing(quarters []secPoint, instant bool) []secPoint {
	if instant {
		return quarters
	}
	var out []secPoint
	for i := 3; i < len(quarters); i++ {
		four := quarters[i-3 : i+1]
		if days(four[0].Start, four[3].End) > 380 {
			continue
		}
		p := four[3]
		p.Value = 0
		for _, q := range four {
			p.Value += q.Value
			p.Derived = p.Derived || q.Derived
		}
		out = append(out, p)
	}
	return out
}

// secStatements is the three statements for period ("FQ" or "FY") from a company's figures, the newest eight
// periods.
func secStatements(c secCompany, period string) []market.Statement {
	type column struct{ label, end string }
	var cols []column
	for _, m := range metricDefs {
		for _, p := range c.Series[m.ID][period] {
			if !slices.ContainsFunc(cols, func(c column) bool { return c.label == p.Label }) {
				cols = append(cols, column{p.Label, p.End})
			}
		}
	}
	slices.SortFunc(cols, func(a, b column) int { return strings.Compare(b.end, a.end) })
	cols = cols[:min(8, len(cols))]
	var out []market.Statement
	for _, name := range statementNames {
		st := market.Statement{Name: name, Period: period, Columns: make([]string, len(cols)), Rows: []market.StatementRow{}}
		for i, c := range cols {
			st.Columns[i] = c.label
		}
		for _, m := range metricDefs {
			if m.Category != name {
				continue
			}
			row := market.StatementRow{Metric: m.Metric, Values: make([]*float64, len(cols))}
			any := false
			for _, p := range c.Series[m.ID][period] {
				if i := slices.IndexFunc(cols, func(c column) bool { return c.label == p.Label }); i >= 0 {
					v := p.Value
					row.Values[i], any = &v, true
				}
			}
			if any {
				st.Rows = append(st.Rows, row)
			}
		}
		out = append(out, st)
	}
	return out
}

// Financials is symbol's statements for period ("FQ" or "FY", the default) and its key stats, or a coin's
// figures.
func (l *Local) Financials(ctx context.Context, symbol, period string) (market.Financials, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	sym, class, err := resolve(ctx, symbol)
	if err != nil {
		return market.Financials{}, err
	}
	if period != "FQ" {
		period = "FY"
	}
	out := market.Financials{Symbol: sym.ID, Statements: []market.Statement{}}
	switch {
	case providers.KindOf(sym.ID) == "crypto":
		var d market.Details
		coinDetails(ctx, sym, &d)
		out.Stats, out.Fresh, out.Attribution = statAmounts(d.Stats), providers.FreshnessOf("coingecko", providers.Crypto, providers.Fundamentals), d.Attribution
		out.Missing = &market.Missing{What: "Statements", Why: "Coins don't file income statements or balance sheets: these are the coin's market figures."}
		if d.Missing != nil {
			out.Missing = d.Missing
		}
		return out, nil
	case class == providers.INStock:
		out.Missing = &market.Missing{What: "Fundamentals for Indian stocks", Why: "No free official source has fundamentals for Indian stocks yet."}
		return out, nil
	case class != providers.USStock:
		out.Missing = &market.Missing{What: "Fundamentals for " + sym.ID, Why: "Only companies file statements."}
		return out, nil
	}
	t := sym.Ticker
	got := ask(ctx, chainOf(providers.USStock, providers.Fundamentals, true), statementSources(sym, period), noStatements)
	if got.by == "" {
		out.Missing = got.missing("Statements for "+t, "No source has statements for "+t+" (funds don't file them).", "sec")
	} else {
		out.Fresh = sourced(got.by, providers.Fundamentals)
		out.Statements = finShape(ctx, got.by, period, got.value, func(ctx context.Context) ([]market.Statement, error) {
			return statementSources(sym, "FQ")[got.by](ctx)
		})
		if period == "FQ" && finQuarterly[got.by] != "discrete" {
			out.Note = finAsFiled
		}
	}
	var d market.Details
	stockDetails(ctx, sym, &d)
	out.Stats = statAmounts(d.Stats)
	return out, nil
}

// statementSources is the sources of a US company's statements for period ("FQ" or "FY"), by provider id.
func statementSources(sym providers.Symbol, period string) map[string]func(context.Context) ([]market.Statement, error) {
	t := sym.Ticker
	freq, fmpPeriod, nasdaqFreq := "annual", "annual", "annual"
	if period == "FQ" {
		freq, fmpPeriod, nasdaqFreq = "quarterly", "quarter", "quarterly"
	}
	return map[string]func(context.Context) ([]market.Statement, error){
		"sec": func(ctx context.Context) ([]market.Statement, error) {
			c := askSEC(ctx, t)
			if c.by == "" {
				return nil, c.missingError()
			}
			return secStatements(c.value, period), nil
		},
		"finnhub": func(ctx context.Context) ([]market.Statement, error) {
			return refCached(ctx, "finnhub", "reported:"+t+":"+freq, fundamentalsAge, func(ctx context.Context) ([]market.Statement, error) {
				return providers.FinnhubReported(ctx, t, freq)
			})
		},
		"fmp": func(ctx context.Context) ([]market.Statement, error) {
			return providers.FMPStatements(shared(ctx), t, fmpPeriod)
		},
		"nasdaq": func(ctx context.Context) ([]market.Statement, error) {
			f, err := GetFinancials(ctx, sym.ID, nasdaqFreq)
			var he *httpx.Error
			if (f != nil && f.refused || errors.As(err, &he) && he.Status == 502) && !offline() {
				// Nasdaq sometimes refuses the first ask after a while without one, and answers the next. A fund,
				// whose statements come back empty, isn't asked again.
				f, err = GetFinancials(ctx, sym.ID, nasdaqFreq)
				if err == nil && f != nil && f.refused {
					return nil, finRefusedError(t) // refused again: not a fund without statements
				}
			}
			if err != nil || f == nil {
				return nil, err
			}
			return fromNasdaq(f, period), nil
		},
	}
}

// missingError is what a chain that came to nothing says, as an error: the resting source, else what failed.
func (s served[T]) missingError() error {
	if len(s.rests) > 0 {
		return statusError(503, s.missing("", "", "").Why)
	}
	return statusError(502, strings.TrimPrefix(strings.Join(s.failed, "; "), providers.NameOf("sec")+": "))
}

func noStatements(st []market.Statement) bool {
	for _, s := range st {
		if len(s.Rows) > 0 {
			return false
		}
	}
	return true
}

var nonID = regexp.MustCompile(`[^a-z0-9]+`)

// fromNasdaq is Nasdaq's statements (in thousands of dollars) as the panels' statements.
func fromNasdaq(f *Financials, period string) []market.Statement {
	var out []market.Statement
	for i, t := range []*Table{f.Income, f.Balance, f.Cashflow} {
		st := market.Statement{Name: statementNames[i], Period: period, Columns: []string{}, Rows: []market.StatementRow{}}
		if t == nil {
			out = append(out, st)
			continue
		}
		for _, p := range t.Periods {
			st.Columns = append(st.Columns, toString(p))
		}
		for _, r := range t.Rows {
			name := toString(or(r.Label, ""))
			row := market.StatementRow{Metric: market.Metric{ID: strings.Trim(nonID.ReplaceAllString(strings.ToLower(name), "_"), "_"), Name: name,
				Category: st.Name, Unit: "USD"}, Values: make([]*float64, len(st.Columns))}
			for j, v := range r.Values {
				if n := num(v); n != nil && j < len(row.Values) {
					x := float64(*n) * 1000
					row.Values[j] = &x
				}
			}
			st.Rows = append(st.Rows, row)
		}
		out = append(out, st)
	}
	return out
}
