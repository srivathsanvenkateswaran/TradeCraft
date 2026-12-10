package drawings

import (
	"math"
	"testing"
)

// trendAt is a decoded trend with the two points.
func trendAt(t *testing.T, a, b Point) Drawing {
	t.Helper()
	var d Drawing
	d.Info, _ = InfoOf("trend")
	d.Raw.Type = new("trend")
	if !d.SetPoints([]Point{a, b}) {
		t.Fatal("SetPoints")
	}
	return d
}

func TestMoveByWholeBars(t *testing.T) {
	sp := magnetSpace()
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 120})
	// 2.4 bars right and 20 dp up.
	Move(&d, sp, Pt{barX(sp, 6), 300}, Pt{barX(sp, 6) + 24, 280})
	if d.Points[0] != (Point{7 * 3600, 120}) || d.Points[1] != (Point{10 * 3600, 140}) {
		t.Errorf("after the drag: %v", d.Points)
	}
	if *d.Raw.Points[1].Time != 10*3600 {
		t.Error("Raw wasn't moved")
	}
	// Past the last bar, by steps.
	Move(&d, sp, Pt{100, 300}, Pt{200, 300})
	if d.Points[1].Time != 20*3600 {
		t.Errorf("ten bars on: %v", d.Points[1])
	}
}

func TestMoveKeepsAFraction(t *testing.T) {
	sp := magnetSpace()
	d := trendAt(t, Point{5.5 * 3600, 100}, Point{8 * 3600, 120})
	Move(&d, sp, Pt{200, 300}, Pt{220, 300})
	if d.Points[0].Time != 7.5*3600 {
		t.Errorf("a point half way between bars: %v", d.Points[0])
	}
}

func TestMoveOnALogSpace(t *testing.T) {
	sp := magnetSpace()
	sp.Log, sp.Top, sp.PerDp = true, 10000, 0.01
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 1000})
	before := sp.Y(d.Points[1].Price) - sp.Y(d.Points[0].Price)
	Move(&d, sp, Pt{200, 300}, Pt{200, 250})
	if after := sp.Y(d.Points[1].Price) - sp.Y(d.Points[0].Price); math.Abs(after-before) > 1e-9 {
		t.Errorf("on screen %v dp apart before and %v after", before, after)
	}
	// 50 dp up is half a decade: both prices times √10.
	if math.Abs(d.Points[0].Price-100*math.Sqrt(10)) > 1e-9 || math.Abs(d.Points[1].Price-1000*math.Sqrt(10)) > 1e-9 {
		t.Errorf("prices %v", d.Points)
	}
}

func TestMoveWithoutBarsDoesNothing(t *testing.T) {
	sp := magnetSpace()
	sp.Bars = nil
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 120})
	Move(&d, sp, Pt{200, 300}, Pt{260, 250})
	if d.Points[0] != (Point{5 * 3600, 100}) {
		t.Errorf("moved without bars: %v", d.Points)
	}
}

func TestMoveUsesTheTools(t *testing.T) {
	var bars, dy float64
	override(t, "trend", Behaviour{Move: func(d *Drawing, sp Space, b, y float64) { bars, dy = b, y }})
	sp := magnetSpace()
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 120})
	Move(&d, sp, Pt{200, 300}, Pt{236, 290})
	if bars != 4 || dy != -10 || d.Points[0].Time != 5*3600 {
		t.Errorf("the tool's Move got %v bars and %v dp, points %v", bars, dy, d.Points)
	}
}

func TestDragHandleUsesTheMagnet(t *testing.T) {
	sp := magnetSpace()
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 120})
	DragHandle(&d, sp, 1, Pt{barX(sp, 12) + 2, 150 - 30}, Magnet{On: true, Mode: MagnetWeak}, Mods{})
	if d.Points[1] != (Point{12 * 3600, 150}) || d.Points[0] != (Point{5 * 3600, 100}) {
		t.Errorf("after the drag: %v", d.Points)
	}
	// Past the last bar nothing snaps.
	DragHandle(&d, sp, 0, Pt{barX(sp, 22), 150 - 30}, Magnet{On: true, Mode: MagnetStrong}, Mods{})
	if d.Points[0] != (Point{22 * 3600, 180}) {
		t.Errorf("past the last bar: %v", d.Points[0])
	}
}

