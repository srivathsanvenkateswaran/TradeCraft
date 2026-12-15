package cli

import (
	"errors"
	"strings"
	"testing"

	"tradecraft/internal/providers"
)

// The local mode's errors are redacted before they are printed, as the server's are.
func TestALocalErrorIsRedacted(t *testing.T) {
	cause := errors.New(`Get "https://api.stlouisfed.org/fred/series?api_key=TOPSECRET42": timed out`)
	_, err := reply(nil, cause)
	if err == nil || strings.Contains(err.Error(), "TOPSECRET42") || !strings.Contains(err.Error(), "REDACTED") {
		t.Fatalf("reply's error: %v", err)
	}
	if !errors.Is(err, cause) {
		t.Fatal("the redacted error doesn't wrap its cause")
	}
	if !errors.Is(reply2(providers.ErrNoHistory), providers.ErrNoHistory) {
		t.Fatal("ErrNoHistory is lost")
	}
}

func reply2(err error) error { _, e := reply(nil, err); return e }
