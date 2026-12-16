//go:build !js

package notify

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"

	"tradecraft/internal/desktop/sounds"
)

// fakePlayer records what a Desktop plays and stops, and plays nothing.
type fakePlayer struct {
	played  [][]byte
	stopped int
}

func (f *fakePlayer) play(wav []byte) (func(), error) {
	f.played = append(f.played, wav)
	return func() { f.stopped++ }, nil
}

func TestNotifyOnMac(t *testing.T) {
	var ran [][]string
	m := macNotifier{run: func(name string, args ...string) error {
		ran = append(ran, append([]string{name}, args...))
		return nil
	}}
	d := &Desktop{os: m, play: (&fakePlayer{}).play}
	if err := d.Notify(`AAPL "crossing" 200`, `C:\path said "hi"`+"\nnext"); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"osascript", "-e", `display notification "C:\\path said \"hi\"\nnext" with title "AAPL \"crossing\" 200"`}}
	if !reflect.DeepEqual(ran, want) {
		t.Errorf("ran %q\nwant %q", ran, want)
	}
	failing := macNotifier{run: func(string, ...string) error { return errors.New("no osascript") }}
	if err := (&Desktop{os: failing}).Notify("a", "b"); err == nil {
		t.Error("a failed osascript: no error")
	}
}

// fakeBus is the notification server's object.
type fakeBus struct {
	method   string
	args     []any
	err      error
	deadline time.Duration // how long the call was given
}

func (b *fakeBus) CallWithContext(ctx context.Context, method string, flags dbus.Flags, args ...any) *dbus.Call {
	b.method, b.args = method, args
	if at, ok := ctx.Deadline(); ok {
		b.deadline = time.Until(at)
	}
	return &dbus.Call{Err: b.err, Body: []any{uint32(7)}}
}

// A notification service that doesn't answer holds nothing up for good: the call is given busTimeout.
func TestTheBusCallHasADeadline(t *testing.T) {
	bus := &fakeBus{}
	n := busNotifier{object: func() (caller, error) { return bus, nil }}
	if err := n.notify("T", "B"); err != nil {
		t.Fatal(err)
	}
	if bus.deadline <= 0 || bus.deadline > busTimeout {
		t.Errorf("the call was given %v, want up to %v", bus.deadline, busTimeout)
	}
}

func TestNotifyOnLinux(t *testing.T) {
	bus := &fakeBus{}
	d := &Desktop{os: busNotifier{object: func() (caller, error) { return bus, nil }}}
	if err := d.Notify("AAPL Crossing 200", "Price crossed 200.00"); err != nil {
		t.Fatal(err)
	}
	if bus.method != "org.freedesktop.Notifications.Notify" {
		t.Errorf("called %s", bus.method)
	}
	want := []any{"TradeCraft", uint32(0), "", "AAPL Crossing 200", "Price crossed 200.00", []string{}, map[string]dbus.Variant{}, int32(-1)}
	if !reflect.DeepEqual(bus.args, want) {
		t.Errorf("args %#v\nwant %#v", bus.args, want)
	}
	bus.err = errors.New("no server")
	if err := d.Notify("a", "b"); err == nil {
		t.Error("a failed call: no error")
	}
	noBus := &Desktop{os: busNotifier{object: func() (caller, error) { return nil, errors.New("no session bus") }}}
	if err := noBus.Notify("a", "b"); err == nil {
		t.Error("no bus: no error")
	}
}

func TestNoOSNotificationOnWindowsYet(t *testing.T) {
	p := &fakePlayer{}
	d := &Desktop{os: noNotifier{}, play: p.play}
	if err := d.Notify("AAPL Crossing 200", "Price crossed 200.00"); err != nil {
		t.Errorf("Notify: %v", err)
	}
	if err := d.PlaySound("Bell", 0.5, 1); err != nil {
		t.Fatal(err)
	}
	if len(p.played) != 1 || !slices.Equal(p.played[0], sounds.WAV("Bell", 0.5, 1)) {
		t.Errorf("played %d sounds", len(p.played))
	}
}

func TestDesktopSounds(t *testing.T) {
	p := &fakePlayer{}
	d := &Desktop{os: noNotifier{}, play: p.play}
	if !slices.Equal(d.Sounds(), sounds.Names) {
		t.Errorf("Sounds: %q", d.Sounds())
	}
	if err := d.PlaySound("Nope", 1, 1); err == nil || len(p.played) != 0 {
		t.Errorf("an unknown sound: %v, %d played", err, len(p.played))
	}
	if err := d.PlaySound("Chime", 1, 2); err != nil {
		t.Fatal(err)
	}
	d.StopSound()
	d.StopSound()
	if p.stopped != 1 {
		t.Errorf("stopped %d times", p.stopped)
	}
}
