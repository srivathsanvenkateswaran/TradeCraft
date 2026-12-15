package providers

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for range 37 {
		if err := u.Add("tiingo", 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	again, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := again.Count("tiingo", 24*time.Hour, now); n != 37 {
		t.Fatalf("today's count after a restart: %d, want 37", n)
	}
	if n := again.Count("tiingo", 30*24*time.Hour, now); n != 37 {
		t.Fatalf("the month's count after a restart: %d, want 37", n)
	}
	if n := again.Count("tiingo", 24*time.Hour, now.Add(48*time.Hour)); n != 0 {
		t.Fatalf("two days later: %d, want 0", n)
	}
}

func TestUsageKeepsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	os.WriteFile(path, []byte(`{"later":{"x":1},"sources":{"fmp":{"day":"2026-12-15","dayCount":3,"note":"kept"}}}`), 0o644)
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	u.Add("coinbase", 1)
	u.Close()
	b, _ := os.ReadFile(path)
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	sources, _ := doc["sources"].(map[string]any)
	fmp, _ := sources["fmp"].(map[string]any)
	if doc["later"] == nil || fmp["note"] != "kept" || fmp["dayCount"] != 3.0 || sources["coinbase"] == nil {
		t.Fatalf("written %s", b)
	}
}

func TestACorruptUsageFileIsKept(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.json")
	os.WriteFile(path, []byte(`{"sources": {"tiingo": `), 0o644)
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	if n := u.Count("tiingo", 24*time.Hour, time.Now()); n != 0 {
		t.Fatalf("counted %d from a corrupt file", n)
	}
	bad, _ := filepath.Glob(filepath.Join(dir, "usage.json.bad-*"))
	if len(bad) != 1 {
		t.Fatalf("kept %q", bad)
	}
	if b, _ := os.ReadFile(bad[0]); string(b) != `{"sources": {"tiingo": ` {
		t.Fatalf("the kept file holds %q", b)
	}
	// Counting restarts at the provider's own count where it sends one.
	registerLimited(t, "headercount", Limit{Per: 24 * time.Hour, N: 1000, Budget: true})
	l := newLimiter(u, newFakeClock())
	l.Observe("headercount", map[string][]string{"X-Ratelimit-Limit": {"1000"}, "X-Ratelimit-Remaining": {"960"}}, 200)
	if n := u.Count("headercount", 24*time.Hour, l.clock.Now()); n != 40 {
		t.Fatalf("after the provider said 960 of 1,000 remain: %d, want 40", n)
	}
}
