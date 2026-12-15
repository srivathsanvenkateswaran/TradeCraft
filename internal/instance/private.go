package instance

import (
	"io/fs"
	"os"
	"path/filepath"
)

// makePrivate takes the group's and everyone's rights off the data folder, the files in it and the
// imported files: they have webhooks, whose addresses are often secrets, and a person's charts and trades.
// Files from before TradeCraft made them its owner's only are there too. What can't be changed (a file
// system without modes, another owner's file) stays as it is, and links are left alone. On Windows the
// folder's own access list decides, and this does nothing.
func makePrivate(dataDir string) {
	own := func(path string, info fs.FileInfo) {
		if m := info.Mode(); (m.IsRegular() || m.IsDir()) && m.Perm()&0o077 != 0 {
			os.Chmod(path, m.Perm()&^0o077)
		}
	}
	if info, err := os.Stat(dataDir); err == nil { // the folder itself may be reached through a link
		own(dataDir, info)
	}
	for _, dir := range []string{dataDir, filepath.Join(dataDir, "imports")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() && e.Name() != "imports" {
				continue
			}
			if info, err := e.Info(); err == nil {
				own(filepath.Join(dir, e.Name()), info)
			}
		}
	}
}
