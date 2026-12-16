package shell

import (
	"image"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"gioui.org/io/key"

	"tradecraft/internal/notices"
	"tradecraft/internal/version"
)

// aboutShell is a shell whose OpenURL notes what it was given; web is a page's shell.
func aboutShell(t *testing.T, web bool) (*testShell, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var opened []string
	ts := openTestShellWith(t, "", &memPrefs{}, image.Pt(1280, 800), 1, func(_ *fakeData, c *Config) {
		c.Web = web
		c.OpenURL = func(u string) { mu.Lock(); opened = append(opened, u); mu.Unlock() }
	})
	waitForLoad(t, ts.Shell, ts.w, ts.data)
	return ts, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), opened...) }
}

// openAboutFromMenu opens the dialog by the main menu's row.
func (ts *testShell) openAboutFromMenu(t *testing.T) {
	t.Helper()
	press(t, ts.w, "Main menu")
	press(t, ts.w, "About TradeCraft")
	ts.w.Frame()
	if !ts.aboutOf().dialog.IsOpen(&ts.host) {
		t.Fatal("the About dialog didn't open")
	}
}

func TestAboutShowsTheVersion(t *testing.T) {
	ts, _ := aboutShell(t, false)
	ts.openAboutFromMenu(t)
	for _, s := range []string{"TradeCraft", "Version " + version.Short(), "Free and open source, under the MIT or Apache 2.0 licence."} {
		if !ts.saw(s) {
			t.Errorf("the dialog doesn't show %q", s)
		}
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if ts.aboutOf().dialog.IsOpen(&ts.host) {
		t.Error("Esc didn't close the dialog")
	}
}

func TestAboutLinksTheLicences(t *testing.T) {
	ts, opened := aboutShell(t, false)
	ts.openAboutFromMenu(t)
	press(t, ts.w, "Open-source licences")
	ts.w.Frame()
	d := &ts.aboutOf().licences
	if !d.dialog.IsOpen(&ts.host) {
		t.Fatal("the licences didn't open")
	}
	first := strings.TrimSpace(strings.SplitN(notices.Text(), "\n", 2)[0])
	if !ts.saw(first) {
		t.Errorf("the licences don't start at the top: %q isn't shown", first)
	}
	if d.list.Offset() != 0 {
		t.Errorf("the licences are scrolled %d px", d.list.Offset())
	}
	ts.w.Press(key.NameEscape, 0)
	ts.w.Frame()
	if d.dialog.IsOpen(&ts.host) {
		t.Error("Esc didn't close the licences")
	}
	// Source code opens the repository.
	if !ts.aboutOf().dialog.IsOpen(&ts.host) {
		ts.openAboutFromMenu(t)
	}
	press(t, ts.w, "Source code")
	ts.w.Frame()
	if got := opened(); len(got) != 1 || got[0] != "https://github.com/srivathsanvenkateswaran/TradeCraft" {
		t.Errorf("Source code opened %v", got)
	}
}

func TestAboutHasTheDataNotices(t *testing.T) {
	ts, opened := aboutShell(t, false)
	ts.openAboutFromMenu(t)
	fred := "This product uses the FRED® API but is not endorsed or certified by the Federal Reserve Bank of St. Louis."
	for _, s := range []string{fred, "Market data comes from each provider under its own terms. Nothing in TradeCraft is financial advice."} {
		if !ts.saw(s) {
			t.Errorf("the dialog doesn't show %q", s)
		}
	}
	press(t, ts.w, "Data provided by CoinGecko")
	ts.w.Frame()
	if got := opened(); len(got) != 1 || got[0] != "https://www.coingecko.com/" {
		t.Errorf("CoinGecko's line opened %v", got)
	}
}

func TestAboutQuotesNoticeWhole(t *testing.T) {
	// NOTICE's two sentences, byte for byte as in the file, its line break read as the space it stands for.
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "NOTICE"))
	if err != nil {
		t.Fatal(err)
	}
	flat := regexp.MustCompile(`\s*\n\s*`).ReplaceAllString(string(b), " ")
	m := regexp.MustCompile(`TradeCraft is an independent project\..*?"TradingView" is a trademark of TradingView, Inc\.`).FindString(flat)
	if m == "" {
		t.Fatal("NOTICE no longer has the sentences")
	}
	if aboutNotice != m {
		t.Errorf("the dialog quotes\n%q\nNOTICE has\n%q", aboutNotice, m)
	}
	ts, _ := aboutShell(t, false)
	ts.openAboutFromMenu(t)
	if !ts.saw(aboutNotice) {
		t.Error("the dialog doesn't show NOTICE's sentences")
	}
}

func TestAboutInThePage(t *testing.T) {
	// The page's main menu has the row too, and the dialog is the same.
	ts, _ := aboutShell(t, true)
	ts.openAboutFromMenu(t)
	if !ts.saw("Version "+version.Short()) || !ts.saw(aboutNotice) {
		t.Error("the page's About dialog lacks the version or NOTICE")
	}
}

func TestCmdAboutOpensTheDialog(t *testing.T) {
	// The macOS menu bar's About TradeCraft, through the shell's command.
	ts, _ := aboutShell(t, false)
	ts.Do(CmdAbout)
	ts.w.Frame()
	if !ts.aboutOf().dialog.IsOpen(&ts.host) {
		t.Error("CmdAbout didn't open the dialog")
	}
	// Again while it is open: nothing more opens.
	ts.Do(CmdAbout)
	ts.w.Frame()
	if !ts.aboutOf().dialog.IsOpen(&ts.host) {
		t.Error("a second CmdAbout closed the dialog")
	}
}
