package shell

import (
	"context"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/loader"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/desktop/theme"
	"tradecraft/internal/market"
)

// The Calendars panel (measurements 32.6): the rail's Calendars button opens the overlay panel with pills
// Economic, Earnings, Dividends and IPO, a toolbar with Today, the week's arrows, the week and the filters'
// button, and the week's rows under their days. Times are in the active chart's zone. A row with a symbol
// shows it on the active chart and leaves the panel open, as a screener's row does (32.5).
//
// The panel is each tab's own. It asks for a week when it is first shown, when the week, the calendar or a
// filter changes, and again when what it shows is an hour old; a hidden tab asks nothing.
//
// Beside tradingview.com (each also in measurements 45): a country is its code, not a flag; the filters' menu has what a source can narrow (Only high
// importance, Countries with G20 or all, and for earnings and dividends our Watchlist only), not Primary
// listing or Categories; the date picker, "Coming soon", the earnings' buttons and the IPO top lists aren't
// built; columns no source fills (dividend yield, and market cap and the time of day where the source has
// neither) aren't shown. When a report is due is a Time column of words ("Before open", "After close") where
// tradingview.com has an icon (P). Like the screener's, the panel covers the window's right half with the rail, as measured (32.4).

const (
	calendarsID   = "calendars"
	calendarsName = "Calendars" // the rail's button (6.3)
	// calAge is how old a calendar on screen may be before it is asked for again: the reference cache's
	// lifetime for calendars.
	calAge = time.Hour
)

// The panel's lengths in dp: 32.6 where measured, (P) where not.
const (
	calPad      = 20 // the body's sides (P)
	calGap      = 12 // between the pills, the toolbar and the rows (P)
	calEconRow  = 62 // an economic row (32.6)
	calTableRow = 41 // a row of the other calendars (32.6)
	calDayHeadH = 40 // a day's head (32.6)
	calTimeCol  = 79 // the economic row's time column (32.6)
	calBadge    = 22 // the next event's badge: 22 high, radius 6, white on #f23645 (32.6)
	calMark     = 18 // the importance mark (32.6)
	calTitles   = 40 // the columns' titles over a table, room for two lines (P)
	calSymbol   = 80 // the symbol's column at least (P)
)

// calHigh is a high importance mark's colour, calNext the next event's badge's, and the day heads' fills
// (32.6: #f9f9f9 / #131313).
var (
	calHigh      = theme.Hex("#2962ff")
	calNext      = theme.Hex("#f23645")
	calHeadLight = theme.Hex("#f9f9f9")
	calHeadDark  = theme.Hex("#131313")
)

var (
	calKinds = [...]market.CalendarKind{market.EconomicCalendar, market.EarningsCalendar, market.DividendCalendar, market.IPOCalendar}
	// calG20 is the countries the economic calendar starts with (32.6), as the calendar's rows name them.
	calG20 = []string{"AR", "AU", "BR", "CA", "CN", "FR", "DE", "IN", "ID", "IT", "JP", "KR", "MX", "RU", "SA", "ZA", "TR", "GB", "US", "EU"}
)

// calFilter is one of the menu's switches.
type calFilter uint8

const (
	calOnlyHigh calFilter = iota + 1
	calMine               // Watchlist only: today's browser's "mine" switch, as TradingView's watchlist filter (P)
)

// calDay is the rows of one day, from row first.
type calDay struct {
	date        time.Time // the day, at midnight UTC
	first, rows int
}

// calendarsPage is the panel's state.
type calendarsPage struct {
	tabs                       pages.Pills
	today, prev, next2, filter kit.Button
	menu                       kit.Menu
	acts                       []calFilter // the menu's rows' switches, 0 for a row that isn't one
	list                       kit.List
	note                       kit.Button // the link to the key under what is missing

	week    time.Time // the shown week's Monday at midnight UTC; zero is the clock's week
	high    bool      // Only high importance
	all     bool      // every country, not the G20
	mine    bool      // Watchlist only
	loads   loader.Loader[market.CalendarPage]
	asked   string // what the rows on screen, or under way, were asked with
	askedAt time.Time
	has     bool // the answer came
	rows    []market.CalendarRow
	lacks   *market.Missing
	days    []calDay
	zone    *time.Location // the zone the days were made in
	next    int            // the next timed event's row, -1 for none
	revenue bool           // a row has a revenue figure
	hours   bool           // a row says when in the day it reports
	caps    bool           // a row has a market cap
	// under is whether a table's names are under their tickers, because one doesn't fit beside its ticker in
	// the symbol's column, and underFor what that was worked out for: the rows, the column's width in px and
	// the text's scale.
	under    bool
	underFor calUnderKey
}

