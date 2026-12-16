# syntax=docker/dockerfile:1
# TradeCraft's server image. It compiles nothing: stage.sh puts the release's own Linux server binaries and
# their licence files beside this file, and Buildx picks the binary of each platform:
#
#   dist/server/linux-amd64/tradecraft-server
#   dist/server/linux-arm64/tradecraft-server
#   dist/server/linux-armv7/tradecraft-server
#   dist/doc/  LICENSE-MIT, LICENSE-APACHE, NOTICE, THIRD_PARTY_NOTICES.txt
#   home/      the empty /tradecraft, owned by the user the server runs as
#
# The base is distroless's static image for programs without cgo, pinned by the digest of its index of
# platforms: CA certificates, time zones and a nonroot user (65532), and no shell.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab

ARG TARGETARCH
ARG TARGETVARIANT
ARG VERSION=0.0.0-dev

LABEL org.opencontainers.image.title="TradeCraft server" \
      org.opencontainers.image.description="TradeCraft's charts and tools in the browser, self-hosted" \
      org.opencontainers.image.source="https://github.com/srivathsanvenkateswaran/TradeCraft" \
      org.opencontainers.image.licenses="MIT OR Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"

COPY --chmod=755 dist/server/linux-${TARGETARCH}${TARGETVARIANT}/tradecraft-server /usr/local/bin/tradecraft-server
COPY dist/doc/ /usr/share/doc/tradecraft/
COPY --chown=65532:65532 home/ /tradecraft/

# The data and custom indicators live in the volume. The server answers on every interface of the
# container, and with the host code (TC_HOST_PAIRING) the owner's browser behind Docker's network becomes
# the host: no address is trusted for that. Every other browser pairs with the ordinary code.
ENV TRADECRAFT_ROOT=/tradecraft \
    HOST=0.0.0.0 \
    PORT=3777 \
    TC_HOST_PAIRING=1
VOLUME /tradecraft
EXPOSE 3777
USER 65532:65532

# health asks the server on /tradecraft's data folder, over the container's own loopback.
HEALTHCHECK --interval=30s --timeout=10s --start-period=20s --retries=3 \
  CMD ["/usr/local/bin/tradecraft-server", "health"]

ENTRYPOINT ["/usr/local/bin/tradecraft-server"]
