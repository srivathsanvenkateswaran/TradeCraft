package barstore

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnOldCacheMovesOnce(t *testing.T) {
	// An installed home of an earlier version kept its bars in data/cache/bars; they move to the cache folder.
	data, cache := t.TempDir(), t.TempDir()
	old, dir := filepath.Join(data, "cache", "bars"), filepath.Join(cache, "TradeCraft", "bars")
	month := filepath.Join("binance", "BTCUSDT", "1m", "2026-11.bin.gz")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(old, month)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, month), []byte("bars"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "cache", "keep.txt"), []byte("not a bar"), 0o600); err != nil {
		t.Fatal(err)
	}
	moved, err := Adopt(old, dir)
	if err != nil || !moved {
		t.Fatalf("Adopt = %v, %v", moved, err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, month)); err != nil || string(b) != "bars" {
		t.Errorf("the month in the new folder: %q, %v", b, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("the old folder is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(data, "cache", "keep.txt")); err != nil {
		t.Errorf("what else data/cache held went: %v", err)
	}
	// A second start does nothing.
	if moved, err := Adopt(old, dir); err != nil || moved {
		t.Errorf("the second Adopt = %v, %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, month)); err != nil {
		t.Errorf("the second start lost the month: %v", err)
	}
	// The same folder (a home whose cache is in its data folder) is left as it is.
	if moved, err := Adopt(dir, dir); err != nil || moved {
		t.Errorf("Adopt of a folder into itself = %v, %v", moved, err)
	}
}
