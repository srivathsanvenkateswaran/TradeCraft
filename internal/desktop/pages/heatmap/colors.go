package heatmap

import (
	"image/color"
	"math"
	"strconv"
)

// The tiles' seven colours, from the largest fall to the largest rise. The light theme's are measured
// (32.10): ≤ −3 % #991f29, −2 % #f23645, −1 % #f77c80, 0 % #c9c9c9, +1 % #42bd7f, +2 % #089950,
// ≥ +3 % #056636. The dark theme's weren't (the pass read the page in the light theme only) and are a
// proposal (P): the same hues, brighter the larger the move, on a neutral that is the dark theme's own grey.
var (
	heatLight = [7]color.NRGBA{rgb(0x991f29), rgb(0xf23645), rgb(0xf77c80), rgb(0xc9c9c9), rgb(0x42bd7f), rgb(0x089950), rgb(0x056636)}
	heatDark  = [7]color.NRGBA{rgb(0xf23645), rgb(0xb22833), rgb(0x7a1f27), rgb(0x464646), rgb(0x0b6b3d), rgb(0x089950), rgb(0x42bd7f)}
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// heatStops is the changes, in percent, of a market's three steps to each side of none: 1, 2 and 3 on the
// stock maps, 3, 8 and 13 on the crypto map (32.10).
func heatStops(mkt string) [3]float64 {
	if mkt == "crypto" {
		return [3]float64{3, 8, 13}
	}
	return [3]float64{1, 2, 3}
}

// heatStep is the step of a change, −3 to 3: the stop nearest to it. Where one step ends and the next
// begins wasn't measured (the legend names the stops, not their edges): halfway between two stops (P).
func heatStep(change float64, stops [3]float64) int {
	a := math.Abs(change)
	step := 0
	switch {
	case math.IsNaN(change):
	case a >= (stops[1]+stops[2])/2:
		step = 3
	case a >= (stops[0]+stops[1])/2:
		step = 2
	case a >= stops[0]/2:
		step = 1
	}
	if change < 0 {
		return -step
	}
	return step
}

// heatColor is the colour of a change on a map with those stops.
func heatColor(change float64, stops [3]float64, dark bool) color.NRGBA {
	if dark {
		return heatDark[heatStep(change, stops)+3]
	}
	return heatLight[heatStep(change, stops)+3]
}

// colorFor is the tile's colour for a change on the stock map: one of seven discrete steps, not a blend.
func colorFor(change float64, dark bool) color.NRGBA { return heatColor(change, heatStops("us"), dark) }

// heatLegend is the legend's seven labels for those stops.
func heatLegend(stops [3]float64) [7]string {
	var out [7]string
	for i := range out {
		switch k := i - 3; {
		case k < 0:
			out[i] = "−" + strconv.FormatFloat(stops[-k-1], 'f', -1, 64) + "%"
		case k == 0:
			out[i] = "0%"
		default:
			out[i] = strconv.FormatFloat(stops[k-1], 'f', -1, 64) + "%"
		}
	}
	return out
}
