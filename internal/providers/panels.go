package providers

// What internal/marketinfo asks for every panel's data (stage 4's PR 5): the panel functions of the keyed
// sources, exported, and the requests no chart makes (Finnhub's company profile, Alpaca's news, Yahoo's
// dividends and splits, Forex Factory's week kept an hour). Each request waits at its source's limiter, as
// every other does.

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/series"
)

// Actions is a symbol's dividends and splits, which adjust its bars (TradingView's ADJ). Yahoo's chart events,
// Nasdaq's dividend history and Tiingo's daily fields serve it.
const Actions Kind = "actions"

// OrPriority is ctx with priority p, unless ctx has one already.
func OrPriority(ctx context.Context, p Priority) context.Context { return orPriority(ctx, p) }

// RestOf is provider id's rest when the whole provider rests now: the time it comes back and why.
func RestOf(id string) (Rest, bool) {
	for _, r := range Resting() {
		if r.Source == id && r.Host == "" {
			return r, true
		}
	}
	return Rest{}, false
}

// FreshnessOf is how current provider id's answers of kind for class are, with its name as the source.
func FreshnessOf(id string, class AssetClass, kind Kind) series.Freshness {
	p := lookup(id)
	if p == nil {
		return series.Freshness{}
	}
	return freshnessOf(p, class, kind, "")
}

// NameOf is provider id's display name, id itself when there is no such provider.
func NameOf(id string) string {
	if p := lookup(id); p != nil {
		return declared(p).Name
	}
	return id
}

// ClassOf is the asset class whose chains serve s.
func ClassOf(s Symbol) AssetClass { return classOf(s) }

// ---------- Finnhub ----------

// FinnhubNews is ticker's headlines between two days, or the market's latest for "".
func FinnhubNews(ctx context.Context, ticker string, from, to time.Time) ([]NewsItem, error) {
	return finnhubNews(ctx, ticker, from, to)
}

// FinnhubMarketNews is a category's latest headlines: "general", "forex", "crypto" or "merger".
func FinnhubMarketNews(ctx context.Context, category string) ([]NewsItem, error) {
	var rows []struct {
		ID                             int64
		Datetime                       int64
		Headline, Related, Source, URL string
		Summary                        string
	}
	if err := finnhub(ctx, &rows, "/news", "category", category); err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, NewsItem{ID: "finnhub:" + strconv.FormatInt(r.ID, 10), Title: r.Headline, Summary: r.Summary,
			Source: r.Source, URL: safeLink(r.URL), Time: time.Unix(r.Datetime, 0).UTC()})
	}
	return out, nil
}

// FinnhubEarnings is the earnings calendar between two days, with estimates.
func FinnhubEarnings(ctx context.Context, from, to time.Time) ([]CalendarRow, error) {
	return finnhubEarnings(ctx, from, to)
}

// FinnhubIPOs is the IPO calendar between two days.
func FinnhubIPOs(ctx context.Context, from, to time.Time) ([]CalendarRow, error) {
	return finnhubIPOs(ctx, from, to)
}

// FinnhubBasics is ticker's key figures: market cap, P/E, EPS and the rest.
func FinnhubBasics(ctx context.Context, ticker string) ([]Stat, error) {
	return finnhubBasics(ctx, ticker)
}

// FinnhubReported is ticker's statements as filed, freq "annual" or "quarterly".
func FinnhubReported(ctx context.Context, ticker, freq string) ([]Statement, error) {
	return finnhubReported(ctx, ticker, freq)
}

// Profile is a company's listing as Finnhub's profile has it.
type Profile struct {
	Name, Exchange, Industry, Currency, Country, Web string
	MarketCap                                        float64 // in the currency's units
	Shares                                           float64
}

