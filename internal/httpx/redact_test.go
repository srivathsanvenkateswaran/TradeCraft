package httpx

import (
	"strings"
	"testing"
	"time"
)

// withRedactor has Redactor blank out "SECRET" for one test.
func withRedactor(t *testing.T) {
	old := Redactor
	Redactor = func(s string) string { return strings.ReplaceAll(s, "SECRET", "REDACTED") }
	t.Cleanup(func() { Redactor = old })
}

func TestRedactorReachesErrorsAndCacheKeys(t *testing.T) {
	withRedactor(t)
	if e := Upstream(500, "https://x.example/?key=%s failed", "SECRET"); strings.Contains(e.Error(), "SECRET") {
		t.Errorf("an upstream error: %s", e)
	}
	c := NewCache(10)
	Cached(c, "u:https://x.example/?key=SECRET", time.Minute, func() (int, error) { return 1, nil })
	n := 0
	v, _ := Cached(c, "u:https://x.example/?key=SECRET", time.Minute, func() (int, error) { n++; return 2, nil })
	if v != 1 || n != 0 {
		t.Errorf("the second ask got %d after %d fetches", v, n)
	}
	for _, k := range c.Keys() {
		if strings.Contains(k, "SECRET") {
			t.Errorf("a cache key: %s", k)
		}
	}
	c.Forget("u:https://x.example/?key=SECRET")
	if len(c.Keys()) != 0 {
		t.Errorf("Forget left %q", c.Keys())
	}
}
