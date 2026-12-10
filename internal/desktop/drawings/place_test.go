package drawings

import (
	"testing"

	"tradecraft/internal/state"
)

func start(t *testing.T, id string) *Placing {
	t.Helper()
	p, ok := Start(id)
	if !ok {
		t.Fatalf("Start(%q) isn't ok", id)
	}
	return p
}

func TestPlacingATrendline(t *testing.T) {
	override(t, "trend", Behaviour{})
	sp := magnetSpace()
	p := start(t, "trend")
	if p.Tool().ID != "trend" || p.Set() != 0 {
		t.Fatalf("a new placing: %v, %d set", p.Tool().ID, p.Set())
	}
	if p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{}) || p.Set() != 1 {
		t.Fatalf("the first click: %d set", p.Set())
	}
	d, ok := p.Preview(sp, Pt{barX(sp, 10) + 1, 150}, Magnet{}, Mods{})
	if !ok || d.Info == nil || d.Info.ID != "trend" || len(d.Points) != 2 || d.Points[1] != (Point{10 * 3600, 150}) {
		t.Fatalf("Preview after the first click: %+v, %v", d.Points, ok)
	}
	if p.Set() != 1 {
		t.Error("Preview set a point")
	}
	if !p.Click(sp, Pt{barX(sp, 10), 150}, Magnet{}, Mods{}) {
		t.Fatal("the second click isn't the last")
	}
	got := finish(t, p, sp, "abc")
	sameJSON(t, written(t, got), []byte(`[{"id": "abc", "type": "trend",
		"points": [{"time": 18000, "price": 100}, {"time": 36000, "price": 150}], "color": "#2962ff"}]`))
	if got.Style != nil {
		t.Errorf("Finish wrote a style: %+v", got.Style)
	}
}

func TestPlacingWritesTheToolsColour(t *testing.T) {
	override(t, "rect", Behaviour{Defaults: func() Style {
		s := fallback()
		s.Line, _ = ParseColor("#9c27b0")
		return s
	}})
	sp := magnetSpace()
	p := start(t, "rect")
	p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{})
	p.Click(sp, Pt{barX(sp, 8), 100}, Magnet{}, Mods{})
	if c := finish(t, p, sp, "r").Color; c == nil || *c != "#9c27b0" {
		t.Errorf("color %v", c)
	}
}

func TestPlacingWithShiftSavesTheAnchorsPrice(t *testing.T) {
	override(t, "trend", Behaviour{})
	sp := magnetSpace()
	p := start(t, "trend")
	p.Click(sp, Pt{barX(sp, 5), 200.3}, Magnet{}, Mods{})
	anchor := sp.Price(200.3)
	// 8° from the anchor: flat, at the anchor's price exactly, on the pointer's bar.
	p.Click(sp, Pt{barX(sp, 12), 210}, Magnet{On: true}, Mods{Shift: true})
	got := finish(t, p, sp, "s")
	if *got.Points[1].Price != anchor || *got.Points[1].Time != 12*3600 {
		t.Errorf("flat: %v at %v, want %v at %v", *got.Points[1].Price, *got.Points[1].Time, anchor, 12*3600)
	}

	// Upright: the anchor's time exactly.
	p = start(t, "trend")
	p.Click(sp, Pt{barX(sp, 5) + 3, 200}, Magnet{}, Mods{})
	p.Click(sp, Pt{barX(sp, 5) + 4, 100}, Magnet{}, Mods{Shift: true})
	got = finish(t, p, sp, "u")
	if *got.Points[1].Time != *got.Points[0].Time || *got.Points[1].Price != 200 {
		t.Errorf("upright: %v", written(t, got))
	}

	// At 45°: offsets 70 and 50 are 60 each; the x then goes to its bar's middle.
	p = start(t, "trend")
	p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{})
	d, _ := p.Preview(sp, Pt{barX(sp, 12), 150}, Magnet{}, Mods{Shift: true})
	if d.Points[1] != (Point{11 * 3600, 160}) {
		t.Errorf("at 45°: %v", d.Points[1])
	}
}

func TestShiftIsForLinesOnly(t *testing.T) {
	override(t, "rect", Behaviour{})
	sp := magnetSpace()
	p := start(t, "rect")
	p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{})
	p.Click(sp, Pt{barX(sp, 12), 210}, Magnet{}, Mods{Shift: true})
	if got := finish(t, p, sp, "r"); *got.Points[1].Price != 90 {
		t.Errorf("a rectangle's corner with Shift: %v", *got.Points[1].Price)
	}
}

func TestStartAnUnbuiltTool(t *testing.T) {
	free(t, "trend")
	for _, id := range []string{"trend", "pitchfork", ""} {
		if p, ok := Start(id); ok {
			t.Errorf("Start(%q) = %+v, ok", id, p)
		}
	}
}

func TestAClickWithoutBarsSetsNothing(t *testing.T) {
	override(t, "trend", Behaviour{})
	sp := magnetSpace()
	sp.Bars = nil
	p := start(t, "trend")
	if p.Click(sp, Pt{100, 100}, Magnet{}, Mods{}) || p.Set() != 0 {
		t.Errorf("a click without bars: %d set", p.Set())
	}
	if _, ok := p.Preview(sp, Pt{100, 100}, Magnet{}, Mods{}); ok {
		t.Error("a preview without bars")
	}
}

// A one-click tool whose Finish adds what its saved form needs, as a position adds its stop's corner and target.
func TestFinishAddsWhatTheToolDoes(t *testing.T) {
	calls := 0
	override(t, "long", Behaviour{Finish: func(d *Drawing, sp Space, _ bool) {
		calls++
		p := d.Points[0]
		d.SetPoints([]Point{p, {p.Time + 10*3600, p.Price - 20}})
		d.Edit(func(r *state.Drawing) { r.Target = new(p.Price + 20) })
	}})
	sp := magnetSpace()
	p := start(t, "long")
	// Before the click, the preview is the box the click would place.
	d, ok := p.Preview(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{})
	if !ok || len(d.Points) != 2 || d.Raw.Target == nil || *d.Raw.Target != 120 {
		t.Errorf("preview: %+v, %v", d.Points, ok)
	}
	if !p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{}) {
		t.Fatal("one click doesn't place a long")
	}
	sameJSON(t, written(t, finish(t, p, sp, "l")), []byte(`[{"id": "l", "type": "long",
		"points": [{"time": 18000, "price": 100}, {"time": 54000, "price": 80}], "color": "#2962ff", "target": 120}]`))
	if calls != 2 {
		t.Errorf("the tool's Finish ran %d times, want once for the preview and once for Finish", calls)
	}
}

// finish is p.Finish, which must be ok.
func finish(t *testing.T, p *Placing, sp Space, id string) state.Drawing {
	t.Helper()
	d, ok := p.Finish(sp, id)
	if !ok {
		t.Fatalf("Finish of a %s after %d clicks isn't ok", p.Tool().ID, p.Set())
	}
	return d
}

// Finish before the last click would write a drawing with too few points, which the app can't read.
func TestFinishBeforeTheLastClick(t *testing.T) {
	override(t, "trend", Behaviour{})
	sp := magnetSpace()
	p := start(t, "trend")
	if d, ok := p.Finish(sp, "a"); ok {
		t.Errorf("Finish before any click: %+v", d)
	}
	p.Click(sp, Pt{barX(sp, 5), 200}, Magnet{}, Mods{})
	if d, ok := p.Finish(sp, "a"); ok {
		t.Errorf("Finish after one click of two: %+v", d)
	}
}
