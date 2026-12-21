package pages

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/market"
)

// MissingView draws a market.Missing where a panel or a page has nothing to show: what is missing, why,
// when a resting source is back, and, when a free key would fill it, a link that names the provider.
// Missing data is said, never a blank panel. The sentences come with the Missing; the link's words are ours.
// Its owner keeps one per place it is shown in.
type MissingView struct {
	link kit.Button
}

// KeyLink is the words of a link to the key of the provider with the id, by its display name where this
// version knows it: the missing view's, and the chart's failed load's.
func KeyLink(provider string) string {
	if name := ProviderName(provider); name != "" {
		provider = name
	}
	return "Add a key for " + provider + " in Settings"
}

// KeyLinkShort is KeyLink for a place too narrow for it, such as the details under the watchlist: "Add a
// Finnhub key". The link opens Settings all the same.
func KeyLinkShort(provider string) string {
	if name := ProviderName(provider); name != "" {
		provider = name
	}
	return "Add a " + provider + " key"
}

// backAt is the line for a source that rests until t.
func backAt(t time.Time) string { return "Back at " + t.Local().Format("15:04") + "." }

// Layout draws m in the middle of the constraints' Max. A click on the link calls settings with the
// provider's id, for Settings › Data to open on its row.
func (v *MissingView) Layout(gtx layout.Context, th *kit.Theme, m market.Missing, settings func(provider string)) layout.Dimensions {
	size := gtx.Constraints.Max
	if v.link.Clicked(gtx) && settings != nil && m.Provider != "" {
		settings(m.Provider)
	}
	dp := gtx.Dp
	pad, gap := dp(16), dp(6)
	width := max(0, min(size.X-2*pad, dp(260))) // a sentence is centred in 260, as tradingview.com's empty panels' (measurements 32.2)
	lg := gtx
	lg.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	type part struct {
		call op.CallOp
		size image.Point
	}
	var parts []part
	add := func(draw func() layout.Dimensions) {
		m := op.Record(gtx.Ops)
		d := draw()
		parts = append(parts, part{m.Stop(), d.Size})
	}
	if m.What != "" {
		add(func() layout.Dimensions { return th.Wrapped(lg, m.What, kit.Heavy, th.Text) })
	}
	if m.Why != "" {
		add(func() layout.Dimensions { return th.Wrapped(lg, m.Why, kit.Body, th.Muted) })
	}
	if !m.Until.IsZero() {
		add(func() layout.Dimensions { return th.Wrapped(lg, backAt(m.Until), kit.Body, th.Muted) })
	}
	if m.Provider != "" {
		// The link's words show whole: in the panel's room, and in fewer words where even that is too narrow
		// ("Add a key for Finnhub in Sett…" in the details column, dogfood 2026-12-21).
		room := max(0, size.X-2*pad)
		v.link.Kind, v.link.Label = kit.Plain, KeyLink(m.Provider)
		if !v.link.Fits(gtx, th, room) {
			v.link.Label = KeyLinkShort(m.Provider)
		}
		kg := gtx
		kg.Constraints = layout.Constraints{Max: image.Pt(room, 1<<20)}
		add(func() layout.Dimensions { return v.link.Layout(kg, th) })
	}
	total := 0
	for i, p := range parts {
		if i > 0 {
			total += gap
		}
		total += p.size.Y
	}
	y := max(pad, (size.Y-total)/2)
	for _, p := range parts {
		t := op.Offset(image.Pt(max(pad, (size.X-p.size.X)/2), y)).Push(gtx.Ops)
		p.call.Add(gtx.Ops)
		t.Pop()
		y += p.size.Y + gap
	}
	return layout.Dimensions{Size: size}
}
