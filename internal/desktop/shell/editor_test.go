package shell

import (
	"context"
	"errors"
	"image"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/kit"
)

// codeEdXFiles is the custom indicators' files in memory, with what was saved and who listens for changes.
type codeEdXFiles struct {
	mu        sync.Mutex
	files     map[string]string
	saves     []string // "name: code" of each Save
	saveErr   error
	listeners []func(string)
	stopped   int
	afterSave func()              // when set, runs once after a Save has written, as another program's write
	asWritten func(string) string // when set, what a Save writes for the code it is given, as the server's
}

func (f *codeEdXFiles) List(context.Context) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var names []string
	for n := range f.files {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}

func (f *codeEdXFiles) Read(_ context.Context, name string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	code, ok := f.files[name]
	if !ok {
		return "", errors.New("no such file")
	}
	return code, nil
}

func (f *codeEdXFiles) Save(_ context.Context, name, code string) error {
	f.mu.Lock()
	f.saves = append(f.saves, name+": "+code)
	if f.saveErr != nil {
		f.mu.Unlock()
		return f.saveErr
	}
	if f.asWritten != nil {
		code = f.asWritten(code)
	}
	f.files[customFileOf(name)] = code
	after := f.afterSave
	f.afterSave = nil
	f.mu.Unlock()
	if after != nil {
		after()
	}
	return nil
}

func (f *codeEdXFiles) Delete(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.files, name)
	return nil
}

func (f *codeEdXFiles) Changed(fn func(string)) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listeners = append(f.listeners, fn)
	return func() {
		f.mu.Lock()
		f.stopped++
		f.mu.Unlock()
	}
}

// write is another program's write of a file, told to who listens.
func (f *codeEdXFiles) write(name, code string) {
	f.mu.Lock()
	f.files[name] = code
	fns := slices.Clone(f.listeners)
	f.mu.Unlock()
	for _, fn := range fns {
		fn(name)
	}
}

func (f *codeEdXFiles) saved() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.saves)
}

const codeEdXRibbon = "export default {\n  name: 'Ribbon',\n  calc(bars, p, ta) { return { value: ta.source(bars) } },\n};\n"

// codeEdXShell is a shell with two custom files and the editor open in the overlay panel.
func codeEdXShell(t *testing.T) (*testShell, *codeEdXFiles) {
	t.Helper()
	files := &codeEdXFiles{files: map[string]string{"ribbon.js": codeEdXRibbon, "zigzag.js": "export default { name: 'Zig' }\n"}}
	ts := openTestShellWith(t, drawingsState(), &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) { c.Custom = files })
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	ts.openRailPage(editorID)
	ts.toolsXSettle(t)
	return ts, files
}

// toolsXSettle lays out frames until nothing is asked and no answer waits.
func (ts *testShell) toolsXSettle(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ts.w.Frame()
		if ts.toolsIdle() {
			ts.w.Frame()
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the tools' answers didn't come")
		}
		time.Sleep(time.Millisecond)
	}
}

// codeEdXMod is the key the kit's editor takes for ⌘: the program's system's, which in a page's tests is
// not a Mac, whatever the shell's Config says of its visitor.
func codeEdXMod() key.Modifiers {
	if runtime.GOOS == "darwin" {
		return key.ModCommand
	}
	return key.ModCtrl
}

// codeEdXOpen opens a file from the editor's menu.
func (ts *testShell) codeEdXOpen(t *testing.T, label string) {
	t.Helper()
	p := &ts.toolsOf().editor
	press(t, ts.w, editorOpenName)
	ts.w.Frame()
	i := slices.IndexFunc(p.menu.Items, func(it kit.MenuItem) bool { return it.Label == label })
	if i < 0 {
		t.Fatalf("the editor's menu has no %q among %q", label, labelsOf(p.menu.Items))
	}
	p.menu.Close(&ts.host)
	p.menuActs[i]()
	ts.toolsXSettle(t)
}

