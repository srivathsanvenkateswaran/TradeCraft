#!/usr/bin/env bash
# Starts a built tradecraft-server on a free port with an empty home and checks what a release promises:
#
#   smoke.sh <binary> <version> <commit> <page-build.json>
#
#   -version prints the version and the first 12 characters of the commit;
#   the Open: line names the page at /app (a server without the page's program names its base);
#   /app/build.json, which the server sends from the page inside it, has the page job's sha256;
#   / sends the browser to /app, and /classic answers with the classic page.
#
# It starts the server with an empty home of its own, whatever the caller's environment says, and stops it.
set -euo pipefail

if [ "$#" -ne 4 ]; then
  echo "usage: $0 <binary> <version> <commit> <page-build.json>" >&2
  exit 2
fi
binary=$1 version=$2 commit=$3 page=$4

want="$version (${commit:0:12})"
got=$("$binary" -version)
case $got in
  *" $want") echo "ok: -version says $got" ;;
  *) echo "-version says '$got', expected it to end with '$want'" >&2; exit 1 ;;
esac

home=$(mktemp -d)
log=$(mktemp) # beside the home: TRADECRAFT_ROOT takes only an empty folder or TradeCraft's own
pid=
cleanup() {
  if [ -n "$pid" ]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  rm -rf "$home" "$log"
}
trap cleanup EXIT

# The home is empty and its own: QT_DATA_DIR would put the data folder somewhere else, QT_OPEN would open a
# browser, HOST and PORT would change where it listens, and HOME and XDG_CONFIG_HOME are where a server with no
# TRADECRAFT_ROOT would look for the person's own folder.
env -u QT_DATA_DIR -u QT_OPEN -u QT_OFFLINE -u HOST -u PORT -u XDG_CONFIG_HOME -u APPDATA \
  HOME="$home" TRADECRAFT_ROOT="$home" "$binary" -port 0 >"$log" 2>&1 &
pid=$!
url=
for _ in $(seq 1 100); do
  url=$(sed -n 's/^ *Open: *//p' "$log" | head -1)
  if [ -n "$url" ]; then break; fi
  if ! kill -0 "$pid" 2>/dev/null; then cat "$log" >&2; echo "the server stopped" >&2; exit 1; fi
  sleep 0.2
done
if [ -z "$url" ]; then cat "$log" >&2; echo "the server printed no address" >&2; exit 1; fi
url=${url%/}
# The Open: line is the address a person opens. The checks below go to the server's base.
case $url in
  */app) base=${url%/app} ;;
  *) cat "$log" >&2; echo "the server prints $url, not its page at /app: it was built without the page's program" >&2; exit 1 ;;
esac
echo "ok: the server prints $url"
url=$base

wantsha=$(sed -n 's/.*"sha256": *"\([0-9a-f]*\)".*/\1/p' "$page" | head -1)
gotsha=$(curl -fsS --max-time 10 "$url/app/build.json" | sed -n 's/.*"sha256": *"\([0-9a-f]*\)".*/\1/p' | head -1)
if [ -z "$wantsha" ] || [ "$wantsha" != "$gotsha" ]; then
  echo "the page's sha256 is '$gotsha' in the server and '$wantsha' in $page" >&2
  exit 1
fi
echo "ok: /app/build.json has the page's sha256 $wantsha"

got=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code} %{redirect_url}' "$url/")
if [ "$got" != "302 $url/app" ]; then
  echo "/ answers '$got', expected '302 $url/app'" >&2
  exit 1
fi
echo "ok: / sends the browser to /app"
# Read the whole page first: grep -q stops at its first match, and under pipefail
# the curl it cut off would fail the check.
classic=$(curl -fsS --max-time 10 "$url/classic") || { echo "/classic did not answer" >&2; exit 1; }
grep -qi '<title>' <<<"$classic" || { echo "/classic did not answer with a page" >&2; exit 1; }
echo "ok: /classic serves the classic page"
