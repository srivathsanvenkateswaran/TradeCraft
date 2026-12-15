package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const committed = "../release/icons"

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return img
}

// The committed files are what the program makes now. PNGs are compared by pixel, since the encoder's bytes
// are Go's to change; the ico and the svg, which the program writes itself, byte for byte.
func TestIconsAreCurrent(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir); err != nil {
		t.Fatal(err)
	}
	if err := compare(dir, committed); err != nil {
		t.Fatalf("%v (run: go run ./build/icons)", err)
	}
	// A file the program no longer makes must not stay behind.
	if err := compare(committed, dir); err != nil {
		t.Fatalf("%v (delete it)", err)
	}
}

func TestTheTileColour(t *testing.T) {
	img := readPNG(t, filepath.Join(committed, "tradecraft-256.png"))
	got := color.NRGBAModel.Convert(img.At(4, 128)).(color.NRGBA)
	if got != TileColour {
		t.Fatalf("the tile's pixel is %v, want %v", got, TileColour)
	}
	if TileColour != (color.NRGBA{0x29, 0x62, 0xff, 0xff}) {
		t.Fatalf("the tile colour is %v, want #2962ff until the owner decides", TileColour)
	}
}

func TestTheMarkIsWhite(t *testing.T) {
	img := readPNG(t, filepath.Join(committed, "tradecraft-256.png"))
	white := color.NRGBA{255, 255, 255, 255}
	// The viewBox is 32 wide and the icon 256, so a unit is 8 pixels.
	for name, pt := range map[string]image.Point{
		"crossbar": {16 * 8, 8 * 8},
		"stem":     {16 * 8, 25 * 8},
		"body":     {16 * 8, 18 * 8},
	} {
		if got := color.NRGBAModel.Convert(img.At(pt.X, pt.Y)); got != white {
			t.Errorf("%s at %v is %v, want white", name, pt, got)
		}
	}
	// Beside the stem, between the crossbar and the body, is the tile.
	if got := color.NRGBAModel.Convert(img.At(10*8, 12*8)); got != TileColour {
		t.Errorf("beside the stem is %v, want the tile colour", got)
	}
}

func TestMacIconSitsOnTheGrid(t *testing.T) {
	img := readPNG(t, filepath.Join(committed, "macos-1024.png"))
	if img.Bounds().Dx() != 1024 || img.Bounds().Dy() != 1024 {
		t.Fatalf("size %v", img.Bounds())
	}
	for y := 0; y < 100; y++ {
		for x := 0; x < 1024; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				t.Fatalf("row %d is not transparent at x=%d", y, x)
			}
		}
	}
	if _, _, _, a := img.At(512, 100).RGBA(); a != 0xffff {
		t.Errorf("the tile does not start at row 100")
	}
	if _, _, _, a := img.At(512, 923).RGBA(); a != 0xffff {
		t.Errorf("the tile does not reach row 923")
	}
	if _, _, _, a := img.At(512, 924).RGBA(); a != 0 {
		t.Errorf("the tile goes past row 923")
	}
	// Elsewhere the tile fills the canvas.
	if _, _, _, a := readPNG(t, filepath.Join(committed, "tradecraft-1024.png")).At(512, 0).RGBA(); a != 0xffff {
		t.Errorf("the plain icon does not fill its canvas")
	}
}

func TestTheIcoHoldsSixSizes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(committed, "tradecraft.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(raw[0:]) != 0 || binary.LittleEndian.Uint16(raw[2:]) != 1 {
		t.Fatal("not an icon header")
	}
	n := int(binary.LittleEndian.Uint16(raw[4:]))
	var sizes []int
	for i := 0; i < n; i++ {
		e := raw[6+16*i:]
		w := int(e[0])
		if w == 0 {
			w = 256
		}
		size, off := int(binary.LittleEndian.Uint32(e[8:])), int(binary.LittleEndian.Uint32(e[12:]))
		img, err := png.Decode(bytes.NewReader(raw[off : off+size]))
		if err != nil {
			t.Fatalf("entry %d is not a PNG: %v", i, err)
		}
		if img.Bounds().Dx() != w || img.Bounds().Dy() != w {
			t.Errorf("entry %d says %d but holds %v", i, w, img.Bounds())
		}
		sizes = append(sizes, w)
	}
	want := []int{16, 24, 32, 48, 64, 256}
	if len(sizes) != len(want) {
		t.Fatalf("sizes %v, want %v", sizes, want)
	}
	for i := range want {
		if sizes[i] != want[i] {
			t.Fatalf("sizes %v, want %v", sizes, want)
		}
	}
}

// The svg holds the shapes of docs/BRAND.md's code block, in the same order and with the same numbers.
func TestTheSVGIsBrandsMark(t *testing.T) {
	brand, err := os.ReadFile("../../docs/BRAND.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)```svg\n(.*?)```").FindSubmatch(brand)
	if m == nil {
		t.Fatal("BRAND.md has no svg block")
	}
	svg, err := os.ReadFile(filepath.Join(committed, "tradecraft.svg"))
	if err != nil {
		t.Fatal(err)
	}
	shapes := func(s string) []string {
		return regexp.MustCompile(`<rect[^>]*>`).FindAllString(strings.Join(strings.Fields(s), " "), -1)
	}
	want, got := shapes(string(m[1])), shapes(string(svg))
	if len(want) != 4 || strings.Join(want, "\n") != strings.Join(got, "\n") {
		t.Fatalf("the svg's shapes\n%s\nare not BRAND.md's\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheIconsetHasEveryNameMacWants(t *testing.T) {
	for _, n := range []string{"icon_16x16.png", "icon_16x16@2x.png", "icon_32x32.png", "icon_32x32@2x.png",
		"icon_128x128.png", "icon_128x128@2x.png", "icon_256x256.png", "icon_256x256@2x.png",
		"icon_512x512.png", "icon_512x512@2x.png"} {
		img := readPNG(t, filepath.Join(committed, "TradeCraft.iconset", n))
		var px int
		m := regexp.MustCompile(`icon_(\d+)x\d+(@2x)?`).FindStringSubmatch(n)
		px, _ = strconv.Atoi(m[1])
		if m[2] != "" {
			px *= 2
		}
		if img.Bounds().Dx() != px {
			t.Errorf("%s is %d wide, want %d", n, img.Bounds().Dx(), px)
		}
	}
}
