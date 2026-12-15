// Command release owns the rules of a release that a script could get wrong: the names of the files, the
// list a release must hold, the checksums, build-info.json and the check that compares a folder with the
// list. The release workflow calls it instead of spelling a name itself:
//
//	go run ./build/release name -app tradecraft-server -os linux -arch armv7 -version 0.1.0
//	go run ./build/release expected -version 0.1.0 -families server,cli
//	go run ./build/release info -out out/build-info.json -version 0.1.0 -commit <sha> -page internal/webapp/dist/build.json
//	go run ./build/release sums out
//	go run ./build/release check -version 0.1.0 -families server,cli out
//
// The families are macos, windows, linux (the desktop app on each), server and cli. check wants exactly the
// expected files plus SHA256SUMS.txt and build-info.json, so run info and sums before it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("a command is needed: name, expected, info, sums or check")
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	switch cmd {
	case "name":
		app := fs.String("app", "", "tradecraft, tradecraft-server or tradecraft-cli")
		os := fs.String("os", "", "macos, windows or linux")
		arch := fs.String("arch", "", "the arch token of the name")
		kind := fs.String("kind", "", "the extension, such as dmg or portable.zip (default for the server and CLI: zip, or tar.gz on Linux)")
		version := fs.String("version", "", "the version, without a v")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if err := noArgs(fs); err != nil {
			return err
		}
		if *app == "" || *os == "" || *arch == "" || *version == "" {
			return errors.New("name needs -app, -os, -arch and -version")
		}
		if *kind == "" {
			*kind = DefaultKind(*os)
		}
		a := Asset{App: *app, Version: *version, OS: *os, Arch: *arch, Kind: *kind}
		if !slices.Contains(Expected(*version, AllFamilies), a) {
			return fmt.Errorf("no release holds %s: that is not a program, system, architecture and kind of a release", a.Name())
		}
		name := a.Name()
		if !validName(name) {
			return fmt.Errorf("%q has a character the launcher refuses", name)
		}
		fmt.Fprintln(out, name)
	case "expected":
		version := fs.String("version", "", "the version, without a v")
		families := fs.String("families", strings.Join(AllFamilies, ","), "comma-separated families")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if err := noArgs(fs); err != nil {
			return err
		}
		fam, err := parseFamilies(*families)
		if err != nil {
			return err
		}
		if *version == "" {
			return errors.New("expected needs -version")
		}
		for _, a := range Expected(*version, fam) {
			fmt.Fprintln(out, a.Name())
		}
	case "info":
		path := fs.String("out", "", "the file to write")
		version := fs.String("version", "", "the version, without a v")
		commit := fs.String("commit", "", "the commit built")
		page := fs.String("page", "", "the page's dist/build.json")
		mac := fs.Bool("mac-signed", false, "the macOS app is Developer ID signed and notarised")
		win := fs.String("windows-signing", "none", "none, signpath, azure or certificate")
		if err := fs.Parse(args); err != nil {
			return err
		}
		if err := noArgs(fs); err != nil {
			return err
		}
		if *path == "" || *page == "" {
			return errors.New("info needs -out and -page")
		}
		hash, err := PageHash(*page)
		if err != nil {
			return err
		}
		return WriteBuildInfo(*path, BuildInfo{Version: *version, Commit: *commit, Go: runtime.Version(),
			PageSHA256: hash, MacSigned: *mac, WindowsSigning: *win})
	case "sums":
		if err := fs.Parse(args); err != nil {
			return err
		}
		if fs.NArg() != 1 {
			return errors.New("sums needs one folder")
		}
		return WriteSums(fs.Arg(0))
	case "check":
		version := fs.String("version", "", "the version, without a v")
		families := fs.String("families", strings.Join(AllFamilies, ","), "comma-separated families")
		if err := fs.Parse(args); err != nil {
			return err
		}
		fam, err := parseFamilies(*families)
		if err != nil {
			return err
		}
		if *version == "" || fs.NArg() != 1 {
			return errors.New("check needs -version and one folder")
		}
		if err := Check(fs.Arg(0), *version, fam); err != nil {
			return err
		}
		fmt.Fprintf(out, "%s holds the %d expected files of %s, SHA256SUMS.txt and build-info.json\n",
			fs.Arg(0), len(Expected(*version, fam)), *version)
	default:
		return fmt.Errorf("unknown command %q: name, expected, info, sums or check", cmd)
	}
	return nil
}

func parseFamilies(s string) ([]string, error) {
	var out []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if !contains(AllFamilies, f) {
			return nil, fmt.Errorf("unknown family %q: %s", f, strings.Join(AllFamilies, ", "))
		}
		out = append(out, f)
	}
	return out, nil
}

// noArgs refuses what the flags did not take. Go's parser stops at the first argument that is not a flag, so
// "-mac-signed true -windows-signing azure" would otherwise set the first flag and ignore the rest.
func noArgs(fs *flag.FlagSet) error {
	if fs.NArg() != 0 {
		return fmt.Errorf("%s takes no arguments besides its flags, but got %q (a boolean flag takes no value: -mac-signed, or -mac-signed=false)", fs.Name(), fs.Args())
	}
	return nil
}
