package keys

import (
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/zalando/go-keyring"
)

// storeAvailable is whether the session has a Secret Service: one that runs, or that the bus starts when it
// is asked. It is asked once, and asks the bus only: nothing is unlocked.
var storeAvailable = sync.OnceValue(func() bool {
	// Without an address godbus would start a bus of its own with dbus-launch.
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		if _, err := os.Stat(fmt.Sprintf("/run/user/%d/bus", os.Getuid())); err != nil {
			return false
		}
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	const name = "org.freedesktop.secrets"
	var running bool
	if conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, name).Store(&running) == nil && running {
		return true
	}
	var startable []string
	conn.BusObject().Call("org.freedesktop.DBus.ListActivatableNames", 0).Store(&startable)
	return slices.Contains(startable, name)
})

// noStore is whether err says that the session has no credential store, rather than one that refused.
func noStore(err error) bool {
	if errors.Is(err, keyring.ErrUnsupportedPlatform) {
		return true
	}
	var de dbus.Error
	var dp *dbus.Error
	name := ""
	if errors.As(err, &de) {
		name = de.Name
	} else if errors.As(err, &dp) {
		name = dp.Name
	}
	switch name {
	case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.NoServer", "org.freedesktop.DBus.Error.Spawn.ServiceNotFound",
		"org.freedesktop.DBus.Error.Spawn.ExecFailed", "org.freedesktop.DBus.Error.Spawn.ChildExited":
		return true
	}
	var oe *net.OpError
	return errors.As(err, &oe) || errors.Is(err, os.ErrNotExist)
}
