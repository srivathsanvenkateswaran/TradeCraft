package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// smoke.sh starts a real server. Whatever variables the person running it has set, the server must use its
// own empty home and leave every other folder alone.
func TestSmokeLeavesTheDataFolderOfTheEnvironmentAlone(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	tmp := t.TempDir()
	commit := strings.Repeat("a", 40)
	bin := filepath.Join(tmp, "tradecraft-server")
	build := exec.Command("go", "build", "-o", bin,
		"-ldflags", "-X tradecraft/internal/version.Version=0.0.0-smoke -X tradecraft/internal/version.Commit="+commit,
		"tradecraft/cmd/tradecraft")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	page := filepath.Join(tmp, "build.json")
	os.WriteFile(page, []byte(`{"sha256":"`+testPage+`"}`), 0o644)

	real := filepath.Join(tmp, "real-data")
	cfg := filepath.Join(tmp, "home")
	os.Mkdir(real, 0o755)
	os.Mkdir(cfg, 0o755)
	cmd := exec.Command("bash", "server/smoke.sh", bin, "0.0.0-smoke", commit, page)
	cmd.Env = append(os.Environ(), "QT_DATA_DIR="+real, "QT_OPEN=1", "HOST=0.0.0.0", "TRADECRAFT_ROOT="+filepath.Join(tmp, "elsewhere"))
	out, _ := cmd.CombinedOutput() // the page isn't built into this server, so the script fails after it started
	if !strings.Contains(string(out), "-version says") {
		t.Fatalf("the script did not get as far as the server:\n%s", out)
	}
	if entries, _ := os.ReadDir(real); len(entries) != 0 {
		t.Errorf("the server wrote into QT_DATA_DIR: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(tmp, "elsewhere")); err == nil {
		t.Error("the server used the caller's TRADECRAFT_ROOT")
	}
}
