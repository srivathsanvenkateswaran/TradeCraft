package main

import (
	"archive/zip"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"tradecraft/internal/state"
)

// node is an element of the .wxs.
type node struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Nodes   []node     `xml:",any"`
}

func (n node) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

// all is every element called name in n.
func (n node) all(name string) (out []node) {
	for _, c := range n.Nodes {
		if c.XMLName.Local == name {
			out = append(out, c)
		}
		out = append(out, c.all(name)...)
	}
	return out
}

func wxs(t *testing.T) node {
	t.Helper()
	raw, err := os.ReadFile("windows/tradecraft.wxs")
	if err != nil {
		t.Fatal(err)
	}
	var n node
	if err := xml.Unmarshal(raw, &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Windows Installer knows every version of TradeCraft by this id. With another one an update would install
// beside the old version.
func TestTheUpgradeCodeNeverChanges(t *testing.T) {
	const upgradeCode = "F0B58316-5265-4900-B740-14DBFB2AB58E"
	if got := wxs(t).all("Package")[0].attr("UpgradeCode"); got != upgradeCode {
		t.Errorf("the UpgradeCode is %s; it must stay %s", got, upgradeCode)
	}
}

func TestTheMSIIsPerUser(t *testing.T) {
	p := wxs(t).all("Package")[0]
	if p.attr("Scope") != "perUser" || p.attr("Manufacturer") != "TradeCraft contributors" {
		t.Errorf("scope %q, manufacturer %q", p.attr("Scope"), p.attr("Manufacturer"))
	}
	raw, _ := os.ReadFile("windows/tradecraft.wxs")
	for _, bad := range []string{"elevated", "HKLM", "HKMU", "ProgramFiles", "ALLUSERS"} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("the .wxs mentions %s", bad)
		}
	}
}

// The launcher passes INSTALLFOLDER and reads the uninstall entry's InstallLocation.
func TestTheInstallFolderIdIsINSTALLFOLDER(t *testing.T) {
	for _, std := range wxs(t).all("StandardDirectory") {
		if std.attr("Id") != "LocalAppDataFolder" {
			t.Errorf("a folder is made under %s", std.attr("Id"))
		}
		programs := std.Nodes[0]
		if programs.attr("Name") == "Programs" && programs.Nodes[0].attr("Id") == "INSTALLFOLDER" && programs.Nodes[0].attr("Name") == "TradeCraft" {
			return
		}
	}
	t.Error(`INSTALLFOLDER is not %LocalAppData%\Programs\TradeCraft`)
}

func TestARPInstallLocationIsSet(t *testing.T) {
	for _, s := range wxs(t).all("SetProperty") {
		if s.attr("Id") == "ARPINSTALLLOCATION" && s.attr("Value") == "[INSTALLFOLDER]" && s.attr("After") == "CostFinalize" {
			return
		}
	}
	t.Error("ARPINSTALLLOCATION is not set to the install folder")
}

func TestEveryComponentHasAnHKCUKeyPath(t *testing.T) {
	cs := wxs(t).all("Component")
	if len(cs) == 0 {
		t.Fatal("no components")
	}
	for _, c := range cs {
		keys := 0
		for _, r := range c.all("RegistryValue") {
			if r.attr("KeyPath") == "yes" && r.attr("Root") == "HKCU" {
				keys++
			}
		}
		if keys != 1 || c.attr("Guid") == "" {
			t.Errorf("component %s has %d key paths under HKCU and the GUID %q", c.attr("Id"), keys, c.attr("Guid"))
		}
	}
}

// The release candidate and the final release have one version in Windows Installer's eyes.
func TestTheSameVersionUpgrades(t *testing.T) {
	m := wxs(t).all("MajorUpgrade")
	if len(m) != 1 || m[0].attr("AllowSameVersionUpgrades") != "yes" || m[0].attr("DowngradeErrorMessage") == "" {
		t.Errorf("MajorUpgrade is %+v", m)
	}
}

