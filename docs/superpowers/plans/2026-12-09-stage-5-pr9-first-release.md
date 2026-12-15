# Stage 5, PR 9: The First Release and the Launcher Request Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A release candidate is built from `main` and checked on every system; `v0.1.0` is tagged, drafted, checked, and published by the owner; the image's `latest` tag and the landing page follow; and the request to list TradeCraft in the ArtCraft launcher is written, reviewed by the owner and opened.

**Architecture:** No new code. A checklist file records each check and who made it; `docs/launcher-request.md` holds the request's text and fields so the owner reviews it in a pull request before it goes out under their account.

**Tech Stack:** The release workflow, `gh`, Docker Desktop, the reference Mac, the owner's Windows PC and a Linux desktop or VM.

**Spec:** parity design ("Stages", row 5: the ArtCraft launcher request); desktop design ("Packaging": community apps are added only after maintainer review and a launcher release; "Stages / 5": "then the request to the ArtCraft maintainers"); overview "Exit checks", decisions 6 and 21, owner's list 1 to 8.

> **Refreshed 2026-12-15** against `main` at `eb48466e`. What changed:
>
> - Stage 3's last two pull requests (9, templates, and 12, the page and the checks) aren't merged, and the first release needs them too.
> - The README's "Limits" never listed installers. "The host peer" was the first version of PR 3 and is the host code now.
> - The README calls the desktop app and `/app` "(preview)" in its headings. Whether `v0.1.0` still does is a line for the checklist.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-9-first-release`, cut from `main` once every other stage 5 pull request and stage 4 have merged, with stage 3's PRs 9 and 12.
- **Candidates stay drafts.** `v0.1.0-rc.N` drafts are downloaded with `gh release download` by the repository's members and deleted after `v0.1.0` is out; nothing is published before the owner's click.
- **The tag is made from `main`'s head** after this branch's checklist has merged, by the identity `git config user.email` returns, never set or overridden.
- **Nothing about the owner** goes into the launcher request beyond what the repository already shows (its address and the byline the owner chooses).

## Review Focus

- **A check passed on the candidate but not repeated on the final.** Expected: the final's assets are byte-identical in kind and name; `check` and `sha256sum -c` run again on the final's draft; one install per system is repeated on the final. Task R34 Step 2.
- **The launcher's rules changing between this plan and the request.** Expected: the request's step re-reads them first. Task R35 Step 1.

---

### Task R33: The release candidate, checked everywhere

**Files:**
- Create: `docs/superpowers/checks/stage-5.md`

- [ ] **Step 1: Write** the checklist from the overview's "Exit checks", one line per check with the system, the file, the steps and a box, split into what the agent checks on the reference Mac (the `.dmg` through Safari and Gatekeeper, the macOS server zip, Docker Desktop with `compose.yaml` and the host code, the landing page built locally against the candidate) and what the owner checks (the MSI and portable zip on Windows 11, SmartScreen, a toast; the AppImage and `.deb` on a Linux desktop; an Intel Mac if at hand; a Raspberry Pi if at hand).
- [ ] **Step 2: Tag** `v0.1.0-rc.1` on `main` and push it. Expected: `release.yml` green, a draft pre-release with 29 assets, `SHA256SUMS.txt` and `build-info.json`.
- [ ] **Step 3: Run** the agent's half of the checklist; ask the owner for theirs. Each failure is fixed in the file it belongs to, through a pull request, and a new candidate (`-rc.2`, …) is tagged; the checklist notes which candidate passed each line.
- [ ] **Step 4: Commit** `git commit -m "Stage 5: the release checklist, with the candidate's results"` and merge the pull request when CI passes.

---

### Task R34: `v0.1.0`

**Files:**
- Modify: `README.md` (the stage line: "Built so far" gains stage 5; "Limits" has no line on installers today, and gains one for what the packages can't do yet; the download section shows `v0.1.0`), `docs/superpowers/checks/stage-5.md` (the final's lines)

- [ ] **Step 1: Tag** `v0.1.0` on `main` and push it. Expected: a draft release, not a pre-release.
- [ ] **Step 2: Check** the draft: `check` in the job, `gh release download` and `sha256sum -c SHA256SUMS.txt`, `gh attestation verify` on three assets, `build-info.json`'s signing as expected, the `.dmg` on the reference Mac and the MSI on the owner's PC once more.
- [ ] **Step 3: Ask the owner to publish** the draft (owner's list 5); publishing is the owner's click, never an agent's. Expected after it: `publish.yml` pushes `ghcr.io/srivathsanvenkateswaran/tradecraft-server:0.1.0` and `:latest` and deploys the page; the page shows `v0.1.0`; `docker pull …:latest` works on the Mac and in an arm64 container; the GHCR package is public (owner's list 4).
- [ ] **Step 4: Delete** the candidate drafts and their tags.
- [ ] **Step 5: Write** the README's lines above, and commit `git commit -m "README: TradeCraft 0.1.0 is released"` on a branch with its own pull request.

---

### Task R35: The launcher request

**Files:**
- Create: `docs/launcher-request.md`

- [ ] **Step 1: Read again** `storytold/craft-launcher`'s `docs/install-sources.md`, `docs/hosted-catalog.md`, `crates/core/src/catalog.rs` (the `CraftApp` fields), `platform.rs`, and the repository's issue templates and contributing notes, as they are that day, with plain fetches that send nothing about the owner. Note any change from the overview's table; a change to names or kinds goes back to `build/release` first.
- [ ] **Step 2: Write** `docs/launcher-request.md`: the issue's title ("Community app request: TradeCraft") and body, in plain words: what TradeCraft is (two sentences); the entry's fields as `catalog.rs` names them (`id` `tradecraft`; `name` TradeCraft; `tagline`; `color` the logo's colour (owner's list 8; `#2962ff` until decided) and `ink_light`, `ink_dark` chosen to read on light and dark backgrounds in that colour's family; `repo` `srivathsanvenkateswaran/TradeCraft`; `kind` Community; `publisher` the owner's chosen byline; `msi_publisher` "TradeCraft contributors"; `bundle` the bundle id; `site` the landing page; `mac_team` the team id, or none with the reason); the release's assets and how they follow `parse_asset_name`, the tarball layout and `SHA256SUMS.txt`; signing on each system; the licence (MIT or Apache-2.0); privacy (no telemetry; requests go only to the data providers the user's charts need and, once a day, GitHub's latest-release API for the update notice, which can be turned off); the icon (`build/release/icons/tradecraft-512.png`, under 256 KiB) and up to 16 JPEG screenshots from `site/img/`; that TradeCraft is maintained outside ArtCraft and will keep the asset names stable.
- [ ] **Step 3: Commit** `git commit -m "The ArtCraft launcher request, for review"` and open the pull request for the owner to read.
- [ ] **Step 4: After the owner approves:** the owner opens the issue on `storytold/craft-launcher` with that text, or tells the agent to open it with `gh issue create` under the owner's account. Link the issue in the pull request and the checklist, then merge.

## Self-review notes

- The request goes out after `v0.1.0` is public and the page is live, because the maintainers will try both.
- If the maintainers ask for changes (a name, a kind, a Flatpak bundle), each is a pull request against the file that owns it, then a patch release.
