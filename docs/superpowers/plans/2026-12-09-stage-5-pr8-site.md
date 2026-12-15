# Stage 5, PR 8: The Landing Page Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A static page at `https://srivathsanvenkateswaran.github.io/TradeCraft/`, with TradeCraft's own name, logo and screenshots, that offers the download for the visitor's system (macOS, Windows, Linux, with every other file one click away), says how to open the web version and how to self-host it, says what the free data is and what free keys add in TradeCraft's own words, and is redeployed whenever a release is published.

**Architecture:** `site/` holds a Go `html/template` page, one stylesheet, one script (`pick.js`, about forty lines) and images. `build/site` fills the template from the latest published release (its tag, assets and sizes, and `build-info.json`'s signing state) and writes `_site/`; without a release it renders the "first release on its way" variant. Every download link is in the HTML; the script only promotes one to the main button. Screenshots are rendered headlessly from the app on the generated bars, on the golden platform, so they are reproducible and contain nothing but TradeCraft. `publish.yml` gains the Pages deployment.

**Tech Stack:** Go 1.27.1 (`html/template`, `image/jpeg`), plain HTML and CSS, one ES module, node 22 (`node --test`), the golden platform (`build/golden/run.sh`), `actions/configure-pages`, `actions/upload-pages-artifact`, `actions/deploy-pages` (pinned by SHA), `gh` on the runner.

**Spec:** the owner's request (a page with TradeCraft's own name and logo, never TradingView's branding or assets, download buttons chosen by the visitor's system, how to run the local web version and self-host it); data design ("Terms and attribution": the landing page names Binance only as a data source, never in marketing); docs/BRAND.md; overview decision 18, Global Constraints ("TradeCraft's own name and logo only", "Data in marketing").

> **Refreshed 2026-12-15** against `main` at `eb48466e`. What changed:
>
> - `fixture.Synth(fixture.Hourly)` and the `DEMO` symbol exist (PR 0). The chart has 15 types, as the copy says.
> - A golden image of the shell has no tab strip, so `app-dark.png` shows one tab's content. Showing the tabs means composing the strip above the shell in the test, as `internal/desktop/tabs`' own golden test draws it.
> - The feature list has stage 3's charts, layouts, compare and tabs to choose from; it stays at six items.

## Global Constraints

The overview's apply. For this PR:

- Branch `app/stage-5-8-site`, cut from `main` once PRs 2, 3 and 7 have merged (PR 0 has). It is built and tested against a recorded release JSON; the deployed page shows the no-release variant until `v0.1.0` is published (R34).
- **Nothing from TradingView:** no name in headings or copy, no logo, no screenshot of their product, no copied sentence. The footer carries NOTICE's sentences, quoted whole, the one place the name appears.
- **No third-party requests:** no web fonts, analytics, trackers or CDNs; `<meta name="referrer" content="no-referrer">`, so the download links don't tell GitHub which page sent the visitor. The page uses the system font stack; Inter is the app's font, not the page's. The page doesn't claim "no tracking" without saying that GitHub Pages, which hosts it, keeps its own server logs.
- **Works without the script:** with JavaScript off, every download is a plain link in a table.
- **Copy is ours, plain, and claims nothing the app doesn't do;** stock data is said to be delayed where it is; "not financial advice" is in the footer.

## Review Focus

- **A visitor on Apple silicon, Intel, Windows on Arm, a Chromebook, a phone, or a browser that hides its platform.** Expected: Mac → the universal `.dmg`; Windows → x64, or arm64 when the browser says so; Linux → the AppImage with the `.deb`, `.rpm`, Arch and tarball beside it, aarch64 when the user agent says so; a phone or anything unknown → no main button, the full table and a sentence that TradeCraft runs on a computer. Task R31 `pick.test.mjs`.
- **A release that is a pre-release, or a release without signing.** Expected: the page always shows the latest published stable release; unsigned builds carry their first-open steps under the button. Task R31 `TestOnlyAStableRelease`, `TestUnsignedNotesFollowBuildInfo`.
- **A link that points at a file the release doesn't have.** Task R31 `TestEveryLinkPointsAtAnAssetOfTheRelease`.

---

### Task R30: Screenshots from the app

**Files:**
- Create: `internal/desktop/shell/siteshots_test.go` (`//go:build golden`), `site/img/` (generated: `app-dark.png`, `app-light.png`, `layout-dark.png`, `web.png`, and `.jpg` copies for the launcher request), `site/img/MANIFEST` (each image, how it was made, its SHA-256)
- Modify: `build/golden/run.sh` (`-shots <dir>` runs `TestSiteShots` and writes there; the script mounts only the repository, so the folder is inside it)

