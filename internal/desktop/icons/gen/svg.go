package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// What a segment is. The values are the letters the generated table has.
const (
	move      = 'M' // one point: where a subpath starts
	line      = 'L' // one point: where the line ends
	cubic     = 'C' // three points: two control points and the end
	closePath = 'Z' // no point: a line back to the subpath's start
)

type point struct{ x, y float64 }

type segment struct {
	verb byte
	pts  [3]point
}

// icon is one source file: what it draws, in the units of its box.
type icon struct {
	box    float64 // the side of the viewBox
	stroke float64
	segs   []segment
}

// The icon families: the side of the box and the stroke width that goes with it.
var families = map[string]string{
	"0 0 24 24": "1.6", // the browser UI's (web/css/app.css, svg)
	"0 0 28 28": "1",   // TradingView's toolbar language, from stage 2
	"0 0 21 21": "1",   // the Layout setup menu's grid pictures, 21 × 19 at most (measurements 31.2)
}

// What the root element may say besides its box and stroke width, so that a source file looks in a
// browser as it does in the app. Draw strokes with round caps and joins and fills nothing, whatever the
// file says, so nothing else is accepted.
var rootAttrs = map[string]string{
	"xmlns": "http://www.w3.org/2000/svg", "fill": "none", "stroke": "currentColor",
	"stroke-linecap": "round", "stroke-linejoin": "round",
}

// parseSVG reads one source file. Its errors start with file.
func parseSVG(file string, data []byte) (icon, error) {
	ic, err := parseDocument(data)
	if err != nil {
		return icon{}, fmt.Errorf("%s: %w", file, err)
	}
	return ic, nil
}

func parseDocument(data []byte) (icon, error) {
	var ic icon
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return icon{}, err
		}
		switch tok := tok.(type) {
		case xml.StartElement:
			depth++
			name := tok.Name.Local
			attrs := map[string]string{}
			for _, a := range tok.Attr {
				key := a.Name.Local
				if a.Name.Space != "" && a.Name.Space != "xmlns" {
					key = a.Name.Space + ":" + key
				}
				if _, dup := attrs[key]; dup {
					return icon{}, fmt.Errorf("<%s> has %s twice", name, key)
				}
				attrs[key] = a.Value
			}
			switch {
			case depth == 1 && name == "svg":
				if err := ic.readRoot(attrs); err != nil {
					return icon{}, err
				}
			case depth == 1:
				return icon{}, fmt.Errorf("the root element is <%s>, not <svg>", name)
			case depth == 2:
				segs, err := parseShape(name, attrs)
				if err != nil {
					return icon{}, err
				}
				ic.segs = append(ic.segs, segs...)
			default:
				return icon{}, fmt.Errorf("<%s> is inside another element", name)
			}
		case xml.EndElement:
			depth--
		case xml.CharData:
			if text := strings.TrimSpace(string(tok)); text != "" {
				return icon{}, fmt.Errorf("text %q", text)
			}
		case xml.Comment, xml.ProcInst:
		default:
			return icon{}, fmt.Errorf("unexpected %T", tok)
		}
	}
	if ic.box == 0 {
		return icon{}, errors.New("no <svg> element")
	}
	if len(ic.segs) == 0 {
		return icon{}, errors.New("nothing is drawn")
	}
	if err := ic.check(); err != nil {
		return icon{}, err
	}
	return ic, nil
}

func (ic *icon) readRoot(attrs map[string]string) error {
	viewBox := strings.Join(strings.Fields(attrs["viewBox"]), " ")
	width, ok := families[viewBox]
	if !ok {
		return fmt.Errorf("viewBox %q is none of 0 0 24 24, 0 0 28 28 and 0 0 21 21", attrs["viewBox"])
	}
	if attrs["stroke-width"] != width {
		return fmt.Errorf("stroke-width is %q, and %s goes with viewBox %s", attrs["stroke-width"], width, viewBox)
	}
	for key, value := range attrs {
		if key == "viewBox" || key == "stroke-width" {
			continue
		}
		if want, ok := rootAttrs[key]; !ok || value != want {
			return fmt.Errorf("<svg> has %s=%q, which the generator doesn't apply", key, value)
		}
	}
	ic.box, _ = strconv.ParseFloat(strings.Fields(viewBox)[2], 64)
	ic.stroke, _ = strconv.ParseFloat(width, 64)
	return nil
}

