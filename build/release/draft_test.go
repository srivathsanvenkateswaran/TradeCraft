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
  if [ -f "$FAKE_DIR/created" ] && [ -n "${FAKE_LIST_FAIL_AFTER_CREATE:-}" ]; then echo "HTTP 500" >&2; exit 1; fi
  hide=0
  if [ -f "$FAKE_DIR/hide" ]; then hide=$(cat "$FAKE_DIR/hide"); fi
  src=$rel
  if [ "$hide" -gt 0 ]; then echo $((hide - 1)) >"$FAKE_DIR/hide"; grep -v '^100|' "$rel" >"$rel.shown" || true; src=$rel.shown; fi
  jq -Rn '[inputs|split("|")|{id:(.[0]|tonumber),tag_name:.[1],draft:(.[2]=="true"),author:{login:(.[4] // "github-actions[bot]")}}]' "$src" ;;
"api -X")
  id=${4##*/}
  if [ -n "${FAKE_DELETE_FAIL:-}" ]; then echo "HTTP 502" >&2; exit 1; fi
  if [ -n "${FAKE_DELETE_FAIL_TIMES:-}" ]; then
    n=0
    if [ -f "$FAKE_DIR/delfail" ]; then n=$(cat "$FAKE_DIR/delfail"); fi
    if [ "$n" -lt "$FAKE_DELETE_FAIL_TIMES" ]; then echo $((n + 1)) >"$FAKE_DIR/delfail"; echo "HTTP 502" >&2; exit 1; fi
  fi
  grep -v "^$id|" "$rel" >"$rel.new" || true
  mv "$rel.new" "$rel" ;;
"api repos/o/r/git/ref/tags/"*)
  sha=${FAKE_REF_SHA}
  if [ -f "$FAKE_DIR/ref_sha" ]; then sha=$(cat "$FAKE_DIR/ref_sha"); fi
  echo "{\"object\":{\"type\":\"${FAKE_REF_TYPE:-commit}\",\"sha\":\"$sha\"}}" ;;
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
  touch "$FAKE_DIR/created"
  if [ -n "${FAKE_HIDE:-}" ]; then echo "$FAKE_HIDE" >"$FAKE_DIR/hide"; fi
  if [ -n "${FAKE_PERSON_DRAFT:-}" ]; then echo "200|$tag|true||alice" >>"$rel"; fi
  if [ -n "${FAKE_MOVE_ON_CREATE:-}" ]; then echo "$FAKE_MOVE_ON_CREATE" >"$FAKE_DIR/ref_sha"; fi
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
		"PRERELEASE=false", "OUT=" + out, "RETRY_SLEEP=0", "RETRIES=3", "FAKE_REF_SHA=" + commit,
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

// Cleanup that can't see or can't delete must say so, not claim the draft is gone.
func TestCleanupWithAFailingListingDoesNotClaimTheDraftIsGone(t *testing.T) {
	d := newDraftRun(t)
	out, err := d.run(t, "FAKE_FAIL_AT=9", "FAKE_LIST_FAIL_AFTER_CREATE=1")
	if err == nil {
		t.Fatalf("passes:\n%s", out)
	}
	if !strings.Contains(out, "Could not confirm that the draft for v0.1.0 is gone; delete it on the releases page before rerunning") ||
		strings.Contains(out, "No draft of this run is left") || strings.Contains(out, "was deleted") {
		t.Errorf("output:\n%s", out)
	}
	if !strings.Contains(d.read("releases"), "100|v0.1.0") {
		t.Error("the fake lost the draft; the test shows nothing")
	}
}

func TestAFailedDeleteIsTriedAgainAndThenReported(t *testing.T) {
	d := newDraftRun(t)
	out, err := d.run(t, "FAKE_FAIL_AT=9", "FAKE_DELETE_FAIL=1")
	if err == nil || !strings.Contains(out, "Could not confirm that the draft for v0.1.0 is gone") || strings.Contains(out, "No draft of this run is left") {
		t.Errorf("%v\n%s", err, out)
	}
	if n := strings.Count(d.read("calls"), "api -X DELETE repos/o/r/releases/100"); n != 3 {
		t.Errorf("%d delete tries, want 3", n)
	}
	d = newDraftRun(t)
	out, err = d.run(t, "FAKE_FAIL_AT=9", "FAKE_DELETE_FAIL_TIMES=2")
	if err == nil || !strings.Contains(out, "No draft of this run is left") || d.read("releases") != "" {
		t.Errorf("a delete that works on the third try: %v\n%s\n%q", err, out, d.read("releases"))
	}
}

func TestADraftThatShowsLateIsWaitedFor(t *testing.T) {
	d := newDraftRun(t)
	if out, err := d.run(t, "FAKE_HIDE=2"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	d = newDraftRun(t)
	out, err := d.run(t, "FAKE_HIDE=9")
	if err == nil || !strings.Contains(out, "unchecked") || !strings.Contains(out, "releases page") {
		t.Errorf("a draft that never shows: %v\n%s", err, out)
	}
}

func TestAPersonsOwnDraftForTheTagIsLeftAlone(t *testing.T) {
	d := newDraftRun(t)
	if out, err := d.run(t, "FAKE_FAIL_AT=9", "FAKE_PERSON_DRAFT=1"); err == nil {
		t.Fatalf("passes:\n%s", out)
	}
	if got := d.read("releases"); got != "200|v0.1.0|true||alice\n" {
		t.Errorf("releases left: %q", got)
	}
	if strings.Contains(d.read("calls"), "DELETE repos/o/r/releases/200") {
		t.Error("the person's draft was deleted")
	}
	// On success the person's draft doesn't count as a second draft of this run.
	d = newDraftRun(t)
	if out, err := d.run(t, "FAKE_PERSON_DRAFT=1"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestATagMovedDuringTheCreateDiscardsTheDraft(t *testing.T) {
	d := newDraftRun(t)
	out, err := d.run(t, "FAKE_MOVE_ON_CREATE="+strings.Repeat("b", 40))
	if err == nil || !strings.Contains(out, "after the create") {
		t.Errorf("%v\n%s", err, out)
	}
	if got := d.read("releases"); got != "" {
		t.Errorf("the draft of a moved tag stays: %q", got)
	}
}
