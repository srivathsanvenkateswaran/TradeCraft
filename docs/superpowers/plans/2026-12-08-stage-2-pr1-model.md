# Stage 2, PR 1: The Drawing Model Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give drawings their saved format (schema v2) in Go, teach today's browser version to keep it, and build the model every later pull request stands on: the catalogue of tools, the mapping between saved points and the screen, scenes, hit testing, handles, placing, moving, snapping and the undo stack. Nothing shows on screen yet.

**Architecture:** `internal/state` gains typed fields beside the ones it has, each with its `Extra`. `internal/desktop/drawings` is a new package without Gio. A tool there is an `Info` in the catalogue (what the toolbar needs: name, group, shortcut, description) and a `Behaviour` that a tool file registers (what the chart needs: how to build its `Scene`, where its handles are, how a handle moves). The chart will give the package a `Space` (PR 2); here a `Linear` space stands in for tests. The design's patches to `web/js` make today's browser version keep what the app writes.

**Tech Stack:** Go 1.27.1, node 22 for `web/test`.

**Spec:** desktop design "Drawing schema v2" and "`internal/state`: the state model"; measurements 25.1 (placing, Shift, magnet) and 25.3 (handles); `web/js/drawings.js`, `web/js/chart.js` (`logicalOf`, `timeOfLogical`, `onClick`, `adjustPoint`, `startDrag`), `web/js/app.js` (`saveDrawings`). Overview: `2026-12-08-stage-2-overview.md`.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-2-1-model`, cut from `desktop/stage-1b-7-bottom` (or `main` once stage 1b is merged).
- `internal/desktop/drawings` imports the standard library, `internal/state` and `internal/series`. Nothing from `gioui.org`, nothing from the chart, the kit or the shell.
- Lengths in `drawings` are dp in the price pane's plot, with the origin at its top left corner; times are UTC seconds; a `float64` everywhere.
- `web/js` changes are the design's three patches and nothing else. Each has a node test; `node --test "web/test/*.test.mjs"` stays green in the `core` job.
- `internal/state`'s `TestRoundTrip` and its fixtures pass unchanged; this PR adds a fixture, it changes none.

## Review Focus

- **A drawing the app can't read** (overview, Review Focus 1). Task D4 `TestAnOddDrawingIsKept`.
- **Two points on one spot, a width of zero, a line along the pane's edge.** No division by zero, no NaN in a scene. Task D6 `TestZeroLengthShapes`.
- **A `state.json` whose `style` holds a key in another type** (`"width": "2"`, `"levels": {}`). The typed field is nil, the value stays in `Extra` and is written back, as `internal/state` does at every other level. Task D1 `TestStyleKeepsWhatDoesntFit`.

---

### Task D1: Schema v2 in `internal/state`

**Files:**
- Modify: `internal/state/state.go` (`Drawing`, `Style`, their `fields` and `clone`), `internal/state/state_test.go`
- Create: `internal/state/testdata/drawings-v2.json`

**Interfaces:**
- Consumes: `optional`, `array`, `raw`, `recordCodec`, `stringCodec`, `floatCodec`, `boolCodec` (`state.go`, `json.go`).
- Produces:

```go
type Drawing struct {
	ID, Type       *string
	Points         []Point
	Text, Color    *string
	RR             *float64
	Style          *Style
	Inputs         *Inputs         // "inputs"
	Locked, Hidden *bool           // "locked", "hidden"
	Target         *float64        // "target": a position's target price
	Anchors        json.RawMessage // "anchors": no stage 2 tool reads it
	VisibleOn      json.RawMessage // "visibleOn": stage 7 reads it
	Extra          map[string]json.RawMessage
}

type Style struct {
	Width                  *float64   // "width": 1 to 4
	Dash                   *string    // "dash": solid, dashed, dotted
	Fill                   *string    // "fill": a CSS colour with alpha
	TextColor              *string    // "textColor"
	FontSize               *float64   // "fontSize"
	TextAlign              *string    // "textAlign": kept, not read in stage 2
	Levels                 []FibLevel // "levels"
	StopColor, TargetColor *string    // "stopColor", "targetColor"
	Extra                  map[string]json.RawMessage
}

type FibLevel struct {
	Value   *float64 // "value"
	Color   *string  // "color"
	Visible *bool    // "visible"
	Extra   map[string]json.RawMessage
}

