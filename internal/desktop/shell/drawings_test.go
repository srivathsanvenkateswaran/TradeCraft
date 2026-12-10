package shell

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"tradecraft/internal/desktop/drawings"
	"tradecraft/internal/series"
	"tradecraft/internal/state"
)

// openBarTime is openBars' bar i's time, as a drawing saves it.
func openBarTime(i int) int64 { return openBars[i].Time }

// trendJSON is a saved Trendline from bar i0 at p0 to bar i1 at p1.
func trendJSON(id string, i0 int, p0 float64, i1 int, p1 float64) string {
	return fmt.Sprintf(`{"id":%q,"type":"trend","points":[{"time":%d,"price":%v},{"time":%d,"price":%v}],"color":"#2962ff"}`,
		id, openBarTime(i0), p0, openBarTime(i1), p1)
}

// drawingsState is a 1h chart of BINANCE:BTCUSDT with Trendlines A and B, and one on ETHUSDT, with what more
// gives BTCUSDT's list after them.
func drawingsState(more ...string) string {
	btc := append([]string{trendJSON("A", 440, 104, 480, 116), trendJSON("B", 430, 118, 470, 103)}, more...)
	return `{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1h"}],"active":0,"drawings":{"BINANCE:BTCUSDT":[` +
		strings.Join(btc, ",") + `],"BINANCE:ETHUSDT":[` + trendJSON("E", 450, 105, 490, 110) + `]}}`
}

// drawShell is a shell on drawingsState(more...) with its bars loaded, and a count of the window's own
// writes of the drawings.
func drawShell(t *testing.T, more ...string) (*testShell, *int) {
	t.Helper()
	ts := openTestShell(t, drawingsState(more...), &memPrefs{}, image.Pt(1280, 800), 1)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	writes := new(int)
	cancel := ts.store.Subscribe(func(c state.Change) {
		if c.Origin == Origin && strings.Contains(strings.Join(c.Keys, ","), "drawings") {
			*writes++
		}
	})
	t.Cleanup(cancel)
	return ts, writes
}

// savedDrawings is the state's list of sym's drawings.
func (ts *testShell) savedDrawings(sym string) []state.Drawing {
	var ds []state.Drawing
	ts.store.View(func(st *state.State) { ds, _ = drawingsOf(st, sym) })
	return ds
}

// savedJSON is the state's JSON of sym's drawings.
func (ts *testShell) savedJSON(sym string) string {
	var js string
	ts.store.View(func(st *state.State) { _, js = drawingsOf(st, sym) })
	return js
}

// onDrawing is the middle of drawing id's box on screen, in the window's px.
func (ts *testShell) onDrawing(t *testing.T, id string) (float32, float32) {
	t.Helper()
	r, ok := ts.chart.DrawingBox(id)
	if !ok {
		t.Fatalf("drawing %s isn't on screen", id)
	}
	c := r.Add(ts.regions.chart.Min)
	return float32(c.Min.X+c.Max.X) / 2, float32(c.Min.Y+c.Max.Y) / 2
}

// inChart is a point in the chart's plot, a share x across and y down of the chart area.
func (ts *testShell) inChart(x, y float32) (float32, float32) {
	r := ts.regions.chart
	return float32(r.Min.X) + x*float32(r.Dx()-80), float32(r.Min.Y) + y*float32(r.Dy()-40)
}

func drawingIDs(ds []state.Drawing) []string {
	var out []string
	for _, d := range ds {
		if d.ID != nil {
			out = append(out, *d.ID)
		}
	}
	return out
}

func TestStartShowsTheStatesDrawings(t *testing.T) {
	ts, _ := drawShell(t)
	for _, id := range []string{"A", "B"} {
		if _, ok := ts.chart.DrawingBox(id); !ok {
			t.Errorf("%s isn't drawn", id)
		}
	}
	if _, ok := ts.chart.DrawingBox("E"); ok {
		t.Error("ETHUSDT's drawing is drawn")
	}
}

