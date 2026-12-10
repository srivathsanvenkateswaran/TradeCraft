package scale

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// The labels of tradingview.com's price axis for prices from the bottom to the top of a pane 691 high, from
// the lowest up, bold ones with a star and ".00" left out (measurements file, section 29.1).
func TestPriceLabelsAreTradingViews(t *testing.T) {
	for _, tc := range []struct {
		from, to float64
		want     string
	}{
		{0, 700, "40 80 120 160 *200 240 280 320 360 *400 440 480 520 560 *600 640 680"},
		{-100, 300, "-80 -60 -40 -20 *0 20 40 60 80 *100 120 140 160 180 *200 220 240 260 280"},
		{0, 80000, "4,000 8,000 12,000 16,000 *20,000 24,000 28,000 32,000 36,000 *40,000 44,000 48,000 52,000 56,000 *60,000 64,000 68,000 72,000 76,000"},
		{40000, 40000.1, "40,000.01 40,000.02 40,000.03 40,000.04 *40,000.05 40,000.06 40,000.07 40,000.08 40,000.09"},
		{40000, 40001, "40,000.05 *40,000.10 40,000.15 *40,000.20 40,000.25 *40,000.30 40,000.35 *40,000.40 40,000.45 *40,000.50 40,000.55 *40,000.60 40,000.65 *40,000.70 40,000.75 *40,000.80 40,000.85 *40,000.90 40,000.95"},
		{40000, 40002.5, "40,000.20 40,000.40 40,000.60 40,000.80 *40,001 40,001.20 40,001.40 40,001.60 40,001.80 *40,002 40,002.20 40,002.40"},
		{40000, 40050, "40,002.50 *40,005 40,007.50 *40,010 40,012.50 *40,015 40,017.50 *40,020 40,022.50 *40,025 40,027.50 *40,030 40,032.50 *40,035 40,037.50 *40,040 40,042.50 *40,045 40,047.50"},
		{40000, 40120, "40,010 40,020 40,030 40,040 *40,050 40,060 40,070 40,080 40,090 *40,100 40,110"},
		{40000, 40550, "40,025 *40,050 40,075 *40,100 40,125 *40,150 40,175 *40,200 40,225 *40,250 40,275 *40,300 40,325 *40,350 40,375 *40,400 40,425 *40,450 40,475 *40,500 40,525"},
		{40000, 40600, "40,040 40,080 40,120 40,160 *40,200 40,240 40,280 40,320 40,360 *40,400 40,440 40,480 40,520 40,560"},
		{40000, 45000, "40,250 *40,500 40,750 *41,000 41,250 *41,500 41,750 *42,000 42,250 *42,500 42,750 *43,000 43,250 *43,500 43,750 *44,000 44,250 *44,500 44,750"},
		{40000, 50000, "40,500 *41,000 41,500 *42,000 42,500 *43,000 43,500 *44,000 44,500 *45,000 45,500 *46,000 46,500 *47,000 47,500 *48,000 48,500 *49,000 49,500"},
	} {
		t.Run(fmt.Sprintf("%v to %v", tc.from, tc.to), func(t *testing.T) {
			s := PriceScale{H: 691, Min: tc.from, Max: tc.to}
			var got []string
			for _, tick := range s.Ticks(FontSize, 0.01) {
				if !s.LabelShows(tick.Y) {
					continue
				}
				label := strings.TrimSuffix(tick.Label, ".00")
				if tick.Bold {
					label = "*" + label
				}
				got = append(got, label)
			}
			slices.Reverse(got)
			if s := strings.Join(got, " "); s != tc.want {
				t.Errorf("the labels are\n%s, on tradingview.com\n%s", s, tc.want)
			}
		})
	}
	log := NewPriceScaleIn(691, 47180, 47710, 0.01, Conv{Mode: Log}, false)
	for _, tick := range log.Ticks(FontSize, 0.01) {
		if tick.Bold {
			t.Errorf("%s is bold on a log scale", tick.Label)
		}
	}
}

// A label has to have all of its height beside the plot: at 6 from an edge it shows, at 5 it doesn't.
func TestPriceLabelsAtTheEdges(t *testing.T) {
	s := PriceScale{H: 691}
	for y, want := range map[float64]bool{5: false, 5.99: true, 300: true, 685: true, 686: false} {
		if s.LabelShows(y) != want {
			t.Errorf("a label at %v of %v: %v", y, s.H, !want)
		}
	}
}
