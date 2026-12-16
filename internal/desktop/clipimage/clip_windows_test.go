package clipimage

import (
	"strings"
	"testing"
)

// The image goes to the Win32 clipboard as a bitmap and as PNG. A session without a clipboard (a service)
// can't open one: the test is skipped there.
func TestCopyToTheWin32Clipboard(t *testing.T) {
	if err := Copy(testPNG(t)); err != nil {
		if strings.HasPrefix(err.Error(), "OpenClipboard") {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	if b := dib(mustDecode(t)); len(b) != 40+4*3*2 || b[0] != 40 || b[4] != 3 || b[8] != 2 || b[14] != 32 {
		t.Errorf("the bitmap's head is %v", b[:40])
	}
}