// Only the shown symbol's drawings are decoded, and only when they changed.
func TestOtherSymbolsDrawingsArentDecoded(t *testing.T) {
	ts, _ := drawShell(t)
	if ts.draw.decoded != 2 {
		t.Fatalf("%d drawings decoded at the start, want 2", ts.draw.decoded)
	}
	patch(t, ts, "watchlists", `{"Main":["US:AAPL"]}`)
	ts.w.Frame()
	patch(t, ts, "drawings", `{"BINANCE:BTCUSDT":[`+trendJSON("A", 440, 104, 480, 116)+`,`+trendJSON("B", 430, 118, 470, 103)+
		`],"BINANCE:ETHUSDT":[`+trendJSON("E", 451, 105, 490, 110)+`]}`)
	ts.w.Frame()
	if ts.draw.decoded != 2 {
		t.Errorf("%d drawings decoded after a watchlist edit and another symbol's drawing, want 2", ts.draw.decoded)
	}
}

func TestSwitchingSymbolShowsItsDrawings(t *testing.T) {
	ts, _ := drawShell(t)
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if _, ok := ts.chart.DrawingBox("E"); !ok {
		t.Error("ETHUSDT's drawing isn't drawn")
	}
	if _, ok := ts.chart.DrawingBox("A"); ok {
		t.Error("BTCUSDT's drawing is still drawn")
	}
}

// ⌥T and two presses write one drawing, once, with what the app writes for a new one.
func TestPlacingWritesOnce(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Press("T", key.ModAlt)
	if ts.chart.Tool() != "trend" {
		t.Fatalf("⌥T armed %q", ts.chart.Tool())
	}
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	if *writes != 1 {
		t.Fatalf("%d writes", *writes)
	}
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 3 {
		t.Fatalf("%d drawings: %v", len(ds), drawingIDs(ds))
	}
	d := ds[2]
	var keys map[string]json.RawMessage
	b := []byte(ts.savedJSON("BINANCE:BTCUSDT"))
	var list []map[string]json.RawMessage
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatal(err)
	}
	keys = list[2]
	if len(keys) != 4 || keys["id"] == nil || string(keys["type"]) != `"trend"` || keys["points"] == nil || string(keys["color"]) != `"#2962ff"` {
		t.Errorf("the new drawing is %s", b)
	}
	if id, _ := ts.chart.Selected(); d.ID == nil || id != *d.ID || ts.chart.Tool() != "" {
		t.Errorf("selected %q, tool %q", id, ts.chart.Tool())
	}
}

// A drag of a drawing writes it once, at the release.
func TestMovingWritesOnce(t *testing.T) {
	ts, writes := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 10)
	ts.w.Frame()
	if *writes != 1 {
		t.Fatalf("%d writes", *writes)
	}
	a := ts.savedDrawings("BINANCE:BTCUSDT")[0]
	if *a.Points[0].Time == float64(openBarTime(440)) {
		t.Error("A didn't move")
	}
}

func TestBackspaceRemovesTheSelected(t *testing.T) {
	for _, k := range []key.Name{key.NameDeleteBackward, key.NameDeleteForward} {
		ts, writes := drawShell(t)
		ts.w.Click(ts.onDrawing(t, "A"))
		ts.w.Press(k, 0)
		ts.w.Frame()
		if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); *writes != 1 || len(got) != 1 || got[0] != "B" {
			t.Errorf("%s: %d writes, %v left", k, *writes, got)
		}
		if _, ok := ts.chart.Selected(); ok {
			t.Errorf("%s: still selected", k)
		}
	}
}

// With symbol search open, ⌫ is the field's.
func TestBackspaceInAFieldTypes(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Click(ts.onDrawing(t, "A"))
	ts.w.Press("E", 0) // opens symbol search with an E in it
	ts.w.Frame()
	ts.w.Press(key.NameDeleteBackward, 0)
	ts.w.Frame()
	if *writes != 0 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Errorf("%d writes; %d drawings", *writes, len(ts.savedDrawings("BINANCE:BTCUSDT")))
	}
}

// Esc drops the drawing in progress and disarms, then deselects.
func TestEscCancelsDrawing(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Press(key.NameEscape, 0)
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	if *writes != 0 || ts.chart.Tool() != "" {
		t.Errorf("%d writes, tool %q", *writes, ts.chart.Tool())
	}
	ts.w.Click(ts.onDrawing(t, "A"))
	ts.w.Press(key.NameEscape, 0)
	if _, ok := ts.chart.Selected(); ok {
		t.Error("Esc didn't deselect")
	}
}