The scenes, at 1,440 × 900 logical pixels and 2× scale, on `fixture.Synth(fixture.Hourly)` shown as symbol `DEMO`: the chart with volume, EMA 21 and RSI, a trend line and a Fib retracement, the watchlist on the right holding `DEMO` only (dark and light); a four-chart layout (dark); and `web.png`, the same dark scene at 1,280 × 800, which the page shows inside a drawn browser frame. No exchange or provider name appears in any image. The scenes are the shell's: the desktop's tab strip is drawn by `cmd/tradecraft-desktop` from `internal/desktop/tabs` and isn't in them. The four-chart scene takes its layout as `golden_grid_test.go`'s `grid-4` does.

- [ ] **Step 1: Write the failing test** `TestSiteShots` (renders each scene; with `-shots`, writes PNG and JPEG (quality 85); without, checks the committed files' hashes against `MANIFEST`) and `TestNoProviderNameInTheShots` (the scenes' text runs, read from the shell's text ops, contain no name from `providers.All()` and no "TradingView").
- [ ] **Step 2: Run** `build/golden/run.sh -run TestSiteShots`. Expected: FAIL.
- [ ] **Step 3: Implement,** run `build/golden/run.sh -shots site/img`, look at each image.
- [ ] **Step 4: Run** the `golden` job. Expected: PASS.
- [ ] **Step 5: Commit** `git commit -m "Site: screenshots rendered from the app on generated bars"`

---

### Task R31: The page and its generator

**Files:**
- Create: `site/index.html.tmpl`, `site/style.css`, `site/pick.js`, `site/favicon.svg` (BRAND.md's mark), `site/test/pick.test.mjs`, `build/site/main.go`, `main_test.go`, `build/site/testdata/release.json`, `release-prerelease.json`, `build-info-unsigned.json`, `build-info-signed.json`
- Modify: `.github/workflows/desktop.yml` (the `core` job runs `node --test site/test/` beside its `web/test` step, and `./build/site/...` joins its `PACKAGES`)

**Interfaces:**
- Produces: as the overview's "Names used across files". `build/site -release <gh release view --json tagName,isPrerelease,assets output> -info <build-info.json> -out _site`; with no `-release`, the no-release page.

```js
// site/pick.js
export function pick({ ua, platform, arch }) // → { os: "macos"|"windows"|"linux"|null, arch: "universal"|"x64"|"arm64"|"x86_64"|"aarch64"|null }
```

The page, top to bottom:

1. **Header:** the logo (BRAND.md's SVG inline, 28 px) and "TradeCraft"; links Download, Web version, Self-host, Source.
2. **Hero:** "Charts, indicators, alerts and paper trading on your own computer." and "Free and open source. No account, no subscription." The main button ("Download for macOS", "Download for Windows", "Download for Linux") with the version, file kind and size under it; for an unsigned build, one line with the first-open steps (macOS: "Unsigned for now: after the first try, open System Settings › Privacy & Security and click Open Anyway."; Windows: "Unsigned for now: if Windows warns, click More info, then Run anyway."). "All downloads" below it.
3. **Screenshot:** `app-dark.png` (with `app-light.png` under `prefers-color-scheme: light`).
4. **What's in it:** six short items in our words, from the README's "What's in it" (charts with 15 chart types and many indicators, drawing tools, alerts with OS notifications and webhooks, a strategy tester, screener and heatmap, paper trading and replay; since stage 3 also up to 16 charts in a window, named layouts, compare, and tabs and windows in the desktop app), with `layout-dark.png`.
5. **Free data, and your own keys:** "TradeCraft works with no account and no keys. Crypto prices stream live from public exchange feeds. Stocks, indices, forex and futures come from free public sources: some are delayed by minutes, some are end-of-day, and every chart says how fresh its data is. Free keys from data providers add live US stock prices, deeper history, news and company fundamentals; you add them in Settings, they stay on your computer and go only to the provider they belong to." A link "Where the data comes from" to the README's section, which lists the providers.
6. **Web version:** "The desktop app also serves the same interface to your browser, at http://localhost:3777/app while it runs." `web.png` in a drawn frame. "To use TradeCraft only in a browser, download `tradecraft-server` for your system, run it, and open http://localhost:3777/app."
7. **Self-host:** the server archive on a Raspberry Pi or Linux server (`-host 0.0.0.0`, the pairing code, the systemd unit and its `useradd` line), and Docker with PR 3's `compose.yaml` inline and one sentence on the host code ("Open http://localhost:3777/pair and type the host code from `docker compose logs`, once."); a link to the README's section.
8. **All downloads:** a table by system and architecture with every asset, its size and the checksum file; "Verify a download" with the two commands from R19.
9. **Footer:** "MIT or Apache-2.0", Source, Releases, Issues; "Nothing on this site or in TradeCraft is financial advice."; "This page is hosted on GitHub Pages, which keeps server logs; it sets no cookies and runs no analytics."; NOTICE's sentences, quoted whole: "TradeCraft is an independent project. It is not affiliated with, endorsed by, or connected to TradingView, Inc. or Part-Time Quant. "TradingView" is a trademark of TradingView, Inc."

Colours: the logo's tile colour (`#2962ff` today; whatever the owner decides under the overview's owner's list 8, read from one CSS variable that `build/icons` and the page share) for the button and links; neutral greys; light and dark themes from `prefers-color-scheme`. Width: one column, 960 px at most; the table scrolls inside its own box on a phone.

- [ ] **Step 1: Write the failing tests:** node `pick.test.mjs` (`macOS Safari` → macos/universal; `macOS Chrome` with `userAgentData.platform "macOS"` → macos/universal; `Windows Edge` → windows/x64; the same with architecture `arm` → windows/arm64; `Linux x86_64 Firefox` → linux/x86_64; `Linux aarch64` → linux/aarch64; `CrOS x86_64` → linux/x86_64; `iPhone`, `iPad`, `Android` → null; empty → null). Go: `TestEveryLinkPointsAtAnAssetOfTheRelease`; `TestEveryAssetIsInTheTable`; `TestWorksWithoutScript` (the table's links are in the HTML); `TestOnlyAStableRelease` (given the pre-release JSON, the generator refuses it with a message; the workflow asks `gh` for the latest stable one); `TestPageWithoutARelease` (no download table; the build-from-source steps); `TestUnsignedNotesFollowBuildInfo` (the two notes with the unsigned info, none with the signed); `TestNoticeIsQuotedWhole` (the footer's text equals NOTICE's two sentences byte for byte); `TestNoReferrer`; `TestNoTradingViewBranding` (in `site/` and `_site/`: the name only in the footer's NOTICE sentences; no image outside `MANIFEST` and the favicon); `TestNoExternalRequests` (every `src` and stylesheet `href` is relative; no `<script>` but `pick.js`; no `@import` or `url(http`).
- [ ] **Step 2: Run** `node --test site/test/` and `go test ./build/site/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** both, then `go run ./build/site -release build/site/testdata/release.json -info build/site/testdata/build-info-unsigned.json -out /tmp/site` and open `/tmp/site/index.html` in Safari and Chrome at 1,280 wide and at 390 wide (a phone's width), in both themes. Expected: tests PASS; the page reads well at both widths.
- [ ] **Step 5: Commit** `git commit -m "Site: the landing page, its downloads chosen by system, and its generator"`

---

### Task R32: Deployment, and the README

**Files:**
- Modify: `.github/workflows/publish.yml` (triggers `release: published`, `push` to `main` on `site/**` and `build/site/**`, `workflow_dispatch`; a `site` job: `gh release view --json tagName,isPrerelease,assets` for the latest stable release, `gh release download -p build-info.json`, `go run ./build/site`, then `configure-pages`, `upload-pages-artifact`, `deploy-pages` with `pages: write`, `id-token: write` and the `github-pages` environment; the image's `latest` job runs only on `release`), `README.md` (the landing page's address at the top; the download section points to it), `build/release/linux/*.metainfo.xml.in` (screenshots: the page's image addresses)

- [ ] **Step 1: Check** with `actionlint`. Expected: PASS.
- [ ] **Step 2: Deploy** once Pages' source is "GitHub Actions" (owner's list 4) with `workflow_dispatch`. Expected: the page at its address, with the latest stable release or the no-release variant; `curl -sI` shows 200 and no third-party request appears in the browser's network panel.
- [ ] **Step 3: Write** the README: the page's address in the first paragraph and above the download table.
- [ ] **Step 4: Commit** `git commit -m "Site: deployed to GitHub Pages on every release; README links it"`

## Self-review notes

- The page's copy is written here because the owner asked for TradeCraft's own words on data and keys; the implementer keeps it or tightens it, and checks every claim against the README.
- A custom domain, if the owner adds one, is a `CNAME` file in `site/` and the Pages setting; nothing else changes.
