# Releasing

A release is a git tag. Pushing `vX.Y.Z` (or `vX.Y.Z-rc.N` for a release candidate) makes GitHub Actions build every file, check them against a list, attest them and put them in a draft release. Publishing the draft is a separate click by the owner.

## What the workflow makes

[`.github/workflows/release.yml`](../.github/workflows/release.yml) has these jobs, in this order:

| Job | What it does | Permissions |
|---|---|---|
| `version` | Refuses a tag that is not `vX.Y.Z` or `vX.Y.Z-rc.N`. Works out the version (the tag without its `v`; `0.0.0-pr.<run number>` outside a tag), the commit and whether this is a pre-release | `contents: read` |
| `page` | `go generate ./internal/webapp`: builds the web page once and uploads `internal/webapp/dist` | `contents: read` |
| `server` | For seven platforms, with no cgo: downloads the page, builds `tradecraft-server` and `tradecraft-cli` with `-trimpath -buildvcs=true` and the version and commit in `-ldflags`, and packs each into an archive. On `linux-x86_64` it also starts the server and checks `-version`, `/app/build.json` and `/` | `contents: read` |
| `collect` | Writes `build-info.json` and `SHA256SUMS.txt` and runs `build/release check`, which wants exactly the expected files. Uploads the folder as `release` | `contents: read` |
| `attest` | Tags only. `actions/attest-build-provenance` on every file | `contents: read`, `id-token: write`, `attestations: write` |
| `draft` | Tags only. `gh release create --draft --verify-tag --generate-notes` with every file. Adds `--prerelease` for a `-rc.N` tag | `contents: write` |

`attest` needs `collect` and `draft` needs `attest`, and `collect` needs every build job, so a failed build means no release at all, not a partial one. Every file name, and the list a release must hold, comes from `build/release` (`go run ./build/release expected -version 0.1.0`), which also reads each name the way the ArtCraft launcher does. A change to the list is a change to `Expected` in `build/release/assets.go` and its test.

Each archive holds one folder, named like the archive, with the program, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE` and `THIRD_PARTY_NOTICES.txt`. `build-info.json` records the version, the commit, the Go version, the SHA-256 of the page (`dist/build.json`'s, which every server serves at `/app/build.json`) and the signing state.

`publish.yml` runs when a release is published and, for now, only writes a summary. The Docker image and the landing page are added to it by later pull requests.

## A dry run

A pull request that changes the release's files (the two workflows, `build/release`, the server and command-line programs, the page, the version and notices packages, `go.mod` and `go.sum`) runs the same jobs without `attest` and `draft`. So does `workflow_dispatch` on a branch. Nothing is published, attested or pushed; the files stay as workflow artifacts for 14 days. `go.mod`'s Go version, the page's size limit and the licence check are the other things that fail a build early.

To look at one, download the `release` artifact of the run and, in its folder:

```bash
sha256sum -c SHA256SUMS.txt
go run ./build/release check -version <the run's version> -families server,cli <folder>
tar -xzf tradecraft-server-<version>-linux-x86_64.tar.gz   # or unzip the macOS archive
./tradecraft-server-<version>-macos-arm64/tradecraft-server -version
```

The same build runs on a Mac with `go generate ./internal/webapp`, then `go build` with the flags in `release.yml`, `build/release/server/package.sh` and `build/release/server/smoke.sh`.

## Cutting a release

Nothing in the repository sets the version: it comes from the tag. A tag does not have to be signed.

```bash
git switch main && git pull
git tag v0.1.0
git push origin v0.1.0
```

For a release candidate use `v0.1.0-rc.1`. A candidate becomes a draft pre-release that members of the repository download with `gh release download`; delete it once the final release is out.

Then look over the draft on GitHub:

- the files are exactly the list (the `collect` job's `check` already said so), plus `SHA256SUMS.txt` and `build-info.json`;
- `build-info.json` has the commit you tagged, and `MacSigned` and `WindowsSigning` say what the packages are;
- the install checks in `docs/superpowers/checks/stage-5.md` (added by stage 5's last pull request) pass on a Mac, a Windows PC and a Linux machine;
- `gh attestation verify <file> --repo srivathsanvenkateswaran/TradeCraft` accepts a file.

The owner publishes the draft with the Publish release button. An agent that pushed the tag stops at "draft ready" and says so.

## The `release` environment

The jobs that read signing secrets (stage 5's macOS and Windows pull requests) run in the repository's `release` environment. It is set up by the owner under Settings, Environments:

- the owner as the required reviewer, and "Prevent self-review" off, since agents push tags under the owner's account;
- a deployment rule that admits only tags matching `v*`;
- the secrets, which only that environment holds. The names the later pull requests read: `MACOS_CERTIFICATE_P12`, `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID`, and a Windows signing service's secrets once one is chosen.

Beside it, a tag ruleset so that only the owner and admins can create `v*` tags, and, for the image, the `tradecraft-server` package made public after its first push. The jobs in this pull request name no environment, because a workflow that names one that doesn't exist creates it with no protection. Approving a deployment to `release`, and publishing a release, are the owner's own clicks; no agent does either, although `gh` would let it.

A build without the secrets still succeeds and says so in `build-info.json`.

## Withdrawing a bad release

Mark the release a pre-release, or delete it (`gh release delete vX.Y.Z --cleanup-tag` also removes the tag). Once the image exists, move `latest` back with `docker buildx imagetools create` from the last good tag's image. Fix the problem and cut the next version: a published version's files are never replaced.
