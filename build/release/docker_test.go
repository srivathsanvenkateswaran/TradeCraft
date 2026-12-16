package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// serverArchive runs server/package.sh for app on os/arch with a stand-in binary and lists the archive.
func serverArchive(t *testing.T, app, goos, arch string) map[string]string {
	t.Helper()
	for _, tool := range []string{"bash", "go", "zip"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	os.WriteFile(bin, []byte("binary"), 0o755)
	cmd := exec.Command("bash", filepath.Join("build", "release", "server", "package.sh"), app, "1.2.3", goos, arch, bin, filepath.Join(tmp, "out"))
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = append(os.Environ(), "SOURCE_DATE_EPOCH=1765700000")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	archive := strings.TrimSpace(string(out))
	files := map[string]string{}
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		for _, f := range z.File {
			r, _ := f.Open()
			b, _ := io.ReadAll(r)
			r.Close()
			files[f.Name] = string(b)
		}
		return files
	}
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		files[h.Name] = string(b)
	}
	return files
}

// The server archives carry a README, and on Linux the systemd unit; the command line's carry neither.
func TestServerArchivesCarryTheReadmeAndTheUnit(t *testing.T) {
	linux := serverArchive(t, "tradecraft-server", "linux", "aarch64")
	top := "tradecraft-server-1.2.3-linux-aarch64/"
	readme, unit := linux[top+"README.txt"], linux[top+"tradecraft-server.service"]
	if readme == "" || unit == "" {
		t.Fatalf("the Linux server archive has %v", keys(linux))
	}
	want, _ := os.ReadFile(filepath.Join("server", "tradecraft-server.service"))
	if unit != string(want) {
		t.Error("the archive's unit isn't build/release/server/tradecraft-server.service")
	}
	win := serverArchive(t, "tradecraft-server", "windows", "x64")
	wtop := "tradecraft-server-1.2.3-windows-x64/"
	if win[wtop+"README.txt"] == "" {
		t.Errorf("the Windows server archive has no README.txt: %v", keys(win))
	}
	if _, ok := win[wtop+"tradecraft-server.service"]; ok {
		t.Error("the Windows server archive has the systemd unit")
	}
	cli := serverArchive(t, "tradecraft-cli", "linux", "x86_64")
	for name := range cli {
		if strings.HasSuffix(name, "README.txt") || strings.HasSuffix(name, ".service") {
			t.Errorf("the command line's archive has %s", name)
		}
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// The unit runs the server as its own user, with -host-pairing, its data in /var/lib/tradecraft and the
// rest of the system read-only. The README starts the unit's steps with creating that user.
func TestTheUnitAndTheReadme(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("server", "tradecraft-server.service"))
	if err != nil {
		t.Fatal(err)
	}
	unit := string(raw)
	for _, line := range []string{"User=tradecraft", "StateDirectory=tradecraft", "Environment=TRADECRAFT_ROOT=/var/lib/tradecraft",
		"ExecStart=/usr/local/bin/tradecraft-server -host 0.0.0.0 -host-pairing", "Restart=on-failure", "NoNewPrivileges=yes",
		"ProtectSystem=strict", "ProtectHome=yes", "WantedBy=multi-user.target", "CapabilityBoundingSet=", "PrivateDevices=yes",
		"ProtectKernelTunables=yes", "ProtectKernelModules=yes", "ProtectKernelLogs=yes", "ProtectControlGroups=yes",
		"RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX AF_NETLINK", "RestrictNamespaces=yes", "LockPersonality=yes",
		"SystemCallArchitectures=native", "UMask=0077"} {
		if !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(line) + `$`).MatchString(unit) {
			t.Errorf("the unit lacks %q", line)
		}
	}
	raw, err = os.ReadFile(filepath.Join("server", "README.txt"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(raw)
	steps := []string{"sudo useradd --system --home-dir /var/lib/tradecraft --shell /usr/sbin/nologin tradecraft",
		"sudo install -m 755 tradecraft-server /usr/local/bin/", "sudo cp tradecraft-server.service /etc/systemd/system/",
		"sudo systemctl enable --now tradecraft-server", "sudo journalctl -u tradecraft-server"}
	at := -1
	for _, s := range steps {
		i := strings.Index(readme, s)
		if i <= at {
			t.Errorf("the README hasn't %q after the step before it", s)
		}
		at = i
	}
	for _, s := range []string{"./tradecraft-server", "/pair", "host code", "systemd-journal", "adm", "systemctl restart tradecraft-server", "tradecraft-server keys set", "tradecraft-server pairing host-code",
		"https://srivathsanvenkateswaran.github.io/TradeCraft/"} {
		if !strings.Contains(readme, s) {
			t.Errorf("the README doesn't say %q", s)
		}
	}
	// The landing page shows the same steps.
	page, err := os.ReadFile(filepath.Join("..", "..", "site", "index.html.tmpl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range steps {
		if !strings.Contains(string(page), s) {
			t.Errorf("the landing page lacks %q", s)
		}
	}
}

// The image copies the release's binaries and compiles nothing, from a base pinned by digest. It runs as
// 65532 with -host-pairing, on every interface of the container, with its home in the volume and a health
// check.
func TestTheDockerfile(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("docker", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	df := string(raw)
	if !regexp.MustCompile(`(?m)^FROM gcr\.io/distroless/static-debian12:nonroot@sha256:[0-9a-f]{64}$`).MatchString(df) {
		t.Error("the base isn't distroless's static nonroot image pinned by digest")
	}
	if regexp.MustCompile(`(?m)^(RUN|ADD) `).MatchString(df) || strings.Count(df, "\nFROM ") != 1 {
		t.Error("the Dockerfile runs or fetches something, or has more than one stage")
	}
	for _, want := range []string{"COPY --chmod=755 dist/server/linux-${TARGETARCH}${TARGETVARIANT}/tradecraft-server /usr/local/bin/tradecraft-server",
		"TRADECRAFT_ROOT=/tradecraft", "HOST=0.0.0.0", "PORT=3777", "TC_HOST_PAIRING=1", "VOLUME /tradecraft", "EXPOSE 3777",
		"USER 65532:65532", `CMD ["/usr/local/bin/tradecraft-server", "health"]`, `ENTRYPOINT ["/usr/local/bin/tradecraft-server"]`,
		`org.opencontainers.image.licenses="MIT OR Apache-2.0"`, `org.opencontainers.image.source="https://github.com/srivathsanvenkateswaran/TradeCraft"`,
		`org.opencontainers.image.version="${VERSION}"`, "COPY --chown=65532:65532 home/ /tradecraft/"} {
		if !strings.Contains(df, want) {
			t.Errorf("the Dockerfile lacks %q", want)
		}
	}
}

// compose.yaml publishes on this computer's loopback only; compose.network.yaml on every interface, with
// TC_HOST_NAME for the name other machines type. The landing page's copy is compose.yaml's.
func TestTheComposeFiles(t *testing.T) {
	local, _ := os.ReadFile(filepath.Join("docker", "compose.yaml"))
	network, _ := os.ReadFile(filepath.Join("docker", "compose.network.yaml"))
	image := "image: ghcr.io/srivathsanvenkateswaran/tradecraft-server:latest"
	if !strings.Contains(string(local), image) || !strings.Contains(string(local), `- "127.0.0.1:3777:3777"`) ||
		!strings.Contains(string(local), "- tradecraft:/tradecraft") || strings.Contains(string(local), "TC_HOST_NAME") {
		t.Errorf("compose.yaml:\n%s", local)
	}
	if !strings.Contains(string(network), image) || !strings.Contains(string(network), `- "3777:3777"`) ||
		!strings.Contains(string(network), "TC_HOST_NAME:") || !strings.Contains(string(network), "host code") {
		t.Errorf("compose.network.yaml:\n%s", network)
	}
	page, _ := os.ReadFile(filepath.Join("..", "site", "testdata", "compose.yaml"))
	if string(page) != string(local) {
		t.Error("build/site/testdata/compose.yaml isn't compose.yaml")
	}
}

// stage.sh lays the archives out as the Dockerfile reads them, and refuses an archive that isn't one of a
// Linux server.
func TestStageLaysOutTheArchives(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	var archives []string
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	os.WriteFile(bin, []byte("binary"), 0o755)
	for _, arch := range []string{"x86_64", "aarch64", "armv7"} {
		cmd := exec.Command("bash", filepath.Join("build", "release", "server", "package.sh"), "tradecraft-server", "1.2.3", "linux", arch, bin, tmp)
		cmd.Dir = filepath.Join("..", "..")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		archives = append(archives, strings.TrimSpace(string(out)))
	}
	ctx := filepath.Join(tmp, "ctx")
	stage := func(args ...string) (string, error) {
		cmd := exec.Command("bash", append([]string{filepath.Join("build", "release", "docker", "stage.sh"), ctx}, args...)...)
		cmd.Dir = filepath.Join("..", "..")
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	if out, err := stage(archives...); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, f := range []string{"Dockerfile", "home/.keep", "dist/server/linux-amd64/tradecraft-server", "dist/server/linux-arm64/tradecraft-server",
		"dist/server/linux-armv7/tradecraft-server", "dist/doc/LICENSE-MIT", "dist/doc/LICENSE-APACHE", "dist/doc/NOTICE", "dist/doc/THIRD_PARTY_NOTICES.txt"} {
		st, err := os.Stat(filepath.Join(ctx, f))
		if err != nil {
			t.Errorf("%s: %v", f, err)
		} else if strings.HasPrefix(f, "dist/server/") && st.Mode().Perm() != 0o755 {
			t.Errorf("%s is %v", f, st.Mode())
		}
	}
	cli := strings.Replace(archives[0], "tradecraft-server-", "tradecraft-cli-", 1)
	if out, err := stage(cli); err == nil || !strings.Contains(out, "isn't a Linux server archive") {
		t.Errorf("a command-line archive: %v %s", err, out)
	}
}

// Every image the build pulls is pinned by digest: the base, and the BuildKit builder, which every
// `buildx create` takes from builder.sh. The Dockerfile names no frontend of its own to pull.
func TestTheBuildPullsOnlyPinnedImages(t *testing.T) {
	df, _ := os.ReadFile(filepath.Join("docker", "Dockerfile"))
	if regexp.MustCompile(`(?mi)^#\s*syntax\s*=`).Match(df) {
		t.Error("the Dockerfile pulls a frontend: drop its # syntax= line")
	}
	builder, err := os.ReadFile(filepath.Join("docker", "builder.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^buildkit=moby/buildkit:v[0-9.]+@sha256:[0-9a-f]{64}$`).Match(builder) ||
		!strings.Contains(string(builder), `--driver-opt "image=$buildkit"`) {
		t.Error("builder.sh doesn't pin BuildKit by digest")
	}
	for _, f := range []string{filepath.Join("docker", "build.sh"), filepath.Join("..", "..", ".github", "workflows", "publish.yml"),
		filepath.Join("..", "..", ".github", "workflows", "release.yml"), filepath.Join("..", "..", ".github", "workflows", "docker.yml")} {
		raw, _ := os.ReadFile(f)
		if strings.Contains(string(raw), "buildx create") {
			t.Errorf("%s creates a builder of its own: use builder.sh", f)
		}
	}
}

// latest.sh says whether a published version is to be tagged latest: a stable version that is the highest
// of the published stable releases, whatever order they were published in.
func TestLatestOnlyForTheHighestStableRelease(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	bin := t.TempDir()
	// A fake gh that lists the published stable releases' tags, as gh release list --json tagName -q does.
	fake := "#!/usr/bin/env bash\nprintf '%s\\n' v0.2.1 v0.10.0 v0.3.0 v0.9.9\n"
	os.WriteFile(filepath.Join(bin, "gh"), []byte(fake), 0o755)
	for _, c := range []struct {
		version, prerelease, want string
	}{
		{"0.10.0", "false", "true"},
		{"0.9.9", "false", "false"},  // published after 0.10.0
		{"0.2.1", "false", "false"},  // a patch of an old line
		{"0.11.0-rc.1", "true", "false"},
		{"0.10.0-rc.1", "false", "false"}, // a candidate published without the pre-release box
		{"0.10.0", "true", "false"},
	} {
		cmd := exec.Command("bash", filepath.Join("build", "release", "docker", "latest.sh"), c.version, c.prerelease)
		cmd.Dir = filepath.Join("..", "..")
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		out, err := cmd.Output()
		if err != nil || strings.TrimSpace(string(out)) != c.want {
			t.Errorf("%s (pre-release %s): %q %v, want %s", c.version, c.prerelease, out, err, c.want)
		}
	}
}
