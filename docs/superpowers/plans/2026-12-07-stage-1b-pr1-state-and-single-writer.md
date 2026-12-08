# Stage 1b, PR 1: State, Lock and Single Writer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give `state.json` a typed Go model that loses nothing, make one process the only writer of a data folder, and make the browser send only the keys it changed, so the desktop app can share the folder with the browser UI from PR 3 on.

**Architecture:** `internal/paths` finds the TradeCraft home. `internal/state` parses and writes `state.json` with unknown keys, absent keys and key order kept, and its `Store` holds the state in memory for the process, merges patches and tells subscribers. `internal/instance` gains the OS lock on `data/tradecraft.lock` next to the running-app record it already writes. `cmd/tradecraft` and `tradecraft-cli` take that lock; the server's `/api/state` goes through the `Store`. `web/js/persist.js` works out the changed keys.

**Tech Stack:** Go 1.27.1, `golang.org/x/sys` (already required), node 22 for one JS test. No Gio in this PR.

**Spec:** `docs/superpowers/specs/2026-12-06-native-desktop-design.md`: "Data folder" (all of it), "Testing". Overview, constraints, decisions and the scope map: `2026-12-07-stage-1b-overview.md`.

## Global Constraints

The overview's Global Constraints apply. For this PR in particular:

- Branch `desktop/stage-1b-1-state`, cut from `desktop/stage-1a`. No commit to `main`. Plain commit messages, no AI attribution, git identity read and never set.
- Tests use `t.TempDir()` for every data folder and port 0 (or 3790 and up for a hand-run server). Nothing in a test or a hand check may listen on 3777 or 3778 or read the owner's data folder. `paths.Resolve` takes its environment as an argument so that no test reaches the real `~/Library/Application Support`.
- No new module dependencies.
- `quant-terminal/` is the reference app and stays unchanged.
- JSON the server sends keeps its shape: `GET /api/state` an object, `PUT /api/state` answers `{"ok":true}`, errors as today.

## Review Focus

- **A `state.json` that isn't a JSON object** (cut off by a crash of an older build, or edited by hand). Today `store.ReadRaw` treats it as empty and the next `PUT` overwrites it. Expected: the app starts with an empty state and the unreadable file is kept as `state.json.bad-<unix time>` before anything is written. Test: Task 3 `TestOpenKeepsAnUnreadableFile`.
- **A second process that starts while the first is still starting.** The lock is held but the record with the URL isn't written yet. Expected: the second waits for the record instead of reporting no URL. Test: Task 4 `TestHolderWaitsForTheRecord`.
- **A watchlist's place in the list.** The browser shows lists in the order of the object's keys. A Go map would write them sorted. Expected: order kept. Test: Task 2 `TestKeyOrderOfListsSurvives`.

---

### Task 1: `internal/paths`, the TradeCraft home

**Files:**
- Create: `internal/paths/paths.go`, `internal/paths/paths_test.go`
- Modify: `internal/cli/backend.go:96-124` (`IsCheckout` and `checkoutAbove` become calls into `paths`), `.github/workflows/desktop.yml` (new `core` job)

**Interfaces:**
- Produces:

```go
package paths

type Kind uint8

const (
	Root      Kind = iota // the --root flag or TRADECRAFT_ROOT
	Portable              // portable.txt or a data folder next to the executable
	Checkout              // a source checkout holding the executable or the working directory
	Installed             // os.UserConfigDir()/TradeCraft
)

// Home is the folder that holds data/ and custom/.
type Home struct {
	Kind           Kind
	Root           string // absolute
	DataDir        string // absolute: QT_DATA_DIR when set, else Root/data
	CustomDir      string // Root/custom
	DataDirFromEnv bool
}

// Env is what Resolve reads from the process. Tests fill it in.
type Env struct {
	Getenv        func(string) string
	Executable    func() (string, error)
	Getwd         func() (string, error)
	UserConfigDir func() (string, error)
}

func OS() Env                                    // os.Getenv, os.Executable, os.Getwd, os.UserConfigDir
func Resolve(root string, e Env) (Home, error)   // root is the --root flag, "" when not given
func (h Home) Ensure() error                     // MkdirAll(DataDir)
func IsCheckout(dir string) bool                 // go.mod with `module tradecraft` and web/embed.go
func CheckoutAbove(dir string) string            // the first checkout from dir up, or ""
```

Order (design "Where it is"): `QT_DATA_DIR` sets only `DataDir`; then the first of `root` or `TRADECRAFT_ROOT` (an existing folder, else an error naming it); `portable.txt` or a `data` folder next to the executable; `CheckoutAbove` of the executable's folder, then of the working directory; `UserConfigDir()/TradeCraft`. The executable's path goes through `filepath.EvalSymlinks` when that succeeds. `Resolve` creates nothing.

The design's wording differs here, on purpose. A checkout is recognised by `IsCheckout` (moved here from `internal/cli`), not by `server.ProjectRoot`, which accepts any folder with `web/index.html` and returns its argument when it finds nothing. And the checkout that holds the executable is tried before the one that holds the working directory, as `cli.FindPaths` already does, so `bin/tradecraft` started from another folder finds its own checkout.

- [ ] **Step 1: Write the failing tests**

