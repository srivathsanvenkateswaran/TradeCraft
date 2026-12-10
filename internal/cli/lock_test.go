package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/store"
	"tradecraft/internal/version"
)

const btcAbove1 = `{"symbol":"btc","conditions":[{"left":"close","op":">","right":1}]}`

// lockLocal is a headless backend on a new data folder, with no app that the first look finds.
func lockLocal(t *testing.T) (l *Local, dir string) {
	t.Helper()
	dir = t.TempDir()
	l = NewLocal(Paths{Root: repoRoot, DataDir: dir}, version.Short())
	l.FindApp = func(context.Context, string) string { return "" }
	t.Cleanup(func() { store.DataDir = testData })
	return l, dir
}

func holdLock(t *testing.T, dir string) *instance.Writer {
	t.Helper()
	w, err := instance.TryAcquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Release)
	return w
}

func alertID(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var a struct{ ID string }
	if json.Unmarshal(raw, &a); a.ID == "" {
		t.Fatalf("no id: %s", raw)
	}
	return a.ID
}

func TestHeadlessWriteTakesAndFreesTheLock(t *testing.T) {
	l, dir := lockLocal(t)
	raw, where, err := l.AddAlertTo(context.Background(), []byte(btcAbove1))
	if err != nil || where.File != filepath.Join(dir, "alerts.json") {
		t.Fatalf("add: %+v %v", where, err)
	}
	if _, err := os.Stat(filepath.Join(dir, instance.LockFile)); err != nil {
		t.Errorf("the add didn't take the lock: %v", err)
	}
	if n := len(alertsInFile(t, dir)); n != 1 {
		t.Errorf("%d alerts in the file", n)
	}
	holdLock(t, dir).Release()
	if _, _, err := l.RemoveAlertFrom(context.Background(), "nope"); err == nil {
		t.Error("removed an alert that isn't there")
	}
	holdLock(t, dir).Release()
	if _, _, err := l.RemoveAlertFrom(context.Background(), alertID(t, raw)); err != nil {
		t.Error(err)
	}
	holdLock(t, dir)
	if n := len(alertsInFile(t, dir)); n != 0 {
		t.Errorf("%d alerts in the file after the remove", n)
	}
}

func TestHeadlessWriteRefusedUnderASilentHolder(t *testing.T) {
	l, dir := lockLocal(t)
	l.LockWait = 100 * time.Millisecond
	holdLock(t, dir)
	start := time.Now()
	_, _, addErr := l.AddAlertTo(context.Background(), []byte(btcAbove1))
	_, _, removeErr := l.RemoveAlertFrom(context.Background(), "x")
	if d := time.Since(start); d < 2*l.LockWait || d > 2*time.Second {
		t.Errorf("the two took %v", d)
	}
	for want, err := range map[string]error{"not saved": addErr, "not removed": removeErr} {
		if err == nil || !strings.Contains(err.Error(), filepath.Join(dir, instance.LockFile)) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "alerts.json")); err == nil {
		t.Error("alerts.json was written under another writer")
	}
}

// Another tradecraft-cli holds the lock for as long as its own write takes.
func TestHeadlessWriteWaitsForAShortHolder(t *testing.T) {
	l, dir := lockLocal(t)
	time.AfterFunc(150*time.Millisecond, holdLock(t, dir).Release)
	if _, where, err := l.AddAlertTo(context.Background(), []byte(btcAbove1)); err != nil || where.File == "" {
		t.Fatalf("%+v %v", where, err)
	}
}

func TestHeadlessWriteStopsWithItsContext(t *testing.T) {
	l, dir := lockLocal(t)
	holdLock(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, _, err := l.AddAlertTo(ctx, []byte(btcAbove1)); err != context.DeadlineExceeded {
		t.Error(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("took %v", d)
	}
}

// An app that was still starting when the CLI first looked gets the change once it has announced
// itself.
func TestHeadlessWriteGoesToAHolderThatAnswers(t *testing.T) {
	l, dir := lockLocal(t)
	var posted, deleted []string
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/health":
			json.NewEncoder(w).Encode(map[string]any{"app": "tradecraft", "dataDir": dir})
		case r.Method == http.MethodPost && r.URL.Path == "/api/alerts":
			b, _ := io.ReadAll(r.Body)
			posted = append(posted, string(b))
			fmt.Fprint(w, `{"id":"from-app"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/alerts":
			fmt.Fprint(w, `[{"id":"from-app"}]`)
		case r.Method == http.MethodDelete:
			deleted = append(deleted, r.URL.Path)
			fmt.Fprint(w, `{"ok":true}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer app.Close()
	w := holdLock(t, dir)
	announced := make(chan error, 1)
	time.AfterFunc(150*time.Millisecond, func() { announced <- w.Announce(instance.Info{URL: app.URL, DataDir: dir}) })

	raw, where, err := l.AddAlertTo(context.Background(), []byte(btcAbove1))
	if err != nil || where != (WriteResult{URL: app.URL}) || alertID(t, raw) != "from-app" || len(posted) != 1 || posted[0] != btcAbove1 {
		t.Errorf("add: %s %+v %v %v", raw, where, err, posted)
	}
	if err := <-announced; err != nil {
		t.Fatal(err)
	}
	if _, where, err := l.RemoveAlertFrom(context.Background(), "from-app"); err != nil || where != (WriteResult{URL: app.URL}) || len(deleted) != 1 {
		t.Errorf("remove: %+v %v %v", where, err, deleted)
	}
	if _, err := os.Stat(filepath.Join(dir, "alerts.json")); err == nil {
		t.Error("alerts.json was written under the app")
	}
}

// An app from before the lock has only its record. The error doesn't blame the lock when it hangs.
func TestHeadlessWriteUnderAHungAppWithoutTheLock(t *testing.T) {
	l, dir := lockLocal(t)
	l.LockWait = 100 * time.Millisecond
	done := make(chan struct{})
	app := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-done }))
	defer app.Close()
	defer close(done)
	if err := instance.Write(dir, instance.Info{PID: os.Getpid(), URL: app.URL, DataDir: dir}); err != nil {
		t.Fatal(err)
	}
	_, _, err := l.AddAlertTo(context.Background(), []byte(btcAbove1))
	if err == nil || strings.Contains(err.Error(), instance.LockFile) || !strings.Contains(err.Error(), app.URL) || !strings.Contains(err.Error(), "not saved") {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "alerts.json")); err == nil {
		t.Error("alerts.json was written under the app")
	}
}

// An MCP server's calls run at once. They queue, so that none of them runs out of LockWait because of
// the others.
func TestParallelHeadlessWritesOfOneProcess(t *testing.T) {
	l, dir := lockLocal(t)
	l.LockWait = time.Millisecond
	const n = 100
	errs := make(chan error, n)
	for range n {
		go func() {
			_, _, err := l.AddAlertTo(context.Background(), []byte(btcAbove1))
			errs <- err
		}()
	}
	for range n {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
	if got := len(alertsInFile(t, dir)); got != n {
		t.Errorf("%d alerts after %d parallel adds", got, n)
	}
}