// calUnderKey is what calendarsPage.under was worked out for.
type calUnderKey struct {
	rows  *market.CalendarRow
	n     int
	width int
	scale float32
}

func init() {
	addRailPage(railPage{
		ID: calendarsID, Name: calendarsName, Order: 80, Overlay: true,
		Icon:   func(gtx layout.Context, c color.NRGBA) { icons.RailCalendars.Draw(gtx, railIcon, c) },
		Shown:  (*Shell).hasMarket,
		Layout: (*Shell).layoutCalendars,
		Hidden: func(s *Shell, hidden bool) {
			if !hidden {
				s.cfg.Wake() // the frame that shows it asks for a calendar that got old
			}
		},
	})
}

// calZone is the zone the calendars' times are in: the active chart's, UTC or the clock's own.
func (s *Shell) calZone() *time.Location {
	if s.cur().shown.UTC {
		return time.UTC
	}
	return s.cfg.Now().Location()
}

// kind is the calendar the selected pill shows.
func (c *calendarsPage) kind() market.CalendarKind {
	return calKinds[min(c.tabs.Selected, len(calKinds)-1)]
}

// monday is the shown week's Monday as a date, at midnight UTC.
func (c *calendarsPage) monday(now time.Time) time.Time {
	if !c.week.IsZero() {
		return c.week
	}
	y, m, d := now.Date()
	return time.Date(y, m, d-int(now.Weekday()+6)%7, 0, 0, 0, 0, time.UTC)
}

// calRange is a week as the toolbar writes it: "Dec 7 — 13", "Dec 29 — Jan 4".
func calRange(monday time.Time) string {
	end := monday.AddDate(0, 0, 6)
	if end.Month() == monday.Month() {
		return monday.Format("Jan 2") + " — " + strconv.Itoa(end.Day())
	}
	return monday.Format("Jan 2") + " — " + end.Format("Jan 2")
}

// query is what the panel asks for now, and the key that names it. The key has the week as a date, so a
// change of zone asks nothing again.
func (c *calendarsPage) query(s *Shell) (market.CalendarQuery, string) {
	zone := s.calZone()
	mon := c.monday(s.cfg.Now().In(zone))
	from := time.Date(mon.Year(), mon.Month(), mon.Day(), 0, 0, 0, 0, zone)
	q := market.CalendarQuery{Kind: c.kind(), From: from, To: from.AddDate(0, 0, 7)}
	switch q.Kind {
	case market.EconomicCalendar:
		if c.high {
			q.MinImpact = 3
		}
		if !c.all {
			q.Countries = calG20
		}
	case market.EarningsCalendar, market.DividendCalendar:
		if c.mine {
			q.Symbols = pages.WatchSymbols(s.cfg.State.View)
		}
	}
	key := string(q.Kind) + "|" + mon.Format("2006-01-02") + "|" + strconv.Itoa(q.MinImpact) + "|" + strconv.Itoa(len(q.Countries)) + "|" + strings.Join(q.Symbols, ",")
	return q, key
}

// calToggle flips one of the menu's switches.
func (c *calendarsPage) calToggle(s *Shell, f calFilter) {
	switch f {
	case calOnlyHigh:
		c.high = !c.high
	case calMine:
		c.mine = !c.mine
	}
	s.cfg.Wake()
}

// calCountries picks every country, or the G20.
func (c *calendarsPage) calCountries(s *Shell, all bool) {
	c.all = all
	s.cfg.Wake()
}