// codeEdXType gives the editor the keyboard at its text's end and types.
func (ts *testShell) codeEdXType(t *testing.T, text string) {
	t.Helper()
	p := &ts.toolsOf().editor
	r := p.codeRect
	ts.w.Click(float32(r.Min.X+200), float32(r.Min.Y+40))
	ts.w.Frame()
	if !p.code.Focused() {
		t.Fatalf("a click in the editor at %v doesn't give it the keyboard", r)
	}
	ts.w.Press(key.NameEnd, codeEdXMod())
	ts.w.Type(text)
	ts.w.Frame()
}

// The editor is the rail's button in the Pine Editor's place, at the rail's foot, and opens in the overlay
// panel; its menu lists the custom folder's files after New indicator.
func TestTheEditorListsCustomFiles(t *testing.T) {
	ts, _ := codeEdXShell(t)
	if pg, ok := ts.overlayPage(); !ok || pg.ID != editorID || !pg.Overlay || pg.Order != 70 {
		t.Fatalf("the overlay panel shows %+v (%v)", pg.ID, ok)
	}
	if _, ok := ts.w.Find(editorName); !ok {
		t.Error("the panel's head has no name")
	}
	press(t, ts.w, editorOpenName)
	ts.w.Frame()
	got := labelsOf(ts.toolsOf().editor.menu.Items)
	if want := []string{"New indicator", "", "ribbon.js", "zigzag.js"}; !slices.Equal(got, want) {
		t.Fatalf("the menu is %q, want %q", got, want)
	}
	// A shell without the files has no button.
	bare := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if _, ok := bare.w.FindButton(editorName); ok {
		t.Error("a shell without custom files has the editor's button")
	}
}

// The editor starts on a new indicator from the template, as today's browser version does.
func TestNewFromTheTemplate(t *testing.T) {
	ts, _ := codeEdXShell(t)
	p := &ts.toolsOf().editor
	if got := p.code.Text(); got != customTemplate || !strings.Contains(got, "name: 'EMA ribbon squeeze'") || !strings.Contains(got, "calc(bars, p, ta)") {
		t.Fatalf("the editor starts with:\n%s", got)
	}
	if p.name.Text() != "EMA ribbon squeeze" || p.file != "" || p.code.Changed() {
		t.Errorf("the name is %q, the file %q, changed %v", p.name.Text(), p.file, p.code.Changed())
	}
	ts.codeEdXOpen(t, "ribbon.js")
	if p.code.Text() != codeEdXRibbon || p.file != "ribbon.js" || p.name.Text() != "ribbon" {
		t.Fatalf("after opening ribbon.js the editor has file %q, name %q and\n%s", p.file, p.name.Text(), p.code.Text())
	}
	ts.codeEdXOpen(t, "New indicator")
	if got := p.code.Text(); !strings.Contains(got, "name: 'My indicator'") || p.name.Text() != "My indicator" || p.file != "" {
		t.Errorf("New indicator gave name %q, file %q and\n%s", p.name.Text(), p.file, got)
	}
}

// Typing writes nothing; Save writes the file once, under its name's slug, and says so.
func TestSaveWritesTheFileOnce(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	ts.codeEdXType(t, "// mine\n")
	ts.toolsXSettle(t)
	if n := len(files.saved()); n != 0 || !p.code.Changed() {
		t.Fatalf("typing saved %d times, changed %v", n, p.code.Changed())
	}
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	saves := files.saved()
	if len(saves) != 1 || saves[0] != "ribbon: "+codeEdXRibbon+"// mine\n" {
		t.Fatalf("the saves are %q", saves)
	}
	if p.code.Changed() || p.file != "ribbon.js" || p.err != "" {
		t.Errorf("after the save: changed %v, file %q, error %q", p.code.Changed(), p.file, p.err)
	}
	if !ts.saw("Saved ribbon.js") {
		t.Error("no toast names the file")
	}
}

