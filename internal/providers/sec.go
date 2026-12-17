package providers

// SEC EDGAR: every figure US companies have filed, from the SEC itself. It needs no key, but it asks every
// client to name a contact, so it isn't asked until the user gives one (`tradecraft keys set sec`). The
// contact goes to the SEC only, and into no log.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"tradecraft/internal/series"
	"tradecraft/internal/version"
)

func init() {
	Register(&source{
		id: "sec",
		declare: func(Plan) Declaration {
			return Declaration{
				Name:        "SEC EDGAR",
				Serves:      []Capability{{Class: USStock, Kind: Fundamentals, Fresh: series.Freshness{Kind: series.Live, Reason: "as companies file"}}},
				Limits:      []Limit{{Per: time.Second, N: 5, Burst: 5}}, // 10 a second
				Interactive: true,
				Rank:        5,
				Hosts:       []string{"data.sec.gov", "www.sec.gov"},
				SignUp:      "https://www.sec.gov/os/accessing-edgar-data",
				Adds:        "US companies' filed figures, every period. The SEC asks for an email address or a name to write to, and only the SEC gets it",
			}
		},
		fields: []KeyField{{Name: "contact", Label: "Your contact for the SEC (an email address)"}},
		keySet: hasKey("sec"),
		probe: func(ctx context.Context) error {
			return sec(ctx, nil, "https://data.sec.gov/submissions/CIK0000320193.json")
		},
	})
}

// sec asks u as TradeCraft with the user's contact.
func sec(ctx context.Context, out any, u string) error {
	contact := keyOf("sec", "contact")
	if contact == "" {
		return feedError(401, "SEC EDGAR needs a contact: `tradecraft keys set sec` sets yours")
	}
	return askNew(ctx, keyAsk{id: "sec", name: "SEC EDGAR", what: "contact", url: u,
		headers: map[string]string{"User-Agent": version.UserAgent() + " " + contact},
		says: func(status int, _ []byte) int {
			if status == 403 {
				return 401
			}
			return 0
		}}, out)
}

// secTickers is the CIK of every listed ticker, kept a day.
func secTickers(ctx context.Context) (map[string]int, error) {
	if keyOf("sec", "contact") == "" {
		return nil, sec(ctx, nil, "")
	}
	return cached("sec:tickers", 24*time.Hour, func() (map[string]int, error) {
		var rows map[string]struct {
			CIK    int `json:"cik_str"`
			Ticker string
		}
		if err := sec(ctx, &rows, "https://www.sec.gov/files/company_tickers.json"); err != nil {
			return nil, err
		}
		out := make(map[string]int, len(rows))
		for _, r := range rows {
			out[r.Ticker] = r.CIK
		}
		return out, nil
	})
}

// Fact is one filed figure. Start is "" for one at a date (assets); End, Start and Filed are 2006-01-02.
type Fact struct {
	Start, End, Filed string
	Value             float64 `json:"val"`
	Form              string
	Accn              string // the filing's accession number
	FY                int
	FP                string
	Unit              string `json:"-"`
}

// CompanyFacts is what a company has filed.
type CompanyFacts struct {
	CIK   int
	Name  string
	facts map[string][]Fact // by us-gaap tag, the lines of secTags only
}

// secTags are the tags a line has been filed under: companies, and one company over the years, use different
// ones.
var secTags = map[string][]string{
	"revenue": {"Revenues", "RevenueFromContractWithCustomerExcludingAssessedTax",
		"RevenueFromContractWithCustomerIncludingAssessedTax", "SalesRevenueNet"},
	"grossProfit":       {"GrossProfit"},
	"operatingIncome":   {"OperatingIncomeLoss"},
	"netIncome":         {"NetIncomeLoss", "ProfitLoss"},
	"epsBasic":          {"EarningsPerShareBasic"},
	"epsDiluted":        {"EarningsPerShareDiluted"},
	"assets":            {"Assets"},
	"liabilities":       {"Liabilities"},
	"equity":            {"StockholdersEquity", "StockholdersEquityIncludingPortionAttributableToNoncontrollingInterest"},
	"operatingCashFlow": {"NetCashProvidedByUsedInOperatingActivities"},
	"capex":             {"PaymentsToAcquirePropertyPlantAndEquipment"},
	"depreciation":      {"DepreciationDepletionAndAmortization", "DepreciationAmortizationAndAccretionNet", "DepreciationAndAmortization"},
}

// Line is a line's figures by period, the oldest first: of a period filed more than once, the last filing's.
func (c *CompanyFacts) Line(name string) []Fact {
	last := map[[2]string]Fact{}
	for _, tag := range secTags[name] {
		for _, f := range c.facts[tag] {
			k := [2]string{f.Start, f.End}
			if was, ok := last[k]; !ok || f.Filed > was.Filed {
				last[k] = f
			}
		}
	}
	out := make([]Fact, 0, len(last))
	for _, f := range last {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Fact) int { return cmp.Or(cmp.Compare(a.End, b.End), cmp.Compare(a.Start, b.Start)) })
	return out
}

// secFacts is everything ticker's company has filed, kept a day.
func secFacts(ctx context.Context, ticker string) (*CompanyFacts, error) {
	ticker = strings.ReplaceAll(strings.ToUpper(ticker), ".", "-") // BRK.B is BRK-B there
	ciks, err := secTickers(ctx)
	if err != nil {
		return nil, err
	}
	cik, ok := ciks[ticker]
	if !ok {
		return nil, fmt.Errorf("the SEC lists no company as %s", ticker)
	}
	return cached(fmt.Sprintf("sec:facts:%d", cik), 24*time.Hour, func() (*CompanyFacts, error) {
		var j struct {
			EntityName string
			Facts      map[string]map[string]struct{ Units map[string][]Fact }
		}
		if err := sec(ctx, &j, fmt.Sprintf("https://data.sec.gov/api/xbrl/companyfacts/CIK%010d.json", cik)); err != nil {
			return nil, err
		}
		out := &CompanyFacts{CIK: cik, Name: j.EntityName, facts: map[string][]Fact{}}
		gaap := j.Facts["us-gaap"]
		for _, tags := range secTags {
			for _, tag := range tags {
				for unit, fs := range gaap[tag].Units {
					for _, f := range fs {
						f.Unit = unit
						out.facts[tag] = append(out.facts[tag], f)
					}
				}
			}
		}
		return out, nil
	})
}
