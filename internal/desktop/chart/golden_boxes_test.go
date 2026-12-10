//go:build golden

package chart

import (
	"image/color"
	"testing"

	"tradecraft/internal/desktop/theme"
)

// In an indicator pane a Vertical line that isn't selected is over the pane's grid and under its studies,
// as in the price pane and on TradingView, which draws a pane's grid first (the re-review of PR 6, N4): on
// every row of the RSI pane's horizontal grid, the line's column is the line's blue.
func TestAVerticalLineIsOverThePanesGrid(t *testing.T) {
	gc := goldenCase{Type: Candles, Theme: Dark, Scale: 1, Engine: "ema-rsi", Lines: "vline-panes"}
	c := goldenChart(gc)
	img := renderChart(t, c, goldenSize, gc.Scale)
	sp, ok := c.space(&c.last)
	if !ok {
		t.Fatal("no space")
	}
	ds, _ := linesGolden("vline-panes", c.data.Bars)
	x := scaleRound(sp.X(ds[0].Points[0].Time)*c.last.ratio) - 1 // the line's first column: 2 px wide at 1×
	blue := theme.Hex("#2962ff")
	if len(c.last.panes) == 0 {
		t.Fatal("no indicator pane")
	}
	p := c.last.panes[0]
	g := c.last.inPane(0)
	rows := 0
	for _, tk := range g.ticks {
		y := p.rect.Min.Y + int(tk.Y*c.last.ratio)
		if y <= p.rect.Min.Y || y >= p.rect.Max.Y {
			continue
		}
		rows++
		for _, col := range []int{x, x + 1} {
			got := img.RGBAAt(col, y)
			// The RSI line is over the vertical line, and with the generated bars it crosses it on a grid row.
			if got.B > got.G+60 && got.R > 100 && got.R < 140 {
				continue
			}
			if (color.NRGBA{got.R, got.G, got.B, 255}) != blue {
				t.Errorf("at the grid's row %d of the pane the line's column %d is %v", y, col, got)
			}
		}
	}
	if rows == 0 {
		t.Fatal("the pane has no grid row")
	}
}