// check refuses what can't be an icon of this family: a line that leaves the box, where Draw's square
// ends; a segment without length, which has no direction to stroke along; and a subpath that has no
// segment at all, such as "M5 5" or "M12 17z", which would draw nothing.
func (ic *icon) check() error {
	const slack = 1e-6 // what the sums of an arc may be off by
	inside := func(p point) error {
		if p.x < -slack || p.y < -slack || p.x > ic.box+slack || p.y > ic.box+slack {
			return fmt.Errorf("(%.4g, %.4g) is outside the box of %g", p.x, p.y, ic.box)
		}
		return nil
	}
	var at, start point
	drawn := true // whether the subpath has a segment
	for i, s := range ic.segs {
		end := at
		switch s.verb {
		case move:
			if !drawn {
				return fmt.Errorf("the subpath at (%g, %g) draws nothing", start.x, start.y)
			}
			start, end, drawn = s.pts[0], s.pts[0], false
		case line:
			end = s.pts[0]
		case cubic:
			end = s.pts[2]
			// A curve can leave the box between ends that are inside it.
			for t := 1; t < 32; t++ {
				if err := inside(bezier(at, s.pts[0], s.pts[1], end, float64(t)/32)); err != nil {
					return err
				}
			}
		case closePath:
			end = start
		}
		if err := inside(end); err != nil {
			return err
		}
		empty := s.verb == line && end == at ||
			s.verb == cubic && s.pts[0] == at && s.pts[1] == at && end == at
		if empty {
			return fmt.Errorf("a segment at (%g, %g) has no length", at.x, at.y)
		}
		// Closing draws a line only from somewhere else than the start.
		drawn = drawn || s.verb == line || s.verb == cubic || s.verb == closePath && end != at
		if last := i == len(ic.segs)-1; last && !drawn {
			return fmt.Errorf("the subpath at (%g, %g) draws nothing", start.x, start.y)
		}
		at = end
	}
	return nil
}

