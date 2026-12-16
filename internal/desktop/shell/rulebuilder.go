package shell

import (
	"image"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/ta"
)

// The rule builder of a strategy's Inputs: today's browser tester's form (web/js/panels.js), with rules in
// place of Pine. A strategy has four groups of conditions, and a condition is an operand, an operator and
// an operand. The form reads a strategy's JSON as today's strategyToUi does and compiles to it as today's
// compileRules does: an indicator's key is its id and its params' values, and an operand names its output.

// The groups, in today's order, with today's headings.
var (
	ruleGroupKeys   = [4]string{"entryLong", "exitLong", "entryShort", "exitShort"}
	ruleGroupTitles = [4]string{"Buy (enter long) when", "Sell (exit long) when", "Enter short when", "Exit short when"}
)

// rulePrices is the prices an operand can be: today's list, and hlcc4, which the engine also takes.
var rulePrices = []string{"close", "open", "high", "low", "volume", "hl2", "hlc3", "ohlc4", "hlcc4"}

// ruleOpLabels is the operators as the form names them, today's words.
var ruleOpLabels = map[string]string{
	">": "is above", "<": "is below", ">=": "is at or above", "<=": "is at or below",
	"crossesAbove": "crosses above", "crossesBelow": "crosses below", "crosses": "crosses",
}

// operandKind is what an operand is.
type operandKind uint8

const (
	operandPrice operandKind = iota
	operandValue
	operandIndicator
	operandLine // a drawn line, which an alert's rule can have: kept, not offered
)

// ruleOperand is one side of a condition.
type ruleOperand struct {
	Kind   operandKind
	Field  string           // a price
	V      float64          // a value
	ID     string           // an indicator's id, with its params and the output the rule reads
	Params *backtest.Object // in their order
	Output string
	Line   any // a drawn line, as the JSON has it
}

// ruleRow is a condition.
type ruleRow struct {
	Left, Right ruleOperand
	Op          string
}

// outputsOf is the outputs a rule can read of an indicator: its own, and Supertrend's direction.
func outputsOf(def ta.Def) []string {
	out := make([]string, 0, len(def.Outputs)+1)
	for _, o := range def.Outputs {
		out = append(out, o.Key)
	}
	if def.ID == "supertrend" {
		out = append(out, "direction")
	}
	return out
}

// mainInput is the input the form has a field for: the indicator's first number.
func mainInput(def ta.Def) (ta.Input, bool) {
	for _, in := range def.Inputs {
		if in.Type == "int" || in.Type == "float" {
			return in, true
		}
	}
	return ta.Input{}, false
}

// toOperand reads an operand of a strategy's JSON, as today's toOperand: a number is a value, a price's
// name a price, "key" or "key.output" the indicator the strategy has under key, and anything else the
// value 0.
func toOperand(x any, inds any, defs map[string]ta.Def) ruleOperand {
	if o, ok := x.(*backtest.Object); ok && backtest.Truthy(backtest.Prop(o, "line")) {
		return ruleOperand{Kind: operandLine, Line: backtest.Prop(o, "line")}
	}
	if v, ok := x.(float64); ok {
		return ruleOperand{Kind: operandValue, V: v}
	}
	name := backtest.String(x)
	if slices.Contains(rulePrices, name) {
		return ruleOperand{Kind: operandPrice, Field: name}
	}
	key, out, _ := strings.Cut(name, ".")
	spec := backtest.Prop(inds, key)
	def, ok := defs[backtest.String(backtest.Prop(spec, "id"))]
	if !backtest.IsObject(spec) || !ok {
		return ruleOperand{Kind: operandValue}
	}
	o := ruleOperand{Kind: operandIndicator, ID: def.ID, Params: backtest.NewObject(), Output: out}
	if p, ok := backtest.Prop(spec, "params").(*backtest.Object); ok {
		o.Params = p.Clone()
	}
	if o.Output == "" {
		if s, ok := backtest.Prop(spec, "output").(string); ok && s != "" {
			o.Output = s
		} else if outs := outputsOf(def); len(outs) > 0 {
			o.Output = outs[0]
		}
	}
	return o
}

// rulesOf is a strategy's four groups as the form's rows.
func rulesOf(strat *backtest.Object, defs map[string]ta.Def) (rows [4][]ruleRow) {
	inds := backtest.Prop(strat, "indicators")
	for g, key := range ruleGroupKeys {
		list, _ := backtest.Prop(strat, key).([]any)
		for _, r := range list {
			rows[g] = append(rows[g], ruleRow{
				Left: toOperand(backtest.Prop(r, "left"), inds, defs), Op: backtest.String(backtest.Prop(r, "op")),
				Right: toOperand(backtest.Prop(r, "right"), inds, defs),
			})
		}
	}
	return rows
}