// filters is how many filters of the shown calendar are set.
func (c *calendarsPage) filters() int {
	n := 0
	switch c.kind() {
	case market.EconomicCalendar:
		if c.high {
			n++
		}
		if c.all {
			n++
		}
	case market.EarningsCalendar, market.DividendCalendar:
		if c.mine {
			n++
		}
	}
	return n
}

// calMenuItems is the filters' menu for the shown calendar (32.6), and sets acts beside it: Only high
// importance, a line, Countries, a line and Timezone for the economic one; our Watchlist only for earnings
// and dividends; Timezone for all. Timezone says the chart's zone and opens its setting.
func (c *calendarsPage) calMenuItems(s *Shell) []kit.MenuItem {
	var items []kit.MenuItem
	c.acts = c.acts[:0]
	add := func(it kit.MenuItem, f calFilter) {
		items, c.acts = append(items, it), append(c.acts, f)
	}
	switch c.kind() {
	case market.EconomicCalendar:
		add(kit.MenuItem{Label: "Only high importance", Trailing: kit.TrailingSwitch, On: c.high}, calOnlyHigh)
		add(kit.MenuItem{}, 0)
		add(kit.MenuItem{Label: "Countries", Sub: []kit.MenuItem{{Label: "G20", Picked: !c.all}, {Label: "All countries", Picked: c.all}}}, 0)
		add(kit.MenuItem{}, 0)
	case market.EarningsCalendar, market.DividendCalendar:
		add(kit.MenuItem{Label: "Watchlist only", Trailing: kit.TrailingSwitch, On: c.mine}, calMine)
		add(kit.MenuItem{}, 0)
	}
	zone := "UTC"
	if z := s.calZone(); z != time.UTC {
		zone = s.cfg.Now().In(z).Format("UTC-07:00")
	}
	add(kit.MenuItem{Label: "Timezone", Detail: zone}, 0)
	return items
}

// calEvents reads the panel's clicks, before it is drawn.
func (s *Shell) calEvents(gtx layout.Context) {
	c := &s.newsOf().cal
	if c.tabs.Changed(gtx) {
		c.list.ScrollTo(0)
	}
	zone := s.calZone()
	if c.today.Clicked(gtx) {
		c.week = time.Time{}
	}
	for _, step := range [2]struct {
		b    *kit.Button
		days int
	}{{&c.prev, -7}, {&c.next2, 7}} {
		if step.b.Clicked(gtx) {
			c.week = c.monday(s.cfg.Now().In(zone)).AddDate(0, 0, step.days)
		}
	}
	if c.filter.Clicked(gtx) {
		if c.menu.IsOpen(&s.host) {
			c.menu.Close(&s.host)
		} else {
			c.menu.Items, c.menu.MinWidth = c.calMenuItems(s), 241
			c.menu.Open(&s.host, &c.filter)
		}
	}
	for {
		i, ok := c.menu.Toggled(gtx)
		if !ok {
			break
		}
		if i < len(c.acts) && c.acts[i] != 0 {
			c.calToggle(s, c.acts[i])
			c.menu.Items[i].On = !c.menu.Items[i].On
		}
	}
	if _, sub, ok := c.menu.SubPicked(gtx); ok {
		c.calCountries(s, sub == 1)
	}
	if i, ok := c.menu.Picked(gtx); ok && i == len(c.menu.Items)-1 {
		s.openSettingsOn("symbol") // where the chart's Timezone is
	}
	for {
		flat, ok := c.list.Clicked(gtx)
		if !ok {
			break
		}
		if sec, i := c.list.SectionOf(flat); sec >= 0 && sec < len(c.days) && i >= 0 && i < c.days[sec].rows {
			if sym := c.rows[c.days[sec].first+i].Symbol; sym != "" {
				s.ShowSymbol(sym)
			}
		}
	}
}