// A save that the file's check refuses says why under the editor and marks the line the message names.
func TestAnErrorPointsAtItsLine(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	files.saveErr = errors.New(`Expected identifier but found "," (line 2, column 13)`)
	ts.codeEdXType(t, ",")
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if p.code.Marked() != 2 || !strings.Contains(p.err, "Expected identifier") {
		t.Fatalf("the marked line is %d and the error %q", p.code.Marked(), p.err)
	}
	if !p.code.Changed() {
		t.Error("a refused save left the text as saved")
	}
	if _, ok := ts.w.Find(p.err); !ok {
		t.Errorf("the error isn't on screen: %v", ts.w.Texts())
	}
	// The next edit takes the mark away, and a save that works the error.
	files.saveErr = nil
	ts.w.Press(key.NameDeleteBackward, 0)
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if p.code.Marked() != 0 || p.err != "" {
		t.Errorf("after a good save the marked line is %d and the error %q", p.code.Marked(), p.err)
	}
}

// "Save and add to chart" saves, and then the active chart has the file's indicator.
func TestAddToChartAfterSave(t *testing.T) {
	ts, files := codeEdXShell(t)
	ts.codeEdXOpen(t, "ribbon.js")
	press(t, ts.w, "Save and add to chart")
	ts.toolsXSettle(t)
	if n := len(files.saved()); n != 1 {
		t.Fatalf("it saved %d times", n)
	}
	if got := ts.paneIndicators(t); !strings.Contains(got, `"ID":"custom:ribbon"`) {
		t.Errorf("the pane's indicators are %s", got)
	}
	// A save that fails adds nothing.
	files.saveErr = errors.New("broken (line 1, column 1)")
	press(t, ts.w, "Save and add to chart")
	ts.toolsXSettle(t)
	if n := strings.Count(ts.paneIndicators(t), `"ID":"custom:ribbon"`); n != 1 {
		t.Errorf("after a save that failed the pane has %d of the indicator", n)
	}
}

// A file that changes on disk while the editor has no unsaved edits is loaded again.
func TestADiskChangeWithoutEditsReloads(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	files.write("zigzag.js", "export default { name: 'Zag' }\n") // another file: nothing of the editor's
	ts.toolsXSettle(t)
	if p.code.Text() != codeEdXRibbon {
		t.Fatal("another file's change changed the editor's text")
	}
	files.write("ribbon.js", codeEdXRibbon+"// from outside\n")
	ts.toolsXSettle(t)
	if got := p.code.Text(); got != codeEdXRibbon+"// from outside\n" || p.code.Changed() || p.ask.IsOpen(&ts.host) {
		t.Errorf("after the change on disk the editor has changed %v, a question %v and\n%s", p.code.Changed(), p.ask.IsOpen(&ts.host), got)
	}
}

// With unsaved edits the change asks first: Keep leaves the text, Reload takes the disk's.
func TestADiskChangeWithEditsAsks(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	ts.codeEdXType(t, "// mine\n")
	files.write("ribbon.js", codeEdXRibbon+"// from outside\n")
	ts.toolsXSettle(t)
	if !p.ask.IsOpen(&ts.host) || p.code.Text() != codeEdXRibbon+"// mine\n" {
		t.Fatalf("the question is open %v, and the text is\n%s", p.ask.IsOpen(&ts.host), p.code.Text())
	}
	press(t, ts.w, "Keep my edits")
	ts.toolsXSettle(t)
	if p.ask.IsOpen(&ts.host) || p.code.Text() != codeEdXRibbon+"// mine\n" || !p.code.Changed() {
		t.Fatalf("after Keep: question %v, changed %v, text\n%s", p.ask.IsOpen(&ts.host), p.code.Changed(), p.code.Text())
	}
	files.write("ribbon.js", codeEdXRibbon+"// again\n")
	ts.toolsXSettle(t)
	press(t, ts.w, "Reload")
	ts.toolsXSettle(t)
	if p.code.Text() != codeEdXRibbon+"// again\n" || p.code.Changed() {
		t.Errorf("after Reload: changed %v, text\n%s", p.code.Changed(), p.code.Text())
	}
	if n := len(files.saved()); n != 0 {
		t.Errorf("the question saved %d times", n)
	}
}

