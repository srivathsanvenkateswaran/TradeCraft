package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGH stands in for the gh command: a release list kept in $FAKE_DIR/releases, one line "id|tag|draft|asset,asset",
// and a log of every call in $FAKE_DIR/calls. It answers only what draft.sh asks.
const fakeGH = `#!/usr/bin/env bash
set -euo pipefail
echo "$*" >>"$FAKE_DIR/calls"
rel="$FAKE_DIR/releases"
touch "$rel"
case "$1 $2" in
"api repos/o/r/releases?per_page=100")
  jq -Rn '[inputs|split("|")|{id:(.[0]|tonumber),tag_name:.[1],draft:(.[2]=="true")}]' "$rel" ;;
"api -X")
  id=${4##*/}
  grep -v "^$id|" "$rel" >"$rel.new" || true
  mv "$rel.new" "$rel" ;;
"api repos/o/r/git/ref/tags/"*)
  echo "{\"object\":{\"type\":\"${FAKE_REF_TYPE:-commit}\",\"sha\":\"${FAKE_REF_SHA}\"}}" ;;
"api repos/o/r/git/tags/"*)
  echo "{\"object\":{\"type\":\"commit\",\"sha\":\"${FAKE_TAG_TARGET}\"}}" ;;
"api repos/o/r/releases/"*)
  id=${2##*/}
  line=$(grep "^$id|" "$rel")
  IFS='|' read -r _ _ _ assets <<<"$line"
  echo "$assets" | jq -R '{assets:(split(",")|map(select(.!="")|{name:.,state:"uploaded"}))}' ;;
"release create")
  tag=$3
  shift 3
  files=()
  for a in "$@"; do if [ -f "$a" ]; then files+=("$(basename "$a")"); fi; done
  keep=${#files[@]}
  if [ -n "${FAKE_FAIL_AT:-}" ]; then keep=$((FAKE_FAIL_AT - 1)); fi
  if [ -n "${FAKE_DROP_LAST:-}" ]; then keep=$((keep - 1)); fi
  list=$(IFS=,; echo "${files[*]:0:$keep}")
  echo "100|$tag|true|$list" >>"$rel"
  if [ -n "${FAKE_FAIL_AT:-}" ]; then echo "HTTP 502" >&2; exit 1; fi
  echo "https://github.com/o/r/releases/tag/$tag" ;;
*) echo "fake gh: unexpected call: $*" >&2; exit 99 ;;
esac
`

type draftRun struct {
	dir, out string
	env      []string
}

func newDraftRun(t *testing.T) *draftRun {
	t.Helper()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	out := filepath.Join(dir, "out")
	os.Mkdir(bin, 0o755)
	os.Mkdir(out, 0o755)
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGH), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, a := range Expected("0.1.0", []string{"server", "cli"}) {
		os.WriteFile(filepath.Join(out, a.Name()), []byte("x"), 0o644)
	}
	os.WriteFile(filepath.Join(out, SumsFile), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(out, InfoFile), []byte("x"), 0o644)
	commit := strings.Repeat("a", 40)
	return &draftRun{dir: dir, out: out, env: []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"FAKE_DIR=" + dir, "GH_REPO=o/r", "TAG=v0.1.0", "COMMIT=" + commit, "VERSION=0.1.0",
		"PRERELEASE=false", "OUT=" + out, "FAKE_REF_SHA=" + commit,
	}}
}