// calAsk asks for what the panel shows when it hasn't it, or has had it for calAge, and takes an answer.
func (s *Shell) calAsk() {
	c := &s.newsOf().cal
	c.loads.Wake = s.cfg.Wake
	if r, ok := c.loads.Take(); ok {
		c.has, c.rows, c.lacks = true, r.Val.Rows, r.Val.Missing
		if r.Err != nil {
			c.rows, c.lacks = nil, &market.Missing{What: "The calendar", Why: r.Err.Error()}
		}
		c.zone = nil
	}
	if s.Hidden() || s.cfg.Market == nil {
		return
	}
	q, key := c.query(s)
	now := s.cfg.Now()
	if key == c.asked && (c.loads.Busy() || now.Sub(c.askedAt) < calAge) {
		return
	}
	if key != c.asked {
		c.has, c.rows, c.lacks, c.zone = false, nil, nil, nil
	}
	c.asked, c.askedAt = key, now
	src := s.cfg.Market
	c.loads.Start(key, func(ctx context.Context) (market.CalendarPage, error) { return src.Calendar(ctx, q) })
}

// group makes the rows' days in zone, and finds the next event and whether a row has revenue.
func (c *calendarsPage) group(zone *time.Location, now time.Time) {
	c.zone, c.days, c.next, c.revenue, c.hours, c.caps = zone, c.days[:0], -1, false, false, false
	for i, r := range c.rows {
		t := r.Time.In(zone)
		if r.AllDay {
			t = r.Time.UTC()
		}
		date := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
		if n := len(c.days); n == 0 || !c.days[n-1].date.Equal(date) {
			c.days = append(c.days, calDay{date: date, first: i})
		}
		c.days[len(c.days)-1].rows++
		if c.next < 0 && !r.AllDay && r.Time.After(now) {
			c.next = i
		}
		c.revenue = c.revenue || r.RevenueEstimate != nil || r.RevenueActual != nil
		c.hours = c.hours || r.Hour != ""
		c.caps = c.caps || r.MarketCap != nil
	}
}

// calImpactName is an importance mark's name (32.6), and calImpactColour its filled bars' colour.
func calImpactName(impact int) string {
	switch impact {
	case 3:
		return "High importance"
	case 2:
		return "Medium importance"
	}
	return "Low importance"
}

func calImpactColour(th *kit.Theme, impact int) color.NRGBA {
	if impact >= 3 {
		return calHigh
	}
	return th.Text
}

// calText draws s at x, y and returns its width.
func calText(gtx layout.Context, th *kit.Theme, x, y int, s string, st kit.TextStyle, col color.NRGBA) int {
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(0, gtx.Constraints.Max.X-x), gtx.Constraints.Max.Y)}
	return th.Label(gtx, s, st, col).Size.X
}

// calCol is a column of a table calendar: its title and a row's text in it, strong for the figure that counts.
type calCol struct {
	title string
	text  func(r *market.CalendarRow) (text string, col color.NRGBA, strong bool)
}

