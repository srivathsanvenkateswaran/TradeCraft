// Puts the download for the visitor's system first. Every download is a plain link in the page already, so
// without this script nothing is missing: the page keeps its button to the full list.

// pick says which package suits a browser: ua is its user agent, platform and arch what
// navigator.userAgentData says where it exists ("macOS", "Windows", "Linux", "Chrome OS", "Android"; "x86"
// or "arm"), touch the number of touch points. A phone, a tablet and anything unknown get no package.
export function pick({ ua = "", platform = "", arch = "", touch = 0 } = {}) {
  const none = { os: null, arch: null };
  const arm = arch === "arm" || /\b(aarch64|arm64)\b/i.test(ua);
  if (/Android|iPhone|iPad|iPod/i.test(ua) || /^(Android|iOS)$/i.test(platform)) return none;
  if (/^macOS$/i.test(platform)) return { os: "macos", arch: "universal" };
  if (/Macintosh|Mac OS X/.test(ua)) {
    // An iPad asking for desktop sites calls itself a Mac. It is told apart by its touch screen's five
    // points and by being Safari underneath, whatever the browser: Chrome, Edge and Firefox on a Mac name
    // their own engines, so a Mac with a touch display keeps its download in them.
    const safari = !/\b(Chrome|Chromium|Firefox|Edg)\//.test(ua);
    return touch > 1 && safari ? none : { os: "macos", arch: "universal" };
  }
  if (/^Windows$/i.test(platform) || /Windows NT/.test(ua)) return { os: "windows", arch: arm ? "arm64" : "x64" };
  if (/^(Linux|Chrome OS|Chromium OS)$/i.test(platform) || /\b(Linux|CrOS)\b/.test(ua)) {
    return { os: "linux", arch: arm ? "aarch64" : "x86_64" };
  }
  return none;
}

// show leaves one of the hero's choices visible: the package for os and arch, the sentence for a system
// this release has no package for, or the sentence for a phone.
function show(root, { os, arch }) {
  const choices = [...root.querySelectorAll("[data-choice]")];
  const want =
    choices.find((el) => el.dataset.os === os && el.dataset.arch === arch) ||
    choices.find((el) => el.dataset.missing === (os || "any")) ||
    null;
  if (!want) return; // the list of all downloads stays
  for (const el of choices) el.hidden = el !== want;
}

if (typeof document !== "undefined") {
  const root = document.querySelector("[data-picks]");
  if (root) {
    const data = navigator.userAgentData;
    const seen = { ua: navigator.userAgent, platform: data?.platform, touch: navigator.maxTouchPoints };
    show(root, pick(seen));
    // Windows on Arm says x64 in its user agent; only this slower answer tells them apart.
    data
      ?.getHighEntropyValues?.(["architecture"])
      .then((more) => show(root, pick({ ...seen, arch: more.architecture })))
      .catch(() => {});
  }
}
