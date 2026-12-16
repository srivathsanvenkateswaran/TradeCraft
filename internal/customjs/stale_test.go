package customjs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"tradecraft/internal/ta"
)

// Stale names the files that another program wrote, added or took away since the folder loaded them, and
// not the folder's own saves; loading a stale file makes it current.
func TestStaleTellsAFileChangedOnDisk(t *testing.T) {
	dir := t.TempDir()
	f := NewFolder(dir)
	code := func(name string) string {
		return "export default { name: '" + name + "', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	}
	t.Cleanup(func() {
		for _, id := range []string{"custom:stale-a", "custom:stale-b"} {
			ta.Unregister(id)
		}
	})
	if err := f.Save("stale-a.js", code("A")); err != nil {
		t.Fatal(err)
	}
	if changed, gone := f.Stale(); len(changed) != 0 || len(gone) != 0 {
		t.Fatalf("after the folder's own save the stale files are %v and %v", changed, gone)
	}
	// Another program writes the file, and adds one.
	later := time.Now().Add(3 * time.Second)
	a := filepath.Join(dir, "stale-a.js")
	if err := os.WriteFile(a, []byte(code("A2")), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(a, later, later)
	if err := os.WriteFile(filepath.Join(dir, "stale-b.js"), []byte(code("B")), 0o600); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600)
	changed, gone := f.Stale()
	if !slices.Equal(changed, []string{"stale-a.js", "stale-b.js"}) || len(gone) != 0 {
		t.Fatalf("the stale files are %v and %v", changed, gone)
	}
	for _, file := range changed {
		if err := f.Load(file); err != nil {
			t.Fatal(err)
		}
	}
	if d, ok := ta.Get("custom:stale-a"); !ok || d.Name != "A2" {
		t.Errorf("the changed file's indicator is %+v (%v)", d, ok)
	}
	if changed, gone := f.Stale(); len(changed) != 0 || len(gone) != 0 {
		t.Fatalf("after loading them the stale files are %v and %v", changed, gone)
	}
	// A file that doesn't load isn't loaded every time it is looked at.
	bad := filepath.Join(dir, "stale-b.js")
	os.WriteFile(bad, []byte("export default {"), 0o600)
	os.Chtimes(bad, later.Add(time.Second), later.Add(time.Second))
	if changed, _ := f.Stale(); !slices.Equal(changed, []string{"stale-b.js"}) {
		t.Fatalf("the stale files are %v", changed)
	}
	if err := f.Load("stale-b.js"); err == nil {
		t.Fatal("a broken file loaded")
	}
	if changed, _ := f.Stale(); len(changed) != 0 {
		t.Errorf("a file that failed to load is stale again: %v", changed)
	}
	// Taken away by another program.
	os.Remove(a)
	if changed, gone := f.Stale(); len(changed) != 0 || !slices.Equal(gone, []string{"stale-a.js"}) {
		t.Errorf("after a file went the stale files are %v and %v", changed, gone)
	}
	f.Remove("stale-a.js")
	if _, gone := f.Stale(); len(gone) != 0 {
		t.Errorf("after Remove the gone files are %v", gone)
	}
}
