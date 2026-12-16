package notify

import (
	"context"
	"os/exec"
	"testing"
)

// The toast's path starts no process: no PowerShell, no script host. The toast may show or fail on this
// machine; either way nothing is started.
func TestNoProcessIsStarted(t *testing.T) {
	was := execCommand
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Errorf("a process was started: %s %q", name, args)
		return exec.CommandContext(ctx, "does-not-exist")
	}
	t.Cleanup(func() { execCommand = was })
	id := "io.github.srivathsanvenkateswaran.tradecraft"
	n := &nativeWin{id: id, shortcut: func() bool { return true }, toast: func(title, body string) error { return winToast(id, title, body) }, fallback: noNotifier{}}
	if err := n.notify("TradeCraft", "A test of the toast's path"); err != nil {
		t.Logf("the toast wasn't shown here: %v", err)
	}
	// And the system's notifier of this build goes the same way.
	if err := osNotifier().notify("TradeCraft", "A test of the toast's path"); err != nil {
		t.Logf("osNotifier: %v", err)
	}
}