// parseShape reads one drawing element. Every attribute has to be one of its geometry: a transform,
// a fill or a stroke of its own would be dropped, and the icon drawn differently from its source.
func parseShape(name string, attrs map[string]string) ([]segment, error) {
	var keys []string
	switch name {
	case "path":
		keys = []string{"d"}
	case "circle":
		keys = []string{"cx", "cy", "r"}
	case "line":
		keys = []string{"x1", "y1", "x2", "y2"}
	case "rect":
		keys = []string{"x", "y", "width", "height", "rx"}
	case "polyline":
		keys = []string{"points"}
	default:
		return nil, fmt.Errorf("<%s> isn't one of path, circle, line, rect and polyline", name)
	}
	for key := range attrs {
		known := false
		for _, k := range keys {
			known = known || k == key
		}
		if !known {
			return nil, fmt.Errorf("<%s> has %s, which the generator doesn't apply", name, key)
		}
	}
	var err error
	num := func(key string, optional bool) float64 {
		s, ok := attrs[key]
		if !ok && optional {
			return 0
		}
		v, e := strconv.ParseFloat(s, 64)
		if e != nil || math.IsInf(v, 0) || math.IsNaN(v) {
			err = errors.Join(err, fmt.Errorf("<%s> has %s=%q, which isn't a number", name, key, s))
		}
		return v
	}
	var segs []segment
	switch name {
	case "path":
		d, ok := attrs["d"]
		if !ok {
			return nil, errors.New("<path> has no d")
		}
		if segs, err = parsePath(d); err != nil {
			return nil, fmt.Errorf("<path d=%q>: %w", d, err)
		}
	case "circle":
		cx, cy, r := num("cx", true), num("cy", true), num("r", false)
		if err == nil && r <= 0 {
			err = fmt.Errorf("<circle> has the radius %g", r)
		}
		p := pathBuilder{}
		p.moveTo(point{cx + r, cy})
		p.arcTo(r, r, 0, false, true, point{cx, cy + r})
		p.arcTo(r, r, 0, false, true, point{cx - r, cy})
		p.arcTo(r, r, 0, false, true, point{cx, cy - r})
		p.arcTo(r, r, 0, false, true, point{cx + r, cy})
		p.close()
		segs = p.segs
	case "line":
		p := pathBuilder{}
		p.moveTo(point{num("x1", true), num("y1", true)})
		p.lineTo(point{num("x2", true), num("y2", true)})
		segs = p.segs
	case "rect":
		x, y, w, h, r := num("x", true), num("y", true), num("width", false), num("height", false), num("rx", true)
		if err == nil && (w <= 0 || h <= 0 || r < 0) {
			err = fmt.Errorf("<rect> is %g by %g with the radius %g", w, h, r)
		}
		r = min(r, w/2, h/2)
		p := pathBuilder{}
		p.moveTo(point{x + r, y})
		for _, side := range [4]struct{ to, corner point }{
			{point{x + w - r, y}, point{x + w, y + r}},
			{point{x + w, y + h - r}, point{x + w - r, y + h}},
			{point{x + r, y + h}, point{x, y + h - r}},
			{point{x, y + r}, point{x + r, y}},
		} {
			// A side between two corners that meet has no length, and closing draws the last side of a
			// rectangle with square corners.
			if side.to != p.at && side.to != p.start {
				p.lineTo(side.to)
			}
			if r > 0 {
				p.arcTo(r, r, 0, false, true, side.corner)
			}
		}
		p.close()
		segs = p.segs
	case "polyline":
		fields := strings.FieldsFunc(attrs["points"], func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' })
		if len(fields) < 4 || len(fields)%2 != 0 {
			return nil, fmt.Errorf("<polyline points=%q> has %d numbers", attrs["points"], len(fields))
		}
		p := pathBuilder{}
		for i := 0; i < len(fields); i += 2 {
			x, ex := strconv.ParseFloat(fields[i], 64)
			y, ey := strconv.ParseFloat(fields[i+1], 64)
			if ex != nil || ey != nil || math.IsInf(x, 0) || math.IsInf(y, 0) || math.IsNaN(x) || math.IsNaN(y) {
				return nil, fmt.Errorf("<polyline points=%q>: %q %q isn't a point", attrs["points"], fields[i], fields[i+1])
			}
			if i == 0 {
				p.moveTo(point{x, y})
			} else {
				p.lineTo(point{x, y})
			}
		}
		segs = p.segs
	}
	return segs, err
}

// pathBuilder collects segments as a pen moves.
type pathBuilder struct {
	segs  []segment
	at    point // the pen
	start point // of the subpath
	open  bool  // whether the subpath has its move
}

func (p *pathBuilder) moveTo(to point) {
	p.segs = append(p.segs, segment{move, [3]point{to}})
	p.at, p.start, p.open = to, to, true
}

// begin starts a subpath where the last one was closed, if the path draws on without a move.
func (p *pathBuilder) begin() {
	if !p.open {
		p.moveTo(p.start)
	}
}

func (p *pathBuilder) lineTo(to point) {
	p.begin()
	p.segs = append(p.segs, segment{line, [3]point{to}})
	p.at = to
}

func (p *pathBuilder) cubicTo(c1, c2, to point) {
	p.begin()
	p.segs = append(p.segs, segment{cubic, [3]point{c1, c2, to}})
	p.at = to
}

func (p *pathBuilder) quadTo(c, to point) {
	from := p.at
	p.cubicTo(
		point{from.x + 2*(c.x-from.x)/3, from.y + 2*(c.y-from.y)/3},
		point{to.x + 2*(c.x-to.x)/3, to.y + 2*(c.y-to.y)/3},
		to,
	)
}

func (p *pathBuilder) close() {
	p.begin()
	p.segs = append(p.segs, segment{verb: closePath})
	p.at, p.open = p.start, false
}

// arcTo appends an SVG arc from the pen to to as cubics of a quarter turn at most. The steps are those
// of the SVG specification's implementation notes ("Conversion from endpoint to center
// parameterization"). The last cubic ends at to itself, not at where the sums come out.
func (p *pathBuilder) arcTo(rx, ry, rotation float64, large, sweep bool, to point) {
	from := p.at
	if from == to {
		return
	}
	rx, ry = math.Abs(rx), math.Abs(ry)
	if rx == 0 || ry == 0 {
		p.lineTo(to)
		return
	}
	sin, cos := math.Sincos(rotation * math.Pi / 180)
	// The ends seen from their middle, in the ellipse's own axes.
	dx, dy := (from.x-to.x)/2, (from.y-to.y)/2
	x1, y1 := cos*dx+sin*dy, -sin*dx+cos*dy
	// Radii too small to reach from one end to the other grow until they do.
	if l := x1*x1/(rx*rx) + y1*y1/(ry*ry); l > 1 {
		rx, ry = rx*math.Sqrt(l), ry*math.Sqrt(l)
	}
	k := math.Sqrt(max(0, (rx*rx*ry*ry-rx*rx*y1*y1-ry*ry*x1*x1)/(rx*rx*y1*y1+ry*ry*x1*x1)))
	if large == sweep {
		k = -k
	}
	cx1, cy1 := k*rx*y1/ry, -k*ry*x1/rx
	cx, cy := cos*cx1-sin*cy1+(from.x+to.x)/2, sin*cx1+cos*cy1+(from.y+to.y)/2
	a0 := math.Atan2((y1-cy1)/ry, (x1-cx1)/rx)
	turn := math.Atan2((-y1-cy1)/ry, (-x1-cx1)/rx) - a0
	if sweep && turn < 0 {
		turn += 2 * math.Pi
	} else if !sweep && turn > 0 {
		turn -= 2 * math.Pi
	}
	n := max(1, int(math.Ceil(math.Abs(turn)/(math.Pi/2)-1e-9)))
	step := turn / float64(n)
	handle := 4.0 / 3 * math.Tan(step/4) // how far the control points are along the tangents
	on := func(a float64) (at, along point) {
		s, c := math.Sincos(a)
		return point{cx + rx*cos*c - ry*sin*s, cy + rx*sin*c + ry*cos*s}, point{-rx*cos*s - ry*sin*c, -rx*sin*s + ry*cos*c}
	}
	at, along := on(a0)
	at = from
	for i := 1; i <= n; i++ {
		next, nextAlong := on(a0 + float64(i)*step)
		if i == n {
			next = to
		}
		p.cubicTo(
			point{at.x + handle*along.x, at.y + handle*along.y},
			point{next.x - handle*nextAlong.x, next.y - handle*nextAlong.y},
			next,
		)
		at, along = next, nextAlong
	}
}

// bezier is the point at t of the cubic from p0 to p3.
func bezier(p0, p1, p2, p3 point, t float64) point {
	u := 1 - t
	a, b, c, d := u*u*u, 3*u*u*t, 3*u*t*t, t*t*t
	return point{a*p0.x + b*p1.x + c*p2.x + d*p3.x, a*p0.y + b*p1.y + c*p2.y + d*p3.y}
}

// parsePath reads the d of a <path>: the commands M L H V C S Q A Z and their relative forms. T isn't
// read, nor anything else.
func parsePath(d string) ([]segment, error) {
	sc := scanner{s: d}
	var p pathBuilder
	var cmd byte      // the command being repeated
	var control point // the last control point of the cubic before, for S
	var afterCubic bool
	for {
		sc.skipSpace()
		if sc.done() {
			break
		}
		repeated := true
		if c := sc.s[sc.i]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			if !strings.ContainsRune("MmLlHhVvCcSsQqAaZz", rune(c)) {
				return nil, fmt.Errorf("the command %c at %d isn't one of M L H V C S Q A Z", c, sc.i)
			}
			cmd, repeated = c, false
			sc.i++
		}
		switch {
		case cmd == 0:
			return nil, fmt.Errorf("the path starts with %q, not a command", sc.rest())
		case len(p.segs) == 0 && cmd != 'M' && cmd != 'm':
			return nil, fmt.Errorf("the path starts with %c, not a move", cmd)
		case repeated && (cmd == 'Z' || cmd == 'z'):
			return nil, fmt.Errorf("%q after z", sc.rest())
		case repeated && cmd == 'M':
			cmd = 'L' // more points after a move are lines
		case repeated && cmd == 'm':
			cmd = 'l'
		}
		relative := cmd >= 'a'
		var origin point
		if relative {
			origin = p.at
		}
		pt := func() point {
			x, y := sc.number(), sc.number()
			return point{origin.x + x, origin.y + y}
		}
		wasCubic := afterCubic
		afterCubic = false
		switch cmd &^ 0x20 { // the capital
		case 'M':
			to := pt()
			if sc.err == nil {
				p.moveTo(to)
			}
		case 'L':
			to := pt()
			if sc.err == nil {
				p.lineTo(to)
			}
		case 'H':
			x := origin.x + sc.number()
			if sc.err == nil {
				p.lineTo(point{x, p.at.y})
			}
		case 'V':
			y := origin.y + sc.number()
			if sc.err == nil {
				p.lineTo(point{p.at.x, y})
			}
		case 'C':
			c1, c2, to := pt(), pt(), pt()
			if sc.err == nil {
				p.cubicTo(c1, c2, to)
				control, afterCubic = c2, true
			}
		case 'S':
			// The first control point mirrors the last one of the cubic before, or is the pen.
			c1 := p.at
			if wasCubic {
				c1 = point{2*p.at.x - control.x, 2*p.at.y - control.y}
			}
			c2, to := pt(), pt()
			if sc.err == nil {
				p.cubicTo(c1, c2, to)
				control, afterCubic = c2, true
			}
		case 'Q':
			c, to := pt(), pt()
			if sc.err == nil {
				p.quadTo(c, to)
			}
		case 'A':
			rx, ry, rotation := sc.number(), sc.number(), sc.number()
			large, sweep := sc.flag(), sc.flag()
			to := pt()
			if sc.err == nil {
				p.arcTo(rx, ry, rotation, large, sweep, to)
			}
		case 'Z':
			p.close()
		}
		if sc.err != nil {
			return nil, fmt.Errorf("%c: %w", cmd, sc.err)
		}
	}
	if len(p.segs) == 0 {
		return nil, errors.New("the path is empty")
	}
	return p.segs, nil
}

