package shell_test

import (
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/desktop/shell"
	"tradecraft/internal/webclient"
)

// The page hears keys that Gio doesn't, and sends on those it knows (webclient.Forward). A shortcut that the shell
// reads in a page and Forward leaves out does nothing there, and the browser does its own thing: ⌘S, "." and ⌥↵
// were such keys until stage 3's end.
func TestThePageSendsEveryShortcutOfTheShell(t *testing.T) {
	names := map[string]webclient.Key{
		string(key.NameReturn): {Key: "Enter", Code: "Enter"}, string(key.NameTab): {Key: "Tab", Code: "Tab"},
		string(key.NameDownArrow): {Key: "ArrowDown", Code: "ArrowDown"}, string(key.NameRightArrow): {Key: "ArrowRight", Code: "ArrowRight"},
		"/": {Key: "/", Code: "Slash"}, ".": {Key: ".", Code: "Period"},
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		keys := shell.PageShortcuts(t, goos)
		if len(keys) < 20 {
			t.Fatalf("%s: the shell has %d shortcuts", goos, len(keys))
		}
		for _, k := range keys {
			in, ok := names[k.Key]
			if !ok && len(k.Key) == 1 && 'A' <= k.Key[0] && k.Key[0] <= 'Z' {
				in, ok = webclient.Key{Key: string(k.Key[0] - 'A' + 'a'), Code: "Key" + k.Key}, true
			}
			if !ok {
				t.Fatalf("%s: the test doesn't know the browser's name of %q", goos, k.Key)
			}
			in.Mac = goos == "darwin"
			in.Alt, in.Ctrl = k.Mods.Contain(key.ModAlt), k.Mods.Contain(key.ModCtrl)
			in.Shift, in.Meta = k.Mods.Contain(key.ModShift), k.Mods.Contain(key.ModCommand)
			if name, forward, cancel := webclient.Forward(in); !forward || !cancel || webclient.ForwardShift(name, in.Shift) != in.Shift {
				t.Errorf("%s: the shell reads %v+%s, and the page has %q, sent %v, cancelled %v", goos, k.Mods, k.Key, name, forward, cancel)
			}
		}
	}
}
