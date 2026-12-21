package shell

import (
	"context"
	"encoding/json"
	"image"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
)

// A strategy's settings, opened by Settings on its legend row and by the Strategy Tester's button, in the
// indicator settings' place (studyKind.Dialog). Its tabs are TradingView's for a strategy: Inputs,
// Properties and Style.
//
// Inputs is the rule builder (rulebuilder.go), with today's Exits and Risk under it and the buttons for the
// strategy's JSON, a signal file and saving it. Properties has TradingView's names for what the engine has
// (P: the dialog needs an account to be seen): the capital, the order size as a share of the equity, the
// commission, the slippage, our spread with today's Live spread, and how orders fill inside a bar. Style
// has the trades' marks.
//
// Nothing is written while the dialog is open. Ok writes the study's params in one update when something
// was changed; Cancel, the close button and Esc write nothing (the report isn't run for a form that is
// half changed, so there is no preview to keep). The rules are the form's once a condition was touched,
// and until then the strategy's own, key for key, so a strategy written by hand stays as it was written.

// The dialog's own words: the tabs and Properties are TradingView's names, the rest today's tester's.
const (
	exitsTitle       = "Exits"
	riskTitle        = "Risk"
	editJSONName     = "Edit as JSON…"
	importSignalName = "Import signal (CSV)…"
	saveAsName       = "Save as…"
	liveSpreadName   = "Live spread"
	marksName        = "Trades on chart"
	jsonTitle        = "Strategy JSON"
	jsonHint         = "The same format your AI agent can write. Operands: numbers, price fields, indicator keys, or key.output."
)

// exitMatches and fillOrders are the options of the two selects, and what each is in the JSON.
var (
	exitMatchLabels = []string{"all exit conditions are true", "any one exit condition is true"}
	exitMatchValues = []string{"all", "any"}
	fillLabels      = []string{"Stop first when a bar touches both", "Standard OHLC", "Using bar magnifier"}
	fillValues      = []string{"worst", "ohlc", "magnifier"}
)

// fillOf is the Fill orders option of an intrabar setting, the first for one that isn't known.
func fillOf(v string) int { return max(0, slices.Index(fillValues, v)) }

// The dialog's lengths in dp (P).
const (
	stratDialogW = 840
	stratBodyH   = 420
	stratField   = 120
	stratRow     = 44
	stratLabelW  = 260
)

// strategyDialog is the dialog and what the shell keeps for it.
type strategyDialog struct {
	shell  *Shell
	slot   *slot // the chart it was opened for, which it keeps (onSlot)
	open   bool
	uid    string
	name   string           // the strategy's, which Save as and an imported signal change
	orig   string           // the study's id and params when it opened
	base   *backtest.Object // the strategy the form was made of
	dialog kit.Dialog
	tabs   kit.Tabs
	tab    int

	rules     ruleBuilder
	exitMatch kit.Select
	maxBars   kit.TextField
	stop      kit.TextField
	take      kit.TextField
	trail     kit.TextField
	editJSON  kit.Button
	importSig kit.Button
	saveBtn   kit.Button

	capital, size, fee, slip, spread kit.TextField
	liveSpread                       kit.Button
	fills                            kit.Select
	marks                            kit.Checkbox

	cancel, ok kit.Button

	json struct {
		dialog        kit.Dialog
		field         kit.TextField
		err           string
		apply, cancel kit.Button
	}

	// What a goroutine brought for the form: an imported signal's rules, or the live spread.
	mu      sync.Mutex
	arrived []func()
}

// settingField is a number of the strategy's JSON with the field that edits it.
type settingField struct {
	key   string
	field *kit.TextField
}

// fields is the numbers the dialog edits, in today's order of the JSON's settings.
func (d *strategyDialog) fields() []settingField {
	return []settingField{
		{"stopLossPct", &d.stop}, {"takeProfitPct", &d.take}, {"trailingStopPct", &d.trail}, {"maxBarsInTrade", &d.maxBars},
		{"initialCapital", &d.capital}, {"positionPct", &d.size}, {"feePct", &d.fee}, {"slippagePct", &d.slip}, {"spreadPct", &d.spread},
	}
}

