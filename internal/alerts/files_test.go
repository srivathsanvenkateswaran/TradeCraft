package alerts_test

import (
	"bytes"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"tradecraft/internal/store"
)

// logged collects the log for the rest of the test.
func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	log.SetOutput(&b)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &b
}

// An alerts.json that isn't a list of alerts is said in the log, stays as it is while nothing is saved, and
// is kept beside the new one after that.
func TestAnAlertsFileThatCantBeReadIsKept(t *testing.T) {
	for name, broken := range map[string]string{
		"cut off":    `[{"id":"a","symbol":"X","tf":"1D","left":"close","op":">","right":1,"active":tr`,
		"not a list": `{"id":"a"}`,
	} {
		t.Run(name, func(t *testing.T) {
			m := setup(t)
			said := logged(t)
			file := store.Path("alerts")
			if err := os.WriteFile(file, []byte(broken), 0o644); err != nil {
				t.Fatal(err)
			}
			m.Load()
			m.Load()
			if b, _ := os.ReadFile(file); string(b) != broken {
				t.Fatalf("reading it changed it to %s", b)
			}
			if !strings.Contains(said.String(), "alerts.json can't be used") {
				t.Errorf("the log says %q", said)
			}
			evaluate(t, m)
			add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1}`)
			kept, _ := filepath.Glob(file + ".bad-*")
			if len(kept) != 1 {
				t.Fatalf("kept %q", kept)
			}
			if b, _ := os.ReadFile(kept[0]); string(b) != broken {
				t.Errorf("the copy has %s", b)
			}
			m.Load()
			if len(m.List()) != 1 {
				t.Errorf("the alerts are %v", m.List())
			}
			if more, _ := filepath.Glob(file + ".bad-*"); len(more) != 1 {
				t.Errorf("the new file was kept too: %q", more)
			}
		})
	}
}

// A file that can't be read at all isn't written over.
func TestAnAlertsFileThatCantBeOpenedStays(t *testing.T) {
	m := setup(t)
	logged(t)
	file := store.Path("alerts")
	if err := os.Mkdir(file, 0o700); err != nil { // reading a folder fails for every user
		t.Fatal(err)
	}
	m.Load()
	if _, err := m.Add(obj(t, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1}`)); err == nil || !strings.Contains(err.Error(), "couldn't be read") {
		t.Errorf("%v", err)
	}
	if st, err := os.Stat(file); err != nil || !st.IsDir() {
		t.Errorf("%v %v", st, err)
	}
}

// The alerts and their log are for their owner only, also in place of files with another mode.
func TestTheAlertFilesAreTheirOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no file modes")
	}
	m := setup(t)
	for _, name := range []string{"alerts", "alert-log"} {
		if err := os.WriteFile(store.Path(name), []byte("[]"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1}`)
	evaluate(t, m)
	for _, name := range []string{"alerts", "alert-log"} {
		if st, err := os.Stat(store.Path(name)); err != nil || st.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v %v", name, st.Mode(), err)
		}
	}
}

// A webhook's message goes to its own address only: a redirect is an answer, not a way on.
func TestAWebhookFollowsNoRedirect(t *testing.T) {
	m := setup(t)
	var further atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		if r.URL.Path == "/hook" {
			http.Redirect(w, r, "/further", http.StatusTemporaryRedirect)
			return
		}
		further.Add(1)
	}))
	defer srv.Close()
	a := add(t, m, `{"symbol":"X","tf":"1D","left":"close","op":">","right":1,"webhook":"`+srv.URL+`/hook"}`)
	evaluate(t, m)
	if v, _ := firedFor(m, a)[0].Get("webhook"); v != "failed: Webhook returned HTTP 307" || further.Load() != 0 {
		t.Errorf("%v, %d requests further on", v, further.Load())
	}
}

// Only the three triggers there are.
func TestUnknownTriggers(t *testing.T) {
	m := setup(t)
	for _, trigger := range []string{`"always"`, `"Once"`, `7`, `["once"]`} {
		if _, err := m.Add(obj(t, `{"symbol":"X","op":">","right":1,"trigger":`+trigger+`}`)); err == nil || !strings.Contains(err.Error(), "Unknown trigger") {
			t.Errorf("%s: %v", trigger, err)
		}
	}
	a := add(t, m, `{"symbol":"X","op":">","right":1,"trigger":"oncePerBar"}`)
	if _, err := m.Update(id(a), obj(t, `{"trigger":"always"}`)); err == nil {
		t.Error("an edit took an unknown trigger")
	}
}