```go
func env(exe, cwd, cfg string, vars map[string]string) Env {
	return Env{
		Getenv:        func(k string) string { return vars[k] },
		Executable:    func() (string, error) { return exe, nil },
		Getwd:         func() (string, error) { return cwd, nil },
		UserConfigDir: func() (string, error) { return cfg, nil },
	}
}

// checkout makes a folder that IsCheckout accepts, with web/ and bin/ in it.
func checkout(t *testing.T) string

func TestResolveOrder(t *testing.T) {
	co, plain, cfg, root := checkout(t), t.TempDir(), t.TempDir(), t.TempDir()
	portable := t.TempDir()
	os.WriteFile(filepath.Join(portable, "portable.txt"), nil, 0o644)
	withData := t.TempDir()
	os.Mkdir(filepath.Join(withData, "data"), 0o755)
	for _, c := range []struct {
		name, flag, exeDir, cwd string
		vars                    map[string]string
		kind                    Kind
		root                    string
	}{
		{"installed", "", plain, plain, nil, Installed, filepath.Join(cfg, "TradeCraft")},
		{"checkout holding the working directory", "", plain, filepath.Join(co, "web"), nil, Checkout, co},
		{"checkout holding the executable", "", filepath.Join(co, "bin"), plain, nil, Checkout, co},
		{"portable.txt beats a checkout", "", portable, co, nil, Portable, portable},
		{"a data folder next to the executable", "", withData, co, nil, Portable, withData},
		{"TRADECRAFT_ROOT beats portable", "", portable, co, map[string]string{"TRADECRAFT_ROOT": root}, Root, root},
		{"the flag beats TRADECRAFT_ROOT", root, portable, co, map[string]string{"TRADECRAFT_ROOT": plain}, Root, root},
	} {
		h, err := Resolve(c.flag, env(filepath.Join(c.exeDir, "tradecraft"), c.cwd, cfg, c.vars))
		if err != nil || h.Kind != c.kind || h.Root != c.root ||
			h.DataDir != filepath.Join(c.root, "data") || h.CustomDir != filepath.Join(c.root, "custom") || h.DataDirFromEnv {
			t.Errorf("%s: %+v, %v", c.name, h, err)
		}
	}
}

func TestDataDirEnv(t *testing.T)          // QT_DATA_DIR=rel/x from a checkout: DataDir is absolute and ends in rel/x, DataDirFromEnv, Root and CustomDir are the checkout's
func TestRootMustExist(t *testing.T)       // flag "/no/such/folder": an error that contains the path
func TestResolveCreatesNothing(t *testing.T) // Installed: cfg/TradeCraft is missing after Resolve and has data/ after Ensure
func TestIsCheckout(t *testing.T)          // web/index.html alone: false; go.mod of another module: false; checkout(t): true
```

- [ ] **Step 2: Run** `go test ./internal/paths/`. Expected: FAIL, the package doesn't compile.
- [ ] **Step 3: Implement** `paths.go`. In `internal/cli/backend.go`, `IsCheckout` becomes `func IsCheckout(dir string) bool { return paths.IsCheckout(dir) }` and `checkoutAbove` calls `paths.CheckoutAbove`; `FindPaths` keeps its own rules (overview, decision 3).
- [ ] **Step 4: Run** `go test ./internal/paths/ ./internal/cli/`. Expected: PASS.
- [ ] **Step 5: Add the `core` job** to `.github/workflows/desktop.yml`, after `test`: checkout, setup-go and setup-node pinned as in `test`, then `go vet` and `go test` over `./internal/paths/... ./internal/filelock/... ./internal/instance/... ./internal/server/... ./internal/cli/... ./cmd/tradecraft/...`. These packages have never run in CI. If a test that this PR didn't touch fails on the runner, skip it by name in the workflow with a comment saying why, report it, and leave the test as it is.
- [ ] **Step 6: Commit**

```bash
git add internal/paths internal/cli/backend.go .github/workflows/desktop.yml
git commit -m "Add internal/paths: where the TradeCraft home is, for every binary"
```

---

### Task 2: `internal/state`, the model and its round trip

**Files:**
- Create: `internal/state/state.go` (types), `internal/state/json.go` (reading and writing objects), `internal/state/ordered.go`, `internal/state/samejson.go`, `internal/state/state_test.go`, `internal/state/testdata/browser-full.json`
- Modify: `.github/workflows/desktop.yml` (`./internal/state/...` in the `core` job)

**Interfaces:**
- Produces:

