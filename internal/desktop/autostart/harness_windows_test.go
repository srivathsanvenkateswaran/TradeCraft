package autostart

import (
	"errors"
	"testing"
)

// fakeRegistry is a Run key in memory.
type fakeRegistry struct{ values map[string]string }

func (f *fakeRegistry) Get(name string) (string, bool, error) {
	v, ok := f.values[name]
	return v, ok, nil
}
func (f *fakeRegistry) Set(name, value string) error { f.values[name] = value; return nil }
func (f *fakeRegistry) Delete(name string) error     { delete(f.values, name); return nil }

// A test that forgets newHarness gets an error, not the real registry.
func init() {
	openRunKey = func() (runKey, func(), error) { return nil, nil, errors.New("a test used the real registry") }
}

// newHarness points the Run key at a fake registry.
func newHarness(t *testing.T) *harness {
	t.Helper()
	reg := &fakeRegistry{values: map[string]string{}}
	old := openRunKey
	openRunKey = func() (runKey, func(), error) { return reg, func() {}, nil }
	t.Cleanup(func() { openRunKey = old })
	return &harness{
		exe:     `C:\Program Files\TradeCraft\tradecraft-desktop.exe`,
		fixture: fixture(t, "run-value.txt"),
		entry: func() ([]byte, bool) {
			v, ok := reg.values[Name]
			return []byte(v), ok
		},
		plantOther: func() { reg.values["OtherApp"] = `"C:\Other\other.exe"` },
		otherStays: func() bool { return reg.values["OtherApp"] == `"C:\Other\other.exe"` },
		otherExe:   `D:\Other Copy\tradecraft-desktop.exe`,
	}
}
