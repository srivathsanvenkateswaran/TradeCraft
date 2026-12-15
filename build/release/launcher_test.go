package main

import "testing"

func TestStripKind(t *testing.T) {
	for _, tc := range []struct{ name, stem, kind string }{
		{"a-1-linux-x64.pkg.tar.zst", "a-1-linux-x64", "pkg.tar.zst"},
		{"a-1-linux-x64.tar.gz", "a-1-linux-x64", "tar.gz"},
		{"a-1-windows-x64-portable.zip", "a-1-windows-x64", "portable.zip"},
		{"a-1-linux-x64.AppImage", "a-1-linux-x64", "AppImage"},
	} {
		stem, kind, ok := splitKind(tc.name)
		if !ok || stem != tc.stem || kind != tc.kind {
			t.Errorf("%s: %q %q %v", tc.name, stem, kind, ok)
		}
	}
	if _, _, ok := splitKind("a-1-linux-x64.zip"); ok {
		t.Error(".zip alone is not a kind the launcher reads")
	}
}
