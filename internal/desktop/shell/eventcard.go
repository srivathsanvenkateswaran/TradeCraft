package shell

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/desktop/pages"
	"tradecraft/internal/market"
)

// An event's card (measurements 32.7 and 48): a card 300 wide above the mark, with corners of 10 and a stripe
// of 4 at its left in the mark's colour, 16 of room inside it. It has a section for each kind of the mark's
// events. Each section has its title, 18/24 at 600, and rows of a label and a value 14/22 with the values at
// 132 from the labels; section labels are 11/16 muted. Earnings & Revenue has Date ("Mon 02 Nov '26") and
// Period Ending ("Sep '26"), then EARNINGS and REVENUE each with Reported, Estimate and Surprise (the amount
// and the percent, "0.111 (5.56%)", name and figures in the up or down colour at 700); Dividends has
// Ex-dividend date and Amount; Latest updates has the headlines, each opening its publisher's page. A row is
// highlighted only under the pointer, and only a row that does something is.
//
// Beside tradingview.com: no kind's icon before the title (its art), no "Earnings call", no Standardized EPS,
// no "See all … earnings", no dividend's Payment date and no key facts (no source has them); a split has Date
// and Ratio, an economic event its title over Date, Actual, Forecast and Prior (neither was seen); and our
// "Add alert on EPS…" and "Add alert on revenue…" (34.3) end an earnings card, in the accent colour.

// The card's lengths in dp: 32.7 and 48 where measured, (P) where not.
const (
	evCardWidth   = 300
	evCardRadius  = 10
	evCardStripe  = 4
	evCardPad     = 16
	evCardTitle   = 24 // 18/24
	evCardLine    = 22 // 14/22
	evCardSection = 16 // 11/16
	evCardValueX  = 132
	evCardLink    = 32 // a row that opens something (P)
	evCardNews    = 48 // a headline over its publisher (P)
	evCardGap     = 8  // around a line between sections, and over a section label (P)
)

// evRowKind is what a row of the card is.
type evRowKind uint8

const (
	evRowTitle evRowKind = iota
	evRowSection
	evRowField
	evRowHeadline
	evRowLink
	evRowLine
	evRowName // an economic event's title
)

// evCardRow is a row of the card: its label and value, the value's colour when it isn't the text's and
// whether it is at 700, and what a click on it does.
type evCardRow struct {
	kind         evRowKind
	label, value string
	col          color.NRGBA
	strong       bool
	act          evAct
}

// evCard is the card of a clicked mark.
type evCard struct {
	popup  kit.Popup
	rows   []evCardRow
	clicks []widget.Clickable
	events []chart.TimeEvent // the mark's
	stripe color.NRGBA       // the first of them's colour, at the card's left edge
	picked int               // a row clicked and not yet taken, or -1
}

func (k *evCard) IsOpen(h *kit.Host) bool { return h.IsOpen(&k.popup) }
func (k *evCard) Close(h *kit.Host)       { h.Close(&k.popup) }
func (k *evCard) Rect() image.Rectangle   { return k.popup.Rect() }

// texts is the rows as "label | value", or the label alone: what the tests read.
func (k *evCard) texts() []string {
	var out []string
	for _, r := range k.rows {
		switch {
		case r.kind == evRowLine:
		case r.value == "":
			out = append(out, r.label)
		default:
			out = append(out, r.label+" | "+r.value)
		}
	}
	return out
}

// hot is the row under the pointer, -1 for none.
func (k *evCard) hot() int {
	for i := range k.clicks {
		if k.rows[i].act != (evAct{}) && k.clicks[i].Hovered() {
			return i
		}
	}
	return -1
}

// takePick is the row clicked since the last call.
func (k *evCard) takePick() (int, bool) {
	i := k.picked
	k.picked = -1
	return i, i >= 0
}

// evSigned is a change with its sign, as amount says it: "+0.21", "−0.15", "+6.1 B".
func evSigned(v float64, amount func(float64) string) string {
	s := amount(math.Abs(v))
	if v > 0 {
		return "+" + s
	}
	if v < 0 {
		return "−" + s
	}
	return s
}

// evFigure is an EPS as the card writes it: two decimals, "—" for none.
func evFigure(v *float64) string {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return "—"
	}
	s := strconv.FormatFloat(math.Abs(*v), 'f', 2, 64)
	if *v < 0 && s != "0.00" {
		s = "−" + s
	}
	return s
}

// evMoney is a revenue as the card writes it, "—" for none.
func evMoney(v *float64) string {
	if v == nil {
		return "—"
	}
	return pages.Money(*v)
}

