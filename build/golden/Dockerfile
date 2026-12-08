# The platform the golden images are drawn on: Mesa's software renderer on linux/amd64. Another
# Mesa or GPU antialiases differently, so a change here can mean new golden images.
# run.sh builds and runs this image.
FROM golang:1.27.1-trixie@sha256:8f58fd67ea075142d947a60e0caa4317746a55118d312f027793d382c7741734

RUN apt-get update && apt-get install -y --no-install-recommends \
		pkg-config libegl1-mesa-dev libgles2-mesa-dev libx11-dev libxkbcommon-x11-dev \
		libx11-xcb-dev libwayland-dev libxcursor-dev libxfixes-dev \
	&& rm -rf /var/lib/apt/lists/*

# Gio's headless window needs no X server with the surfaceless platform.
ENV EGL_PLATFORM=surfaceless LIBGL_ALWAYS_SOFTWARE=1

# run.sh runs as the caller, so that files written to the repository are the caller's. These are
# the places that user can write to; run.sh keeps /cache in a volume.
RUN mkdir -m 1777 /cache
ENV HOME=/tmp GOCACHE=/cache/build GOMODCACHE=/cache/mod

WORKDIR /src
