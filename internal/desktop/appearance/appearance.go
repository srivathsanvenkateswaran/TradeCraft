// Package appearance reads and watches whether the system is in its dark or its light appearance: a cgo
// hook on macOS, the registry on Windows, the desktop portal over D-Bus on Linux. Only the desktop app
// imports it: the shell is told what to show (Shell.ShowTheme) and never reads the system itself, and the
// page has no system to follow.
package appearance

import "sync"

// backend is what a system gives: its appearance now, and a way to be told of a change. The platform files
// fill it in; the tests replace it with a fake that stands in for the system.
type backend struct {
	// read is whether the appearance is dark, and ok false where it can't be read.
	read func() (dark, ok bool)
	// watch calls push with each appearance, on any goroutine, until the returned stop is called. It may
	// call push with a value that hasn't changed.
	watch func(push func(dark bool)) (stop func())
}

// system is the backend in use.
var system = platform()

// Dark is whether the system's appearance is dark; ok is false where it can't be read (an old Linux without
// the portal), and the app then keeps the state's theme.
func Dark() (dark, ok bool) {
	if system.read == nil {
		return false, false
	}
	return system.read()
}

// Watch calls fn on a goroutine of its own whenever the appearance changes, until stop. fn is never called
// twice with the same value in a row, and it is called in the order the system gave the values. It isn't
// called for the appearance as it is when Watch starts: that is Dark's. stop waits for a call of fn that is
// under way, so fn must not call it. Where the system can't be watched, Watch calls nothing and stop does
// nothing.
func Watch(fn func(dark bool)) (stop func()) {
	if system.watch == nil {
		return func() {}
	}
	q := &queue{wake: make(chan struct{}, 1), done: make(chan struct{}), end: make(chan struct{})}
	go q.run(fn)
	stopSystem := system.watch(q.push)
	var once sync.Once
	return func() {
		once.Do(func() {
			stopSystem()
			close(q.end)
			<-q.done
		})
	}
}

// queue carries the values from whatever thread the system calls on to the goroutine that calls fn, in order.
type queue struct {
	mu      sync.Mutex
	pending []bool
	wake    chan struct{}
	end     chan struct{}
	done    chan struct{}
}

func (q *queue) push(dark bool) {
	q.mu.Lock()
	q.pending = append(q.pending, dark)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *queue) run(fn func(dark bool)) {
	defer close(q.done)
	var last, have bool
	for {
		select {
		case <-q.end:
			return
		case <-q.wake:
		}
		for {
			q.mu.Lock()
			if len(q.pending) == 0 {
				q.mu.Unlock()
				break
			}
			v := q.pending[0]
			q.pending = q.pending[1:]
			q.mu.Unlock()
			select {
			case <-q.end:
				return
			default:
			}
			if have && v == last {
				continue
			}
			last, have = v, true
			fn(v)
		}
	}
}
