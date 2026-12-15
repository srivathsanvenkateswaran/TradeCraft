package main

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/layout"

	"tradecraft/internal/desktop/kit/kittest"
	"tradecraft/internal/desktop/live"
	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/desktop/single"
	"tradecraft/internal/instance"
	"tradecraft/internal/paths"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
	"tradecraft/internal/store"
	"tradecraft/internal/ta"
)

// offlineData is a shell.Data without a network: every call fails.
type offlineData struct{}

var errOffline = errors.New("offline")

func (offlineData) Candles(context.Context, string, string, int) (series.Chart, error) {
	return series.Chart{}, errOffline
}
func (offlineData) CandlesBefore(context.Context, string, string, int64, int) (series.Chart, error) {
	return series.Chart{}, errOffline
}
func (offlineData) Search(context.Context, string) ([]shell.Symbol, error) { return nil, errOffline }
func (offlineData) Resolve(context.Context, string) (string, error)        { return "", errOffline }
func (offlineData) Quotes(context.Context, []string) (map[string]shell.Quote, error) {
	return nil, errOffline
}
func (offlineData) Sources(context.Context) (map[string]shell.Source, error) { return nil, errOffline }
func (offlineData) Indicators(context.Context) ([]ta.Def, error)             { return nil, errOffline }
func (offlineData) Compute(context.Context, string, []series.Candle, map[string]any, string) (*ta.Result, error) {
	return nil, errOffline
}
func (offlineData) Live(string, string, string, func(live.Update)) shell.Feed { return nil }

// slowData is offlineData whose loads take until they are cancelled, so they wake nobody.
type slowData struct{ offlineData }

func (slowData) Candles(ctx context.Context, _, _ string, _ int) (series.Chart, error) {
	<-ctx.Done()
	return series.Chart{}, ctx.Err()
}

// tempHome is a home in a temp folder, as -home makes it but without QT_DATA_DIR.
func tempHome(t *testing.T) paths.Home {
	t.Helper()
	root := t.TempDir()
	h := paths.Home{Kind: paths.Root, Root: root, DataDir: filepath.Join(root, "data"), CustomDir: filepath.Join(root, "custom")}
	if err := h.Ensure(); err != nil {
		t.Fatal(err)
	}
	old := store.DataDir
	t.Cleanup(func() { store.DataDir = old })
	return h
}

