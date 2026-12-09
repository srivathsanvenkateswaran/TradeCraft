# Stage 5, PR 7: The Linux Packages Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** The release workflow builds the desktop app on Ubuntu 22.04 for x86_64 and aarch64 and packs it as a tarball in the launcher's `bin/` and `share/` layout, an AppImage, a `.deb`, an `.rpm` and an Arch `.pkg.tar.zst`, each with the desktop file, AppStream metadata and icons, with declared dependencies that match what the binary links, tested by installing, upgrading and removing them in containers of Debian, Ubuntu, Fedora and Arch.

**Architecture:** One staging tree (`bin/`, `share/`) per architecture is made by `package.sh`; the tarball is that tree, the AppImage wraps it under `usr/` with an `AppRun`, and nFPM maps it under `/usr` for the three native formats from one `nfpm.yaml`. `check-deps.sh` compares `ldd`'s libraries with each format's declared dependencies; `install-test.sh` runs in containers.

**Tech Stack:** Go 1.27.1 with cgo, Gio's Linux build dependencies (as in `desktop.yml`), GitHub's `ubuntu-22.04` and `ubuntu-22.04-arm` runners, nFPM and appimagetool (pinned release binaries checked against SHA-256s in the workflow), `desktop-file-validate`, `appstreamcli validate`, Docker on the runners.

