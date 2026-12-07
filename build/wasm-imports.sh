#!/bin/sh
# The shell and what it is made of must run in a browser: no server, no providers, no files, no cgo.
set -eu
export GOOS=js GOARCH=wasm
direct=$(go list -f '{{join .Imports "\n"}}' ./internal/desktop/shell | grep -E '^(os|os/.*|net/http|syscall|tradecraft/internal/(server|providers|paths|instance|store|customjs|cli))$' || true)
deps=$(go list -deps ./internal/desktop/shell ./cmd/tradecraft-web | grep -E '^tradecraft/internal/(server|providers|paths|instance|store|customjs|cli)$' || true)
# cgo is off for js, so this one asks as a Mac would: no file of the shell itself imports "C".
cgo=$(GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go list -f '{{join .CgoFiles " "}}' ./internal/desktop/shell)
[ -z "$direct$deps$cgo" ] || { echo "not allowed in the browser build:"; echo "$direct"; echo "$deps"; echo "$cgo"; exit 1; }