// post sends a write to the app's server, as a browser tab or a second launch does.
func post(t *testing.T, url string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, nil)
	req.Header.Set("x-qt", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// The app serves the data folder while it runs. Stopped, it has saved the window's preferences and the state,
// and the folder is free for the next process.
func TestStopOrder(t *testing.T) {
	home := tempHome(t)
	var wakes atomic.Int32
	d, err := launch(home, 0, slowData{}, func() { wakes.Add(1) })
	if err != nil {
		t.Fatal(err)
	}

	info, ok := instance.Read(home.DataDir)
	if !ok || info.PID != os.Getpid() || info.URL != d.info.URL || !strings.HasPrefix(info.URL, "http://127.0.0.1:") {
		t.Fatalf("the record is %+v (%v), want this process at %s", info, ok, d.info.URL)
	}
	if serves, err := instance.Serves(context.Background(), info.URL, home.DataDir, 5*time.Second); err != nil || !serves {
		t.Fatalf("the server at %s doesn't serve the folder: %v", info.URL, err)
	}
	if n := wakes.Load(); n != 0 {
		t.Fatalf("the window was woken %d times before the raise", n)
	}
	if code, body := post(t, info.URL+"/api/raise"); code != 200 || !strings.Contains(body, `"ok":true`) {
		t.Errorf("POST /api/raise: %d %s", code, body)
	}
	// The load never ends, so the raise is all that wakes the window.
	if n := wakes.Load(); !d.raise.Pending() || n == 0 {
		t.Errorf("the raise didn't reach the window: pending false or %d wakes", n)
	}
	if _, err := single.Start(home.DataDir); !errors.Is(err, single.ErrRaised) {
		t.Errorf("a second launch: %v, want ErrRaised", err)
	}

	// What the window and the shell changed last.
	d.shell.SetWindow(image.Pt(1000, 700), "windowed")
	active := 2
	d.srv.State().Update(shell.Origin, func(s *state.State) { s.Active = &active })
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	if err := d.close(); err != nil { // the window's goroutine after a panic in close, say
		t.Errorf("a second close: %v", err)
	}

	b, err := os.ReadFile(filepath.Join(home.DataDir, prefsName))
	if err != nil {
		t.Fatalf("desktop.json: %v", err)
	}
	var prefs struct {
		Window struct{ W, H int } `json:"window"`
	}
	if json.Unmarshal(b, &prefs) != nil || prefs.Window.W != 1000 || prefs.Window.H != 700 {
		t.Errorf("desktop.json is %s", b)
	}
	if _, err := os.Stat(instance.Path(home.DataDir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s is left: %v", instance.File, err)
	}
	if _, err := http.Get(info.URL + "/api/health"); err == nil {
		t.Error("the server still answers")
	}
	w, err := instance.Acquire(home.DataDir)
	if err != nil {
		t.Fatalf("the folder isn't free: %v", err)
	}
	defer w.Release()
	st, err := state.Open(home.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.View(func(s *state.State) {
		if s.Active == nil || *s.Active != 2 {
			t.Errorf("the last change to the state wasn't saved: active %v", s.Active)
		}
	})
}

// What the open Settings dialog shows on the chart is in state.json after the app has stopped: the shell
// writes it before the server closes the state.
func TestStoppingSavesTheOpenSettings(t *testing.T) {
	home := tempHome(t)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	w := kittest.New(t, image.Pt(1280, 800), 1, func(gtx layout.Context) { d.shell.Layout(gtx) })
	d.shell.Do(shell.CmdSettings)
	w.Frame()
	w.Frame()
	click(t, w, "Canvas")
	w.Frame()
	click(t, w, "Vertical grid lines")
	w.Frame()
	if err := d.close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(home.DataDir, state.File))
	if err != nil {
		t.Fatalf("the state wasn't saved: %v", err)
	}
	// The look is the chart's own (H4): the pane has it, settings.look stays as it was.
	var saved struct {
		Panes []struct {
			Look struct{ Grid string }
		}
	}
	if err := json.Unmarshal(b, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.Panes) == 0 || saved.Panes[0].Look.Grid != "horz" {
		t.Errorf("the chart's look.grid is not horz in state.json: %s", b)
	}
}

// POST /api/shutdown asks the window to close, which stops the app.
func TestShutdownClosesTheWindow(t *testing.T) {
	home := tempHome(t)
	woken := make(chan struct{}, 1)
	wake := func() {
		select {
		case woken <- struct{}{}:
		default:
		}
	}
	d, err := launch(home, 0, offlineData{}, wake)
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if d.quitting() {
		t.Fatal("quitting before anyone asked")
	}
	if code, _ := post(t, d.info.URL+"/api/shutdown"); code != 200 {
		t.Fatalf("POST /api/shutdown: %d", code)
	}
	// The server calls Shutdown a tenth of a second after it answers. The first load wakes the window too.
	for timeout := time.After(5 * time.Second); !d.quitting(); {
		select {
		case <-woken:
		case <-timeout:
			t.Fatal("the window wasn't asked to close")
		}
	}
}

// A launch while the first window quits doesn't bring that window forward, which is about to close, and end
// with no window at all: the quitting app answers 409, and the launch takes the folder once it is free.
func TestALaunchDuringAQuitOpensItsOwnWindow(t *testing.T) {
	home := tempHome(t)
	first, err := launch(home, 0, offlineData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer first.close()
	first.askToQuit()
	if code, body := post(t, first.info.URL+"/api/raise"); code != http.StatusConflict {
		t.Errorf("POST /api/raise while quitting: %d %s, want 409", code, body)
	}
	if first.raise.Pending() {
		t.Error("a quitting window was asked to come forward")
	}
	// The window loop has seen the quit and stops the app a moment later.
	stopped := time.AfterFunc(200*time.Millisecond, func() { first.close() })
	defer stopped.Stop()

	second, err := launch(home, 0, offlineData{}, func() {})
	if err != nil {
		t.Fatalf("a launch during the quit: %v, want a window of its own", err)
	}
	second.close()
}

// files is every file under dir with its contents.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	got := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		got[p] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// A second launch on the folder brings the first one's window forward. It neither reads nor writes the
// state, the preferences or the record.
func TestASecondLaunchWritesNothing(t *testing.T) {
	home := tempHome(t)
	first, err := launch(home, 0, offlineData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	defer first.close()
	first.shell.SetWindow(image.Pt(900, 600), "windowed")
	first.prefs.Close() // saves desktop.json now
	before := files(t, home.Root)
	if _, ok := before[filepath.Join(home.DataDir, prefsName)]; !ok {
		t.Fatal("the first launch has no desktop.json to compare")
	}

	second, err := launch(home, 0, offlineData{}, func() {})
	if !errors.Is(err, single.ErrRaised) || second != nil {
		t.Fatalf("the second launch: %v, %v; want ErrRaised", second, err)
	}
	if !first.raise.Pending() {
		t.Error("the first window wasn't asked to come forward")
	}
	if after := files(t, home.Root); !reflect.DeepEqual(after, before) {
		t.Errorf("the second launch changed the folder:\n%v\nwas\n%v", after, before)
	}
}

// A launch on a folder that a headless server writes gets the server's record and starts nothing.
func TestALaunchBesideAServerWritesNothing(t *testing.T) {
	home := tempHome(t)
	holder, err := instance.Acquire(home.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Release()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"TradeCraft is running without a window"}`, http.StatusConflict)
	}))
	defer ts.Close()
	if err := holder.Announce(instance.Info{URL: ts.URL, DataDir: home.DataDir}); err != nil {
		t.Fatal(err)
	}
	before := files(t, home.Root)

	d, err := launch(home, 0, offlineData{}, func() {})
	var held *instance.Held
	if !errors.As(err, &held) || d != nil || held.Info.URL != ts.URL {
		t.Fatalf("launch: %v, %v; want the server's *instance.Held", d, err)
	}
	if after := files(t, home.Root); !reflect.DeepEqual(after, before) {
		t.Errorf("the launch changed the folder:\n%v\nwas\n%v", after, before)
	}
}

// A stop that hangs after a quit ends the process once stopLimit has passed. One that finishes doesn't.
func TestAHungStopEndsTheProcess(t *testing.T) {
	old := stopLimit
	stopLimit = 200 * time.Millisecond
	t.Cleanup(func() { stopLimit = old })
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	for _, finishes := range []bool{false, true} {
		home := tempHome(t)
		d, err := launch(home, 0, slowData{}, func() {})
		if err != nil {
			t.Fatal(err)
		}
		exited := make(chan int, 1)
		d.exit = func(code int) { exited <- code }
		d.askToQuit()
		if finishes {
			if err := d.close(); err != nil {
				t.Fatal(err)
			}
		}
		select {
		case code := <-exited:
			if finishes || code != 1 {
				t.Errorf("finishes %v: the watchdog ended the process with %d", finishes, code)
			}
		case <-time.After(3 * stopLimit):
			if !finishes {
				t.Error("a stop that hangs wasn't ended")
			}
		}
		if !finishes {
			d.close()
		}
	}
	if !strings.Contains(logged.String(), "didn't stop within") {
		t.Errorf("the watchdog said %q", logged.String())
	}
}

// A panic in the window's goroutine stops the app in order before it goes on.
func TestAPanicStopsTheAppFirst(t *testing.T) {
	home := tempHome(t)
	d, err := launch(home, 0, slowData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	d.shell.SetWindow(image.Pt(1000, 700), "windowed")
	got := make(chan any, 1)
	go func() {
		defer func() { got <- recover() }()
		defer d.closeOnPanic(func() {})
		panic("in a frame")
	}()
	if p := <-got; p != "in a frame" {
		t.Errorf("the panic that went on is %v", p)
	}
	if !strings.Contains(logged.String(), "in a frame") {
		t.Errorf("logged %q", logged.String())
	}
	if _, err := os.Stat(filepath.Join(home.DataDir, prefsName)); err != nil {
		t.Errorf("desktop.json: %v", err)
	}
	w, err := instance.TryAcquire(home.DataDir)
	if err != nil {
		t.Fatalf("the folder isn't free: %v", err)
	}
	w.Release()
}

// A -home that isn't a folder is named as -home in the error, the flag that was given. Nothing opens.
func TestAMissingHomeNamesTheFlag(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	err := runShell(&options{home: missing})
	if err == nil || !strings.HasPrefix(err.Error(), "-home: ") || !strings.Contains(err.Error(), missing) {
		t.Errorf("runShell with a missing -home: %v", err)
	}
}

// Closing the window stops the app as a quit does: from its first moment, a raise is answered 409, so a
// launch then opens a window of its own instead of exiting into nothing.
func TestClosingTheWindowCountsAsQuitting(t *testing.T) {
	home := tempHome(t)
	d, err := launch(home, 0, offlineData{}, func() {})
	if err != nil {
		t.Fatal(err)
	}
	if d.quitting() {
		t.Fatal("a running window says it is quitting")
	}
	d.close()
	if !d.quitting() {
		t.Error("after the window closed, the app doesn't say it is quitting")
	}
}
