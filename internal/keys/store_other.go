//go:build !linux && !windows

package keys

import (
	"errors"
	"os/exec"
	"runtime"

	"github.com/zalando/go-keyring"
)

// storeAvailable: macOS has the login keychain; on the rest nothing was tried, so the file is used.
func storeAvailable() bool { return runtime.GOOS == "darwin" }

// noStore is whether err says that there is no credential store, rather than one that refused.
func noStore(err error) bool {
	return errors.Is(err, keyring.ErrUnsupportedPlatform) || errors.Is(err, exec.ErrNotFound)
}
