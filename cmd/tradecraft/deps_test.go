package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The server has the CLI's keys command and not its MCP server, whose SDK is 4 MB of program.
func TestTheServerLinksNoMCPSDK(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range strings.Fields(string(out)) {
		if strings.Contains(p, "modelcontextprotocol") {
			t.Fatalf("it links %s", p)
		}
	}
}