type Inputs struct {
	AccountSize, LotSize, Risk, Leverage *float64 // "accountSize", "lotSize", "risk", "leverage"
	RiskUnit                             *string  // "riskUnit": "percent" or "money"
	QtyPrecision                         *float64 // "qtyPrecision"
	Extra                                map[string]json.RawMessage
}
```

`drawings-v2.json` is a whole `state.json` whose `drawings` has, under `BINANCE:BTCUSDT`, one drawing of each of the 17 types as the app will write it (the values are in each tool's task; this task writes the design's own example for `trend` and a `long` with `target`, `rr`, `inputs` and `style.stopColor`, and later tool tasks add theirs), then a drawing of the unknown type `pitchfork` with three points, and a `trend` with an unknown key at every level: on the drawing, in `style`, in `inputs`, in a point and in a level of `style.levels`.

- [ ] **Step 1: Write the failing tests:** `TestRoundTrip` gains `drawings-v2.json` in its list of fixtures (it already loads, saves and compares with `SameJSON`); `TestDrawingV2Fields` (the fixture's `trend`: `*Style.Width` is 2, `*Style.Dash` is `"dashed"`, `*Locked` is false, `VisibleOn` is the raw object; the `long`: `*Target` and `*Inputs.AccountSize` are the file's numbers); `TestAbsentStaysAbsent` (a v1 `trend` with only `id`, `type` and `points` marshals with exactly those three keys); `TestStyleKeepsWhatDoesntFit` (`"style":{"width":"2","levels":{}}`: `Style.Width` and `Style.Levels` are nil and the output has both values as they were); `TestCloneCopiesV2` (changing a clone's `Style.Levels[0].Color` and `Inputs.Risk` leaves the original).
- [ ] **Step 2: Run** `go test ./internal/state/ -run 'RoundTrip|DrawingV2|AbsentStays|StyleKeeps|CloneCopies'`. Expected: FAIL (the fields don't exist).
- [ ] **Step 3: Implement** the fields, their `fields()` lists in the order above, and `clone` for `Drawing`, `Style`, `FibLevel` and `Inputs`.
- [ ] **Step 4: Run** `go test ./internal/state/... && go test -race ./internal/state/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Give state.json's drawings their schema v2 fields"`

---

### Task D2: The browser saves every field of a drawing

**Files:**
- Modify: `web/js/persist.js`, `web/js/app.js` (`saveDrawings`)
- Test: `web/test/persist.test.mjs`

**Interfaces:**
- Produces: `export function drawingsToSave(items)` in `persist.js`: each item copied with every own field except `done`, which `chart.js` `onClick` sets on a drawing in progress.

- [ ] **Step 1: Write the failing tests** in `persist.test.mjs`: `drawingsToSave keeps fields it doesn't know` (an item with `style`, `inputs`, `locked`, `target`, `visibleOn` and `zzz` comes back deep-equal); `drawingsToSave drops done` ; `drawingsToSave copies` (changing the result's `points[0].price` leaves the item); `the v2 fixture survives a save` (reads `internal/state/testdata/drawings-v2.json`, runs each symbol's list through `drawingsToSave` and `JSON.parse(JSON.stringify(…))`, and the result is deep-equal to the list read).
- [ ] **Step 2: Run** `node --test web/test/persist.test.mjs`. Expected: FAIL, `drawingsToSave` isn't exported.
- [ ] **Step 3: Implement** it with `structuredClone` of each item less `done`, and make `saveDrawings` set `this.state.drawings[symbol] = drawingsToSave(items)`.
- [ ] **Step 4: Run** `node --test "web/test/*.test.mjs"`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Browser: save every field of a drawing, not six of them"`

---

### Task D3: The browser skips what it can't draw, honours hidden and locked, and reads a position's target

**Files:**
- Modify: `web/js/drawings.js` (`drawOne`, `hitTest`, `handleAt`), `web/js/chart.js` (`startDrag`)
- Create: `web/test/drawings.test.mjs`

**Interfaces:**
- Produces, all exported from `drawings.js`:
  - `isShown(d)`: `d.type` is a key of `TOOL_BY_ID` other than `cursor`, and `d.hidden !== true`.
  - `positionLevels(d)`: `{ dir, risk, stop, target }` for a `long` or `short`. `dir` is 1 or −1; `risk` is `|points[0].price − points[1].price|`, or 1% of the entry when that is 0, as today; `stop` is `entry − dir · risk`; `target` is `d.target` when it is a finite number, else `entry + dir · risk · (d.rr || 2)`.
  - `withRR(d)`: for a `long` or `short` whose `target` is a finite number, sets `d.rr = |target − entry| / risk`; returns `d`. Anything else is returned as it is.
  - `movedPosition(orig, item)`: after a body drag, sets `item.target = orig.target + (item.points[0].price − orig.points[0].price)` when `orig.target` is a finite number.

Behaviour: `drawOne`, `hitTest` and `handleAt` do nothing for a drawing that isn't shown (`handleAt` returns −1). `drawOne`'s `long`/`short` case takes `stop` and `target` from `positionLevels` and prints `R:R` from `|target − entry| / risk`. In `startDrag`: a hit on a drawing with `locked === true` returns before `stopPropagation`, so the chart pans, as TradingView's does (measurements 25.1); a body drag calls `movedPosition`; `up` calls `withRR(item)` before `saveDrawings`.

