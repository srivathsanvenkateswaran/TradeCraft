//go:build js && wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
	"time"

	"tradecraft/internal/webclient"
)

// requestLimit is how long a request may take when its context has no limit of its own: the state's
// questions and saves. One that never ended would hold up every later save, which wait for it. Tests make
// it short.
//
// A PATCH that ran out of time may have arrived all the same. The store can't tell that from one that was
// lost, so it no longer knows what the server has for the PATCH's keys and sends them again (remote.Store's
// forget). If somebody else changed one of those keys in the 30 s between, the second sending puts the
// page's older value over theirs. It takes a server that accepts a change and then doesn't answer.
var requestLimit = 30 * time.Second

// fetcher is the page's webclient.Fetcher: the browser's fetch, to the server the page came from.
type fetcher struct {
	id string // the page's id, which the server puts in its "state" events (x-tc-client)
}

type answer struct {
	status int
	body   []byte
	err    error
}

// Do sends r and waits for the whole answer. It is called on goroutines, never in a callback of the
// browser's: the answer comes through the browser's event loop.
func (f fetcher) Do(ctx context.Context, r webclient.Request) (int, []byte, error) {
	limited := false
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, requestLimit)
		defer cancel()
		limited = true
	}
	headers := map[string]any{"x-qt": "1", "x-tc-client": f.id}
	abort := js.Global().Get("AbortController").New()
	init := map[string]any{"method": r.Method, "headers": headers, "signal": abort.Get("signal")}
	if r.Body != nil {
		headers["Content-Type"] = "application/json"
		body := js.Global().Get("Uint8Array").New(len(r.Body))
		js.CopyBytesToJS(body, r.Body)
		init["body"] = body
	}
	if r.Keepalive {
		init["keepalive"] = true
	}

	// The callbacks never wait: done has room for the one answer, and a second one is dropped.
	done := make(chan answer, 1)
	tell := func(a answer) {
		select {
		case done <- a:
		default:
		}
	}
	status := 0
	onAnswer := js.FuncOf(func(_ js.Value, args []js.Value) any {
		status = args[0].Get("status").Int()
		return args[0].Call("arrayBuffer") // a promise: the next step waits for it
	})
	onBody := js.FuncOf(func(_ js.Value, args []js.Value) any {
		view := js.Global().Get("Uint8Array").New(args[0])
		body := make([]byte, view.Get("length").Int())
		js.CopyBytesToGo(body, view)
		tell(answer{status: status, body: body})
		return nil
	})
	onError := js.FuncOf(func(_ js.Value, args []js.Value) any {
		tell(answer{err: errors.New(errorText(args[0]))})
		return nil
	})
	defer onAnswer.Release()
	defer onBody.Release()
	defer onError.Release()
	js.Global().Call("fetch", r.Path, init).Call("then", onAnswer).Call("then", onBody).Call("catch", onError)

	select {
	case a := <-done:
		return a.status, a.body, a.err
	case <-ctx.Done():
		// The abort rejects the promise. Waiting for that keeps the callbacks until the browser has
		// called the last of them.
		abort.Call("abort")
		a := <-done
		if a.err == nil {
			return a.status, a.body, nil // the answer came first
		}
		if limited && errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 0, nil, fmt.Errorf("TradeCraft's server didn't answer in %v s", requestLimit.Seconds())
		}
		return 0, nil, ctx.Err()
	}
}

// errorText is what a JavaScript error says: its message, as today's page shows it ("Failed to fetch").
func errorText(v js.Value) string {
	if v.Type() == js.TypeObject {
		if m := v.Get("message"); m.Type() == js.TypeString && m.String() != "" {
			return m.String()
		}
	}
	if v.Type() == js.TypeString && v.String() != "" {
		return v.String()
	}
	return "The request failed"
}
