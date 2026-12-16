package clipimage

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// What isn't a PNG is refused before any program is run.
func TestCopyRefusesWhatIsntAPNG(t *testing.T) {
	if !isPNG(testPNG(t)) || isPNG([]byte("GIF89a")) || isPNG(nil) {
		t.Fatal("isPNG doesn't know a PNG")
	}
}

func mustDecode(t *testing.T) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(testPNG(t)))
	if err != nil {
		t.Fatal(err)
	}
	return img
}
