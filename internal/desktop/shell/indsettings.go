package shell

import (
	"cmp"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"tradecraft/internal/desktop/indicators"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// An indicator's settings are tradingview.com's dialog (measurements file, section 8.3), opened by the
// Settings button of the indicator's legend row: the tabs Inputs and Style over a form, and a foot with
// Defaults, Cancel and Ok. Its fields are those TradeCraft's indicators have, as the browser version's
// dialog has them: one for each input, the timeframe, and a colour for each output.
//
// It behaves as TradingView's. What is changed shows on the chart at once: a select and a colour when it
// is picked, a number when its field is left, at Enter and at each step. Cancel puts back what the
// indicator had when the dialog opened. Everything else that closes the dialog keeps the changes: Ok, the
// close button, Esc and a press beside it. Enter doesn't close it. "Reset settings" in Defaults puts every
// field back to the indicator's own and leaves the dialog open.
//
// Nothing is written while the dialog is open: the chart is computed from the form (see preview). What is
// kept is written when the dialog closes, in one State.Update and in the browser's form (setIndicator):
// params with every input, numbers as numbers and a time in Unix seconds or 0; colors with each output's
// "#rrggbb"; tf, left out for the chart's; tfWait, false when its bars aren't waited for and left out otherwise. After "Reset settings" and nothing else, params and colors
// are empty, as after the browser's Defaults. A dialog in which nothing was changed writes nothing.
//
// Not built, and listed as differences: TradingView's third tab, Visibility; on Style, the box that hides
// one output, a line's thickness and style (the colour popup's lower half, stage 2), the precision and the
// three "in status line" boxes; "Save as default" in Defaults; and dragging the dialog by its title.

// The dialog's lengths in dp, measured on tradingview.com's dialog of an EMA and an RSI. TradingView's px
// are the shell's dp.
const (
	// The form starts setPadY under the tabs and ends setPadY above the foot's own padding. A row is setRow
	// high with its control of setControl in the middle. The form with its padding is setMinBody high at
	// least.
	setPadY    = 16
	setRow     = 50
	setControl = 34
	setMinBody = 145
	// On Inputs the controls are in a column at the right that is setField wide, which the labels'
	// column leaves of the form's 340. setLabelGap is between a label and its control at least, and on
	// Style between the longest label and the colours' column.
	setField    = 100
	setLabelGap = 20
	// A text field has 8 at each side of its text.
	setFieldRoom = 16
	// setHintGap is over the hint under the form: our own sentence, so our own length (P).
	setHintGap = 4
	// setDefaults is how wide the Defaults select is.
	setDefaults = 100
)

const (
	waitLabel       = "Wait for timeframe closes"
	settingsHint    = "A higher timeframe's value is on the bar that closes it, so history never peeks ahead. Without waiting, the newest bar also shows the value that is still forming."
	settingsNoInput = "No inputs."
	resetSettings   = "Reset settings"
	pickOnChart     = "Pick on chart"
	anchorToast     = "Click the bar to anchor it to."
	anchoredToast   = "Anchored."
	// timeLayout is how a time input's field shows its time, in local time.
	timeLayout = "2006-01-02 15:04"
)

// settingsTfs are the timeframes an indicator can be computed on, as the browser version offers them. ""
// is the chart's.
var settingsTfs = []string{"", "5m", "15m", "1h", "4h", "1D", "1W", "1M"}

// priceSources are the prices a source input can be, as the browser version names them.
var priceSources = []string{"close", "open", "high", "low", "hl2", "hlc3", "ohlc4", "hlcc4"}

// indSettings is the dialog and what the shell keeps for it.
type indSettings struct {
	slot   *slot // the chart it was opened for, which it keeps until it closes (onSlot)
	dialog kit.Dialog
	tabs   kit.Tabs
	tab    int // the tab that was used last, which the dialog opens on

	open bool
	uid  string
	def  ta.Def
	orig state.Indicator // the indicator's entry when the dialog opened

	inputs  []*settingsInput
	tf      kit.Select
	tfs     []string // the timeframe of each of tf's options
	wait    kit.Checkbox
	outputs []*settingsOutput

	palette    kit.Palette
	paletteFor int // the output whose colour the palette picks, or -1

	defaults   kit.Select
	cancel, ok kit.Button

	// reset is whether "Reset settings" was chosen and nothing changed since: what is kept is then the
	// indicator without params and colours, on the chart's timeframe.
	reset bool
	// openKey is the form as it was when the dialog opened (settingsResult.key).
	openKey string
	// cancelled is set by Cancel, for the dialog's OnClose: the changes aren't kept.
	cancelled bool

	anchor anchorPick

	// previewed is whether the form has been shown on the chart since it opened, and previewSync the
	// Shell.syncs then: a frame without a change, and without a sync that put the state's entry back,
	// doesn't build the result again. previews counts the times it was built, for tests.
	previewed   bool
	previewSync uint64
	previews    int
}

// settingsInput is the row of one input.
type settingsInput struct {
	in      ta.Input
	text    kit.TextField // int, float and time
	sel     kit.Select    // select and source
	vals    []string      // what each of sel's options is saved as
	pick    kit.Button    // time: "Pick on chart"
	number  float64       // the value of an int, float or time input
	focused bool          // the text field had the keyboard in the last frame
}

// settingsOutput is the row of one output on Style.
type settingsOutput struct {
	out    ta.Output
	button kit.Button
	color  color.NRGBA
	// saved is the colour as the state has it, "" for none, and picked whether a swatch was picked since.
	// Ok writes a picked colour as "#rrggbb", else the saved one as it is, which keeps an opacity that a
	// hand-edited file gave it, else the output's own unless that has an opacity "#rrggbb" would lose.
	saved  string
	picked bool
	own    bool // the output's own colour was read and has no opacity
	// width and dash are the line's width in dp and style (0 solid, 1 dashed, 2 dotted) as the form has them, and
	// widthPicked and dashPicked whether the popup picked one since the dialog opened: Ok writes only those.
	width, dash             int
	widthPicked, dashPicked bool
}

// written is what Ok writes for the output's colour, and whether it writes one.
func (o *settingsOutput) written() (string, bool) {
	switch {
	case o.picked:
		return kit.HexColor(o.color), true
	case o.saved != "":
		return o.saved, true
	}
	return kit.HexColor(o.color), o.own
}

// anchorPick is a time input that waits for a click on the chart.
type anchorPick struct {
	uid, key string
	on       bool
}

// settingsResult is what the form says: what Ok writes.
type settingsResult struct {
	params map[string]any    // nil after "Reset settings"
	colors map[string]string // nil after "Reset settings"
	tf     string
	wait   bool // "Wait for timeframe closes"
	// styles is the indicator's line styles with what the popup picked put over them, nil after "Reset settings".
	styles *state.Ordered[state.LineStyle]
	key    string // all of it as text, to compare two results
}

// initSettings connects the dialog to the legend's Settings button and to the Indicators dialog, which
// asks for an anchor after it has added an indicator with a time input. New calls it.
func (s *Shell) initSettings() {
	s.openIndicatorSettings = s.openSettings
	s.picker.pickAnchor = func(uid string) {
		for _, in := range s.shown.Indicators {
			if in.UID == nil || *in.UID != uid || in.ID == nil {
				continue
			}
			if d, ok := s.indicatorDef(*in.ID); ok {
				if i := slices.IndexFunc(d.Inputs, func(in ta.Input) bool { return in.Type == "time" }); i >= 0 {
					s.pickAnchor(uid, d.Inputs[i].Key)
				}
			}
		}
	}
}

// indicatorDef is the definition of indicator id as the last list from Data has it.
func (s *Shell) indicatorDef(id string) (ta.Def, bool) {
	st := &s.studies
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	d, ok := st.defs[id]
	if !ok {
		// A study of a registered kind has its kind's definition: a financial figure's period is its input.
		if k, found := studyKindOf(id); found {
			return kindDef(k, kindIndicator(id, nil)), true
		}
	}
	return d, ok
}

// settingsLib is the definitions the shell has, for the labels of the other indicators.
func (s *Shell) settingsLib() *dataLib {
	st := &s.studies
	st.defsMu.Lock()
	defer st.defsMu.Unlock()
	return &dataLib{defs: st.defs}
}

// openSettings opens the settings of the indicator uid of the pane on screen. It does nothing for an
// indicator the list doesn't have, which has no legend row either.
func (s *Shell) openSettings(uid string) {
	st := &s.settings
	// An open dialog closes first: that shows the state's indicators again, which may be others by now.
	if st.open {
		st.cancelled = true
		st.dialog.Close(&s.host)
	}
	i := slices.IndexFunc(s.shown.Indicators, func(in state.Indicator) bool { return in.UID != nil && *in.UID == uid })
	if i < 0 || s.shown.Indicators[i].ID == nil {
		return
	}
	// A study of a registered kind may have a dialog of its own (shellinit.go): a strategy's.
	if k, ok := studyKindOf(*s.shown.Indicators[i].ID); ok {
		if k.Dialog != nil && k.Dialog(s, s.slot, uid) {
			return
		}
	}
	def, ok := s.indicatorDef(*s.shown.Indicators[i].ID)
	if !ok {
		return
	}
	orig := cloneIndicators(s.shown.Indicators[i : i+1])[0]
	*st = indSettings{slot: s.slot, tab: st.tab, anchor: st.anchor, open: true, uid: uid, def: def, orig: orig, paletteFor: -1}
	sp := indicators.SpecsOf([]state.Indicator{orig})[0]
	all := indicators.SpecsOf(s.shown.Indicators)
	lib := s.settingsLib()
	for _, in := range def.Inputs {
		st.inputs = append(st.inputs, s.newSettingsInput(in, sp, all, lib))
	}
	st.tfs = slices.Clone(settingsTfs)
	if !slices.Contains(st.tfs, sp.TF) {
		st.tfs = append(st.tfs, sp.TF) // one that was written by hand stays
	}
	for _, tf := range st.tfs {
		if tf == "" {
			tf = "Same as chart (" + s.shown.TF + ")"
		}
		st.tf.Options = append(st.tf.Options, tf)
	}
	st.tf.Value = slices.Index(st.tfs, sp.TF)
	st.wait = kit.Checkbox{Label: waitLabel, Value: !sp.Live}
	// The Style tab lists the plots in the order and by the names the chart shows (indicators.Shown): Basis,
	// Upper, Lower. Each row's colour and style are its key's.
	for _, o := range indicators.Shown(def).Outputs {
		st.outputs = append(st.outputs, newSettingsOutput(o, sp.Colors[o.Key], sp.Styles[o.Key]))
	}
	st.openKey = st.result().key

	st.tabs.Labels = []string{"Inputs", "Style"}
	st.tabs.Selected = min(st.tab, len(st.tabs.Labels)-1)
	st.defaults = kit.Select{Label: "Defaults", Options: []string{resetSettings}, Value: -1, Width: setDefaults}
	st.cancel = kit.Button{Label: "Cancel"}
	st.ok = kit.Button{Kind: kit.Primary, Label: "Ok"}
	st.dialog = kit.Dialog{
		// TradingView's title is the indicator's short name, as its legend row's.
		Title: indicators.ShortName(def), NoScrim: true, KeepTop: true,
		Body: s.layoutSettings, Left: func(gtx layout.Context) layout.Dimensions { return st.defaults.Layout(gtx, s.th) },
		Foot: []*kit.Button{&st.cancel, &st.ok}, OnClose: s.settingsClosed,
	}
	st.dialog.Open(&s.host, nil)
}

// newSettingsInput is the row of input in with the value sp has for it. all is the pane's indicators,
// whose outputs a source input offers.
func (s *Shell) newSettingsInput(in ta.Input, sp indicators.Spec, all []indicators.Spec, lib indicators.Lib) *settingsInput {
	f := &settingsInput{in: in}
	v, ok := sp.Params[in.Key]
	if !ok || v == nil {
		v = in.Default
	}
	switch in.Type {
	case "select", "source":
		val, _ := v.(string)
		if in.Type == "select" {
			f.sel.Options, f.vals = slices.Clone(in.Options), slices.Clone(in.Options)
		} else {
			f.sel.Options, f.vals = slices.Clone(priceSources), slices.Clone(priceSources)
			f.sel.Heads = map[int]string{0: "Price"}
			labels, vals := otherOutputs(lib, sp, all, s.shown.TF)
			if strings.HasPrefix(val, "ind:") && !slices.Contains(vals, val) {
				// What it is built on is gone: the row says so, as the legend does, and keeps it.
				labels, vals = append(labels, "(missing)"), append(vals, val)
			}
			if len(vals) > 0 {
				f.sel.Heads[len(f.vals)] = "Another indicator"
				f.sel.Options, f.vals = append(f.sel.Options, labels...), append(f.vals, vals...)
			}
		}
		// A value that isn't an option shows the first one, as a browser's select does.
		f.sel.Value = max(0, slices.Index(f.vals, val))
	default:
		f.number, ok = paramNumber(v)
		if !ok {
			f.number, _ = paramNumber(in.Default)
		}
		f.text.Numeric, f.text.Stepper = in.Type != "time", in.Type != "time"
		f.text.Whole = in.Type == "int" // no decimal point, as TradingView's whole-number fields
		f.text.SetText(f.format())
		f.pick = kit.Button{Label: pickOnChart}
	}
	return f
}

// otherOutputs is what a source input of sp offers besides the prices: every output of the pane's other
// indicators, except those built on sp, as "<short name> <label>: <output>" and "ind:<uid>:<key>".
func otherOutputs(lib indicators.Lib, sp indicators.Spec, all []indicators.Spec, chartTf string) (labels, vals []string) {
	for _, x := range all {
		if x.UID == sp.UID || builtOn(x, sp.UID, all) {
			continue
		}
		d, ok := lib.Get(x.ID)
		if !ok {
			continue
		}
		name := indicators.ShortName(d) + " " + indicators.ParamsLabel(lib, x, all, chartTf)
		for _, o := range indicators.Shown(d).Outputs { // listed as the chart shows them; the values go by the keys
			labels = append(labels, name+": "+o.Label)
			vals = append(vals, "ind:"+x.UID+":"+o.Key)
		}
	}
	return labels, vals
}

// builtOn is whether x has the indicator uid as its source, or one that is built on it. The browser
// looks one step up; a longer chain back to the indicator would be a circle all the same.
func builtOn(x indicators.Spec, uid string, all []indicators.Spec) bool {
	seen := map[string]bool{}
	for !seen[x.UID] {
		seen[x.UID] = true
		src, _ := x.Params["source"].(string)
		parts := strings.Split(src, ":")
		if len(parts) < 2 || parts[0] != "ind" {
			return false
		}
		if parts[1] == uid {
			return true
		}
		i := slices.IndexFunc(all, func(y indicators.Spec) bool { return y.UID == parts[1] })
		if i < 0 {
			return false
		}
		x = all[i]
	}
	return false
}

// newSettingsOutput is the row of output o, with the colour the state has for it or the one the chart
// draws it in without one (outputDefault).
func newSettingsOutput(o ta.Output, saved string, style indicators.LineStyle) *settingsOutput {
	r := &settingsOutput{out: o, color: outputDefault(o), width: max(o.LineWidth, 1)}
	if style.Width > 0 {
		r.width = style.Width
	}
	r.dash = slices.Index(dashNames[:], cmp.Or(style.Dash, o.Dash))
	r.dash = max(r.dash, 0)
	if c, ok := cssColor(saved); ok {
		r.color, r.saved = c, saved
	} else {
		r.own = r.color.A == 255
	}
	return r
}

// paramNumber reads a number from a param or a default.
func paramNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x) && !math.IsInf(x, 0)
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// format is the field's text for the input's value.
func (f *settingsInput) format() string {
	if f.in.Type == "time" {
		if f.number <= 0 {
			return ""
		}
		return time.Unix(int64(f.number), 0).Format(timeLayout)
	}
	return strconv.FormatFloat(f.number, 'f', -1, 64)
}

