package main

import (
	"os"
	"path/filepath"
	"testing"

	"tradecraft/internal/providers"
)

// The app counts the sources' requests in usage.json, and closing it closes the counts.
func TestTheAppOpensAndClosesTheCounts(t *testing.T) {
	home := tempHome(t)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	u := providers.ActiveLimiter().Usage()
	u.Add("coinbase", 1)
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home.DataDir, "usage.json")
	if err := os.Remove(file); err != nil {
		t.Fatalf("the counts weren't saved: %v", err)
	}
	u.Add("coinbase", 1)
	if err := u.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("written after the app closed: %v", err)
	}
}
