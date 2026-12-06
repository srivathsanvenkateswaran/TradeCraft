#!/bin/sh
# Double-click this on a Mac to build and start TradeCraft. Needs Go 1.27+ (https://go.dev/dl/).
cd "$(dirname "$0")" && go build -o bin/tradecraft ./cmd/tradecraft && exec ./bin/tradecraft -open
