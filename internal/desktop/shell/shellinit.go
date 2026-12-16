package shell

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// shellInit is a function New runs on every shell.
type shellInit struct {
	id string
	fn func(s *Shell)
}

// shellInits is them, in the order of their ids.
var shellInits []shellInit

// addShellInit has fn run by New on every shell, after its own init functions and in the order of the
// ids: where a file calls s.addHeaderItem and s.addBinding and sets up its part of the Shell, so that
// New isn't edited for it. It is called from an init function. An id that is taken is a conflict
// (registryConflicts).
func addShellInit(id string, fn func(s *Shell)) {
	if slices.ContainsFunc(shellInits, func(i shellInit) bool { return i.id == id }) {
		registryConflicts = append(registryConflicts, "shell init "+id+" is registered twice")
		return
	}
	shellInits = append(shellInits, shellInit{id, fn})
	slices.SortStableFunc(shellInits, func(a, b shellInit) int { return cmp.Compare(a.id, b.id) })
}

// runShellInits runs the registered inits, and logs the tables' conflicts once for the shell.
func (s *Shell) runShellInits() {
	for _, c := range registryConflicts {
		logf("shell: %s", c)
	}
	for _, i := range shellInits {
		i.fn(s)
	}
}

// studyKind runs the studies whose id starts with its prefix instead of Data.Compute: "strategy:" and
// "fin:" in later pull requests.
type studyKind struct {
	Prefix string
	// Run is called on the goroutine of the slot's run of studies: it reads cfg and its arguments, never
	// the Shell or the slot. bars are the chart's display bars, cut at the moment in a replay. Its result
	// comes back with the slot's other studies and is dropped with them when the bars have moved. A nil
	// result draws nothing. With Run itself nil the kind runs on its own, in its slot's field, and neither
	// the slot's run nor a replay's step waits for it.
	Run func(ctx context.Context, cfg *Config, ind state.Indicator, symbol, tf string, bars []series.Candle) (*ta.Result, error)
	// Def is the study's name, inputs and outputs for the legend and the settings dialog; nil, or a nil
	// result, is a study with its id for a name and nothing else.
	Def func(ind state.Indicator) *ta.Def
	// Dialog opens a dialog of the kind's own for the study with the uid key, instead of the indicator
	// settings; false, or nil, is the usual one.
	Dialog func(s *Shell, sl *slot, key string) bool
}

// studyKinds is the kinds, by prefix.
var studyKinds = registry[studyKind]{what: "study kind"}

// addStudyKind registers a kind, from an init function.
func addStudyKind(k studyKind) { studyKinds.add(k.Prefix, len(studyKinds.rows)*10+10, k, 1) }

// studyKindOf is the kind that runs the study with the id: of two whose prefixes both fit, the one with
// the longer prefix, as a page's kind is found (pages.Register).
func studyKindOf(id string) (*studyKind, bool) {
	var best *studyKind
	for i := range studyKinds.rows {
		if k := &studyKinds.rows[i].v; strings.HasPrefix(id, k.Prefix) && (best == nil || len(k.Prefix) > len(best.Prefix)) {
			best = k
		}
	}
	return best, best != nil
}

// kindIndicator is the study as a kind is given it: its id and its params.
func kindIndicator(id string, params map[string]any) state.Indicator {
	ind := state.Indicator{ID: &id}
	if len(params) > 0 {
		if b, err := json.Marshal(params); err == nil {
			ind.Params = b
		}
	}
	return ind
}

// kindDef is the definition of a kind's study.
func kindDef(k *studyKind, ind state.Indicator) ta.Def {
	if k.Def != nil {
		if d := k.Def(ind); d != nil {
			return *d
		}
	}
	return ta.Def{ID: *ind.ID, Name: *ind.ID}
}

// replayStepHooks is what runs on every replay step.
var replayStepHooks []func(s *Shell, sl *slot, bar series.Candle)

// addReplayStepHook runs fn on every replay step of a slot, within it, after the cut moved: replay trading
// and strategies. bar is the last bar the chart shows, with its values so far while it forms (an update
// interval shorter than the chart's): the same Time comes again at the next step, grown; another Time is
// a new bar. It isn't called for the step that starts or restarts a replay, for a new cut at the same
// moment (an interval or mode change), or for a safe cut. A hook runs in a frame: what it writes goes in
// one update, and not at every step of a replay that plays. It is called from an init function.
func addReplayStepHook(fn func(s *Shell, sl *slot, bar series.Candle)) {
	replayStepHooks = append(replayStepHooks, fn)
}

// onClose has stop run when the shell closes: every shell takes AlertsData.Fired and TradingData.Changed
// for itself in its init, and gives their stops here. It is for the goroutine that lays the shell out.
func (s *Shell) onClose(stop func()) {
	if stop != nil {
		s.closers = append(s.closers, stop)
	}
}
