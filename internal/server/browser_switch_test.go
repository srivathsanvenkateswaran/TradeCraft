package server_test

import (
	"bufio"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/server"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
)

// Today's browser version, loaded on a layout and left open while the desktop opens another, saves its next
// edit into the layout it loaded and never into the one opened since. The page is web/js's own code in node
// (web/test/support/page-on-server.mjs), against this server, on the state that the app wrote in
// internal/state's stage 3 fixtures.
func TestTheBrowsersSaveAfterASwitchGoesToItsOwnLayout(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	app, err := os.ReadFile(filepath.Join("..", "state", "testdata", "stage3-app.json"))
	if err != nil {
		t.Fatal(err)
	}
	oldDir := store.DataDir
	store.DataDir = t.TempDir()
	t.Cleanup(func() { store.DataDir = oldDir })
	if err := os.WriteFile(filepath.Join(store.DataDir, state.File), app, 0o644); err != nil {
		t.Fatal(err)
	}
	s := newServer(t, server.Config{CustomDir: t.TempDir()})
	st := s.State()
	srv := httptest.NewServer(s)
	t.Cleanup(func() {
		srv.Close()
		st.Close()
	})

	cmd := exec.Command(node, filepath.Join("..", "..", "web", "test", "support", "page-on-server.mjs"), srv.URL)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	lines := make(chan string, 4)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	said := func() string {
		select {
		case l := <-lines:
			return l
		case <-time.After(20 * time.Second):
			t.Fatal("the page said nothing in 20 s")
			return ""
		}
	}
	if l := said(); l != "loaded five" {
		t.Fatalf("the page says %q", l)
	}

	// The desktop opens the other layout, and then the page saves its edit.
	st.Update("desktop", func(s *state.State) { id := "later"; s.LayoutID = &id })
	stdin.Write([]byte("go\n"))
	if l := said(); l != "saved" {
		t.Fatalf("the page's save: %q", l)
	}
	st.View(func(s *state.State) {
		five, _ := s.Layouts.Get("five")
		later, _ := s.Layouts.Get("later")
		if got := *five.Working().Panes[0].TF; got != "15m" {
			t.Errorf("the page's layout has its first chart on %s, want the page's 15m", got)
		}
		if got := *later.Working().Panes[0].TF; got != "1D" || len(later.Working().Panes) != 3 {
			t.Errorf("the layout opened since has %d charts, the first on %s", len(later.Working().Panes), got)
		}
		if *s.LayoutID != "later" || !strings.HasPrefix(*s.Panes[0].Symbol, "US:KO") {
			t.Errorf("the open layout is %s, and its mirror's first chart %s", *s.LayoutID, *s.Panes[0].Symbol)
		}
	})
}