// evSurprise is the Surprise row of a reported figure and its estimate: the difference and the percent, in
// the up colour for a beat and the down one for a miss; a dash while either isn't known.
func (s *Shell) evSurprise(actual, estimate *float64, amount func(float64) string) evCardRow {
	row := evCardRow{kind: evRowField, label: "Surprise", value: "—"}
	if !evKnown(actual) || !evKnown(estimate) {
		return row
	}
	// tradingview.com writes a beat without a plus, "0.111 (5.56%)" (48); a miss has its minus.
	d := *actual - *estimate
	row.value = strings.TrimPrefix(evSigned(d, amount), "+")
	if *estimate != 0 {
		pct, _ := pages.Percent(d / math.Abs(*estimate) * 100)
		row.value += " (" + strings.TrimPrefix(pct, "+") + ")"
	}
	row.strong = true
	row.col = s.th.Up
	if d < 0 {
		row.col = s.th.Down
	}
	return row
}

// evPeriod is a period's month as the card writes it, "Sep '26" for the sources' "Sep 2026"; anything else
// as it came.
func evPeriod(p string) string {
	if t, err := time.Parse("Jan 2006", p); err == nil {
		return t.Format("Jan '06")
	}
	return p
}

// evKnown is whether v is a figure.
func evKnown(v *float64) bool { return v != nil && !math.IsNaN(*v) && !math.IsInf(*v, 0) }

// evEconomicFigures is an economic event's Actual, Forecast and Prior, from the market source's detail
// ("Actual 52.6  Forecast 52.5  Prior 52.1").
func evEconomicFigures(detail string) []evCardRow {
	var out []evCardRow
	for _, part := range strings.Split(detail, "  ") {
		if label, value, ok := strings.Cut(strings.TrimSpace(part), " "); ok {
			out = append(out, evCardRow{kind: evRowField, label: label, value: value})
		}
	}
	return out
}

// cardRows is the card of events, sl's chart's: a section for each run of a kind, a line between them.
func (s *Shell) cardRows(sl *slot, events []market.ChartEvent) []evCardRow {
	var rows []evCardRow
	add := func(r ...evCardRow) { rows = append(rows, r...) }
	zone := s.calZone()
	var last market.EventKind
	alerted := false
	for _, e := range events {
		if e.Kind != last {
			if last != "" {
				add(evCardRow{kind: evRowLine})
			}
			add(evCardRow{kind: evRowTitle, label: evKindTitles[e.Kind]})
			last = e.Kind
		}
		at := time.Unix(e.Time, 0).In(zone)
		if evDay(e.Kind) { // a date at 00:00 UTC: west of UTC it would read as the day before
			at = at.UTC()
		}
		date := at.Format("Mon 02 Jan '06")
		field := func(label, value string) evCardRow { return evCardRow{kind: evRowField, label: label, value: value} }
		switch e.Kind {
		case market.HeadlineEvent:
			add(evCardRow{kind: evRowHeadline, label: e.Title, value: e.Detail, act: evAct{url: e.URL}})
		case market.EconomicEvent:
			add(evCardRow{kind: evRowName, label: e.Title}, field("Date", at.Format("Jan 2, 15:04")))
			add(evEconomicFigures(e.Detail)...)
		case market.EarningsEvent:
			add(field("Date", date))
			if e.Period != "" {
				add(field("Period Ending", evPeriod(e.Period)))
			}
			add(evCardRow{kind: evRowSection, label: "EARNINGS"}, field("Reported", evFigure(e.EPSActual)), field("Estimate", evFigure(e.EPSEstimate)),
				s.evSurprise(e.EPSActual, e.EPSEstimate, func(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) }))
			if e.RevenueActual != nil || e.RevenueEstimate != nil {
				add(evCardRow{kind: evRowSection, label: "REVENUE"}, field("Reported", evMoney(e.RevenueActual)), field("Estimate", evMoney(e.RevenueEstimate)),
					s.evSurprise(e.RevenueActual, e.RevenueEstimate, pages.Money))
			}
			// An alert on EPS or revenue is for NYSE, NASDAQ and AMEX symbols (34.3): TradeCraft's US ones.
			if !alerted && s.hasAlerts() && strings.HasPrefix(sl.shown.Symbol, "US:") {
				alerted = true
				add(evCardRow{kind: evRowLink, label: "Add alert on EPS…", act: evAct{figure: "eps", slot: sl.id}},
					evCardRow{kind: evRowLink, label: "Add alert on revenue…", act: evAct{figure: "revenue", slot: sl.id}})
			}
		case market.DividendEvent:
			amount := "—"
			if e.Value != 0 {
				amount = strconv.FormatFloat(e.Value, 'f', -1, 64)
			}
			add(field("Ex-dividend date", date), field("Amount", amount))
		case market.SplitEvent:
			add(field("Date", date), field("Ratio", e.Detail))
		}
	}
	return rows
}

// rowHeight is a row's height in dp.
func (r *evCardRow) height() int {
	switch r.kind {
	case evRowTitle:
		return evCardTitle + evCardGap/2
	case evRowSection:
		return evCardSection + evCardGap
	case evRowHeadline:
		return evCardNews
	case evRowLink:
		return evCardLink
	case evRowLine:
		return 2*evCardGap + 1
	}
	return evCardLine
}

