//go:build !js

package providers

import (
	"github.com/coder/websocket"

	"tradecraft/internal/httpx"
)

// derivDial is how Deriv's socket is dialled: with the shared client, so that it takes the proxy that the
// requests take (httpx.SetProxy). A browser build has no such client, and its sockets are the browser's.
func derivDial() *websocket.DialOptions {
	return &websocket.DialOptions{HTTPClient: httpx.Client}
}
