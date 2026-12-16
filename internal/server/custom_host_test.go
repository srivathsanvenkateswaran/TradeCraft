package server

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"tradecraft/internal/ta"
)

// The process the server runs in is the host: the desktop app's editor saves, reads, lists and removes
// custom indicators through the server's own folder, with the checks of POST /api/custom, and the pages and
// Config.CustomChanged hear of it as of a request's save.
func TestTheHostEditsCustomIndicatorsWithoutARequest(t *testing.T) {
	dir := t.TempDir()
	var changed atomic.Int32
	s := New(Config{Web: fstest.MapFS{"index.html": {Data: []byte("ok")}}, CustomDir: dir, CustomChanged: func() { changed.Add(1) }})
	t.Cleanup(func() { ta.Unregister("custom:host-made"); ta.Unregister("custom:from-outside") })
	good := "module.exports = { name: 'Host made', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	file, err := s.CustomSave("Host made", good)
	if err != nil || file != "host-made.js" {
		t.Fatalf("the save gave %q, %v", file, err)
	}
	if _, ok := ta.Get("custom:host-made"); !ok || changed.Load() != 1 {
		t.Fatalf("the indicator is registered %v, CustomChanged ran %d times", ok, changed.Load())
	}
	code, err := s.CustomRead("host-made.js")
	if err != nil || !strings.HasPrefix(code, "export default") {
		t.Fatalf("the file reads %q, %v: module.exports is written as export default", code, err)
	}
	list, err := s.CustomList()
	if err != nil || len(list) != 1 || list[0].File != "host-made.js" {
		t.Fatalf("the list is %+v, %v", list, err)
	}
	// A save that doesn't load keeps the file, and its error has the line.
	if _, err := s.CustomSave("Host made", "export default {\n  name: 'a',,\n};"); err == nil || !strings.Contains(err.Error(), "(line 2, column") {
		t.Fatalf("a broken save's error is %v", err)
	}
	if _, err := s.CustomSave("x", "//@version=5\nindicator(\"My RSI\")"); err == nil || !strings.HasPrefix(err.Error(), "This is Pine Script.") {
		t.Fatalf("Pine's error is %v", err)
	}
	if again, _ := s.CustomRead("host-made.js"); again != code || changed.Load() != 1 {
		t.Errorf("after two refused saves the file is %q and CustomChanged ran %d times", again, changed.Load())
	}
	// A path isn't a file of the folder.
	if _, err := s.CustomRead("../secret.js"); err == nil {
		t.Error("a path outside the folder was read")
	}
	// Another program writes a file: CustomRefresh loads it and tells, once.
	os.WriteFile(filepath.Join(dir, "from-outside.js"), []byte(strings.Replace(code, "Host made", "From outside", 1)), 0o600)
	later := time.Now().Add(2 * time.Second)
	os.Chtimes(filepath.Join(dir, "host-made.js"), later, later)
	if got := s.CustomRefresh(); len(got) != 2 || got[0] != "from-outside.js" || got[1] != "host-made.js" {
		t.Fatalf("the refresh found %v", got)
	}
	if _, ok := ta.Get("custom:from-outside"); !ok || changed.Load() != 2 {
		t.Errorf("the outside file is registered %v, CustomChanged ran %d times", ok, changed.Load())
	}
	if got := s.CustomRefresh(); len(got) != 0 || changed.Load() != 2 {
		t.Errorf("a second refresh found %v, CustomChanged ran %d times", got, changed.Load())
	}
	if err := s.CustomRemove("host-made.js"); err != nil || changed.Load() != 3 {
		t.Fatalf("the removal: %v, CustomChanged ran %d times", err, changed.Load())
	}
	if _, ok := ta.Get("custom:host-made"); ok {
		t.Error("the removed file's indicator is still registered")
	}
}
