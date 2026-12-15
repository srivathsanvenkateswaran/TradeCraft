package shell

import (
	"encoding/json"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/state"
)

// The keys a toolbar control or a dialog row names (drawings.Control.Key, drawings.Row.Key), read from a
// drawing and written to its saved form. A key that isn't saved reads as the tool's default; a write sets
// the key and nothing beside it, but for the fill that the first line colour of a drawing with a fill
// writes too (overview, decision 5).

// The Inputs tab's defaults, measured on a position (measurements 25.4). The leverage is 10,000, as PR 8's
// positions have it (30.4, P); the quantity's precision wasn't read (P): 0 for "Default".
var inputDefaults = map[string]any{
	"accountSize": 1000.0, "lotSize": 1.0, "risk": 25.0, "riskUnit": "percent", "leverage": 10000.0, "qtyPrecision": 0.0,
}

// toolKeyValue and toolSetKey read and write the keys a tool has of its own beside the style keys every tool
// has: a Parallel channel's "offset", a Fib retracement's "style.levels…" and "colorVisible", a Text's colour
// (drawings.KeyValue and drawings.SetKey). styleValue and setStyle ask them first. They are variables for the
// tests that give a tool keys of their own.
var toolKeyValue, toolSetKey = drawings.KeyValue, drawings.SetKey

// dashNames is how state.json writes a line's style.
var dashNames = [...]string{drawings.Solid: "solid", drawings.Dashed: "dashed", drawings.Dotted: "dotted"}

// styleValue reads the key a control or a row names from a drawing, with the tool's default when it isn't
// saved: a color.NRGBA for a colour, a float64 for a number, a point's price or time, and a string for the
// text, the line's style and the risk's unit. It is nil for a key it doesn't know.
func styleValue(d *drawings.Drawing, key string) any {
	if v, ok := toolKeyValue(d, key); ok {
		return v
	}
	st := d.Style()
	switch key {
	case "color":
		return st.Line
	case "style.fill":
		return st.Fill
	case "style.textColor":
		return st.Text
	case "style.stopColor":
		return st.Stop
	case "style.targetColor":
		return st.Target
	case "style.width":
		return st.Width
	case "style.fontSize":
		return st.FontSize
	case "style.dash":
		return dashNames[st.Dash]
	case "style.textAlign":
		// As saved, "top center", or "" for the tool's default (its RowAlign's Options).
		if d.Raw.Style != nil && d.Raw.Style.TextAlign != nil {
			return *d.Raw.Style.TextAlign
		}
		return ""
	case "text":
		if d.Raw.Text != nil {
			return *d.Raw.Text
		}
		return ""
	case "target":
		if d.Raw.Target != nil {
			return *d.Raw.Target
		}
		return 0.0
	}
	if name, ok := strings.CutPrefix(key, "inputs."); ok {
		return inputValue(d.Raw.Inputs, name)
	}
	if name, ok := strings.CutPrefix(key, "style."); ok {
		return extraStyle(d.Raw.Style, name)
	}
	if i, part, ok := pointKey(key); ok {
		if i >= len(d.Points) {
			return nil
		}
		if part == "time" {
			return d.Points[i].Time
		}
		return d.Points[i].Price
	}
	return nil
}

// keyValue is styleValue for a drawing on the chart: a position's levels, as prices and in price steps, are
// read in the space the drawing is drawn in (drawings.LevelKeyValue).
func (s *Shell) keyValue(d *drawings.Drawing, key string) any {
	if sp, ok := s.chart.DrawingSpace(d.ID()); ok {
		if v, ok := drawings.LevelKeyValue(d, sp, key); ok {
			return v
		}
	}
	return styleValue(d, key)
}

// withKey is withStyle for a drawing on the chart: a position's level is set through drawings.SetLevelKey in
// the drawing's space, which keeps the target and the stop on their sides of the entry and writes rr.
func (s *Shell) withKey(raw state.Drawing, key string, v any) state.Drawing {
	if e, ok := v.(templateEdit); ok && key == templateKey {
		return withTemplate(raw, e)
	}
	if f, ok := v.(float64); ok && raw.ID != nil {
		if sp, ok := s.chart.DrawingSpace(*raw.ID); ok {
			if d, ok := drawings.Decode(raw); ok && drawings.SetLevelKey(&d, sp, key, f) {
				return d.Raw
			}
		}
	}
	return withStyle(raw, key, v)
}

