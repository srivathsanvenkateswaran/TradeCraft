package state

import (
	"slices"
	"strings"
)

// Symbols is a watchlist's symbols without its ### sections, each once, in the list's order.
func Symbols(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s == "" || strings.HasPrefix(s, "###") || slices.Contains(out, s) {
			continue
		}
		out = append(out, s)
	}
	return out
}
