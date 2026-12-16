//go:build darwin || linux

package sounds

import (
	"os"
	"os/exec"
	"sync"
)

// playFile writes wav to a temporary file and starts the first of players that runs, each a program and
// its arguments before the file's name. A player that exits with an error before it was stopped hands
// over to the next, as paplay does without a sound server. The file is removed when the last of them
// ends, or at stop.
func playFile(wav []byte, players ...[]string) (stop func(), err error) {
	f, err := os.CreateTemp("", "tradecraft-sound-*.wav")
	if err != nil {
		return nil, err
	}
	name := f.Name()
	if _, err := f.Write(wav); err != nil {
		f.Close()
		os.Remove(name)
		return nil, err
	}
	if err := f.Close(); err != nil {
		os.Remove(name)
		return nil, err
	}
	var (
		mu      sync.Mutex
		cmd     *exec.Cmd
		stopped bool
	)
	// start starts players[i:]'s first that can be started, and waits for it on another goroutine.
	var start func(i int) error
	start = func(i int) error {
		var err error = exec.ErrNotFound
		for ; i < len(players); i++ {
			p := players[i]
			c := exec.Command(p[0], append(p[1:], name)...)
			if err = c.Start(); err == nil {
				cmd = c
				next := i + 1
				go func() {
					failed := c.Wait() != nil
					mu.Lock()
					defer mu.Unlock()
					if failed && !stopped && next < len(players) && start(next) == nil {
						return
					}
					os.Remove(name)
				}()
				return nil
			}
		}
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := start(0); err != nil {
		os.Remove(name)
		return nil, err
	}
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if !stopped {
			stopped = true
			cmd.Process.Kill()
			os.Remove(name) // now, in case the app is quitting; the player has the file open already
		}
	}, nil
}
