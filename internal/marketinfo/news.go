package marketinfo

import (
	"context"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"tradecraft/internal/httpx"
	"tradecraft/internal/market"
	"tradecraft/internal/providers"
)

// NewsItem is one headline. Crypto headlines have no Ago.
type NewsItem struct {
	Title   any    `json:"title,omitempty"`
	URL     string `json:"url"`
	Source  any    `json:"source,omitempty"`
	Time    *Num   `json:"time"` // ms since the epoch, null when the date can't be read
	Ago     any    `json:"ago,omitempty"`
	Summary any    `json:"summary"`
}

// News is GET /api/news: headlines and a line saying where they came from.
type News struct {
	Items []NewsItem `json:"items"`
	Note  string     `json:"note"`
}

var coinNames = map[string][]string{
	"BTC":  {"bitcoin", "btc"},
	"ETH":  {"ethereum", "ether", "eth"},
	"SOL":  {"solana", "sol"},
	"XRP":  {"xrp", "ripple"},
	"BNB":  {"bnb", "binance coin"},
	"DOGE": {"dogecoin", "doge"},
	"ADA":  {"cardano", "ada"},
	"AVAX": {"avalanche", "avax"},
	"LINK": {"chainlink", "link"},
	"DOT":  {"polkadot"},
	"LTC":  {"litecoin", "ltc"},
	"TRX":  {"tron", "trx"},
	"TON":  {"toncoin", "ton"},
	"SHIB": {"shiba inu", "shib"},
	"PEPE": {"pepe"},
	"SUI":  {"sui"},
	"NEAR": {"near protocol", "near"},
	"ZEC":  {"zcash", "zec"},
}

var (
	cdataRe   = regexp.MustCompile(`<!\[CDATA\[|\]\]>`)
	aposRe    = regexp.MustCompile(`&#0?39;|&apos;`)
	tagRe     = regexp.MustCompile(`<[^>]+>`)
	itemRe    = regexp.MustCompile(`<item>([\s\S]*?)</item>`)
	rssTagRes = map[string]*regexp.Regexp{}
)

func init() {
	for _, tag := range []string{"title", "link", "pubDate", "description"} {
		rssTagRes[tag] = regexp.MustCompile(`<` + tag + `[^>]*>([\s\S]*?)</` + tag + `>`)
	}
}

// decode strips CDATA markers, decodes the five common entities (others stay as written)
// and drops tags, as the Node app's regex-based reader does.
func decode(s string) string {
	s = cdataRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = aposRe.ReplaceAllString(s, "'")
	s = tagRe.ReplaceAllString(s, "")
	return trim(s)
}

// ParseRSS reads the <item>s of an RSS feed. It mirrors the Node app's regular expressions
// rather than using an XML parser, so entities other than the five common ones (&#8217;)
// stay as written, exactly as the Node app shows them.
func ParseRSS(xml, source string) []NewsItem {
	items := []NewsItem{}
	for _, m := range itemRe.FindAllStringSubmatch(xml, -1) {
		block := m[1]
		pick := func(tag string) string {
			if mm := rssTagRes[tag].FindStringSubmatch(block); mm != nil {
				return decode(mm[1])
			}
			return ""
		}
		title := pick("title")
		if title == "" {
			continue
		}
		items = append(items, NewsItem{
			Title:   title,
			URL:     pick("link"),
			Source:  source,
			Time:    dateOrNull(pick("pubDate")),
			Summary: sliceUTF16(pick("description"), 280),
		})
	}
	return items
}

// dateOrNull is Date.parse(s) || null.
func dateOrNull(s string) *Num {
	t := DateParse(s)
	if math.IsNaN(t) || t == 0 {
		return nil
	}
	return numPtr(t)
}

func fetchFeed(ctx context.Context, f Feed) []NewsItem {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return []NewsItem{}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 QuantTerminal")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "*")
	res, err := httpx.Client.Do(req)
	if err != nil {
		return []NewsItem{}
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return []NewsItem{}
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return []NewsItem{}
	}
	return ParseRSS(validUTF8(b), f.Name)
}

