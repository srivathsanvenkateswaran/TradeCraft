//go:build js

package hub

import (
	"context"
	"errors"
	"net/http"
)

// Dial has no socket in a js build: the hub runs in the app, and a page has the browser's WebSocket
// (cmd/tradecraft-web). The server's tests that Node runs get a hub that polls.
func Dial(context.Context, string, http.Header) (Conn, error) {
	return nil, errors.New("the hub opens no sockets in a page")
}