// notKeyChar is what today's compileRules turns into "_" in an indicator's key.
var notKeyChar = regexp.MustCompile(`[^a-zA-Z0-9_]`)

// compileRules is the form's rows as a strategy's JSON: its indicators, in the order the rules first use
// them, and its four groups.
func compileRules(rows [4][]ruleRow) *backtest.Object {
	inds := backtest.NewObject()
	ref := func(o ruleOperand) any {
		switch o.Kind {
		case operandLine:
			return backtest.NewObject("line", o.Line)
		case operandValue:
			return o.V
		case operandPrice:
			return o.Field
		}
		params := o.Params
		if params == nil {
			params = backtest.NewObject()
		}
		vals := make([]string, 0, params.Len())
		for _, k := range params.Keys() {
			vals = append(vals, backtest.String(backtest.Prop(params, k)))
		}
		key := notKeyChar.ReplaceAllString(o.ID+"_"+strings.Join(vals, "_"), "_")
		inds.Set(key, backtest.NewObject("id", o.ID, "params", params.Clone()))
		return key + "." + o.Output
	}
	out := backtest.NewObject("indicators", inds)
	for g, key := range ruleGroupKeys {
		list := make([]any, 0, len(rows[g]))
		for _, r := range rows[g] {
			left := ref(r.Left)
			list = append(list, backtest.NewObject("left", left, "op", r.Op, "right", ref(r.Right)))
		}
		out.Set(key, list)
	}
	return out
}

// defaultRule is the condition "+ Condition" adds, today's: the close crosses above an EMA of 50.
func defaultRule() ruleRow {
	return ruleRow{
		Left: ruleOperand{Kind: operandPrice, Field: "close"}, Op: "crossesAbove",
		Right: ruleOperand{Kind: operandIndicator, ID: "ema", Params: backtest.NewObject("length", 50.0), Output: "value"},
	}
}

// operandChoice is a row of an operand's menu, and the operand a pick of it gives.
type operandChoice struct {
	label string
	op    ruleOperand
}

// operandChoices is an operand's menu for the chart the shell works on: the prices, a value, the chart's
// studies with the inputs they have there, and every indicator with an output, each under its heading.
func (s *Shell) operandChoices() (choices []operandChoice, heads map[int]string) {
	heads = map[int]string{0: "PRICE"}
	for _, f := range rulePrices {
		label := f
		if f == "close" {
			label = "Price (close)"
		}
		choices = append(choices, operandChoice{label, ruleOperand{Kind: operandPrice, Field: f}})
	}
	heads[len(choices)] = "NUMBER"
	choices = append(choices, operandChoice{"Value", ruleOperand{Kind: operandValue}})
	lib := s.settingsLib()
	specs := indicators.SpecsOf(s.shown.Indicators)
	first := true
	for _, sp := range specs {
		def, ok := lib.defs[sp.ID]
		if !ok || len(def.Outputs) == 0 || sp.TF != "" || strings.HasPrefix(sp.ID, strategyPrefix) {
			continue
		}
		if first {
			heads[len(choices)], first = "ON THE CHART", false
		}
		params := backtest.NewObject()
		for _, in := range def.Inputs { // in the definition's order, as the browser's form writes them
			if v, ok := sp.Params[in.Key]; ok {
				params.Set(in.Key, v)
			}
		}
		label := strings.TrimSpace(indicators.ShortName(def) + " " + indicators.LegendArgs(lib, sp, specs, s.shown.TF))
		choices = append(choices, operandChoice{label, ruleOperand{Kind: operandIndicator, ID: def.ID, Params: params, Output: outputsOf(def)[0]}})
	}
	heads[len(choices)] = "INDICATORS"
	s.defs.defsMu.Lock()
	list := slices.Clone(s.defs.defsList)
	s.defs.defsMu.Unlock()
	for _, def := range list {
		if len(def.Outputs) > 0 {
			choices = append(choices, operandChoice{def.Name, ruleOperand{Kind: operandIndicator, ID: def.ID, Params: backtest.NewObject(), Output: outputsOf(def)[0]}})
		}
	}
	return choices, heads
}

// operandUI is an operand's controls.
type operandUI struct {
	kind kit.Select
	num  kit.TextField
	out  kit.Select
	// numFor is the operand the number field's text was made of, so that it is set once and then typed in.
	numFor string
}

