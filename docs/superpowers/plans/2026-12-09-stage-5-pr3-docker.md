# Stage 5, PR 3: Self-Hosting, Docker and the Host Pairing Code Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `tradecraft-server` runs well as a self-hosted service. A server started with `-host-pairing` (the Docker image's default) prints a one-time **host code** at start; the browser that types it on `/pair` is paired as the host and may do what only the host may (keys, custom indicators, pairing others, stopping the server), so the host's own browser behind Docker's bridge network needs no address to be trusted. The release builds the image from its own Linux server archives and pushes it when a release is published; the server archives gain a systemd unit and a short README.

**Architecture:** `internal/server`'s `Pairing` keeps a second code, the host code, beside the ordinary one: it is made at start when `Config.HostPairing` is on and on request from the host, lasts 15 minutes, pairs one browser, and marks that browser `Host: true` in `pairing.json`. `ServeHTTP` puts a "from the host" mark in the request's context for such a browser's requests, before its `/pair` branch, which comes ahead of `gate`; `fromHost` reads the mark as well as the loopback rule, so `hostOnly`, `/pair`, `/api/pairing*` and `/api/shutdown` need no change. `gate` needs one: it returns early for the host, and a host browser's requests must still end when it is revoked (`pairedBrowser.gone`). No address, gateway or CIDR is ever trusted. `cmd/tradecraft` takes `-host-pairing` (`TC_HOST_PAIRING=1`) and reads `-host-name` from `TC_HOST_NAME` as well. The Dockerfile copies a prebuilt binary; there is no compiler in it.

**Tech Stack:** Go 1.27.1, Docker Buildx, `gcr.io/distroless/static-debian12:nonroot` (pinned by digest), GitHub Actions' `ubuntu-24.04` runner with Docker Engine, Docker Desktop on the reference Mac for the hand check, `gh attestation`.

**Spec:** data design ("A server on another machine": pairing, keys only from the host, host names; "Keys … Headless installs": `tradecraft keys`, `TC_KEY_*`); desktop design ("Desktop and headless binaries": `tradecraft-server` for servers, a Raspberry Pi or Docker); the README ("Open it from another machine": "In Docker with a bridge network, connections come from the bridge, so the host's browser pairs like any other"); the owner's ruling of 2026-12-09 (a one-time host pairing code; no address passes as the host); overview decisions 10 to 12.

