package clipimage

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeTools has the tools named as installed, and records what was run with what input.
func fakeTools(t *testing.T, installed ...string) *[]string {
	t.Helper()
	wasLook, wasRun := lookPath, run
	t.Cleanup(func() { lookPath, run = wasLook, wasRun })
	lookPath = func(name string) (string, error) {
		for _, n := range installed {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	var ran []string
	run = func(stdin io.Reader, name string, args ...string) error {
		b, _ := io.ReadAll(stdin)
		ran = append(ran, name+" "+strings.Join(args, " ")+" <"+string(b[1:4]))
		return nil
	}
	return &ran
}

// Without wl-copy and xclip nothing can be copied, and the hint names both; with one of them the image goes
// to it, wl-copy in a Wayland session.
func TestCopyImageWithoutAClipboardTool(t *testing.T) {
	ran := fakeTools(t)
	if ok, hint := Available(); ok || !strings.Contains(hint, "wl-copy") || !strings.Contains(hint, "xclip") {
		t.Fatalf("with no tool Available is %v, %q", ok, hint)
	}
	if err := Copy(testPNG(t)); err == nil || len(*ran) != 0 {
		t.Fatalf("with no tool Copy gave %v and ran %v", err, *ran)
	}

	ran = fakeTools(t, "xclip")
	if ok, _ := Available(); !ok {
		t.Fatal("with xclip nothing is available")
	}
	if err := Copy(testPNG(t)); err != nil || len(*ran) != 1 || (*ran)[0] != "xclip -selection clipboard -t image/png -i <PNG" {
		t.Fatalf("with xclip Copy gave %v and ran %v", err, *ran)
	}

	ran = fakeTools(t, "xclip", "wl-copy")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	if err := Copy(testPNG(t)); err != nil || len(*ran) != 1 || (*ran)[0] != "wl-copy --type image/png <PNG" {
		t.Fatalf("in a Wayland session Copy gave %v and ran %v", err, *ran)
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	if err := Copy(testPNG(t)); err != nil || len(*ran) != 2 || !strings.HasPrefix((*ran)[1], "xclip ") {
		t.Fatalf("in an X11 session Copy gave %v and ran %v", err, *ran)
	}
	if err := Copy([]byte("not a png")); err == nil || len(*ran) != 2 {
		t.Errorf("what isn't a PNG gave %v and ran %v", err, *ran)
	}
}