// cryptoNews is the latest headlines of every crypto feed, newest first.
func cryptoNews(ctx context.Context) []NewsItem {
	all, _ := cached("news:crypto", 10*time.Minute, func() ([]NewsItem, error) {
		lists := make([][]NewsItem, len(CryptoFeeds))
		var wg sync.WaitGroup
		for i, f := range CryptoFeeds {
			wg.Go(func() { lists[i] = fetchFeed(ctx, f) })
		}
		wg.Wait()
		all := []NewsItem{}
		for _, l := range lists {
			all = append(all, l...)
		}
		at := func(n NewsItem) float64 {
			if n.Time == nil {
				return 0
			}
			return float64(*n.Time)
		}
		sort.SliceStable(all, func(i, j int) bool { return at(all[j])-at(all[i]) < 0 })
		return all, nil
	})
	return all
}

// coinBase is the coin a crypto pair's headlines are about: BTC-USD, BTCUSDT.P, XBTUSD -> BTC.
func coinBase(ticker string) string {
	base := strings.ReplaceAll(strings.TrimSuffix(ticker, ".P"), "-", "") // .replace(/-|\.P$/g, "")
	// The leftmost match of (USDT|USDC|FDUSD|USD|BTC|ETH|EUR)$ is the longest suffix.
	best := ""
	for _, q := range []string{"USDT", "USDC", "FDUSD", "USD", "BTC", "ETH", "EUR"} {
		if strings.HasSuffix(base, q) && len(q) > len(best) {
			best = q
		}
	}
	base = strings.TrimSuffix(base, best)
	if base == "XBT" {
		base = "BTC"
	}
	if base == "" {
		base = "BTC"
	}
	return base
}

// lowerASCII lowercases A-Z only: what a case-insensitive JavaScript regex without the u flag
// equates for an ASCII pattern.
func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 32
		}
		return r
	}, s)
}

// coinHeadlines is the headlines of all that mention the coin, by name or ticker, as whole words.
func coinHeadlines(all []NewsItem, base string) []NewsItem {
	words, ok := coinNames[base]
	if !ok {
		words = []string{strings.ToLower(base)}
	}
	quoted := make([]string, len(words))
	for i, w := range words {
		quoted[i] = regexp.QuoteMeta(lowerASCII(w))
	}
	re := regexp.MustCompile(`\b(` + strings.Join(quoted, "|") + `)\b`)
	hits := []NewsItem{}
	for _, n := range all {
		if re.MatchString(lowerASCII(toString(n.Title) + " " + toString(n.Summary))) {
			hits = append(hits, n)
		}
	}
	return hits
}

// GetNews is the headlines for a symbol: crypto headlines mentioning the coin (or the latest
// crypto headlines when few do), Nasdaq's headlines for a US stock or fund, and nothing for
// other markets.
func GetNews(ctx context.Context, symbol string) (News, error) {
	if offline() {
		return News{Items: []NewsItem{}, Note: ""}, nil
	}
	ctx = context.WithoutCancel(ctx)
	sym, err := providers.Resolve(ctx, symbol)
	if err != nil {
		return News{}, err
	}
	switch sym.Exchange {
	case "BINANCE", "COINBASE", "KRAKEN", "BYBIT", "BLOFIN":
		base := coinBase(sym.Ticker)
		all := cryptoNews(ctx)
		hits := coinHeadlines(all, base)
		if len(hits) >= 3 {
			return News{Items: hits[:min(30, len(hits))], Note: "Headlines mentioning " + base}, nil
		}
		return News{
			Items: append([]NewsItem{}, all[:min(30, len(all))]...),
			Note:  "Few headlines mention " + base + " right now, so these are the latest crypto headlines",
		}, nil
	case "US":
		items, err := cached("news:"+sym.Ticker, 10*time.Minute, func() ([]NewsItem, error) {
			return usNews(ctx, sym.Ticker)
		})
		if err != nil {
			return News{}, err
		}
		note := "No headlines found for " + sym.Ticker
		if len(items) > 0 {
			note = "Headlines for " + sym.Ticker + " from Nasdaq"
		}
		return News{Items: items, Note: note}, nil
	}
	return News{Items: []NewsItem{}, Note: "Headlines are available for crypto and US stocks."}, nil
}