// Delete asks first, and then the file is gone and the editor is on a new indicator.
func TestDeleteAsksFirst(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	ts.codeEdXOpen(t, "Delete ribbon.js…")
	if _, there := files.files["ribbon.js"]; !there || !p.ask.IsOpen(&ts.host) {
		t.Fatalf("the menu's row deleted the file (%v) or asked nothing (%v)", !there, p.ask.IsOpen(&ts.host))
	}
	press(t, ts.w, "Cancel")
	ts.toolsXSettle(t)
	if _, there := files.files["ribbon.js"]; !there || p.file != "ribbon.js" {
		t.Fatal("Cancel deleted the file")
	}
	ts.codeEdXOpen(t, "Delete ribbon.js…")
	press(t, ts.w, "Delete")
	ts.toolsXSettle(t)
	if _, there := files.files["ribbon.js"]; there || p.file != "" || !strings.Contains(p.code.Text(), "export default") {
		t.Errorf("after Delete the file is there %v and the editor has file %q", there, p.file)
	}
	if slices.Contains(p.files, "ribbon.js") {
		t.Errorf("the list still has it: %q", p.files)
	}
}

// With the keyboard in the editor a letter is text, not symbol search, and ⌘S saves the file, not the layout.
func TestKeysInTheEditorStayInTheEditor(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	updates := countUpdates(t, ts)
	ts.codeEdXType(t, "a")
	ts.w.Send(key.Event{Name: "A", State: key.Press}, key.Event{Name: "A", State: key.Release})
	ts.w.Frame()
	if ts.search.dialog.IsOpen(&ts.host) {
		t.Fatal("a letter typed in the editor opened symbol search")
	}
	if !strings.HasSuffix(p.code.Text(), "a") {
		t.Errorf("the letter isn't in the text: %q", p.code.Text()[len(p.code.Text())-10:])
	}
	ts.w.Press("S", codeEdXMod())
	ts.toolsXSettle(t)
	if n := len(files.saved()); n != 1 {
		t.Errorf("⌘S in the editor saved the file %d times", n)
	}
	if n := updates.Load(); n != 0 {
		t.Errorf("⌘S in the editor wrote the state %d times", n)
	}
	// Closing the panel stops listening for changes on disk.
	ts.closeOverlay()
	ts.w.Frame()
	ts.w.Frame()
	if files.stopped != 1 {
		t.Errorf("after the panel closed the editor stopped listening %d times", files.stopped)
	}
}

// Saving under the name of another indicator's file asks first, and Cancel leaves that file as it was: a new
// indicator named as one on disk, or the open file renamed to another's name.
func TestSavingOverAnotherIndicatorAsks(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	if p.file != "" {
		t.Fatalf("starts on file %q", p.file)
	}
	p.name.SetText("Ribbon")
	ts.w.Frame()
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if !p.ask.IsOpen(&ts.host) || p.ask.Title != "Replace ribbon.js?" {
		t.Fatalf("a new indicator saved as ribbon.js asks nothing (open %v, %q)", p.ask.IsOpen(&ts.host), p.ask.Title)
	}
	press(t, ts.w, "Cancel")
	ts.toolsXSettle(t)
	if got := files.files["ribbon.js"]; got != codeEdXRibbon || len(files.saved()) != 0 {
		t.Fatalf("Cancel wrote ribbon.js (%d saves):\n%s", len(files.saved()), got)
	}
	// The open file renamed to another's name.
	ts.codeEdXOpen(t, "zigzag.js")
	p.name.SetText("ribbon")
	ts.w.Frame()
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if !p.ask.IsOpen(&ts.host) {
		t.Fatal("zigzag.js saved as ribbon.js asks nothing")
	}
	press(t, ts.w, "Replace")
	ts.toolsXSettle(t)
	if got := files.files["ribbon.js"]; got != "export default { name: 'Zig' }\n" || p.file != "ribbon.js" {
		t.Errorf("after Replace the editor is on %q and ribbon.js is\n%s", p.file, got)
	}
	// Its own file saves without a question.
	ts.codeEdXType(t, "// mine\n")
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if p.ask.IsOpen(&ts.host) || !strings.HasSuffix(files.files["ribbon.js"], "// mine\n") {
		t.Errorf("saving the open file asked (%v) or didn't write", p.ask.IsOpen(&ts.host))
	}
}

