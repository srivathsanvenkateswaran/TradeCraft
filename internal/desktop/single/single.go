// Package single keeps the desktop app to one process and one window per data folder. The first launch
// becomes the folder's writer. A later one asks that one to bring its window forward and ends; when the
// writer has no window (a headless tradecraft server) or doesn't answer, it says who has the folder.
package single

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"tradecraft/internal/instance"
)

// ErrRaised is Start's error when the folder's writer has brought its window forward.
var ErrRaised = errors.New("another TradeCraft window came forward")

// raiseWait is how long the writer gets to answer. Tests shorten it.
var raiseWait = 2 * time.Second

// client never goes through a proxy: the writer is on this machine.
var client = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}

// Start makes this process the writer of dataDir. When another process is, it asks that one to bring its
// window forward: ErrRaised when it did, the *instance.Held when it has no window or didn't answer. Other
// errors are instance.Acquire's.
func Start(dataDir string) (*instance.Writer, error) {
	w, err := instance.Acquire(dataDir)
	var held *instance.Held
	if !errors.As(err, &held) || !held.Known {
		return w, err
	}
	if raise(held.Info.URL) {
		return nil, ErrRaised
	}
	return nil, held
}

// raise sends POST /api/raise to the TradeCraft at base. A desktop app answers 200 once it has the
// request; a headless server answers 409, and a build from before the route 404.
func raise(base string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), raiseWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/raise", nil)
	if err != nil {
		return false
	}
	req.Header.Set("x-qt", "1") // the server takes no write without it
	res, err := client.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	return res.StatusCode == http.StatusOK
}
