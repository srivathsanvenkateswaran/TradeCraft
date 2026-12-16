package shell

import (
	"image"
	"net/url"
	"strconv"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
)

// The headlines of the details (measurements 32.8): under the key stats, a "News" title and a row for each
// headline, its title over its source and how old it is. A click on a row opens the publisher's page in the
// system's browser (overview, decision 19): TradingView opens its own News view, whose stories TradeCraft
// doesn't have. "More news" under them opens News Flow (PR 15), where TradingView opens that view.
//
// headlineRows makes the rows, and News Flow's page lays out the same.

// headlineRow is a headline as a row shows it: the title, "Reuters · 2 hours ago", and where a click goes.
type headlineRow struct {
	Title, Meta, URL string
}

// The rows' lengths in dp (P: TradingView's News view has rows of 69 with 14px text; the details' card is
// smaller).
const (
	headlineTitle = 18 // a title's line
	headlineMeta  = 16 // the source's line
	headlineGap   = 8  // between two rows
	headlineMore  = 21 // "More news" (32.8: "More …" buttons are 21 high, 12px/17px, centred)
)

// headlineRows is items as rows, their age counted from the shell's clock.
func (s *Shell) headlineRows(items []market.NewsItem) []headlineRow {
	now := s.cfg.Now()
	rows := make([]headlineRow, 0, len(items))
	for _, it := range items {
		meta := it.Source
		if !it.Time.IsZero() {
			if meta != "" {
				meta += " · "
			}
			meta += headlineAge(now.Sub(it.Time))
		}
		rows = append(rows, headlineRow{Title: it.Title, Meta: meta, URL: WebURL(it.URL)})
	}
	return rows
}

// WebURL is u when it is an absolute http or https URL with a host and no user, and "" otherwise: a
// headline's link comes from a feed, and only a web page is opened from it.
func WebURL(u string) string {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || p.User != nil {
		return ""
	}
	return p.String()
}

// headlineAge is how old a headline is, as TradingView writes it (P): "just now", "13 minutes ago", "2 hours
// ago", "3 days ago", "1 day ago".
func headlineAge(d time.Duration) string {
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit + " ago"
		}
		return strconv.Itoa(n) + " " + unit + "s ago"
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute")
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour")
	}
	return plural(int(d/(24*time.Hour)), "day")
}

// layoutHeadlines draws the headlines' part of the column at y, width px wide, and returns its height: the
// title, the rows, More news; or what is missing and why.
func (s *Shell) layoutHeadlines(gtx layout.Context, y, width int) int {
	p, th := &s.watchlist.details, s.th
	dp := gtx.Dp
	x, top := dp(detailsPad), y
	y += s.detailsLine(gtx, x, y, "News", kit.Emphasis, th.Text, 17).Y + dp(headlineGap)
	switch {
	case p.news.Missing != nil && len(p.rows) == 0:
		return y - top + s.detailsMissing(gtx, y, width, *p.news.Missing)
	case p.newsErr != nil:
		return y - top + s.detailsMissing(gtx, y, width, market.Missing{What: "News", Why: p.newsErr.Error()})
	case !p.hasNews:
		return y - top + s.detailsLine(gtx, x, y, "Loading…", kit.Body, th.Muted, 18).Y
	case len(p.rows) == 0:
		return y - top + s.detailsLine(gtx, x, y, "No headlines for "+ticker(p.symbol)+" yet.", kit.Body, th.Muted, 18).Y
	}
	for len(p.headlines) < len(p.rows) {
		p.headlines = append(p.headlines, kit.Area{})
	}
	for i, r := range p.rows {
		a := &p.headlines[i]
		a.Label = r.Title
		start := y
		m := op.Record(gtx.Ops)
		h := s.detailsLine(gtx, x, y, r.Title, kit.Emphasis, th.Text, headlineTitle).Y
		h += s.detailsLine(gtx, x, y+h, r.Meta, kit.Small, th.Muted, headlineMeta).Y
		call := m.Stop()
		box := image.Rect(dp(detailsPad)/2, start-dp(4), width-dp(detailsPad)/2, start+h+dp(4))
		if a.Hovered() {
			kit.Fill(gtx, box, dp(6), th.Hover)
		}
		call.Add(gtx.Ops)
		t := op.Offset(box.Min).Push(gtx.Ops)
		a.Layout(gtx, th, box.Size(), 6)
		t.Pop()
		y += h + dp(headlineGap)
	}
	// More news, in the middle.
	a := &p.more
	a.Label = detailsMoreNews
	mw := th.Measure(gtx, detailsMoreNews, kit.Small).X + dp(16)
	box := image.Rect((width-mw)/2, y, (width+mw)/2, y+dp(headlineMore))
	if a.Hovered() {
		kit.Fill(gtx, box, dp(4), th.Hover)
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	s.detailsBig(lgtx, box.Min.X+dp(8), y, detailsMoreNews, unit.Sp(12), th.SmallWeight, th.Accent, headlineMore)
	t := op.Offset(box.Min).Push(gtx.Ops)
	cl := clip.Rect{Max: box.Size()}.Push(gtx.Ops)
	a.Layout(gtx, th, box.Size(), 4)
	cl.Pop()
	t.Pop()
	return y + dp(headlineMore) - top
}