// commit takes the field's text as the input's value, as TradingView does when the field is left or
// Enter is pressed: a number over the input's most becomes the most; one under its least, and what isn't a
// number, isn't taken. left is whether the field was left: the text is then what the input has, so what
// wasn't taken gives way to the old value, while at Enter it stays to be typed on. It returns whether the
// value changed.
func (f *settingsInput) commit(left bool) bool {
	if f.in.Type == "select" || f.in.Type == "source" {
		return false
	}
	was, taken := f.number, false
	text := strings.TrimSpace(f.text.Text())
	if f.in.Type == "time" {
		switch t, err := time.ParseInLocation(timeLayout, text, time.Local); {
		case text == "":
			f.number, taken = 0, true
		case err == nil && t.Unix() > 0:
			f.number, taken = float64(t.Unix()), true
		}
	} else if v, err := strconv.ParseFloat(text, 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
		taken = f.set(v)
	}
	if left || taken && f.number == f.typed(text) {
		f.text.SetText(f.format())
	}
	return f.number != was
}

// typed is the number text says, or NaN: a number that was cut to the input's most isn't the typed one,
// and its text stays until the field is left.
func (f *settingsInput) typed(text string) float64 {
	if f.in.Type == "time" {
		return f.number
	}
	v, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return math.NaN()
	}
	if f.in.Type == "int" {
		v = math.Round(v)
	}
	return v
}

