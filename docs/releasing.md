# Releasing

A release is a git tag. Pushing `vX.Y.Z` (or `vX.Y.Z-rc.N` for a release candidate) makes GitHub Actions build every file, check them against a list, attest them and put them in a draft release. Publishing the draft is a separate click by the owner.

## What the workflow makes

[`.github/workflows/release.yml`](../.github/workflows/release.yml) has these jobs, in this order:

| Job | What it does | Permissions |
|---|---|---|
| `version` | Refuses a tag that is not `vX.Y.Z` or `vX.Y.Z-rc.N`, and a tag whose commit is not main's head or one of its ancestors. Works out the version (the tag without its `v`; `0.0.0-pr.<run number>` outside a tag), the commit and whether this is a pre-release | `contents: read` |
| `page` | `go generate ./internal/webapp`: builds the web page once and uploads `internal/webapp/dist` | `contents: read` |
| `server` | For seven platforms, with no cgo: downloads the page, builds `tradecraft-server` and `tradecraft-cli` with `-trimpath -buildvcs=true` and the version and commit in `-ldflags`, checks with `go version -m` that both binaries say `vcs.modified=false` and the built commit, and packs each into an archive. On `linux-x86_64` it also starts the server and checks `-version`, `/app/build.json` and `/` | `contents: read` |
| `collect` | Writes `build-info.json` and `SHA256SUMS.txt` and runs `build/release check`, which wants exactly the expected files. Uploads the folder as `release` | `contents: read` |
| `attest` | Tags only. `actions/attest-build-provenance` on every file | `contents: read`, `id-token: write`, `attestations: write` |
| `draft` | Tags only. Checks the files again against the expected list, then runs `build/release/draft.sh` (see "If the draft job fails"). Adds `--prerelease` for a `-rc.N` tag | `contents: write` |

`attest` needs `collect` and `draft` needs `attest`, and `collect` needs every build job, so a failed build means no release at all, not a partial one. Every file name, and the list a release must hold, comes from `build/release` (`go run ./build/release expected -version 0.1.0`), which also reads each name the way the ArtCraft launcher does. A change to the list is a change to `Expected` in `build/release/assets.go` and its test.

Each archive holds one folder, named like the archive, with the program, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE` and `THIRD_PARTY_NOTICES.txt`. `build-info.json` records the version, the commit, the Go version, the SHA-256 of the page (`dist/build.json`'s, which every server serves at `/app/build.json`) and the signing state.

`publish.yml` runs when a release is published and, for now, only writes a summary. The Docker image and the landing page are added to it by later pull requests.

## A dry run

A pull request that changes the release's files (the two workflows, `build/release`, the server and command-line programs, the page, the version and notices packages, `go.mod` and `go.sum`) runs the same jobs without `attest` and `draft`. So does `workflow_dispatch` on a branch. Nothing is published, attested or pushed; every artifact (`page`, `assets-*`, `docker-bin-*`, `release`) stays 14 days.

To look at one, download the `release` artifact of the run into a scratch folder, and from the repository's root:

```bash
dl=/path/to/the/downloaded/release   # the folder with SHA256SUMS.txt in it
(cd "$dl" && sha256sum -c SHA256SUMS.txt)   # on a Mac: shasum -a 256 -c
go run ./build/release check -version <the run's version> -families server,cli "$dl"
unzip -q "$dl"/tradecraft-server-<version>-macos-arm64.zip -d "$dl/x"   # a .tar.gz on Linux
"$dl"/x/tradecraft-server-<version>-macos-arm64/tradecraft-server -version
build/release/server/verify-stamp.sh <the run's commit> "$dl"/x/*/tradecraft-server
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

Before tagging, check that the `desktop` workflow is green on the commit you tag: no tests run on a tag, and a release is built from whatever the tag names. Then look over the draft on GitHub:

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

Beside it, a tag ruleset on `v*` that restricts creating, **updating and deleting** tags to the owner and admins (the owner bypassing, so that `--cleanup-tag` still works). The `version` job's check that the commit is on main catches an accident, not a person who means it, because a tag runs the workflow file of its own commit; and `draft.sh` notices a tag that moved during a run, but only the ruleset stops it being moved later. Also, for the image, the `tradecraft-server` package made public after its first push. The jobs in this pull request name no environment, because a workflow that names one that doesn't exist creates it with no protection. Approving a deployment to `release`, and publishing a release, are the owner's own clicks; no agent does either, although `gh` would let it.

A build without the secrets still succeeds and says so in `build-info.json`.

## If the draft job fails

`gh release create --draft` neither refuses a tag that already has a release nor cleans up after a failed upload, so `build/release/draft.sh` does both. It refuses when any release for the tag exists (a draft or a published one), and refuses when the tag does not name the commit that was built, before the create and again after it. When the create fails, the tag moved, or the draft's files are not exactly the release's, it deletes the draft it made, by id: only a draft whose author is `github-actions[bot]`, and never a release that was there before. Listings and deletes that fail are tried again a few times (`RETRIES`, `RETRY_SLEEP`). If they keep failing, the job says it could not confirm that the draft is gone, and then you must delete that draft on the releases page before rerunning. A draft that does not show in the listing within the tries is reported as unchecked, with the same advice.

The script cannot catch a job that is cancelled or times out: that can leave a draft with some or all files. After any cancelled, timed-out or failed `draft` job, open the releases page first.

If the job says a release already exists for the tag, decide whether it is a leftover (then delete it by hand on the GitHub page) or the release itself. If it says the tag moved, do not rerun: delete the tag and any draft of this run, and tag again. Otherwise, once the page shows no draft for the tag, "Re-run failed jobs" is safe.

## Withdrawing a bad release

Mark the release a pre-release, or delete it (`gh release delete vX.Y.Z --cleanup-tag` also removes the tag). Once the image exists, move `latest` back with `docker buildx imagetools create` from the last good tag's image. Fix the problem and cut the next version: a published version's files are never replaced.