```go
package state

// State is state.json. A nil pointer, slice or raw value means the key is absent and stays absent.
type State struct {
	Layout           *string             // "layout"
	Panes            []Pane              // "panes"
	Active           *int                // "active"
	Watchlists       *Ordered[[]string]  // "watchlists", lists in the file's order
	ActiveWatchlist  *string             // "activeWatchlist"
	WatchlistShowAll *bool               // "watchlistShowAll"
	Drawings         *Ordered[[]Drawing] // "drawings", by symbol
	Settings         *Settings           // "settings"
	Paper            json.RawMessage     // "paper": an account or null
	ReplayPaper      json.RawMessage     // "replayPaper"
	Strategies       json.RawMessage     // "strategies"
	Extra            map[string]json.RawMessage
}

type Pane struct {
	Symbol, TF, Type *string // "symbol", "tf", "type"
	Indicators       []Indicator
	Compare          []string
	Log              *bool
	Extra            map[string]json.RawMessage
}

type Indicator struct {
	UID, ID *string         // "uid", "id"
	Params  json.RawMessage // "params"
	TF      *string         // "tf"
	Hidden  *bool           // "hidden"
	Colors  json.RawMessage // "colors": output key to #rrggbb
	Extra   map[string]json.RawMessage
}

type Settings struct {
	Theme                                                 *string
	Volume                                                *bool
	Bars                                                  *int
	UTC                                                   *bool // "utc"
	StayInDrawMode, SyncCrosshair, SyncSymbol, SyncReplay *bool
	Extra                                                 map[string]json.RawMessage // intrabar, exitMatch, look, csv and anything newer
}

type Drawing struct {
	ID, Type    *string
	Points      []Point
	Text, Color *string
	RR          *float64 // "rr"
	Style       *Style
	Extra       map[string]json.RawMessage
}

type Point struct {
	Time, Price *float64
	Extra       map[string]json.RawMessage
}

// Style has no typed keys until stage 2 writes them.
type Style struct{ Extra map[string]json.RawMessage }

// Ordered is a JSON object whose keys keep their order. A new key goes last.
type Ordered[V any] struct{ /* keys []string; vals map[string]V */ }

func NewOrdered[V any]() *Ordered[V]
func (o *Ordered[V]) Keys() []string
func (o *Ordered[V]) Get(k string) (V, bool)
func (o *Ordered[V]) Set(k string, v V)
func (o *Ordered[V]) Delete(k string)
func (o *Ordered[V]) Len() int

func Parse(b []byte) (*State, error)       // empty or blank input is {}; an error only when b isn't a JSON object
func (s *State) Marshal() ([]byte, error)  // two-space indent, <, > and & unescaped, as the Node app wrote its files
func (s *State) Clone() *State
func SameJSON(a, b []byte) (bool, error)   // the design's "semantically equal": key order and whitespace ignored, numbers by value
```

`Hidden` and `Colors` are not in the design's sketch of `Indicator`. The browser writes both (`web/js/chart.js:801`, `web/js/app.js:567`) and PR 6 reads them. `Strategies` is raw and not the sketch's `map[string]json.RawMessage`, and `Watchlists` is `Ordered` and not a map, because a Go map writes keys sorted and the browser lists both in key order (`Object.keys(app.state.watchlists)`, `web/js/panels.js:283`).

At every level, a known key whose value is `null`, or doesn't decode into its field (`"active": "x"`, `"bars": 3000.5`, `"panes": {}`), is kept as raw JSON in that level's `Extra` and its field stays nil. With that, no input that is a JSON object can fail to parse or lose anything. `Marshal` writes the typed keys in the struct's order and then the `Extra` keys sorted. All six levels and `Ordered` go through one helper in `json.go` that reads an object's members in order with a `json.Decoder`.

- [ ] **Step 1: Make the fixture** `testdata/browser-full.json`. Start today's server on a new folder and another port than the owner's: `QT_DATA_DIR=$(mktemp -d) go run ./cmd/tradecraft -port 3790`. With a browser tool, use every part of the UI that saves: layout "4 charts"; on one chart BTCUSDT 4h Heikin Ashi with EMA (length 50, colour changed), RSI (hidden), an SMA of the RSI, an RSI on timeframe 1D, a compare symbol and Log on; two watchlists with "All lists" on; one drawing of each of the 13 tools (`web/js/drawings.js` `TOOLS`: trend, ray, extended, hline, hray, vline, channel, rect, fib, measure, long, short, text); Settings with every field changed, the chart look included; a CSV export with a changed format; Sync on; one paper order; a replay with a paper order; one saved strategy with intrabar and exit matching changed in the tester. Wait a second, stop the server, copy the folder's `state.json` into `testdata/`. Without a browser tool, write the file by hand from the shapes in `web/js/app.js`, `chart.js`, `panels.js` and `paper.js`, say so in the task report, and leave replacing it to Task 52's checklist.
- [ ] **Step 2: Write the failing tests**

