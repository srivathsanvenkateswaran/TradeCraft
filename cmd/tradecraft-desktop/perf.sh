#!/bin/sh
# Measures the desktop chart on macOS with the 50,000-bar fixture and prints a markdown table.
#
#   cmd/tradecraft-desktop/perf.sh              all chart types, about 35 minutes
#   cmd/tradecraft-desktop/perf.sh candles pnf  only these
#   cmd/tradecraft-desktop/perf.sh shell        the whole window instead, about 4 minutes (see below)
#   cmd/tradecraft-desktop/perf.sh drawings     the whole window with 200 and 1,000 generated drawings, about 4 minutes
#   cmd/tradecraft-desktop/perf.sh grid         the whole window with 16 charts of the fixture, about 3 minutes
#   cmd/tradecraft-desktop/perf.sh replay       the whole window with 16 charts replaying at 10x, about 2 minutes
#   cmd/tradecraft-desktop/perf.sh tabs         the whole window with one tab of 4 charts and with 5, about 2 minutes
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
# With shell it measures the app's whole window (-shell) against the same limits, in six runs: idle with the
# side panel on the watchlist and an EMA 21 and an RSI on the chart; panning with 1,280 bars on screen,
# without indicators and with an EMA 21, an RSI pane and a MACD pane; panning fully zoomed out; and, with
# the network, BINANCE:BTCUSDT on 1D idle, where the last bar is open and its countdown asks for a frame a
# second: the app on a temp -home with -port 0 and the side panel closed, and 1a's bare window. Nothing
# reads or writes the data folder or uses the app's usual ports.
#
# With drawings it measures the app's whole window (-shell -drawings) with stage 2's drawings on the chart,
# all 17 tools in turn over the last bars: idle with 200 and with 1,000 (footprint at 20 s and 29 s, CPU and
# frames over 10 s) and panning 1,280 bars with 200 and with 1,000. A live symbol and dragging one drawing
# aren't in it: they take a person (docs/desktop-perf.md, "Stage 2: drawings").
#
# With grid it measures the app's whole window (-shell -grid 16c4) with 16 charts, each on its own 3,000 bars
# of the fixture: idle (footprint at 20 s and 29 s, CPU and frames over 10 s), and panning the active one
# with 1,280 bars on screen while the other 15 stay still; and with time sync on (-sync-click), a click on
# the last chart in every other frame for 10 s, each moving the other 15 to its moment, the charts on the
# same stretch of time; and the same with the pointer moving between the two places and no click
# (-sync-hover), where only the synced crosshair changes. The shell's TestGridOpBuildBudget times the pointer over one chart (docs/desktop-perf.md,
# "Stage 3: many charts").
#
# With tabs it measures the window with tabs of 4 charts each (-tabs), each on its own 3,000 bars of the
# fixture: the footprint 20 s and 29 s after the window has shown every tab once and gone back to the first,
# with one tab and with five. The difference over four is what a hidden tab costs (docs/desktop-perf.md,
# "Stage 3: an inactive tab").
#
# With replay it measures the app's whole window (-shell -grid 16c4 -replay 10) with 16 charts replaying together
# from 20,000 bars back, each asking for its own window and pages: the time until every chart has its window, and from the first step shown after that, for 10 s, each
# frame's build and its total with the submission, as the pan benchmark times them, the steps shown against
# the 100 that 10 a second asks for, and the body builds per chart and step; without indicators and with an
# EMA 21 on every chart (docs/desktop-perf.md, "Stage 3: bar replay").
#
# BENCH and HOLD change how long it pans and how long it is still then (15s and 30s), to try the script.
set -eu