// ruleUI is a condition's controls.
type ruleUI struct {
	left, right operandUI
	op          kit.Select
	remove      kit.Button
}

// ruleBuilder is the four groups: their rows and the rows' controls.
type ruleBuilder struct {
	rows  [4][]ruleRow
	ui    [4][]*ruleUI
	add   [4]kit.Button
	dirty bool // a rule was added, removed or changed: the strategy's rules are the form's from now on

	choices []operandChoice
	labels  []string
	heads   map[int]string
	defs    map[string]ta.Def
}

// load gives the form a strategy's rules.
func (b *ruleBuilder) load(s *Shell, strat *backtest.Object) {
	b.defs = s.settingsLib().defs
	b.choices, b.heads = s.operandChoices()
	b.labels = b.labels[:0]
	for _, c := range b.choices {
		b.labels = append(b.labels, c.label)
	}
	b.rows = rulesOf(strat, b.defs)
	b.dirty = false
	for g := range b.ui {
		b.ui[g] = nil
		for range b.rows[g] {
			b.ui[g] = append(b.ui[g], &ruleUI{})
		}
	}
}

func (b *ruleBuilder) addRule(g int) {
	b.rows[g] = append(b.rows[g], defaultRule())
	b.ui[g] = append(b.ui[g], &ruleUI{})
	b.dirty = true
}

func (b *ruleBuilder) removeRule(g, i int) {
	b.rows[g] = slices.Delete(b.rows[g], i, i+1)
	b.ui[g] = slices.Delete(b.ui[g], i, i+1)
	b.dirty = true
}

// side is the left or the right operand of row i of group g, with its controls.
func (b *ruleBuilder) side(g, i int, left bool) (*ruleOperand, *operandUI) {
	if left {
		return &b.rows[g][i].Left, &b.ui[g][i].left
	}
	return &b.rows[g][i].Right, &b.ui[g][i].right
}

// setOperand makes an operand another one.
func (b *ruleBuilder) setOperand(g, i int, left bool, o ruleOperand) {
	cur, ui := b.side(g, i, left)
	if o.Params != nil {
		o.Params = o.Params.Clone()
	}
	*cur, ui.numFor, b.dirty = o, "", true
}

// setNumber gives an operand its number: a value's, or an indicator's main input.
func (b *ruleBuilder) setNumber(g, i int, left bool, v float64) {
	o, _ := b.side(g, i, left)
	switch o.Kind {
	case operandValue:
		o.V = v
	case operandIndicator:
		if in, ok := mainInput(b.defs[o.ID]); ok {
			if o.Params == nil {
				o.Params = backtest.NewObject()
			}
			o.Params.Set(in.Key, v)
		}
	}
	b.dirty = true
}

// choiceOf is the menu's row that an operand is: its price, the value, the chart's study with the same
// inputs or else the indicator; -1 for a drawn line.
func (b *ruleBuilder) choiceOf(o ruleOperand) int {
	byID := -1
	for k, c := range b.choices {
		switch {
		case c.op.Kind != o.Kind:
		case o.Kind == operandPrice && c.op.Field == o.Field, o.Kind == operandValue:
			return k
		case o.Kind == operandIndicator && c.op.ID == o.ID:
			if a, _ := backtest.Marshal(c.op.Params); c.op.Params.Len() > 0 {
				if p, _ := backtest.Marshal(o.Params); string(a) == string(p) {
					return k
				}
			} else if byID < 0 {
				byID = k
			}
		}
	}
	return byID
}

// The form's lengths in dp (P: TradingView has no rule builder).
const (
	ruleRowH     = 40
	ruleOperandW = 180
	ruleNumber   = 64
	ruleOutput   = 96
	ruleOp       = 132
	ruleGap      = 6
)

// events reads the rows' controls.
func (b *ruleBuilder) events(gtx layout.Context) {
	for g := range b.rows {
		if b.add[g].Clicked(gtx) {
			b.addRule(g)
		}
		for i := 0; i < len(b.rows[g]); i++ {
			ui := b.ui[g][i]
			if ui.remove.Clicked(gtx) {
				b.removeRule(g, i)
				i--
				continue
			}
			if ui.op.Changed(gtx) && ui.op.Value >= 0 && ui.op.Value < len(backtest.Ops) {
				b.rows[g][i].Op, b.dirty = backtest.Ops[ui.op.Value], true
			}
			for _, left := range []bool{true, false} {
				o, u := b.side(g, i, left)
				if u.kind.Changed(gtx) && u.kind.Value >= 0 && u.kind.Value < len(b.choices) {
					b.setOperand(g, i, left, b.choices[u.kind.Value].op)
				}
				if u.num.Changed(gtx) {
					if v, err := strconv.ParseFloat(strings.TrimSpace(u.num.Text()), 64); err == nil {
						b.setNumber(g, i, left, v)
						u.numFor = b.numKey(*o)
					}
				}
				if outs := outputsOf(b.defs[o.ID]); o.Kind == operandIndicator && u.out.Changed(gtx) && u.out.Value >= 0 && u.out.Value < len(outs) {
					o.Output, b.dirty = outs[u.out.Value], true
				}
			}
		}
	}
}

