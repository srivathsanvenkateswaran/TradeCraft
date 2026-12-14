package appearance

import (
	"context"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

// The desktop portal's settings interface: color-scheme is 1 for a dark preference, 2 for a light one and 0
// for none, which counts as light.
const (
	portalName   = "org.freedesktop.portal.Desktop"
	portalPath   = "/org/freedesktop/portal/desktop"
	portalIface  = "org.freedesktop.portal.Settings"
	appearanceNS = "org.freedesktop.appearance"
	schemeKey    = "color-scheme"
	readTimeout  = 2 * time.Second
)

func platform() backend { return backend{read: readDark, watch: watchDark} }

// schemeOf is whether v, a color-scheme as the portal sends it, says dark; ok is false for anything else.
// Read wraps the value in a variant inside the variant, which older portals did.
func schemeOf(v any) (dark, ok bool) {
	for {
		switch x := v.(type) {
		case dbus.Variant:
			v = x.Value()
		case uint32:
			return x == 1, true
		default:
			return false, false
		}
	}
}

func readDark() (dark, ok bool) {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	call := conn.Object(portalName, portalPath).CallWithContext(ctx, portalIface+".Read", 0, appearanceNS, schemeKey)
	if call.Err != nil || len(call.Body) == 0 {
		return false, false
	}
	return schemeOf(call.Body[0])
}

func watchDark(push func(dark bool)) (stop func()) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return func() {}
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchObjectPath(portalPath),
		dbus.WithMatchInterface(portalIface),
		dbus.WithMatchMember("SettingChanged"),
	); err != nil {
		conn.Close()
		return func() {}
	}
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	quit := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-quit:
				return
			case sig, ok := <-signals:
				if !ok {
					return
				}
				if len(sig.Body) < 3 {
					continue
				}
				ns, _ := sig.Body[0].(string)
				key, _ := sig.Body[1].(string)
				if ns != appearanceNS || key != schemeKey {
					continue
				}
				if dark, ok := schemeOf(sig.Body[2]); ok {
					push(dark)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(quit)
			<-done
			conn.RemoveSignal(signals)
			conn.Close()
		})
	}
}
