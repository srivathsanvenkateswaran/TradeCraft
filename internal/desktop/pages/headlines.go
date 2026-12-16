package pages

import (
	"image"
	"net/url"
	"strconv"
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
