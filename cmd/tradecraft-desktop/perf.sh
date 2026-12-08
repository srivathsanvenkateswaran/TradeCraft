#!/bin/sh
# Measures the desktop chart on macOS with the 50,000-bar fixture and prints a markdown table.
#
#   cmd/tradecraft-desktop/perf.sh              all chart types, about 35 minutes
#   cmd/tradecraft-desktop/perf.sh candles pnf  only these
#
# It opens one window after another, each of which comes to the front. Leave them uncovered, keep the
# pointer out of them and don't run anything heavy next to them. Ctrl-C stops it and the app.
#
# The runs are: candles without anything moving; for each type, panning with 1,280 bars on screen and
# panning fully zoomed out, both with rectangles and with paths (-paths).
#
# Build is the time to lay out a frame, frame that and submitting it to the GPU, both for -bench's
# window, toolbar included. Footprint is what footprint -p gives, the number in Activity Monitor, in MB of
# 1024 × 1024 bytes. It is sampled about once a second while the chart pans and while it is still again.
#
# BENCH and HOLD change how long it pans and how long it is still then (15s and 30s), to try the script.
set -eu

bench=${BENCH:-15s}
hold=${HOLD:-30s}

die() {
	echo "perf.sh: $*" >&2
	if [ -s "$dir/log" ]; then
		echo "The app's output:" >&2
		cat "$dir/log" >&2
	fi
	exit 1
}

pid=
dir=$(mktemp -d "${TMPDIR:-/tmp}/tradecraft-perf.XXXXXX")
cleanup() {
	if [ -n "$pid" ]; then
		kill "$pid" 2>/dev/null || true
	fi
	rm -rf "$dir"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM HUP

types='candles hollow bars heikin line linemarkers step area baseline columns renko linebreak range kagi pnf'
for type; do
	case " $types " in
	*" $type "*) ;;
	*) die "there is no chart type $type; the types are $types" ;;
	esac
done
[ "$(uname)" = Darwin ] || die "footprint is a macOS tool"
command -v footprint >/dev/null || die "there is no footprint command"

root=$(cd "$(dirname "$0")/../.." && pwd)
fixture=$root/internal/desktop/chart/fixture/btcusdt-1h-50k.csv.gz
app=$dir/tradecraft-desktop
(cd "$root" && go build -o "$app" ./cmd/tradecraft-desktop)

# start runs the app with the fixture and these flags, and returns when it has drawn the chart.
start() {
	echo "perf.sh: $*" >&2
	: >"$dir/log"
	"$app" -fixture "$fixture" "$@" >"$dir/log" 2>&1 &
	pid=$!
	tries=0
	until said 'first chart frame'; do
		running || die "the app ended before it drew the chart"
		tries=$((tries + 1))
		[ "$tries" -lt 300 ] || die "no chart after 30 s"
		sleep 0.1
	done
}

# finish waits for the app to end by itself.
finish() {
	status=0
	wait "$pid" || status=$?
	pid=
	[ "$status" -eq 0 ] || die "the app ended with status $status"
}

said() { grep -q "$1" "$dir/log"; }

# running is false for an app that has ended but that the shell hasn't waited for, unlike kill -0.
running() {
	case $(ps -o stat= -p "$pid") in
	'' | Z*) return 1 ;;
	esac
}

# sample sets mb to the app's footprint. It fails if the app ended meanwhile, or had printed $1, after
# which it ends: the number could be that of half a process.
#
# The line it reads is, with -f bytes:
#   tradecraft-desktop [123]: 64-bit    Footprint: 125829120 B (16384 bytes per page)
sample() {
	out=$(footprint -f bytes -p "$pid" 2>&1) || true
	if said "$1" || ! running; then
		return 1
	fi
	bytes=$(printf '%s\n' "$out" | sed -n "s/^.* \[$pid\]: .*Footprint: \([0-9][0-9]*\) B (.*\$/\1/p")
	case $bytes in
	'' | *[!0-9]*) die "can't find the footprint in what footprint -p printed:
$out" ;;
	esac
	mb=$(((bytes + 524288) / 1048576))
}

# number sets n to the number in the place of @ in the line of the app's output that matches $1.
number() {
	n=$(sed -n "s/^$(printf '%s' "$1" | sed 's/@/\\([0-9][0-9.]*\\)/')\$/\1/p" "$dir/log")
	case $n in
	'' | *[!0-9.]*) die "the app didn't print $1" ;;
	esac
}

row() {
	printf '|'
	printf ' %s |' "$@"
	printf '\n'
}

idle() {
	start -type candles -idle 10s
	sleep 20
	sample '^IDLE' || die "the app ended before the first sample"
	first=$mb
	sleep 8.5 # the app ends at 30 s
	sample '^IDLE' || die "the app ended before the second sample"
	finish
	number 'IDLE cpu=@ms frames=.*'
	cpu=$n
	number 'IDLE cpu=.*ms frames=@'
	row candles idle rects - - - - "$first at 20 s, $mb at 29 s" - "$cpu ms, $n frames"
}

# pan measures one run: the type, its name in the table, the flags for it, and whether the app waits after
# the benchmark.
pan() {
	type=$1 name=$2 drawn=$3 holds=$4
	shift 4
	if [ "$drawn" = paths ]; then
		set -- "$@" -paths
	fi
	last='^BENCH interval'
	if [ "$holds" = yes ]; then
		set -- "$@" -bench-hold "$hold"
		last='^BENCH hold'
	fi
	start -type "$type" -bench "$bench" "$@"
	peak=0 after=-
	while running; do
		still=no
		if said '^BENCH interval'; then
			still=yes
		fi
		if sample "$last"; then
			if [ "$mb" -gt "$peak" ]; then
				peak=$mb
			fi
			if [ "$still" = yes ]; then
				after=$mb
			fi
		fi
		sleep 0.8
	done
	finish
	said "$last" || die "the app ended early"
	[ "$peak" -gt 0 ] || die "no footprint while it panned"
	if [ "$holds" = yes ] && [ "$after" = - ]; then
		die "no footprint after it panned"
	fi
	number 'BENCH build.* p99=@ms .*'
	build=$n
	number 'BENCH frame.* p99=@ms .*'
	frame=$n
	number 'BENCH .* fps=@ visible=.*'
	fps=$n
	number 'BENCH .* visible=.*\.\.@'
	row "$type" "$name" "$drawn" "$n" "$build ms" "$frame ms" "$fps" "$peak" "$after" -
}

echo "perf.sh: $(sysctl -n machdep.cpu.brand_string), macOS $(sw_vers -productVersion), commit $(git -C "$root" describe --always --dirty)" >&2
row 'Type' 'Run' 'Drawn as' 'Most bars in view' 'Build p99' 'Frame p99' 'fps' 'Peak footprint, MB' "Footprint $hold after panning, MB" 'Idle CPU over 10 s'
row --- --- --- ---: ---: ---: ---: ---: ---: ---:
idle
if [ $# -gt 0 ]; then
	types=$*
fi
for type in $types; do
	for drawn in rects paths; do
		pan "$type" 'panning, 1,280 bars' "$drawn" yes -bench-bars 1280
		pan "$type" 'panning, zoomed out' "$drawn" no -bench-zoomed-out
	done
done
