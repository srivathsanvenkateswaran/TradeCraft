# Stage 5, PR 3: Self-Hosting, Docker and the Host's Own Browser Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `tradecraft-server` runs well as a self-hosted service: in Docker the host's own browser opens TradeCraft without pairing and can enter keys, as it can outside Docker, while every other machine still pairs; a Dockerfile and `compose.yaml` that the release workflow builds from its own binaries; and a systemd unit and short README for the server archive.

**Architecture:** `internal/server` learns "host peers": addresses whose connections count as the host's own, still only with a loopback `Host`, HTTP/1.1 or later and no proxy header. `ServeHTTP` marks such a request in its context, and `fromHost` reads the mark, so `hostOnly`, `gate` and `/pair` need no change. `cmd/tradecraft` takes `-host-peer` and `TC_HOST_PEER`; `gateway` reads the container's default route from `/proc/net/route`. The image copies a prebuilt binary; there is no compiler in the Dockerfile.

**Tech Stack:** Go 1.27.1, `net/netip`, Docker Buildx, `gcr.io/distroless/static-debian12:nonroot` (pinned by digest), GitHub Actions' `ubuntu-24.04` runner with Docker Engine, Docker Desktop on the reference Mac for the hand check.

**Spec:** data design ("A server on another machine": pairing, keys only from the host, host names; "Keys … Headless installs": `tradecraft keys`, `TC_KEY_*`); desktop design ("Desktop and headless binaries": `tradecraft-server` for servers, a Raspberry Pi or Docker); the README on `web/stage-1c` ("In Docker with a bridge network, connections come from the bridge, so the host's browser pairs like any other"); overview decisions 10 to 12.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-3-docker`, cut from `main`.
- **Nothing changes without the flag.** With no host peer set, every request is judged exactly as on `main`.
- **The flag never trusts a header.** A host peer is judged by its TCP peer address only; `X-Forwarded-For` and the rest still make a request "not from the host".
- **The server says it is on:** whenever a host peer is set, the startup text names the addresses and the rule that goes with them.

## Review Focus

- **The flag with the port published on every interface under Docker Desktop**, where other machines' connections also arrive from the gateway. Expected: a browser on another machine sends its own `Host` (the Mac's address), so it isn't the host; a crafted `Host: localhost` from another machine would be, which is why the compose file publishes on `127.0.0.1` and the warning says so. Task R14 `TestAHostPeerNeedsALoopbackName`, `TestTheHostPeerWarningIsPrinted`.
- **A reverse proxy in another container** reaching TradeCraft from the gateway or the bridge. Expected: its proxy headers make it "not the host". Task R14 `TestAHostPeerWithAProxyHeaderIsNotTheHost`.
- **`gateway` outside a Linux container** (a Mac running the archive with `TC_HOST_PEER=gateway` left over). Expected: the server refuses to start and says why, rather than trusting nothing or everything. Task R14 `TestGatewayWithoutProcNetRouteIsAnError`.
- **Keys in a container,** where no Secret Service runs. Expected: stage 4's key store falls back to `data/secrets.json` (0600) in the volume; `docker exec` with `tradecraft-server keys set` works; `TC_KEY_*` variables win. Task R15 Step 5.

---

### Task R14: Host peers

**Files:**
- Create: `internal/server/hostpeer.go`, `hostpeer_test.go`, `internal/server/testdata/proc-net-route`
- Modify: `internal/server/pairing.go` (`fromHost` reads the context mark), `internal/server/server.go` (`Config.HostPeers`; `ServeHTTP` sets the mark), `cmd/tradecraft/main.go` (`-host-peer`, `TC_HOST_PEER`, the startup line), `cmd/tradecraft/main_test.go`, `docs/api.md` (one paragraph under pairing)

**Interfaces:**
- Produces:

```go
// Config.HostPeers: connections from these addresses, to a loopback Host, over HTTP/1.1 or later, with
// no proxy header, count as the host's own.
HostPeers []netip.Prefix

