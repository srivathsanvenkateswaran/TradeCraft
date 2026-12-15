package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The scripts of build/release/macos run only on a Mac runner, and the signing ones must never touch a
// keychain of the person running the tests. These tests put stand-ins for security, codesign, xcrun and
// ditto first on PATH (and fail when a script reaches for a real one), run the scripts, and read the log
// of what they were asked to do.

// fakeTool logs its arguments to $FAKE_DIR/calls and answers what the scripts ask of it.
const fakeTool = `#!/usr/bin/env bash
set -euo pipefail
tool=$(basename "$0")
echo "$tool $*" >>"$FAKE_DIR/calls"
case "$tool $1" in
"security find-identity")
  printf '%b' "${FAKE_IDENTITIES:-}" ;;
"security list-keychains")
  case " $* " in *" -s "*) ;; *) printf '%b' "${FAKE_KEYCHAINS:-}" ;; esac ;;
"xcrun stapler")
  umask >>"$FAKE_DIR/staple-umask"
  n=$(cat "$FAKE_DIR/staples" 2>/dev/null || echo 0)
  echo $((n + 1)) >"$FAKE_DIR/staples"
  [ "$n" -ge "${FAKE_STAPLE_FAILS:-0}" ] || exit 1 ;;
"xcrun notarytool")
  case $2 in
  submit)
    for ((i = 1; i <= $#; i++)); do
      if [ "${!i}" = --key ]; then j=$((i + 1)); ls -l "${!j}" | cut -c1-10 >"$FAKE_DIR/keymode"; fi
    done
    printf '{\n  "id" : "abc-123",\n  "status" : "%s"\n}\n' "${FAKE_STATUS:-Accepted}"
    [ "${FAKE_STATUS:-Accepted}" = Accepted ] || exit 1 ;;
  log) echo "the service's log: hardened runtime is not enabled" ;;
  esac ;;
"ditto -c") for last; do :; done; echo zip >"$last" ;;
esac
`

type macRun struct {
	dir, runner string
	env         []string
}

func newMacRun(t *testing.T) *macRun {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl is not installed")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	runner := filepath.Join(dir, "runner")
	os.Mkdir(bin, 0o755)
	os.Mkdir(runner, 0o755)
	for _, n := range []string{"security", "codesign", "xcrun", "ditto"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte(fakeTool), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &macRun{dir: dir, runner: runner, env: []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"FAKE_DIR=" + dir, "GITHUB_ACTIONS=true", "RUNNER_TEMP=" + runner,
		"MACOS_CERTIFICATE_P12=c2VjcmV0LWNlcnRpZmljYXRl", // "secret-certificate"
		"MACOS_CERTIFICATE_PASSWORD=pw-of-the-p12", "APPLE_TEAM_ID=ABCDE12345",
		"APPLE_API_KEY_P8=-----BEGIN PRIVATE KEY-----", "APPLE_API_KEY_ID=KEYID12345", "APPLE_API_ISSUER_ID=issuer-uuid",
		`FAKE_KEYCHAINS=    "/Users/runner/Library/Keychains/login.keychain-db"\n    "/Library/Keychains/System.keychain"\n`,
		"STAPLE_RETRY_DELAY=0", "RELEASE=true",
		`FAKE_IDENTITIES=  1) 0123456789ABCDEF0123456789ABCDEF01234567 "Developer ID Application: Someone (ABCDE12345)"\n     1 valid identities found\n`,
	}}
}

