package barstore

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Adopt moves a store that an earlier version kept in old (an installed home's data/cache/bars) to dir, the
// OS's cache folder, once: at the start, while the caller holds the data folder's lock and before Open. It
// reports whether it moved anything. When dir already has a store, old is only removed: what it held can be
// fetched again. A move across volumes copies and then removes. old and dir that are one folder are left
// alone.
func Adopt(old, dir string) (moved bool, err error) {
	if sameFolder(old, dir) {
		return false, nil
	}
	if _, err := os.Stat(old); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if _, err := os.Stat(dir); err == nil {
		return false, os.RemoveAll(old)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return false, err
	}
	if err := os.Rename(old, dir); err == nil {
		return true, nil
	}
	// Another volume: copy into a folder beside dir, put it in place, then remove old.
	tmp := dir + ".moving"
	os.RemoveAll(tmp)
	if err := copyTree(old, tmp); err != nil {
		os.RemoveAll(tmp)
		return false, err
	}
	if err := os.Rename(tmp, dir); err != nil {
		os.RemoveAll(tmp)
		return false, err
	}
	return true, os.RemoveAll(old)
}

func sameFolder(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(to, rel)
		if d.IsDir() {
			return os.MkdirAll(dst, 0o700)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}
