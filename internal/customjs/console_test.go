package customjs

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"tradecraft/internal/ta"
)

// console output goes where SetConsole says, also for an indicator loaded before the call (the MCP
// server needs it off stdout, which carries the protocol).
func TestSetConsole(t *testing.T) {
	d := registerCode(t, "custom:chatty", `console.log('loaded');
export default { name: 'Chatty', calc(bars) { console.log('calc', bars.length); console.warn('careful'); return { value: bars.map(b => b.close) } } }`)
	var out, errOut bytes.Buffer
	SetConsole(&out, &errOut)
	defer SetConsole(os.Stdout, os.Stderr)
	if _, err := ta.Compute(d.ID, synth(5), nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "[chatty.js] calc 5") {
		t.Errorf("console.log: %q", out.String())
	}
	if !strings.Contains(errOut.String(), "[chatty.js] careful") || strings.Contains(out.String(), "careful") {
		t.Errorf("console.warn: out %q, err %q", out.String(), errOut.String())
	}
}
