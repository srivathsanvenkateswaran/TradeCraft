package providers

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// After Close (the server's Stop, which then frees the data folder for the next process), a straggling
// request's count stays in memory: the file isn't written again.
func TestAClosedUsageWritesNoMore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.json")
	u, err := OpenUsage(path)
	if err != nil {
		t.Fatal(err)
	}
	u.Add("coinbase", 1)
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	u.mu.Lock()
	u.flushed = time.Time{} // as if a second had passed
	u.mu.Unlock()
	u.Add("coinbase", 1)
	if err := u.Flush(); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Fatalf("written after Close:\n%s\nwas\n%s", after, before)
	}
	if n := u.Count("coinbase", 24*time.Hour, time.Now()); n != 2 {
		t.Fatalf("counted %d in memory, want 2", n)
	}
	// Nothing of the write is left beside the file, and no name two processes would share was used.
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 1 {
		t.Fatalf("the folder holds %q", left)
	}
	if usageTemp(path) == path+".tmp" || usageTemp(path) == usageTemp(path) {
		t.Fatalf("the temporary name %q isn't this write's own", usageTemp(path))
	}
}