// numText is what an operand's number field shows, and whether it has one: a value, or an indicator's main
// input, its default while the operand has none.
func (b *ruleBuilder) numText(o ruleOperand) (string, bool) {
	switch o.Kind {
	case operandValue:
		return backtest.NumString(o.V), true
	case operandIndicator:
		if in, ok := mainInput(b.defs[o.ID]); ok {
			v := backtest.Prop(o.Params, in.Key)
			if !backtest.IsNumber(v) {
				v = in.Default
			}
			return backtest.String(v), true
		}
	}
	return "", false
}

// numKey is the operand and the number its field shows, by which the field's text is set once.
func (b *ruleBuilder) numKey(o ruleOperand) string {
	text, _ := b.numText(o)
	return strconv.Itoa(int(o.Kind)) + o.ID + "\x00" + text
}

// layoutOperand draws an operand's controls from the origin and returns their width.
func (b *ruleBuilder) layoutOperand(gtx layout.Context, s *Shell, o *ruleOperand, u *operandUI) int {
	th, dp := s.th, gtx.Dp
	x := 0
	put := func(w layout.Widget) {
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		x += w(gtx).Size.X + dp(ruleGap)
		at.Pop()
	}
	u.kind.Options, u.kind.Heads, u.kind.Value, u.kind.Width, u.kind.Label = b.labels, b.heads, b.choiceOf(*o), ruleOperandW, ""
	if o.Kind == operandLine {
		u.kind.Label = "Drawn line"
	}
	put(func(gtx layout.Context) layout.Dimensions { return u.kind.Layout(gtx, th) })
	if text, ok := b.numText(*o); ok {
		if key := b.numKey(*o); u.numFor != key {
			u.numFor = key
			u.num.SetText(text)
		}
		u.num.Numeric, u.num.Width = true, ruleNumber
		put(func(gtx layout.Context) layout.Dimensions { return u.num.Layout(gtx, th, &s.focus) })
	}
	if outs := outputsOf(b.defs[o.ID]); o.Kind == operandIndicator && len(outs) > 1 {
		u.out.Options, u.out.Value, u.out.Width = outs, slices.Index(outs, o.Output), ruleOutput
		put(func(gtx layout.Context) layout.Dimensions { return u.out.Layout(gtx, th) })
	}
	return x
}

// layoutGroup draws group g from the origin: its heading, its rows and its button, and returns its height.
func (b *ruleBuilder) layoutGroup(gtx layout.Context, s *Shell, g int) int {
	th, dp := s.th, gtx.Dp
	lgtx := gtx
	lgtx.Constraints.Min = image.Pt(0, 0)
	y := th.Label(lgtx, ruleGroupTitles[g], kit.Emphasis, th.Text).Size.Y + dp(6)
	if len(b.labels) == 0 {
		return y
	}
	ops := make([]string, len(backtest.Ops))
	for k, o := range backtest.Ops {
		ops[k] = ruleOpLabels[o]
	}
	for i := range b.rows[g] {
		r, ui := &b.rows[g][i], b.ui[g][i]
		row := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		x := b.layoutOperand(lgtx, s, &r.Left, &ui.left)
		at := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		ui.op.Options, ui.op.Value, ui.op.Width = ops, slices.Index(backtest.Ops, r.Op), ruleOp
		x += ui.op.Layout(lgtx, th).Size.X + dp(ruleGap)
		at.Pop()
		at = op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		x += b.layoutOperand(lgtx, s, &r.Right, &ui.right)
		at.Pop()
		at = op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
		ui.remove.Kind, ui.remove.Icon, ui.remove.Tip = kit.Ghost, icons.Close, kit.Tip{Name: "Remove condition"}
		ui.remove.Layout(lgtx, th)
		at.Pop()
		row.Pop()
		y += dp(ruleRowH)
	}
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	b.add[g].Label, b.add[g].Size = "+ Condition", kit.Compact
	y += b.add[g].Layout(lgtx, th).Size.Y
	at.Pop()
	return y + dp(14)
}