// calNumber is a figure with two decimals at least, "—" for none.
func calNumber(v *float64, money bool) string {
	switch {
	case v == nil:
		return "—"
	case money:
		return pages.Money(*v)
	}
	s := strconv.FormatFloat(*v, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i < 0 || len(s)-i-1 < 2 {
		s = strconv.FormatFloat(*v, 'f', 2, 64)
	}
	return detailsMinus(s)
}

// calHours is the Time column's words for when a company reports, a dash where the source doesn't say.
var calHours = map[market.ReportHour]string{"": "—", market.BeforeOpen: "Before open", market.AfterClose: "After close"}

// calDate is a day as the dividends' columns write it, "—" for none.
func calDate(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.UTC().Format("Jan 2, 2006")
}

// cols is the shown calendar's columns after the symbol's: only those a source fills.
func (c *calendarsPage) cols(th *kit.Theme) []calCol {
	plain := func(f func(r *market.CalendarRow) string) func(r *market.CalendarRow) (string, color.NRGBA, bool) {
		return func(r *market.CalendarRow) (string, color.NRGBA, bool) { return f(r), th.Text, false }
	}
	switch c.kind() {
	case market.EarningsCalendar:
		// The surprise of a figure over its estimate in percent, in the up or the down colour.
		surprise := func(actual, estimate func(r *market.CalendarRow) *float64) func(r *market.CalendarRow) (string, color.NRGBA, bool) {
			return func(r *market.CalendarRow) (string, color.NRGBA, bool) {
				a, e := actual(r), estimate(r)
				if !evKnown(a) || !evKnown(e) || *e == 0 {
					return "—", th.Text, false
				}
				text, dir := pages.Percent((*a - *e) / math.Abs(*e) * 100)
				col := th.Text
				switch dir {
				case 1:
					col = th.Up
				case -1:
					col = th.Down
				}
				return text, col, false
			}
		}
		var cols []calCol
		if c.hours {
			cols = append(cols, calCol{"Time", plain(func(r *market.CalendarRow) string { return calHours[r.Hour] })})
		}
		cols = append(cols,
			calCol{"EPS estimate", plain(func(r *market.CalendarRow) string { return calNumber(r.EPSEstimate, false) })},
			calCol{"EPS", plain(func(r *market.CalendarRow) string { return calNumber(r.EPSActual, false) })},
			calCol{"Surprise", surprise(func(r *market.CalendarRow) *float64 { return r.EPSActual }, func(r *market.CalendarRow) *float64 { return r.EPSEstimate })})
		if c.revenue {
			cols = append(cols,
				calCol{"Revenue estimate", plain(func(r *market.CalendarRow) string { return calNumber(r.RevenueEstimate, true) })},
				calCol{"Revenue", plain(func(r *market.CalendarRow) string { return calNumber(r.RevenueActual, true) })},
				calCol{"Revenue surprise", surprise(func(r *market.CalendarRow) *float64 { return r.RevenueActual }, func(r *market.CalendarRow) *float64 { return r.RevenueEstimate })})
		}
		if c.caps {
			cols = append(cols, calCol{"Market cap", plain(func(r *market.CalendarRow) string { return calNumber(r.MarketCap, true) })})
		}
		return cols
	case market.DividendCalendar:
		return []calCol{
			{"Amount", plain(func(r *market.CalendarRow) string { return calNumber(r.Amount, false) })},
			{"Ex-dividend date", func(r *market.CalendarRow) (string, color.NRGBA, bool) { return calDate(r.ExDate), th.Text, true }},
			{"Payment date", plain(func(r *market.CalendarRow) string { return calDate(r.PayDate) })},
		}
	}
	dash := func(s string) string {
		if s == "" {
			return "—"
		}
		return s
	}
	return []calCol{
		{"Price range", plain(func(r *market.CalendarRow) string { return dash(r.Price) })},
		{"Shares", plain(func(r *market.CalendarRow) string { return dash(r.Shares) })},
	}
}

// layoutCalendars draws the panel's body.
func (s *Shell) layoutCalendars(gtx layout.Context) layout.Dimensions {
	c, th := &s.newsOf().cal, s.th
	size := gtx.Constraints.Max
	dp := gtx.Dp
	if len(c.tabs.Labels) == 0 {
		c.tabs.Labels, c.tabs.Radius = []string{"Economic", "Earnings", "Dividends", "IPO"}, 17
		c.list.Selected, c.list.Pad = -1, calPad
		c.today.Label = "Today"
		c.prev.Kind, c.prev.Icon, c.prev.Tip = kit.Bar, icons.ChevronLeft, kit.Tip{Name: "Previous week"}
		c.next2.Kind, c.next2.Icon, c.next2.Tip = kit.Bar, icons.ChevronRight, kit.Tip{Name: "Next week"}
		c.next = -1
	}
	s.calEvents(gtx)
	s.calAsk()
	zone, now := s.calZone(), s.cfg.Now()
	// Again when the next event has passed: the badge moves to the one after it.
	if c.zone != zone || c.next >= 0 && c.next < len(c.rows) && !c.rows[c.next].Time.After(now) {
		c.group(zone, now)
	}

	// The pills, then the toolbar: Today, the arrows and the week from the left, the filters at the right.
	x, y := dp(calPad), 0
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(0, size.X-2*x), size.Y)}
	t := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	y += c.tabs.Layout(inner, th).Size.Y + dp(calGap)
	t.Pop()
	bx := x
	for _, b := range []*kit.Button{&c.today, &c.prev, &c.next2} {
		t := op.Offset(image.Pt(bx, y)).Push(gtx.Ops)
		bx += b.Layout(inner, th).Size.X + dp(4)
		t.Pop()
	}
	t = op.Offset(image.Pt(bx+dp(8), y+dp(5))).Push(gtx.Ops)
	th.Centred(inner, calRange(c.monday(now.In(zone))), 20, font.SemiBold, dp(24), th.Text)
	t.Pop()
	c.filter.Label, c.filter.Open = "Filters", c.menu.IsOpen(&s.host)
	if n := c.filters(); n > 0 {
		c.filter.Label = "Filters (" + strconv.Itoa(n) + ")"
	}
	m := op.Record(gtx.Ops)
	fd := c.filter.Layout(inner, th)
	call := m.Stop()
	t = op.Offset(image.Pt(size.X-x-fd.Size.X, y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	y += dp(overlayButton) + dp(calGap)

	body := func(h int) layout.Context {
		g := gtx
		g.Constraints = layout.Exact(image.Pt(size.X, max(0, h)))
		return g
	}
	switch {
	case !c.has:
		calText(gtx, th, x, y, "Loading…", kit.Roomy, th.Muted)
		return layout.Dimensions{Size: size}
	case len(c.rows) == 0:
		lacks := market.Missing{What: "Nothing this week", Why: "The calendar has no rows for these days and filters."}
		if c.lacks != nil {
			lacks = *c.lacks
		}
		defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
		s.missingView(body(size.Y-y), lacks)
		return layout.Dimensions{Size: size}
	}
	// What the rows lack is said over them, with the key that would fill it.
	if c.lacks != nil {
		y += s.calNote(gtx, x, y, size.X-2*x, *c.lacks) + dp(calGap)
	}
	table := c.kind() != market.EconomicCalendar
	var cols []calCol
	c.list.RowHeight, c.list.HeadHeight = calEconRow, calDayHeadH
	if table {
		c.list.RowHeight = calTableRow
		cols = c.cols(th)
		c.namesUnder(gtx, th, size.X-2*x, len(cols))
		// The columns' titles, right-aligned over their figures, on two lines where one is too wide.
		for i, col := range cols {
			lo, hi := calColSpan(gtx, size.X-2*x, len(cols), i)
			lines := calTitleLines(gtx, th, col.title, hi-lo-dp(4))
			lh := th.Measure(gtx, "", kit.Tiny).Y
			ly := y + dp(calTitles) - dp(6) - len(lines)*lh
			for _, line := range lines {
				calText(gtx, th, x+max(lo, hi-th.Measure(gtx, line, kit.Tiny).X), ly, line, kit.Tiny, th.Muted)
				ly += lh
			}
		}
		y += dp(calTitles)
	}
	secs := make([]kit.Section, len(c.days))
	today := now.In(zone)
	todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	for i, d := range c.days {
		secs[i] = kit.Section{Rows: d.rows, Head: func(gtx layout.Context) layout.Dimensions {
			return calDayHead(gtx, th, d.date, todayDate)
		}}
	}
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	c.list.LayoutSections(body(size.Y-y), th, secs, func(gtx layout.Context, sec, i int, _ kit.RowState) layout.Dimensions {
		n := c.days[sec].first + i
		r := &c.rows[n]
		if table {
			return calTableRowOf(gtx, th, r, cols, c.under)
		}
		return calEconRowOf(gtx, th, r, zone, n == c.next)
	})
	return layout.Dimensions{Size: size}
}

// calNote draws what the rows lack at x, y in width px, with the link to a key, and returns its height.
func (s *Shell) calNote(gtx layout.Context, x, y, width int, m market.Missing) int {
	c, th := &s.newsOf().cal, s.th
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	h := th.Wrapped(g, m.What+". "+m.Why, kit.Small, th.Muted).Size.Y
	if m.Provider == "" || !s.hasSources() {
		return h
	}
	if c.note.Clicked(gtx) {
		s.openDataSettings(m.Provider)
	}
	c.note.Kind, c.note.Size, c.note.Label = kit.Plain, kit.Mini, pages.KeyLink(m.Provider)
	defer op.Offset(image.Pt(0, h+gtx.Dp(4))).Push(gtx.Ops).Pop()
	return h + gtx.Dp(4) + c.note.Layout(g, th).Size.Y
}

// calTitleLines is a column's title in lines of at most width px: one, or two broken at the last space that
// lets the first fit.
func calTitleLines(gtx layout.Context, th *kit.Theme, title string, width int) []string {
	if th.Measure(gtx, title, kit.Tiny).X <= width {
		return []string{title}
	}
	for i := len(title) - 1; i > 0; i-- {
		if title[i] == ' ' && th.Measure(gtx, title[:i], kit.Tiny).X <= width {
			return []string{title[:i], title[i+1:]}
		}
	}
	if i := strings.IndexByte(title, ' '); i > 0 {
		return []string{title[:i], title[i+1:]}
	}
	return []string{title}
}

// calColSpan is where column i of n is in a row of width px: after the symbol's column, in equal parts.
func calColSpan(gtx layout.Context, width, n, i int) (lo, hi int) {
	sym := max(gtx.Dp(calSymbol), width-n*gtx.Dp(104))
	each := max(0, width-sym) / max(n, 1)
	return sym + i*each, sym + (i+1)*each
}

// calDayHead draws a day's head in its box (32.6): the day 14/18 at 600, muted for a day that has passed, on
// the head's fill, and a bar at the left edge of today's.
func calDayHead(gtx layout.Context, th *kit.Theme, date, today time.Time) layout.Dimensions {
	size := gtx.Constraints.Max
	fill := calHeadDark
	if th.Name == "light" {
		fill = calHeadLight
	}
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, fill)
	col := th.Text
	switch {
	case date.Before(today):
		col = th.Muted
	case date.Equal(today):
		kit.Fill(gtx, image.Rect(0, 0, gtx.Dp(3), size.Y), 0, th.Text)
	}
	h := th.Measure(gtx, "", kit.Heavy).Y
	calText(gtx, th, gtx.Dp(calPad), (size.Y-h)/2, date.Format("Monday, January 2"), kit.Heavy, col)
	return layout.Dimensions{Size: size}
}

