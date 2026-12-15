package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// releaseFiles lists the regular files of a release folder, by name. A folder inside it is an error: a
// release has no subfolders, and a checksum of "a/b" would not verify beside the files.
func releaseFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if !e.Type().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", filepath.Join(dir, e.Name()))
		}
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names, nil
}

func fileSum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// WriteSums writes SHA256SUMS.txt into dir: one line "<hex>  <name>" for every file in it but the sums file
// itself, sorted by name, which `sha256sum -c` reads when run in dir.
func WriteSums(dir string) error {
	names, err := releaseFiles(dir)
	if err != nil {
		return err
	}
	var b strings.Builder
	for _, name := range names {
		if name == SumsFile {
			continue
		}
		sum, err := fileSum(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		fmt.Fprintf(&b, "%s  %s\n", sum, name)
	}
	return os.WriteFile(filepath.Join(dir, SumsFile), []byte(b.String()), 0o644)
}

// readSums parses SHA256SUMS.txt into name -> hex.
func readSums(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sums := map[string]string{}
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		sum, name, ok := strings.Cut(sc.Text(), "  ")
		if !ok || len(sum) != 64 || name == "" {
			return nil, fmt.Errorf("%s line %d is not \"<sha256>  <name>\"", SumsFile, n)
		}
		if _, dup := sums[name]; dup {
			return nil, fmt.Errorf("%s lists %s twice", SumsFile, name)
		}
		sums[name] = sum
	}
	return sums, sc.Err()
}

// Check compares dir with what a release of version holds for the families: exactly the expected assets,
// SHA256SUMS.txt and build-info.json, every name made of the launcher's characters, a checksum line for
// every file that matches it, and a build-info.json of the same version. It reports every difference.
func Check(dir, version string, families []string) error {
	var errs []error
	names, err := releaseFiles(dir)
	if err != nil {
		return err
	}
	want := map[string]bool{SumsFile: true, InfoFile: true}
	for _, a := range Expected(version, families) {
		want[a.Name()] = true
	}
	have := map[string]bool{}
	for _, n := range names {
		have[n] = true
		if !validName(n) {
			errs = append(errs, fmt.Errorf("%q has a character the launcher refuses", n))
		}
		if !want[n] {
			errs = append(errs, fmt.Errorf("unexpected file %s", n))
		}
	}
	var missing []string
	for n := range want {
		if !have[n] {
			missing = append(missing, n)
		}
	}
	slices.Sort(missing)
	for _, n := range missing {
		errs = append(errs, fmt.Errorf("missing %s", n))
	}

	if have[SumsFile] {
		sums, err := readSums(filepath.Join(dir, SumsFile))
		if err != nil {
			errs = append(errs, err)
		} else {
			for _, n := range names {
				if n == SumsFile {
					continue
				}
				if st, err := os.Stat(filepath.Join(dir, n)); err == nil && st.Size() == 0 {
					errs = append(errs, fmt.Errorf("%s is empty", n))
				}
				got, ok := sums[n]
				if !ok {
					errs = append(errs, fmt.Errorf("%s has no line for %s", SumsFile, n))
					continue
				}
				if sum, err := fileSum(filepath.Join(dir, n)); err != nil {
					errs = append(errs, err)
				} else if sum != got {
					errs = append(errs, fmt.Errorf("%s does not match its line in %s", n, SumsFile))
				}
				delete(sums, n)
			}
			for n := range sums {
				errs = append(errs, fmt.Errorf("%s lists %s, which is not in the folder", SumsFile, n))
			}
		}
	}
	if have[InfoFile] {
		info, err := ReadBuildInfo(filepath.Join(dir, InfoFile))
		switch {
		case err != nil:
			errs = append(errs, err)
		case info.Version != version:
			errs = append(errs, fmt.Errorf("%s says version %s, not %s", InfoFile, info.Version, version))
		}
	}
	return errors.Join(errs...)
}
