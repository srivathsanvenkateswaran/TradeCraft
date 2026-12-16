package pages

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
)

// The not-found page's words, which are ours.
const (
	notFoundTitle = "This page isn't here"
	notFoundBody  = "TradeCraft has no page at this address."
	toChartLabel  = "Open the chart"
)

// NotFound is the page of an address no kind takes: a typed address, or a page of a later version. It says
// that the page isn't there and offers the chart, as tradingview.com's 404 offers its home.
type NotFound struct {
	env  Env
	addr string
	back kit.Button
}

func (p *NotFound) Title() string { return "Page not found" }
func (p *NotFound) Addr() string  { return p.addr }
func (p *NotFound) Close()        {}

// Layout draws the two lines and the button in the middle of the page.
func (p *NotFound) Layout(gtx layout.Context) layout.Dimensions {
	th := p.env.Theme
	size := gtx.Constraints.Max
	kit.Fill(gtx, image.Rectangle{Max: size}, 0, th.Bg)
	if p.back.Clicked(gtx) && p.env.Go != nil {
		p.env.Go(ChartAddr)
	}
	p.back.Kind, p.back.Label = kit.Primary, toChartLabel
	dp := gtx.Dp
	title := th.Measure(gtx, notFoundTitle, kit.Heavy)
	body := th.Measure(gtx, notFoundBody, kit.Roomy)
	gap, button := dp(8), dp(34)
	y := max(0, (size.Y-title.Y-gap-body.Y-2*gap-button)/2)
	line := func(text string, st kit.TextStyle, w int) {
		t := op.Offset(image.Pt(max(0, (size.X-w)/2), y)).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Constraints{Max: image.Pt(size.X, size.Y)}
		col := th.Text
		if st == kit.Roomy {
			col = th.Muted
		}
		y += th.Label(lg, text, st, col).Size.Y
		t.Pop()
	}
	line(notFoundTitle, kit.Heavy, title.X)
	y += gap
	line(notFoundBody, kit.Roomy, body.X)
	y += 2 * gap
	m := op.Record(gtx.Ops)
	bg := gtx
	bg.Constraints = layout.Constraints{Max: size}
	d := p.back.Layout(bg, th)
	call := m.Stop()
	t := op.Offset(image.Pt(max(0, (size.X-d.Size.X)/2), y)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: size}
}