// calEconRowOf draws an economic row (32.6, 48): the time over the country and the importance mark in a column
// of 79, then the title over Actual, Forecast and Prior, the actual at 600. next puts the time in the red
// badge.
func calEconRowOf(gtx layout.Context, th *kit.Theme, r *market.CalendarRow, zone *time.Location, next bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(calEconRow))
	dp := gtx.Dp
	lineH := th.Measure(gtx, "", kit.Roomy).Y
	top := dp(9)
	clock := "All day"
	if !r.AllDay {
		clock = r.Time.In(zone).Format("15:04")
	}
	col := th.Text
	tx := 0
	if next {
		w := th.Measure(gtx, clock, kit.Roomy).X + dp(12)
		kit.Fill(gtx, image.Rect(0, top+(lineH-dp(calBadge))/2, w, top+(lineH+dp(calBadge))/2), dp(6), calNext)
		col, tx = theme.Hex("#ffffff"), dp(6)
	}
	calText(gtx, th, tx, top, clock, kit.Roomy, col)
	second := top + lineH + dp(6)
	calText(gtx, th, 0, second+dp(1), r.Country, kit.Small, th.Muted)
	// The importance mark: three bars, filled up to the row's level.
	mx, fillCol := dp(28), calImpactColour(th, r.Impact)
	for i := 0; i < 3; i++ {
		c := th.Border
		if i < r.Impact {
			c = fillCol
		}
		bh := dp(6) + i*dp(4)
		kit.Fill(gtx, image.Rect(mx+i*dp(5), second+dp(calMark)-dp(2)-bh, mx+i*dp(5)+dp(3), second+dp(calMark)-dp(2)), 0, c)
	}
	x := dp(calTimeCol)
	calText(gtx, th, x, top, r.Title, kit.Roomy, th.Text)
	// tradingview.com's panel (measurements 48): each figure in its own third of what is right of the time's
	// column, to the panel's edge, as "Prior: 2.5%"; one that isn't there is left out with its name.
	third := (size.X + dp(calPad) - x) / 3
	for i, f := range [3]struct {
		label, value string
		st           kit.TextStyle
	}{{"Actual:", r.Actual, kit.Heavy}, {"Forecast:", r.Forecast, kit.Roomy}, {"Prior:", r.Previous, kit.Roomy}} {
		if f.value == "" {
			continue
		}
		fx := x + i*third
		fx += calText(gtx, th, fx, second+dp(1), f.label, kit.Small, th.Muted) + dp(4)
		calText(gtx, th, fx, second, detailsMinus(f.value), f.st, th.Text)
	}
	// A line of 1 under the row, to the panel's edge: #222222 / #f2f2f2, the rows' fill under the pointer.
	line := max(1, dp(1))
	kit.Fill(gtx, image.Rect(0, size.Y-line, size.X+dp(calPad), size.Y), 0, th.Hover)
	return layout.Dimensions{Size: size}
}