// set gives the input the number v, if its limits allow it: whole for an int input, at most its Max, and
// not under its Min. It returns whether it did.
func (f *settingsInput) set(v float64) bool {
	if f.in.Type == "int" {
		v = math.Round(v)
	}
	if f.in.Max != nil {
		v = min(v, *f.in.Max)
	}
	if f.in.Min != nil && v < *f.in.Min {
		return false
	}
	f.number = v
	return true
}

// step is how much one step changes the input: 1 for a whole number, as on TradingView. The browser
// version's fields have no step for the others; a tenth, or a hundredth for an input whose own value is
// under a tenth, is proposed (P).
func (f *settingsInput) step() float64 {
	if f.in.Type == "int" {
		return 1
	}
	if d, _ := paramNumber(f.in.Default); d != 0 && math.Abs(d) < 0.1 {
		return 0.01
	}
	return 0.1
}

// stepBy moves the input's value by n steps, within its limits, and returns whether it changed.
func (f *settingsInput) stepBy(n int) bool {
	was := f.number
	v := f.number + float64(n)*f.step()
	if f.in.Min != nil {
		v = max(v, *f.in.Min)
	}
	f.set(math.Round(v*1e9) / 1e9)
	f.text.SetText(f.format())
	return f.number != was
}

// value is what Ok writes for the input.
func (f *settingsInput) value() any {
	if f.in.Type == "select" || f.in.Type == "source" {
		if f.sel.Value >= 0 && f.sel.Value < len(f.vals) {
			return f.vals[f.sel.Value]
		}
		return ""
	}
	return f.number
}

