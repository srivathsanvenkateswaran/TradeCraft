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

// ErrHeadless is in Start's error, with the *instance.Held, when the writer answered that it has no window:
// a headless tradecraft server.
var ErrHeadless = errors.New("TradeCraft is running on this data folder without a window")

// headless is the *instance.Held of a writer without a window. Its text is the Held's.
type headless struct{ *instance.Held }

func (h headless) Unwrap() []error { return []error{h.Held, ErrHeadless} }

// Tests shorten these.
var (
	raiseWait = 2 * time.Second // how long the writer gets to answer
	// startWait is how long a writer that has written no record yet gets to write one. A starting app takes the
	// lock first and writes the record once it listens, and in between it may load the user's custom
	// indicators for many seconds. Two launches close together must not end with two windows.
	startWait = 30 * time.Second
	// quitWait is how long a writer that answers 409 gets to let the folder go. A desktop app answers so from
	// the moment it is asked to quit until it closes its port, which takes a few frames; Acquire then waits
	// for it to free the folder. A headless server keeps the folder, and a launch says so after quitWait.
	quitWait  = time.Second
	pollEvery = 100 * time.Millisecond
)

// client never goes through a proxy: the writer is on this machine.
var client = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}

// Start makes this process the writer of dataDir. When another process is, it asks that one to bring its
// window forward: ErrRaised when it did, the *instance.Held when it has no window or didn't answer. The error
// is also ErrHeadless when the writer said it has no window. Other errors are instance.Acquire's.
//
// A writer that hasn't written its record is waited for, up to startWait, by which time it is either
// running or hangs. One that answers 409 is given quitWait to let the folder go: a desktop app that is
// quitting answers so. One whose port closes just before the raise is stopping, and is waited for as well.
func Start(dataDir string) (*instance.Writer, error) {
	began := time.Now()
	var conflict, dropped time.Time // the first 409, the first raise that found the port closed
	for {
		w, err := instance.Acquire(dataDir) // which waits two seconds for a record
		var held *instance.Held
		if !errors.As(err, &held) {
			return w, err
		}
		if !held.Known {
			if time.Since(began) < startWait {
				time.Sleep(pollEvery)
				continue
			}
			return nil, held
		}
		switch raise(held.Info) {
		case http.StatusOK:
			return nil, ErrRaised
		case http.StatusConflict:
			if conflict.IsZero() {
				conflict = time.Now()
			}
			if time.Since(conflict) < quitWait {
				time.Sleep(pollEvery)
				continue
			}
			return nil, headless{held}
		case gone:
			// Acquire saw the port open, and it closed before the raise: the writer is stopping, and frees the
			// folder once it has saved. Acquire waits for that when it finds the port closed. quitWait bounds a
			// writer that takes connections and drops them.
			if dropped.IsZero() {
				dropped = time.Now()
			}
			if time.Since(dropped) < quitWait {
				time.Sleep(pollEvery)
				continue
			}
		}
		return nil, held
	}
}

// gone is raise's answer when the writer refused or dropped the connection without an answer, before
// raiseWait: its port has closed.
const gone = -1

// raise sends POST /api/raise to the TradeCraft that info describes and returns the answer's status: 0 when
// it didn't answer within raiseWait, gone when the connection was refused or dropped first. A desktop app
// answers 200 once it has the request; a headless server answers 409, and a build from before the route 404.
func raise(info instance.Info) int {
	// On Windows the other process may take the foreground only when this one, which has it, allows it.
	allowForeground(info.PID)
	ctx, cancel := context.WithTimeout(context.Background(), raiseWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, info.URL+"/api/raise", nil)
	if err != nil {
		return 0
	}
	req.Header.Set("x-qt", "1") // the server takes no write without it
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() == nil {
			return gone
		}
		return 0
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))
	return res.StatusCode
}
