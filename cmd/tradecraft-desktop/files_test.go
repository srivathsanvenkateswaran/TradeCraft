package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A save goes to the Downloads folder of the user's home, under a name made unique, and says where.
func TestSaveGoesToDownloads(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	f := &deskFiles{}
	ctx := context.Background()
	var got []string
	for i := range 3 {
		where, err := f.Save(ctx, "trades.csv", []byte{byte('a' + i)})
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, where)
	}
	dir := filepath.Join(home, "Downloads")
	for i, name := range []string{"trades.csv", "trades (1).csv", "trades (2).csv"} {
		if got[i] != filepath.Join(dir, name) {
			t.Errorf("save %d went to %s, want %s", i, got[i], filepath.Join(dir, name))
		}
		if b, err := os.ReadFile(got[i]); err != nil || string(b) != string(rune('a'+i)) {
			t.Errorf("%s holds %q (%v)", name, b, err)
		}
	}
	// A name with a folder in it stays in Downloads, and a name without an extension counts too.
	where, err := f.Save(ctx, "../../etc/chart", []byte("x"))
	if err != nil || where != filepath.Join(dir, "chart") {
		t.Errorf("a name with folders went to %s (%v)", where, err)
	}
	if where, _ := f.Save(ctx, "chart", []byte("y")); where != filepath.Join(dir, "chart (1)") {
		t.Errorf("the second file without an extension went to %s", where)
	}
	// Without a window nothing can be chosen.
	if _, _, err := f.Open(ctx, []string{".csv"}); err == nil {
		t.Error("Open without a window chose a file")
	}
}