- [ ] **Step 1: Write the failing tests** in `drawings.test.mjs`, with a `DrawingLayer` on a fake pane (`timeToX: (t) => t`, `logicalOf: (t) => t`, `formatPrice: String`), a series whose `priceToCoordinate` is the identity, and a canvas context that counts its calls: `an unknown type is not drawn` (type `crossline`: no `stroke`, no `fill`); `an unknown type can't be hit` (`hitTest` on its segment returns null, where today it returns the drawing); `a hidden drawing is neither drawn nor hit`; `handleAt is -1 for a hidden drawing`; `a known type is drawn` (each of the 13 v1 types of `drawings-v2.json` makes at least one canvas call); `positionLevels reads target` (a long at 100 with stop 90 and `target: 130`: target 130; without `target` and with `rr: 3.5`: 135; with neither: 120); `withRR rewrites rr` (the first becomes `rr: 3`); `movedPosition moves the target by the entry's change`; `a short's stop is above its entry`.
- [ ] **Step 2: Run** `node --test web/test/drawings.test.mjs`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `node --test "web/test/*.test.mjs"`. Expected: PASS.
- [ ] **Step 5: Try it** with `go run ./cmd/tradecraft -port 3790` on a temp folder whose `state.json` is `drawings-v2.json`: the 13 known drawings show, the `crossline`, `pricerange`, `daterange`, `note` and `pitchfork` don't and can't be selected, the locked one pans when dragged; draw one line, reload, and compare the file with the fixture: only the new drawing was added.
- [ ] **Step 6: Commit** `git commit -m "Browser: skip drawings it doesn't know, honour hidden and locked, and draw a position's target"`

---

### Task D4: The catalogue of tools, and a drawing the app can read

**Files:**
- Create: `internal/desktop/drawings/catalogue.go`, `drawing.go`, `color.go`, `behaviour.go`, and a `_test.go` for each

**Interfaces:**
- Consumes: `state.Drawing`, `state.Style`, `state.Point`.
- Produces:

```go
package drawings

type Pt struct{ X, Y float64 }           // dp in the price pane
type Point struct{ Time, Price float64 } // UTC seconds, a price

type Group uint8
const (GroupTrend Group = iota; GroupFib; GroupForecast; GroupShapes; GroupAnnotation; GroupNone)

// Info is what the toolbar knows of a tool.
type Info struct {
	ID      string // the saved type: "trend". Measure, Zoom in and Zoom out have "tool:measure", "tool:zoomin", "tool:zoomout"
	Name    string // TradingView's: "Trendline"
	Group   Group
	Section string // "Lines", "Channels", "Fibonacci", "Forecasting", "Measurers", "Shapes", "Text and notes"
	Order   int    // its place in the section, counting TradingView's rows that aren't built
	Clicks  int
	Alt, Shift bool // the shortcut's modifiers
	Key     string  // "T", or "" for none
	Instant bool    // the shortcut places it at the pointer (⌥H, ⌥V, ⌥C, ⌥J)
	Hint    string  // printed after the keys in the tooltip: Measure's "+ Click on the chart"
	Saved   bool    // false for the three transient tools
	Desc    string  // the plain-words description
}

var Catalogue []Info                 // in TradingView's order: group, section, row
func InfoOf(id string) (*Info, bool)

type Dash uint8
const (Solid Dash = iota; Dashed; Dotted)

type Level struct { Value float64; Color color.NRGBA; Visible bool }

// Style is a drawing's saved style over its tool's defaults.
type Style struct {
	Line        color.NRGBA
	Width       float64
	Dash        Dash
	Fill        color.NRGBA
	Text        color.NRGBA
	FontSize    float64
	Levels      []Level
	Stop, Target color.NRGBA
	BrowserText bool // a text the browser made: white on a box in Line
}

// Drawing is a saved drawing the app can draw.
type Drawing struct {
	Raw    state.Drawing // as saved; an edit changes this and nothing else is written
	Info   *Info
	Points []Point
}
func Decode(d state.Drawing) (Drawing, bool) // false: no type or one the catalogue doesn't have as Saved, fewer points than v1 keeps for it, a point without a finite time and price
func (d *Drawing) ID() string
func (d *Drawing) Style() Style
func (d *Drawing) Locked() bool
func (d *Drawing) Hidden() bool
func (d *Drawing) SetPoints(p []Point)                // rewrites Raw.Points, keeping each point's Extra
func (d *Drawing) Edit(fn func(raw *state.Drawing))   // changes Raw and reads Points again

func ParseColor(s string) (color.NRGBA, bool) // "#rgb", "#rrggbb", "#rrggbbaa", "rgb(…)", "rgba(…)"
func FormatColor(c color.NRGBA) string        // "#rrggbb" when opaque, else "rgba(r, g, b, a)" with a to three places

// Behaviour is what a tool file registers.
type Behaviour struct {
	Defaults func() Style                                   // TradingView's defaults for the tool
	Build    func(d *Drawing, sp Space, st Look, out *Scene) // Task D6
	Handles  func(d *Drawing, sp Space, dst []Handle) []Handle
	Drag     func(d *Drawing, sp Space, h int, to Point, at Pt, mods Mods) // nil: Points[h] = to
	Move     func(d *Drawing, sp Space, bars, dy float64)   // nil: every point (Task D7)
	Finish   func(d *Drawing, sp Space)                     // nil; called once after the last click
	Toolbar  []Control                                      // PR 5 renders them
	Settings []Tab                                          // PR 5 renders them
}
func Register(id string, b Behaviour) // panics on an id the catalogue doesn't have, or one registered twice
func Built(id string) bool
func behaviourOf(id string) *Behaviour
```