func (d *draftRun) releases(t *testing.T, lines ...string) {
	t.Helper()
	os.WriteFile(filepath.Join(d.dir, "releases"), []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func (d *draftRun) run(t *testing.T, extra ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", "draft.sh")
	cmd.Env = append(append(os.Environ(), d.env...), extra...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (d *draftRun) read(name string) string {
	b, _ := os.ReadFile(filepath.Join(d.dir, name))
	return string(b)
}

func TestDraftIsCreated(t *testing.T) {
	d := newDraftRun(t)
	if out, err := d.run(t); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	calls := d.read("calls")
	if !strings.Contains(calls, "release create v0.1.0 --draft --verify-tag --generate-notes --title TradeCraft 0.1.0") || strings.Contains(calls, "DELETE") {
		t.Errorf("calls:\n%s", calls)
	}
	if strings.Contains(calls, "--prerelease") {
		t.Error("a stable release is made a pre-release")
	}
	if _, err := d.run(t, "PRERELEASE=true"); err == nil {
		t.Error("a second run over the draft the first made is accepted")
	}
}

func TestDraftForAReleaseCandidateIsAPreRelease(t *testing.T) {
	d := newDraftRun(t)
	if out, err := d.run(t, "PRERELEASE=true"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(d.read("calls"), "--prerelease") {
		t.Errorf("calls:\n%s", d.read("calls"))
	}
}

func TestAFailedNinthUploadDeletesOnlyThatDraft(t *testing.T) {
	d := newDraftRun(t)
	d.releases(t, "3|v0.0.9|false|a.zip", "4|v0.2.0|true|b.zip") // other tags' releases and drafts stay
	out, err := d.run(t, "FAKE_FAIL_AT=9")
	if err == nil {
		t.Fatalf("a failed upload passes:\n%s", out)
	}
	calls := d.read("calls")
	if n := strings.Count(calls, "api -X DELETE repos/o/r/releases/"); n != 1 || !strings.Contains(calls, "api -X DELETE repos/o/r/releases/100\n") {
		t.Errorf("deletes:\n%s", calls)
	}
	if got := d.read("releases"); got != "3|v0.0.9|false|a.zip\n4|v0.2.0|true|b.zip\n" {
		t.Errorf("releases left: %q", got)
	}
}

func TestAnExistingReleaseForTheTagIsRefused(t *testing.T) {
	for name, line := range map[string]string{"draft": "7|v0.1.0|true|a.zip", "published": "7|v0.1.0|false|a.zip"} {
		d := newDraftRun(t)
		d.releases(t, line)
		out, err := d.run(t)
		if err == nil || !strings.Contains(out, "v0.1.0") {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		calls := d.read("calls")
		if strings.Contains(calls, "release create") || strings.Contains(calls, "DELETE") {
			t.Errorf("%s: the release was touched:\n%s", name, calls)
		}
		if got := d.read("releases"); got != line+"\n" {
			t.Errorf("%s: releases: %q", name, got)
		}
	}
}

func TestAMovedTagIsRefused(t *testing.T) {
	d := newDraftRun(t)
	out, err := d.run(t, "FAKE_REF_SHA="+strings.Repeat("b", 40))
	if err == nil || !strings.Contains(out, "v0.1.0") {
		t.Errorf("%v\n%s", err, out)
	}
	if strings.Contains(d.read("calls"), "release create") {
		t.Error("a draft was made from a tag that names another commit")
	}
}

func TestAnAnnotatedTagIsPeeled(t *testing.T) {
	d := newDraftRun(t)
	commit := strings.Repeat("a", 40)
	if out, err := d.run(t, "FAKE_REF_TYPE=tag", "FAKE_REF_SHA="+strings.Repeat("c", 40), "FAKE_TAG_TARGET="+commit); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	d = newDraftRun(t)
	if _, err := d.run(t, "FAKE_REF_TYPE=tag", "FAKE_REF_SHA="+strings.Repeat("c", 40), "FAKE_TAG_TARGET="+strings.Repeat("b", 40)); err == nil {
		t.Error("an annotated tag of another commit is accepted")
	}
}

func TestADraftMissingAFileIsDeleted(t *testing.T) {
	d := newDraftRun(t)
	out, err := d.run(t, "FAKE_DROP_LAST=1")
	if err == nil || !strings.Contains(out, "assets") {
		t.Errorf("%v\n%s", err, out)
	}
	if got := d.read("releases"); got != "" {
		t.Errorf("the incomplete draft stays: %q", got)
	}
}

func TestDraftNeedsItsInputs(t *testing.T) {
	d := newDraftRun(t)
	if _, err := d.run(t, "TAG="); err == nil {
		t.Error("no tag is accepted")
	}
	if d.read("calls") != "" {
		t.Errorf("gh was called:\n%s", d.read("calls"))
	}
}
