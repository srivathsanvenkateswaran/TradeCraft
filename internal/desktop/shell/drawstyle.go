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

// The Inputs tab's defaults, measured on a position (measurements 25.4); leverage and the quantity's
// precision weren't read (P): 1, and 0 for "Default".
var inputDefaults = map[string]any{
	"accountSize": 1000.0, "lotSize": 1.0, "risk": 25.0, "riskUnit": "percent", "leverage": 1.0, "qtyPrecision": 0.0,
}

// dashNames is how state.json writes a line's style.
var dashNames = [...]string{drawings.Solid: "solid", drawings.Dashed: "dashed", drawings.Dotted: "dotted"}

// styleValue reads the key a control or a row names from a drawing, with the tool's default when it isn't
// saved: a color.NRGBA for a colour, a float64 for a number, a point's price or time, and a string for the
// text, the line's style and the risk's unit. It is nil for a key it doesn't know.
func styleValue(d *drawings.Drawing, key string) any {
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

// isStyleKey is whether a key is part of a tool's style, which its next drawing starts from: the line colour
// and the style's keys, and never the points, the text, a position's target or its inputs (30.3).
func isStyleKey(key string) bool { return key == "color" || strings.HasPrefix(key, "style.") }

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
func (s *Shell) rememberStyle(tool, key string, v any) {
	if !isStyleKey(key) || tool == "" {
		return
	}
	s.prefs.change(func(p *Prefs) bool {
		ts := p.Draw.Styles[tool]
		st := ts.Style
		raw := state.Drawing{Type: new(tool), Style: &st, Color: ts.Color}
		if c, ok := v.(color.NRGBA); ok && key == "color" {
			raw.Color = new(drawings.FormatColor(c))
		} else {
			setStyle(&raw, key, v)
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
