// Package web holds the browser UI. It is embedded in the binary, so TradeCraft ships as
// one file; run with -dev to serve these files from disk while editing them.
package web

import "embed"

// Files is the UI: index.html and the css, js, lib and vendor folders.
//
//go:embed index.html css js lib vendor
var Files embed.FS
