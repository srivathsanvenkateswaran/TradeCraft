package alerts

import "testing"

// The server's log names a webhook by its scheme and the last two labels of its host, an address as it is.
func TestDomainOf(t *testing.T) {
	for hook, want := range map[string]string{
		"https://eo1secret.m.pipedream.net/p":  "https://pipedream.net",
		"https://discord.com/api/webhooks/1/x": "https://discord.com",
		"http://127.0.0.1:8080/x":              "http://127.0.0.1",
		"http://[::1]:8080/x":                  "http://[::1]",
		"http://[fe80::1%25en0]/x":             "http://[fe80::1%en0]",
		"https://localhost/x":                  "https://localhost",
	} {
		if got := domainOf(hook); got != want {
			t.Errorf("%s: %s", hook, got)
		}
	}
}
