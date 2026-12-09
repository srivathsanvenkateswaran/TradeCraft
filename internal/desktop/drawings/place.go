package drawings

import "tradecraft/internal/state"

// Placing is a drawing being placed: its tool, and the points its clicks have set so far.
type Placing struct {
	info   *Info
	points []Point
	// Dark is the theme the drawing is made in, which a tool whose colours are the theme's writes out: a
	// Note's (overview, decision 24).
	Dark bool
}

// Start begins placing a drawing of the tool id. It is false for a tool that isn't built.
func Start(id string) (*Placing, bool) {
	info, ok := InfoOf(id)
	if !ok || !Built(id) {
		return nil, false
	}
	return &Placing{info: info}, true
}

// Tool is the tool being placed.
func (p *Placing) Tool() *Info { return p.info }

// Set is how many points the clicks have set.
func (p *Placing) Set() int { return len(p.points) }

// Click sets the next point at `at`, and is true when that was the tool's last click. A click without bars
// sets nothing.
func (p *Placing) Click(sp Space, at Pt, m Magnet, mods Mods) (done bool) {
	if p.done() {
		return true
	}
	pt, ok := p.next(sp, at, m, mods)
	if !ok {
		return false
	}
	p.points = append(p.points, pt)
	return p.done()
}

func (p *Placing) done() bool { return len(p.points) >= p.info.Clicks }

// next is the point a click at `at` would set. Shift holds the last point of a two-click tool of the Lines
// section to 0°, 45° or 90° from the first (25.1); other tools ignore it in stage 2.
func (p *Placing) next(sp Space, at Pt, m Magnet, mods Mods) (Point, bool) {
	if mods.Shift && len(p.points) == 1 && p.info.Clicks == 2 && constrained(p.info.ID) {
		return shifted(sp, p.points[0], at, m, mods)
	}
	return Snap(sp, at, m, mods)
}

// constrained is whether Shift holds a tool's second point to an angle: the Lines section's two-click tools.
func constrained(id string) bool { return id == "trend" || id == "ray" || id == "extended" }

// Preview is the drawing as it would be with the next click at `at`; when that click would be the last, the
// tool's Finish has made it what Finish would write. It is false without bars, and after the last click.
func (p *Placing) Preview(sp Space, at Pt, m Magnet, mods Mods) (Drawing, bool) {
	if p.done() {
		return Drawing{}, false
	}
	pt, ok := p.next(sp, at, m, mods)
	if !ok {
		return Drawing{}, false
	}
	points := append(append(make([]Point, 0, len(p.points)+1), p.points...), pt)
	return p.drawing(sp, "", points, len(points) == p.info.Clicks), true
}

// Finish is the drawing to save after the last click: its id, type, points and colour, the tool's default
// line colour (overview, decision 4), and whatever the tool's Finish adds. It is false before the last
// click, when the drawing would have too few points to be read.
func (p *Placing) Finish(sp Space, id string) (state.Drawing, bool) {
	if !p.done() {
		return state.Drawing{}, false
	}
	return p.drawing(sp, id, p.points, true).Raw, true
}

func (p *Placing) drawing(sp Space, id string, points []Point, last bool) Drawing {
	d := Drawing{Info: p.info}
	if id != "" {
		d.Raw.ID = new(id)
	}
	d.Raw.Type = new(p.info.ID)
	d.SetPoints(points)
	d.Raw.Color = new(FormatColor(defaults(p.info.ID).Line))
	if b := behaviourOf(p.info.ID); last && b != nil && b.Finish != nil {
		b.Finish(&d, sp, Look{Dark: p.Dark})
	}
	return d
}

// defaults is a tool's default style, or the fallback for a tool without them.
func defaults(id string) Style {
	if b := behaviourOf(id); b != nil && b.Defaults != nil {
		return b.Defaults()
	}
	return fallback()
}
