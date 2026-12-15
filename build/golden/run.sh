#!/bin/sh
# Runs the golden image tests in the image they are meant for (see Dockerfile).
#
#   build/golden/run.sh                compare with each package's testdata/golden;
#                                      images that don't match go to build/golden/out/<package>
#   build/golden/run.sh -update        write the golden images
#   build/golden/run.sh -run regexp    run other tests than TestGolden
#   build/golden/run.sh -rest          run every other test of the packages. CI does so after TestHeadlessSmoke
#                                      and TestGolden, so a new test that draws needs no entry anywhere
#   build/golden/run.sh -pkg "a b"     only for these packages, such as ./internal/desktop/kit. Without it, for
#                                      those of chart, icons, kit and shell whose tests use goldentest
#   build/golden/run.sh -shots dir     draw the landing page's pictures of the app into dir, a folder of the
#                                      repository such as site/img, with their MANIFEST (TestSiteShots)
#   build/golden/run.sh -shots dir -here   the same on this machine's own renderer, without Docker: for a look
#                                      before a release, whose pictures come from the image
set -eu

usage() {
	echo "usage: $0 [-update] [-run regexp | -rest] [-pkg packages] [-shots dir [-here]]" >&2
	exit 2
}

run='^TestGolden$'
skip=
update=
pkgs=
shots=
here=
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
	-pkg)
		[ $# -ge 2 ] || usage
		pkgs=$2
		shift
		;;
	-shots)
		[ $# -ge 2 ] || usage
		shots=$2
		shift
		;;
	-here) here=1 ;;
	*) usage ;;
	esac
	shift
done

root=$(cd "$(dirname "$0")/../.." && pwd)
if [ -n "$shots" ]; then
	# The folder is given from the repository's root, which is all the image sees.
	case $shots in
	/* | ../* | */../*) echo "$0: -shots takes a folder inside the repository, from its root" >&2 && exit 2 ;;
	esac
	run='^TestSiteShots$'
	skip=
	update="-shots $shots"
	pkgs=./internal/desktop/shell
	if [ -n "$here" ]; then
		cd "$root"
		# shellcheck disable=SC2086
		exec go test -tags golden $pkgs -count=1 -v -run "$run" $update
	fi
elif [ -n "$here" ]; then
	usage
fi
if [ -z "$pkgs" ]; then
	for pkg in ./internal/desktop/chart ./internal/desktop/icons ./internal/desktop/kit ./internal/desktop/shell ./internal/desktop/tabs; do
		# The others don't exist yet, or have no tests that draw. Those don't know the flag -update.
		if grep -qs internal/desktop/goldentest "$root/$pkg"/*_test.go; then
			pkgs="$pkgs $pkg"
		fi
	done
fi
docker build --platform linux/amd64 -t tradecraft-golden "$root/build/golden"
# -count=1: Go would otherwise reuse a pass from before the image changed.
exec docker run --rm --platform linux/amd64 --user "$(id -u):$(id -g)" \
	-v "$root:/src" -v tradecraft-golden-cache:/cache tradecraft-golden \
	go test -tags golden,novulkan $pkgs -count=1 -v -run "$run" -skip "$skip" $update