# The live run's data folder is the temp -home's; QT_DATA_DIR would replace it.
unset QT_DATA_DIR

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
section=types
if [ "${1:-}" = shell ]; then
	[ $# -eq 1 ] || die "shell measures the whole window and takes no chart types"
	section=shell
	shift
elif [ "${1:-}" = grid ]; then
	[ $# -eq 1 ] || die "grid measures the whole window and takes no chart types"
	section=grid
	shift
elif [ "${1:-}" = tabs ]; then
	[ $# -eq 1 ] || die "tabs measures the whole window and takes no chart types"
	section=tabs
	shift
elif [ "${1:-}" = replay ]; then
	[ $# -eq 1 ] || die "replay measures the whole window and takes no chart types"
	section=replay
	shift
elif [ "${1:-}" = drawings ]; then
	[ $# -eq 1 ] || die "drawings measures the whole window and takes no chart types"
	section=drawings
	shift
fi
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

# start runs the app with these flags, and returns when it has drawn the chart (and the shell its
# indicators).
start() {
	echo "perf.sh: $*" >&2
	: >"$dir/log"
	"$app" "$@" >"$dir/log" 2>&1 &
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

# measure_idle runs the app with these flags and -idle 10s. It sets first and mb to the footprint 20 s and
# 29 s after the chart was drawn, cpu to the CPU time over the 10 s it measures from 20 s on, and n to the
# frames drawn then.
measure_idle() {
	start "$@" -idle 10s
	sleep 20
	sample '^IDLE' || die "the app ended before the first sample"
	first=$mb
	sleep 8.5 # the app ends at 30 s
	sample '^IDLE' || die "the app ended before the second sample"
	finish
	number 'IDLE cpu=@ms frames=.*'
	cpu=$n
	number 'IDLE cpu=.*ms frames=@'
}

idle() {
	measure_idle -fixture "$fixture" -type candles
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
	start -fixture "$fixture" -type "$type" -bench "$bench" "$@"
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

# shell_pan measures the shell panning: the run's name, then the flags besides -shell, -fixture and -bench.
shell_pan() {
	name=$1
	shift
	start -shell -fixture "$fixture" -bench "$bench" "$@"
	peak=0
	while running; do
		if sample '^BENCH interval' && [ "$mb" -gt "$peak" ]; then
			peak=$mb
		fi
		sleep 0.8
	done
	finish
	said '^BENCH interval' || die "the app ended early"
	[ "$peak" -gt 0 ] || die "no footprint while it panned"
	number 'BENCH build.* p99=@ms .*'
	build=$n
	number 'BENCH frame.* p99=@ms .*'
	frame=$n
	number 'BENCH .* fps=@ visible=.*'
	fps=$n
	number 'BENCH .* visible=.*\.\.@'
	row "$name" "$n" "$build ms" "$frame ms" "$fps" "$peak" - -
}

# shell_replay measures the shell playing a replay: the run's name, then the flags besides -shell and -fixture,
# -replay among them. The app ends by itself 10 s after the first step shows.
shell_replay() {
	name=$1
	shift
	start -shell -fixture "$fixture" "$@"
	peak=0
	while running; do
		if sample '^BENCH replay' && [ "$mb" -gt "$peak" ]; then
			peak=$mb
		fi
		sleep 0.8
	done
	finish
	said '^BENCH replay' || die "the app ended before it measured the replay"
	[ "$peak" -gt 0 ] || die "no footprint while it replayed"
	number 'BENCH replay start @ms'
	ready=$n
	number 'BENCH replay .* steps=@ .*'
	steps=$n
	number 'BENCH replay .* expected=@ .*'
	expected=$n
	number 'BENCH replay .* builds-per-chart-step=@ .*'
	builds=$n
	number 'BENCH build.* p99=@ms .*'
	build=$n
	number 'BENCH frame.* p99=@ms .*'
	row "$name" "$ready ms" "$steps of $expected" "$builds" "$build ms" "$n ms" "$peak"
}

# shell_sync_click measures the clicks of -sync-click: the run's name, then the flags besides -shell, -fixture
# and -sync-click. The app ends by itself 10 s after the first click.
shell_sync_click() {
	name=$1
	shift
	start -shell -fixture "$fixture" -sync-click "$@"
	peak=0
	while running; do
		if sample '^BENCH sync-click' && [ "$mb" -gt "$peak" ]; then
			peak=$mb
		fi
		sleep 0.8
	done
	finish
	said '^BENCH sync-click' || die "the app ended before it measured the clicks"
	[ "$peak" -gt 0 ] || die "no footprint while it clicked"
	number 'BENCH sync-click .* clicks=@ .*'
	clicks=$n
	number 'BENCH sync-click .* builds-per-chart-click=@ .*'
	builds=$n
	number 'BENCH build.* p99=@ms .*'
	build=$n
	number 'BENCH frame.* p99=@ms .*'
	row "$name" "$clicks clicks, $builds body builds per chart and click" "$build ms" "$n ms" - "$peak" - -
}

# shell_tabs measures the footprint of the window with -tabs $2, 20 s and 29 s after it has shown every tab and
# gone back to the first: the run's name, then the number of tabs. The app ends by itself 40 s after that.
shell_tabs() {
	name=$1 count=$2
	start -shell -fixture "$fixture" -tabs "$count"
	tries=0
	until said '^BENCH tabs ready'; do
		running || die "the app ended before it had shown its tabs"
		tries=$((tries + 1))
		[ "$tries" -lt 600 ] || die "the tabs weren't shown after 60 s"
		sleep 0.1
	done
	sleep 20
	sample '^BENCH tabs end' || die "the app ended before the first sample"
	first=$mb
	sleep 9
	sample '^BENCH tabs end' || die "the app ended before the second sample"
	finish
	row "$name" "$first at 20 s, $mb at 29 s"
}

# shell_idle measures a window idle: the run's name, then the flags.
shell_idle() {
	name=$1
	shift
	measure_idle "$@"
	row "$name" - - - - - "$first at 20 s, $mb at 29 s" "$cpu ms, $n frames"
}

echo "perf.sh: $(sysctl -n machdep.cpu.brand_string), macOS $(sw_vers -productVersion), commit $(git -C "$root" describe --always --dirty)" >&2
if [ "$section" = grid ]; then
	row 'Run' 'Most bars in view' 'Build p99' 'Frame p99' 'fps' 'Peak footprint, MB' 'Footprint, MB' 'Idle over 10 s'
	row --- ---: ---: ---: ---: ---: ---: ---:
	shell_idle 'Shell, 16 charts of 3,000 bars, idle' -shell -fixture "$fixture" -grid 16c4
	shell_pan 'Shell, 16 charts, panning one with 1,280 bars' -grid 16c4 -bench-bars 1280
	shell_sync_click 'Shell, 16 charts, time sync, a click in every other frame' -grid 16c4
	shell_sync_click 'Shell, 16 charts, the pointer moving over one, no click' -grid 16c4 -sync-hover
	exit 0
fi
if [ "$section" = tabs ]; then
	row 'Run' 'Footprint, MB'
	row --- ---:
	shell_tabs 'Shell, one tab of 4 charts' 1
	shell_tabs 'Shell, 5 tabs of 4 charts, the first shown' 5
	exit 0
fi
if [ "$section" = replay ]; then
	row 'Run' 'Until every chart had its bars' 'Steps shown of expected' 'Body builds per chart and step' 'Build p99' 'Frame p99' 'Peak footprint, MB'
	row --- ---: ---: ---: ---: ---: ---:
	shell_replay 'Shell, 16 charts replaying at 10x' -grid 16c4 -replay 10
	shell_replay 'Shell, 16 charts replaying at 10x, EMA 21 on each' -grid 16c4 -replay 10 -indicators ema:21
	exit 0
fi
if [ "$section" = drawings ]; then
	row 'Run' 'Most bars in view' 'Build p99' 'Frame p99' 'fps' 'Peak footprint, MB' 'Footprint, MB' 'Idle over 10 s'
	row --- ---: ---: ---: ---: ---: ---: ---:
	# Not n: shell_idle and shell_pan read their numbers into n.
	for count in 200 1000; do
		shell_idle "Shell, fixture, idle, $count drawings" -shell -fixture "$fixture" -drawings "$count"
		shell_pan "Shell, panning 1,280 bars, $count drawings" -bench-bars 1280 -drawings "$count"
	done
	exit 0
fi
if [ "$section" = shell ]; then
	# The live run's home: the chart BINANCE:BTCUSDT on 1D without indicators, and the side panel closed, so
	# that what it measures beside the bare window is the countdown's frames and not the watchlist's quotes.
	home=$dir/home
	mkdir -p "$home/data"
	echo '{"panes":[{"symbol":"BINANCE:BTCUSDT","tf":"1D","type":"candles","indicators":[]}]}' >"$home/data/state.json"
	echo '{"sideOpen":false}' >"$home/data/desktop.json"
	row 'Run' 'Most bars in view' 'Build p99' 'Frame p99' 'fps' 'Peak footprint, MB' 'Footprint, MB' 'Idle over 10 s'
	row --- ---: ---: ---: ---: ---: ---: ---:
	shell_idle 'Shell, fixture, idle: watchlist, EMA 21, RSI' -shell -fixture "$fixture" -indicators ema:21,rsi
	shell_pan 'Shell, panning 1,280 bars' -bench-bars 1280
	shell_pan 'Shell, panning 1,280 bars: EMA 21, RSI, MACD' -indicators ema:21,rsi,macd -bench-bars 1280
	shell_pan 'Shell, panning zoomed out' -bench-zoomed-out
	shell_idle 'Shell, BINANCE:BTCUSDT 1D, idle, live' -home "$home" -port 0
	shell_idle "1a's bare window, BINANCE:BTCUSDT 1D, idle, live" -bare -symbol BINANCE:BTCUSDT -tf 1D
	exit 0
fi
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