// Settings › Apps offers only Uninstall: Modify would only run a repair, and there is nothing to choose.
func TestSettingsOffersOnlyUninstall(t *testing.T) {
	want := map[string]bool{"ARPNOMODIFY": true, "ARPNOREPAIR": true}
	for _, p := range wxs(t).all("Property") {
		if want[p.attr("Id")] && p.attr("Value") == "1" {
			delete(want, p.attr("Id"))
		}
	}
	if len(want) > 0 {
		t.Errorf("not set to 1: %v", want)
	}
}

// A silent install must not restart the PC by itself, which is Windows Installer's default.
func TestTheMSINeverRestartsThePC(t *testing.T) {
	for _, p := range wxs(t).all("Property") {
		if p.attr("Id") == "REBOOT" && p.attr("Value") == "ReallySuppress" {
			return
		}
	}
	t.Error("the MSI doesn't set REBOOT to ReallySuppress")
}

func TestTheShortcutCarriesTheAUMID(t *testing.T) {
	p := wxs(t).all("ShortcutProperty")
	if len(p) != 1 || p[0].attr("Key") != "System.AppUserModel.ID" || p[0].attr("Value") != "$(BundleId)" {
		t.Errorf("the shortcut's properties are %+v", p)
	}
}

func TestNothingUnderTheDataFolder(t *testing.T) {
	n := wxs(t)
	for _, name := range []string{"StandardDirectory", "Directory", "Component", "RemoveFolder", "RemoveFile", "RemoveFolderEx"} {
		for _, e := range n.all(name) {
			for _, a := range e.Attrs {
				if a.Value == "AppDataFolder" {
					t.Errorf("%s %s touches the data folder's parent", name, e.attr("Id"))
				}
			}
		}
	}
}

// pwsh runs one of the scripts from the repository's root.
func pwsh(t *testing.T, env []string, script string, args ...string) (string, error) {
	t.Helper()
	exe, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("pwsh is not installed")
	}
	cmd := exec.Command(exe, append([]string{"-NoProfile", "-NonInteractive", "-File", filepath.Join("build", "release", "windows", script)}, args...)...)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(append(os.Environ(), "NO_COLOR=1"), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// The launcher and the app look for the files beside the exe, so nothing is in a folder.
func TestThePortableZipHasTheExeAtTheTop(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "some.exe")
	if err := os.WriteFile(exe, []byte("the program"), 0o755); err != nil {
		t.Fatal(err)
	}
	var first []byte
	for _, sub := range []string{"one", "two"} {
		out := filepath.Join(dir, sub)
		if msg, err := pwsh(t, []string{"SOURCE_DATE_EPOCH=1765700000"}, "package.ps1", "-Zip", "-Version", "0.1.0-rc.1", "-Arch", "arm64", "-Exe", exe, "-Out", out); err != nil {
			t.Fatalf("%v\n%s", err, msg)
		}
		path := filepath.Join(out, "tradecraft-0.1.0-rc.1-windows-arm64-portable.zip")
		z, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, f := range z.File {
			names = append(names, f.Name)
		}
		z.Close()
		slices.Sort(names)
		want := []string{"LICENSE-APACHE", "LICENSE-MIT", "NOTICE", "THIRD_PARTY_NOTICES.txt", "portable.txt", "tradecraft.exe"}
		if !slices.Equal(names, want) {
			t.Errorf("the zip holds %q, want %q", names, want)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if first == nil {
			first = b
		} else if string(first) != string(b) {
			t.Error("a second run gives other bytes")
		}
	}
}

func TestPackageRefusesWhatItCantName(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(exe, nil, 0o755)
	for name, args := range map[string][]string{
		"neither kind":     {"-Version", "0.1.0", "-Arch", "x64", "-Exe", exe, "-Out", "x"},
		"a bad version":    {"-Zip", "-Version", "0.1.0;x", "-Arch", "x64", "-Exe", exe, "-Out", "x"},
		"a missing exe":    {"-Zip", "-Version", "0.1.0", "-Arch", "x64", "-Exe", exe + "x", "-Out", "x"},
		"an MSI, no WiX":   {"-Msi", "-Version", "0.1.0", "-Arch", "x64", "-Exe", exe, "-Out", t.TempDir()},
		"an unknown arch":  {"-Zip", "-Version", "0.1.0", "-Arch", "x86", "-Exe", exe, "-Out", "x"},
		"too high a minor": {"-Msi", "-Version", "0.256.0", "-Arch", "x64", "-Exe", exe, "-Out", t.TempDir(), "-Wix", "wix", "-BundleId", "io.x"},
	} {
		if out, err := pwsh(t, nil, "package.ps1", args...); err == nil {
			t.Errorf("%s was accepted:\n%s", name, out)
		}
	}
}

// Only `none` is written. Another backend fails: a release must not say it is signed when it isn't.
func TestSigningKnowsOnlyNone(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "x.exe")
	os.WriteFile(exe, []byte("x"), 0o755)
	if out, err := pwsh(t, nil, "sign.ps1", "-Backend", "none", exe); err != nil || !strings.Contains(out, "Not signed") {
		t.Errorf("none: %v\n%s", err, out)
	}
	for _, b := range []string{"signpath", "azure", "certificate", "None"} {
		if out, err := pwsh(t, nil, "sign.ps1", "-Backend", b, exe); err == nil {
			t.Errorf("%s was accepted:\n%s", b, out)
		}
	}
	if _, err := pwsh(t, nil, "sign.ps1", "-Backend", "none", exe+"x"); err == nil {
		t.Error("a missing file was accepted")
	}
}

