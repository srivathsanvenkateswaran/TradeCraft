package autostart

import (
	"os"
	"strings"
	"testing"
)

// The formats are made of nothing that depends on the system, so these run on every one.

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestThePlistMatchesItsFixture(t *testing.T) {
	got := plist("/Users/me/Trade Craft/tradecraft-desktop")
	if want := fixture(t, "launchagent.plist"); string(got) != string(want) {
		t.Errorf("the plist is\n%s\nwanted\n%s", got, want)
	}
	label, exe, err := plistProgram(got)
	if err != nil || label != ID || exe != "/Users/me/Trade Craft/tradecraft-desktop" {
		t.Errorf("read back: %q %q %v", label, exe, err)
	}
}

func TestThePlistEscapesWhatXMLNeedsEscaped(t *testing.T) {
	exe := `/Users/me/R&D <x>/tradecraft-desktop`
	_, got, err := plistProgram(plist(exe))
	if err != nil || got != exe {
		t.Errorf("read back %q, %v", got, err)
	}
	if strings.Contains(string(plist(exe)), "R&D") {
		t.Error("an & went into the plist as it is")
	}
}

func TestAPlistThatIsntOursIsNotRead(t *testing.T) {
	label, exe, err := plistProgram([]byte(`<plist><dict><key>Label</key><string>com.other.app</string>
<key>ProgramArguments</key><array><string>/bin/other</string><string>--flag</string></array></dict></plist>`))
	if err != nil || label != "com.other.app" || exe != "/bin/other" {
		t.Errorf("%q %q %v", label, exe, err)
	}
	if _, _, err := plistProgram([]byte("<plist><dict>")); err == nil {
		t.Error("a file that stops in the middle read without an error")
	}
}

func TestTheDesktopEntryMatchesItsFixture(t *testing.T) {
	got := desktopEntry("/home/me/Trade Craft/tradecraft-desktop")
	if want := fixture(t, "tradecraft.desktop"); string(got) != string(want) {
		t.Errorf("the entry is\n%s\nwanted\n%s", got, want)
	}
	if exe, ok := desktopExec(got); !ok || exe != "/home/me/Trade Craft/tradecraft-desktop" {
		t.Errorf("read back %q, %v", exe, ok)
	}
}

func TestExecQuotingRoundTrips(t *testing.T) {
	for _, exe := range []string{
		`/home/me/Trade Craft/x`,
		`/home/me/a"b/x`,
		"/home/me/a`b/x",
		`/home/me/$HOME/x`,
		`/home/me/100%/x`,
		`/home/me/back\slash/x`,
		`/home/me/ünï/x`,
	} {
		q := quoteExec(exe)
		got, ok := unquoteExec(q)
		if !ok || got != exe {
			t.Errorf("%s was written %s and read back %q, %v", exe, q, got, ok)
		}
	}
	// What the Desktop Entry specification says, written out and not derived from quoteExec: the file is read
	// twice, first as a string value (\\ is one backslash) and then as a quoted Exec argument, where a
	// backslash before ", `, $ or \ is that character. So each of those four needs two backslashes in the file,
	// and a backslash itself four ("to unambiguously represent a literal backslash character in a quoted
	// argument ... requires the use of four successive backslash characters").
	for _, c := range []struct{ exe, file string }{
		{`a"b`, `"a\\"b"`},
		{"a`b", "\"a\\\\`b\""},
		{`a$b`, `"a\\$b"`},
		{`a\b`, `"a\\\\b"`},
		{`/home/me/$HOME/x`, `"/home/me/\\$HOME/x"`},
		{`100%`, `"100%%"`},
	} {
		if got := quoteExec(c.exe); got != c.file {
			t.Errorf("%s is written %s, wanted %s", c.exe, got, c.file)
		}
		if got, ok := unquoteExec(c.file); !ok || got != c.exe {
			t.Errorf("%s reads as %q, wanted %q", c.file, got, c.exe)
		}
	}
	if _, ok := unquoteExec(`"/no/end`); ok {
		t.Error("a quote that doesn't end read as an argument")
	}
}

func TestTheRunValueIsQuoted(t *testing.T) {
	exe := `C:\Program Files\TradeCraft\tradecraft-desktop.exe`
	if got, want := runValue(exe), string(fixture(t, "run-value.txt")); got != want {
		t.Errorf("the value is %s, wanted %s", got, want)
	}
	if got := runExe(runValue(exe)); got != exe {
		t.Errorf("read back %q", got)
	}
	if got := runExe(`"C:\a b\x.exe" --flag`); got != `C:\a b\x.exe` {
		t.Errorf("a quoted command with a flag reads as %q", got)
	}
	if got := runExe(`C:\ab\x.exe`); got != `C:\ab\x.exe` {
		t.Errorf("an unquoted value reads as %q", got)
	}
}
