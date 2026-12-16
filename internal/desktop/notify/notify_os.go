//go:build !js

package notify

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// appName is the application that a notification is from.
const appName = "TradeCraft"

// macNotifier shows a notification through AppleScript's display notification. run runs a program with
// its arguments, and is a test's fake.
type macNotifier struct {
	run func(name string, args ...string) error
}

func (m macNotifier) notify(title, body string) error {
	if err := m.run("osascript", macArgs(title, body)...); err != nil {
		return fmt.Errorf("notify: osascript: %w", err)
	}
	return nil
}

// macArgs is osascript's arguments for a notification. They go to the program as they are, through no
// shell; AppleScript reads the text in quotes, with its quotes and backslashes escaped.
func macArgs(title, body string) []string {
	return []string{"-e", "display notification " + appleString(body) + " with title " + appleString(title)}
}

// appleString is s as an AppleScript string literal.
func appleString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`, "\t", `\t`)
	return `"` + r.Replace(s) + `"`
}

// execCommand makes the command runProgram runs: exec.CommandContext, or a test's that fails it.
var execCommand = exec.CommandContext

// runProgram runs a program and waits for it, at most 10 s. The error has what it wrote, if it failed.
func runProgram(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := execCommand(ctx, name, args...).CombinedOutput()
	if err != nil && len(out) > 0 {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return err
}

// caller is a D-Bus object: dbus.BusObject, or a test's fake.
type caller interface {
	CallWithContext(ctx context.Context, method string, flags dbus.Flags, args ...any) *dbus.Call
}

// busTimeout is how long the notification service has to answer: one that hangs holds its caller no longer.
const busTimeout = 5 * time.Second

// busNotifier shows a notification through the org.freedesktop.Notifications service on the session bus.
// object finds the service's object.
type busNotifier struct {
	object func() (caller, error)
}

func (b busNotifier) notify(title, body string) error {
	obj, err := b.object()
	if err != nil {
		return fmt.Errorf("notify: the session bus: %w", err)
	}
	// Notify(app_name, replaces_id, app_icon, summary, body, actions, hints, expire_timeout), where an
	// expire_timeout of -1 leaves it to the server.
	ctx, cancel := context.WithTimeout(context.Background(), busTimeout)
	defer cancel()
	call := obj.CallWithContext(ctx, "org.freedesktop.Notifications.Notify", 0,
		appName, uint32(0), "", title, body, []string{}, map[string]dbus.Variant{}, int32(-1))
	if call.Err != nil {
		return fmt.Errorf("notify: org.freedesktop.Notifications: %w", call.Err)
	}
	return nil
}

// sessionNotifications is the notification service's object on the session bus, which godbus connects to
// once and shares.
func sessionNotifications() (caller, error) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return nil, err
	}
	return conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications"), nil
}

// noNotifier is a system without notifications of ours yet: a notification is its sound alone.
type noNotifier struct{}

func (noNotifier) notify(string, string) error { return nil }
