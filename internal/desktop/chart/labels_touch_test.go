package chart

import (
	"image"
	"testing"
)

// The volume's label and the last price's, one above the other, touch and never overlap in device pixels
// at any ratio: they are kept apart by the rows that are drawn (tagRows), which at 1.5× is 27 and not the
// 25.5 that 17 dp make. The tags of indicators go through the same spreading.
func TestLabelsTouchWithoutOverlapAtEveryRatio(t *testing.T) {
	for _, ratio := range []float64{1, 1.25, 1.5, 1.75, 2, 2.5} {
		f := &frame{ratio: ratio, plotH: 400, plot: image.Rect(0, 0, 800, int(400*ratio))}
		for _, countdown := range []bool{false, true} {
			below, extra := 0.0, 0
			if countdown {
				extra = f.px(countdownRow)
				below = float64(extra) / ratio
			}
			rows := f.tagRows(0)
			for price := 60.0; price <= 300; price += 0.37 {
				for volume := max(price-40, 40); volume <= min(price+40+below, 360); volume += 0.53 {
					p, v := f.placeLabels(price, volume, below)
					pt := f.priceTagBox(p, 0, 0)
					vt := f.priceTagBox(v, 0, 0)
					pBottom := pt.Min.Y + rows + extra
					switch {
					case vt.Max.Y <= pt.Min.Y: // above
						if gap := pt.Min.Y - vt.Max.Y; gap > 1 && v != volume {
							t.Fatalf("%g×: the volume's label ends %d px above the price's", ratio, gap)
						}
					case vt.Min.Y >= pBottom: // below
						if gap := vt.Min.Y - pBottom; gap > 1 && v != volume {
							t.Fatalf("%g×, countdown %v: price %v volume %v: the volume's label (at %v) starts %d px under the price's (at %v, %d rows, %d extra)", ratio, countdown, price, volume, v, gap, p, rows, extra)
						}
					default:
						t.Fatalf("%g×, countdown %v: price %v and volume %v overlap: price rows %d to %d, volume rows %d to %d",
							ratio, countdown, price, volume, pt.Min.Y, pBottom, vt.Min.Y, vt.Max.Y)
					}
				}
			}
		}
		// Indicator tags that would be on top of each other.
		tags := []axisTag{{y: 200, at: 200}, {y: 201, at: 201}, {y: 202, at: 202}}
		spreadTags(tags, nil, nan, nan, 0, 400, f.tagGap())
		for i := 1; i < len(tags); i++ {
			a, b := f.priceTagBox(tags[i-1].y, 0, 0), f.priceTagBox(tags[i].y, 0, 0)
			if b.Min.Y < a.Max.Y || b.Min.Y-a.Max.Y > 1 {
				t.Fatalf("%g×: indicator tags %d and %d are rows %d to %d and %d to %d", ratio, i-1, i, a.Min.Y, a.Max.Y, b.Min.Y, b.Max.Y)
			}
		}
	}
}