**Spec:** desktop design ("Packaging": "Linux tarball holds `bin/tradecraft` and `share/` (icon, `.desktop` file), the layout the launcher unpacks when it runs inside Flatpak"; native runners with Gio's X11, Wayland, EGL and Vulkan headers); the launcher's rules (overview: the distribution's own package, else the AppImage, else the tarball; the desktop-file id equals the bundle id); overview decisions 3, 4, 7, 14.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-7-linux`, cut from `main` once PR 6 has merged.
- **The tarball has no top folder:** `bin/tradecraft` and `share/…` at its root.
- **Ids:** the desktop file is `<bundle id>.desktop` with `StartupWMClass=<bundle id>` (Gio's `app.ID`), the icon name and the AppStream id are the bundle id.
- **The maintainer field names no person:** `TradeCraft contributors` and the repository's issues address; never an email address.
- **No libraries are bundled** in the AppImage: Gio links only system graphics and windowing libraries (EGL, Wayland, X11, xkbcommon, Vulkan loader) and glibc, which an AppImage must take from the host.

## Review Focus

- **A machine without a GUI library** (overview Review Focus 5). Task R28 `check-deps.sh`.
- **An upgrade and a removal** with `apt`, `dnf` and `pacman` (overview Review Focus 1). Task R28 `install-test.sh`.
- **An AppImage without FUSE** (a container, some minimal installs). Expected: `--appimage-extract-and-run` works, and the README says so. Task R28 `install-test.sh`.

---

### Task R27: The staging tree, the tarball, the desktop file and AppStream data

**Files:**
- Create: `build/release/linux/package.sh`, `build/release/linux/io.github.srivathsanvenkateswaran.tradecraft.desktop`, `io.github.srivathsanvenkateswaran.tradecraft.metainfo.xml.in`, `build/release/linux_test.go`
- Modify: `.github/workflows/release.yml` (a `linux` job, matrix `ubuntu-22.04` x86_64 and `ubuntu-22.04-arm` aarch64, needs `page`)

The desktop file: `Type=Application`, `Name=TradeCraft`, `Comment=Charts, indicators, alerts and paper trading on your own computer`, `Exec=tradecraft`, `Icon=<bundle id>`, `Terminal=false`, `Categories=Office;Finance;`, `StartupWMClass=<bundle id>`, `Keywords=charts;trading;stocks;crypto;indicators;`. The metainfo: the bundle id, `<name>TradeCraft</name>`, a one-line summary and a short description in our words, `metadata_license` CC0-1.0, `project_license` `MIT OR Apache-2.0`, homepage the landing page, `bugtracker` the issues page, `<launchable type="desktop-id">`, `<content_rating type="oars-1.1"/>`, one `<release>` filled with the version and date. Staging: `bin/tradecraft`; `share/applications/`; `share/icons/hicolor/<n>x<n>/apps/<bundle id>.png` for 16, 24, 32, 48, 64, 128, 256, 512 and `scalable/apps/<bundle id>.svg`; `share/metainfo/`; `share/doc/tradecraft/` with the licence files and notices.

- [ ] **Step 1: Write the failing tests:** `TestTheTarballHasNoTopFolder` and `TestTheTarballLayout` (on a tarball from the dry run or one `package.sh` makes in the test from a stub binary: the paths above, `bin/tradecraft` executable); `TestTheDesktopFileIds` (file name, `Icon`, `StartupWMClass` all the bundle id).
- [ ] **Step 2: Run** `go test ./build/release/ -run 'Tarball|DesktopFileIds'`. Expected: FAIL.
- [ ] **Step 3: Implement** `package.sh -tarball`, the two files and the job; the job runs `desktop-file-validate` and `appstreamcli validate --no-net` on them.
- [ ] **Step 4: Run** the tests and the dry run. Expected: PASS; both tarballs in the artifacts.
- [ ] **Step 5: Commit** `git commit -m "Linux: the tarball in the launcher's layout, with desktop file, AppStream data and icons"`

---

### Task R28: AppImage, `.deb`, `.rpm`, Arch package; dependencies and install tests

**Files:**
- Create: `build/release/linux/nfpm.yaml`, `AppRun`, `check-deps.sh`, `install-test.sh`
- Modify: `build/release/linux/package.sh` (`-appimage`, `-native`), `.github/workflows/release.yml` (the `linux` job packs all five; a `linux-test` job per architecture runs `install-test.sh`)

`nfpm.yaml`: `name: tradecraft`, `version` from the environment (`0.1.0-rc.1` becomes nFPM's version and prerelease fields), `arch` from the job, `maintainer: TradeCraft contributors (https://github.com/srivathsanvenkateswaran/TradeCraft/issues)`, `homepage` the landing page, `license: MIT OR Apache-2.0`, `description` one line; contents the staging tree under `/usr`; `overrides` with `depends` per format (`deb`, `rpm`, `archlinux`), each the packages that provide what `ldd bin/tradecraft` lists. AppImage: `AppDir/usr/` is the staging tree, `AppDir/AppRun` runs `$APPDIR/usr/bin/tradecraft "$@"`, the desktop file and 256 icon at `AppDir/`'s root, `ARCH=<x86_64|aarch64> appimagetool AppDir <asset name>`.

`check-deps.sh <binary> <nfpm.yaml>`: for every library `ldd` lists outside glibc's own, finds its Debian package with `dpkg -S` on the runner and fails unless the `deb` list has it; checks the `rpm` and `archlinux` lists have one entry for each Debian entry, by a table in the script (`libegl1` ↔ `libglvnd-egl` ↔ `libglvnd`, and so on), which `install-test.sh` then proves.

`install-test.sh <arch> <dir>`: in `debian:12` and `ubuntu:24.04`, `apt-get install -y ./tradecraft-…deb` then `tradecraft -version`; in `fedora:41`, `dnf install -y ./….rpm` then the same; in `archlinux` (x86_64 only; aarch64 marked "no official image" and skipped), `pacman -U --noconfirm`; in `ubuntu:22.04` with only the `deb`'s dependencies, the AppImage with `--appimage-extract-and-run -version` and the tarball's `bin/tradecraft -version`. For `.deb` and `.rpm` also: install a build stamped `0.1.0-rc.1`, write `~/.config/TradeCraft/data/marker.txt`, upgrade to one stamped `0.1.0`, check the version and the marker, remove the package, check the marker is still there. `-version` exits before any window, but the dynamic loader has resolved every library by then, so it proves the dependencies.

- [ ] **Step 1: Write the failing checks:** `check-deps.sh` against an `nfpm.yaml` with empty dependency lists, and `install-test.sh` against missing packages, in the dry run. Expected: FAIL, naming the missing libraries.
- [ ] **Step 2: Implement** `nfpm.yaml`, `AppRun`, the packing, and fill the dependency lists from `check-deps.sh`'s output on both architectures.
- [ ] **Step 3: Run** the dry run. Expected: ten Linux files; `check-deps.sh` and `install-test.sh` pass on both architectures; `check -families macos,windows,linux,server,cli` passes with all 29 files.
- [ ] **Step 4: Check by hand** on a Linux desktop (the owner's machine or a VM): the AppImage starts from the file manager after `chmod +x` (or GNOME's "Allow executing"), the `.deb` puts TradeCraft in the app grid with its icon, the window's taskbar entry groups under that icon (the WM class matches), an alert's notification appears. Note each in the PR.
- [ ] **Step 5: Commit** `git commit -m "Linux: AppImage, deb, rpm and Arch packages with checked dependencies and install tests"`

---

### Task R29: The README

**Files:**
- Modify: `README.md` (the download section's Linux rows; "Install on Linux")

- [ ] **Step 1: Write** which file for which system (`.deb` for Debian and Ubuntu, `.rpm` for Fedora and openSUSE, `.pkg.tar.zst` for Arch, AppImage for the rest, the tarball for the launcher and by hand), the install command for each, the AppImage's `chmod +x` and the FUSE note, the libraries the AppImage and tarball need (from `check-deps.sh`), that servers want `tradecraft-server` instead, where the data is, how to remove each.
- [ ] **Step 2: Check** each command once in its container.
- [ ] **Step 3: Commit** `git commit -m "README: installing on Linux"`

## Self-review notes

- Gio's Linux build dependencies come from `desktop.yml`'s `test` job (`libegl1-mesa-dev`, `libgles2-mesa-dev`, `libx11-dev`, `libxkbcommon-x11-dev`, `libx11-xcb-dev`, `libwayland-dev`, `libxcursor-dev`, `libxfixes-dev`, `libvulkan-dev`); the runtime list is whatever `ldd` shows, not this list.
- Arch has no official aarch64 container image; the aarch64 Arch package is built and named but its install test is marked skipped.
