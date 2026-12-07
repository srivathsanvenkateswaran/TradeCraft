//go:build golden

package goldentest

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"gioui.org/gpu/headless"
	"gioui.org/op"
)

// The golden images are drawn by Mesa's software renderer on linux/amd64, in the image that
// build/golden/Dockerfile describes. Other GPUs and drivers antialias differently, so elsewhere
// a test can only write pictures to look at (-golden-local).
var (
	update = flag.Bool("update", false, "write the golden images instead of comparing with them")
	local  = flag.Bool("golden-local", false, "write the images to $GOLDEN_OUT on any platform and don't compare them")
)

// Local is whether the images are only written to be looked at (-golden-local).
func Local() bool { return *local }

// Comparing is whether Check compares the images, instead of writing them.
func Comparing() bool { return !*local && !*update }

// Require skips the test if this platform's images can't be compared with golden ones, and fails it if
// it can't do what the flags say. Check calls it. A test that draws a lot calls it first, so as not to
// draw for nothing.
func Require(t *testing.T) {
	t.Helper()
	if *local && *update {
		t.Fatal("-update doesn't work with -golden-local, which never writes golden images")
	}
	if platform := runtime.GOOS + "/" + runtime.GOARCH; platform != "linux/amd64" && !*local {
		if *update {
			t.Fatalf("golden images come from linux/amd64, not %s: use build/golden/run.sh -update", platform)
		}
		t.Skipf("golden images are for linux/amd64, not %s: use build/golden/run.sh, or -golden-local to look at the images", platform)
	}
}

// Render draws ops without a window on screen. size is in device pixels.
func Render(t *testing.T, ops *op.Ops, size image.Point) *image.RGBA {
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

// Check compares got with the golden image <name>.png in dir, the package's testdata/golden. If they
// don't match, or there is no golden image yet, the test fails and leaves <name>.actual.png in the
// package's folder of build/golden/out, with <name>.diff.png if there was something to compare with.
func Check(t *testing.T, dir, name string, got *image.RGBA) {
	t.Helper()
	check(t, dir, name, name, got)
}

// CheckDrawn is Check for an image that is drawn in more than one way, all of which have to match the same
// golden image. drawn names the way: the files are <name>.<drawn>.actual.png and <name>.<drawn>.diff.png.
func CheckDrawn(t *testing.T, dir, name, drawn string, got *image.RGBA) {
	t.Helper()
	check(t, dir, name, name+"."+drawn, got)
}

// check compares got with the golden image name. The files it leaves start with out.
func check(t *testing.T, dir, name, out string, got *image.RGBA) {
	t.Helper()
	Require(t)
	golden := filepath.Join(dir, name+".png")
	if *local {
		writePNG(t, filepath.Join(outDir(t), name+".png"), got)
		return
	}
	if *update {
		writePNG(t, golden, got)
		return
	}
	actual := filepath.Join(outDir(t), out+".actual.png")
	diffFile := filepath.Join(outDir(t), out+".diff.png")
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
	m := matchGolden(want, got)
	t.Logf("%d of %d pixels differ by more than %d, at most %d in a tile by more than %d", m.bad, m.total, goldenTol, m.tile, goldenTileTol)
	if !m.ok {
		writePNG(t, actual, got)
		writePNG(t, diffFile, m.diff)
		t.Errorf("%s (%v) doesn't match its golden image (%v)", name, got.Rect.Size(), want.Rect.Size())
	}
}

// outDir is where this package's images that aren't golden go: the folder with the package's name in
// $GOLDEN_OUT, an absolute path, or in the repository's build/golden/out.
func outDir(t *testing.T) string {
	t.Helper()
	pkg, err := os.Getwd() // go test runs a package's tests in its folder
	if err != nil {
		t.Fatal(err)
	}
	out := os.Getenv("GOLDEN_OUT")
	if out == "" {
		root := pkg
		for {
			if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
				break
			}
			if filepath.Dir(root) == root {
				t.Fatalf("there is no go.mod above %s", pkg)
			}
			root = filepath.Dir(root)
		}
		out = filepath.Join(root, "build", "golden", "out")
	}
	return filepath.Join(out, filepath.Base(pkg))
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