// result is what the form says now.
func (st *indSettings) result() settingsResult {
	r := settingsResult{wait: true}
	if !st.reset {
		r.params, r.colors = map[string]any{}, map[string]string{}
		for _, f := range st.inputs {
			r.params[f.in.Key] = f.value()
		}
		for _, o := range st.outputs {
			if c, ok := o.written(); ok {
				r.colors[o.out.Key] = c
			}
		}
		if st.tf.Value >= 0 && st.tf.Value < len(st.tfs) {
			r.tf = st.tfs[st.tf.Value]
		}
		r.wait = st.wait.Value || r.tf == ""
	}
	if !st.reset {
		r.styles = st.stylesResult()
	}
	p, _ := json.Marshal(r.params)
	c, _ := json.Marshal(r.colors)
	r.key = string(p) + "\n" + string(c) + "\n" + r.tf + "\n" + strconv.FormatBool(r.wait) + "\n" + stylesKey(r.styles)
	return r
}

// stylesResult is the line styles the indicator has with the widths and styles the popup picked put over them:
// an output that picked none keeps its entry as it is, with the keys the build doesn't know.
func (st *indSettings) stylesResult() *state.Ordered[state.LineStyle] {
	out := state.CloneIndicators([]state.Indicator{st.orig})[0].Styles
	for _, o := range st.outputs {
		if !o.widthPicked && !o.dashPicked {
			continue
		}
		if out == nil {
			out = state.NewOrdered[state.LineStyle]()
		}
		ls, _ := out.Get(o.out.Key)
		if o.widthPicked {
			w := o.width
			ls.Width = &w
		}
		if o.dashPicked {
			d := dashNames[o.dash]
			ls.Dash = &d
		}
		out.Set(o.out.Key, ls)
	}
	return out
}

