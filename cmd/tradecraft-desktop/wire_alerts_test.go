package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tradecraft/internal/alerts"
	"tradecraft/internal/store"
)

// The desktop's alerts are the process's manager itself: what a shell adds, edits and removes is the
// manager's, a refusal has the manager's words, and a fire reaches who listens until they stop.
func TestTheDesktopsAlertsAreTheManagers(t *testing.T) {
	old := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = old })
	m := alerts.New()
	a := managerAlerts{m}
	ctx := context.Background()
	made, err := a.Add(ctx, json.RawMessage(`{"symbol":"BINANCE:BTCUSDT","tf":"1h","left":"close","op":"crosses","right":100000,"trigger":"once","later":{"b":1,"a":2}}`))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		ID    string  `json:"id"`
		Right float64 `json:"right"`
	}
	if json.Unmarshal(made, &v) != nil || v.ID == "" || v.Right != 100000 {
		t.Fatalf("the alert made is %s", made)
	}
	if got := m.List(); len(got) != 1 {
		t.Fatalf("the manager has %d alerts", len(got))
	}
	patched, err := a.Update(ctx, v.ID, json.RawMessage(`{"right":101000}`))
	if err != nil || json.Unmarshal(patched, &v) != nil || v.Right != 101000 {
		t.Fatalf("the patched alert is %s, %v", patched, err)
	}
	if _, err := a.Update(ctx, v.ID, json.RawMessage(`{"op":"sideways"}`)); err == nil || !strings.Contains(err.Error(), "Unknown operator") {
		t.Errorf("a bad operator is answered %v", err)
	}
	if _, err := a.Add(ctx, json.RawMessage(`[1]`)); err == nil {
		t.Error("a list was taken for an alert")
	}
	list, err := a.List(ctx)
	if err != nil || len(list) != 1 || !strings.Contains(string(list[0]), `"right":101000`) {
		t.Errorf("the list is %s, %v", list, err)
	}
	if log, err := a.Log(ctx); err != nil || len(log) != 0 {
		t.Errorf("the log is %s, %v", log, err)
	}
	if err := a.Remove(ctx, v.ID); err != nil || len(m.List()) != 0 {
		t.Errorf("after the removal the manager has %d alerts, %v", len(m.List()), err)
	}
}
