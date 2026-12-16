package shell

import (
	"context"
	"testing"

	"tradecraft/internal/market"
)

// partSource is a market source of a test that answers only what it defines: the rest is the nil Source it
// embeds.
type partSource struct{ market.Source }

func (partSource) News(context.Context, market.NewsQuery) (market.NewsPage, error) {
	return market.NewsPage{}, nil
}

// ptrSource defines Details on its pointer.
type ptrSource struct{ market.Source }

func (*ptrSource) Details(context.Context, string) (market.Details, error) {
	return market.Details{}, nil
}

// outerSource embeds a partSource.
type outerSource struct{ partSource }

// A question is "can't answer" only when the source leaves it to a nil Source it embeds; any other panic is a
// bug, and isn't caught.
func TestOnlyANilSourceIsUnanswered(t *testing.T) {
	for _, c := range []struct {
		src    any
		method string
		want   bool
	}{
		{partSource{}, "Details", true},
		{&partSource{}, "Details", true},
		{partSource{}, "News", false},
		{&partSource{}, "News", false},
		{partSource{Source: partSource{}}, "News", false},
		{partSource{Source: &ptrSource{}}, "Details", false},
		{&ptrSource{}, "Details", false},
		{&ptrSource{}, "News", true},
		{outerSource{}, "Details", true},
		{outerSource{}, "News", false},
		{&fakeData{}, "Candles", false},
		{nil, "Details", false},
	} {
		if got := leftToNil(c.src, c.method); got != c.want {
			t.Errorf("%T's %s: %v, want %v", c.src, c.method, got, c.want)
		}
	}
	// A nil Source inside a source that isn't nil: still left to nil.
	if !leftToNil(partSource{Source: partSource{}}, "Details") {
		t.Error("a nil Source two levels in isn't found")
	}
}