// extraStyle is a key of the style that schema v2 doesn't name, as its JSON says: a switch that a dialog's
// check box sets ("fillVisible", P) is on when it isn't saved.
func extraStyle(st *state.Style, name string) any {
	if st != nil {
		if raw, ok := st.Extra[name]; ok {
			var v any
			if json.Unmarshal(raw, &v) == nil {
				return v
			}
		}
	}
	if strings.HasSuffix(name, "Visible") {
		return true
	}
	return nil
}

// inputValue is an input of a position's Inputs tab, or its default.
func inputValue(in *state.Inputs, name string) any {
	if in != nil {
		var f *float64
		switch name {
		case "accountSize":
			f = in.AccountSize
		case "lotSize":
			f = in.LotSize
		case "risk":
			f = in.Risk
		case "leverage":
			f = in.Leverage
		case "qtyPrecision":
			f = in.QtyPrecision
		case "riskUnit":
			if in.RiskUnit != nil {
				return *in.RiskUnit
			}
		}
		if f != nil {
			return *f
		}
	}
	return inputDefaults[name]
}

// pointKey reads "points.N.price" and "points.N.time".
func pointKey(key string) (i int, part string, ok bool) {
	rest, ok := strings.CutPrefix(key, "points.")
	if !ok {
		return 0, "", false
	}
	n, part, ok := strings.Cut(rest, ".")
	if !ok || part != "price" && part != "time" {
		return 0, "", false
	}
	i, err := strconv.Atoi(n)
	if err != nil || i < 0 {
		return 0, "", false
	}
	return i, part, true
}

// setStyle writes the key to the drawing's saved form. A value equal to what an absent key reads as is still
// written: the user chose it. raw's style, inputs and points are copied before they are changed, so a
// drawing that shares them with raw, as a list's copy does, keeps its own.
func setStyle(raw *state.Drawing, key string, v any) {
	if setToolKey(raw, key, v) {
		return
	}
	style := func() *state.Style {
		st := state.Style{}
		if raw.Style != nil {
			st = *raw.Style
		}
		raw.Style = &st
		return raw.Style
	}
	colour := func() *string {
		c, _ := v.(color.NRGBA)
		return new(drawings.FormatColor(c))
	}
	num := func() *float64 {
		f, _ := v.(float64)
		return new(f)
	}
	switch key {
	case "color":
		raw.Color = colour()
	case "style.fill":
		style().Fill = colour()
	case "style.textColor":
		style().TextColor = colour()
	case "style.stopColor":
		style().StopColor = colour()
	case "style.targetColor":
		style().TargetColor = colour()
	case "style.width":
		style().Width = num()
	case "style.fontSize":
		style().FontSize = num()
	case "style.dash":
		s, _ := v.(string)
		style().Dash = new(s)
	case "style.textAlign":
		s, _ := v.(string)
		style().TextAlign = new(s)
	case "text":
		s, _ := v.(string)
		raw.Text = new(s)
	case "target":
		raw.Target = num()
	default:
		if name, ok := strings.CutPrefix(key, "inputs."); ok {
			setInput(raw, name, v)
		} else if name, ok := strings.CutPrefix(key, "style."); ok {
			st := style()
			st.Extra = maps.Clone(st.Extra)
			if st.Extra == nil {
				st.Extra = map[string]json.RawMessage{}
			}
			if c, ok := v.(color.NRGBA); ok {
				v = drawings.FormatColor(c) // as a browser reads a colour, not Go's struct
			}
			if b, err := json.Marshal(v); err == nil {
				st.Extra[name] = b
			}
		} else if i, part, ok := pointKey(key); ok && i < len(raw.Points) {
			raw.Points = slices.Clone(raw.Points)
			p := &raw.Points[i]
			p.Extra = maps.Clone(p.Extra)
			delete(p.Extra, part) // a value of the key that didn't fit, which this one replaces
			if part == "time" {
				p.Time = num()
			} else {
				p.Price = num()
			}
		}
	}
}