// ParseHostPeers reads a comma-separated list of IPs, CIDRs and the word "gateway", which is the
// default route's gateway read from route (the contents of /proc/net/route). An empty spec is nil.
func ParseHostPeers(spec string, route io.Reader) ([]netip.Prefix, error)
func GatewayFromProcNetRoute(r io.Reader) (netip.Addr, error)
```

The startup text, after `Data:`:

```
  Host:  connections from 172.17.0.1 to localhost count as this computer's own (-host-peer).
         Publish the port on 127.0.0.1 only, or another machine could do the same.
```

- [ ] **Step 1: Write the failing tests:** `TestNoHostPeerByDefault` (a request from 172.17.0.1 with `Host: localhost:3777` is sent to pairing); `TestAHostPeerIsTheHost` (the same with `HostPeers: 172.17.0.1/32`: the API answers, `hostOnly` routes accept, `/pair` shows the host's page with the code); `TestAHostPeerNeedsALoopbackName` (`Host: 192.168.1.5:3777` from the peer: pairing); `TestAHostPeerWithAProxyHeaderIsNotTheHost` (`X-Forwarded-For`, `Forwarded`, `Via`); `TestHTTP10FromAHostPeerIsNotTheHost`; `TestACIDRPeer` (172.17.0.0/16 matches 172.17.5.4); `TestParseHostPeers` (`"172.17.0.1"`, `"172.17.0.0/16, gateway"`, `""`, `"nope"` → error naming it); `TestGatewayFromProcNetRoute` (the testdata file, whose default route's gateway `010011AC` is 172.17.0.1); `TestGatewayWithoutProcNetRouteIsAnError`; in `cmd/tradecraft`, `TestTheHostPeerWarningIsPrinted` and `TestHostPeerFromTheEnvironment`.
- [ ] **Step 2: Run** `go test ./internal/server/ ./cmd/tradecraft/ -run 'HostPeer|ACIDRPeer|ParseHostPeers|GatewayFrom|GatewayWithout|HTTP10From'`. Expected: FAIL.
- [ ] **Step 3: Implement.** `gateway` opens `/proc/net/route` only when the spec names it.
- [ ] **Step 4: Run** `go test ./internal/server/... ./cmd/tradecraft/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Server: -host-peer, so the host's browser behind Docker's bridge counts as the host's"`

---

### Task R15: The image, `compose.yaml` and the server archive's extras

**Files:**
- Create: `build/release/docker/Dockerfile`, `build/release/docker/compose.yaml`, `build/release/docker/home/.keep`, `build/release/docker/smoke.sh`, `build/release/server/tradecraft-server.service`, `build/release/server/README.txt`
- Modify: `.github/workflows/desktop.yml` (a `docker` job: build a linux/amd64 `tradecraft-server` with the page, build the image, run `smoke.sh`)