// stylesKey is styles as text, for comparing two results.
func stylesKey(styles *state.Ordered[state.LineStyle]) string {
	var b strings.Builder
	for _, k := range styles.Keys() {
		ls, _ := styles.Get(k)
		fmt.Fprintf(&b, "%s:", k)
		if ls.Width != nil {
			fmt.Fprintf(&b, "%d", *ls.Width)
		}
		b.WriteString("/")
		if ls.Dash != nil {
			b.WriteString(*ls.Dash)
		}
		b.WriteString(";")
	}
	return b.String()
}

// resetForm puts every field back to the indicator's own, as TradingView's "Reset settings".
func (s *Shell) resetForm() {
	st := &s.settings
	none := indicators.Spec{UID: st.uid, ID: st.def.ID, Params: map[string]any{}}
	all := indicators.SpecsOf(s.shown.Indicators)
	lib := s.settingsLib()
	for i, in := range st.def.Inputs {
		st.inputs[i] = s.newSettingsInput(in, none, all, lib)
	}
	for i, o := range indicators.Shown(st.def).Outputs { // in the order the rows were made in
		st.outputs[i] = newSettingsOutput(o, "", indicators.LineStyle{})
	}
	st.tf.Value, st.wait.Value = 0, true
	st.palette.Close(&s.host)
	st.paletteFor = -1
	st.reset = true
}

// preview shows the form on the chart without writing it: the view's entry of the indicator is what Ok
// would write, and the indicators are computed from the view. A sync with the state puts the state's entry
// back, and the next frame of the dialog the form's again.
func (s *Shell) preview() {
	st := &s.settings
	st.previews++
	i := slices.IndexFunc(s.shown.Indicators, func(in state.Indicator) bool { return in.UID != nil && *in.UID == st.uid })
	if i < 0 {
		return
	}
	want := cloneIndicators([]state.Indicator{st.orig})[0]
	if r := st.result(); r.key != st.openKey {
		want.Params, want.Colors, want.TF = settingsJSON(r)
		want.TFWait = waitJSON(r.wait)
		want.Styles = state.CloneIndicators([]state.Indicator{{Styles: r.styles}})[0].Styles
	}
	if h := s.shown.Indicators[i].Hidden; h != nil {
		hidden := *h
		want.Hidden = &hidden
	}
	if !sameIndicators([]state.Indicator{want}, s.shown.Indicators[i:i+1]) {
		s.shown.Indicators[i] = want
		s.studies.due = true
	}
}