// setInput writes an input of a position's Inputs tab.
func setInput(raw *state.Drawing, name string, v any) {
	in := state.Inputs{}
	if raw.Inputs != nil {
		in = *raw.Inputs
	}
	raw.Inputs = &in
	f, _ := v.(float64)
	switch name {
	case "accountSize":
		in.AccountSize = new(f)
	case "lotSize":
		in.LotSize = new(f)
	case "risk":
		in.Risk = new(f)
	case "leverage":
		in.Leverage = new(f)
	case "qtyPrecision":
		in.QtyPrecision = new(f)
	case "riskUnit":
		s, _ := v.(string)
		in.RiskUnit = new(s)
	}
}

// hasFill is whether a tool has a fill of its own to set: a control or a row of it writes style.fill.
func hasFill(id string) bool {
	b, ok := drawings.BehaviourOf(id)
	if !ok {
		return false
	}
	for _, c := range b.Toolbar {
		if c.Key == "style.fill" {
			return true
		}
	}
	for _, tab := range b.Settings {
		for _, r := range tab.Rows {
			if r.Key == "style.fill" {
				return true
			}
		}
	}
	return false
}

// setLineColor writes a drawing's line colour, as setStyle does, and before it, the first time, the fill
// the drawing had, for a tool with a fill that wasn't saved: the fill follows the line until it is saved,
// and from then on the two are apart, as on TradingView (overview, decision 5).
func setLineColor(raw *state.Drawing, c color.NRGBA) {
	if raw.Type != nil && hasFill(*raw.Type) && (raw.Style == nil || raw.Style.Fill == nil) {
		if d, ok := drawings.Decode(*raw); ok {
			setStyle(raw, "style.fill", d.Style().Fill)
		}
	}
	setStyle(raw, "color", c)
}

// setToolKey writes a key of the tool's own through toolSetKey, on a copy of raw's style and points, so
// that a list's copy that shares them with raw keeps its own. It is false for a key the tool doesn't have.
func setToolKey(raw *state.Drawing, key string, v any) bool {
	cp := *raw
	if raw.Style != nil {
		st := *raw.Style
		st.Levels = slices.Clone(st.Levels)
		st.Extra = maps.Clone(st.Extra)
		cp.Style = &st
	}
	cp.Points = slices.Clone(raw.Points)
	if !toolSetKey(&cp, key, v) {
		return false
	}
	*raw = cp
	return true
}

// styleKeys are the keys of a tool's style that its next drawing starts from: the line colour and the
// style's named keys (30.3), and whether the fill shows (the dialog's Background). Never the points, the text,
// a position's target or inputs, nor another key of the style that schema v2 doesn't name.
var styleKeys = map[string]bool{
	"color": true, "style.width": true, "style.dash": true, "style.fill": true, "style.textColor": true,
	"style.fontSize": true, "style.stopColor": true, "style.targetColor": true, "style.textAlign": true,
	"style.fillVisible": true,
}

// isStyleKey is whether a key is one of styleKeys.
func isStyleKey(key string) bool { return styleKeys[key] }

// ToolStyle is a tool's remembered style in the window's preferences (measurements 30.3): the line colour,
// a drawing's own key, beside the drawing's style object. Written as {"color": …, "style": {…}}, with any
// other key kept as it was.
type ToolStyle struct {
	Color *string
	Style state.Style
	Extra map[string]json.RawMessage
}

// MarshalJSON writes the tool style.
func (t ToolStyle) MarshalJSON() ([]byte, error) {
	m := map[string]json.RawMessage{}
	maps.Copy(m, t.Extra)
	if t.Color != nil {
		b, err := json.Marshal(*t.Color)
		if err != nil {
			return nil, err
		}
		m["color"] = b
	}
	if b, err := json.Marshal(t.Style); err == nil && string(b) != "{}" {
		m["style"] = b
	}
	// The keys in a fixed order: the colour, the style, then the others by name.
	out := []byte{'{'}
	add := func(k string) {
		v, ok := m[k]
		if !ok {
			return
		}
		if len(out) > 1 {
			out = append(out, ',')
		}
		kb, _ := json.Marshal(k)
		out = append(append(append(out, kb...), ':'), v...)
		delete(m, k)
	}
	add("color")
	add("style")
	for _, k := range slices.Sorted(maps.Keys(m)) {
		add(k)
	}
	return append(out, '}'), nil
}