The Dockerfile copies `dist/server/linux-${TARGETARCH}${TARGETVARIANT}/tradecraft-server` (the release job's staging folders `linux-amd64`, `linux-arm64`, `linux-armv7`) to `/usr/local/bin/`, the licence files and the notices to `/usr/share/doc/tradecraft/`, `home/` to `/tradecraft` owned by 65532; sets `TRADECRAFT_ROOT=/tradecraft`, `HOST=0.0.0.0`, `PORT=3777`, `VOLUME /tradecraft`, `EXPOSE 3777`, `USER nonroot`, `ENTRYPOINT ["/usr/local/bin/tradecraft-server"]`; labels `org.opencontainers.image.source`, `.licenses` (`MIT OR Apache-2.0`), `.version`. No `TC_HOST_PEER` in the image.

`compose.yaml`:

```yaml
services:
  tradecraft:
    image: ghcr.io/srivathsanvenkateswaran/tradecraft-server:latest
    ports:
      - "127.0.0.1:3777:3777"  # this computer only; TC_HOST_PEER below depends on it
    environment:
      TC_HOST_PEER: gateway    # your browser on this computer counts as the host: no pairing, keys allowed
    volumes:
      - tradecraft:/tradecraft
    restart: unless-stopped
volumes:
  tradecraft:
```

`tradecraft-server.service`: `User=tradecraft`, `StateDirectory=tradecraft` (systemd creates `/var/lib/tradecraft` for that user), `Environment=TRADECRAFT_ROOT=/var/lib/tradecraft`, `ExecStart=/usr/local/bin/tradecraft-server -host 0.0.0.0`, `Restart=on-failure`, `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `WantedBy=multi-user.target`. `README.txt`: what the archive holds, how to start it, the address, pairing, keys with `tradecraft-server keys set`, the systemd unit's three commands, and the landing page's address.

- [ ] **Step 1: Write the failing smoke test** `smoke.sh`: with the image built as `tradecraft-server:smoke`, `docker compose -f compose.yaml up -d` (image overridden by `TC_IMAGE`), wait for `curl -sf http://127.0.0.1:3777/api/health`; expect 200 (the host peer works on Docker Engine); then without `TC_HOST_PEER` expect `/api/health` to answer with the pairing refusal; `docker compose logs` shows the `Host:` warning in the first run and a `Pair:` code in the second; `docker compose down -v`.
- [ ] **Step 2: Run** `build/release/docker/smoke.sh` on the Mac with Docker Desktop and no Dockerfile yet. Expected: FAIL.
- [ ] **Step 3: Implement** the Dockerfile, compose file, unit and README, and the `docker` job.
- [ ] **Step 4: Run** `smoke.sh` on the Mac (Docker Desktop) and push to see the `docker` job pass (Docker Engine on Linux). Expected: PASS on both. If Docker Desktop's connections arrive from an address other than the default route's gateway, record the address in the PR, and make `gateway` also cover it only if it is a documented Docker Desktop address; otherwise the README names the address to set.
- [ ] **Step 5: Check by hand:** `docker exec -it <container> tradecraft-server keys set finnhub` stores a test key in `/tradecraft/data/secrets.json` (mode 0600, uid 65532); a second machine on the network, with the port published on every interface and `TC_HOST_PEER` removed, gets the pairing page and the code from `docker compose logs`.
- [ ] **Step 6: Commit** `git commit -m "Docker image, compose file and systemd unit for self-hosting"`

---

### Task R16: The README

**Files:**
- Modify: `README.md` ("Open it from another machine": the Docker sentence changes; a new section "Run it on a server or in Docker")

- [ ] **Step 1: Write** the server archive's use (unpack, run `./tradecraft-server`, open `/app`; `/` is the classic version until stage 6), the systemd unit, the compose file inline with what each line does, the image's tags and platforms, the volume and where data and keys live in it, `TC_HOST_PEER` with its rule and the warning, the network variant (publish on every interface, drop `TC_HOST_PEER`, pair every browser, keys through `docker exec`), `TC_KEY_*` for keys, and the data design's advice that a home machine reaches keyless sources better than a cloud host. Replace "In Docker with a bridge network, connections come from the bridge, so the host's browser pairs like any other" with the `TC_HOST_PEER` sentence.
- [ ] **Step 2: Check** each command once on the Mac.
- [ ] **Step 3: Commit** `git commit -m "README: running TradeCraft on a server or in Docker"`

## Self-review notes

- **Checked in the code:** `fromHost` (`pairing.go:466`) requires a loopback peer, a loopback name, HTTP/1.1+ and no proxy header, and `gate`, `hostOnly` and `servePair` all call it, so a context mark read by `fromHost` covers them; `cmd/tradecraft` reads `HOST` and `PORT` through `envOr` and `envInt`.
- Until R18 builds release binaries, the `docker` job builds its own linux/amd64 binary with `go generate ./internal/webapp` first.