func (m *macRun) script(t *testing.T, name string, extra []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("bash", append([]string{filepath.Join("macos", name)}, args...)...)
	cmd.Env = append(append([]string{}, m.env...), extra...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (m *macRun) calls() string {
	b, _ := os.ReadFile(filepath.Join(m.dir, "calls"))
	return string(b)
}

func TestSigningRefusesToRunOutsideActions(t *testing.T) {
	for _, sc := range [][]string{{"sign.sh", "setup"}, {"sign.sh", "app", "x.app"}, {"notarize.sh", "x.dmg"}} {
		m := newMacRun(t)
		out, err := m.script(t, sc[0], []string{"GITHUB_ACTIONS="}, sc[1:]...)
		if err == nil || !strings.Contains(out, "GitHub Actions") {
			t.Errorf("%v ran outside Actions: %v\n%s", sc, err, out)
		}
		if c := m.calls(); c != "" {
			t.Errorf("%v called tools outside Actions:\n%s", sc, c)
		}
	}
}

func TestSigningUsesAKeychainOfItsOwnAndSignsInnerFirst(t *testing.T) {
	m := newMacRun(t)
	run := func(args ...string) {
		t.Helper()
		if out, err := m.script(t, "sign.sh", nil, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	run("setup")
	state := filepath.Join(m.runner, "tradecraft-sign")
	if fi, err := os.Stat(state); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("the secrets folder is %v, %v; want mode 0700", fi, err)
	}
	if fi, err := os.Stat(filepath.Join(state, "keychain-password")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the keychain password file is %v, %v; want mode 0600", fi, err)
	}
	if _, err := os.Stat(filepath.Join(state, "certificate.p12")); err == nil {
		t.Error("the certificate file stays after the import")
	}
	run("app", "/w/TradeCraft.app")
	run("binary", "/w/tradecraft-server", "/w/tradecraft-cli")
	run("dmg", "/w/t.dmg")
	calls := m.calls()
	kc := filepath.Join(state, "signing.keychain-db")
	for _, bad := range []string{"default-keychain", "MACOS_CERTIFICATE_P12", "c2VjcmV0"} {
		if strings.Contains(calls, bad) {
			t.Errorf("a call mentions %q:\n%s", bad, calls)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		if strings.HasPrefix(line, "security ") && !strings.Contains(line, kc) && !strings.HasPrefix(line, "security list-keychains") {
			t.Errorf("a security call does not name the run's own keychain: %s", line)
		}
		if strings.HasPrefix(line, "codesign ") && !strings.Contains(line, "--keychain "+kc) {
			t.Errorf("codesign does not name the run's own keychain: %s", line)
		}
	}
	// codesign finds an identity only in a keychain on the user's search list: the run's own goes first,
	// the entries that were there stay, and cleanup puts the list back as it was.
	const login, system = "/Users/runner/Library/Keychains/login.keychain-db", "/Library/Keychains/System.keychain"
	add := "security list-keychains -d user -s " + kc + " " + login + " " + system
	restore := "security list-keychains -d user -s " + login + " " + system
	if !strings.Contains(calls, add+"\n") {
		t.Errorf("setup did not put the keychain first on the search list, keeping the others:\n%s", calls)
	}
	if strings.Count(calls, restore+"\n") != 0 {
		t.Errorf("the list is restored before cleanup:\n%s", calls)
	}
	lines := strings.Split(calls, "\n")
	var signs []string
	for _, l := range lines {
		if strings.HasPrefix(l, "codesign ") {
			signs = append(signs, l)
		}
	}
	if len(signs) != 5 || !strings.HasSuffix(signs[0], "/w/TradeCraft.app/Contents/MacOS/tradecraft") || !strings.HasSuffix(signs[1], "/w/TradeCraft.app") {
		t.Fatalf("codesign calls:\n%s", strings.Join(signs, "\n"))
	}
	for _, s := range signs[:4] {
		if !strings.Contains(s, "--options runtime") || !strings.Contains(s, "--timestamp") || !strings.Contains(s, "--entitlements") || strings.Contains(s, "--deep") {
			t.Errorf("code is not signed with the runtime, a timestamp and entitlements, without --deep: %s", s)
		}
		if !strings.Contains(s, "--sign 0123456789ABCDEF0123456789ABCDEF01234567") {
			t.Errorf("not signed with the identity found: %s", s)
		}
	}
	if d := signs[4]; strings.Contains(d, "--options") || strings.Contains(d, "--entitlements") || !strings.Contains(d, "--timestamp") || !strings.HasSuffix(d, "t.dmg") {
		t.Errorf("a disk image is signed with a timestamp only: %s", d)
	}
	run("cleanup")
	if _, err := os.Stat(state); err == nil {
		t.Error("cleanup leaves the secrets folder")
	}
	after := m.calls()
	if !strings.Contains(after, restore+"\n") || strings.Index(after, restore) > strings.Index(after, "security delete-keychain "+kc) {
		t.Errorf("cleanup did not put the search list back before deleting the keychain:\n%s", after)
	}
}

func TestSetupWantsExactlyOneIdentityOfTheTeam(t *testing.T) {
	for name, ids := range map[string]string{
		"none":               `     0 valid identities found\n`,
		"other team":         `  1) 0123456789ABCDEF0123456789ABCDEF01234567 "Developer ID Application: Someone (ZZZZZ99999)"\n`,
		"not a Developer ID": `  1) 0123456789ABCDEF0123456789ABCDEF01234567 "Apple Development: Someone (ABCDE12345)"\n`,
		"two":                `  1) 0123456789ABCDEF0123456789ABCDEF01234567 "Developer ID Application: A (ABCDE12345)"\n  2) 89ABCDEF0123456789ABCDEF0123456789ABCDEF "Developer ID Application: B (ABCDE12345)"\n`,
	} {
		m := newMacRun(t)
		out, err := m.script(t, "sign.sh", []string{"FAKE_IDENTITIES=" + ids}, "setup")
		if err == nil || !strings.Contains(out, "exactly one") {
			t.Errorf("%s: accepted (%v)\n%s", name, err, out)
		}
		// A setup that failed halfway puts the list back and removes everything it made.
		calls := m.calls()
		if !strings.Contains(calls, "security list-keychains -d user -s /Users/runner/Library/Keychains/login.keychain-db /Library/Keychains/System.keychain\n") {
			t.Errorf("%s: the search list was not restored:\n%s", name, calls)
		}
		if !strings.Contains(calls, "security delete-keychain") {
			t.Errorf("%s: the keychain was not deleted", name)
		}
		if _, err := os.Stat(filepath.Join(m.runner, "tradecraft-sign")); err == nil {
			t.Errorf("%s: the secrets folder stays", name)
		}
	}
}

func TestNotarizeStaplesAppsAndImagesAndNotZips(t *testing.T) {
	for file, staples := range map[string]bool{"TradeCraft.app": true, "t.dmg": true, "s.zip": false} {
		m := newMacRun(t)
		target := filepath.Join(m.dir, file)
		if strings.HasSuffix(file, ".app") {
			os.Mkdir(target, 0o755)
		} else {
			os.WriteFile(target, []byte("x"), 0o644)
		}
		out, err := m.script(t, "notarize.sh", nil, target)
		if err != nil {
			t.Fatalf("%s: %v\n%s", file, err, out)
		}
		calls := m.calls()
		if got := strings.Contains(calls, "xcrun stapler staple "+target); got != staples {
			t.Errorf("%s: stapled is %v, want %v\n%s", file, got, staples, calls)
		}
		if strings.Contains(file, ".app") && !strings.Contains(calls, "ditto -c -k --keepParent") {
			t.Errorf("an app is not zipped before it is sent:\n%s", calls)
		}
		mode, _ := os.ReadFile(filepath.Join(m.dir, "keymode"))
		if strings.TrimSpace(string(mode)) != "-rw-------" {
			t.Errorf("%s: the key file's mode was %q", file, mode)
		}
		if _, err := os.Stat(filepath.Join(m.runner, "tradecraft-sign", "AuthKey.p8")); err == nil {
			t.Errorf("%s: the key file stays after a success", file)
		}
		if strings.Contains(out, "PRIVATE KEY") || strings.Contains(calls, "PRIVATE KEY") {
			t.Errorf("the key's text is printed or passed on a command line")
		}
	}
}

func TestNotarizeFailsLoudlyOnAnythingButAccepted(t *testing.T) {
	m := newMacRun(t)
	target := filepath.Join(m.dir, "t.dmg")
	os.WriteFile(target, []byte("x"), 0o644)
	out, err := m.script(t, "notarize.sh", []string{"FAKE_STATUS=Invalid"}, target)
	if err == nil || !strings.Contains(out, "Invalid") || !strings.Contains(out, "the service's log") {
		t.Fatalf("an invalid submission passed or hid its log (%v):\n%s", err, out)
	}
	if strings.Contains(m.calls(), "stapler") {
		t.Error("an invalid submission was stapled")
	}
}

func TestHalfASetOfSecretsFailsAndNamesWhatIsMissing(t *testing.T) {
	names := []string{"MACOS_CERTIFICATE_P12", "MACOS_CERTIFICATE_PASSWORD", "APPLE_TEAM_ID", "APPLE_API_KEY_P8", "APPLE_API_KEY_ID", "APPLE_API_ISSUER_ID"}
	run := func(set map[string]bool) (string, string, error) {
		m := newMacRun(t)
		gh := filepath.Join(m.dir, "output")
		var env []string
		for _, n := range names {
			env = append(env, "HAVE_"+n+"="+map[bool]string{true: "true", false: "false"}[set[n]])
		}
		out, err := m.script(t, "secrets.sh", append(env, "RELEASE=true", "GITHUB_OUTPUT="+gh))
		b, _ := os.ReadFile(gh)
		return out, string(b), err
	}
	all, none := map[string]bool{}, map[string]bool{}
	for _, n := range names {
		all[n] = true
	}
	if _, o, err := run(all); err != nil || o != "signed=true\n" {
		t.Errorf("all six: %q, %v", o, err)
	}
	if _, o, err := run(none); err != nil || o != "signed=false\n" {
		t.Errorf("none: %q, %v", o, err)
	}
	for _, n := range names {
		half := map[string]bool{}
		for k := range all {
			half[k] = k != n
		}
		out, o, err := run(half)
		if err == nil || o != "" || !strings.Contains(out, "Missing: "+n) {
			t.Errorf("all but %s: output %q, error %v\n%s", n, o, err, out)
		}
	}
	m := newMacRun(t)
	if _, err := m.script(t, "secrets.sh", []string{"RELEASE=true", "GITHUB_OUTPUT=" + filepath.Join(m.dir, "o")}); err == nil {
		t.Error("an unset answer is taken for false")
	}
}

func TestVerifyFailsOnAMissingApp(t *testing.T) {
	m := newMacRun(t)
	out, err := m.script(t, "verify.sh", nil, "0.1.0", filepath.Join(m.dir, "TradeCraft.app"), filepath.Join(m.dir, "t.dmg"))
	if err == nil || !strings.Contains(out, "is not there") {
		t.Fatalf("a missing app passed: %v\n%s", err, out)
	}
}

func TestBundleRefusesWhatWouldReachThePlistUnchecked(t *testing.T) {
	m := newMacRun(t)
	good := []string{"BUNDLE_ID=io.example.app", "MIN_MACOS=13.0"}
	for name, c := range map[string]struct {
		env     []string
		version string
	}{
		"a version with a sed delimiter": {good, "1.0.0|x"},
		"a version with a newline":       {good, "1.0.0\n<x/>"},
		"a version that is not one":      {good, "latest"},
		"a bundle id with a slash":       {[]string{"BUNDLE_ID=a/b", "MIN_MACOS=13.0"}, "1.0.0"},
		"a macOS version with letters":   {[]string{"BUNDLE_ID=io.example.app", "MIN_MACOS=13.x"}, "1.0.0"},
	} {
		out, err := m.script(t, "bundle.sh", c.env, c.version, "a", "b", filepath.Join(m.dir, "out"))
		if err == nil || !strings.Contains(out, "bundle.sh:") {
			t.Errorf("%s was accepted: %v\n%s", name, err, out)
		}
	}
}

func TestThePlistTemplateFillsIn(t *testing.T) {
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("plutil is a Mac's")
	}
	raw, err := os.ReadFile("macos/Info.plist.in")
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for k, v := range map[string]string{"@BUNDLE_ID@": "io.example.app", "@VERSION@": "1.2.3-rc.1", "@SHORT_VERSION@": "1.2.3", "@MIN_MACOS@": "13.0"} {
		if !strings.Contains(s, k) {
			t.Errorf("the template has no %s", k)
		}
		s = strings.ReplaceAll(s, k, v)
	}
	if strings.Contains(s, "@") {
		t.Errorf("an unfilled placeholder is left")
	}
	path := filepath.Join(t.TempDir(), "Info.plist")
	os.WriteFile(path, []byte(s), 0o644)
	if out, err := exec.Command("plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := exec.Command("plutil", "-lint", "macos/entitlements.plist").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// The workflow's rules for the macOS job, read from the file as text: the environment only on a tag, the
// secrets only where the scripts that use them are, and nothing but booleans where the decision is made.
func TestWorkflowKeepsTheSecretsInTheMacOSJob(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	wf := string(raw)
	jobs := regexp.MustCompile(`(?m)^  ([a-z-]+):\n`).FindAllStringSubmatchIndex(wf, -1)
	body := map[string]string{}
	for i, j := range jobs {
		end := len(wf)
		if i+1 < len(jobs) {
			end = jobs[i+1][0]
		}
		body[wf[j[2]:j[3]]] = wf[j[0]:end]
	}
	for name, b := range body {
		uses := regexp.MustCompile(`secrets\.[A-Z0-9_]+`).FindAllString(b, -1)
		var real []string
		for _, u := range uses {
			if u != "secrets.GITHUB_TOKEN" {
				real = append(real, u)
			}
		}
		if name != "macos" && len(real) > 0 {
			t.Errorf("job %s reads %v; only macos does", name, real)
		}
	}
	mac := body["macos"]
	if mac == "" {
		t.Fatal("no macos job")
	}
	// A pull request's dry run has no environment; a tag's names `release`.
	if !strings.Contains(mac, "environment: ${{ needs.version.outputs.release == 'true' && 'release' || '' }}") {
		t.Error("the macos job's environment is not `release` on a tag and empty otherwise")
	}
	steps := strings.Split(mac, "\n      - ")
	var dec string
	for _, st := range steps {
		if strings.HasPrefix(st, "name: Decide") {
			dec = st
		}
	}
	if dec == "" || !strings.Contains(dec, "secrets.sh") || !strings.Contains(dec, "id: decide") {
		t.Fatal("no step `decide` that runs secrets.sh")
	}
	if !strings.Contains(dec, "RELEASE: ${{ needs.version.outputs.release }}") {
		t.Error("the decision is not told whether this is a tag's release")
	}
	// The decision step is given whether each secret is set, never a value.
	for _, m := range regexp.MustCompile(`HAVE_[A-Z0-9_]+: (.*)`).FindAllStringSubmatch(dec, -1) {
		if !strings.HasSuffix(m[1], " != '' }}") {
			t.Errorf("%s passes a value, not a boolean", m[0])
		}
		if !strings.Contains(m[1], "needs.version.outputs.release == 'true' && ") {
			t.Errorf("%s is set on a run that is not a tag's release", m[0])
		}
	}
	// Elsewhere a secret reaches a step's env only, and only on the signed path.
	for _, st := range steps {
		if strings.Contains(st, "${{ secrets.") && !strings.HasPrefix(st, "name: Decide") && !strings.Contains(st, "steps.decide.outputs.signed == 'true'") {
			t.Errorf("a step reads a secret without the signed condition:\n%s", st)
		}
	}
	for _, line := range strings.Split(mac, "\n") {
		if strings.Contains(line, "${{ secrets.") && strings.Contains(line, "run:") {
			t.Errorf("a secret is in a script's text: %s", line)
		}
	}
	if !strings.Contains(mac, "sign.sh cleanup") || !strings.Contains(mac, "if: always()") {
		t.Error("the job does not remove the keychain and secret files in an always() step")
	}
	for _, other := range []string{"version", "page", "server", "windows", "msi-test", "msi-open-test", "msi-open-result", "linux", "linux-test", "collect", "attest", "draft"} {
		if strings.Contains(body[other], "environment:") {
			t.Errorf("job %s names an environment", other)
		}
	}
	if !regexp.MustCompile(`(?m)^  FAMILIES: server,cli,macos,windows,linux$`).MatchString(wf) {
		t.Error("FAMILIES does not hold macos")
	}
	if !regexp.MustCompile(`needs: \[[^\]]*\bmacos\b`).MatchString(body["collect"]) {
		t.Error("collect does not need macos")
	}
}

// The bundle id in the workflow is the one the login item registers under.
func TestWorkflowBundleIDIsTheLoginItemsID(t *testing.T) {
	wf, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile("../../internal/desktop/autostart/autostart.go")
	if err != nil {
		t.Skip("no autostart package in this checkout")
	}
	id := regexp.MustCompile(`const ID = "([^"]+)"`).FindSubmatch(src)
	if id == nil {
		t.Fatal("autostart.go has no ID")
	}
	ids := regexp.MustCompile(`BUNDLE_ID: (\S+)`).FindAllStringSubmatch(string(wf), -1)
	if len(ids) != 5 { // macos, windows, msi-test, msi-open-test and linux
		t.Errorf("the workflow sets BUNDLE_ID %d times, want 5", len(ids))
	}
	for _, m := range ids {
		if m[1] != string(id[1]) {
			t.Errorf("a BUNDLE_ID of the workflow is %s, not autostart.ID, %s", m[1], id[1])
		}
	}
}

func TestStaplingRunsUnderTheUsualUmaskAndIsTriedAgain(t *testing.T) {
	m := newMacRun(t)
	target := filepath.Join(m.dir, "t.dmg")
	os.WriteFile(target, []byte("x"), 0o644)
	out, err := m.script(t, "notarize.sh", []string{"FAKE_STAPLE_FAILS=2"}, target)
	if err != nil {
		t.Fatalf("a staple that works the third time failed: %v\n%s", err, out)
	}
	b, _ := os.ReadFile(filepath.Join(m.dir, "staple-umask"))
	masks := strings.Fields(string(b))
	if len(masks) != 3 {
		t.Fatalf("stapler ran %d times, want 4", len(masks))
	}
	for _, mk := range masks {
		if strings.TrimLeft(mk, "0") != "22" {
			t.Errorf("stapler ran under umask %s, want 022 so that other accounts can read the ticket", mk)
		}
	}
	m2 := newMacRun(t)
	os.WriteFile(filepath.Join(m2.dir, "t.dmg"), []byte("x"), 0o644)
	if _, err := m2.script(t, "notarize.sh", []string{"FAKE_STAPLE_FAILS=9"}, filepath.Join(m2.dir, "t.dmg")); err == nil {
		t.Error("a staple that never works passed")
	}
}

func TestOnlyAReleaseSigns(t *testing.T) {
	m := newMacRun(t)
	names := []string{"MACOS_CERTIFICATE_P12", "MACOS_CERTIFICATE_PASSWORD", "APPLE_TEAM_ID", "APPLE_API_KEY_P8", "APPLE_API_KEY_ID", "APPLE_API_ISSUER_ID"}
	var env []string
	for _, n := range names {
		env = append(env, "HAVE_"+n+"=true")
	}
	gh := filepath.Join(m.dir, "output")
	for _, rel := range []string{"RELEASE=false", "RELEASE="} {
		os.Remove(gh)
		if out, err := m.script(t, "secrets.sh", append(env, rel, "GITHUB_OUTPUT="+gh)); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if b, _ := os.ReadFile(gh); string(b) != "signed=false\n" {
			t.Errorf("%s with all six set: %q", rel, b)
		}
	}
}

func TestAP12WithLineBreaksStillDecodes(t *testing.T) {
	m := newMacRun(t)
	out, err := m.script(t, "sign.sh", []string{"MACOS_CERTIFICATE_P12=c2VjcmV0\nLWNlcnRpZmljYXRl\r\n"}, "setup")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