// UnmarshalJSON reads the tool style; a key it doesn't know, or one whose value doesn't fit, is kept.
func (t *ToolStyle) UnmarshalJSON(b []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	*t = ToolStyle{}
	for k, v := range m {
		switch k {
		case "color":
			var c string
			if json.Unmarshal(v, &c) == nil {
				t.Color = &c
				continue
			}
		case "style":
			var st state.Style
			if json.Unmarshal(v, &st) == nil {
				t.Style = st
				continue
			}
		}
		if t.Extra == nil {
			t.Extra = map[string]json.RawMessage{}
		}
		t.Extra[k] = v
	}
	return nil
}

// rememberEdit remembers an edit of drawing id, which was before as it was before the edit, for its tool:
// key's value v and, for a first line colour, the fill that setLineColor wrote with it (decision 5), so
// that the next drawing has the fill apart from its line as this one now has.
func (s *Shell) rememberEdit(before state.Drawing, id, key string, v any) {
	if before.Type == nil {
		return
	}
	tool := *before.Type
	s.rememberStyle(tool, key, v)
	if key != "color" || before.Style != nil && before.Style.Fill != nil {
		return
	}
	if i := indexOf(s.shown.Drawings, id); i >= 0 {
		if st := s.shown.Drawings[i].Style; st != nil && st.Fill != nil {
			if c, ok := drawings.ParseColor(*st.Fill); ok {
				s.rememberStyle(tool, "style.fill", c)
			}
		}
	}
}

// rememberStyle makes key's value v part of tool's style, which its next drawing starts from (30.3).
//
// A key of the tool's own is remembered for what toolSetKey writes into the colour and the style (a Fib's
// levels), never what it writes into the points (a channel's offset).
func (s *Shell) rememberStyle(tool, key string, v any) {
	if tool == "" {
		return
	}
	s.prefs.change(func(p *Prefs) bool {
		ts := p.Draw.Styles[tool]
		st := ts.Style
		raw := state.Drawing{Type: new(tool), Style: &st, Color: ts.Color}
		switch c, ok := v.(color.NRGBA); {
		case ok && key == "color":
			raw.Color = new(drawings.FormatColor(c))
		case setToolKey(&raw, key, v):
		case isStyleKey(key):
			setStyle(&raw, key, v)
		default:
			return false
		}
		if raw.Style == nil {
			raw.Style = &state.Style{}
		}
		ts.Color, ts.Style = raw.Color, *raw.Style
		if p.Draw.Styles == nil {
			p.Draw.Styles = map[string]ToolStyle{}
		}
		p.Draw.Styles[tool] = ts
		return true
	})
}

// withToolStyle is a new drawing with its tool's last style over its own: the line colour and each key of
// the style that was changed last on a drawing of the tool.
func (s *Shell) withToolStyle(raw state.Drawing) state.Drawing {
	if raw.Type == nil {
		return raw
	}
	var ts ToolStyle
	var ok bool
	s.prefs.view(func(p *Prefs) { ts, ok = p.Draw.Styles[*raw.Type] })
	if !ok {
		return raw
	}
	if ts.Color != nil {
		raw.Color = new(*ts.Color)
	}
	saved, err := json.Marshal(ts.Style)
	if err != nil {
		return raw
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(saved, &keys) != nil || len(keys) == 0 {
		return raw
	}
	mine := map[string]json.RawMessage{}
	if raw.Style != nil {
		if b, err := json.Marshal(*raw.Style); err == nil {
			_ = json.Unmarshal(b, &mine)
		}
	}
	maps.Copy(mine, keys)
	b, _ := json.Marshal(mine)
	var out state.Style
	if json.Unmarshal(b, &out) == nil {
		raw.Style = &out
	}
	return raw
}
