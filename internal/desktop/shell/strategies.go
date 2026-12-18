package shell

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"

	"tradecraft/internal/backtest"
	"tradecraft/internal/desktop/chart"
	"tradecraft/internal/desktop/icons"
	"tradecraft/internal/desktop/kit"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// Strategies as TradingView shows strategies, with rules in place of Pine (overview, decision 14): the
// Indicators dialog lists the examples and the saved ones under Strategies; one added to a chart is a study
// of the pane with the id "strategy:<name>" and the strategy in today's JSON as its params, so it is saved,
// synced and templated as a study, and today's browser version keeps it as an indicator it doesn't know.
// A chart has one strategy (measurements 34.4, from TradingView's help page): adding another replaces it
// in the same update (P).
//
// The study draws nothing by itself. Its run is the chart's own (strategy_run.go), its trades are the
// chart's trade marks (strategy_marks.go), and its report is the Strategy Tester's (tester.go).

// strategyPrefix starts the id of a study that is a strategy.
const strategyPrefix = "strategy:"

// The keys of a strategy's JSON that its settings dialog has under Properties; the rest are its rules, on
// Inputs. marksKey, false, hides its trades on the chart (the dialog's Style); it is the shell's own key in
// the study's params, which the engine doesn't read and a saved strategy doesn't keep.
var strategyPropKeys = []string{"initialCapital", "positionPct", "feePct", "slippagePct", "spreadPct", "intrabar"}

const marksKey = "marks"

// A strategy stored from now on has settingsKey at settingsVersion, and its settings dialog writes its money
// settings whatever they are. One stored before has no settingsKey: it was saved when the engine's defaults
// were 10,000 of capital, 0.1 % of commission and 0.05 % of slippage, and the dialog left out a setting that
// had its default, so those it lacks are read as they were then (oldCosts). A new strategy, an example or
// JSON typed in, gets TradingView's defaults.
const (
	settingsKey     = "settingsVersion"
	settingsVersion = 2.0
)

// oldCosts is what the engine took for a missing setting before settingsVersion 2.
var oldCosts = []struct {
	key string
	val float64
}{{"initialCapital", 10000}, {"feePct", 0.1}, {"slippagePct", 0.05}}

// keepOldCosts is a stored strategy as it ran when it was stored: one without settingsKey gets the costs it
// lacks as they were then, and settingsKey; one with it is as it is.
func keepOldCosts(o *backtest.Object) *backtest.Object {
	if o == nil || o.Has(settingsKey) {
		return o
	}
	c := o.Clone()
	for _, d := range oldCosts {
		if !c.Has(d.key) {
			c.Set(d.key, d.val)
		}
	}
	c.Set(settingsKey, settingsVersion)
	return c
}

// stamped is a strategy that is new to the store with settingsKey, so that a setting it lacks is the
// engine's default from now on.
func stamped(o *backtest.Object) *backtest.Object {
	if o == nil || o.Has(settingsKey) {
		return o
	}
	c := o.Clone()
	c.Set(settingsKey, settingsVersion)
	return c
}

// The picker's ids of an example and of a saved strategy, before its name.
const (
	exampleItem = "ex:"
	savedItem   = "sv:"
)

func init() {
	// After My scripts, in its group (P: TradingView has Strategies as a chip of Technicals, which the
	// sources' column has no place for). The icon is the step line's, until the column has one of its own.
	addPickerSource(pickerSource{ID: "strategies", Name: "Strategies", Group: "PERSONAL", Order: 15, Icon: icons.TypeStep,
		Items: strategyItems, Add: func(s *Shell, it pickerItem) { s.addStrategyItem(it) }})
	// The kind runs itself: Run is nil, so the chart's run of studies and a replay's step have nothing to
	// wait for.
	addStudyKind(studyKind{Prefix: strategyPrefix,
		Def: func(ind state.Indicator) *ta.Def {
			return &ta.Def{ID: *ind.ID, Name: strings.TrimPrefix(*ind.ID, strategyPrefix), Overlay: true}
		},
		Dialog: func(s *Shell, sl *slot, key string) bool {
			s.openStrategyDialog(sl, key)
			return true
		}})
	onSlotFrame(strategyFrame)
}

