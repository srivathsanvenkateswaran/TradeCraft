#!/usr/bin/env bash
# Packs the desktop app for Linux:
#
#   BUNDLE_ID=<id> package.sh tarball|appimage|native <version> <arch> <binary> <out-dir>
#
#   arch     x86_64 or aarch64
#   binary   the built desktop app, whatever it is called
#
# Each kind starts from one staging tree: bin/tradecraft; share/applications/<id>.desktop;
# share/metainfo/<id>.metainfo.xml with the version and the date filled in; the icons under
# share/icons/hicolor; and the licences and notices in share/doc/tradecraft.
#
#   tarball   tradecraft-<version>-linux-<arch>.tar.gz is that tree, bin/ and share/ at its root and no top
#             folder: the layout the ArtCraft launcher unpacks inside its Flatpak.
#   appimage  tradecraft-<version>-linux-<arch>.AppImage: the tree as AppDir/usr, with AppRun, the desktop
#             file and the 256-pixel icon at the AppDir's root. Needs APPIMAGETOOL (appimagetool's own
#             AppImage) and APPIMAGE_RUNTIME (type2-runtime's static runtime for <arch>), which the workflow
#             downloads and checks.
#   native    the .deb, the .rpm and the Arch .pkg.tar.zst, by nFPM (NFPM, default nfpm on PATH) from
#             nfpm.yaml, which maps the tree under /usr and declares the dependencies.
#
# Run it from the repository's root. Every file gets one time (SOURCE_DATE_EPOCH, else the commit's) and
# root as its owner in the tarball, so a second run gives the same tarball.
export TZ=UTC # touch -t reads the stamp as local time
set -euo pipefail

die() {
  echo "package.sh: $*" >&2
  exit 2
}

if [ "$#" -ne 5 ]; then
  echo "usage: BUNDLE_ID=<id> $0 tarball|appimage|native <version> <arch> <binary> <out-dir>" >&2
  exit 2
fi
kind=$1 version=$2 arch=$3 binary=$4 out=$5
here=$(cd "$(dirname "$0")" && pwd)

case $kind in tarball | appimage | native) ;; *) die "'$kind' is not tarball, appimage or native" ;; esac
# The version is a tag's (X.Y.Z or X.Y.Z-rc.N) or a dry run's (0.0.0-pr.N), and nothing else: it reaches the
# metainfo through sed, and each package manager has to order a pre-release before its release (below).
[[ $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-(rc|pr)\.[0-9]+)?$ ]] || die "'$version' is not X.Y.Z, X.Y.Z-rc.N or X.Y.Z-pr.N"
case $arch in
  x86_64) goarch=amd64 ;;
  aarch64) goarch=arm64 ;;
  *) die "'$arch' is not x86_64 or aarch64" ;;
esac
[ -f "$binary" ] || die "$binary is not there"
[ -n "${BUNDLE_ID:-}" ] || die "BUNDLE_ID is not set"
[ -f "$here/$BUNDLE_ID.desktop" ] || die "there is no $BUNDLE_ID.desktop beside this script"

# Checked before anything is built, so that a missing tool fails at once.
case $kind in
  appimage)
    if [ -z "${APPIMAGETOOL:-}" ] || [ ! -x "$APPIMAGETOOL" ]; then die "APPIMAGETOOL does not name appimagetool"; fi
    if [ -z "${APPIMAGE_RUNTIME:-}" ] || [ ! -f "$APPIMAGE_RUNTIME" ]; then die "APPIMAGE_RUNTIME does not name the runtime"; fi
    ;;
  native)
    NFPM=${NFPM:-nfpm}
    command -v "$NFPM" >/dev/null || die "nFPM ($NFPM) is not there"
    ;;
esac

epoch=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct)}
if date -u -d "@$epoch" +%Y >/dev/null 2>&1; then
  stamp=$(date -u -d "@$epoch" +%Y%m%d%H%M.%S) # GNU date
  day=$(date -u -d "@$epoch" +%Y-%m-%d)
else
  stamp=$(date -u -r "$epoch" +%Y%m%d%H%M.%S) # BSD date, on a Mac
  day=$(date -u -r "$epoch" +%Y-%m-%d)
fi

name() {
  go run ./build/release name -app tradecraft -os linux -arch "$arch" -kind "$1" -version "$version"
}

scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
stage=$scratch/stage
icons=build/release/icons
apps=$stage/share/icons/hicolor
install -d -m 755 "$stage/bin" "$stage/share/applications" "$stage/share/metainfo" "$stage/share/doc/tradecraft" "$apps/scalable/apps"
install -m 755 "$binary" "$stage/bin/tradecraft"
install -m 644 "$here/$BUNDLE_ID.desktop" "$stage/share/applications/$BUNDLE_ID.desktop"
sed -e "s|@VERSION@|$version|" -e "s|@DATE@|$day|" "$here/$BUNDLE_ID.metainfo.xml.in" >"$stage/share/metainfo/$BUNDLE_ID.metainfo.xml"
chmod 644 "$stage/share/metainfo/$BUNDLE_ID.metainfo.xml"
for n in 16 24 32 48 64 128 256 512; do
  install -d -m 755 "$apps/${n}x$n/apps"
  install -m 644 "$icons/tradecraft-$n.png" "$apps/${n}x$n/apps/$BUNDLE_ID.png"
done
install -m 644 "$icons/tradecraft.svg" "$apps/scalable/apps/$BUNDLE_ID.svg"
install -m 644 LICENSE-MIT LICENSE-APACHE NOTICE internal/notices/THIRD_PARTY_NOTICES.txt "$stage/share/doc/tradecraft/"
find "$stage" -exec touch -h -t "$stamp" {} +

mkdir -p "$out"
out=$(cd "$out" && pwd)

case $kind in
  tarball)
    file=$out/$(name tar.gz)
    rm -f "$file"
    (cd "$stage" && find bin share | LC_ALL=C sort) >"$scratch/list"
    if tar --version 2>/dev/null | grep -q 'GNU tar'; then
      tar -C "$stage" --no-recursion --owner=0 --group=0 --numeric-owner --mtime="@$epoch" -T "$scratch/list" -cf - | gzip -n -9 >"$file"
    else
      tar -C "$stage" -n --format ustar --uid 0 --gid 0 --no-mac-metadata --no-xattrs -T "$scratch/list" -cf - | gzip -n -9 >"$file"
    fi
    echo "$file"
    ;;
  appimage)
    app=$scratch/AppDir
    mkdir "$app"
    cp -pR "$stage" "$app/usr"
    install -m 755 "$here/AppRun" "$app/AppRun"
    install -m 644 "$here/$BUNDLE_ID.desktop" "$app/$BUNDLE_ID.desktop"
    install -m 644 "$icons/tradecraft-256.png" "$app/$BUNDLE_ID.png"
    ln -s "$BUNDLE_ID.png" "$app/.DirIcon"
    file=$out/$(name AppImage)
    rm -f "$file"
    # appimagetool is an AppImage too; extracting it lets it run where FUSE isn't. It writes into a scratch
    # folder, so that nothing but the AppImage reaches <out-dir>.
    ARCH=$arch APPIMAGE_EXTRACT_AND_RUN=1 "$APPIMAGETOOL" --runtime-file "$APPIMAGE_RUNTIME" "$app" "$scratch/out.AppImage"
    install -m 755 "$scratch/out.AppImage" "$file"
    echo "$file"
    ;;
  native)
    # Each format has its own rule for a pre-release, so that 0.1.0-rc.1 sorts before 0.1.0: a tilde for
    # dpkg and rpm, and letters straight after the number for pacman, which reads 0.1.0rc.1 as older.
    base=${version%%-*}
    pre=""
    if [ "$base" != "$version" ]; then pre=${version#*-}; fi
    for packager in deb rpm archlinux; do
      case $packager in
        deb) ext=deb v=$base${pre:+"~$pre"} ;;
        rpm) ext=rpm v=$base${pre:+"~$pre"} ;;
        archlinux) ext=pkg.tar.zst v=$base$pre ;;
      esac
      file=$out/$(name "$ext")
      rm -f "$file"
      STAGE=$stage NFPM_ARCH=$goarch PKG_VERSION=$v SOURCE_DATE_EPOCH=$epoch \
        "$NFPM" package --config "$here/nfpm.yaml" --packager "$packager" --target "$file" >&2
      echo "$file"
    done
    ;;
esac