// layout draws the card at the origin and reads its clicks.
func (k *evCard) layout(gtx layout.Context, th *kit.Theme) layout.Dimensions {
	dp := gtx.Dp
	h := 2 * evCardPad
	for i := range k.rows {
		h += k.rows[i].height()
	}
	size := image.Pt(min(dp(evCardWidth), gtx.Constraints.Max.X), min(dp(unit.Dp(h)), gtx.Constraints.Max.Y))
	kit.MenuCardRounded(gtx, th, image.Rectangle{Max: size}, evCardRadius)
	if k.stripe.A != 0 {
		// The stripe: the card's left 4, inside its round corners.
		round := clip.UniformRRect(image.Rectangle{Max: size}, dp(evCardRadius)).Push(gtx.Ops)
		kit.Fill(gtx, image.Rect(0, 0, dp(evCardStripe), size.Y), 0, k.stripe)
		round.Pop()
	}
	if len(k.clicks) < len(k.rows) {
		k.clicks = make([]widget.Clickable, len(k.rows))
	}
	// The texts start 16 after the stripe and end 16 before the card's right edge.
	pad, right := dp(evCardStripe+evCardPad), dp(evCardPad)
	inner := size.X - pad - right
	y := pad
	text := func(g layout.Context, x, y, w int, s string, st kit.TextStyle, col color.NRGBA) {
		defer op.Offset(image.Pt(x, y)).Push(g.Ops).Pop()
		g.Constraints = layout.Constraints{Max: image.Pt(max(0, w), g.Constraints.Max.Y)}
		th.Label(g, s, st, col)
	}
	for i := range k.rows {
		r := &k.rows[i]
		rh := dp(unit.Dp(r.height()))
		switch r.kind {
		case evRowTitle:
			t := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
			g := gtx
			g.Constraints.Max.X = inner
			th.Centred(g, r.label, 18, font.SemiBold, dp(evCardTitle), th.Text)
			t.Pop()
		case evRowSection:
			text(gtx, pad, y+dp(evCardGap), inner, r.label, kit.Tiny, th.Muted)
		case evRowLine:
			kit.Fill(gtx, image.Rect(pad, y+dp(evCardGap), size.X-right, y+dp(evCardGap)+max(1, dp(1))), 0, th.Border)
		case evRowField, evRowName:
			lh := th.Measure(gtx, "", kit.Roomy).Y
			ty := y + (rh-lh)/2
			if r.kind == evRowName {
				text(gtx, pad, ty, inner, r.label, kit.Heavy, th.Text)
				break
			}
			col := r.col
			if col.A == 0 {
				col = th.Text
			}
			vx := pad + dp(evCardValueX)
			if r.strong {
				// The name is in the figures' colour and weight, as tradingview.com's Surprise is.
				for _, part := range [2]struct {
					x, w int
					s    string
				}{{pad, dp(evCardValueX) - dp(8), r.label}, {vx, size.X - right - vx, r.value}} {
					t := op.Offset(image.Pt(part.x, y)).Push(gtx.Ops)
					g := gtx
					g.Constraints.Max.X = max(0, part.w)
					th.Centred(g, part.s, 14, font.Bold, rh, col)
					t.Pop()
				}
			} else {
				text(gtx, pad, ty, dp(evCardValueX)-dp(8), r.label, kit.Roomy, th.Text)
				text(gtx, vx, ty, size.X-right-vx, r.value, kit.Roomy, col)
			}
		case evRowHeadline, evRowLink:
			t := op.Offset(image.Pt(dp(4), y)).Push(gtx.Ops)
			g := gtx
			g.Constraints = layout.Exact(image.Pt(size.X-2*dp(4), rh))
			if k.clicks[i].Clicked(g) {
				k.picked = i
				g.Execute(op.InvalidateCmd{})
			}
			k.clicks[i].Layout(g, func(g layout.Context) layout.Dimensions {
				box := g.Constraints.Max
				if k.clicks[i].Hovered() {
					kit.Fill(g, image.Rectangle{Max: box}, dp(4), th.Hover)
				}
				area := clip.Rect{Max: box}.Push(g.Ops)
				pointer.CursorPointer.Add(g.Ops)
				area.Pop()
				x := pad - dp(4)
				if r.kind == evRowLink {
					text(g, x, (box.Y-th.Measure(g, "", kit.Roomy).Y)/2, box.X-2*x, r.label, kit.Roomy, th.Accent)
					return layout.Dimensions{Size: box}
				}
				lh := th.Measure(g, "", kit.Roomy).Y
				sh := th.Measure(g, "", kit.Small).Y
				top := (box.Y - lh - sh) / 2
				text(g, x, top, box.X-2*x, r.label, kit.Roomy, th.Text)
				text(g, x, top+lh, box.X-2*x, r.value, kit.Small, th.Muted)
				return layout.Dimensions{Size: box}
			})
			t.Pop()
		}
		y += rh
	}
	return layout.Dimensions{Size: size}
}
