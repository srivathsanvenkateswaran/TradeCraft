package keys

import (
	"errors"

	"github.com/zalando/go-keyring"
	"golang.org/x/sys/windows"
)

// storeAvailable: every session has the Credential Manager, or says otherwise when it is used (noStore).
func storeAvailable() bool { return true }

// noStore is whether err says that the session has no credential store, rather than one that refused: a
// service or a network logon has no set of credentials.
func noStore(err error) bool {
	return errors.Is(err, keyring.ErrUnsupportedPlatform) || errors.Is(err, windows.ERROR_NO_SUCH_LOGON_SESSION)
}
