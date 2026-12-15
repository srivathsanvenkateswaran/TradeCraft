// Command icons draws TradeCraft's mark (docs/BRAND.md: a white T whose stem is a candlestick, on a rounded
// tile) at every size the packages need and writes the files into build/release/icons:
//
//	tradecraft-<n>.png       the tile fills the canvas (Windows, Linux, the web)
//	macos-1024.png           the tile on Apple's icon grid: 824 of 1,024 pixels, centred
//	TradeCraft.iconset/      the macOS sizes, for `iconutil -c icns` at build time
//	tradecraft.ico           16, 24, 32, 48, 64 and 256, PNG-encoded
//	tradecraft.svg           BRAND.md's mark
//
//	go run ./build/icons          # rewrite the files
//	go run ./build/icons -check   # fail when the committed files are not what this makes
//
// Each size is drawn from the geometry, not scaled from another size, so the small ones stay sharp.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/image/vector"
)

// TileColour is the tile's colour, #2962ff (TradingView blue, the app's accent) until the owner decides the
// logo's colour. The page and the launcher request read the same value.
var TileColour = color.NRGBA{0x29, 0x62, 0xff, 0xff}

const brandSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
  <rect width="32" height="32" rx="7" fill="#2962ff" />
  <g fill="#fff">
    <rect x="6" y="6" width="20" height="4.5" rx="1.5" />
    <rect x="15" y="9" width="2" height="18" rx="1" />
    <rect x="12" y="14" width="8" height="8" rx="1.5" />
  </g>
