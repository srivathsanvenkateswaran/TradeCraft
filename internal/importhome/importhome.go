// Package importhome brings an earlier TradeCraft folder into a new, empty home: the first run of an
// installed copy offers it (internal/desktop/shell's first-run screen). It copies and never moves or merges:
// the earlier folder, its keychain items included, is left exactly as it was, and a home that already has a
// state.json is never written into.
//
// The data files and the custom indicators are copied as files. Keys are not: in the credential store they are
// items under the earlier folder's own id, so each is read there and stored again through the new home's key
// store (internal/keys), which writes secrets.json itself, readable by its owner only, when it has no
// credential store. A key that can't be read, because the user declined the store's question, is named in the
// report for the user to enter again.
package importhome

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"tradecraft/internal/instance"
	"tradecraft/internal/keys"
	"tradecraft/internal/paths"
)

var (
	// ErrNotTradeCraft is Source's refusal of a folder that holds no TradeCraft data.
	ErrNotTradeCraft = errors.New("that folder isn't a TradeCraft folder: pick the folder that holds TradeCraft's data folder, or the data folder itself")
	// ErrHasState is Import's refusal of a home that has data already.
	ErrHasState = errors.New("this TradeCraft already has its own data, so nothing was imported into it")
)

// stateFile is what makes a folder TradeCraft's.
const stateFile = "state.json"

// FromFile is the note an import leaves in the new data folder: where from, and when.
const FromFile = "imported-from.txt"

// left is what an import doesn't copy from data/: the lock and the running app's file belong to the folder; the
// pairing's browsers pair again with the new folder, whose cookie name differs; secrets.json is written by the new
// folder's key store; the cache is fetched again.
var left = []string{instance.LockFile, instance.File, "pairing.json", keys.File, FromFile}

// Source finds the home inside a picked folder: the folder itself when it holds data/state.json, its parent
// when it is a data folder holding state.json; else ErrNotTradeCraft.
func Source(picked string) (root string, err error) {
	dir, err := filepath.Abs(picked)
	if err != nil {
		return "", ErrNotTradeCraft
	}
	if isFile(filepath.Join(dir, "data", stateFile)) {
		return dir, nil
	}
	if strings.EqualFold(filepath.Base(dir), "data") && isFile(filepath.Join(dir, stateFile)) {
		return filepath.Dir(dir), nil
	}
	return "", ErrNotTradeCraft
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// Report is what an import did: the folder it came from, the files it copied (slash paths under the home, such as
// "data/state.json"), the providers whose keys came along, and those whose keys have to be entered again.
type Report struct {
	From        string
	Files       []string
	Keys        []string
	KeysToEnter []string
}

// Import copies data/*.json, data/imports/ and custom/*.js from root into to, but not data/cache, the lock,
// tradecraft-app.json, pairing.json (browsers pair again with the new folder, whose cookie name differs) or
// secrets.json; copies each stored key from root's key store into to's, which open opens (to's store writes
// secrets.json itself, at 0600, when it has no OS store); writes data/imported-from.txt ("<root>\n<RFC 3339
// time>\n"); and refuses with ErrHasState when to already has data/state.json. state.json is copied last, so an
// import that stops half way leaves a home that a second try may still import into. The caller holds to's lock.
//
// root's keys are read with a key store of its own that writes nothing, and waits for a user who is asked to
// unlock the credential store.
func Import(root string, to paths.Home, now time.Time, open func(paths.Home) (*keys.Keys, error)) (Report, error) {
	r := Report{From: root}
	src := filepath.Join(root, "data")
	if isFile(filepath.Join(to.DataDir, stateFile)) {
		return r, ErrHasState
	}
	if sameDir(src, to.DataDir) || sameDir(root, to.Root) {
		return r, errors.New("that is this TradeCraft's own folder")
	}
	if !isFile(filepath.Join(src, stateFile)) {
		return r, ErrNotTradeCraft
	}
	if err := to.Ensure(); err != nil {
		return r, err
	}
	custom := to.CustomDir
	if custom == "" {
		custom = filepath.Join(to.Root, "custom")
	}

	var files [][2]string // from, to
	var names []string
	add := func(from, dst, name string) { files = append(files, [2]string{from, dst}); names = append(names, name) }
	entries, err := os.ReadDir(src)
	if err != nil {
		return r, err
	}
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, ".json") && !slices.Contains(left, n) && n != stateFile {
			add(filepath.Join(src, n), filepath.Join(to.DataDir, n), "data/"+n)
		}
	}
	imports := filepath.Join(src, "imports")
	if fi, err := os.Stat(imports); err == nil && fi.IsDir() {
		err := filepath.WalkDir(imports, func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return err
			}
			add(p, filepath.Join(to.DataDir, rel), "data/"+filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return r, err
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, "custom")); err == nil {
		for _, e := range entries {
			if n := e.Name(); e.Type().IsRegular() && strings.HasSuffix(n, ".js") {
				add(filepath.Join(root, "custom", n), filepath.Join(custom, n), "custom/"+n)
			}
		}
	}

	keysTo, keysLeft, err := copyKeys(root, to, open)
	if err != nil {
		return r, err
	}
	r.Keys, r.KeysToEnter = keysTo, keysLeft

	add(filepath.Join(src, stateFile), filepath.Join(to.DataDir, stateFile), "data/"+stateFile)
	for i, f := range files {
		if err := copyFile(f[0], f[1]); err != nil {
			return r, fmt.Errorf("couldn't copy %s: %w", names[i], err)
		}
		r.Files = append(r.Files, names[i])
	}
	note := root + "\n" + now.UTC().Format(time.RFC3339) + "\n"
	if err := os.WriteFile(filepath.Join(to.DataDir, FromFile), []byte(note), 0o600); err != nil {
		return r, err
	}
	slices.Sort(r.Files)
	return r, nil
}

// copyKeys stores each key of root's data folder in to's store, and says which providers came along and which
// have a field that couldn't be read or stored.
func copyKeys(root string, to paths.Home, open func(paths.Home) (*keys.Keys, error)) (copied, toEnter []string, err error) {
	srcData := filepath.Join(root, "data")
	src, err := keys.Open(keys.Options{DataDir: srcData, ID: instance.DirID(srcData), Patient: true, ReadOnly: true})
	if err != nil {
		// A secrets.json that can't be read: its keys are to be entered again, whichever they were.
		return nil, nil, nil
	}
	defer src.Close()
	providers := src.Providers()
	if len(providers) == 0 {
		return nil, nil, nil
	}
	dst, err := open(to)
	if err != nil {
		return nil, nil, fmt.Errorf("the new folder's keys: %w", err)
	}
	defer dst.Close()
	for _, p := range providers {
		fields, ok := map[string]string{}, true
		for _, f := range src.Fields(p) {
			v, got := src.Stored(p, f)
			if !got {
				ok = false
				continue
			}
			fields[f] = v
		}
		if len(fields) > 0 {
			if err := dst.Set(p, fields); err != nil {
				ok = false
			}
		}
		if ok && len(fields) > 0 {
			copied = append(copied, p)
		} else {
			toEnter = append(toEnter, p)
		}
	}
	return copied, toEnter, nil
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

// copyFile copies a file for its owner only, through a temporary file beside it.
func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".importing"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}