`Control`, `Tab` and `Row` are declared here as data and get their meaning in PR 5 (Task D35 and D37): `Control{Kind ControlKind; Name string; Key string}` with kinds `LineColor`, `FillColor`, `TextColor`, `StopColor`, `TargetColor`, `WidthMenu`, `StyleMenu`, `FontSizeMenu`; `Tab{Name string; Rows []Row}`; `Row{Kind RowKind; Label, Key string; Options []string}` with kinds `RowLine`, `RowColor`, `RowCheckColor`, `RowNumber`, `RowSelect`, `RowText`, `RowPoint`, `RowHeader`, `RowLevels`. `Name` is TradingView's tooltip ("Line tool colors"); `Key` names what the control writes (`"color"`, `"style.width"`, `"style.fill"`, `"inputs.risk"`).

The catalogue, with TradingView's names, sections and shortcuts (measurements 24.4) and the spec's descriptions (drawing-tools spec, sections 1.3 to 1.10, word for word unless a row here gives another):

| ID | Name | Group, section | Order | Clicks | Shortcut |
|---|---|---|---|---|---|
| `trend` | Trendline | Trend, Lines | 0 | 2 | `⌥T` |
| `ray` | Ray | Trend, Lines | 1 | 2 | |
| `extended` | Extended line | Trend, Lines | 3 | 2 | |
| `hline` | Horizontal line | Trend, Lines | 5 | 1 | `⌥H`, instant |
| `hray` | Horizontal ray | Trend, Lines | 6 | 1 | `⌥J`, instant |
| `vline` | Vertical line | Trend, Lines | 7 | 1 | `⌥V`, instant |
| `crossline` | Crossline | Trend, Lines | 8 | 1 | `⌥C`, instant |
| `channel` | Parallel channel | Trend, Channels | 0 | 3 | |
| `fib` | Fib retracement | Fib, Fibonacci | 0 | 2 | `⌥F` |
| `long` | Long position | Forecast, Forecasting | 0 | 1 | |
| `short` | Short position | Forecast, Forecasting | 1 | 1 | |
| `pricerange` | Price range | Forecast, Measurers | 0 | 2 | |
| `daterange` | Date range | Forecast, Measurers | 1 | 2 | |
| `measure` | Date and price range | Forecast, Measurers | 2 | 2 | |
| `rect` | Rectangle | Shapes, Shapes | 0 | 2 | `⌥⇧R` |
| `text` | Text | Annotation, Text and notes | 0 | 1 | |
| `note` | Note | Annotation, Text and notes | 1 | 2 | |
| `tool:measure` | Measure | none | | 2 | `Shift` set and no `Key`, with the `Hint` "+ Click on the chart": the tooltip of 24.3. Task D42 reads the click |
| `tool:zoomin` | Zoom in | none | | 2 | |
| `tool:zoomout` | Zoom out | none | | 0 | |

