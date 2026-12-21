#!/usr/bin/env bash
# Runs the image as compose.yaml runs it and checks who may do what:
#
#   smoke.sh <image> [port]
#
#   port  where compose.yaml publishes it on 127.0.0.1 (3777)
#
# The image runs as 65532 with -host-pairing, has a health check, and comes up healthy. The server prints
# the ordinary code and a host code in its log. A request from this computer arrives from Docker's network,
# so it is not the host: it gets the pairing refusal, and so does a second container, also with a forged
# Host: localhost and a proxy's header. The browser that posts the host code is the host (the pairing API
# answers it, and it may enter keys); a second browser with the same code gets nothing; one paired with the
# ordinary code is not the host and can't get a host code. docker exec … pairing host-code gives a new one.
# The volume belongs to 65532, its data folder is 0700 and pairing.json 0600. Everything it starts,
# the volume included, is removed at the end.
set -euo pipefail

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: $0 <image> [port]" >&2
  exit 2
fi
image=$1
port=${2:-3777}
here=$(cd "$(dirname "$0")" && pwd)
# A second container with curl, and stat for the volume. Pinned: the index of curl 8.17.0's platforms.
probe=curlimages/curl@sha256:935d9100e9ba842cdb060de42472c7ca90cfe9a7c96e4dacb55e79e560b3ff40

project=tcsmoke$$
work=$(mktemp -d)
cat >"$work/override.yaml" <<EOF
services:
  tradecraft:
    image: "$image"
    ports: !override
      - "127.0.0.1:$port:3777"
