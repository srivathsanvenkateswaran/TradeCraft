#!/bin/sh
# Double-click this on a Mac to build and start TradeCraft. Needs Go 1.27.5+ (https://go.dev/dl/).
cd "$(dirname "$0")" || exit 1
if ! go generate ./internal/webapp; then
	echo "The page for /app couldn't be built. To start TradeCraft without it, run:" >&2
	echo "  cd \"$PWD\" && go build -o bin/tradecraft ./cmd/tradecraft && bin/tradecraft -open" >&2
	exit 1
fi
go build -o bin/tradecraft ./cmd/tradecraft && exec ./bin/tradecraft -open
