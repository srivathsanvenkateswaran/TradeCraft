package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/ta"
)

// A tab's shell has the process's custom indicators: the server's own folder, so that what the editor saves
// is registered here, and a file that another program writes while an editor listens is loaded and told.
func TestTheEditorIsWired(t *testing.T) {
	d, _, screens, _ := twoDesk(t)
	d.wins[0].show(0)
	screens[0].Frame()
	var cfg shell.Config
	for _, f := range wirings {
		f(&cfg, d, d.wins[0].tabs[0])
	}
	if cfg.Custom == nil {
		t.Fatal("the shell has no custom indicators")
	}
	t.Cleanup(func() { ta.Unregister("custom:wired-editor") })
	ctx := context.Background()
	code := "export default { name: 'Wired editor', calc: (bars, p, ta) => ({ value: ta.source(bars) }) };"
	if err := cfg.Custom.Save(ctx, "Wired editor", code); err != nil {
		t.Fatal(err)
	}
	if _, ok := ta.Get("custom:wired-editor"); !ok {
		t.Fatal("the saved indicator isn't registered in this process")
	}
	if list, err := cfg.Custom.List(ctx); err != nil || !slices.Contains(list, "wired-editor.js") {
		t.Fatalf("the list is %q, %v", list, err)
	}
	if got, err := cfg.Custom.Read(ctx, "wired-editor.js"); err != nil || got != code {
		t.Fatalf("the file reads %q, %v", got, err)
	}
	err := cfg.Custom.Save(ctx, "Wired editor", "export default {\n  name: 'a',,\n};")
	if err == nil || !strings.Contains(err.Error(), "(line 2, column") {
		t.Fatalf("a broken save's error is %v", err)
	}

	// While somebody listens the folder is looked at, and a file written by another program is told.
	was := customLook
	customLook = 10 * time.Millisecond
	t.Cleanup(func() { customLook = was })
	told := make(chan string, 8)
	stop := cfg.Custom.Changed(func(name string) { told <- name })
	list, _ := d.srv.CustomList()
	dir := d.srv.CustomDir()
	if dir == "" || len(list) == 0 {
		t.Fatalf("the server's custom folder is %q with %d files", dir, len(list))
	}
	file := filepath.Join(dir, "wired-editor.js")
	later := time.Now().Add(3 * time.Second)
	if err := os.WriteFile(file, []byte(strings.Replace(code, "Wired editor", "Edited outside", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(file, later, later)
	select {
	case name := <-told:
		if name != "wired-editor.js" {
			t.Errorf("the change told is of %q", name)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the change on disk wasn't told")
	}
	if def, _ := ta.Get("custom:wired-editor"); def.Name != "Edited outside" {
		t.Errorf("after the change on disk the indicator is %q", def.Name)
	}
	stop()
	if n := customListeners(d); n != 0 {
		t.Errorf("after stop %d listeners are left: the folder is still looked at", n)
	}
	if err := cfg.Custom.Delete(ctx, "wired-editor.js"); err != nil {
		t.Fatal(err)
	}
	if _, ok := ta.Get("custom:wired-editor"); ok {
		t.Error("the deleted file's indicator is still registered")
	}
}