// usNews asks Nasdaq for a ticker's headlines as a stock, then an ETF, then an index.
func usNews(ctx context.Context, ticker string) ([]NewsItem, error) {
	for _, cls := range []string{"stocks", "etf", "index"} {
		q := encodeURIComponent(strings.ToLower(ticker) + "|" + cls)
		j, err := getJSON(ctx, NasdaqAPI+"/api/news/topic/articlebysymbol?q="+q+"&offset=0&limit=30&fallback=true", providers.NQ)
		if err != nil {
			j = Null
		}
		rows := or(opt(j, "data", "rows"), []any{})
		arr, isArr := rows.([]any)
		if !isArr {
			if truthy(opt(rows, "length")) {
				return nil, errString("rows.map is not a function")
			}
			continue
		}
		if len(arr) == 0 {
			continue
		}
		// For a symbol it has no news for, Nasdaq answers its latest headlines of any company (fallback=false
		// changes nothing, measured 2026-12-21), so only rows that tag the ticker are the symbol's. A class
		// with none of its own goes on to the next.
		arr = slices.DeleteFunc(slices.Clone(arr), func(r any) bool { return !tagsTicker(r, ticker, cls) })
		if len(arr) == 0 {
			continue
		}
		return rowsOf(arr, func(r any) (NewsItem, error) {
			f, err := fields(r, "title", "url", "publisher", "created", "ago", "description")
			if err != nil {
				return NewsItem{}, err
			}
			var url string
			switch u := f[1].(type) {
			case string:
				url = u
				if !strings.HasPrefix(u, "http") {
					url = "https://www.nasdaq.com" + u
				}
			case nil, nullT:
				url = "https://www.nasdaq.com" + toString(u)
			default:
				return NewsItem{}, errString("r.url?.startsWith is not a function")
			}
			return NewsItem{
				Title:   f[0],
				URL:     url,
				Source:  f[2],
				Time:    dateOrNull(toString(f[3])),
				Ago:     f[4],
				Summary: or(f[5], ""),
			}, nil
		})
	}
	return []NewsItem{}, nil
}

// tagsTicker is whether a Nasdaq headline row names ticker in class cls among the symbols it is about: related_symbols is
// an array like ["nvda|stocks","aapl|stocks"] (a comma-joined string is read the same). A row that names none
// is no one's. The whole tag counts: the generic rows of a stocks query for an ETF include market wraps that
// tag "spy|etf", and stopping at those would keep the ETF from its own class.
func tagsTicker(row any, ticker, cls string) bool {
	var tags []string
	switch rs := opt(row, "related_symbols").(type) {
	case string:
		tags = strings.Split(rs, ",")
	case []any:
		for _, t := range rs {
			if s, ok := t.(string); ok {
				tags = append(tags, s)
			}
		}
	}
	for _, t := range tags {
		if strings.EqualFold(strings.TrimSpace(t), ticker+"|"+cls) {
			return true
		}
	}
	return false
}

// encodeURIComponent escapes s as JavaScript's encodeURIComponent does.
func encodeURIComponent(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-_.!~*'()", c) >= 0 {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&15])
	}
	return b.String()
}

// ---------- the panels' news (market.Source) ----------

// News is headlines, the newest first: a symbol's from its class's chain (crypto from the publishers' feeds; US
// stocks Finnhub's company news with its key, then Alpaca's with its key, then Nasdaq's; forex and futures
// Finnhub's market news), or a category's ("general", "forex", "merger", "crypto").
func (l *Local) News(ctx context.Context, q market.NewsQuery) (market.NewsPage, error) {
	ctx = panel(ctx, providers.PriorityScreener)
	var page market.NewsPage
	if q.Symbol == "" {
		page = categoryNews(ctx, q.Category)
	} else {
		sym, class, err := resolve(ctx, q.Symbol)
		if err != nil {
			return market.NewsPage{}, err
		}
		page = symbolNews(ctx, sym, class, l.now())
	}
	limit := q.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	items := make([]market.NewsItem, 0, min(limit, len(page.Items)))
	for _, n := range page.Items {
		if len(items) < limit && (q.Before.IsZero() || n.Time.Before(q.Before)) {
			items = append(items, n)
		}
	}
	page.Items = items
	if len(items) == 0 && page.Missing == nil {
		page.Missing = &market.Missing{What: "Headlines", Why: "There are no headlines for this right now."}
	}
	return page, nil
}

