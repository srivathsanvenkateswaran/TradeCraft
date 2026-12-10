//go:build js

package providers

import "github.com/coder/websocket"

// derivDial is nil in a browser build, whose sockets are the browser's own.
func derivDial() *websocket.DialOptions { return nil }
