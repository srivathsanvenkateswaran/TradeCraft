package shell

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/op"

	"tradecraft/internal/desktop/kit"
)

// snapXImages is the binary's part of a snapshot: it "draws" a blank image of the size asked for, and keeps
// what was copied.
type snapXImages struct {
	mu      sync.Mutex
	renders []image.Point
	rects   []image.Rectangle
	ops     []*op.Ops
	copied  [][]byte
	hint    string // why it can't copy, "" when it can
	err     error
}

func (f *snapXImages) Render(ops *op.Ops, size image.Point, rect image.Rectangle, done func([]byte, error)) {
	f.mu.Lock()
	f.renders, f.rects, f.ops = append(f.renders, size), append(f.rects, rect), append(f.ops, ops)
	err := f.err
	f.mu.Unlock()
	if err != nil {
		done(nil, err)
		return
	}
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rectangle{Max: size}))
	go done(b.Bytes(), nil)
}

func (f *snapXImages) Copy(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copied = append(f.copied, data)
	return nil
}

func (f *snapXImages) CanCopy() (bool, string) { return f.hint == "", f.hint }

// snapXShell is a shell on stateJSON with the snapshot's parts wired, at scale px per dp.
func snapXShell(t *testing.T, stateJSON string, scale float32) (*testShell, *snapXImages, *fakeFiles) {
	t.Helper()
	img, files := &snapXImages{}, &fakeFiles{}
	size := image.Pt(int(1280*scale), int(800*scale))
	ts := openTestShellWith(t, stateJSON, &memPrefs{}, size, scale, func(_ *fakeData, c *Config) { c.Images, c.Files = img, files })
	waitForAll(t, ts)
	return ts, img, files
}

// The header has "Take a snapshot" right of Settings, 38 dp wide (measurements 2).
func TestTheSnapshotButton(t *testing.T) {
	ts, _, _ := snapXShell(t, drawingsState(), 1)
	b := button(t, ts.w, snapshotName)
	settings := button(t, ts.w, settingsName)
	if b.Dx() != 38 || b.Dy() != 38 || b.Min.X != settings.Max.X {
		t.Errorf("the button is at %v, Settings at %v: want 38 × 38 right of Settings", b, settings)
	}
	bare := openTestShell(t, "", &memPrefs{}, image.Pt(1280, 800), 1)
	if _, ok := bare.w.FindButton(snapshotName); ok {
		t.Error("a shell that can't draw an image has the button")
	}
}

// The button's menu is headed "Chart snapshot" and has Download image ⌥⌘S and Copy image ⇧⌘S (32.14).
func TestTheSnapshotMenu(t *testing.T) {
	ts, _, _ := snapXShell(t, drawingsState(), 1)
	press(t, ts.w, snapshotName)
	ts.w.Frame()
	m := &ts.toolsOf().snap.menu
	if !m.IsOpen(&ts.host) || len(m.Items) != 3 {
		t.Fatalf("the menu is open %v with %q", m.IsOpen(&ts.host), labelsOf(m.Items))
	}
	if m.Items[0].Header != "Chart snapshot" || m.Items[1].Label != "Download image" || m.Items[2].Label != "Copy image" {
		t.Errorf("the rows are %+v", m.Items)
	}
	if got := m.Items[1].Keys.Label("darwin"); got != "⌘⌥S" {
		t.Errorf("Download image's keys print %q", got)
	}
	if got := m.Items[2].Keys.Label("darwin"); got != "⌘⇧S" {
		t.Errorf("Copy image's keys print %q", got)
	}
	if m.Items[2].Disabled {
		t.Error("Copy image is disabled on a system that can copy")
	}
}

// Download image saves a PNG of the chart area, as large as the area is in the window's pixels, under the
// symbol and the time, and a toast names where it went.
func TestDownloadWritesAPNG(t *testing.T) {
	ts, img, files := snapXShell(t, drawingsState(), 2)
	press(t, ts.w, snapshotName)
	ts.w.Frame()
	clickText(t, ts, "Download image")
	ts.toolsXSettle(t)
	name, data := files.last()
	if !regexp.MustCompile(`^BTCUSDT_\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2}\.png$`).MatchString(name) {
		t.Fatalf("the file is called %q", name)
	}
	got, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	area := ts.regions.chart
	if got.Bounds().Size() != area.Size() || area.Dx() < 1500 {
		t.Errorf("the image is %v, the chart area %v at 2 px per dp", got.Bounds().Size(), area.Size())
	}
	if len(img.renders) != 1 || img.rects[0] != area || img.ops[0] == nil {
		t.Errorf("the binary drew %v of %v", img.renders, img.rects)
	}
	if !ts.saw("Downloads/" + name) {
		t.Error("no toast names the file")
	}
	// ⌥⌘S does the same.
	ts.w.Press("S", key.ModShortcut|key.ModAlt)
	ts.toolsXSettle(t)
	if len(files.names) != 2 {
		t.Errorf("after ⌥⌘S %d files were saved", len(files.names))
	}
	// An image that can't be drawn says why, and saves nothing.
	ts.w.Advance(time.Minute)                                       // the toasts so far have gone
	ts.w.Send(key.Event{Name: key.NameCommand, State: key.Release}) // ⌘ goes up between the two presses
	img.err = errors.New("no renderer")
	ts.w.Press("S", key.ModShortcut|key.ModAlt)
	ts.toolsXSettle(t)
	if len(files.names) != 2 || !ts.saw("no renderer") {
		t.Errorf("a failed image saved %d files, and the window says %v", len(files.names), ts.w.Texts())
	}
}