// openStrategyDialog opens the settings of the strategy study key of sl's chart.
func (s *Shell) openStrategyDialog(sl *slot, key string) {
	if s.slot != sl {
		s.onSlot(sl, func() { s.openStrategyDialog(sl, key) })
		return
	}
	ind, has := s.strategyStudy()
	if !has || *ind.UID != key {
		return
	}
	d := &s.stratDialog
	if d.open {
		d.dialog.Close(&s.host)
	}
	strat, err := strategyObject(ind)
	if err != nil {
		strat = backtest.NewObject() // rules that can't be read: the form starts empty, and Ok replaces them
	}
	d.shell, d.slot, d.open, d.uid, d.name = s, sl, true, key, strategyName(ind)
	d.orig = *ind.ID + "\x00" + string(ind.Params)
	d.tabs.Labels = []string{"Inputs", "Properties", "Style"}
	d.tabs.Selected = min(d.tab, 2)
	d.load(s, strat)
	// What Ok compares with is the form as it opened, so that an Ok without a change writes nothing even where
	// the form writes settings the study didn't have.
	if b, err := backtest.Marshal(d.result()); err == nil {
		d.orig = *ind.ID + "\x00" + string(b)
	}
	d.cancel.Label, d.ok.Label, d.ok.Kind = "Cancel", "Ok", kit.Primary
	d.dialog = kit.Dialog{Title: d.name, Width: stratDialogW, Body: s.layoutStrategyDialog, Foot: []*kit.Button{&d.cancel, &d.ok}, Default: &d.ok, KeepTop: true,
		OnClose: func() { d.open = false; d.json.dialog.Close(&s.host) }}
	d.dialog.Open(&s.host, nil)
}

// closeStrategyDialog closes the dialog without writing.
func (s *Shell) closeStrategyDialog() {
	if d := &s.stratDialog; d.open {
		d.dialog.Close(&s.host)
	}
}

// load makes the form of a strategy.
func (d *strategyDialog) load(s *Shell, strat *backtest.Object) {
	d.base = strat
	d.rules.load(s, strat)
	set := backtest.Settings(strat)
	for _, f := range d.fields() {
		f.field.Numeric = true
		f.field.SetText(backtest.NumString(backtest.Num(backtest.Prop(set, f.key))))
	}
	d.maxBars.Whole = true
	d.exitMatch.Options, d.exitMatch.Value = exitMatchLabels, 0
	if backtest.Prop(set, "exitMatch") == "any" {
		d.exitMatch.Value = 1
	}
	d.fills.Options, d.fills.Value = fillLabels, fillOf(backtest.String(backtest.Prop(set, "intrabar")))
	d.marks.Label, d.marks.Value = marksName, backtest.Prop(strat, marksKey) != false
}

// number is a field's number, 0 for a text that is none.
func number(f *kit.TextField) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(f.Text()), 64)
	if err != nil {
		return 0
	}
	return v
}

// result is the strategy as the form has it: the one it was made of, with the rules compiled from the
// form once a condition was touched, each rule setting that isn't what the strategy has or would default
// to, every money setting (Properties' numbers) whatever it is, settingsKey, and the marks' switch. Keys
// the form doesn't know stay where they are.
func (d *strategyDialog) result() *backtest.Object {
	out := d.base.Clone()
	if d.rules.dirty {
		c := compileRules(d.rules.rows)
		for _, k := range c.Keys() {
			out.Set(k, backtest.Prop(c, k))
		}
	}
	defaults := backtest.Settings(backtest.NewObject())
	put := func(key string, v any) {
		if out.Has(key) || v != backtest.Prop(defaults, key) {
			out.Set(key, v)
		}
	}
	for _, f := range d.fields()[:3] {
		put(f.key, number(f.field))
	}
	put("exitMatch", exitMatchValues[min(max(d.exitMatch.Value, 0), 1)])
	put("maxBarsInTrade", number(&d.maxBars))
	for _, f := range d.fields()[4:] {
		out.Set(f.key, number(f.field)) // the money, kept as it is when the defaults change
	}
	out.Set(settingsKey, settingsVersion)
	put("intrabar", fillValues[min(max(d.fills.Value, 0), len(fillValues)-1)])
	if d.marks.Value {
		out.Delete(marksKey)
	} else {
		out.Set(marksKey, false)
	}
	return out
}

// saved is the form's strategy as it is saved and shown as JSON: without the shell's own key.
func (d *strategyDialog) saved() *backtest.Object {
	out := d.result()
	out.Delete(marksKey)
	return out
}

// later has fn run in the dialog's next frame, from any goroutine.
func (s *Shell) laterInStrategyDialog(fn func()) {
	d := &s.stratDialog
	d.mu.Lock()
	d.arrived = append(d.arrived, fn)
	d.mu.Unlock()
	s.cfg.Wake()
}