// settingsJSON is r as an indicator's entry has it.
func settingsJSON(r settingsResult) (params, colors json.RawMessage, tf *string) {
	params, colors = json.RawMessage(`{}`), json.RawMessage(`{}`)
	if p, err := json.Marshal(r.params); err == nil && r.params != nil {
		params = p
	}
	if c, err := json.Marshal(r.colors); err == nil && r.colors != nil {
		colors = c
	}
	if r.tf != "" {
		tf = &r.tf
	}
	return params, colors, tf
}

// settingsClosed is the dialog's OnClose. Unless Cancel closed it, the fields are read once more, as a
// field that is being typed in is when it is left, and what changed is written. Otherwise the chart shows
// the state's indicator again.
func (s *Shell) settingsClosed() {
	if s.onSlot(s.settings.slot, s.settingsClosed) {
		return
	}
	st := &s.settings
	if !st.open {
		return
	}
	st.open = false
	st.palette.Close(&s.host)
	if !st.cancelled && s.settingsIndicator() {
		changed := false
		for _, f := range st.inputs {
			changed = f.commit(true) || changed
		}
		if changed {
			st.reset = false
		}
		if r := st.result(); r.key != st.openKey {
			s.setIndicatorStyled(st.uid, r.params, r.colors, r.tf, r.wait, r.styles, stylesKey(r.styles) != stylesKey(st.orig.Styles))
			return
		}
	}
	s.sync()
}

// settingsIndicator is whether the indicator the dialog is for is still on the pane on screen.
func (s *Shell) settingsIndicator() bool {
	uid := s.settings.uid
	return slices.ContainsFunc(s.shown.Indicators, func(in state.Indicator) bool { return in.UID != nil && *in.UID == uid })
}

// closeSettings closes the dialog, keeping what was changed or not.
func (s *Shell) closeSettings(keep bool) {
	s.settings.cancelled = !keep
	s.settings.dialog.Close(&s.host)
}

// settingsEvents reads what was done in the dialog since the last frame. It returns false when that
// closed it.
func (s *Shell) settingsEvents(gtx layout.Context) bool {
	st := &s.settings
	if !s.settingsIndicator() { // removed somewhere else
		s.closeSettings(false)
		return false
	}
	if st.tabs.Changed(gtx) {
		st.tab = st.tabs.Selected
		st.palette.Close(&s.host)
	}
	changed := false
	for _, f := range st.inputs {
		switch f.in.Type {
		case "select", "source":
			changed = f.sel.Changed(gtx) || changed
			continue
		}
		if n := f.text.Stepped(gtx); n != 0 {
			// What was typed is the number that is stepped from. A step that moves nothing is no change.
			changed = f.commit(true) || changed
			changed = f.stepBy(n) || changed
		}
		if _, ok := f.text.Submitted(gtx); ok {
			changed = f.commit(false) || changed
		}
		focused := f.text.Focused(gtx)
		if f.focused && !focused {
			changed = f.commit(true) || changed
		}
		f.focused = focused
		if f.in.Type == "time" && f.pick.Clicked(gtx) {
			uid, key := st.uid, f.in.Key
			s.closeSettings(true)
			s.pickAnchor(uid, key)
			return false
		}
	}
	changed = st.tf.Changed(gtx) || changed
	st.wait.Disabled = st.tf.Value <= 0 // the chart's own bars
	changed = st.wait.Changed(gtx) || changed
	for i, o := range st.outputs {
		for o.button.Clicked(gtx) {
			if st.palette.IsOpen(&s.host) && st.paletteFor == i {
				st.palette.Close(&s.host)
				continue
			}
			st.paletteFor, st.palette.Value = i, o.color
			// A line has its width and style under the colours, as a drawing's does (stage 2's popup).
			st.palette.Line, st.palette.NoOpacity = o.out.Kind != "histogram" && !o.out.Dots, true
			st.palette.Width, st.palette.Dash = o.width, o.dash
			st.palette.Open(&s.host, &o.button)
		}
	}
	for {
		c, ok := st.palette.Picked(gtx)
		if !ok {
			break
		}
		if st.paletteFor >= 0 && st.paletteFor < len(st.outputs) {
			o := st.outputs[st.paletteFor]
			o.color, o.picked, changed = c, true, true
		}
	}
	for {
		w, ok := st.palette.WidthPicked(gtx)
		if !ok {
			break
		}
		if st.paletteFor >= 0 && st.paletteFor < len(st.outputs) {
			o := st.outputs[st.paletteFor]
			o.width, o.widthPicked, changed = w, true, true
		}
	}
	for {
		d, ok := st.palette.DashPicked(gtx)
		if !ok {
			break
		}
		if st.paletteFor >= 0 && st.paletteFor < len(st.outputs) && d >= 0 && d < len(dashNames) {
			o := st.outputs[st.paletteFor]
			o.dash, o.dashPicked, changed = d, true, true
		}
	}
	if changed {
		st.reset = false
	}
	if st.defaults.Changed(gtx) {
		st.defaults.Value = -1
		s.resetForm()
		changed = true
	}
	for st.cancel.Clicked(gtx) {
		s.closeSettings(false)
		return false
	}
	for st.ok.Clicked(gtx) {
		s.closeSettings(true)
		return false
	}
	if changed || !st.previewed || st.previewSync != s.syncs {
		s.preview()
		st.previewed, st.previewSync = true, s.syncs
	}
	return true
}