func TestDragHandleWithShift(t *testing.T) {
	sp := magnetSpace()
	d := trendAt(t, Point{5 * 3600, 100.25}, Point{8 * 3600, 120})
	// The first point's handle, with the second as the anchor: flat at its price.
	DragHandle(&d, sp, 0, Pt{barX(sp, 2), sp.Y(120) + 5}, Magnet{}, Mods{Shift: true})
	if d.Points[0] != (Point{2 * 3600, 120}) {
		t.Errorf("the first handle with Shift: %v", d.Points[0])
	}
	// A rectangle's handle ignores it.
	d.Info, _ = InfoOf("rect")
	DragHandle(&d, sp, 0, Pt{barX(sp, 2), sp.Y(120) + 5}, Magnet{}, Mods{Shift: true})
	if d.Points[0].Price != 115 {
		t.Errorf("a rectangle's handle with Shift: %v", d.Points[0])
	}
}

func TestDragHandleUsesTheTools(t *testing.T) {
	var got struct {
		h  int
		to Point
		at Pt
	}
	override(t, "trend", Behaviour{Drag: func(d *Drawing, sp Space, h int, to Point, at Pt, mods Mods) {
		got.h, got.to, got.at = h, to, at
	}})
	sp := magnetSpace()
	d := trendAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 120})
	DragHandle(&d, sp, 3, Pt{barX(sp, 9), 140}, Magnet{}, Mods{})
	if got.h != 3 || got.to != (Point{9 * 3600, 160}) || got.at != (Pt{barX(sp, 9), 140}) {
		t.Errorf("the tool's Drag got %+v", got)
	}
	// Without one, a handle that isn't a point does nothing.
	free(t, "trend")
	DragHandle(&d, sp, 3, Pt{barX(sp, 9), 140}, Magnet{}, Mods{})
	if d.Points[1] != (Point{8 * 3600, 120}) {
		t.Errorf("handle 3 of two points: %v", d.Points)
	}
}

// longAt is a decoded Long position: the entry, the stop's corner and the target price.
func longAt(t *testing.T, entry, stop Point, target *float64) Drawing {
	t.Helper()
	var d Drawing
	d.Info, _ = InfoOf("long")
	d.Raw.Type = new("long")
	d.Raw.Target = target
	if !d.SetPoints([]Point{entry, stop}) {
		t.Fatal("SetPoints")
	}
	return d
}

// Measurements 25.1: on a log scale a position's entry moves with the pointer, and its stop and target
// keep their distance from it in price.
func TestMoveAPositionKeepsItsPriceDistances(t *testing.T) {
	sp := magnetSpace()
	sp.Log, sp.Top, sp.PerDp = true, 10000, 0.01
	d := longAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 80}, new(150.0))
	Move(&d, sp, Pt{200, 300}, Pt{220, 250})
	entry := 100 * math.Sqrt(10) // 50 dp up is half a decade
	delta := entry - 100
	if math.Abs(d.Points[0].Price-entry) > 1e-9 || d.Points[0].Time != 7*3600 {
		t.Errorf("the entry: %v", d.Points[0])
	}
	if math.Abs(d.Points[1].Price-(80+delta)) > 1e-9 || d.Points[1].Time != 10*3600 {
		t.Errorf("the stop's corner: %v", d.Points[1])
	}
	if d.Raw.Target == nil || math.Abs(*d.Raw.Target-(150+delta)) > 1e-9 {
		t.Errorf("the target: %v", d.Raw.Target)
	}
	// On a linear scale too, the target moves as far as the entry.
	sp = magnetSpace()
	d = longAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 80}, new(150.0))
	Move(&d, sp, Pt{200, 300}, Pt{200, 280})
	if d.Points[0].Price != 120 || d.Points[1].Price != 100 || *d.Raw.Target != 170 {
		t.Errorf("on a linear scale: %v, target %v", d.Points, *d.Raw.Target)
	}
	// A position without a target gets the one it was drawn with, twice the risk from the entry (Task D50:
	// the first edit of a browser's position writes its target).
	d = longAt(t, Point{5 * 3600, 100}, Point{8 * 3600, 80}, nil)
	Move(&d, sp, Pt{200, 300}, Pt{200, 280})
	if d.Raw.Target == nil || *d.Raw.Target != 160 || d.Points[1].Price != 100 {
		t.Errorf("without a target: %v, target %v", d.Points, d.Raw.Target)
	}
}