// strategyDialogEvents does what the dialog's buttons were asked.
func (s *Shell) strategyDialogEvents(gtx layout.Context) {
	d := &s.stratDialog
	d.mu.Lock()
	arrived := d.arrived
	d.arrived = nil
	d.mu.Unlock()
	for _, fn := range arrived {
		fn()
	}
	if d.tabs.Changed(gtx) {
		d.tab = d.tabs.Selected
	}
	d.rules.events(gtx)
	switch {
	case d.cancel.Clicked(gtx):
		d.dialog.Close(&s.host)
		return
	case d.ok.Clicked(gtx):
		s.applyStrategyDialog()
		return
	}
	if d.editJSON.Clicked(gtx) {
		s.openStrategyJSON()
	}
	if d.saveBtn.Clicked(gtx) {
		s.askTemplateName("Save strategy", "Save", d.name, false, func(string) bool { return false }, func(name string, _, _ bool) { d.saveAs(name) })
	}
	if d.importSig.Clicked(gtx) {
		s.importSignal()
	}
	if d.liveSpread.Clicked(gtx) {
		s.readLiveSpread()
	}
}

// applyStrategyDialog is Ok: the form's strategy becomes the study's, in one update, when it isn't what the
// study had.
func (s *Shell) applyStrategyDialog() {
	d := &s.stratDialog
	res := d.result()
	d.dialog.Close(&s.host)
	b, err := backtest.Marshal(res)
	if err != nil || strategyPrefix+d.name+"\x00"+string(b) == d.orig {
		return
	}
	s.setStrategy(d.uid, d.name, res)
}

// openStrategyJSON opens the strategy's JSON, as today's "Edit as JSON".
func (s *Shell) openStrategyJSON() {
	d := &s.stratDialog
	j := &d.json
	text, err := backtest.MarshalIndent(d.saved())
	if err != nil {
		return
	}
	j.field = kit.TextField{Lines: true}
	j.field.SetText(string(text))
	j.err = ""
	j.cancel.Label, j.apply.Label, j.apply.Kind = "Cancel", "Apply", kit.Primary
	j.dialog = kit.Dialog{Title: jsonTitle, Wide: true, Foot: []*kit.Button{&j.cancel, &j.apply}, Body: func(gtx layout.Context) layout.Dimensions {
		th := s.th
		switch {
		case j.cancel.Clicked(gtx):
			j.dialog.Close(&s.host)
		case j.apply.Clicked(gtx):
			if !s.onSlot(d.slot, s.applyStrategyJSON) { // the form's operands are its chart's
				s.applyStrategyJSON()
			}
		}
		y := th.Wrapped(gtx, jsonHint, kit.Small, th.Muted).Size.Y + gtx.Dp(8)
		if j.err != "" {
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += th.Wrapped(gtx, j.err, kit.Body, th.Down).Size.Y + gtx.Dp(8)
			at.Pop()
		}
		at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		fgtx := gtx
		fgtx.Constraints.Min.X = gtx.Constraints.Max.X
		y += j.field.Layout(fgtx, th, &s.focus).Size.Y
		at.Pop()
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}
	}}
	j.dialog.Open(&s.host, &d.editJSON)
	j.field.Focus(layout.Context{})
}

// applyStrategyJSON takes the JSON dialog's text for the strategy, or says why it can't.
func (s *Shell) applyStrategyJSON() {
	d := &s.stratDialog
	j := &d.json
	v, err := backtest.Decode([]byte(j.field.Text()))
	if err != nil {
		j.err = "Invalid JSON: " + err.Error()
		return
	}
	strat, ok := v.(*backtest.Object)
	if !ok {
		j.err = "Invalid JSON: a strategy is an object, { \"indicators\": …, \"entryLong\": … }"
		return
	}
	marks := d.marks.Value
	d.load(s, strat)
	d.marks.Value = marks
	j.dialog.Close(&s.host)
}

// saveAs writes the form's strategy among the saved ones under name, where today's browser version and
// the Indicators dialog list it; one of that name is replaced in its place. The chart's strategy has the
// name from then on.
func (d *strategyDialog) saveAs(name string) {
	name = strings.TrimSpace(name)
	if name == "" || d.shell == nil {
		return
	}
	d.shell.saveStrategy(name, d.saved())
	d.name, d.dialog.Title = name, name
}

