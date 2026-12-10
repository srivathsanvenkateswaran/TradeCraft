package appearance

import (
	"sync"
	"testing"
	"time"
)

// fakeSystem stands in for the system: send is what its notification calls.
type fakeSystem struct {
	mu      sync.Mutex
	dark    bool
	push    func(bool)
	stopped int
}

func (f *fakeSystem) install(t *testing.T) {
	t.Helper()
	old := system
	system = backend{
		read: func() (bool, bool) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.dark, true
		},
		watch: func(push func(bool)) func() {
			f.mu.Lock()
			f.push = push
			f.mu.Unlock()
			return func() {
				f.mu.Lock()
				f.stopped++
				f.mu.Unlock()
			}
		},
	}
	t.Cleanup(func() { system = old })
}

func (f *fakeSystem) send(dark bool) {
	f.mu.Lock()
	push := f.push
	f.mu.Unlock()
	push(dark)
}

func collect(t *testing.T, ch chan bool, n int) []bool {
	t.Helper()
	var got []bool
	for len(got) < n {
		select {
		case v := <-ch:
			got = append(got, v)
		case <-time.After(2 * time.Second):
			t.Fatalf("got %v, wanted %d calls", got, n)
		}
	}
	return got
}

func TestWatchCallsOncePerChange(t *testing.T) {
	f := &fakeSystem{}
	f.install(t)
	ch := make(chan bool, 10)
	stop := Watch(func(dark bool) { ch <- dark })
	defer stop()
	f.send(true)
	f.send(true)
	f.send(false)
	got := collect(t, ch, 2)
	if got[0] != true || got[1] != false {
		t.Errorf("calls %v, wanted [true false]", got)
	}
	select {
	case v := <-ch:
		t.Errorf("a third call, %v", v)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestStopEndsTheWatch(t *testing.T) {
	f := &fakeSystem{}
	f.install(t)
	ch := make(chan bool, 10)
	stop := Watch(func(dark bool) { ch <- dark })
	f.send(true)
	collect(t, ch, 1)
	stop()
	stop() // a second stop does nothing
	f.send(false)
	select {
	case v := <-ch:
		t.Errorf("fn was called with %v after stop", v)
	case <-time.After(50 * time.Millisecond):
	}
	if f.stopped != 1 {
		t.Errorf("the system's watch was stopped %d times", f.stopped)
	}
}

func TestDarkWhereTheSystemCantBeRead(t *testing.T) {
	old := system
	system = backend{}
	t.Cleanup(func() { system = old })
	if _, ok := Dark(); ok {
		t.Error("Dark says it could read a system that has no appearance")
	}
	Watch(func(bool) { t.Error("fn was called") })()
}
