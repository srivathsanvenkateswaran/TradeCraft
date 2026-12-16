package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"

	"tradecraft/internal/httpx"
)

// The desktop's tests reach no host but this machine. Every request and socket of the process is dialled
// with httpx.Client's transport (the providers', the hub's, the live sockets', the webhooks'), so in tests
// that transport refuses any other address and notes it, and TestMain fails the run if one was asked for:
// a test that wants data from outside gives a fake.
var outbound struct {
	sync.Mutex
	hosts map[string]int
}

// guardNetwork makes httpx.Client refuse every address but this machine's. TestMain calls it before any test.
func guardNetwork() {
	t := httpx.Client.Transport.(*http.Transport)
	dial := t.DialContext
	outbound.hosts = map[string]int{}
	t.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			host = addr
		}
		if !isLoopback(host) {
			// A name under .test is one a test made up, that it knows no one answers: refused here before
			// it is looked up, and not counted.
			if !strings.HasSuffix(strings.ToLower(host), ".test") {
				outbound.Lock()
				outbound.hosts[host]++
				outbound.Unlock()
			}
			return nil, fmt.Errorf("the desktop's tests reach no host but this machine, and %s was asked for", addr)
		}
		return dial(ctx, network, addr)
	}
}

// checkOutbound is code, or 1 with the hosts named when a test asked for one outside this machine.
func checkOutbound(code int) int {
	outbound.Lock()
	defer outbound.Unlock()
	if len(outbound.hosts) == 0 {
		return code
	}
	names := make([]string, 0, len(outbound.hosts))
	for h, n := range outbound.hosts {
		names = append(names, fmt.Sprintf("%s (%d)", h, n))
	}
	sort.Strings(names)
	fmt.Fprintf(os.Stderr, "FAIL: the tests asked for hosts outside this machine: %v\n", names)
	return 1
}