</svg>
`

// rect is a rounded rectangle in the mark's 32-unit viewBox.
type rect struct{ x, y, w, h, r float64 }

var (
	tile  = rect{0, 0, 32, 32, 7}
	glyph = []rect{
		{6, 6, 20, 4.5, 1.5}, // crossbar
		{15, 9, 2, 18, 1},    // wick, the T's stem
		{12, 14, 8, 8, 1.5},  // body
	}
)

// render draws the mark on a canvas of size pixels. The tile covers the canvas, or on a Mac's grid the
// middle 80.5 percent of it (824 of 1,024).
func render(size int, macGrid bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := float64(size) / 32
	offset := 0.0
	if macGrid {
		scale = float64(size) * 824 / 1024 / 32
		offset = float64(size) * 100 / 1024
	}
	fill(img, tile, scale, offset, TileColour)
	for _, g := range glyph {
		fill(img, g, scale, offset, color.NRGBA{255, 255, 255, 255})
	}
	return img
}

// fill composites the rounded rectangle, anti-aliased, over img in colour c.
func fill(img *image.NRGBA, r rect, scale, offset float64, c color.NRGBA) {
	b := img.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	x0, y0 := offset+r.x*scale, offset+r.y*scale
	x1, y1 := x0+r.w*scale, y0+r.h*scale
	rad := r.r * scale
	const k = 0.5522847498 // a quarter circle as a cubic curve
	move := func(x, y float64) { z.MoveTo(float32(x), float32(y)) }
	line := func(x, y float64) { z.LineTo(float32(x), float32(y)) }
	cube := func(ax, ay, bx, by, cx, cy float64) {
		z.CubeTo(float32(ax), float32(ay), float32(bx), float32(by), float32(cx), float32(cy))
	}
	move(x0+rad, y0)
	line(x1-rad, y0)
	cube(x1-rad+rad*k, y0, x1, y0+rad-rad*k, x1, y0+rad)
	line(x1, y1-rad)
	cube(x1, y1-rad+rad*k, x1-rad+rad*k, y1, x1-rad, y1)
	line(x0+rad, y1)
	cube(x0+rad-rad*k, y1, x0, y1-rad+rad*k, x0, y1-rad)
	line(x0, y0+rad)
	cube(x0, y0+rad-rad*k, x0+rad-rad*k, y0, x0+rad, y0)
	z.ClosePath()
	z.Draw(img, b, image.NewUniform(c), image.Point{})
}

func encode(img image.Image) []byte {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		panic(err) // an image in memory always encodes
	}
	return buf.Bytes()
}

var plainSizes = []int{16, 24, 32, 48, 64, 128, 256, 512, 1024}
var icoSizes = []int{16, 24, 32, 48, 64, 256}

// iconset is Apple's names and the pixels each needs.
var iconset = []struct {
	name string
	px   int
}{
	{"icon_16x16.png", 16}, {"icon_16x16@2x.png", 32},
	{"icon_32x32.png", 32}, {"icon_32x32@2x.png", 64},
	{"icon_128x128.png", 128}, {"icon_128x128@2x.png", 256},
	{"icon_256x256.png", 256}, {"icon_256x256@2x.png", 512},
	{"icon_512x512.png", 512}, {"icon_512x512@2x.png", 1024},
}

// ico packs PNG-encoded images, smallest first. A width of 256 is stored as 0.
func ico(sizes []int) []byte {
	var head, body bytes.Buffer
	binary.Write(&head, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))})
	offset := 6 + 16*len(sizes)
	for _, s := range sizes {
		data := encode(render(s, false))
		w := byte(s)
		if s >= 256 {
			w = 0
		}
		head.Write([]byte{w, w, 0, 0})
		binary.Write(&head, binary.LittleEndian, [2]uint16{1, 32})
		binary.Write(&head, binary.LittleEndian, [2]uint32{uint32(len(data)), uint32(offset)})
		body.Write(data)
		offset += len(data)
	}
	return append(head.Bytes(), body.Bytes()...)
}

// generate writes every file into dir.
func generate(dir string) error {
	write := func(name string, data []byte) error {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return os.WriteFile(path, data, 0o644)
	}
	for _, s := range plainSizes {
		if err := write("tradecraft-"+strconv.Itoa(s)+".png", encode(render(s, false))); err != nil {
			return err
		}
	}
	if err := write("macos-1024.png", encode(render(1024, true))); err != nil {
		return err
	}
	for _, i := range iconset {
		if err := write(filepath.Join("TradeCraft.iconset", i.name), encode(render(i.px, true))); err != nil {
			return err
		}
	}
	if err := write("tradecraft.ico", ico(icoSizes)); err != nil {
		return err
	}
	return write("tradecraft.svg", []byte(brandSVG))
}

// compare says whether every file under want is under have with the same content: PNGs by pixel, the rest
// byte for byte.
func compare(want, have string) error {
	return filepath.Walk(want, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(want, path)
		a, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(filepath.Join(have, rel))
		if err != nil {
			return fmt.Errorf("%s is missing from %s", rel, have)
		}
		if filepath.Ext(rel) != ".png" {
			if !bytes.Equal(a, b) {
				return fmt.Errorf("%s differs", rel)
			}
			return nil
		}
		ia, err1 := png.Decode(bytes.NewReader(a))
		ib, err2 := png.Decode(bytes.NewReader(b))
		if err1 != nil || err2 != nil {
			return fmt.Errorf("%s is not a PNG", rel)
		}
		if !samePixels(ia, ib) {
			return fmt.Errorf("%s has other pixels", rel)
		}
		return nil
	})
}

func samePixels(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	ra, rb := image.NewNRGBA(a.Bounds()), image.NewNRGBA(b.Bounds())
	draw.Draw(ra, ra.Bounds(), a, a.Bounds().Min, draw.Src)
	draw.Draw(rb, rb.Bounds(), b, b.Bounds().Min, draw.Src)
	return bytes.Equal(ra.Pix, rb.Pix)
}

func main() {
	check := flag.Bool("check", false, "fail when the committed files are not what this makes")
	out := flag.String("out", "build/release/icons", "the folder to write, or to check")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "icons takes only -check and -out")
		os.Exit(2)
	}
	dir := *out
	if *check {
		tmp, err := os.MkdirTemp("", "icons-")
		if err != nil {
			fmt.Fprintln(os.Stderr, "icons:", err)
			os.Exit(1)
		}
		defer os.RemoveAll(tmp)
		dir = tmp
	}
	if err := generate(dir); err != nil {
		fmt.Fprintln(os.Stderr, "icons:", err)
		os.Exit(1)
	}
	if *check {
		if err := compare(dir, *out); err != nil {
			fmt.Fprintln(os.Stderr, "icons:", err, "(run: go run ./build/icons)")
			os.Exit(1)
		}
		if err := compare(*out, dir); err != nil {
			fmt.Fprintln(os.Stderr, "icons:", err, "(delete it)")
			os.Exit(1)
		}
	}
}
