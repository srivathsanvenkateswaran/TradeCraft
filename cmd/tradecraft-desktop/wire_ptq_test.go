package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/ptq"
	"tradecraft/internal/ta"
)

// A tab's shell has the process's PTQ connector and its imports, the same for every tab, and its Data reads
// the live spread.
func TestTheTesterIsWired(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame()
	var cfg shell.Config
	for _, f := range wirings {
		f(&cfg, d, d.wins[0].tabs[0])
	}
	if cfg.PTQ == nil || cfg.Imports == nil {
		t.Fatalf("the shell has PTQ %v and imports %v", cfg.PTQ != nil, cfg.Imports != nil)
	}
	if _, ok := any(&providerData{}).(shell.Spreads); !ok {
		t.Error("the desktop's Data doesn't read the live spread")
	}
	// A signal file becomes a custom indicator of this process, and the answer is the rules that trade it.
	t.Cleanup(func() { ta.Unregister("custom:signal-wired") })
	rules, err := cfg.Imports.Signal(context.Background(), "wired.csv", []byte("time,position\n2024-01-01,1\n2024-01-02,0\n2024-01-03,-1\n"))
	if err != nil {
		t.Fatal(err)
	}
	var strat struct {
		Indicators struct {
			Signal struct{ ID string }
		}
		EntryLong []json.RawMessage
	}
	if err := json.Unmarshal(rules, &strat); err != nil || strat.Indicators.Signal.ID != "custom:signal-wired" || len(strat.EntryLong) != 1 {
		t.Errorf("the import's rules are %s (%v)", rules, err)
	}
	if _, ok := ta.Get("custom:signal-wired"); !ok {
		t.Error("the signal's indicator isn't loaded")
	}
	// PTQ's refusal comes with its problems, as the route's answer has them.
	err = ptqError(&ptq.Error{Msg: "PTQ can't test this strategy as written.", Problems: []string{"No entry rule"}})
	if err == nil || !strings.Contains(err.Error(), "PTQ can't test this strategy as written.") || !strings.Contains(err.Error(), "No entry rule") {
		t.Errorf("a refusal's error is %v", err)
	}
}
