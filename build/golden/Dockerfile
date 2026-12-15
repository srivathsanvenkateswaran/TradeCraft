# The platform the golden images are drawn on: Mesa's software renderer on linux/amd64. Another
# Mesa or GPU antialiases differently, so a change here can mean new golden images.
# run.sh builds and runs this image.
FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c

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
