package cli

import (
	"errors"
	"fmt"
	"log"
	"path/filepath"

	"tradecraft/internal/barstore"
	"tradecraft/internal/instance"
	"tradecraft/internal/providers"
)

// The local mode under the same rules as the app (the data design's "The CLI without an app"): one limiter
// for the process, shared by every command it runs, and data/usage.json read when it starts and written
// only under the data folder's lock, one write at a time. If an app holds the lock, the write is skipped and
// the counts stay in this process's memory for its next write; the next command goes to the app, as
// running.go decides.

// redactedError is an error whose text had a key in a URL (providers.RedactText), shown without it; errors.Is
// and errors.As still find what it wraps.
type redactedError struct {
	msg string
	err error
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.err }

// setupLimiter opens usage.json read-only and makes this process's limiter the one requests wait on
// (called from setup).
func (l *Local) setupLimiter() {
	var u *providers.Usage
	if l.Paths.DataDir != "" {
		var err error
		if u, err = providers.OpenUsage(filepath.Join(l.Paths.DataDir, "usage.json")); err != nil {
			log.Printf("couldn't read usage.json, so this command counts the sources' requests from zero: %v", err)
			u = nil
		} else {
			u.SetReadOnly(true)
		}
	}
	l.usage = u
	l.limiter = providers.NewLimiter(u)
	providers.SetLimiter(l.limiter)
	l.setupBars()
}

// setupBars puts the data folder's bar store behind the chains. A command reads it, and keeps what it fetched
// in memory until it ends, when saveUsage keeps it under the lock; without the lock it isn't kept.
func (l *Local) setupBars() {
	if l.Paths.DataDir == "" {
		return
	}
	dir := l.Paths.DataDir
	b, err := barstore.Open(filepath.Join(l.Paths.cacheDir(), "bars"), barstore.DefaultCap, func() bool { return instance.Holds(dir) })
	if err != nil {
		log.Printf("couldn't open the bar store, so this command asks the sources for all its bars: %v", err)
		return
	}
	providers.SetStoreHeld(b)
}

// ask sets the local mode up for a command that may ask the sources, and returns what ends it: writing the
// counts it made to usage.json under the lock.
func (l *Local) ask() func() {
	l.setup()
	return l.saveUsage
}

// saveUsage writes this process's counts and keeps the bars it fetched, when it has any, unless an app holds
// the lock: then they wait in memory for the next command.
func (l *Local) saveUsage() {
	counts := l.usage != nil && l.usage.Unsaved()
	bars := providers.HeldAnswers() > 0
	if !counts && !bars {
		return
	}
	if _, err := l.withLock(func() error {
		providers.KeepHeld()
		if counts {
			return l.usage.Flush()
		}
		return nil
	}); err != nil {
		log.Printf("couldn't save the sources' counts in usage.json: %v", err)
	}
}

// withLock takes the data folder's lock for one write; when an app (or another tradecraft-cli) holds it,
// skips the write and says so in skipped.
func (l *Local) withLock(fn func() error) (skipped bool, err error) {
	if l.Paths.DataDir == "" {
		return true, nil
	}
	w, err := instance.TryAcquire(l.Paths.DataDir)
	if err != nil {
		var held *instance.Held
		if errors.As(err, &held) {
			return true, nil
		}
		return false, fmt.Errorf("locking %s: %w", l.Paths.DataDir, err)
	}
	defer w.Release()
	return false, fn()
}