// FinnhubProfile is ticker's company profile.
func FinnhubProfile(ctx context.Context, ticker string) (Profile, error) {
	var j struct {
		Name, Exchange, Currency, Country, Weburl string
		FinnhubIndustry                           string
		MarketCapitalization, ShareOutstanding    float64 // both in millions
	}
	if err := finnhub(ctx, &j, "/stock/profile2", "symbol", ticker); err != nil {
		return Profile{}, err
	}
	if j.Name == "" {
		return Profile{}, errors.New("Finnhub has no profile for " + ticker)
	}
	return Profile{Name: j.Name, Exchange: j.Exchange, Industry: j.FinnhubIndustry, Currency: j.Currency, Country: j.Country,
		Web: safeLink(j.Weburl), MarketCap: j.MarketCapitalization * 1e6, Shares: j.ShareOutstanding * 1e6}, nil
}

// ---------- SEC EDGAR, FMP, FRED, CoinGecko, Tiingo ----------

// SECFacts is everything ticker's company has filed of the lines SECLines names.
func SECFacts(ctx context.Context, ticker string) (*CompanyFacts, error) {
	return secFacts(ctx, ticker)
}

// SECLines is the lines CompanyFacts keeps, by our name: "revenue", "netIncome".
func SECLines() []string {
	out := make([]string, 0, len(secTags))
	for k := range secTags {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Facts is every figure filed for line, every filing of every period, under each of the line's tags in the order
// secTags has them: the first tag's figure first.
func (c *CompanyFacts) Facts(line string) []Fact {
	var out []Fact
	for _, tag := range secTags[line] {
		out = append(out, c.facts[tag]...)
	}
	return out
}

// FMPStatements is ticker's statements from FMP, period "annual" or "quarter".
func FMPStatements(ctx context.Context, ticker, period string) ([]Statement, error) {
	return fmpStatements(ctx, ticker, period)
}

// FREDReleases is the US releases between two days, with what those already out published.
func FREDReleases(ctx context.Context, from, to time.Time) ([]ReleaseDate, error) {
	return fredReleases(ctx, from, to)
}

// FREDReleaseDates is the US releases between two days, without their figures.
func FREDReleaseDates(ctx context.Context, from, to time.Time) ([]ReleaseDate, error) {
	return fredReleaseDates(ctx, from, to)
}

// FREDActual is the figure series published on day, nil before FRED has that day's release.
func FREDActual(ctx context.Context, series string, day time.Time) (*float64, error) {
	return fredActual(ctx, series, day)
}

// CoinMarkets is a page of 250 coins, the largest first, kept ten minutes.
func CoinMarkets(ctx context.Context, page int) ([]CoinRow, error) {
	return coingeckoMarkets(ctx, page)
}

// TiingoActions is ticker's dividends and splits from Tiingo's daily fields since from.
func TiingoActions(ctx context.Context, ticker string, from time.Time) ([]Dividend, []Split, error) {
	_, divs, splits, err := tiingoDaily(ctx, ticker, from, time.Now())
	return divs, splits, err
}

// ---------- Alpaca's news ----------

// AlpacaNews is ticker's latest headlines from Alpaca's news (Benzinga's), up to limit (50 at most).
func AlpacaNews(ctx context.Context, ticker string, limit int) ([]NewsItem, error) {
	k := feedConfig().alpaca
	if k == nil {
		return nil, errors.New("No Alpaca key is set")
	}
	q := url.Values{}
	q.Set("symbols", ticker)
	q.Set("limit", strconv.Itoa(min(max(limit, 1), 50)))
	q.Set("sort", "desc")
	var j struct {
		News []struct {
			ID                     int64
			Headline, Summary, URL string
			Source                 string
			CreatedAt              string `json:"created_at"`
			Symbols                []string
		}
	}
	headers := map[string]string{"APCA-API-KEY-ID": k.KeyID, "APCA-API-SECRET-KEY": k.SecretKey}
	if err := getFeed(ctx, "Alpaca", alpacaURL+"/v1beta1/news?"+q.Encode(), headers, &j); err != nil {
		return nil, err
	}
	out := make([]NewsItem, 0, len(j.News))
	for _, n := range j.News {
		t, _ := time.Parse(time.RFC3339, n.CreatedAt)
		item := NewsItem{ID: "alpaca:" + strconv.FormatInt(n.ID, 10), Title: n.Headline, Summary: n.Summary, URL: safeLink(n.URL),
			Source: n.Source, Time: t.UTC()}
		for _, s := range n.Symbols {
			item.Symbols = append(item.Symbols, "US:"+s)
		}
		out = append(out, item)
	}
	return out, nil
}

// ---------- Yahoo's dividends and splits ----------

// YahooActions is symbol's dividends and splits as Yahoo's chart events have them, symbol in Yahoo's own
// names (AAPL, RELIANCE.NS). Its dividends are adjusted for later splits.
func YahooActions(ctx context.Context, symbol string) ([]Dividend, []Split, error) {
	if !YahooAvailable() {
		return nil, nil, errors.New("Yahoo is rate limiting this connection (retrying in a few minutes)")
	}
	type actions struct {
		Divs   []Dividend
		Splits []Split
	}
	a, err := cached("yahoo:actions:"+symbol, 24*time.Hour, func() (actions, error) {
		var j struct {
			Chart struct {
				Result []struct {
					Events struct {
						Dividends map[string]struct {
							Amount float64
							Date   int64
						}
						Splits map[string]struct {
							Date                   int64
							Numerator, Denominator float64
						}
					}
				}
			}
		}
		err := getJSON(ctx, "https://query1.finance.yahoo.com/v8/finance/chart/"+encodeURIComponent(symbol)+
			"?interval=1mo&range=max&events=div%2Csplit", yahooHeaders, &j)
		if err != nil {
			yahooFailed(err)
			return actions{}, err
		}
		var out actions
		if len(j.Chart.Result) == 0 {
			return out, nil
		}
		ev := j.Chart.Result[0].Events
		for _, d := range ev.Dividends {
			out.Divs = append(out.Divs, Dividend{Time: d.Date, Amount: d.Amount})
		}
		for _, s := range ev.Splits {
			if s.Denominator > 0 {
				out.Splits = append(out.Splits, Split{Time: s.Date, Ratio: s.Numerator / s.Denominator})
			}
		}
		slices.SortFunc(out.Divs, func(a, b Dividend) int { return int(a.Time - b.Time) })
		slices.SortFunc(out.Splits, func(a, b Split) int { return int(a.Time - b.Time) })
		return out, nil
	})
	return a.Divs, a.Splits, err
}

// YahooName is s's name at Yahoo: RELIANCE.NS for an NSE listing, the ticker for a US one in Yahoo's form
// (BRK-B for BRK.B), the ticker for any other.
func YahooName(s Symbol) string {
	switch {
	case isIndia(s):
		return yahooIndia(s)
	case classOf(s) == USStock:
		return yahooUS(s.Ticker)
	case classOf(s) == USIndex:
		return worldIndexOf(s.ID).yahoo
	}
	return s.Ticker
}

// ---------- Forex Factory ----------

// ForexFactoryWeek is this week's economic calendar from Forex Factory, kept an hour (the data design's
// lifetime: its file may be asked twice in five minutes at most). EconomicCalendar keeps today's route's copy.
func ForexFactoryWeek(ctx context.Context) ([]CalendarEvent, error) {
	if httpx.Offline {
		return []CalendarEvent{}, nil
	}
	return cached("forexfactory:week", time.Hour, func() ([]CalendarEvent, error) {
		var rows []CalendarEvent
		if err := getJSON(ctx, "https://nfs.faireconomy.media/ff_calendar_thisweek.json", nil, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	})
}

// IsIndia reports whether s is an NSE or BSE listing.
func IsIndia(s Symbol) bool { return isIndia(s) }

// KeySet reports whether provider id can be asked: a keyless one always, a keyed one when its key is set.
func KeySet(id string) bool {
	p := lookup(id)
	return p != nil && keyed(p)
}
