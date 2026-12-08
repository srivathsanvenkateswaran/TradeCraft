// Command gen builds the page that internal/webapp embeds. go generate ./internal/webapp runs it, in that
// folder:
//
//	dist/app.wasm.gz   cmd/tradecraft-web for GOOS=js GOARCH=wasm, gzipped at the best level
//	dist/wasm_exec.js  the loader of the Go that compiled it, so that the two always match
//	dist/build.json    the Go version, both sizes and the hash of the gzip
//
// Git ignores the three. Build the server after it: go build ./cmd/tradecraft.
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "webapp/gen:", err)
		os.Exit(1)
	}
}

func run() error {
	root, err := goOutput("list", "-m", "-f", "{{.Dir}}")
	if err != nil {
		return err
	}
	goroot, err := goOutput("env", "GOROOT")
	if err != nil {
		return err
	}
	version, err := goOutput("env", "GOVERSION")
	if err != nil {
		return err
	}
	dist := filepath.Join(root, "internal", "webapp", "dist")
	tmp, err := os.MkdirTemp("", "tradecraft-webapp")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	out := filepath.Join(tmp, "app.wasm")
	build := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./cmd/tradecraft-web")
	build.Dir = root
	build.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	build.Stdout, build.Stderr = os.Stderr, os.Stderr
	if err := build.Run(); err != nil {
		return fmt.Errorf("go build ./cmd/tradecraft-web: %w", err)
	}
	wasm, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	var gz bytes.Buffer
	zw, err := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	if err != nil {
		return err
	}
	if _, err := zw.Write(wasm); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	loader, err := os.ReadFile(filepath.Join(goroot, "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return fmt.Errorf("Go's loader for WebAssembly: %w", err)
	}
	sum := sha256.Sum256(gz.Bytes())
	info, err := json.MarshalIndent(map[string]any{
		"go": version, "wasm": len(wasm), "gzip": gz.Len(), "sha256": hex.EncodeToString(sum[:]),
	}, "", "  ")
	if err != nil {
		return err
	}
	// The program last: a server with -dev that reads meanwhile has the old one until the new one is whole.
	for _, f := range []struct {
		name string
		data []byte
	}{{"wasm_exec.js", loader}, {"build.json", append(info, '\n')}, {"app.wasm.gz", gz.Bytes()}} {
		if err := replace(filepath.Join(dist, f.name), f.data); err != nil {
			return err
		}
	}
	fmt.Printf("app.wasm     %d bytes\napp.wasm.gz  %d bytes\n", len(wasm), gz.Len())
	return nil
}

// replace writes data to path through a file beside it, so that nobody reads half of it.
func replace(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func goOutput(args ...string) (string, error) {
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		return "", fmt.Errorf("go %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}
