package clipimage

import (
	"io"
	"os"
	"strings"
	"testing"
)

// On macOS the image goes through a temporary file that AppleScript reads as PNG data, and the file is gone
// after. The test runs no osascript: the user's clipboard stays as it is.
func TestCopyAsksAppleScriptToReadTheFile(t *testing.T) {
	was := run
	t.Cleanup(func() { run = was })
	var script, path string
	var held []byte
	run = func(_ io.Reader, name string, args ...string) error {
		if name != "osascript" || len(args) != 2 || args[0] != "-e" {
			t.Errorf("ran %s %q", name, args)
			return nil
		}
		script = args[1]
		path = script[strings.Index(script, `"`)+1 : strings.LastIndex(script, `"`)]
		held, _ = os.ReadFile(path)
		return nil
	}
	data := testPNG(t)
	if err := Copy(data); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(script, "set the clipboard to (read (POSIX file ") || !strings.HasSuffix(script, "as «class PNGf»)") {
		t.Errorf("the script is %q", script)
	}
	if string(held) != string(data) {
		t.Error("the file didn't hold the PNG while the script ran")
	}
	if _, err := os.Stat(path); err == nil {
		t.Errorf("%s is still there", path)
	}
	if ok, _ := Available(); !ok {
		t.Error("macOS can't copy")
	}
	if err := Copy([]byte("nope")); err == nil {
		t.Error("what isn't a PNG was copied")
	}
}
