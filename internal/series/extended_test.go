package series

import (
	"context"
	"testing"
)

func TestWithExtended(t *testing.T) {
	ctx := context.Background()
	if Extended(ctx) {
		t.Fatal("a plain context asks for extended hours")
	}
	ext := WithExtended(ctx)
	if !Extended(ext) {
		t.Fatal("WithExtended's context doesn't ask for extended hours")
	}
	// The option survives what the providers do to a context.
	if !Extended(context.WithoutCancel(ext)) {
		t.Fatal("the option was lost with the cancel")
	}
}