// A grid is one image of all its charts; with one maximized, of that chart.
func TestAGridIsOneImage(t *testing.T) {
	ts, img, files := snapXShell(t, fourCharts, 1)
	ts.takeSnapshot(false)
	ts.toolsXSettle(t)
	if len(img.renders) != 1 || img.renders[0] != ts.regions.chart.Size() || len(files.names) != 1 {
		t.Fatalf("the grid's snapshot drew %v, the chart area is %v, %d files", img.renders, ts.regions.chart.Size(), len(files.names))
	}
	if ts.slots[0].rect.Dx() >= ts.regions.chart.Dx() {
		t.Fatal("the grid's first chart is as wide as the area")
	}
	ts.toggleMaximize(ts.cur())
	ts.w.Frame()
	ts.takeSnapshot(false)
	ts.toolsXSettle(t)
	if len(img.renders) != 2 || img.renders[1] != ts.cur().rect.Size() || img.rects[1] != ts.cur().rect {
		t.Errorf("with a chart maximized the snapshot is %v of %v, the chart is at %v", img.renders, img.rects, ts.cur().rect)
	}
}

// Copy image puts the PNG on the clipboard, by the binary's way, and says so.
func TestCopyImage(t *testing.T) {
	ts, img, files := snapXShell(t, drawingsState(), 1)
	ts.w.Press("S", key.ModShortcut|key.ModShift)
	ts.toolsXSettle(t)
	if len(img.copied) != 1 || len(files.names) != 0 {
		t.Fatalf("⇧⌘S copied %d images and saved %d files", len(img.copied), len(files.names))
	}
	if _, err := png.Decode(bytes.NewReader(img.copied[0])); err != nil {
		t.Errorf("what was copied isn't a PNG: %v", err)
	}
	if !ts.saw("copied") {
		t.Error("no toast says that the image was copied")
	}
}

// On a Linux without wl-copy or xclip the row is there, greyed, with a hint that names them; the key says
// the same and copies nothing.
func TestCopyImageWithoutAClipboardTool(t *testing.T) {
	ts, img, _ := snapXShell(t, drawingsState(), 1)
	img.hint = "Copying an image needs wl-copy or xclip, and neither is installed."
	press(t, ts.w, snapshotName)
	ts.w.Frame()
	m := &ts.toolsOf().snap.menu
	i := slices.IndexFunc(m.Items, func(it kit.MenuItem) bool { return it.Label == "Copy image" })
	if i < 0 || !m.Items[i].Disabled || !strings.Contains(m.Items[i].Tip.Name, "wl-copy") || !strings.Contains(m.Items[i].Tip.Name, "xclip") {
		t.Fatalf("the row is %+v", m.Items)
	}
	m.Close(&ts.host)
	ts.w.Frame()
	ts.w.Press("S", key.ModShortcut|key.ModShift)
	ts.toolsXSettle(t)
	if len(img.copied) != 0 || len(img.renders) != 0 || !ts.saw("wl-copy") {
		t.Errorf("the key copied %d images and drew %d", len(img.copied), len(img.renders))
	}
}

// Taking the picture lays the charts out once more, without the pointer: it builds no chart body again, and
// the chart's own crosshair is where it was in the frames after.
func TestASnapshotLeavesTheChartAsItWas(t *testing.T) {
	ts, img, _ := snapXShell(t, drawingsState(), 1)
	ts.w.Move(ts.inChart(0.4, 0.4))
	ts.w.Frame()
	ts.w.Frame()
	at, _, ok := ts.chart.CrosshairAt()
	if !ok {
		t.Fatal("the chart has no crosshair under the pointer")
	}
	builds := ts.chart.BodyBuilds()
	ts.takeSnapshot(false)
	ts.toolsXSettle(t)
	if len(img.renders) != 1 {
		t.Fatalf("%d pictures were drawn", len(img.renders))
	}
	if got := ts.chart.BodyBuilds() - builds; got != 0 {
		t.Errorf("the snapshot built the chart's body %d times", got)
	}
	if now, _, ok := ts.chart.CrosshairAt(); !ok || now != at {
		t.Errorf("after the snapshot the crosshair is at %d (%v), before at %d", now, ok, at)
	}
}