// scanner reads the numbers of path data, which need nothing between them where a sign or a second
// point starts the next one: "l5-6", ".5.5". The first thing it can't read stays in err.
type scanner struct {
	s   string
	i   int
	err error
}

func (sc *scanner) done() bool { return sc.i >= len(sc.s) }

func (sc *scanner) rest() string { return sc.s[sc.i:min(len(sc.s), sc.i+12)] }

func (sc *scanner) skipSpace() {
	for !sc.done() && strings.IndexByte(" \t\r\n,", sc.s[sc.i]) >= 0 {
		sc.i++
	}
}

func (sc *scanner) number() float64 {
	if sc.err != nil {
		return 0
	}
	sc.skipSpace()
	start := sc.i
	digits := func() int {
		from := sc.i
		for !sc.done() && sc.s[sc.i] >= '0' && sc.s[sc.i] <= '9' {
			sc.i++
		}
		return sc.i - from
	}
	if !sc.done() && (sc.s[sc.i] == '-' || sc.s[sc.i] == '+') {
		sc.i++
	}
	n := digits()
	if !sc.done() && sc.s[sc.i] == '.' {
		sc.i++
		n += digits()
	}
	if n > 0 && !sc.done() && (sc.s[sc.i] == 'e' || sc.s[sc.i] == 'E') {
		sc.i++
		if !sc.done() && (sc.s[sc.i] == '-' || sc.s[sc.i] == '+') {
			sc.i++
		}
		if digits() == 0 {
			n = 0
		}
	}
	v, err := strconv.ParseFloat(sc.s[start:sc.i], 64)
	if n == 0 || err != nil || math.IsInf(v, 0) {
		sc.i = start
		sc.err = fmt.Errorf("%q at %d isn't a number", sc.rest(), start)
		return 0
	}
	return v
}

// flag reads one of an arc's two flags: a single 0 or 1, which may have the next number right after it.
func (sc *scanner) flag() bool {
	if sc.err != nil {
		return false
	}
	sc.skipSpace()
	if sc.done() || sc.s[sc.i] != '0' && sc.s[sc.i] != '1' {
		sc.err = fmt.Errorf("%q at %d isn't an arc's flag, 0 or 1", sc.rest(), sc.i)
		return false
	}
	sc.i++
	return sc.s[sc.i-1] == '1'
}