// symbolNews is sym's headlines from its class's chain.
func symbolNews(ctx context.Context, sym providers.Symbol, class providers.AssetClass, now time.Time) market.NewsPage {
	t := sym.Ticker
	switch {
	case providers.KindOf(sym.ID) == "crypto":
		// Only what mentions the coin: the classic page's "latest crypto headlines instead" would be other coins'.
		if offline() {
			return market.NewsPage{}
		}
		return market.NewsPage{Items: fromFeed(coinHeadlines(cryptoNews(shared(ctx)), coinBase(t))), Fresh: providers.FreshnessOf("rss", providers.Crypto, providers.News)}
	case class == providers.USStock:
		return newsPage(class, ask(ctx, chainOf(class, providers.News, true), map[string]func(context.Context) ([]market.NewsItem, error){
			"finnhub": func(ctx context.Context) ([]market.NewsItem, error) {
				return refCached(ctx, "finnhub", "news:"+t, newsAge, func(ctx context.Context) ([]market.NewsItem, error) {
					return providers.FinnhubNews(ctx, t, now.AddDate(0, 0, -14), now)
				})
			},
			"alpaca": func(ctx context.Context) ([]market.NewsItem, error) {
				return refCached(ctx, "alpaca", "news:"+t, newsAge, func(ctx context.Context) ([]market.NewsItem, error) { return providers.AlpacaNews(ctx, t, 50) })
			},
			"nasdaq": func(ctx context.Context) ([]market.NewsItem, error) {
				return refCached(ctx, "nasdaq", "news:"+t, newsAge, func(ctx context.Context) ([]market.NewsItem, error) {
					items, err := usNews(ctx, t)
					return fromFeed(items), err
				})
			},
		}, noItems), "Headlines for "+t, "No source has headlines for "+t+" right now.")
	case class == providers.INStock:
		ex := "NSE"
		if sym.Exchange == "BSE" || strings.HasSuffix(t, ".BO") {
			ex = "BSE"
		}
		return market.NewsPage{Missing: &market.Missing{What: "News for " + ex + " stocks", Why: "No free source has news for Indian stocks yet."}}
	case class == providers.Forex, class == providers.CMEFutures:
		return marketNews(ctx, class, "forex")
	}
	return market.NewsPage{Missing: &market.Missing{What: "News for " + sym.ID, Why: "No source of this program has news for these symbols."}}
}

// categoryNews is a category's latest headlines.
func categoryNews(ctx context.Context, category string) market.NewsPage {
	switch category {
	case "crypto":
		return market.NewsPage{Items: fromFeed(cryptoNews(shared(ctx))), Fresh: providers.FreshnessOf("rss", providers.Crypto, providers.News)}
	case "", "general", "merger":
		return marketNews(ctx, providers.CMEFutures, cmpOr(category, "general"))
	case "forex":
		return marketNews(ctx, providers.Forex, "forex")
	}
	return market.NewsPage{Missing: &market.Missing{What: "News of " + category, Why: "There is no such category: general, forex, merger and crypto are."}}
}

// marketNews is Finnhub's market news of category, the only source of forex and futures news.
func marketNews(ctx context.Context, class providers.AssetClass, category string) market.NewsPage {
	return newsPage(class, ask(ctx, chainOf(class, providers.News, true), map[string]func(context.Context) ([]market.NewsItem, error){
		"finnhub": func(ctx context.Context) ([]market.NewsItem, error) {
			return refCached(ctx, "finnhub", "market-news:"+category, newsAge, func(ctx context.Context) ([]market.NewsItem, error) {
				return providers.FinnhubMarketNews(ctx, category)
			})
		},
	}, noItems), "Market news", "Only Finnhub has market news, and it needs a free key.")
}

// newsPage is what a news chain answered as a page, or what is missing.
func newsPage(class providers.AssetClass, got served[[]market.NewsItem], what, why string) market.NewsPage {
	if got.by == "" {
		return market.NewsPage{Missing: got.missing(what, why, "finnhub")}
	}
	return market.NewsPage{Items: got.value, Fresh: providers.FreshnessOf(got.by, class, providers.News)}
}

func noItems(items []market.NewsItem) bool { return len(items) == 0 }

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// fromFeed is the headlines of today's /api/news as the panels' items.
func fromFeed(items []NewsItem) []market.NewsItem {
	out := make([]market.NewsItem, 0, len(items))
	for _, n := range items {
		item := market.NewsItem{Title: toString(or(n.Title, "")), Summary: toString(or(n.Summary, "")), Source: toString(or(n.Source, "")), URL: n.URL}
		if n.Time != nil {
			item.Time = time.UnixMilli(int64(*n.Time)).UTC()
		}
		if item.Title != "" {
			out = append(out, item)
		}
	}
	return out
}
