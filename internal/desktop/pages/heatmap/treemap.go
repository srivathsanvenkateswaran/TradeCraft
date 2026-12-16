// Package heatmap is the heatmaps' page: tradingview.com's stock and crypto coin heatmaps at
// /heatmap/stock/ and /heatmap/crypto/ (measurements 32.10; stage 4's overview, decision 18). Tiles are
// sized by market cap, grouped by sector on the stock map, coloured by the day's change in seven steps,
// and a click on one shows its chart.
package heatmap

import (
	"image"
	"math"
	"slices"

	"tradecraft/internal/market"
)

// rect is a rectangle in fractions of a pixel.
type rect struct{ X, Y, W, H float64 }

// heatPositive is whether a value gets a tile.
func heatPositive(v float64) bool { return v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) }

// squarify lays out values (largest first) in r, keeping tiles near square (Bruls, Huizing and van Wijk):
// tile i has the share of r's area that values[i] has of the sum. A value that isn't positive has an
// empty tile, and so has every value when r has no room.
func squarify(values []float64, r rect) []rect {
	out := make([]rect, len(values))
	sum := 0.0
	for _, v := range values {
		if heatPositive(v) {
			sum += v
		}
	}
	if sum <= 0 || r.W <= 0 || r.H <= 0 {
		return out
	}
	scale := r.W * r.H / sum
	idx := make([]int, 0, len(values))
	for i, v := range values {
		if heatPositive(v) {
			idx = append(idx, i)
		}
	}
	// worst is the worst aspect ratio of a row of tiles with the sum, the smallest and the largest area
	// along a side of length side.
	worst := func(sum, least, most, side float64) float64 {
		s2, side2 := sum*sum, side*side
		return max(side2*most/s2, s2/(side2*least))
	}
	free := r
	for i := 0; i < len(idx); {
		side := min(free.W, free.H)
		if side <= 0 {
			break
		}
		a := values[idx[i]] * scale
		rowSum, least, most := a, a, a
		j := i + 1
		for ; j < len(idx); j++ {
			a := values[idx[j]] * scale
			if worst(rowSum+a, min(least, a), max(most, a), side) > worst(rowSum, least, most, side) {
				break
			}
			rowSum, least, most = rowSum+a, min(least, a), max(most, a)
		}
		thick := rowSum / side
		if free.W >= free.H {
			// A column at the left of what is free, its tiles one under the other.
			thick = min(thick, free.W)
			y := free.Y
			for k := i; k < j; k++ {
				h := values[idx[k]] * scale / thick
				out[idx[k]] = rect{free.X, y, thick, h}
				y += h
			}
			free.X, free.W = free.X+thick, free.W-thick
		} else {
			thick = min(thick, free.H)
			x := free.X
			for k := i; k < j; k++ {
				w := values[idx[k]] * scale / thick
				out[idx[k]] = rect{x, free.Y, w, thick}
				x += w
			}
			free.Y, free.H = free.Y+thick, free.H-thick
		}
		i = j
	}
	return out
}

// heatBox is a tile's place on the map, in px from the map's top left, and which tile it is.
type heatBox struct {
	R    image.Rectangle
	Tile int
}

// heatGroupBox is a sector's place, with the strip at its top that has its name.
type heatGroupBox struct {
	Name     string
	R, Strip image.Rectangle
}

// heatMap is a map laid out.
type heatMap struct {
	Groups []heatGroupBox
	Boxes  []heatBox
}

// heatOther is the name of the group of the tiles without a sector on a grouped map (ours).
const heatOther = "Other"

// heatPx is r on the pixel grid, gap/2 inside its edges, so that two neighbours are gap apart. A rectangle
// with no room left is empty.
func heatPx(r rect, gap int) image.Rectangle {
	out := image.Rect(int(math.Round(r.X)), int(math.Round(r.Y)), int(math.Round(r.X+r.W)), int(math.Round(r.Y+r.H))).Inset(gap / 2)
	if out.Empty() {
		return image.Rectangle{}
	}
	return out
}

// heatLayout lays tiles out on a map of size px. With grouped, and tiles that have sectors, the sectors
// are laid out first, the one with the largest sum first, and each sector's tiles inside it under a strip
// of strip px for its name; without, the tiles have the whole map. Tiles and sectors are gap px apart.
func heatLayout(tiles []market.HeatTile, size image.Point, grouped bool, strip, gap int) heatMap {
	var m heatMap
	full := rect{W: float64(size.X), H: float64(size.Y)}
	if grouped {
		grouped = slices.ContainsFunc(tiles, func(t market.HeatTile) bool { return t.Group != "" })
	}
	if !grouped {
		values := make([]float64, len(tiles))
		for i, t := range tiles {
			values[i] = t.Size
		}
		m.Boxes = make([]heatBox, len(tiles))
		for i, r := range squarify(values, full) {
			m.Boxes[i] = heatBox{heatPx(r, gap), i}
		}
		return m
	}
	type group struct {
		name  string
		sum   float64
		tiles []int
	}
	var groups []*group
	byName := map[string]*group{}
	for i, t := range tiles {
		name := t.Group
		if name == "" {
			name = heatOther
		}
		g := byName[name]
		if g == nil {
			g = &group{name: name}
			byName[name] = g
			groups = append(groups, g)
		}
		if heatPositive(t.Size) {
			g.sum += t.Size
		}
		g.tiles = append(g.tiles, i)
	}
	slices.SortStableFunc(groups, func(a, b *group) int {
		switch {
		case a.sum > b.sum:
			return -1
		case a.sum < b.sum:
			return 1
		}
		return 0
	})
	sums := make([]float64, len(groups))
	for i, g := range groups {
		sums[i] = g.sum
	}
	m.Boxes = make([]heatBox, 0, len(tiles))
	for gi, gr := range squarify(sums, full) {
		g := groups[gi]
		box := heatGroupBox{Name: g.name, R: heatPx(gr, gap)}
		box.Strip = image.Rect(box.R.Min.X, box.R.Min.Y, box.R.Max.X, min(box.R.Min.Y+strip, box.R.Max.Y))
		m.Groups = append(m.Groups, box)
		// The tiles have what is under the strip, and reach the group's edges: the gap around the group
		// is the group's own.
		inner := rect{float64(box.R.Min.X) - float64(gap)/2, float64(box.Strip.Max.Y) - float64(gap)/2,
			float64(box.R.Dx()) + float64(gap), float64(box.R.Max.Y-box.Strip.Max.Y) + float64(gap)}
		if box.R.Empty() || box.R.Max.Y <= box.Strip.Max.Y {
			inner = rect{}
		}
		values := make([]float64, len(g.tiles))
		for k, ti := range g.tiles {
			values[k] = tiles[ti].Size
		}
		for k, r := range squarify(values, inner) {
			m.Boxes = append(m.Boxes, heatBox{heatPx(r, gap), g.tiles[k]})
		}
	}
	return m
}