// isStrategy is whether the study is a strategy.
func isStrategy(in state.Indicator) bool {
	return in.ID != nil && in.UID != nil && *in.UID != "" && strings.HasPrefix(*in.ID, strategyPrefix)
}

// strategyStudy is the strategy of the chart the shell works on: the first of its pane's studies that is
// one.
func (s *Shell) strategyStudy() (state.Indicator, bool) {
	for _, in := range s.shown.Indicators {
		if isStrategy(in) {
			return in, true
		}
	}
	return state.Indicator{}, false
}

// strategyName is the study's strategy's name.
func strategyName(in state.Indicator) string { return strings.TrimPrefix(*in.ID, strategyPrefix) }

// strategyObject is the study's params as the engine takes a strategy, in their order; a study stored
// before settingsVersion 2 with the costs it ran with then (keepOldCosts).
func strategyObject(ind state.Indicator) (*backtest.Object, error) {
	if len(ind.Params) == 0 {
		return stamped(backtest.NewObject()), nil
	}
	v, err := backtest.Decode(ind.Params)
	if err != nil {
		return nil, fmt.Errorf("The strategy's rules can't be read: %v", err)
	}
	o, ok := v.(*backtest.Object)
	if !ok {
		return nil, errors.New("The strategy's rules aren't a JSON object")
	}
	return keepOldCosts(o), nil
}

// strategyOf is the study's strategy in two parts, each with its keys in their order: the rules, which
// the settings dialog has on Inputs, and the properties. The shell's own keys are in neither.
func strategyOf(ind state.Indicator) (rules *backtest.Object, props *backtest.Object, err error) {
	o, err := strategyObject(ind)
	if err != nil {
		return nil, nil, err
	}
	rules, props = backtest.NewObject(), backtest.NewObject()
	for _, k := range o.Keys() {
		v, _ := o.Get(k)
		switch {
		case k == marksKey, k == settingsKey:
		case slices.Contains(strategyPropKeys, k):
			props.Set(k, v)
		default:
			rules.Set(k, v)
		}
	}
	return rules, props, nil
}

// savedStrategies is the state's saved strategies by name, in their order, as today's browser version
// writes them, each one saved before settingsVersion 2 with the costs it had then. A key that isn't an
// object is passed by.
func (s *Shell) savedStrategies() *backtest.Object {
	var raw []byte
	s.cfg.State.View(func(st *state.State) { raw = slices.Clone(st.Strategies) })
	out := backtest.NewObject()
	if len(raw) == 0 {
		return out
	}
	v, err := backtest.Decode(raw)
	if err != nil {
		return out
	}
	all, _ := v.(*backtest.Object)
	for _, k := range all.Keys() {
		if o, ok := backtest.Prop(all, k).(*backtest.Object); ok {
			out.Set(k, keepOldCosts(o))
		}
	}
	return out
}

// strategyItems is the Strategies source's rows: the examples, then the saved ones.
func strategyItems(s *Shell) []pickerItem {
	var out []pickerItem
	for _, name := range backtest.ExampleNames() {
		out = append(out, pickerItem{ID: exampleItem + name, Name: name})
	}
	for _, name := range s.savedStrategies().Keys() {
		out = append(out, pickerItem{ID: savedItem + name, Name: name})
	}
	return out
}

// addStrategyItem adds the row's strategy to the chart.
func (s *Shell) addStrategyItem(it pickerItem) {
	var strat *backtest.Object
	if name, ok := strings.CutPrefix(it.ID, exampleItem); ok {
		strat = backtest.Example(name)
	} else if name, ok := strings.CutPrefix(it.ID, savedItem); ok {
		strat, _ = backtest.Prop(s.savedStrategies(), name).(*backtest.Object)
	}
	if strat == nil {
		s.host.Toast("That strategy isn't there any more", kit.Failure)
		s.pickerSourcesChanged()
		return
	}
	s.addStrategy(it.Name, strat)
}