func TestTheInstallTestRunsOnActionsOnlyAndWantsItsFiles(t *testing.T) {
	msi := filepath.Join(t.TempDir(), "x.msi")
	args := []string{"-Msi", msi, "-Msi2", msi, "-Older", msi, "-Release", msi, "-ReleaseVersion", "0.1.0", "-BundleId", "io.x", "-Logs", t.TempDir()}
	if out, err := pwsh(t, []string{"GITHUB_ACTIONS=true"}, "install-test.ps1", args...); err == nil || !strings.Contains(out, "is not there") {
		t.Errorf("a missing MSI: %v\n%s", err, out)
	}
	os.WriteFile(msi, []byte("x"), 0o644)
	result := filepath.Join(t.TempDir(), "x64.txt")
	if out, err := pwsh(t, []string{"GITHUB_ACTIONS="}, "install-test.ps1", append(args, "-AppOpen", "-Result", result)...); err == nil || !strings.Contains(out, "GitHub Actions only") {
		t.Errorf("outside Actions: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(result); !strings.HasPrefix(string(got), "failed: ") {
		t.Errorf("the result of a test that stopped is %q", got)
	}
}

// A failed check of the installer and a test that hung on a live runner fail the job; a runner that died and
// sent nothing doesn't, and each says so.
func TestOpenResultTellsAFailedCheckFromADeadRunner(t *testing.T) {
	for _, c := range []struct {
		x64, want string
		fails     bool
	}{
		{"passed\r\n", "- x64: passed", false},
		{"failed: the uninstall entry is gone; 1 checks failed\r\n", "the installer's checks failed", true},
		{"unfinished\r\n", "the test hung", true},
		{"", "- x64: no result. The runner died", false},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "arm64.txt"), []byte("passed\n"), 0o644)
		if c.x64 != "" {
			os.WriteFile(filepath.Join(dir, "x64.txt"), []byte(c.x64), 0o644)
		}
		summary := filepath.Join(dir, "summary")
		cmd := exec.Command("bash", filepath.Join("windows", "open-result.sh"), dir, "x64", "arm64")
		cmd.Env = append(os.Environ(), "GITHUB_STEP_SUMMARY="+summary)
		out, err := cmd.CombinedOutput()
		said, _ := os.ReadFile(summary)
		if (err != nil) != c.fails || !strings.Contains(string(said), c.want) || !strings.Contains(string(said), "- arm64: passed") {
			t.Errorf("%q: %v\n%s%s", c.x64, err, out, said)
		}
	}
}