// An edit of one drawing rewrites only that drawing: the others keep their bytes.
func TestEditingOneDrawingLeavesTheOthersBytes(t *testing.T) {
	pitch := `{"id":"P","type":"pitchfork","points":[{"time":1,"price":2},{"time":3,"price":4},{"time":5,"price":6}],"zz":{"b":[1,null]}}`
	odd := `{"id":"U","type":"trend","points":[{"time":1,"price":2,"x-k":1},{"time":3,"price":4}],"color":"#2962ff","x-unknown":{"z":3},"style":{"width":1,"x-s":[1]}}`
	ts, _ := drawShell(t, pitch, odd)
	before := ts.savedDrawings("BINANCE:BTCUSDT")
	x, y := ts.onDrawing(t, "A")
	ts.w.Drag(x, y, x+60, y+30, 5)
	ts.w.Frame()
	after := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(after) != 4 {
		t.Fatalf("%v", drawingIDs(after))
	}
	for i := 1; i < 4; i++ {
		if a, b := oneJSON(t, before[i]), oneJSON(t, after[i]); a != b {
			t.Errorf("drawing %d was %s, is %s", i, a, b)
		}
	}
}

// oneJSON is a drawing's JSON as the state writes it.
func oneJSON(t *testing.T, d state.Drawing) string {
	t.Helper()
	st := &state.State{Drawings: state.NewOrdered[[]state.Drawing]()}
	st.Drawings.Set("s", []state.Drawing{d})
	_, parts, err := st.Parts()
	if err != nil {
		t.Fatal(err)
	}
	return string(parts["drawings"]["s"])
}

// remote patches BTCUSDT's list as the browser would.
func (ts *testShell) remote(t *testing.T, list ...string) {
	t.Helper()
	js := `{"BINANCE:BTCUSDT":[` + strings.Join(list, ",") + `],"BINANCE:ETHUSDT":[` + trendJSON("E", 450, 105, 490, 110) + `]}`
	if err := ts.store.Patch("browser", map[string]json.RawMessage{"drawings": json.RawMessage(js)}); err != nil {
		t.Fatal(err)
	}
	ts.w.Frame()
	ts.w.Frame()
}

// The other window moves the selected drawing and adds one: the selection stays, and the drawing shows where
// it went.
func TestARemoteEditKeepsTheSelection(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Click(ts.onDrawing(t, "A"))
	box, _ := ts.chart.DrawingBox("A")
	ts.remote(t, trendJSON("A", 445, 104, 485, 116), trendJSON("B", 430, 118, 470, 103), trendJSON("C", 460, 110, 480, 112))
	if id, _ := ts.chart.Selected(); id != "A" {
		t.Errorf("selected %q", id)
	}
	if moved, _ := ts.chart.DrawingBox("A"); moved == box {
		t.Error("A is drawn where it was")
	}
	if _, ok := ts.chart.DrawingBox("C"); !ok {
		t.Error("C isn't drawn")
	}
}

func TestARemoteRemovalDeselects(t *testing.T) {
	ts, _ := drawShell(t)
	ts.w.Click(ts.onDrawing(t, "A"))
	ts.remote(t, trendJSON("B", 430, 118, 470, 103))
	if _, ok := ts.chart.Selected(); ok {
		t.Error("a removed drawing is still selected")
	}
}

// A drag's release writes the dragged drawing's points over the other window's move of it, and keeps its
// change to another.
func TestADragOverARemoteEditWins(t *testing.T) {
	ts, _ := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	mouse := func(k pointer.Kind, b pointer.Buttons, x, y float32) {
		ts.w.Send(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y)})
	}
	ts.w.Move(x, y)
	mouse(pointer.Press, pointer.ButtonPrimary, x, y)
	mouse(pointer.Move, pointer.ButtonPrimary, x+40, y+20)
	ts.store.Patch("browser", map[string]json.RawMessage{"drawings": json.RawMessage(`{"BINANCE:BTCUSDT":[` +
		trendJSON("A", 400, 104, 420, 116) + `,` + trendJSON("B", 431, 118, 470, 103) + `]}`)})
	mouse(pointer.Move, pointer.ButtonPrimary, x+60, y+30)
	mouse(pointer.Release, 0, x+60, y+30)
	ts.w.Frame()
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 2 || *ds[1].Points[0].Time != float64(openBarTime(431)) {
		t.Fatalf("B lost the other window's change: %v", ds)
	}
	if t0 := *ds[0].Points[0].Time; t0 == float64(openBarTime(400)) || t0 == float64(openBarTime(440)) {
		t.Errorf("A's first point is at %v: the drag didn't win", t0)
	}
}

