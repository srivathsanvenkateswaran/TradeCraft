#!/bin/sh
# The shell, what the page links beside it (internal/webclient and internal/state/remote, the page's
# state), internal/desktop/layouts, which the shell reads and writes layouts with, internal/desktop/replay,
# which steps its replays, and what they are made of must run in a browser: no server, no providers, no network, no files, no cgo. Run it from the repository's root. It prints nothing when the rule holds, and fails with
# what breaks it otherwise.
#
# What they may be made of, of this module, is a list: allowed below. None of those packages may
# import os, syscall, net/http or runtime/cgo itself. internal/state is on the list, and free of that rule,
# as a known exception (Ruling 1b-P). Its Store reads and writes state.json, but the shell uses only
# state's types and its own State interface, and the last check fails if a file of the shell, of
# webclient or of state/remote calls into the Store. Stage 1c may split the types from the Store.
set -eu
shell=./internal/desktop/shell
layouts=./internal/desktop/layouts
page="$shell ./internal/webclient ./internal/state/remote $layouts" # split at the spaces where it is used
web=./cmd/tradecraft-web

allowed='^tradecraft/internal/(backtest|quant|version|notices|paper|series|market|sessions|state|state/remote|jsonx|ta|seasonals|webclient|desktop/(shell|chart|chart/scale|chart/dash|drawings|kept|kit|icons|theme|fonts|loader|live|watch|indicators|layouts|replay|pages(/.*)?))$'

bad=""
report() { # report heading lines: keeps the lines, if there are any, under the heading
	[ -z "$2" ] || bad="$bad$1:
$2
"
}

# list GOOS/GOARCH args: go list for that system, with cgo for a desktop one. A go list that fails stops
# the check (its errors are on stderr), so nothing is let through unread.
list() {
	target=$1
	shift
	cgo=1
	[ "$target" != js/wasm ] || cgo=0
	out=$(GOOS=${target%/*} GOARCH=${target#*/} CGO_ENABLED=$cgo go list "$@") || { echo "go list $* failed for $target" >&2; exit 1; }
	printf '%s\n' "$out"
}

# In the browser.
# Each of this module's packages that they are built from, with what it imports itself: "path imp imp ...".
js_imports=$(list js/wasm -deps -f '{{.ImportPath}} {{join .Imports " "}}' $page) || exit 1
js_deps=$(list js/wasm -deps $page) || exit 1
js_ignored=$(list js/wasm -f '{{join .IgnoredGoFiles "\n"}}' $page) || exit 1
web_deps=$(list js/wasm -deps "$web") || exit 1

# No file or process access and no cgo in them or in any package of this module they are built from,
# internal/state excepted (see above). Each line is "package: the import".
report "imported by the shell, webclient or a package of this module under them" "$(echo "$js_imports" |
	awk '$1 ~ /^tradecraft\// && $1 != "tradecraft/internal/state" { for (i = 2; i <= NF; i++) print $1 ": " $i }' |
	grep -E ': (os|os/.*|net/http|syscall|runtime/cgo)$' || true)"
report "the shell and webclient are made of" "$(echo "$js_deps" | grep '^tradecraft/' | grep -Ev "$allowed" || true)"
report "the shell and webclient are made of" "$(echo "$js_deps" | grep -E '^(net|net/http|os/exec|io/ioutil)$' || true)"
report "the web page is made of" "$(echo "$web_deps" | grep -E '^tradecraft/internal/(server|providers|paths|instance|store|customjs|cli)$' || true)"
# Every file of theirs is built for the browser. What is native goes in the caller.
report "the shell's and webclient's files that a browser doesn't build" "$(echo "$js_ignored" | grep -v '_test\.go$' || true)"

# On each desktop system, as it builds there with cgo: the same list, and no file of theirs or of this
# module's packages under them imports "C".
for target in darwin/arm64 linux/amd64 windows/amd64; do
	native=$(list "$target" -deps -f '{{.ImportPath}} {{join .CgoFiles " "}}' $page) || exit 1
	report "the shell and webclient are made of, on $target" "$(echo "$native" | awk '$1 ~ /^tradecraft\// { print $1 }' | grep -Ev "$allowed" || true)"
	report "cgo files, on $target" "$(echo "$native" | awk '$1 ~ /^tradecraft\// && NF > 1' || true)"
done

# They use internal/state's types, not its file-backed Store. Comments are left out; state is
# imported under its own name so that the calls can be found.
store=""
for f in "$shell"/*.go ./internal/webclient/*.go ./internal/state/remote/*.go "$layouts"/*.go; do
	case $f in *_test.go) continue ;; esac
	hits=$(sed 's#//.*##' "$f" |
		grep -nE '(^|[^A-Za-z0-9_])state\.(Open|Store|File|WriteDelay)([^A-Za-z0-9_]|$)|^[[:space:]]*(import[[:space:]]+)?[A-Za-z_.][A-Za-z0-9_]*[[:space:]]+"tradecraft/internal/state"' |
		grep -vE '^[0-9]+:[[:space:]]*import[[:space:]]+"tradecraft/internal/state"' || true)
	[ -z "$hits" ] || store="${store:+$store
}$(echo "$hits" | sed "s#^#$f:#")"
done
report "the shell or webclient uses state's Store (or imports state under another name)" "$store"

[ -z "$bad" ] || { echo "not allowed in the browser build:"; printf '%s' "$bad"; exit 1; }