// saveStrategy writes strat among the state's saved strategies under name, in one update.
func (s *Shell) saveStrategy(name string, strat *backtest.Object) {
	s.update(func(st *state.State) {
		all := backtest.NewObject()
		if len(st.Strategies) > 0 {
			if v, err := backtest.Decode(st.Strategies); err == nil {
				if o, ok := v.(*backtest.Object); ok {
					all = o
				}
			}
		}
		all.Set(name, strat)
		if b, err := backtest.Marshal(all); err == nil {
			st.Strategies = json.RawMessage(b)
		}
	})
	s.pickerSourcesChanged()
	s.host.Toast(`Saved "`+name+`".`, kit.Info)
}

// importSignal asks for a CSV of times and positions, has the binary's import turn it into a custom
// indicator and the rules that trade it, and loads those into the form under the file's name. The file is
// chosen and read on a goroutine.
func (s *Shell) importSignal() {
	if !s.hasFiles() || !s.hasImports() {
		return
	}
	files, imports := s.cfg.Files, s.cfg.Imports
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		file, data, err := files.Open(ctx, []string{".csv", ".txt"})
		if err != nil {
			return // nothing was chosen
		}
		rules, err := imports.Signal(ctx, file, data)
		var strat *backtest.Object
		if err == nil {
			var v any
			if v, err = backtest.Decode(rules); err == nil {
				strat, _ = v.(*backtest.Object)
			}
		}
		if err != nil || strat == nil {
			why := "the import gave no rules"
			if err != nil {
				why = err.Error()
			}
			s.Toast("The signal wasn't imported: "+why, kit.Failure, 0)
			return
		}
		name := "Signal " + strings.TrimSuffix(path.Base(strings.ReplaceAll(file, `\`, "/")), path.Ext(file))
		s.laterInStrategyDialog(func() {
			d := &s.stratDialog
			if !d.open {
				return
			}
			marks := d.marks.Value
			d.load(s, strat)
			d.marks.Value = marks
			d.name, d.dialog.Title = name, name
			s.host.Toast("Loaded "+file+" as rules. Open the bars it was made on, then press Ok.", kit.Info)
		})
	}()
}

// Spread is the live bid and ask of a symbol, for the tester's spread setting.
type Spread struct {
	Symbol    string  `json:"symbol"`
	Bid       float64 `json:"bid"`
	Ask       float64 `json:"ask"`
	SpreadPct float64 `json:"spreadPct"`
	Source    string  `json:"source"`
}

// SpreadAnswer is one symbol's answer of ManySpreads: its spread, or Err.
type SpreadAnswer struct {
	Spread
	Err string `json:"error,omitempty"`
}

// ManySpreads is a Spreads that reads several symbols' at once, as GET /api/spread?symbols= does: the
// Buy and Sell buttons' and the panel's bids and asks in one request.
type ManySpreads interface {
	SpreadsOf(ctx context.Context, symbols []string) (map[string]SpreadAnswer, error)
}

// Spreads is a Data that also reads a symbol's live spread, as GET /api/spread does. The dialog's Live
// spread is there when the binary's Data is one.
type Spreads interface {
	Spread(ctx context.Context, symbol string) (Spread, error)
}

// readLiveSpread reads the chart's symbol's bid and ask and puts their spread in the field, as today's
// Live spread does.
func (s *Shell) readLiveSpread() {
	sp, ok := s.cfg.Data.(Spreads)
	if !ok {
		return
	}
	symbol := s.stratDialog.slot.shown.Symbol
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), loadTimeout)
		defer cancel()
		r, err := sp.Spread(ctx, symbol)
		if err != nil {
			s.Toast(err.Error(), kit.Failure, 0)
			return
		}
		pct := strconv.FormatFloat(r.SpreadPct, 'g', 2, 64)
		if v, err := strconv.ParseFloat(pct, 64); err == nil {
			pct = backtest.NumString(v)
		}
		s.laterInStrategyDialog(func() {
			if d := &s.stratDialog; d.open {
				d.spread.SetText(pct)
				s.host.Toast(ticker(r.Symbol)+" on "+r.Source+": bid "+backtest.NumString(r.Bid)+", ask "+backtest.NumString(r.Ask)+". Spread set to "+pct+"%.", kit.Info)
			}
		})
	}()
}

// layoutStrategyDialog draws the dialog's body: the tabs over the selected tab's form.
func (s *Shell) layoutStrategyDialog(gtx layout.Context) layout.Dimensions {
	d := &s.stratDialog
	var dims layout.Dimensions
	if _, ok := s.onSlotLayout(d.slot, gtx, func(gtx layout.Context) layout.Dimensions { dims = s.strategyDialogBody(gtx); return dims }); !ok {
		dims = s.strategyDialogBody(gtx)
	}
	return dims
}

func (s *Shell) strategyDialogBody(gtx layout.Context) layout.Dimensions {
	d, th, dp := &s.stratDialog, s.th, gtx.Dp
	s.strategyDialogEvents(gtx)
	if !d.open {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dp(stratBodyH))}
	}
	width := gtx.Constraints.Max.X
	y := d.tabs.Layout(gtx, th).Size.Y + dp(setPadY)
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	at := func(x, yy int, w layout.Widget) layout.Dimensions {
		defer op.Offset(image.Pt(x, yy)).Push(gtx.Ops).Pop()
		return w(lgtx)
	}
	// row is a label with its control at stratLabelW, stratRow high.
	row := func(label string, w layout.Widget) {
		at(0, y+(dp(stratRow)-dp(18))/2, func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, label, kit.Roomy, th.Text) })
		at(dp(stratLabelW), y+(dp(stratRow)-dp(setControl))/2, w)
		y += dp(stratRow)
	}
	field := func(f *kit.TextField) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			f.Width = stratField
			return f.Layout(gtx, th, &s.focus)
		}
	}
	heading := func(title string) {
		y += at(0, y, func(gtx layout.Context) layout.Dimensions { return th.Label(gtx, title, kit.Emphasis, th.Text) }).Size.Y + dp(4)
	}
	switch d.tabs.Selected {
	case 0:
		// The strategy as a whole first, where it is in reach without scrolling.
		x := 0
		for _, b := range []struct {
			btn   *kit.Button
			label string
			shown bool
		}{{&d.editJSON, editJSONName, true}, {&d.importSig, importSignalName, s.hasFiles() && s.hasImports()}, {&d.saveBtn, saveAsName, true}} {
			if !b.shown {
				continue
			}
			b.btn.Label, b.btn.Size = b.label, kit.Compact
			x += at(x, y, func(gtx layout.Context) layout.Dimensions { return b.btn.Layout(gtx, th) }).Size.X + dp(8)
		}
		y += dp(28 + 14)
		for g := range ruleGroupKeys {
			off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			y += d.rules.layoutGroup(lgtx, s, g)
			off.Pop()
		}
		heading(exitsTitle)
		row("Exit when", func(gtx layout.Context) layout.Dimensions {
			d.exitMatch.Width = 260
			return d.exitMatch.Layout(gtx, th)
		})
		row("Exit after this many bars (0 = off)", field(&d.maxBars))
		y += dp(10)
		heading(riskTitle)
		row("Stop loss %", field(&d.stop))
		row("Take profit %", field(&d.take))
		row("Trailing stop %", field(&d.trail))
	case 1:
		row("Initial capital", field(&d.capital))
		row("Order size (% of equity)", field(&d.size))
		row("Commission (%)", field(&d.fee))
		row("Slippage (%)", field(&d.slip))
		row("Spread (%)", func(gtx layout.Context) layout.Dimensions {
			w := field(&d.spread)(gtx).Size.X
			if _, ok := s.cfg.Data.(Spreads); ok {
				d.liveSpread.Label, d.liveSpread.Size = liveSpreadName, kit.Compact
				d.liveSpread.Tip = kit.Tip{Name: "Read the live bid and ask (crypto)"}
				off := op.Offset(image.Pt(w+gtx.Dp(8), (gtx.Dp(setControl)-gtx.Dp(28))/2)).Push(gtx.Ops)
				w += gtx.Dp(8) + d.liveSpread.Layout(gtx, th).Size.X
				off.Pop()
			}
			return layout.Dimensions{Size: image.Pt(w, gtx.Dp(setControl))}
		})
		row("Fill orders", func(gtx layout.Context) layout.Dimensions {
			d.fills.Width = 280
			return d.fills.Layout(gtx, th)
		})
	default:
		y += at(0, y, func(gtx layout.Context) layout.Dimensions { return d.marks.Layout(gtx, th) }).Size.Y
	}
	return layout.Dimensions{Size: image.Pt(width, y+dp(setPadY))} // as high as the tab: KeepTop keeps the card's top
}

func init() {
	// The dialog goes with its chart, without writing.
	onSlotDialogsClose(func(s *Shell, sl *slot) {
		if d := &s.stratDialog; d.open && d.slot == sl {
			d.dialog.Close(&s.host)
		}
	})
}
