# Releasing

A release is a git tag. Pushing `vX.Y.Z` (or `vX.Y.Z-rc.N` for a release candidate) makes GitHub Actions build every file, check them against a list, attest them and put them in a draft release. Publishing the draft is a separate click by the owner.

## What the workflow makes

[`.github/workflows/release.yml`](../.github/workflows/release.yml) has these jobs, in this order:

| Job | What it does | Permissions |
|---|---|---|
| `version` | Refuses a tag that is not `vX.Y.Z` or `vX.Y.Z-rc.N`, and a tag whose commit is not main's head or one of its ancestors. Works out the version (the tag without its `v`; `0.0.0-pr.<run number>` outside a tag), the commit and whether this is a pre-release | `contents: read` |
| `page` | `go generate ./internal/webapp`: builds the web page once and uploads `internal/webapp/dist` | `contents: read` |
| `server` | For five platforms (not the Mac's, which `macos` builds), with no cgo: downloads the page, builds `tradecraft-server` and `tradecraft-cli` with `-trimpath -buildvcs=true` and the version and commit in `-ldflags`, checks with `go version -m` that both binaries say `vcs.modified=false` and the built commit, and packs each into an archive. On `linux-x86_64` it also starts the server and checks `-version`, `/app/build.json` and `/` | `contents: read` |
| `macos` | On a macOS runner: builds the desktop app for arm64 and x86_64 (cgo, `-mmacosx-version-min=13.0`, `-X gioui.org/app.ID=<bundle id>`) and the server and the command line for both, checks every binary's build stamp, joins the app's slices with `lipo` into `TradeCraft.app` (`build/release/macos/bundle.sh`), makes `tradecraft-<version>-macos-universal.dmg` (`dmg.sh`), packs the four Mac zips, and runs `verify.sh` on the app and the image. Signs and notarises when the Apple secrets are set (see "Signing on a Mac"). Uploads `assets-macos`. On a tag it runs in the `release` environment | `contents: read` |
| `collect` | Writes `build-info.json` and `SHA256SUMS.txt` and runs `build/release check`, which wants exactly the expected files. Uploads the folder as `release` | `contents: read` |
| `attest` | Tags only. `actions/attest-build-provenance` on every file | `contents: read`, `id-token: write`, `attestations: write` |
| `draft` | Tags only. Checks the files again against the expected list, then runs `build/release/draft.sh` (see "If the draft job fails"). Adds `--prerelease` for a `-rc.N` tag | `contents: write` |

`attest` needs `collect` and `draft` needs `attest`, and `collect` needs every build job (`macos` included), so a failed build means no release at all, not a partial one. Every file name, and the list a release must hold, comes from `build/release` (`go run ./build/release expected -version 0.1.0`), which also reads each name the way the ArtCraft launcher does. A change to the list is a change to `Expected` in `build/release/assets.go` and its test. The icons the packages use are drawn from the logo by `go run ./build/icons` into `build/release/icons`; a test fails when the committed files are not what it makes.

Each archive holds one folder, named like the archive, with the program, `LICENSE-MIT`, `LICENSE-APACHE`, `NOTICE` and `THIRD_PARTY_NOTICES.txt`. `build-info.json` records the version, the commit, the Go version, the SHA-256 of the page (`dist/build.json`'s, which every server serves at `/app/build.json`) and the signing state.

`publish.yml` runs when a release is published. It writes a summary and builds the project's page (`site/`, filled by `go run ./build/site` from the latest stable release and its `build-info.json`), and deploys the page to GitHub Pages when Pages is on with "GitHub Actions" as its source; otherwise its `pages` job says that nothing is deployed. It also runs on a push to `main` that changes `site/` or `build/site/`, and by hand. A pre-release leaves the page on the latest stable release. The Docker image is added to it by a later pull request.

Before the first release, for the page:

- Draw the pictures again in the golden image, `build/golden/run.sh -shots site/img`, look at each and commit them with `site/img/MANIFEST`. The committed ones say in MANIFEST which system drew them, and those from a Mac's renderer are stand-ins.
- Switch Pages on: Settings › Pages › Source "GitHub Actions". That is the owner's to do. GitHub then makes the `github-pages` environment with a rule that lets only the default branch deploy, and a published release runs `publish.yml` on its tag (`refs/tags/v0.1.0`), which that rule refuses: the `deploy` job fails with "Tag v0.1.0 is not allowed to deploy to github-pages due to environment protection rules". So also add the tag rule: Settings › Environments › github-pages › Deployment branches and tags › Add deployment branch or tag rule › Ref type: Tag, name pattern `v*`. Then run `publish` by hand on `main` once (Actions › publish › Run workflow) and open the page. That manual run on `main` is also the fallback after any release whose deploy was refused or failed: it builds the page for the latest stable release again, whatever started it.
- Read the page's copy against the README's "Limits" again. Three cards under "What's in it" (alerts; the strategy tester, screener and heatmap; paper trading) each end with a line of the class `where` in `site/index.html.tmpl`, which says the feature is in the browser version the app serves and not yet in the desktop window. Take a card's line out when the window has the feature, and put the feature back into the `<title>`, the headline and the descriptions if it belongs there; `TestTheCopyClaimsWhatTheDownloadDoes` in `build/site` holds the three lines and the headline in place until then and changes with them. The data section sends the reader to the README for which source is delayed by how much, because no chart shows a delay yet; say it on the page once stage 4's badge is in.
- Once the page answers, put its address, https://srivathsanvenkateswaran.github.io/TradeCraft/, into `README.md` in two places: at the end of the first paragraph ("The project's page, with the download for your system, is …"), and as the first lines under "## Download", above the table of files. Make the mention under "The project's page" a link and take out its sentence about the 404. The README leaves the address out until then, because a link that answers 404 is worse than none.

## A dry run

A pull request that changes the release's files (the two workflows, `build/release`, `build/icons`, the desktop, server and command-line programs, the page, the version and notices packages, `go.mod` and `go.sum`) runs the same jobs without `attest` and `draft`. So does `workflow_dispatch` on a branch. Nothing is published, attested or pushed; every artifact (`page`, `assets-*`, `docker-bin-*`, `release`) stays 14 days.

To look at one, download the `release` artifact of the run into a scratch folder, and from the repository's root:

```bash
dl=/path/to/the/downloaded/release   # the folder with SHA256SUMS.txt in it
(cd "$dl" && sha256sum -c SHA256SUMS.txt)   # on a Mac: shasum -a 256 -c
go run ./build/release check -version <the run's version> -families server,cli,macos "$dl"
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

The jobs that read signing secrets (stage 5's macOS job now, and the Windows job later) run in the repository's `release` environment. It is set up by the owner under Settings, Environments:

- the owner as the required reviewer, and "Prevent self-review" off, since agents push tags under the owner's account;
- a deployment rule that admits only tags matching `v*`;
- the secrets, which only that environment holds. The names the later pull requests read: `MACOS_CERTIFICATE_P12`, `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8`, `APPLE_API_KEY_ID`, `APPLE_API_ISSUER_ID`, and a Windows signing service's secrets once one is chosen.

Beside it, a tag ruleset on `v*` that restricts creating, **updating and deleting** tags to the owner and admins (the owner bypassing, so that `--cleanup-tag` still works). The `version` job's check that the commit is on main catches an accident, not a person who means it, because a tag runs the workflow file of its own commit; and `draft.sh` notices a tag that moved during a run, but only the ruleset stops it being moved later. Also, for the image, the `tradecraft-server` package made public after its first push. Create the environment, with its reviewer and its tag rule, before the first tag: a workflow that names an environment that doesn't exist creates it with no protection, and the `macos` job names `release` on every tag. Approving a deployment to `release`, and publishing a release, are the owner's own clicks; no agent does either, although `gh` would let it.

A build without the secrets still succeeds and says so in `build-info.json`.

## Signing on a Mac

The `macos` job reads six secrets from the `release` environment: `MACOS_CERTIFICATE_P12` (the Developer ID Application certificate and its key as a `.p12`, base64 encoded: `base64 -i cert.p12 | pbcopy`), `MACOS_CERTIFICATE_PASSWORD`, `APPLE_TEAM_ID`, `APPLE_API_KEY_P8` (the text of an App Store Connect API key's `.p8` file), `APPLE_API_KEY_ID` and `APPLE_API_ISSUER_ID`. `build/release/macos/secrets.sh` is told only whether each is set, and decides:

| Secrets set | Result |
|---|---|
| All six | `sign.sh` makes a keychain of its own under `$RUNNER_TEMP`, signs the app (inner binary, then the bundle), the server and the command line with the hardened runtime and a timestamp; `notarize.sh` sends the app, then the disk image (signed with a timestamp only), then one zip of the four server and command-line programs (the release zips hold the same signed files), and staples the app and the image under a umask of 022 so that every account can read the ticket, trying again when a staple fails. The job's limit is 150 minutes: each of the three submissions may wait 30. `verify.sh --signed` checks the team, the runtime flag, Gatekeeper's "Notarized Developer ID", both tickets and the four programs' signatures. It also checks, signed or not, that every file in the app and the image's top folder is readable by all accounts. `build-info.json` says `"MacSigned": true` |
| None | The app is signed ad hoc (`bundle.sh`), the Go linker's own ad-hoc signatures stay on the arm64 programs, no step that reads a secret runs, and `build-info.json` says `"MacSigned": false` |
| Some | The job fails at once and names what is missing. A release that is neither signed nor plainly unsigned would hide a mistake |

The scripts run only on a GitHub Actions runner (they refuse without `GITHUB_ACTIONS=true` and `RUNNER_TEMP`) and never on a person's Mac. `codesign` finds an identity only in a keychain on the user's search list, so `sign.sh setup` puts the run's keychain first on that list, keeping the entries that were there, and `cleanup` puts the list back (also when setup failed halfway); the secrets are written to 0600 files in a 0700 folder, and an `always()` step deletes the keychain and the folder. Only a tag's release signs: `secrets.sh` is told whether the run is one and answers `signed=false` otherwise, whatever secrets exist. A pull request's dry run names no environment (`environment:` is the empty string unless the run is for a tag), so it asks for no approval and sees none of the secrets; the tag run waits for the owner to approve `release` and shows "waiting for review" until then.

The app's `CFBundleVersion` and `CFBundleShortVersionString` are the version without its pre-release part (Apple wants integers there); the full version, `0.1.0-rc.1` for a candidate, is in the plist's `TradeCraftVersion` and in what `-version` prints. Nothing reads the plist for it: the launcher reads file names, and the app's version comes from its build stamp.

`build/release/macos/entitlements.plist` is empty. Add an entitlement only when a notarised build is seen to be refused something, and quote the refusal in the commit.

Until the owner has an Apple Developer account the ad-hoc path is the one that runs. To check a dry run's image by hand, download the `assets-macos` artifact and run `build/release/macos/verify.sh <the run's version> <TradeCraft.app> <the .dmg>` from the repository's root; the script mounts the image read-only in a scratch folder and unmounts it before it ends. The `.app` is not in the artifact, so copy it out of a mounted image first, or build it as below. To build the app on your own Mac: `go generate ./internal/webapp`, build the two slices as `release.yml` does into `bin/arm64/tradecraft` and `bin/x86_64/tradecraft`, then `BUNDLE_ID=io.github.srivathsanvenkateswaran.tradecraft MIN_MACOS=13.0 build/release/macos/bundle.sh <version> bin/arm64/tradecraft bin/x86_64/tradecraft <scratch folder>` and `dmg.sh`. Do not run `sign.sh` or `notarize.sh` there.

## If the draft job fails

`gh release create --draft` neither refuses a tag that already has a release nor cleans up after a failed upload, so `build/release/draft.sh` does both. It refuses when any release for the tag exists (a draft or a published one), and refuses when the tag does not name the commit that was built, before the create and again after it. When the create fails, the tag moved, or the draft's files are not exactly the release's, it deletes the draft it made, by id: only a draft whose author is `github-actions[bot]`, and never a release that was there before. Listings and deletes that fail are tried again a few times (`RETRIES`, `RETRY_SLEEP`). If they keep failing, the job says it could not confirm that the draft is gone, and then you must delete that draft on the releases page before rerunning. A draft that does not show in the listing within the tries is reported as unchecked, with the same advice.

The script cannot catch a job that is cancelled or times out: that can leave a draft with some or all files. After any cancelled, timed-out or failed `draft` job, open the releases page first.

If the job says a release already exists for the tag, decide whether it is a leftover (then delete it by hand on the GitHub page) or the release itself. If it says the tag moved, do not rerun: delete the tag and any draft of this run, and tag again. Otherwise, once the page shows no draft for the tag, "Re-run failed jobs" is safe.

## Withdrawing a bad release

Mark the release a pre-release, or delete it (`gh release delete vX.Y.Z --cleanup-tag` also removes the tag). Once the image exists, move `latest` back with `docker buildx imagetools create` from the last good tag's image. Fix the problem and cut the next version: a published version's files are never replaced.
