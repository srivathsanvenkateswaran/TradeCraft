package pages

import (
	"image"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
)

// Headlines, as News Flow lists them and the watchlist's details show them. TradeCraft shows a headline, its
// provider and its time, and a click opens the publisher's page (overview, decision 19): no story is fetched
// or kept.

// HeadlineRowHeight is a row of News Flow, in dp (measurements 32.11: 68 with a headline of one line).
const HeadlineRowHeight = 68

// WebURL is u when it is an absolute http or https URL with a host and no user, and "" otherwise: a
// headline's link comes from a feed, and only a web page is opened from it.
func WebURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || p.User != nil {
		return ""
	}
	return p.String()
}

// OpenHeadline opens the publisher's page of it with open, a page's Env.OpenURL or the shell's, and reports
// whether it did: not for a link that isn't a web page's.
func OpenHeadline(open func(url string), it market.NewsItem) bool {
	u := WebURL(it.URL)
	if u == "" || open == nil {
		return false
	}
	open(u)
	return true
}

// HeadlineAge is how old a headline is, as TradingView writes it (P): "just now", "13 minutes ago", "2 hours
// ago", "3 days ago", "1 day ago".
func HeadlineAge(d time.Duration) string {
	n, unit := int(d/(24*time.Hour)), "day"
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		n, unit = int(d/time.Minute), "minute"
	case d < 24*time.Hour:
		n, unit = int(d/time.Hour), "hour"
	}
	if n != 1 {
		unit += "s"
	}
	return strconv.Itoa(n) + " " + unit + " ago"
}

// HeadlineMeta is the line over a headline: how old it is and its provider (32.11), either alone when the
// other isn't known.
func HeadlineMeta(it market.NewsItem, now time.Time) string {
	if it.Time.IsZero() {
		return it.Source
	}
	age := HeadlineAge(now.Sub(it.Time))
	if it.Source == "" {
		return age
	}
	return age + " · " + it.Source
}

// HeadlineRow draws it at the origin, as wide as the constraints' Max and HeadlineRowHeight high: the time
// and the provider 14/18 muted over the headline 14/18 at 500 (32.11), each on one line and cut off at the
// row's width. TradingView's logos before the time are its providers', and are left out. The row's fill and
// its click are its list's.
func HeadlineRow(gtx layout.Context, th *kit.Theme, it market.NewsItem, now time.Time) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(HeadlineRowHeight))
	line := gtx.Dp(22)
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(size.X, line)}
	t := op.Offset(image.Pt(0, (size.Y-2*line)/2)).Push(gtx.Ops)
	th.Label(lg, HeadlineMeta(it, now), kit.Roomy, th.Muted)
	t.Pop()
	medium := *th
	medium.Font.Weight = font.Medium
	t = op.Offset(image.Pt(0, (size.Y-2*line)/2+line)).Push(gtx.Ops)
	medium.Label(lg, it.Title, kit.Roomy, th.Text)
	t.Pop()
	return layout.Dimensions{Size: size}
}

// Slug is two parts of a symbol's name as one part of a page's address, in the letters and digits the server
// takes for one (internal/webapp): "NASDAQ-AAPL". Any other character is "_" and its code in two hex digits
// (P: tradingview.com writes NYSE-BRK.B, which TradeCraft's server doesn't serve as a page).
func Slug(prefix, ticker string) string {
	const hex = "0123456789ABCDEF"
	b := make([]byte, 0, len(prefix)+len(ticker)+1)
	for i, part := range [2]string{prefix, ticker} {
		if i == 1 {
			b = append(b, '-')
		}
		for j := 0; j < len(part); j++ {
			if c := part[j]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
				b = append(b, c)
			} else {
				b = append(b, '_', hex[c>>4], hex[c&15])
			}
		}
	}
	return string(b)
}

// symbolMarks is the characters other than letters and digits that a symbol's id has: "BRK.B", "ES1!",
// "M&M", "^GSPC", "ES=F". An address's code for anything else (a "/", a ":", a space, a control character)
// names no symbol.
const symbolMarks = ".!&-_^=+$"

// Unslug is the two parts a Slug was made of, of a symbol's characters only (symbolMarks).
func Unslug(slug string) (prefix, ticker string, ok bool) {
	var parts [2][]byte
	n := 0
	for i := 0; i < len(slug); i++ {
		c := slug[i]
		switch {
		case c == '-' && n == 0:
			n = 1
			continue
		case c == '_':
			if i+2 >= len(slug) {
				return "", "", false
			}
			v, err := strconv.ParseUint(slug[i+1:i+3], 16, 8)
			if err != nil {
				return "", "", false
			}
			c = byte(v)
			i += 2
			if !strings.ContainsRune(symbolMarks, rune(c)) { // what a Slug writes as a code is one of these
				return "", "", false
			}
		case !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'):
			return "", "", false
		}
		parts[n] = append(parts[n], c)
	}
	return string(parts[0]), string(parts[1]), n == 1 && len(parts[1]) > 0
}

// SymbolSlug is a symbol's id as a part of an address, "US-AAPL" for US:AAPL, and SlugSymbol the id again.
func SymbolSlug(symbol string) string {
	if i := strings.IndexByte(symbol, ':'); i >= 0 {
		return Slug(symbol[:i], symbol[i+1:])
	}
	return Slug("", symbol)
}

func SlugSymbol(slug string) (string, bool) {
	prefix, ticker, ok := Unslug(slug)
	if ok && prefix != "" {
		ticker = prefix + ":" + ticker
	}
	return ticker, ok
}