> **Refreshed 2026-12-15** against `main` at `eb48466e` (stage 1c is merged; stage 4's PR 2 and this stage's PR 4 to 7 aren't). What changed:
>
> - `/pair` is answered before `gate`, so the host mark is set ahead of both. `gate` lets the host through without watching for a revoked browser, so it needs a change the plan had ruled out; a test covers it.
> - `/licenses` is answered without pairing, which needs nothing here.
> - `hostOnly`'s message names custom indicators only until stage 4's PR 2 changes it. Branch conditions and the README's place are current.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-3-docker`, cut from `main` once stage 4's PR 2 (`tradecraft keys`, `data/secrets.json`, `TC_KEY_*`) and this stage's PR 7 have merged.
- **Nothing changes without the flag.** With `-host-pairing` off, every request is judged exactly as on `main`; the ordinary code never makes a host.
- **No address passes as the host** except loopback, as today. The host code is the only other way, and only a browser that typed it holds a host cookie.
- **The host code is shown only where the host's owner sees it:** the server's own terminal or log (`docker compose logs`), the host's `/pair` page, and `tradecraft-server pairing host-code` run on the host (inside the container: `docker exec`). It is never sent to a page that isn't already the host's.
- Files this PR shares with stage 4: `internal/server/server.go`, `internal/server/pairing.go`, `cmd/tradecraft/main.go`; each change here is a few lines at a named place, merged by the controller if another lands first.

## Review Focus

- **Another machine or container that reaches the port** (the port published on every interface, another container through `host.docker.internal`, a forged `Host: localhost`). Expected: it gets the pairing page like any other browser, since nothing about its address or headers makes it the host. Task R14 `TestNoAddressIsTheHost`, R15 `smoke.sh` (a second container).
- **A wrong host code typed repeatedly.** Expected: the ordinary code's limits apply to both codes together (5 wrong from one address, 20 from all, then a pause), and a pause stops both. Task R14 `TestWrongHostCodesCountWithTheOthers`.
- **Revoking a host browser,** and a restart. Expected: revoking ends its host rights at once; after a restart it stays a host browser (its hash is in `pairing.json`), and a new host code is printed only when `-host-pairing` is on and no host browser has been seen within the last 90 days. Task R14 `TestRevokingAHostBrowserEndsItsRights`, `TestAHostBrowserSurvivesARestart`, `TestTheHostCodeIsPrintedWhenNeeded`.
- **The network variant:** browsers on other machines reach the container by the Docker host's name or address. Expected: with `TC_HOST_NAME` set to that name, they get the pairing page (not a 403), pair with the ordinary code, and can't enter keys. Task R14 `TestHostNameFromTheEnvironment`, R15 Step 5.
- **Keys in a container,** where no Secret Service runs. Expected: stage 4's key store falls back to `data/secrets.json` (0600) in the volume; the host browser enters keys in Settings › Data; `docker exec … tradecraft-server keys set` works; `TC_KEY_*` variables win. Task R15 Step 5.

---

### Task R14: The host pairing code

**Files:**
- Create: `internal/server/hostcode_test.go`
- Modify: `internal/server/pairing.go` (the host code beside the code; `pairedBrowser.Host`; `try` accepts either; `fromHost` reads the context mark), `pairing_page.go` (the host's `/pair` page shows the host code when it is on; the browser list marks host browsers), `internal/server/server.go` (`Config.HostPairing`; `ServeHTTP` sets the mark for a host browser, after `hostAllowed`), `routesPairing` (`POST /api/pairing/host-code`, host only, makes a fresh host code), `cmd/tradecraft/main.go` (`-host-pairing`, `TC_HOST_PAIRING`, `TC_HOST_NAME`; the startup lines), `cmd/tradecraft/main_test.go`, the `pairing` command stage 4's PR 2 routes from `cmd/tradecraft` to `internal/cli` (`pairing host-code`), `docs/api.md`

**Interfaces:**
- Produces:

```go
// Config
HostPairing bool // print a host code at start; a browser that types it is paired as the host
// Pairing
func (p *Pairing) HostCode() (string, time.Time) // makes one when there is none or it has expired
// Browser gains: Host bool `json:"host,omitempty"`
// POST /api/pairing/host-code (host only) → {"code": "ABCD-EFGH", "until": "…"}
```

The startup text, after `Data:`, when `-host-pairing` is on and no host browser has been seen within 90 days:

```
  Host:  open http://localhost:3777/pair on this computer and type ABCD-EFGH  (until 14:05)
         It pairs that browser as this computer's own: keys, indicators, pairing others.
```

- [ ] **Step 1: Write the failing tests:** `TestNoHostCodeWithoutTheFlag`; `TestHostCodePairsAsTheHost` (a request from 172.17.0.1 with `Host: localhost:3777` types the host code: its cookie then passes `hostOnly`, `GET /api/pairing`, a key `PUT` of stage 4's `/api/sources`); `TestTheOrdinaryCodeIsNotTheHost`; `TestTheHostCodeIsOneTime`; `TestTheHostCodeExpires` (15 minutes); `TestNoAddressIsTheHost` (from 172.17.0.1, any CIDR, with `Host: localhost` and no cookie: the pairing page; there is no address flag); `TestWrongHostCodesCountWithTheOthers`; `TestRevokingAHostBrowserEndsItsRights` (an open event stream of its ends too); `TestAHostBrowserSurvivesARestart`; `TestTheHostCodeIsPrintedWhenNeeded`; `TestAFreshHostCodeOnlyFromTheHost` (`POST /api/pairing/host-code` from a paired non-host browser: 403); `TestHostNameFromTheEnvironment` (`TC_HOST_NAME=pi.local`: a request with `Host: pi.local:3777` from another address gets the pairing page, not 403).
- [ ] **Step 2: Run** `go test ./internal/server/ ./cmd/tradecraft/ -run 'HostCode|OrdinaryCode|NoAddressIsTheHost|WrongHostCodes|HostBrowser|FreshHostCode|HostNameFrom'`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./internal/server/... ./cmd/tradecraft/... ./internal/cli/...`. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Server: a one-time host pairing code, so the host's browser behind Docker counts as the host's"`

---

### Task R15: The image, `compose.yaml`, the server archive's extras, and the release jobs

**Files:**
- Create: `build/release/docker/Dockerfile`, `build/release/docker/compose.yaml`, `build/release/docker/compose.network.yaml`, `build/release/docker/home/.keep`, `build/release/docker/smoke.sh`, `build/release/server/tradecraft-server.service`, `build/release/server/README.txt`
- Modify: `build/release/server/package.sh` (adds `README.txt`, and on Linux the unit), `.github/workflows/release.yml` (a `docker` job), `.github/workflows/publish.yml` (an `image` job), `.github/workflows/desktop.yml` (a `docker` job on pull requests that touch `build/release/docker/` or `internal/server/`)

The Dockerfile copies `dist/server/linux-${TARGETARCH}${TARGETVARIANT}/tradecraft-server` (staging folders `linux-amd64`, `linux-arm64`, `linux-armv7`; the armv7 binary built with `GOARM=7`) to `/usr/local/bin/`, the licence files and notices to `/usr/share/doc/tradecraft/`, and `home/` to `/tradecraft` owned by 65532; sets `TRADECRAFT_ROOT=/tradecraft`, `HOST=0.0.0.0`, `PORT=3777`, `TC_HOST_PAIRING=1`, `VOLUME /tradecraft`, `EXPOSE 3777`, `USER nonroot`, `ENTRYPOINT ["/usr/local/bin/tradecraft-server"]`; labels `org.opencontainers.image.source`, `.licenses` (`MIT OR Apache-2.0`), `.version`.

`compose.yaml`:

```yaml
services:
  tradecraft:
    image: ghcr.io/srivathsanvenkateswaran/tradecraft-server:latest
    ports:
      - "127.0.0.1:3777:3777"  # this computer only; compose.network.yaml opens it to your network
    volumes:
      - tradecraft:/tradecraft
    restart: unless-stopped
volumes:
  tradecraft:
```

`compose.network.yaml` is the same with `"3777:3777"` and `environment: TC_HOST_NAME: "<this computer's name or address on your network>"`, with a comment that every browser pairs with the ordinary code from `docker compose logs`, and only the one that typed the host code may enter keys.

`tradecraft-server.service`: `User=tradecraft`, `StateDirectory=tradecraft`, `Environment=TRADECRAFT_ROOT=/var/lib/tradecraft`, `ExecStart=/usr/local/bin/tradecraft-server -host 0.0.0.0 -host-pairing`, `Restart=on-failure`, `NoNewPrivileges=yes`, `ProtectSystem=strict`, `ProtectHome=yes`, `WantedBy=multi-user.target`. `README.txt`: what the archive holds; how to start it; the address; pairing and the host code; keys with `tradecraft-server keys set`; the unit's commands, starting with the user it needs: `sudo useradd --system --home-dir /var/lib/tradecraft --shell /usr/sbin/nologin tradecraft`, then `sudo install -m 755 tradecraft-server /usr/local/bin/`, `sudo cp tradecraft-server.service /etc/systemd/system/`, `sudo systemctl enable --now tradecraft-server`, and `sudo journalctl -u tradecraft-server` for the codes; the landing page's address.

Release jobs: `release.yml`'s `docker` job (needs `server`) builds the three platforms with Buildx and, separately, a `linux/amd64` image with `--load` for `smoke.sh` (a multi-platform image can't be loaded without the containerd store); it never pushes. `publish.yml`'s `image` job, on `release: published`: downloads the three Linux server archives, checks them with `gh attestation verify --repo srivathsanvenkateswaran/TradeCraft` and against `SHA256SUMS.txt`, unpacks them into the Dockerfile's staging layout, pushes `ghcr.io/srivathsanvenkateswaran/tradecraft-server:<version>` (and `latest` for a release that isn't a pre-release), and attests the image with `actions/attest-build-provenance` and `push-to-registry: true`; `packages: write`, `id-token: write` and `attestations: write` in that job only.

- [ ] **Step 1: Write the failing smoke test** `smoke.sh <image>`: `docker compose -f compose.yaml up -d` (image from `TC_IMAGE`); wait for the `Host:` line in `docker compose logs` and read the host code from it; `curl -s http://127.0.0.1:3777/api/health` from the runner: the pairing refusal (no address is the host); post the host code to `/pair` with `Origin` set, keep the cookie, and `curl` `/api/health` with it: 200, and `GET /api/pairing` with it: 200; from a second container on the default network, `curl -H 'Host: localhost:3777' http://host.docker.internal:3777/api/pairing` (Docker Desktop) or the bridge gateway's address (Docker Engine): the pairing refusal; `docker compose down -v`.
- [ ] **Step 2: Run** `build/release/docker/smoke.sh` on the Mac with Docker Desktop and no Dockerfile yet. Expected: FAIL.
- [ ] **Step 3: Implement** the Dockerfile, both compose files, the unit, `README.txt`, `package.sh`'s additions and the jobs.
- [ ] **Step 4: Run** `smoke.sh` on the Mac (Docker Desktop) and push to see the `docker` job pass (Docker Engine), and the release dry run. Expected: PASS on both; the server archives hold `README.txt` (and the unit on Linux); `check` passes.
- [ ] **Step 5: Check by hand:** in the host browser after the host code, Settings › Data takes a test Finnhub key and `/tradecraft/data/secrets.json` is mode 0600, uid 65532; `docker exec -it <container> tradecraft-server keys list` shows it masked; with `compose.network.yaml` and `TC_HOST_NAME` set, a second machine on the network gets the pairing page, pairs with the ordinary code from the logs, and finds no key field; the systemd unit on a Raspberry Pi or a Linux VM starts after the `useradd`, and `journalctl` shows both codes.
- [ ] **Step 6: Commit** `git commit -m "Docker image built from the release's own archives, compose files, systemd unit and the server's README"`

---

### Task R16: The README

**Files:**
- Modify: `README.md` ("Open it from another machine": the Docker sentence changes; a new section "Run it on a server or in Docker")

- [ ] **Step 1: Write** the server archive's use (unpack, run `./tradecraft-server`, open `/app`; `/` is the classic version until stage 6); `-host-pairing` and the host code, what a host browser may do, how to get a fresh code and how to revoke one; the systemd unit with the `useradd` line first; `compose.yaml` inline with what each line does; `compose.network.yaml` and `TC_HOST_NAME`; the image's tags and platforms and how to check its attestation; the volume and where data and keys live in it; `TC_KEY_*`; the data design's advice that a home machine reaches keyless sources better than a cloud host. Replace "In Docker with a bridge network, connections come from the bridge, so the host's browser pairs like any other" with the host code's sentence.
- [ ] **Step 2: Check** each command once on the Mac.
- [ ] **Step 3: Commit** `git commit -m "README: running TradeCraft on a server or in Docker"`

## Self-review notes

- **Checked in the code:** `fromHost` (`pairing.go:466`) requires a loopback peer, a loopback name, HTTP/1.1+ and no proxy header, and `gate`, `hostOnly`, `servePair`, `/api/shutdown` and `routesPairing` all call it, so a context mark read by `fromHost` covers them, but for revoking (`gate`); `try` pairs one browser per code and counts wrong codes per address and in all; `hostAllowed` (`server.go`) accepts loopback names, `HostNames` and the machine's own addresses, so in a container another machine's `Host` needs `-host-name`; `cmd/tradecraft` reads `HOST` and `PORT` through `envOr` and `envInt` and has no subcommand until stage 4's PR 2.
- The first version of this plan trusted the bridge gateway's address (`TC_HOST_PEER=gateway`). The review showed that on Docker Desktop other containers, and other machines when the port is published on every interface, also arrive from the gateway, and the owner ruled address trust out for the host code.
