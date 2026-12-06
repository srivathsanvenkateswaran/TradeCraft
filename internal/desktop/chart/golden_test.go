//go:build golden

package chart

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"tradecraft/internal/desktop/chart/fixture"
	"tradecraft/internal/desktop/chart/scale"
	"tradecraft/internal/desktop/theme"
)

// The golden images are drawn by Mesa's software renderer on linux/amd64, in the image that
// build/golden/Dockerfile describes. Other GPUs and drivers antialias differently, so elsewhere
// TestGolden can only write pictures to look at (-golden-local).
var (
	update      = flag.Bool("update", false, "write the golden images instead of comparing with them")
	goldenLocal = flag.Bool("golden-local", false, "write the images to $GOLDEN_OUT on any platform and don't compare them")
	goldenTypes = flag.String("golden-types", "", "with -golden-local: comma-separated chart type IDs to draw instead of the committed cases")
)

const (
	goldenTol    = 2     // how far a channel may be off, of 255
	goldenMaxBad = 0.001 // the part of an image's pixels that may be off by more
	goldenDir    = "testdata/golden"
)

var goldenSize = image.Pt(1000, 600) // dp

// goldenCase is one golden image.
type goldenCase struct {
	Name     string // the file name without its extension
	Type     Type
	Theme    Theme
	Scale    float32
	Conv     scale.Conv // not applied until the chart has scale modes, and neither is Inverted
	Inverted bool
}

// goldenCases is each of types in both themes at 1× and 2×.
func goldenCases(types ...Type) []goldenCase {
	var cases []goldenCase
	for _, typ := range types {
		for _, th := range []struct {
			name  string
			theme Theme
		}{{"dark", Dark}, {"light", Light}} {
			for _, s := range []float32{1, 2} {
				cases = append(cases, goldenCase{
					Name: fmt.Sprintf("%s-%s-%gx", typ.ID(), th.name, s), Type: typ, Theme: th.theme, Scale: s,
				})
			}
		}
	}
	return cases
}

// goldenChart is a chart of the fixture as gc says. renderChart puts the crosshair on it.
func goldenChart(gc goldenCase) *Chart {
	bars, err := fixture.Load()
	if err != nil {
		panic(err)
	}
	c := New(shaper, gc.Theme)
	c.SetType(gc.Type)
	c.SetSeries(&Data{
		Symbol: fixture.Symbol, Tf: fixture.Tf, Provider: fixture.Provider,
		Bars: bars, Time: scale.TimeFormat{TimeVisible: true},
	})
	return c
}

// renderChart draws c at size dp and scale device pixels per dp. It lays the chart out once for
// the view and the plot's size, then again with the crosshair 60% across the plot and 40% down.
func renderChart(t *testing.T, c *Chart, size image.Point, scale float32) *image.RGBA {
	t.Helper()
	px := image.Pt(int(float32(size.X)*scale), int(float32(size.Y)*scale))
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Constraints: layout.Exact(px),
		Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
		Now:         time.Unix(0, 0),
	}
	c.Layout(gtx)
	if !c.lastOK {
		t.Fatal("the chart has nothing to draw")
	}
	plot := c.last.plot
	c.SetHover(f32.Pt(0.6*float32(plot.Dx()), 0.4*float32(plot.Dy())))
	ops.Reset()
	c.Layout(gtx)
	return renderOps(t, &ops, px)
}

// renderOps draws ops without a window on screen. size is in device pixels.
func renderOps(t *testing.T, ops *op.Ops, size image.Point) *image.RGBA {
	t.Helper()
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Release()
	if err := w.Frame(ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := w.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

// checkGolden compares got with the golden image of that name. If they don't match, or there is
// no golden image yet, the test fails and leaves <name>.actual.png in goldenOut, with
// <name>.diff.png if there was something to compare with.
func checkGolden(t *testing.T, name string, got *image.RGBA) {
	t.Helper()
	golden := filepath.Join(goldenDir, name+".png")
	if *goldenLocal {
		writePNG(t, filepath.Join(goldenOut(), name+".png"), got)
		return
	}
	if *update {
		writePNG(t, golden, got)
		return
	}
	actual := filepath.Join(goldenOut(), name+".actual.png")
	diffFile := filepath.Join(goldenOut(), name+".diff.png")
	for _, f := range []string{actual, diffFile} { // from an earlier run
		if err := os.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	want, err := readPNG(golden)
	if err != nil {
		writePNG(t, actual, got)
		t.Fatal(err)
	}
	bad, diff := diffImages(want, got, goldenTol)
	total := diff.Rect.Dx() * diff.Rect.Dy()
	t.Logf("%d of %d pixels differ by more than %d", bad, total, goldenTol)
	if want.Rect != got.Rect || float64(bad) > goldenMaxBad*float64(total) {
		writePNG(t, actual, got)
		writePNG(t, diffFile, diff)
		t.Errorf("%s (%v) doesn't match its golden image (%v)", name, got.Rect.Size(), want.Rect.Size())
	}
}

// goldenOut is where images that aren't golden go: $GOLDEN_OUT, an absolute path, or
// build/golden/out in the repository.
func goldenOut() string {
	if dir := os.Getenv("GOLDEN_OUT"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", "..", "build", "golden", "out")
}

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(png.Encode(f, img), f.Close()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", path)
}

func readPNG(path string) (*image.RGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Rect, img, rgba.Rect.Min, draw.Src)
	return rgba, nil
}

func TestGolden(t *testing.T) {
	cases := goldenCases(Candles)
	if *goldenTypes != "" {
		if !*goldenLocal {
			t.Fatal("-golden-types only works with -golden-local")
		}
		var types []Type
		for _, id := range strings.Split(*goldenTypes, ",") {
			typ, ok := ParseType(id)
			if !ok {
				t.Fatalf("-golden-types: there is no chart type %q", id)
			}
			types = append(types, typ)
		}
		cases = goldenCases(types...)
	}
	if platform := runtime.GOOS + "/" + runtime.GOARCH; platform != "linux/amd64" && !*goldenLocal {
		if *update {
			t.Fatalf("golden images come from linux/amd64, not %s: use build/golden/run.sh -update", platform)
		}
		t.Skipf("golden images are for linux/amd64, not %s: use build/golden/run.sh, or -golden-local to look at the images", platform)
	}
	for _, gc := range cases {
		t.Run(gc.Name, func(t *testing.T) {
			checkGolden(t, gc.Name, renderChart(t, goldenChart(gc), goldenSize, gc.Scale))
		})
	}
}

// TestHeadlessSmoke is whether this machine can draw without a window at all.
func TestHeadlessSmoke(t *testing.T) {
	size := image.Pt(64, 64)
	var ops op.Ops
	paint.FillShape(&ops, theme.Hex("#2962ff"), clip.Rect{Max: size}.Op())
	img := renderOps(t, &ops, size)
	want := color.RGBA{0x29, 0x62, 0xff, 0xff}
	for y := range size.Y {
		for x := range size.X {
			if got := img.RGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) is %v, want %v", x, y, got, want)
			}
		}
	}
}