EOF
dc() { docker compose -p "$project" -f "$here/compose.yaml" -f "$work/override.yaml" "$@"; }
failed=0
cleanup() {
  if [ "$failed" = 1 ]; then
    echo "--- the server's log" >&2
    dc logs --no-color >&2 || true
  fi
  dc down -v --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT
fail() {
  failed=1
  echo "FAIL: $*" >&2
  exit 1
}
ok() { echo "ok: $*"; }

# The image.
user=$(docker image inspect -f '{{.Config.User}}' "$image")
[ "$user" = 65532:65532 ] || fail "the image runs as '$user', not 65532:65532"
ok "the image runs as $user"
env=$(docker image inspect -f '{{range .Config.Env}}{{println .}}{{end}}' "$image")
grep -qx 'TC_HOST_PAIRING=1' <<<"$env" || fail "the image doesn't set TC_HOST_PAIRING=1: $env"
grep -qx 'TRADECRAFT_ROOT=/tradecraft' <<<"$env" || fail "the image doesn't set TRADECRAFT_ROOT=/tradecraft"
ok "the image's default is -host-pairing, with its home in /tradecraft"
health=$(docker image inspect -f '{{if .Config.Healthcheck}}{{join .Config.Healthcheck.Test " "}}{{end}}' "$image")
[ -n "$health" ] || fail "the image has no health check"
ok "the health check is: $health"
size=$(docker image inspect -f '{{.Size}}' "$image")
ok "the image is $((size / 1000000)) MB ($size bytes)"

# Up, and healthy.
dc up -d --wait --wait-timeout 90 >/dev/null 2>&1 || fail "the container didn't become healthy"
cid=$(dc ps -q tradecraft)
status=$(docker inspect -f '{{.State.Health.Status}}' "$cid")
[ "$status" = healthy ] || fail "the container is $status"
ok "the container is $status"

codes() { dc logs --no-color tradecraft 2>/dev/null; }
hostcode=
for _ in $(seq 1 50); do
  hostcode=$(codes | sed -n 's/.*Host:  open http:\/\/localhost:3777\/pair on this computer and type \([2-9A-Z]\{4\}-[2-9A-Z]\{4\}-[2-9A-Z]\{4\}-[2-9A-Z]\{4\}\).*/\1/p' | head -1)
  [ -n "$hostcode" ] && break
  sleep 0.2
done
[ -n "$hostcode" ] || fail "no host code in the log"
code=$(codes | sed -n 's/.*Pair:  \([2-9A-Z]\{4\}-[2-9A-Z]\{4\}\) .*/\1/p' | head -1)
[ -n "$code" ] || fail "no pairing code in the log"
ok "the log has a pairing code and a host code"

base=http://127.0.0.1:$port
origin=http://localhost:$port
# status <cookie-jar> <method> <path> [curl args...]: the answer's status, as a browser at localhost asks.
status() {
  local jar=$1 method=$2 path=$3
  shift 3
  curl -s -o /dev/null -w '%{http_code}' -b "$jar" -c "$jar" -X "$method" -H "Host: localhost:$port" \
    -H 'x-qt: 1' "$@" "$base$path"
}
pair() { status "$1" POST /pair -H "Origin: $origin" --data-urlencode "code=$2"; }

# This computer is not the host: it comes from Docker's network.
st=$(status "$work/none" GET /api/health)
[ "$st" = 401 ] || fail "this computer without the host code: $st, not 401"
st=$(status "$work/none" GET /api/pairing -H 'X-Forwarded-For: 127.0.0.1')
[ "$st" = 401 ] || fail "this computer with a proxy's header: $st, not 401"
ok "this computer, through Docker's network, isn't the host before it pairs"

# Nor is another container, whatever it says.
net=$(docker inspect -f '{{range $k, $v := .NetworkSettings.Networks}}{{$k}}{{end}}' "$cid")
for header in "Host: localhost:3777" "Host: 127.0.0.1:3777"; do
  st=$(docker run --rm --network "$net" "$probe" -s -o /dev/null -w '%{http_code}' -H "$header" \
    -H 'X-Forwarded-For: 127.0.0.1' http://tradecraft:3777/api/pairing)
  [ "$st" = 401 ] || fail "another container with '$header': $st, not 401"
done
ok "another container on the network isn't the host"

# The host code makes the host's browser.
st=$(pair "$work/host" "$hostcode")
[ "$st" = 303 ] || fail "posting the host code: $st, not 303"
st=$(status "$work/host" GET /api/health)
[ "$st" = 200 ] || fail "the host's browser, /api/health: $st"
st=$(status "$work/host" GET /api/pairing)
[ "$st" = 200 ] || fail "the host's browser, /api/pairing: $st"
sources=$(curl -s -b "$work/host" -H "Host: localhost:$port" "$base/api/sources")
grep -q '"host":true' <<<"$sources" ||
  fail "the host's browser isn't told it may enter keys"
ok "the browser that typed the host code is the host"

# The host code pairs one browser.
st=$(pair "$work/second" "$hostcode")
[ "$st" = 403 ] || fail "a second browser with the used host code: $st, not 403"
st=$(status "$work/second" GET /api/pairing)
[ "$st" = 401 ] || fail "the second browser afterwards: $st, not 401"
ok "the host code pairs one browser"

# The ordinary code pairs a browser that isn't the host.
st=$(pair "$work/other" "$code")
[ "$st" = 303 ] || fail "posting the ordinary code: $st, not 303"
st=$(status "$work/other" GET /api/pairing)
[ "$st" = 403 ] || fail "a browser paired with the ordinary code, /api/pairing: $st, not 403"
st=$(status "$work/other" POST /api/pairing/host-code)
[ "$st" = 403 ] || fail "a browser paired with the ordinary code asks for a host code: $st, not 403"
ok "a browser paired with the ordinary code isn't the host and gets no host code"

# A new host code, beside the server.
out=$(dc exec -T tradecraft tradecraft-server pairing host-code) || fail "pairing host-code: $out"
fresh=$(sed -n 's/^Host code: \([2-9A-Z]\{4\}-[2-9A-Z]\{4\}-[2-9A-Z]\{4\}-[2-9A-Z]\{4\}\) .*/\1/p' <<<"$out")
if [ -z "$fresh" ] || [ "$fresh" = "$hostcode" ]; then fail "pairing host-code printed: $out"; fi
codes | grep -q "is the new host code" || fail "the new host code isn't in the log"
ok "docker exec … tradecraft-server pairing host-code gives a new host code"

# The volume.
vol=$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/tradecraft"}}{{.Name}}{{end}}{{end}}' "$cid")
stats=$(docker run --rm --user 0 -v "$vol:/v:ro" --entrypoint stat "$probe" -c '%u %a %n' /v /v/data /v/data/pairing.json)
grep -q '^65532 [0-7]* /v$' <<<"$stats" || fail "the volume: $stats"
grep -q '^65532 700 /v/data$' <<<"$stats" || fail "the data folder: $stats"
grep -q '^65532 600 /v/data/pairing.json$' <<<"$stats" || fail "pairing.json: $stats"
ok "the volume belongs to 65532, its data folder is 0700 and pairing.json 0600"

echo "the image works"
