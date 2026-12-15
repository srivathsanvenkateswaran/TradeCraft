package server_test

import (
	"encoding/json"
	"testing"
	"time"

	"tradecraft/internal/providers"
)

func TestHealthListsRests(t *testing.T) {
	_, do := testServer(t)
	read := func() map[string]map[string]any {
		st, b := do("GET", "/api/health", "")
		var h struct {
			Providers map[string]map[string]any `json:"providers"`
		}
		if err := json.Unmarshal(b, &h); st != 200 || err != nil {
			t.Fatalf("%d %s", st, b)
		}
		return h.Providers
	}
	for name, p := range read() {
		if _, ok := p["resting"]; ok {
			t.Fatalf("%s resting before anything rested: %v", name, p)
		}
	}
	until := time.Now().Add(30 * time.Second)
	providers.ActiveLimiter().Rest("coinbase", until, "Coinbase asked us to wait")
	defer providers.ActiveLimiter().Rest("coinbase", time.Time{}, "")
	p := read()["coinbase"]
	if p == nil || p["resting"] != until.UTC().Format("2006-01-02T15:04:05.000Z") || p["restingWhy"] != "Coinbase asked us to wait" {
		t.Fatalf("coinbase in health: %v", p)
	}
}