// What the other window saved of the dragged drawing besides its place stays under the drag's release: its
// text, its style and the keys this build doesn't know. Only the points are the drag's.
func TestADragKeepsWhatAnotherWindowSavedMeanwhile(t *testing.T) {
	ts, _ := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	mouse := func(k pointer.Kind, b pointer.Buttons, x, y float32) {
		ts.w.Send(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y)})
	}
	ts.w.Move(x, y)
	mouse(pointer.Press, pointer.ButtonPrimary, x, y)
	mouse(pointer.Move, pointer.ButtonPrimary, x+40, y+20)
	a := trendJSON("A", 440, 104, 480, 116)
	theirs := strings.Replace(a[:len(a)-1], `"#2962ff"`, `"#00f"`, 1) + `,"text":"theirs","style":{"width":3,"x-s":1},"zz":1.50}`
	ts.store.Patch("browser", map[string]json.RawMessage{"drawings": json.RawMessage(`{"BINANCE:BTCUSDT":[` +
		theirs + `,` + trendJSON("B", 430, 118, 470, 103) + `]}`)})
	mouse(pointer.Move, pointer.ButtonPrimary, x+60, y+30)
	mouse(pointer.Release, 0, x+60, y+30)
	ts.w.Frame()
	d := ts.savedDrawings("BINANCE:BTCUSDT")[0]
	if t0 := *d.Points[0].Time; t0 == float64(openBarTime(440)) {
		t.Errorf("A's first point is at %v: the drag wasn't written", t0)
	}
	got := oneJSON(t, d)
	if d.Text == nil || *d.Text != "theirs" || *d.Color != "#00f" || !strings.Contains(got, `"style":{"width":3,"x-s":1}`) || !strings.Contains(got, `"zz":1.50`) {
		t.Errorf("A lost what the other window saved: %s", got)
	}
}

// A drawing that the other window locks during the drag isn't moved, and stays locked.
func TestADragOfADrawingLockedMeanwhileMovesNothing(t *testing.T) {
	ts, writes := drawShell(t)
	x, y := ts.onDrawing(t, "A")
	mouse := func(k pointer.Kind, b pointer.Buttons, x, y float32) {
		ts.w.Send(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y)})
	}
	ts.w.Move(x, y)
	mouse(pointer.Press, pointer.ButtonPrimary, x, y)
	mouse(pointer.Move, pointer.ButtonPrimary, x+40, y+20)
	a := trendJSON("A", 440, 104, 480, 116)
	locked := a[:len(a)-1] + `,"locked":true}`
	ts.store.Patch("browser", map[string]json.RawMessage{"drawings": json.RawMessage(`{"BINANCE:BTCUSDT":[` +
		locked + `,` + trendJSON("B", 430, 118, 470, 103) + `]}`)})
	mouse(pointer.Move, pointer.ButtonPrimary, x+60, y+30)
	mouse(pointer.Release, 0, x+60, y+30)
	ts.w.Frame()
	if got := oneJSON(t, ts.savedDrawings("BINANCE:BTCUSDT")[0]); got != "["+locked+"]" || *writes != 0 {
		t.Errorf("%d writes, and A is %s, want %s", *writes, got, locked)
	}
	if ts.undos.Len() != 0 {
		t.Error("the drag that moved nothing left an undo entry")
	}
}

// The release of a drag writes the drag's own keys onto the drawing as the state has it now, and nothing
// onto one that is locked there.
func TestDraggedOnto(t *testing.T) {
	parse := func(text string) state.Drawing {
		st, err := state.Parse([]byte(`{"drawings":{"S":[` + text + `]}}`))
		if err != nil {
			t.Fatal(err)
		}
		ds, _ := st.Drawings.Get("S")
		return ds[0]
	}
	pressed := `{"id":"p","type":"long","points":[{"time":1,"price":2}],"rr":2,"target":6,"color":"#f00"`
	drag := parse(`{"id":"p","type":"long","points":[{"time":5,"price":3,"k":1}],"rr":3,"target":9,"color":"#f00"}`)
	cur := parse(pressed + `,"text":"theirs","pane":"u1","zz":1}`)
	if !draggedOnto(&cur, drag) {
		t.Fatal("the drag wasn't written")
	}
	if got, want := oneJSON(t, cur), `[{"id":"p","type":"long","points":[{"time":5,"price":3,"k":1}],"text":"theirs","color":"#f00","rr":3,"target":9,"pane":"u1","zz":1}]`; got != want {
		t.Errorf("the drawing is %s, want %s", got, want)
	}
	locked := parse(pressed + `,"locked":true}`)
	if before := oneJSON(t, locked); draggedOnto(&locked, drag) || oneJSON(t, locked) != before {
		t.Errorf("a locked drawing was moved: %s", oneJSON(t, locked))
	}
}