// namesUnder works out whether the table's names go under their tickers: when a name doesn't fit beside its
// ticker in the symbol's column of a table width px wide with n columns. With the earnings' eight columns
// that column is 80 wide, where "Apple Inc." beside AAPL was cut to "Ap…".
func (c *calendarsPage) namesUnder(gtx layout.Context, th *kit.Theme, width, n int) {
	first, _ := calColSpan(gtx, width, n, 0)
	key := calUnderKey{n: len(c.rows), width: first, scale: gtx.Metric.PxPerSp}
	if len(c.rows) > 0 {
		key.rows = &c.rows[0]
	}
	if key == c.underFor {
		return
	}
	c.underFor, c.under = key, false
	room := first - gtx.Dp(8)
	for i := range c.rows {
		r := &c.rows[i]
		w := th.Measure(gtx, r.Title, kit.Small).X
		if r.Symbol != "" {
			w += th.Measure(gtx, ticker(r.Symbol), kit.Heavy).X + gtx.Dp(8)
		}
		if w > room {
			c.under = true
			return
		}
	}
}

// calTableRowOf draws a row of the other calendars: the ticker and the company's name, then the columns'
// figures, right-aligned. With under the name is on a line of its own under the ticker, as wide as the row,
// and the figures are on the ticker's line (namesUnder).
func calTableRowOf(gtx layout.Context, th *kit.Theme, r *market.CalendarRow, cols []calCol, under bool) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(calTableRow))
	lineH := th.Measure(gtx, "", kit.Roomy).Y
	y := (size.Y - lineH) / 2
	first, _ := calColSpan(gtx, size.X, len(cols), 0)
	sg := gtx
	sg.Constraints.Max.X = max(0, first-gtx.Dp(8))
	if under {
		// Two lines in the row: the ticker's 18 and the name's 16.
		nameH := th.Measure(gtx, "", kit.Small).Y
		y = (size.Y - lineH - nameH) / 2
		if r.Symbol != "" {
			calText(sg, th, 0, y, ticker(r.Symbol), kit.Heavy, th.Text)
		}
		calText(gtx, th, 0, y+lineH, r.Title, kit.Small, th.Muted)
	} else {
		x := 0
		if r.Symbol != "" {
			x = calText(sg, th, 0, y, ticker(r.Symbol), kit.Heavy, th.Text) + gtx.Dp(8)
		}
		calText(sg, th, x, y+gtx.Dp(1), r.Title, kit.Small, th.Muted)
	}
	for i, col := range cols {
		lo, hi := calColSpan(gtx, size.X, len(cols), i)
		text, c, strong := col.text(r)
		// More than six columns in the panel's width: the figures in 13, so that neighbours keep a gap (P).
		st := kit.Roomy
		switch {
		case strong && len(cols) > 6:
			st = kit.Emphasis
		case strong:
			st = kit.Heavy
		case len(cols) > 6:
			st = kit.Body
		}
		calText(gtx, th, max(lo, hi-th.Measure(gtx, text, st).X), y, text, st, c)
	}
	return layout.Dimensions{Size: size}
}