// What go-winres reads: the icon is the committed one, and the manifest asks for no administrator.
func TestTheExesResources(t *testing.T) {
	dir := filepath.Join("..", "..", "cmd", "tradecraft-desktop", "winres")
	raw, err := os.ReadFile(filepath.Join(dir, "winres.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Icon     map[string]map[string]string         `json:"RT_GROUP_ICON"`
		Manifest map[string]map[string]map[string]any `json:"RT_MANIFEST"`
		Version  map[string]map[string]struct {
			Info map[string]map[string]string `json:"info"`
		} `json:"RT_VERSION"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(r.Icon["#1"]["0000"]))); err != nil {
		t.Error(err)
	}
	m := r.Manifest["#1"]["0409"]
	if m["execution-level"] != "as invoker" || m["dpi-awareness"] != "per monitor v2" || m["long-path-aware"] != true || m["minimum-os"] != "win10" {
		t.Errorf("the manifest is %v", m)
	}
	v := r.Version["#1"]["0000"].Info["0409"]
	if v["ProductName"] != "TradeCraft" || v["CompanyName"] != "TradeCraft contributors" || v["OriginalFilename"] != "tradecraft.exe" {
		t.Errorf("the version resource is %v", v)
	}
}

// Nothing is signed on Windows yet, so its jobs read no secret and name no environment, and a failed
// install test stops the release.
func TestWorkflowWindowsJobs(t *testing.T) {
	raw, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	wf := string(raw)
	// msi-open-test can kill GitHub's runner, so nothing waits for it and its failure doesn't count.
	for _, job := range []string{"msi-open-test", "msi-open-result"} {
		_, body, ok := strings.Cut(wf, "\n  "+job+":\n")
		if !ok || !strings.Contains(body[:strings.Index(body, "steps:")], "    continue-on-error: true\n") {
			t.Errorf("job %s is missing or can fail the run", job)
		}
		for _, needs := range regexp.MustCompile(`(?m)^    needs: \[(.*)\]$`).FindAllStringSubmatch(wf, -1) {
			if slices.Contains(strings.Split(needs[1], ", "), job) && needs[1] != "windows, msi-open-test" {
				t.Errorf("a job needs %s: [%s]", job, needs[1])
			}
		}
	}
	for _, job := range []string{"windows", "msi-test"} {
		_, body, ok := strings.Cut(wf, "\n  "+job+":\n")
		if !ok {
			t.Errorf("no job %s", job)
			continue
		}
		if end := regexp.MustCompile(`(?m)^  [a-z#]`).FindStringIndex(body); end != nil {
			body = body[:end[0]]
		}
		if strings.Contains(body, "secrets.") || strings.Contains(body, "environment:") {
			t.Errorf("job %s reads a secret or names an environment, and nothing signs", job)
		}
		if !regexp.MustCompile(`collect:\n    needs: \[[^\]]*\b` + job + `\b`).MatchString(wf) {
			t.Errorf("collect does not need %s", job)
		}
	}
	if !strings.Contains(wf, "WINDOWS_SIGNING: ${{ vars.WINDOWS_SIGNING || 'none' }}\n") {
		t.Error("WINDOWS_SIGNING is not the repository variable, none by default")
	}
}

// The state the install test starts TradeCraft on is one the app itself could have saved: its top-level
// chart is the open layout's, so the app doesn't take it for a file from a version without layouts and set
// it aside as state.json.bad-<time>. The test is about a user's ordinary state.
func TestTheInstallTestStartsOnAnOrdinaryState(t *testing.T) {
	raw, err := os.ReadFile("windows/install-test.ps1")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)'state\.json'\), @'\r?\n(.*?)\r?\n'@`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("install-test.ps1 writes no state.json")
	}
	st, err := state.Parse(m[1])
	if err != nil {
		t.Fatal(err)
	}
	if !st.HasLayouts() || !state.MirrorIsDerived(st) {
		c := st.Clone()
		state.DeriveMirror(c)
		b, _ := c.Marshal()
		t.Errorf("the state's top level is not its open layout's; with it, it is\n%s", b)
	}
}
