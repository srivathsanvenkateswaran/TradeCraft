// The download the page offers first, by what the visitor's browser says of itself.
//   node --test "site/test/*.test.mjs"
import { test } from "node:test";
import assert from "node:assert/strict";
import { pick } from "../pick.js";

const UA = {
  macSafari:
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
  macChrome:
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  winEdge:
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0",
  winFirefoxArm: "Mozilla/5.0 (Windows NT 10.0; Win64; aarch64; rv:133.0) Gecko/20100101 Firefox/133.0",
  linuxFirefox: "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0",
  linuxArm: "Mozilla/5.0 (X11; Linux aarch64; rv:133.0) Gecko/20100101 Firefox/133.0",
  cros: "Mozilla/5.0 (X11; CrOS x86_64 14541.0.0) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
  iphone:
    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1",
  ipad: "Mozilla/5.0 (iPad; CPU OS 17_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.7 Mobile/15E148 Safari/604.1",
  android:
    "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Mobile Safari/537.36",
  androidTablet: "Mozilla/5.0 (Linux; Android 14; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
};

const none = { os: null, arch: null };

test("a Mac gets the universal disk image, whatever its processor", () => {
  assert.deepEqual(pick({ ua: UA.macSafari }), { os: "macos", arch: "universal" });
  assert.deepEqual(pick({ ua: UA.macChrome, platform: "macOS", arch: "arm" }), { os: "macos", arch: "universal" });
  // A browser that says only its platform.
  assert.deepEqual(pick({ ua: "", platform: "macOS" }), { os: "macos", arch: "universal" });
});

test("Windows gets x64, and arm64 when the browser says so", () => {
  assert.deepEqual(pick({ ua: UA.winEdge, platform: "Windows", arch: "x86" }), { os: "windows", arch: "x64" });
  assert.deepEqual(pick({ ua: UA.winEdge }), { os: "windows", arch: "x64" });
  assert.deepEqual(pick({ ua: UA.winEdge, platform: "Windows", arch: "arm" }), { os: "windows", arch: "arm64" });
  assert.deepEqual(pick({ ua: UA.winFirefoxArm }), { os: "windows", arch: "arm64" });
});

test("Linux gets x86_64, and aarch64 when the user agent says so", () => {
  assert.deepEqual(pick({ ua: UA.linuxFirefox }), { os: "linux", arch: "x86_64" });
  assert.deepEqual(pick({ ua: UA.linuxArm }), { os: "linux", arch: "aarch64" });
  assert.deepEqual(pick({ ua: UA.linuxFirefox, platform: "Linux", arch: "arm" }), { os: "linux", arch: "aarch64" });
});

test("a Chromebook gets the Linux package", () => {
  assert.deepEqual(pick({ ua: UA.cros }), { os: "linux", arch: "x86_64" });
  assert.deepEqual(pick({ ua: UA.cros, platform: "Chrome OS", arch: "x86" }), { os: "linux", arch: "x86_64" });
});

test("a phone or a tablet gets no download", () => {
  for (const ua of [UA.iphone, UA.ipad, UA.android, UA.androidTablet]) {
    assert.deepEqual(pick({ ua }), none, ua);
  }
  assert.deepEqual(pick({ ua: UA.android, platform: "Android", arch: "arm" }), none);
  // An iPad that asks for desktop sites says it is a Mac, but a Mac has no touch screen.
  assert.deepEqual(pick({ ua: UA.macSafari, touch: 5 }), none);
  assert.deepEqual(pick({ ua: UA.macSafari, touch: 0 }), { os: "macos", arch: "universal" });
});

test("a Mac that reports touch points is still a Mac", () => {
  const mac = { os: "macos", arch: "universal" };
  // Chrome and Edge say "macOS" themselves, which no iPad's browser does.
  assert.deepEqual(pick({ ua: UA.macChrome, platform: "macOS", touch: 10 }), mac);
  // Every browser on an iPad is Safari underneath and says so; Chrome and Firefox on a Mac don't.
  assert.deepEqual(pick({ ua: UA.macChrome, touch: 10 }), mac);
  assert.deepEqual(pick({ ua: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:133.0) Gecko/20100101 Firefox/133.0", touch: 1 }), mac);
  assert.deepEqual(pick({ ua: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:133.0) Gecko/20100101 Firefox/133.0", touch: 5 }), mac);
  // One touch point is a pointing device, not an iPad's screen, which reports five.
  assert.deepEqual(pick({ ua: UA.macSafari, touch: 1 }), mac);
});

test("a browser that says nothing, or something unknown, gets no download", () => {
  assert.deepEqual(pick({ ua: "" }), none);
  assert.deepEqual(pick({}), none);
  assert.deepEqual(pick(), none);
  assert.deepEqual(pick({ ua: "Mozilla/5.0 (X11; FreeBSD amd64; rv:133.0) Gecko/20100101 Firefox/133.0" }), none);
  assert.deepEqual(pick({ ua: "curl/8.7.1" }), none);
});