// layoutSettings is the dialog's body: the tabs, and the form of the selected one.
func (s *Shell) layoutSettings(gtx layout.Context) layout.Dimensions {
	if d, ok := s.onSlotLayout(s.settings.slot, gtx, s.layoutSettings); ok {
		return d
	}
	st, th := &s.settings, s.th
	if gtx.Enabled() && !s.settingsEvents(gtx) {
		return layout.Dimensions{}
	}
	width := gtx.Constraints.Max.X
	tabs := st.tabs.Layout(gtx, th).Size.Y
	fgtx := gtx
	fgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	at := op.Offset(image.Pt(0, tabs+gtx.Dp(setPadY))).Push(gtx.Ops)
	var form int
	if st.tabs.Selected == 1 {
		form = s.layoutStyle(fgtx)
	} else {
		form = s.layoutInputs(fgtx)
	}
	at.Pop()
	return layout.Dimensions{Size: image.Pt(width, tabs+max(gtx.Dp(setMinBody), form+2*gtx.Dp(setPadY)))}
}

// settingsRow draws a row's label at the left of a row at y and its control at x, width px wide, in the
// middle of the row's height.
func (s *Shell) settingsRow(gtx layout.Context, y int, label string, x, width int, control layout.Widget) {
	th := s.th
	row := gtx.Dp(setRow)
	if label != "" {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(0, x-gtx.Dp(setLabelGap)), row)}
		m := op.Record(gtx.Ops)
		d := th.Wrapped(lgtx, label, kit.Roomy, th.Text) // a name longer than its column takes two lines
		drawn := m.Stop()
		at := op.Offset(image.Pt(0, y+(row-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
	}
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, row)}
	at := op.Offset(image.Pt(x, y+(row-gtx.Dp(setControl))/2)).Push(gtx.Ops)
	control(cgtx)
	at.Pop()
}

// inputsColumn is how wide a control of Inputs is: setField, as TradingView's grid of 240 and 100, whatever
// it shows. A select's text that has no room is cut off, as TradingView's is. Only a time input's field is
// wider, as wide as a time: it is TradeCraft's own, where TradingView has a date field and a time field.
func (s *Shell) inputsColumn(gtx layout.Context, f *settingsInput) int {
	col := gtx.Dp(setField)
	if f != nil && f.in.Type == "time" {
		th := s.th
		col = max(col, th.Measure(gtx, timeLayout, kit.Roomy).X+gtx.Dp(setFieldRoom+2), th.Measure(gtx, pickOnChart, kit.Large).X+gtx.Dp(2*12+2))
	}
	return col
}

