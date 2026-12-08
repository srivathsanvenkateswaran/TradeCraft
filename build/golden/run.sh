#!/bin/sh
# Runs the chart's golden image test in the image it is meant for (see Dockerfile).
#
#   build/golden/run.sh                compare with internal/desktop/chart/testdata/golden;
#                                      images that don't match go to build/golden/out
#   build/golden/run.sh -update        write the golden images
#   build/golden/run.sh -run regexp    run other tests than TestGolden
#   build/golden/run.sh -rest          run every other test of the package. CI does so after TestHeadlessSmoke
#                                      and TestGolden, so a new test that draws needs no entry anywhere
set -eu

usage() {
	echo "usage: $0 [-update] [-run regexp | -rest]" >&2
	exit 2
}

run='^TestGolden$'
skip=
update=
while [ $# -gt 0 ]; do
	case $1 in
	-update) update=-update ;;
	-run)
		[ $# -ge 2 ] || usage
		run=$2
		shift
		;;
	-rest)
		run=.
		skip='^(TestGolden|TestHeadlessSmoke)$'
		;;
	*) usage ;;
	esac
	shift
done

root=$(cd "$(dirname "$0")/../.." && pwd)
docker build --platform linux/amd64 -t tradecraft-golden "$root/build/golden"
# -count=1: Go would otherwise reuse a pass from before the image changed.
exec docker run --rm --platform linux/amd64 --user "$(id -u):$(id -g)" \
	-v "$root:/src" -v tradecraft-golden-cache:/cache tradecraft-golden \
	go test -tags golden,novulkan ./internal/desktop/chart -count=1 -v -run "$run" -skip "$skip" $update
