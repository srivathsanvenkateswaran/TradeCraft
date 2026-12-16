package shell

import (
	"context"
	"sync"
	"sync/atomic"

	"gioui.org/layout"
)

// What the chart tools' panels ask of the binary (the custom indicators' files, the user's files, PTQ) is
// asked on a goroutine, and its answer is taken in a frame of the shell, where the shell's state may be
// changed. A shell that closes cancels what is under way and takes no more answers.

// toolsQueue is the answers that wait for a frame.
type toolsQueue struct {
	mu      sync.Mutex
	fns     []func(s *Shell)
	running atomic.Int32
	ctx     context.Context
	cancel  context.CancelFunc
	closed  bool
}

func (q *toolsQueue) context() context.Context {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.ctx == nil {
		q.ctx, q.cancel = context.WithCancel(context.Background())
	}
	return q.ctx
}

// later has fn run in the shell's next frame. It may be called on any goroutine, also after the shell closed,
// when it does nothing.
func (q *toolsQueue) later(s *Shell, fn func(s *Shell)) {
	q.mu.Lock()
	if !q.closed {
		q.fns = append(q.fns, fn)
	}
	q.mu.Unlock()
	s.cfg.Wake()
}

// close cancels what is under way and drops the answers that wait.
func (q *toolsQueue) close() {
	q.mu.Lock()
	q.closed, q.fns = true, nil
	if q.cancel != nil {
		q.cancel()
	}
	q.mu.Unlock()
}

// toolsGo runs work on a goroutine, and what it returns, when that isn't nil, in the shell's next frame.
func (s *Shell) toolsGo(work func(ctx context.Context) func(s *Shell)) {
	q := &s.toolsOf().queue
	ctx := q.context()
	q.running.Add(1)
	go func() {
		then := work(ctx)
		if then != nil && ctx.Err() == nil {
			q.later(s, then)
		}
		q.running.Add(-1)
		s.cfg.Wake()
	}()
}

// toolsIdle is whether nothing is asked and no answer waits.
func (s *Shell) toolsIdle() bool {
	q := &s.toolsOf().queue
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.running.Load() == 0 && len(q.fns) == 0
}

// toolsTake runs the answers that wait.
func (s *Shell) toolsTake() {
	q := &s.toolsOf().queue
	q.mu.Lock()
	fns := q.fns
	q.fns = nil
	q.mu.Unlock()
	for _, fn := range fns {
		fn(s)
	}
}

func init() {
	// The answers are taken once a frame, before the charts are laid out, whatever chart is the active one.
	onSlotFrame(func(s *Shell, sl *slot, _ layout.Context, late bool) {
		if !late && sl == s.cur() {
			s.toolsTake()
		}
	})
}