// addStrategy puts the strategy on the chart the shell works on, in one update, in place of the one it
// has, and opens the Strategy Tester. It returns the new study's uid.
func (s *Shell) addStrategy(name string, strat *backtest.Object) (uid string) {
	params, err := backtest.Marshal(stamped(strat))
	if err != nil {
		s.host.Toast("Couldn't add "+name+": "+err.Error(), kit.Failure)
		return ""
	}
	uid = s.nextUID()
	id := strategyPrefix + name
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		u, i := uid, id
		kept := slices.DeleteFunc(cloneIndicators(inds), isStrategy)
		return append(kept, state.Indicator{UID: &u, ID: &i, Params: params})
	})
	s.host.Toast("Added "+name, kit.Info)
	s.openBottom(testerTabID)
	return uid
}

// setStrategy gives the strategy study uid of the chart the shell works on another strategy and name, in
// one update: what its settings dialog's OK writes. Its other keys stay.
func (s *Shell) setStrategy(uid, name string, strat *backtest.Object) {
	params, err := backtest.Marshal(strat)
	if err != nil {
		return
	}
	id := strategyPrefix + name
	s.changeIndicators(func(inds []state.Indicator) []state.Indicator {
		for k := range inds {
			if in := &inds[k]; in.UID != nil && *in.UID == uid {
				i := id
				in.ID, in.Params = &i, params
			}
		}
		return inds
	})
}

// strategyArgs is what follows a strategy's name in its legend row: its capital, its order size and its
// commission (P: TradingView's row wasn't measured).
func strategyArgs(strat *backtest.Object) string {
	set := backtest.Settings(strat)
	num := func(k string) string { return backtest.NumString(backtest.Num(backtest.Prop(set, k))) }
	return num("initialCapital") + " " + num("positionPct") + "% " + num("feePct") + "%"
}

// strategyFrame is the strategy's part of a chart's frame (onSlotFrame): early it takes a run that ended
// and gives the chart its marks and its legend row, late it starts the run that is due.
func strategyFrame(s *Shell, sl *slot, _ layout.Context, late bool) {
	ind, has := s.strategyStudy()
	if late {
		s.startStrategy(sl, ind, has)
		return
	}
	s.takeStrategy(sl, ind, has)
	s.takeQuant(sl)
	s.showStrategy(sl, ind, has)
}

// showStrategy gives the chart what the strategy's report says: its trades as marks, and its legend row's
// name, properties and error. The row is the study that the chart's run of studies made for the kind, with
// the id for a name; it is set again whenever that run or a replay's step has replaced it.
func (s *Shell) showStrategy(sl *slot, ind state.Indicator, has bool) {
	st := &sl.strat
	run := st.run
	owner, shown := "", (*strategyRun)(nil)
	if has && run != nil && run.Err == nil && run.key.uid == *ind.UID && !(ind.Hidden != nil && *ind.Hidden) && run.marks {
		owner, shown = *ind.ID, run
	}
	if owner != st.marksOwner || shown != st.marksRun {
		if st.marksOwner != "" && st.marksOwner != owner {
			s.chart.SetTradeMarks(st.marksOwner, nil)
		}
		if owner != "" {
			s.chart.SetTradeMarks(owner, tradeMarks(shown.Result, strategyName(ind)))
		}
		st.marksOwner, st.marksRun = owner, shown
	}
	if !has {
		return
	}
	studies := s.chart.Studies()
	k := slices.IndexFunc(studies, func(x chart.Study) bool { return x.ID == *ind.UID })
	if k < 0 {
		return
	}
	if string(ind.Params) != st.argsFor || !st.argsOK {
		st.argsFor, st.argsOK, st.args = string(ind.Params), true, ""
		if strat, err := strategyObject(ind); err == nil {
			st.args = strategyArgs(strat)
		}
	}
	name, args, why := strategyName(ind), st.args, ""
	if run != nil && run.Err != nil && run.key.uid == *ind.UID {
		why = run.Err.Error()
	}
	if x := &studies[k]; x.Name != name || x.Args != args || x.Err != why {
		next := slices.Clone(studies)
		next[k].Name, next[k].Args, next[k].Err = name, args, why
		s.chart.SetStudies(next)
	}
}