`Desc` for Date and price range is "How far and how long a move was, in one box." (the spec's "Both at once." only reads next to its neighbours). `Clicks` is what the user clicks; the points v1 keeps differ for positions (2) and the channel (3), which `Decode` knows from a small table: `long` and `short` need 2 points, `channel` 3, the other 2-click tools 2, the 1-click tools 1.

`Style()` rules: start from `Behaviour.Defaults()` (or a blue 2 px solid line when the tool isn't registered); `Raw.Color` when it parses, else #2962ff for every type but `fib`, `long` and `short` (overview, decision 4); each `Raw.Style` field that is set and valid over that; a `Fill` that isn't saved is the line colour at the default fill's alpha (decision 5); a `Width` outside 1 to 4 is clamped; an unknown `Dash` is solid; `BrowserText` is true for a `text` without `style.textColor`.

- [ ] **Step 1: Write the failing tests:** `TestCatalogueIsTradingViews` (the 20 rows above: id, name, section, order, clicks, shortcut); `TestEveryToolHasADescription` (no `Desc` is empty, none is longer than 160 characters, and none contains a name of the catalogue other than its own); `TestDecode` (the fixture's 17 drawings decode with their `Info` and points; `pitchfork` doesn't); `TestAnOddDrawingIsKept` (each of: no `type`, `points` absent, one point for a `trend`, a point whose `price` was `null` and so is in `Extra`, a time of `NaN` text: `Decode` is false, and `Raw` marshals to the input); `TestStyleDefaults` (a v1 `trend`: #2962ff, 2, solid; a v1 `rect` without colour: line #2962ff, fill rgba(41, 98, 255, 0.2); a v1 `text`: `BrowserText`); `TestStyleReadsV2` (the design's example: width 2, dashed, fill rgba(41,98,255,0.2), text #131722, size 14); `TestStyleClamps` (width 9 is 4, width 0 is 1, dash `"wavy"` is solid); `TestSetPointsKeepsExtra`; `TestEditChangesOnlyItsKeys` (an `Edit` that sets `Color` on the fixture's drawing with unknown keys: every other key is in the output); `TestParseColor` and `TestFormatColor` (`#2962ff`, `rgba(41, 98, 255, 0.2)` both ways; `"blue"` fails); `TestRegisterTwicePanics`; `TestBuiltFollowsRegister`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/`. Expected: FAIL (no package).
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** it again. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the drawing tools' catalogue and the reading of a saved drawing"`

---

### Task D5: Times, bars and the screen

**Files:**
- Create: `internal/desktop/drawings/axis.go`, `space.go`, `axis_test.go`, `space_test.go`

**Interfaces:**
- Produces:

```go
// Axis maps a time to a place among the bars and back, as web/js/chart.js logicalOf and timeOfLogical do.
type Axis struct {
	Times []int64 // the bars on screen, UTC seconds, ascending
	Step  float64 // seconds per bar past either end: the last two bars' distance, or the timeframe's with fewer than two
}
func (a Axis) Index(t float64) (i float64, ok bool) // false without bars
func (a Axis) Time(i float64) (t float64, ok bool)
func (a Axis) Snap(t float64) float64               // the time of the whole index nearest to Index(t): a bar's, or a whole step past the ends

// Space is the price pane as a drawing sees it.
type Space interface {
	X(t float64) float64     // dp from the pane's left edge; NaN without bars
	Time(x float64) float64
	Y(price float64) float64 // dp from the pane's top, in whatever mode the scale is
	Price(y float64) float64
	Size() Pt
	Axis() Axis
	Bar(i int) (series.Candle, bool) // the bar on screen at a whole index
	Visible() (first, last int)      // the bars wholly in view, for a position's default size; last < first without any
	MinMove() float64                // the price step: 10^-decimals
	PriceText(v float64) string      // a price as the price axis writes it: "65,789.43"
	VolumeText(v float64) string     // a volume as the legend writes it: "532.38 K"
}

// Linear is a Space for tests: Spacing dp a bar, the last bar's middle at Right, Top at y 0.
type Linear struct {
	Bars    []series.Candle
	StepS   float64
	Spacing, Right float64
	Top, PerDp     float64 // the price at y 0, and prices per dp downwards
	W, H    float64
	Min     float64 // MinMove; PriceText prints with its decimals and thousands separators
}
```

`Index`, from the JavaScript: before the first bar `(t − T[0]) / Step`; after the last `n − 1 + (t − T[n−1]) / Step`; between two bars the lower one's index plus the share of the way to the next. `Time` is its inverse. The browser adds its local offset to both sides, which cancels: points and bars are UTC here, and no time zone enters.

- [ ] **Step 1: Write the failing tests:** `TestIndexBetweenBars` (bars at 0, 3600, 7200: 1800 is 0.5; 5400 is 1.5); `TestIndexAcrossAGap` (bars at 0, 3600 and 90000, a weekend: 46800 is 1.5, half way across the gap); `TestIndexPastTheEnds` (step 3600: −7200 is −2; 97200 is 4); `TestTimeIsTheInverse` (for 40 values from −5 to 10, `Index(Time(i))` is `i` within 1e-9); `TestSnap` (5399 snaps to 3600, 5401 to 7200, 97000 to 97200); `TestNoBars` (`Index` and `Time` are not ok; `Snap` returns its argument); `TestOneBar` (with `Step` 86400 the bar is index 0 and a day later is 1); `TestADayPointOnAnHourChart` and `TestAnHourPointOnADayChart` (a point at 10:00 on day bars sits 10/24 of the way from that day's bar to the next: overview, decision 1); `TestLinearRoundTrips` (`Price(Y(p))` and `Time(X(t))`); `TestLinearPriceText` (with `Min` 0.01, 65789.4321 is `65,789.43`).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Index|TimeIs|Snap|NoBars|OneBar|Point|Linear'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `Index` finds the bar with a binary search (`sort.Search`), so a lookup among 50,000 bars is 16 steps.
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Read Task M1's rows** on a point seen on another timeframe, if section 26 exists by now. (Measured, section 30.1: on the bar that holds its time. PR 1 was built before it; Task D18b in PR 2's plan makes the change.) If TradingView puts the point on the bar that holds its time, change `Index` between bars to the lower bar's whole index, change the two timeframe tests to say so, and note the change of decision 1 in the pull request. If section 26 isn't there yet, leave a `// (P) decision 1` comment at `Index`.
- [ ] **Step 6: Commit** `git commit -m "Map a drawing's times to bars as the browser does"`

---

### Task D6: Scenes, handles and hit testing

**Files:**
- Create: `internal/desktop/drawings/scene.go`, `clip.go`, `hit.go`, and their `_test.go`

**Interfaces:**
- Produces:

```go
// Look is how a drawing is shown in a frame.
type Look struct {
	Selected, Hover, Preview bool
	Dark      bool    // the theme, for the few colours TradingView gives per theme (a range's label, a Note)
	LastClose float64 // the last bar's close, for positions; NaN without one
	LastIndex int
}

type Scene struct {
	Lines  []Line
	Fills  []Fill
	Labels []Label
	Dots   []Dot
	Marks  []Mark
}
func (s *Scene) Reset()

type Line struct {
	A, B    Pt          // already inside the pane (ClipSegment)
	Color   color.NRGBA
	Width   float64     // dp
	Dash    Dash        // Dashed and Dotted take the chart's patterns for the width
	Pattern [2]float64  // on and off in dp when not zero, for the lines TradingView dashes its own way
	Head    float64     // an arrow head at B of two strokes this long; 0 for none
	Body    bool        // a press on it is a press on the drawing
}
type Fill struct {
	P     []Pt // a convex polygon inside the pane (ClipPoly)
	Color color.NRGBA
	Body  bool
}
type Dot struct{ At Pt; R float64; Color, Ring color.NRGBA }

type Align uint8 // AlignStart, AlignMiddle, AlignEnd
type Label struct {
	At       Pt
	Lines    []string
	H, V     Align       // which point of the label is At
	Color    color.NRGBA
	Size     float64     // sp
	Box      bool        // a filled box behind the text
	BoxFill, BoxLine color.NRGBA
	Radius, PadX, PadY, LineGap float64 // dp
	MinWidth float64
	Angle    float64     // radians; the text is turned about At
	Body     bool
	Rect     [4]Pt       // where the chart drew it; the chart fills this in, Hit reads it
}
type Mark struct { // something on an axis
	Price, Time float64
	OnTime bool
	Color  color.NRGBA
	Stay   bool // shown while the drawing isn't selected (25.4, "Axes")
}

type Shape uint8 // the pointer's shape over something: ShapePointer, ShapeDefault, ShapeNS, ShapeEW, ShapeText
type Handle struct {
	At     Pt
	Square bool
	Shape  Shape
}

func ClipSegment(a, b Pt, size Pt) (Pt, Pt, bool)             // the part inside 0,0 to size; false when none is
func Extend(a, b Pt, size Pt, back, forth bool) (Pt, Pt, bool) // the line through a and b up to the pane's edges on the sides asked for
func ClipPoly(dst, p []Pt, size Pt) []Pt                       // the part of a convex polygon inside the pane; empty when none is

func Build(d *Drawing, sp Space, st Look, out *Scene)       // through the tool's Behaviour; nothing for a tool that isn't built
func HandlesOf(d *Drawing, sp Space, dst []Handle) []Handle
func Hit(s *Scene, at Pt, tol float64) bool                 // a Body line within tol, or inside a Body fill or a Body label's Rect
func HitHandle(hs []Handle, at Pt, tol float64) int         // the nearest within tol, or -1
func Bounds(s *Scene) (min, max Pt, ok bool)                // for leaving out a drawing that is off screen
```

Lengths that go into a scene, measured (25.3): a round handle has radius 5.25 dp with a 1.5 dp line when its drawing is selected, 5.5 with 1 when it is only under the pointer; a square one is 10.5 (11) dp with corners of 3; the ring around the handle under the pointer has radius 7.5 at 3 dp (square: 15 × 15, corners 4.5). The chart draws them (Task D14); the numbers are constants here so both agree: `HandleR`, `HandleLine`, `HandleHoverR`, `HandleSquare`, `HandleSquareRadius`, `HandleRingR`, `HandleRingLine`. `Tolerance` is 7 dp for bodies and handles (browser), as built. Measured, section 30.2: a body within half its width plus 3 dp, a handle within 8 dp; Task D18b (PR 2) makes the change in the built code.

- [ ] **Step 1: Write the failing tests:** `TestClipSegment` (inside: unchanged; crossing one edge; crossing two; outside: false; along an edge: kept); `TestExtend` (a 45° line in a 100 × 100 pane extended both ways runs corner to corner; forth only starts at `a`; a vertical line reaches top and bottom); `TestAFarLineIsShort` (points 1e7 dp apart extended both ways: both ends are within the pane); `TestClipPoly` (a box half out of the pane: its inner half; a parallelogram cut by a corner: five points; all outside: empty); `TestZeroLengthShapes` (`a == b`: `Extend` is false, `ClipSegment` gives a point, `Hit` on a zero-length body line is true within the tolerance and no NaN appears anywhere in the scene); `TestHitALine` (7 dp from a segment's middle: a hit at tolerance 7, a miss at 6.9; 7 past its end: by the distance to the end); `TestHitAFillOnlyWhenBody`; `TestHitALabelRect`; `TestHitHandleTakesTheNearest`; `TestBounds`; `BenchmarkHit1000` (1,000 scenes of one body line each, the pointer on none: reports ns per sweep and 0 allocations; the test `TestHit1000IsFast` fails over 200 µs so that a slow CI runner still passes the 100 µs budget of the overview).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Clip|Extend|Far|ZeroLength|Hit|Bounds'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `ClipSegment` is Liang–Barsky and `ClipPoly` Sutherland–Hodgman against the four edges.
- [ ] **Step 4: Run**, with `-bench Hit1000 -benchmem`. Expected: PASS, 0 allocs/op.
- [ ] **Step 5: Commit** `git commit -m "Add scenes, handles and hit testing for drawings"`

---

### Task D7: Placing, moving and snapping

**Files:**
- Create: `internal/desktop/drawings/place.go`, `snap.go`, `move.go`, and their `_test.go`

**Interfaces:**
- Consumes: `Space`, `Axis.Snap`, `Behaviour.Drag`, `Move`, `Finish`.
- Produces:

```go
type MagnetMode uint8 // MagnetOff, MagnetWeak, MagnetStrong
type Magnet struct {
	On   bool
	Mode MagnetMode // the stored mode, used when On or when Flip turns it on; MagnetOff reads as strong
}
type Mods struct {
	Shift bool // the constraint
	Flip  bool // ⌘ on a Mac, Ctrl elsewhere (P): the magnet the other way for this point
}

// Snap is the saved point for the pointer at `at`: its time is a bar's, its price the pointer's unless the magnet moves it.
func Snap(sp Space, at Pt, m Magnet, mods Mods) (Point, bool) // false without bars

// Constrain is where the second point goes with Shift, on screen.
func Constrain(anchor, to Pt) (Pt, int) // the angle chosen: 0, 45 or 90

// Placing is a drawing being placed.
type Placing struct{ /* the tool, the points set so far */ }
func Start(id string) (*Placing, bool)                              // false for a tool that isn't built
func (p *Placing) Tool() *Info
func (p *Placing) Set() int                                          // points set
func (p *Placing) Click(sp Space, at Pt, m Magnet, mods Mods) (done bool)
func (p *Placing) Preview(sp Space, at Pt, m Magnet, mods Mods) (Drawing, bool) // as it would be with the next click here
func (p *Placing) Finish(sp Space, id string) state.Drawing          // after done: id, type, points, color, and what Behaviour.Finish adds

func Move(d *Drawing, sp Space, from, to Pt)                         // a body drag
func DragHandle(d *Drawing, sp Space, h int, at Pt, m Magnet, mods Mods)
```

Rules, each with its source:

- **A point's time** is `Axis.Snap(sp.Time(at.X))`: the nearest bar's, always (25.1, "A point's place").
- **Weak magnet:** the price goes to the nearest of that bar's open, high, low and close when the pointer is less than 50 dp from it on screen (49 snapped, 50 didn't). **Strong:** always. Right of the last bar there is no bar and nothing snaps. (25.1.)
- **`Flip`:** with the magnet on, this point doesn't snap; with it off, it snaps in the stored mode, and a stored `MagnetOff` reads as strong, the mode TradingView was found in (24.9).
- **`Constrain`** (25.1): the angle of `to` from `anchor` on screen, folded into 0° to 90°, goes to the nearest of 0°, 45° and 90° (under 22.5°, under 67.5°, the rest). At 0° the result keeps `to.X` and takes `anchor.Y`. At 90° it keeps `to.Y` and takes `anchor.X`. At 45° both offsets become the mean of the pointer's two, each with its own sign; the x then snaps to a bar's middle like any point, which the caller does. A saved horizontal line gets the anchor's price exactly, and a vertical one its time exactly, not a converted pixel.
- **Shift applies** to the last point of a 2-click tool of the Lines section (`trend`, `ray`, `extended`) while placing and while its handle is dragged (the anchor is the other point). Other tools ignore it in stage 2; TradingView's Shift on them wasn't measured.
- **The magnet applies** to every point of every tool, while placing and while a handle is dragged.
- **`Move`:** every point moves by the same whole number of bars, `round(Index(Time(to.X)) − Index(Time(from.X)))`, through `Axis.Time(Index(t) + bars)`, and by the same distance on screen in price, `sp.Price(sp.Y(p) + to.Y − from.Y)`, as `startDrag` does; a tool's `Behaviour.Move` replaces this. A point that sat between bars keeps its fraction.
- **`Finish`** writes `id`, `type`, `points` and `color` (the tool's default line colour, decision 4) and nothing else unless the tool's `Finish` adds to it.

- [ ] **Step 1: Write the failing tests:** `TestSnapTakesTheBarsTime` (the pointer 2 dp left of the middle between two bars takes the left bar's time; right of the last bar by 2.4 bars takes two steps past it); `TestWeakMagnet` (49 dp above a bar's high: the high; 50: the pointer's price; nearest of the four when two are within reach); `TestStrongMagnet` (300 dp away: still the nearest of the four); `TestFlip` (on and flipped: no snap at 10 dp; off with strong stored and flipped: snaps at 100 dp; off with nothing stored: the same); `TestNoMagnetPastTheLastBar`; `TestSnapWithoutBars` (not ok); `TestConstrainAngles` (the measured ones: 21.8° and −19.3° give 0; 27.7°, 35°, 43.5°, 55.3° and 60° give 45; 80° gives 90; and the same in the other three quadrants); `TestConstrainKeeps` (at 0° x is the pointer's and y the anchor's; at 90° the reverse; at 45° from offsets 30 and 50 both are 40 with their signs); `TestPlacingATrendline` (two clicks: done at the second; `Preview` after the first ends at the pointer; `Finish` has type `trend`, two points and `color` `#2962ff`, and no `style`); `TestPlacingWithShiftSavesTheAnchorsPrice`; `TestStartAnUnbuiltTool` (false); `TestMoveByWholeBars` (a drag of 2.4 bars moves both points 2 bars and the dragged price distance); `TestMoveKeepsAFraction`; `TestMoveOnALogSpace` (with a `Space` whose `Y` is logarithmic the two points keep their distance on screen, not in price); `TestDragHandleUsesTheMagnet`.
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Snap|Magnet|Flip|Constrain|Placing|Start|Move|DragHandle'`. Expected: FAIL.
- [ ] **Step 3: Implement.** The tests register a test-only `trend` behaviour (`behaviour_test.go`), since the real one comes in Task D12.
- [ ] **Step 4: Run** the whole package. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Place, move and snap drawings: bars, magnet and the Shift constraint as measured"`

---

### Task D8: The undo stack

**Files:**
- Create: `internal/desktop/drawings/undo.go`, `undo_test.go`

**Interfaces:**
- Produces:

```go
// Stack is an undo stack of T. The zero value is ready and keeps Limit entries (100 when 0).
type Stack[T any] struct{ Limit int /* … */ }
func (s *Stack[T]) Push(e T)            // drops what could be redone
func (s *Stack[T]) Undo() (e T, ok bool) // the entry to take back, which can then be redone
func (s *Stack[T]) Redo() (e T, ok bool)
func (s *Stack[T]) CanUndo() (e T, ok bool) // the next one, for the button's tooltip
func (s *Stack[T]) CanRedo() (e T, ok bool)
func (s *Stack[T]) Clear()

// Change is one drawing before and after an edit. Before is nil for a new one, After for a removed one.
type Change struct {
	ID            string
	Before, After *state.Drawing
	Index         int // where it was in the symbol's list, for putting a removed one back
}
// Diff is what turns before into after, by id. A drawing without an id counts by its place.
func Diff(before, after []state.Drawing) []Change
// Apply does the changes to list, or takes them back. A change whose drawing isn't in the state it expects
// (gone, or already there) is left out; done says how many were applied.
func Apply(list []state.Drawing, cs []Change, back bool) (out []state.Drawing, done int)
```

The stack is per window and isn't saved (design, "Undo in TradeCraft"). 100 entries was (P), as built; measured, section 30.6: TradingView's has no limit (221 entries kept). Task D18b (PR 2) makes the zero value keep every entry.

- [ ] **Step 1: Write the failing tests:** `TestPushUndoRedo` (push a, b: undo gives b then a then nothing; redo gives a then b); `TestPushDropsRedo`; `TestLimit` (101 pushes: 100 undos, and the first pushed is gone); `TestCanUndoPeeks`; `TestDiff` (one moved, one added, one removed, five untouched: three changes with the right `Before`, `After` and `Index`); `TestDiffOfNothing` (none); `TestApplyBackAndForth` (`Apply(after, Diff(before, after), true)` is `before`, and forth again is `after`, by `state.SameJSON` on the marshalled lists); `TestApplyPutsARemovedOneBackInPlace`; `TestApplySkipsAVanishedDrawing` (undo of a move whose drawing is no longer in the list: `done` is 0 and the list is unchanged); `TestApplySkipsWhatIsThereAlready` (undo of a removal when a drawing with that id exists); `TestApplyKeepsUnknownKeys` (a `Before` with keys in `Extra` comes back with them).
- [ ] **Step 2: Run** `go test ./internal/desktop/drawings/ -run 'Push|Limit|CanUndo|Diff|Apply'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run.** Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Add the undo stack and the before-and-after of a drawing edit"`

---

### Task D9: CI and the README

**Files:**
- Modify: `build/wasm-imports.sh` (the `allowed` pattern gains `drawings`), `.github/workflows/desktop.yml` (the no-Gio step's list gains `./internal/desktop/drawings/...`), `README.md` ("How it's built", "Where it's going")

- [ ] **Step 1: Run** `build/wasm-imports.sh` (silent), `GOOS=js GOARCH=wasm go build ./internal/desktop/...`, `go vet ./internal/desktop/drawings/...`, and the no-Gio step's command by hand. Expected: all pass, and `go list -deps ./internal/desktop/drawings | grep gioui` prints nothing.
- [ ] **Step 2: Write the README.** "How it's built" gets a line on `state.json`'s drawings (schema v2: what the new fields are, that today's browser version keeps them and skips the types it doesn't draw). "Where it's going" names stage 2 as under way with this plan's file. Nothing claims a toolbar yet.
- [ ] **Step 3: Check** every command the changed sections name.
- [ ] **Step 4: Commit** `git commit -m "CI and README: the drawing model"`

## Self-review notes

- **Design coverage.** "Drawing schema v2": the field table is D1; "Long and short positions" is D1 (`target`), D3 (the browser's side) and PR 8; "Measure" and "Text" are the catalogue's ids here and PRs 6 and 9; "New types" and "a type neither UI knows is kept … and neither drawn nor hit-tested, in both UIs" are D3 and D4; the three patches are D2 and D3.
- **Checked in the code:** `saveDrawings` is in `web/js/app.js` at line 141 of `2bb427e` (the design cites 106 to 116 of an older tree); `chart.js` sets `d.temp.done` and deletes it before the push, so `drawingsToSave` drops it for safety only; `TOOLS` has a `cursor` entry, which `isShown` leaves out; `web/test/persist.test.mjs` exists and `drawings.test.mjs` doesn't; `state.go` has no `Inputs` type.
- **Left to PR 2:** nothing here draws. `Behaviour.Build` is called in tests with test-only behaviours.
