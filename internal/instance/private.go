package instance

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// The files with a person's data that TradeCraft writes in the data folder, by name: each with its temporary
// files and the copies it keeps of a damaged one. The lock files have nothing in them and aren't here: a
// process of another user has to open them to see who has the folder. A new file with a webhook, a key or
// a person's data needs its name here.
var (
	ownFile   = regexp.MustCompile(`^((alerts|alert-log|state|usage|pairing|secrets|desktop|tradecraft-app)\.json(\.bad-[0-9-]+|\.tmp-[0-9-]+|\.[0-9-]+(\.old)?\.tmp)?|feeds\.json(\.imported)?)$`)
	ownImport = regexp.MustCompile(`^[A-Z0-9_]{1,30}\.csv$`) // as imports.CleanName names them
)

// makePrivate takes the group's and everyone's rights off TradeCraft's own files in the data folder and off
// the imports: they have webhooks, whose addresses are often secrets, and a person's charts and trades.
// Files from before TradeCraft made them its owner's only are there too. Other files in the folder aren't
// touched, nor are links. The folder itself is made private too, unless QT_DATA_DIR names it: then it may be
// shared on purpose (see noteShared). What changed is one line in the log. What can't be changed (a file
// system without modes, another owner's file) stays as it is. On Windows the folder's own access list
// decides, and this does nothing.
func makePrivate(dataDir string) {
	if runtime.GOOS == "windows" {
		return
	}
	var changed []string
	own := func(name string, info fs.FileInfo) {
		m := info.Mode()
		if (m.IsRegular() || m.IsDir()) && m.Perm()&0o077 != 0 && os.Chmod(filepath.Join(dataDir, name), m.Perm()&^0o077) == nil {
			changed = append(changed, name)
		}
	}
	if info, err := os.Stat(dataDir); err == nil && !named(dataDir) { // it may be reached through a link
		own(".", info)
	}
	for dir, ours := range map[string]*regexp.Regexp{".": ownFile, "imports": ownImport} {
		info, err := os.Lstat(filepath.Join(dataDir, dir))
		if err != nil || dir != "." && !info.IsDir() {
			continue
		}
		if dir != "." {
			own(dir, info)
		}
		entries, _ := os.ReadDir(filepath.Join(dataDir, dir))
		for _, e := range entries {
			if !ours.MatchString(e.Name()) || !e.Type().IsRegular() {
				continue
			}
			if info, err := e.Info(); err == nil {
				own(filepath.Join(dir, e.Name()), info)
			}
		}
	}
	if len(changed) > 0 {
		log.Printf("only your user can use these in %s now: %s", dataDir, strings.Join(changed, ", "))
	}
}

// noteShared says in the log that others can use the data folder, which makePrivate left as it is.
func noteShared(dataDir string) {
	if runtime.GOOS == "windows" || !named(dataDir) {
		return
	}
	if info, err := os.Stat(dataDir); err == nil && info.Mode().Perm()&0o077 != 0 {
		log.Printf("other users of this computer can open the data folder %s (%v). QT_DATA_DIR names it, so TradeCraft leaves it that way; chmod 700 makes it yours only", dataDir, info.Mode().Perm())
	}
}

// named reports whether dataDir is the folder in QT_DATA_DIR.
func named(dataDir string) bool {
	env := os.Getenv("QT_DATA_DIR")
	if env == "" {
		return false
	}
	a, err := filepath.Abs(env)
	b, err2 := filepath.Abs(dataDir)
	return err == nil && err2 == nil && a == b
}