// A change on disk while the editor's panel was closed is looked at when the panel opens again: a page hears
// it as IndicatorsChanged, and a desktop poll of another tab may have taken the folder's report of it.
func TestAChangeWhileThePanelWasClosedIsTaken(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	ts.closeOverlay()
	ts.toolsXSettle(t)
	if p.listening {
		t.Fatal("still listening with the panel closed")
	}
	files.mu.Lock()
	files.files["ribbon.js"] = "export default { name: 'Theirs' }\n"
	files.mu.Unlock()
	ts.IndicatorsChanged()
	ts.toolsXSettle(t)
	ts.openRailPage(editorID)
	ts.toolsXSettle(t)
	ts.toolsXSettle(t)
	if got := p.code.Text(); got != "export default { name: 'Theirs' }\n" || p.base != got {
		t.Errorf("after reopening the editor has\n%s", got)
	}
}

// A change told while a save is under way is looked at when the save ends: the folder reports a change once,
// so without that look the editor would keep its own text as the disk's and the next save would write over
// the other program's.
func TestAChangeDuringASaveIsLookedAtAfter(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	ts.codeEdXOpen(t, "ribbon.js")
	ts.codeEdXType(t, "// mine\n")
	const theirs = "export default { name: 'Theirs' }\n"
	files.mu.Lock()
	files.afterSave = func() { files.write("ribbon.js", theirs) }
	files.mu.Unlock()
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	ts.toolsXSettle(t)
	if got := p.code.Text(); got != theirs || p.base != theirs || p.code.Changed() {
		t.Errorf("after a change told during the save the editor has base %q, changed %v and\n%s", p.base, p.code.Changed(), got)
	}
}

// The server writes CommonJS's module.exports as export default. The file then differs from the editor's text
// only by that, and the change it tells of is the editor's own save: no reload, no question.
func TestTheServersRewriteIsNotAChangeOnDisk(t *testing.T) {
	ts, files := codeEdXShell(t)
	p := &ts.toolsOf().editor
	files.mu.Lock()
	files.asWritten = func(code string) string { return strings.Replace(code, "module.exports =", "export default", 1) }
	files.mu.Unlock()
	const mine = "module.exports = { name: 'Mine' }\n"
	p.code.SetText(mine)
	p.name.SetText("Mine")
	ts.w.Frame()
	press(t, ts.w, "Save")
	ts.toolsXSettle(t)
	if got := files.files["mine.js"]; got != "export default { name: 'Mine' }\n" {
		t.Fatalf("the fake wrote\n%s", got)
	}
	ts.codeEdXType(t, "// mine")
	files.write("mine.js", files.files["mine.js"]) // the save's own notice
	ts.toolsXSettle(t)
	if got := p.code.Text(); got != mine+"// mine" || p.ask.IsOpen(&ts.host) {
		t.Errorf("the save's own rewrite reloaded the file or asked (%v):\n%s", p.ask.IsOpen(&ts.host), got)
	}
	// A real change still counts.
	files.write("mine.js", "export default { name: 'Theirs' }\n")
	ts.toolsXSettle(t)
	if !p.ask.IsOpen(&ts.host) {
		t.Error("another program's change with edits in the editor asks nothing")
	}
}