// A symbol change in the middle of a placement writes nothing to either symbol, and the tool stays armed.
func TestSwitchingSymbolDropsTheDrawingInProgress(t *testing.T) {
	ts, writes := drawShell(t)
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.setSymbol("BINANCE:ETHUSDT")
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	if *writes != 0 || len(ts.savedDrawings("BINANCE:ETHUSDT")) != 1 || len(ts.savedDrawings("BINANCE:BTCUSDT")) != 2 {
		t.Errorf("%d writes", *writes)
	}
	if ts.chart.Tool() != "trend" {
		t.Errorf("the tool is %q", ts.chart.Tool())
	}
}

func TestUseToolArmsOrActs(t *testing.T) {
	ts, _ := drawShell(t)
	ts.useTool("trend")
	if ts.chart.Tool() != "trend" {
		t.Errorf("useTool armed %q", ts.chart.Tool())
	}
	ts.chart.ArmTool("")
	used, shown := 0, false
	t.Cleanup(drawings.Override("tool:zoomout", drawings.Behaviour{}))
	t.Cleanup(drawings.Unbuild("note")) // listed, and not built for this test
	ts.draw.toolActs = map[string]toolAction{"tool:zoomout": {Shown: func() bool { return shown }, Use: func() { used++ }}}
	ts.useTool("tool:zoomout")
	if used != 1 || ts.chart.Tool() != "" {
		t.Errorf("the action ran %d times; tool %q", used, ts.chart.Tool())
	}
	if ts.toolShown("tool:zoomout") {
		t.Error("shown while its condition is false")
	}
	shown = true
	if !ts.toolShown("tool:zoomout") || !ts.toolShown("trend") || ts.toolShown("note") {
		t.Error("toolShown doesn't follow the actions and Built")
	}
	var last map[string]string
	ts.prefs.view(func(p *Prefs) { last = p.Draw.LastTool })
	if last["trend"] != "trend" {
		t.Errorf("the group's last tool is %v", last)
	}
}

func TestDrawPrefsRoundTrip(t *testing.T) {
	in := `{"draw":{"cursor":"dot","magnet":true,"magnetMode":"weak","lastTool":{"trend":"ray"},"lockAll":true,` +
		`"hideAll":true,"hideMode":"indicators","holdTip":false,"toolbarAt":[10,20],"colors":["#ff0000"],"x-new":{"k":1}}}`
	var p Prefs
	if err := json.Unmarshal([]byte(in), &p); err != nil {
		t.Fatal(err)
	}
	d := p.Draw
	if d.Cursor != "dot" || !d.Magnet || d.MagnetMode != "weak" || d.LastTool["trend"] != "ray" || !d.LockAll || !d.HideAll ||
		d.HideMode != "indicators" || d.HoldTip == nil || *d.HoldTip || d.ToolbarAt == nil || *d.ToolbarAt != [2]int{10, 20} ||
		len(d.Colors) != 1 || d.Extra["x-new"] == nil {
		t.Errorf("read %+v", d)
	}
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	if same, _ := state.SameJSON(out, []byte(in)); !same {
		t.Errorf("wrote %s", out)
	}
	if b, _ := json.Marshal(Prefs{}); string(b) != "{}" {
		t.Errorf("empty prefs are %s", b)
	}
}

