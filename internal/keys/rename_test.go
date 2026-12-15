package keys

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// busy makes the first two renames to a name that ends in to fail, as Windows does while someone has the file open.
func busy(t *testing.T, to string) (left *int) {
	t.Helper()
	old, n := rename, 2
	t.Cleanup(func() { rename = old })
	rename = func(from, dest string) error {
		if n > 0 && strings.HasSuffix(dest, to) {
			n--
			return &os.LinkError{Op: "rename", Old: from, New: dest, Err: errors.New("used by another process")}
		}
		return old(from, dest)
	}
	return &n
}

func TestAKeyIsStoredWhenItsFileIsOpenForAMoment(t *testing.T) {
	k := fileOnly(t, t.TempDir())
	left := busy(t, File)
	if err := k.Set("finnhub", map[string]string{"token": "xyz"}); err != nil || *left != 0 {
		t.Errorf("%v, %d refusals left", err, *left)
	}
}

func TestFeedsAreImportedWhenTheirFileIsOpenForAMoment(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "feeds.json")
	if err := os.WriteFile(file, []byte(`{"oanda":{"token":"abc","account":"live"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	k := fileOnly(t, dir)
	left := busy(t, ".imported")
	moved, err := ImportFeeds(k, dir)
	if err != nil || len(moved) != 1 || *left != 0 {
		t.Errorf("moved %v: %v, %d refusals left", moved, err, *left)
	}
	if _, err := os.Stat(file + ".imported"); err != nil {
		t.Error(err)
	}
}
