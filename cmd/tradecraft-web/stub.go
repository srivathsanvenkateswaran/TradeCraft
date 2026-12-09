//go:build js && wasm

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"

	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/ta"
)

// errNotConnected is every answer of stubData. The shell shows it where the chart would be.
var errNotConnected = errors.New("The web version isn't connected yet.")

// stubData is the page's shell.Data until stage 1c asks the server.
type stubData struct{}

func (stubData) Candles(context.Context, string, string, int) (series.Chart, error) {
	return series.Chart{}, errNotConnected
}

func (stubData) CandlesBefore(context.Context, string, string, int64, int) (series.Chart, error) {
	return series.Chart{}, errNotConnected
}

func (stubData) Search(context.Context, string) ([]shell.Symbol, error) {
	return nil, errNotConnected
}

func (stubData) Resolve(context.Context, string) (string, error) {
	return "", errNotConnected
}

func (stubData) Quotes(context.Context, []string) (map[string]shell.Quote, error) {
	return nil, errNotConnected
}

func (stubData) Sources(context.Context) (map[string]shell.Source, error) {
	return nil, errNotConnected
}

func (stubData) Indicators(context.Context) ([]ta.Def, error) {
	return nil, errNotConnected
}

func (stubData) Compute(context.Context, string, []series.Candle, map[string]any) (*ta.Result, error) {
	return nil, errNotConnected
}

// Live is nil: the page has no live bars until stage 1c gives it the browser's WebSocket.
func (stubData) Live(string, string, string, func(live.Update)) shell.Feed { return nil }

// stubState is an empty state.State in memory: nothing is read and nothing is saved. Stage 1c replaces
// it with internal/state/remote.
type stubState struct {
	mu   sync.Mutex
	st   *state.State
	subs []*func(state.Change)
}

func newStubState() *stubState {
	st, err := state.Parse([]byte("{}"))
	if err != nil {
		panic(err) // "{}" is a state
	}
	return &stubState{st: st}
}

func (s *stubState) View(fn func(*state.State)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.st)
}

// Update changes the state and tells the subscribers which top-level keys changed, as state.Store does.
// A change that leaves a raw value that isn't JSON is undone, as state.Store undoes it.
func (s *stubState) Update(origin string, fn func(*state.State)) {
	s.mu.Lock()
	old := s.st.Clone()
	before, _ := topLevel(old) // it marshals: a change after which it doesn't is undone below
	fn(s.st)
	after, err := topLevel(s.st)
	if err != nil {
		s.st = old
		s.mu.Unlock()
		log.Printf("web: a change to the state is dropped: %v", err)
		return
	}
	subs := s.subs
	s.mu.Unlock()
	var keys []string
	for k, v := range after {
		if was, ok := before[k]; !ok || !bytes.Equal(was, v) {
			keys = append(keys, k)
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	slices.Sort(keys)
	for _, fn := range subs {
		(*fn)(state.Change{Origin: origin, Keys: keys})
	}
}

func (s *stubState) Subscribe(fn func(state.Change)) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sub := &fn
	s.subs = append(slices.Clone(s.subs), sub)
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.subs = slices.DeleteFunc(slices.Clone(s.subs), func(x *func(state.Change)) bool { return x == sub })
	}
}

// topLevel is the state's JSON by top-level key. The only error is a raw value that isn't JSON.
func topLevel(st *state.State) (map[string]json.RawMessage, error) {
	b, err := st.Marshal()
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// noPrefs is a shell.PrefsStore that keeps nothing. Stage 1c keeps the page's preferences in
// localStorage.
type noPrefs struct{}

func (noPrefs) Load() ([]byte, error) { return nil, nil }
func (noPrefs) Save([]byte) error     { return nil }