// While the next symbol's bars load, the chart shows no drawings, and nothing placed or dragged on the old
// bars is written; the new symbol's drawings show when its bars come.
func TestASwitchShowsTheDrawingsWithTheirBars(t *testing.T) {
	ts, writes := drawShell(t)
	ax, ay := ts.onDrawing(t, "A")
	gate := make(chan struct{})
	ts.data.mu.Lock()
	ts.data.answer = func(ctx context.Context, symbol, tf string, limit int) ([]series.Candle, bool, error) {
		if symbol == "BINANCE:ETHUSDT" {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, false, ctx.Err()
			}
		}
		return openBars, false, nil
	}
	ts.data.mu.Unlock()
	ts.setSymbol("BINANCE:ETHUSDT")
	ts.w.Frame()
	for _, id := range []string{"A", "E"} {
		if _, ok := ts.chart.DrawingBox(id); ok {
			t.Errorf("%s is drawn on BTCUSDT's bars while ETHUSDT's load", id)
		}
	}
	ts.w.Press("T", key.ModAlt)
	ts.w.Click(ts.inChart(0.3, 0.6))
	ts.w.Click(ts.inChart(0.6, 0.3))
	ts.w.Frame()
	// The line placed on the old bars isn't kept: not drawn, not selected.
	if id, ok := ts.chart.Selected(); ok {
		if _, drawn := ts.chart.DrawingBox(id); drawn {
			t.Errorf("the line placed during the load, %s, is drawn and selected", id)
		} else {
			t.Errorf("the line placed during the load, %s, is selected", id)
		}
	}
	ts.w.Drag(ax, ay, ax+60, ay+30, 5)
	ts.w.Frame()
	if *writes != 0 {
		t.Errorf("%d writes during the load: ETHUSDT has %v", *writes, drawingIDs(ts.savedDrawings("BINANCE:ETHUSDT")))
	}
	close(gate)
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.w.Frame()
	if _, ok := ts.chart.DrawingBox("E"); !ok {
		t.Error("ETHUSDT's drawing isn't drawn once its bars came")
	}
}

// A drawing that goes while it is dragged, removed by the other window or by ⌫, leaves nothing on the chart
// after the release, and the release writes nothing.
func TestADragOfARemovedDrawingLeavesNothing(t *testing.T) {
	for _, how := range []string{"remote", "backspace"} {
		ts, writes := drawShell(t)
		x, y := ts.onDrawing(t, "A")
		mouse := func(k pointer.Kind, b pointer.Buttons, x, y float32) {
			ts.w.Send(pointer.Event{Kind: k, Source: pointer.Mouse, Buttons: b, Position: f32.Pt(x, y)})
		}
		ts.w.Move(x, y)
		mouse(pointer.Press, pointer.ButtonPrimary, x, y)
		mouse(pointer.Move, pointer.ButtonPrimary, x+40, y+20)
		if how == "remote" {
			ts.remote(t, trendJSON("B", 430, 118, 470, 103))
		} else {
			ts.w.Press(key.NameDeleteBackward, 0)
			ts.w.Frame()
		}
		w := *writes
		mouse(pointer.Move, pointer.ButtonPrimary, x+60, y+30)
		mouse(pointer.Release, 0, x+60, y+30)
		ts.w.Frame()
		if _, ok := ts.chart.DrawingBox("A"); ok {
			t.Errorf("%s: A is drawn after the release", how)
		}
		if *writes != w {
			t.Errorf("%s: the release wrote %d times", how, *writes-w)
		}
		if got := drawingIDs(ts.savedDrawings("BINANCE:BTCUSDT")); len(got) != 1 || got[0] != "B" {
			t.Errorf("%s: the state has %v", how, got)
		}
	}
}

// A list with elements that aren't objects still shows its drawings, and an edit writes the elements back
// where they were.
func TestAListWithElementsThatAreNoObjectsIsDrawnAndKept(t *testing.T) {
	ts, _ := drawShell(t, "null", "7")
	for _, id := range []string{"A", "B"} {
		if _, ok := ts.chart.DrawingBox(id); !ok {
			t.Fatalf("%s isn't drawn", id)
		}
	}
	ts.place()
	got := ts.savedJSON("BINANCE:BTCUSDT")
	ds := ts.savedDrawings("BINANCE:BTCUSDT")
	if len(ds) != 5 || !strings.Contains(got, `},null,7,{"id":"`+*ds[4].ID+`"`) {
		t.Errorf("after a placement the list is %s", got)
	}
	ts.undoKey()
	if got := ts.savedJSON("BINANCE:BTCUSDT"); !strings.HasSuffix(got, `},null,7]`) {
		t.Errorf("after ⌘Z the list is %s", got)
	}
}