```go
// withUnknownKeys adds "x-unknown": {"a":[1,{"b":null}],"n":1e21} to the state, every pane, every
// indicator, the settings, every drawing, every point and every drawing's style (making an empty
// style where there is none).
func withUnknownKeys(t *testing.T, in []byte) []byte

func TestRoundTrip(t *testing.T) {
	full := read(t, "browser-full.json")
	for name, in := range map[string][]byte{
		"the browser's file":          full,
		"unknown keys at every level": withUnknownKeys(t, full),
		"empty file":                  nil,
		"empty object":                []byte("{}"),
		"wrong types":                 []byte(`{"active":"x","panes":{"0":1},"settings":null,"layout":null,"watchlists":{"A":[1]},"drawings":{"S":[{"points":"no","rr":"2"}]}}`),
	} {
		s, err := Parse(in)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		out, err := s.Marshal()
		want := in
		if len(bytes.TrimSpace(in)) == 0 {
			want = []byte("{}")
		}
		if same, cmpErr := SameJSON(want, out); err != nil || cmpErr != nil || !same {
			t.Errorf("%s: not the same after a round trip (%v, %v)\n%s", name, err, cmpErr, out)
		}
	}
}

func TestFixtureCoversWhatTheBrowserWrites(t *testing.T) // browser-full.json has: top-level layout, panes, active, watchlists, activeWatchlist, watchlistShowAll, drawings, settings, paper, replayPaper, strategies; settings theme, volume, bars, utc, stayInDrawMode, syncCrosshair, syncSymbol, syncReplay, look, csv, intrabar, exitMatch; a pane with symbol, tf, type, indicators, compare, log; indicators with uid, id, params and among them one tf, one hidden, one colors; all 13 drawing types, and text, color and rr somewhere
func TestWithUnknownKeysReachesEveryLevel(t *testing.T)  // the helper's output has x-unknown in the state, a pane, an indicator, settings, a drawing, a point and a style
func TestTypedFields(t *testing.T)                       // from the fixture: *Panes[0].Symbol, *Panes[0].TF, an indicator's *ID == "ema", *Settings.Theme, Watchlists.Keys(), a drawing's *Points[0].Time; none of them nil
func TestAbsentStaysAbsent(t *testing.T)                 // Parse(`{"panes":[{"symbol":"X"}]}`).Marshal() is SameJSON with the input: no log, compare, indicators, settings or active appear
func TestEmptyStaysEmpty(t *testing.T)                   // `{"panes":[],"watchlists":{},"drawings":{}}` and `{"panes":[{"indicators":[],"compare":[]}]}` round-trip: [] and {} are not dropped
func TestKeyOrderOfListsSurvives(t *testing.T) {
	s, _ := Parse([]byte(`{"watchlists":{"Zed":["A"],"Main":["B"],"Alpha":[]}}`))
	s.Watchlists.Set("New", []string{"C"})
	s.Watchlists.Delete("Main")
	out, _ := s.Marshal()
	z, a, n := bytes.Index(out, []byte(`"Zed"`)), bytes.Index(out, []byte(`"Alpha"`)), bytes.Index(out, []byte(`"New"`))
	if !(z >= 0 && z < a && a < n) || bytes.Contains(out, []byte(`"Main"`)) {
		t.Fatalf("%s", out)
	}
}
func TestParseRejectsWhatIsNoObject(t *testing.T)        // `[1]`, `"x"`, `{"a":` and `{} {}`: an error each
func TestSameJSON(t *testing.T)                          // {"a":1.0,"b":[1,2]} and {"b":[1,2],"a":1} are the same; [1,2] and [2,1] aren't; 1e2 and 100 are; 0.1 and 0.10000000000000001 are; "1" and 1 aren't
func TestClone(t *testing.T)                             // changing the clone's pane symbol, a watchlist and an Extra value leaves the original's Marshal output as it was
```

- [ ] **Step 3: Run** `go test ./internal/state/`. Expected: FAIL, undefined.
- [ ] **Step 4: Implement** the four source files.
- [ ] **Step 5: Run** `go test ./internal/state/`. Expected: PASS.
- [ ] **Step 6: Commit**

```bash
git add internal/state .github/workflows/desktop.yml
git commit -m "Add internal/state: state.json as Go types that keep unknown, absent and ordered keys"
```

---

### Task 3: `state.Store`, the state in memory and its one writer

**Files:**
- Create: `internal/state/store.go`, `internal/state/store_test.go`

**Interfaces:**
- Consumes: `Parse`, `Marshal`, `Clone`, `SameJSON` (Task 2).
- Produces:

```go
const File = "state.json"

// WriteDelay is how long Update waits for more changes before it writes, the browser's 400 ms.
var WriteDelay = 400 * time.Millisecond

type Change struct {
	Origin string   // who changed it: "http" or "desktop"
	Keys   []string // the top-level keys that were set
}

type Store struct{ /* … */ }

func Open(dataDir string) (*Store, error)
func (s *Store) View(fn func(*State))                 // fn reads under the lock; it must not keep or change what it gets
func (s *Store) Raw() json.RawMessage                 // the whole state, for GET /api/state
func (s *Store) Patch(origin string, patch map[string]json.RawMessage) error
func (s *Store) Update(origin string, fn func(*State)) // fn changes the state; the file follows within WriteDelay
func (s *Store) Subscribe(fn func(Change)) (cancel func())
func (s *Store) Flush() error                         // write now what Update left unwritten
func (s *Store) Close() error                         // Flush, then no more writes
```

`Open` reads `dataDir/state.json`. A missing file is an empty state. A file that `Parse` rejects is an empty state too, and the store remembers the bytes: its first write first saves them as `state.json.bad-<unix seconds>`. `Open` writes nothing.

`Patch` is the HTTP path and writes before it returns, as `PUT /api/state` does today. Every key replaces the stored one, except `drawings` when both the stored and the sent value are objects: then each symbol in the patch replaces that symbol's list, a symbol sent as `null` is removed, and other symbols stay. `Update` is the desktop's path: it runs `fn` under the lock, works out which top-level keys differ (compare each key's JSON before and after), and schedules one write `WriteDelay` later on the store's own goroutine, so nothing is encoded or written on the UI thread. Writes are temp file then rename, with the in-place fallback for Windows that `store.Write` has. Subscribers are called after the lock is released, on the caller's goroutine, for `Patch` and `Update` alike. An `Update` whose `fn` changes nothing writes nothing and tells nobody.

- [ ] **Step 1: Write the failing tests**

```go
func write(t *testing.T, dir, text string) // dir/state.json
func file(t *testing.T, dir string) []byte

func TestOpenAMissingFile(t *testing.T) // Raw() is {}; after Open the folder is still empty
func TestPatchMergesTopLevelKeys(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, `{"layout":"4","watchlists":{"Main":["A"]},"x-new":1}`)
	st, _ := Open(dir)
	if err := st.Patch("http", map[string]json.RawMessage{"watchlists": json.RawMessage(`{"Main":["A","B"]}`)}); err != nil {
		t.Fatal(err)
	}
	want := []byte(`{"layout":"4","watchlists":{"Main":["A","B"]},"x-new":1}`)
	for _, got := range [][]byte{file(t, dir), st.Raw()} {
		if same, _ := SameJSON(want, got); !same {
			t.Fatalf("%s", got)
		}
	}
}
func TestPatchMergesDrawingsPerSymbol(t *testing.T) {
	// stored {"drawings":{"A":[{"id":"1"}],"B":[{"id":"2"}]}}
	// Patch {"drawings":{"A":[{"id":"3"}],"C":[]}}  → A is [{"id":"3"}], B as it was, C is []
	// Patch {"drawings":{"B":null}}                 → B is gone, A and C stay
	// Patch {"drawings":null}                        → the key is null, as any other key would be
}
func TestUpdateWritesLater(t *testing.T) {
	// WriteDelay = 20 ms for the test. Two Updates in a row that set settings.theme and layout:
	// View sees both at once; the file has neither yet; after Flush it has both, and the store wrote once.
}
func TestUpdateThatChangesNothing(t *testing.T) // no Change, no file
func TestSubscribe(t *testing.T) {
	// Patch("http", {"watchlists":…,"layout":…}) → one Change{"http", ["layout","watchlists"]} (keys sorted)
	// Update("desktop", set theme)             → Change{"desktop", ["settings"]}
	// after cancel(): none
}
func TestOpenKeepsAnUnreadableFile(t *testing.T) {
	// state.json is `{"panes":[` . Open succeeds, Raw() is {}, and the folder still has only that file.
	// After Patch("http", {"layout":"1"}): one state.json.bad-* file with exactly the old bytes, and
	// state.json is {"layout":"1"}.
}
func TestPatchAndUpdateTogether(t *testing.T) // 50 goroutines of each, each on its own key; go test -race; the file parses and has every key
func TestClose(t *testing.T)                  // Update, Close: the file has it; a Patch after Close is an error
```

- [ ] **Step 2: Run** `go test -race ./internal/state/ -run 'Open|Patch|Update|Subscribe|Close'`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement** `store.go`.
- [ ] **Step 4: Run** `go test -race ./internal/state/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/state
git commit -m "Add state.Store: one in-memory state per process, patched by key and by drawing symbol"
```

---

### Task 4: The writer's lock

**Files:**
- Modify: `internal/filelock/filelock.go`, `lock_unix.go`, `lock_windows.go`, `lock_other.go`, `filelock_test.go`
- Create: `internal/instance/writer.go`, `internal/instance/writer_test.go`

**Interfaces:**
- Consumes: `instance.Info`, `Write`, `Read`, `Remove`, `Alive` (exist).
- Produces:

```go
// package filelock
var ErrLocked = errors.New("filelock: another process holds the lock")
func TryLock(path string) (unlock func(), err error) // ErrLocked at once when it is held

// package instance
const LockFile = "tradecraft.lock"

// Held is Acquire's error when the data folder has a writer.
type Held struct {
	Info  Info // the writer's record
	Known bool // whether Info could be read
}
func (h *Held) Error() string // "TradeCraft is already running on this data folder: <URL>", or "another TradeCraft process is using <dataDir>" when !Known

type Writer struct{ /* … */ }

func Acquire(dataDir string) (*Writer, error)                // takes dataDir/tradecraft.lock until Release or the process ends
func (w *Writer) Announce(info Info) error                   // writes tradecraft-app.json
func (w *Writer) Release()                                   // removes the record, then the lock
func Holder(dataDir string, wait time.Duration) (Info, bool) // the record of the live process that holds the lock
```

`TryLock`: `unix.Flock(fd, LOCK_EX|LOCK_NB)` with `EWOULDBLOCK` as `ErrLocked`; `windows.LockFileEx` with `LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY` and `ERROR_LOCK_VIOLATION` or `ERROR_IO_PENDING` as `ErrLocked`; on other systems it always succeeds, as `Lock` does.

The design has the lock file record the holder's pid and URL. This plan leaves the lock file empty and keeps the record in `tradecraft-app.json`, which `cmd/tradecraft` writes and `tradecraft-cli` reads today: `lock_windows.go` locks the file's first byte, and Windows refuses other processes' reads of a locked range, so a record inside the lock file couldn't be read there.

`Acquire` makes `dataDir` if needed. When the lock is held it returns `*Held`, filled by `Holder(dataDir, 2*time.Second)`. `Holder` reads the record every 50 ms until it finds one whose pid is alive or `wait` has passed.

- [ ] **Step 1: Write the failing tests**

```go
// filelock
func TestTryLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.lock")
	unlock, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(path); !errors.Is(err, ErrLocked) {
		t.Fatalf("second TryLock: %v", err)
	}
	unlock()
	again, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	again()
}

// instance
func TestAcquire(t *testing.T) {
	dir := t.TempDir()
	w, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	info := Info{PID: os.Getpid(), Port: 3991, URL: "http://127.0.0.1:3991", DataDir: dir}
	if err := w.Announce(info); err != nil {
		t.Fatal(err)
	}
	var held *Held
	if _, err := Acquire(dir); !errors.As(err, &held) || !held.Known || held.Info != info {
		t.Fatalf("second Acquire: %v", err)
	}
	if !strings.Contains(held.Error(), info.URL) {
		t.Fatal(held.Error())
	}
	w.Release()
	if _, ok := Read(dir); ok {
		t.Fatal("Release left the record")
	}
	w2, err := Acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	w2.Release()
}
func TestHolderWaitsForTheRecord(t *testing.T) // Acquire, then Announce from a goroutine after 150 ms: Holder(dir, 2s) returns the record; with no Announce, Holder(dir, 100ms) is false within 300 ms
func TestHolderIgnoresADeadPid(t *testing.T)   // a record with pid 1<<30 and the lock free: Holder is false
func TestAKilledWriterLeavesNoLock(t *testing.T) {
	// Runs this test binary again (-test.run=TestHelperHold, TRADECRAFT_HELPER_DIR=dir): the helper
	// Acquires, Announces and prints "held". The test kills it, then Acquire(dir) succeeds though the
	// record is still there.
}
func TestHelperHold(t *testing.T) // does nothing unless TRADECRAFT_HELPER_DIR is set
```

- [ ] **Step 2: Run** `go test ./internal/filelock/ ./internal/instance/`. Expected: FAIL, undefined.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** the same command, and `GOOS=windows go vet ./internal/filelock/ ./internal/instance/`. Expected: PASS and no vet errors.
- [ ] **Step 5: Commit**

```bash
git add internal/filelock internal/instance
git commit -m "Add the data folder's writer lock: filelock.TryLock and instance.Acquire"
```

---

### Task 5: The server and `cmd/tradecraft` become the writer

**Files:**
- Modify: `internal/server/server.go` (`Config`, `Server`), `internal/server/routes_state.go` (all of it), `cmd/tradecraft/main.go`, `README.md` ("Run it": one paragraph)
- Create: `internal/server/routes_state_test.go`, `cmd/tradecraft/main_test.go`

**Interfaces:**
- Consumes: `paths.Resolve`, `paths.OS` (Task 1); `state.Open`, `Store.Raw`, `Store.Patch` (Task 3); `instance.Acquire`, `Held`, `Writer` (Task 4).
- Produces:

```go
// package server
type Config struct {
	Host      string
	Web       fs.FS
	CustomDir string
	Root      string
	State     *state.Store // the process's state; nil makes New open one on store.DataDir
	Raise     func() bool  // brings the app's window forward; nil when there is none
}
func (s *Server) State() *state.Store
```

Routes: `GET /api/state` answers `Store.Raw()`. `PUT /api/state` reads the object as today (20 MB limit, same errors) and calls `Patch("http", patch)`. New: `POST /api/raise` answers `{"ok":true}` when `Raise` is set and returns true, else status 409 with `{"error":"TradeCraft is running without a window"}`. When `state.Open` fails, both state routes answer 500 with its error.

`cmd/tradecraft`: `paths.Resolve("", paths.OS())` replaces `server.ProjectRoot` and the `QT_DATA_DIR` test; `store.DataDir = home.DataDir`; `Root` and `CustomDir` come from the home; `-dev` is an error unless `home.Kind == paths.Checkout`. `instance.Acquire(store.DataDir)` runs before `server.New`, because `New` starts the alert checker. On `*instance.Held` it prints the error's text and exits with status 1. `Announce` replaces `instance.Write` once the port is known, and `Release` replaces `instance.Remove`. `Store.Close()` runs on the way out.

A copy of the binary started from a folder that is no checkout used to keep its data in `./data` of the working directory (`ProjectRoot` returned the directory it was given). It now uses rule 3 when `data/` is next to the binary and the installed home otherwise. The README paragraph says where the data is and that one TradeCraft process per data folder runs at a time.

- [ ] **Step 1: Write the failing tests**

```go
// internal/server/routes_state_test.go, package server_test
func TestStateRoutes(t *testing.T) {
	_, do := testServer(t)
	if st, b := do("GET", "/api/state", ""); st != 200 || string(b) != "{}" {
		t.Fatalf("%d %s", st, b)
	}
	put := func(body string) {
		t.Helper()
		if st, b := do("PUT", "/api/state", body); st != 200 || string(b) != `{"ok":true}` {
			t.Fatalf("%d %s", st, b)
		}
	}
	put(`{"watchlists":{"Main":["BINANCE:BTCUSDT"]},"layout":"2v"}`)
	put(`{"layout":"4"}`)
	put(`{"drawings":{"A":[{"id":"1"}]}}`)
	put(`{"drawings":{"B":[]}}`)
	want := []byte(`{"watchlists":{"Main":["BINANCE:BTCUSDT"]},"layout":"4","drawings":{"A":[{"id":"1"}],"B":[]}}`)
	_, got := do("GET", "/api/state", "")
	onDisk, _ := os.ReadFile(filepath.Join(store.DataDir, "state.json"))
	for _, b := range [][]byte{got, onDisk} {
		if same, _ := state.SameJSON(want, b); !same {
			t.Fatalf("%s", b)
		}
	}
	if st, b := do("PUT", "/api/state", `[1]`); st != 400 || errorOf(b) != "The request body must be a JSON object" {
		t.Fatalf("%d %s", st, b)
	}
}
func TestRaise(t *testing.T) // a server with no Raise: POST /api/raise is 409 with the error above; with Raise counting its calls and returning true: 200 {"ok":true}, called once; without the x-qt header: 403

// cmd/tradecraft/main_test.go
func TestMain(m *testing.M) {
	if os.Getenv("TRADECRAFT_TEST_MAIN") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}
// start runs this binary as the server on dir (TRADECRAFT_TEST_MAIN=1, QT_DATA_DIR=dir,
// TRADECRAFT_ROOT=another temp dir, arguments -port 0) and returns once it has printed its "Open:" line.
func start(t *testing.T, dir string) (cmd *exec.Cmd, port string)
func TestSecondServerRefuses(t *testing.T) {
	dir := t.TempDir()
	first, port := start(t, dir)
	out, code := runToEnd(t, dir) // the same command, waited for
	if code != 1 || !strings.Contains(out, "already running") || !strings.Contains(out, ":"+port) {
		t.Fatalf("exit %d: %s", code, out)
	}
	first.Process.Kill() // a crash: no Release
	first.Wait()
	third, _ := start(t, dir)
	third.Process.Signal(os.Interrupt)
	third.Wait()
	if _, ok := instance.Read(dir); ok {
		t.Fatal("a clean stop left the record")
	}
}
```

- [ ] **Step 2: Run** `go test ./internal/server/ -run 'StateRoutes|Raise'` and `go test ./cmd/tradecraft/`. Expected: FAIL (drawings replaced as a whole, no `/api/raise`, the second server starts on the next port).
- [ ] **Step 3: Implement** the server changes, then `main.go`, then the README paragraph.
- [ ] **Step 4: Run** `go test ./internal/server/... ./cmd/tradecraft/... ./internal/cli/...`. Expected: PASS. (`interrupt` isn't delivered on Windows; the test's last part is skipped there with `t.Skip` and a reason.)
- [ ] **Step 5: Commit**

```bash
git add internal/server cmd/tradecraft README.md
git commit -m "Make the server the data folder's one writer: state through the store, a lock, and no second server"
```

---

### Task 6: `tradecraft-cli` writes under the lock or through the writer

**Files:**
- Modify: `internal/cli/backend.go:416-520` (`lockAlerts`, `AddAlertTo`, `RemoveAlertFrom`), `internal/cli/commands_test.go` or `process_test.go` (new tests next to the alert ones), `docs/cli.md` (the paragraph on a running app)

**Interfaces:**
- Consumes: `instance.Acquire`, `Held`, `Holder` (Task 4).
- Produces: `Local.LockWait time.Duration` (how long a headless write waits for the lock; 3 s when zero).

Today a headless alert change looks for a running app (`RunningApp`) and otherwise writes `alerts.json` under `alerts.json.lock`. New order, for add and remove alike:

1. `RunningApp` finds an app: send the change to it (unchanged).
2. Otherwise `instance.Acquire(dataDir)`. Got it: write as today, then `Release`. The CLI never calls `Announce`.
3. `*Held` with a record whose URL answers: send the change there.
4. `*Held` otherwise: the holder is another CLI in the middle of its own write, or an app that is still starting. Try 2 and 3 again every 50 ms until `LockWait` has passed, then fail with `another TradeCraft process holds <dataDir>/tradecraft.lock and doesn't answer, so the alert was not saved`.

`alerts.json.lock` stays, for CLI builds from before this change.

- [ ] **Step 1: Write the failing tests**

```go
func TestHeadlessWriteTakesAndFreesTheLock(t *testing.T) // AddAlertTo on a temp data folder succeeds, alerts.json has the alert, and instance.Acquire on the folder succeeds right after
func TestHeadlessWriteRefusedUnderASilentHolder(t *testing.T) {
	// The test holds instance.Acquire(dir) and never announces. Local{LockWait: 100 * time.Millisecond}.
	// AddAlertTo fails within a second, its error contains "tradecraft.lock", and alerts.json doesn't exist.
}
func TestHeadlessWriteGoesToAHolderThatAnswers(t *testing.T) // the test holds the lock, announces an httptest server that answers /api/health for dir and records POST /api/alerts; FindApp returns "" (so step 1 misses); AddAlertTo returns WriteResult{URL: that server}
```

`TestProcessConcurrentAlertAdds` and `TestProcessRunningAppGetsHeadlessAlerts` must pass unchanged.

- [ ] **Step 2: Run** `go test ./internal/cli/ -run 'HeadlessWrite'`. Expected: FAIL.
- [ ] **Step 3: Implement**, and bring `docs/cli.md` in line.
- [ ] **Step 4: Run** `go test ./internal/cli/`. Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/cli docs/cli.md
git commit -m "Have tradecraft-cli write alerts under the data folder's lock, or through its holder"
```

---

### Task 7: The browser sends only what changed

**Files:**
- Create: `web/js/persist.js`, `web/test/persist.test.mjs`
- Modify: `web/js/app.js:90-102` (`persist`), `web/js/app.js:40-87` (`init`: take the first snapshot), `.github/workflows/desktop.yml` (`node --test web/test/` in the `core` job; `./internal/paths ./internal/state ./internal/filelock ./internal/instance` added to the `test` job's check for Gio imports)

`web/test/` is outside `web/embed.go`'s list (`index.html css js lib vendor`), so the test isn't shipped in the binary.

**Interfaces:**
- Consumes: `PUT /api/state` merging `drawings` per symbol (Tasks 3 and 5).
- Produces:

```js
// web/js/persist.js: no DOM, so node can test it
export function snapshot(state)            // { keys: {key: JSON text}, drawings: {symbol: JSON text} }
export function changedKeys(sent, state)   // { patch, next }: patch is the PUT body, or null when nothing differs; next is snapshot(state)
```

`changedKeys` puts a top-level key in `patch` when `JSON.stringify` of its value differs from `sent.keys[key]`. `drawings` is handled by symbol: `patch.drawings` holds only the symbols whose text differs from `sent.drawings`, and `null` for a symbol that was sent before and is gone. A top-level key that was sent before and is gone from `state` is sent as `null`. Values that are `undefined` are left out, as `JSON.stringify` leaves them out.

In `app.js`: `init` sets `this.sent = snapshot(this.state)` as its last state-related step, after `setLayout` has built the panes and with `this.state.panes` and `this.state.active` filled in the way `persist` fills them. The baseline is the browser's own normalised state (pane defaults such as `compare: []`, the settings defaults), so the first real change sends that key and not every key the defaults touched. `persist` keeps its two assignments and its 400 ms timer; the timer's function computes `changedKeys(this.sent, this.state)`, does nothing for a `null` patch, and otherwise PUTs `patch` and sets `this.sent = next` when the PUT succeeded. A failed PUT leaves `this.sent`, so the next save sends those keys again.

- [ ] **Step 1: Write the failing tests** `web/test/persist.test.mjs`

```js
import { test } from "node:test";
import assert from "node:assert/strict";
import { snapshot, changedKeys } from "../js/persist.js";

const base = () => ({
  layout: "1",
  panes: [{ symbol: "BINANCE:BTCUSDT", tf: "1D", indicators: [] }],
  watchlists: { Main: ["BINANCE:BTCUSDT"] },
  drawings: { "BINANCE:BTCUSDT": [{ id: "a", type: "hline", points: [{ time: 1, price: 2 }] }], "US:AAPL": [] },
  settings: { theme: "dark" },
  paper: null,
});

test("nothing changed sends nothing", () => {
  const s = base();
  assert.equal(changedKeys(snapshot(s), s).patch, null);
});

test("one changed key is the whole patch", () => {
  const s = base(), sent = snapshot(s);
  s.watchlists.Main.push("US:AAPL");
  assert.deepEqual(changedKeys(sent, s).patch, { watchlists: { Main: ["BINANCE:BTCUSDT", "US:AAPL"] } });
});

test("drawings go by symbol", () => {
  const s = base(), sent = snapshot(s);
  s.drawings["US:AAPL"] = [{ id: "b", type: "vline", points: [{ time: 3, price: 4 }] }];
  s.drawings["FX:EURUSD"] = [];
  assert.deepEqual(changedKeys(sent, s).patch, {
    drawings: { "US:AAPL": [{ id: "b", type: "vline", points: [{ time: 3, price: 4 }] }], "FX:EURUSD": [] },
  });
});

test("a symbol or a key that is gone is sent as null", () => {
  const s = base(), sent = snapshot(s);
  delete s.drawings["US:AAPL"];
  delete s.layout;
  assert.deepEqual(changedKeys(sent, s).patch, { layout: null, drawings: { "US:AAPL": null } });
});

test("next is the new baseline", () => {
  const s = base(), sent = snapshot(s);
  s.settings.theme = "light";
  const { patch, next } = changedKeys(sent, s);
  assert.deepEqual(patch, { settings: { theme: "light" } });
  assert.equal(changedKeys(next, s).patch, null);
});

test("null and undefined values", () => {
  const s = base(), sent = snapshot(s);
  s.paper = { cash: 1 };
  s.extra = undefined;
  assert.deepEqual(changedKeys(sent, s).patch, { paper: { cash: 1 } });
});
```

- [ ] **Step 2: Run** `node --test web/test/`. Expected: FAIL, `persist.js` not found.
- [ ] **Step 3: Implement** `persist.js` and the two changes in `app.js`.
- [ ] **Step 4: Run** `node --test web/test/`. Expected: 6 passing.
- [ ] **Step 5: Check it in a browser.** `QT_DATA_DIR=$(mktemp -d) go run ./cmd/tradecraft -port 3790`, open `http://localhost:3790` with a browser tool, add a symbol to the watchlist, and read the request log: one `PUT /api/state` whose body has `watchlists` and no other key. Draw a horizontal line: one PUT whose body is `{"drawings":{"BINANCE:BTCUSDT":[…]}}`. Reload: both are still there. Without a browser tool this step joins Task 52.
- [ ] **Step 6: Commit**

```bash
git add web/js/persist.js web/js/app.js web/test .github/workflows/desktop.yml
git commit -m "Send only the changed state keys from the browser, and drawings by symbol"
```

- [ ] **Step 7: Open the pull request** from `desktop/stage-1b-1-state` into `desktop/stage-1a` (into `main` once PR #7 is merged). Its description says that two servers on one data folder no longer start, and names the three cases under Review Focus.
