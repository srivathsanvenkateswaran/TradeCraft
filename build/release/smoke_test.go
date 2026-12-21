package main

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// smokeServer builds tradecraft-server into dir. With page, the build has a page's program in it, put into
// internal/webapp/dist by -overlay, as go generate would put the real one: the program is a stand-in and its
// build.json has testPage's sha256. Without it, the overlay takes away whatever go generate left there, so the
// build has what git has of dist, with no program.
func smokeServer(t *testing.T, dir, commit string, page bool) string {
	t.Helper()
	bin := filepath.Join(dir, "tradecraft-server")
	args := []string{"build", "-o", bin,
		"-ldflags", "-X tradecraft/internal/version.Version=0.0.0-smoke -X tradecraft/internal/version.Commit=" + commit}
	dist, err := filepath.Abs(filepath.Join("..", "..", "internal", "webapp", "dist"))
	if err != nil {
		t.Fatal(err)
	}
	replace := map[string]string{filepath.Join(dist, "app.wasm.gz"): "", filepath.Join(dist, "build.json"): ""}
	if page {
		var gz bytes.Buffer
		z := gzip.NewWriter(&gz)
		z.Write([]byte("\x00asm\x01\x00\x00\x00"))
		z.Close()
		program, info := filepath.Join(dir, "app.wasm.gz"), filepath.Join(dir, "page-build.json")
		os.WriteFile(program, gz.Bytes(), 0o644)
		os.WriteFile(info, []byte(`{"sha256":"`+testPage+`"}`), 0o644)
		replace[filepath.Join(dist, "app.wasm.gz")], replace[filepath.Join(dist, "build.json")] = program, info
	}
	overlay, _ := json.Marshal(map[string]any{"Replace": replace})
	file := filepath.Join(dir, "overlay.json")
	os.WriteFile(file, overlay, 0o644)
	args = append(args, "-overlay", file)
	build := exec.Command("go", append(args, "tradecraft/cmd/tradecraft")...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return bin
}

// smoke.sh starts a real server. Whatever variables the person running it has set, the server must use its
// own empty home and leave every other folder alone. A server built with the page passes every check; one
// built without the page's program fails, and says why.
func TestSmoke(t *testing.T) {
	for _, tool := range []string{"bash", "curl", "go"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	commit := strings.Repeat("a", 40)
	for _, page := range []bool{true, false} {
		tmp := t.TempDir()
		bin := smokeServer(t, tmp, commit, page)
		want := filepath.Join(tmp, "build.json")
		os.WriteFile(want, []byte(`{"sha256":"`+testPage+`"}`), 0o644)

		real := filepath.Join(tmp, "real-data")
		os.Mkdir(real, 0o755)
		cmd := exec.Command("bash", "server/smoke.sh", bin, "0.0.0-smoke", commit, want)
		cmd.Env = append(os.Environ(), "QT_DATA_DIR="+real, "QT_OPEN=1", "HOST=0.0.0.0", "TRADECRAFT_ROOT="+filepath.Join(tmp, "elsewhere"))
		b, err := cmd.CombinedOutput()
		out := string(b)
		if page {
			if err != nil {
				t.Errorf("with the page the script failed: %v\n%s", err, out)
			}
			for _, line := range []string{"ok: -version says", "ok: the server prints http://localhost:", "ok: /app/build.json has the page's sha256 " + testPage,
				"ok: / sends the browser to /app", "ok: /classic serves the classic page"} {
				if !strings.Contains(out, line) {
					t.Errorf("with the page, no %q in:\n%s", line, out)
				}
			}
		} else if err == nil || !strings.Contains(out, "built without the page's program") {
			t.Errorf("without the page's program the script didn't fail for that reason: %v\n%s", err, out)
		}
		if entries, _ := os.ReadDir(real); len(entries) != 0 {
			t.Errorf("page %v: the server wrote into QT_DATA_DIR: %v", page, entries)
		}
		if _, err := os.Stat(filepath.Join(tmp, "elsewhere")); err == nil {
			t.Errorf("page %v: the server used the caller's TRADECRAFT_ROOT", page)
		}
	}
}