// layoutInputs draws the Inputs tab and returns how high it is: a row for each input, a row for the
// timeframe, the box to wait for its closes and the hint.
func (s *Shell) layoutInputs(gtx layout.Context) int {
	st, th := &s.settings, s.th
	width, row := gtx.Constraints.Max.X, gtx.Dp(setRow)
	col := s.inputsColumn(gtx, nil)
	x := width - col
	y := 0
	for _, f := range st.inputs {
		col, x := col, x
		if f.in.Type == "time" {
			col = s.inputsColumn(gtx, f)
			x = width - col
		}
		switch f.in.Type {
		case "select", "source":
			s.settingsRow(gtx, y, f.in.Label, x, col, func(gtx layout.Context) layout.Dimensions { return f.sel.Layout(gtx, th) })
		case "time":
			s.settingsRow(gtx, y, f.in.Label, x, col, func(gtx layout.Context) layout.Dimensions { return f.text.Layout(gtx, th, &s.focus) })
			y += row
			s.settingsRow(gtx, y, "", x, col, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return f.pick.Layout(gtx, th)
			})
		default:
			s.settingsRow(gtx, y, f.in.Label, x, col, func(gtx layout.Context) layout.Dimensions { return f.text.Layout(gtx, th, &s.focus) })
		}
		y += row
	}
	if len(st.inputs) == 0 {
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(width, row)}
		m := op.Record(gtx.Ops)
		d := th.Label(lgtx, settingsNoInput, kit.Roomy, th.Muted)
		drawn := m.Stop()
		at := op.Offset(image.Pt(0, (row-d.Size.Y)/2)).Push(gtx.Ops)
		drawn.Add(gtx.Ops)
		at.Pop()
		y += row
	}
	s.settingsRow(gtx, y, "Timeframe", x, col, func(gtx layout.Context) layout.Dimensions { return st.tf.Layout(gtx, th) })
	y += row
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(width, row)}
	m := op.Record(gtx.Ops)
	d := st.wait.Layout(cgtx, th)
	box := m.Stop()
	tr := op.Offset(image.Pt(0, y+(row-d.Size.Y)/2)).Push(gtx.Ops)
	box.Add(gtx.Ops)
	tr.Pop()
	y += row + gtx.Dp(setHintGap)
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(width, 1<<20)}
	at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	y += th.Wrapped(hgtx, settingsHint, kit.Small, th.Muted).Size.Y
	at.Pop()
	return y
}

// layoutStyle draws the Style tab and returns how high it is: a row for each output, with its colour
// after the longest label.
func (s *Shell) layoutStyle(gtx layout.Context) int {
	st, th := &s.settings, s.th
	row := gtx.Dp(setRow)
	x := 0
	for _, o := range st.outputs {
		x = max(x, th.Measure(gtx, o.out.Label, kit.Roomy).X)
	}
	x = min(x+gtx.Dp(setLabelGap), gtx.Constraints.Max.X/2)
	y := 0
	for i, o := range st.outputs {
		o.button.Label = o.out.Label + " colour"
		o.button.Open = st.paletteFor == i && st.palette.IsOpen(&s.host)
		s.settingsRow(gtx, y, o.out.Label, x, 0, func(gtx layout.Context) layout.Dimensions {
			if o.out.Kind == "histogram" || o.out.Dots {
				return kit.Swatch(gtx, th, &o.button, o.color)
			}
			return kit.SwatchStyled(gtx, th, &o.button, o.color, unit.Dp(o.width), o.dash)
		})
		y += row
	}
	return y
}

// pickAnchor waits for a click on the chart and gives the time input key of the indicator uid the bar
// that is clicked, as the browser version does for Anchored VWAP. Esc keeps the value it has.
func (s *Shell) pickAnchor(uid, key string) {
	s.settings.anchor = anchorPick{uid: uid, key: key, on: true}
	s.chart.PickBar(true)
	s.host.Toast(anchorToast, kit.Info)
	s.cfg.Wake() // a frame in which the chart asks for Esc
}

// anchorEvents gives the indicator that waits for an anchor the bar that was clicked. It is called after
// the chart's Layout.
func (s *Shell) anchorEvents() {
	a := &s.settings.anchor
	if !a.on {
		return
	}
	uid := a.uid
	if !slices.ContainsFunc(s.shown.Indicators, func(in state.Indicator) bool { return in.UID != nil && *in.UID == uid }) {
		// The indicator is gone: nothing waits for the click.
		a.on = false
		s.chart.PickBar(false)
		return
	}
	t, ok := s.chart.PickedBar()
	if !ok {
		a.on = s.chart.PickingBar() // Esc ended it
		return
	}
	a.on = false
	d := s.chart.Data()
	if d == nil || len(d.Bars) == 0 {
		return
	}
	i := anchorBar(d.Bars, t)
	at, key := d.Bars[i].Time, a.key
	found := false
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for k := range inds {
			in := &inds[k]
			if in.UID == nil || *in.UID != uid {
				continue
			}
			params := map[string]json.RawMessage{}
			if len(in.Params) > 0 && json.Unmarshal(in.Params, &params) != nil {
				params = map[string]json.RawMessage{}
			}
			params[key] = json.RawMessage(strconv.FormatInt(at, 10))
			if p, err := json.Marshal(params); err == nil {
				in.Params, found = p, true
			}
		}
		return inds
	})
	if found {
		s.host.Toast(anchoredToast, kit.Info)
	}
}

// anchorBar is the bar a click at the time at anchors to: the click is on a bar as the chart type shows
// them, and the anchor is the last of the bars as they came that isn't after it, as in the browser, or the
// first when all are. bars isn't empty.
func anchorBar(bars []series.Candle, at int64) int {
	i := 0
	for k, b := range bars {
		if b.Time > at {
			break
		}
		i = k
	}
	return i
}
