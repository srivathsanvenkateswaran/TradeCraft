// Opened as a file, the browser blocks the chart library and the app's scripts, so nothing works.
// Served, an ad blocker or browser shield can still stop the chart library loading.
if (location.protocol === "file:" || !window.LightweightCharts) {
  var chartBlocked = document.createElement("div");
  chartBlocked.id = "chartBlocked";
  chartBlocked.style.cssText = "position:fixed;left:50%;top:80px;transform:translateX(-50%);z-index:9999;max-width:480px;padding:14px 18px;border-radius:8px;background:#7a1f1f;color:#fff;font:14px/1.4 sans-serif";
  chartBlocked.textContent = location.protocol === "file:"
    ? "You opened this file directly, so the browser blocks the chart and the buttons. Close this tab. In the TradeCraft folder, double-click start.command (Mac) or start.bat (Windows), or run ./start.sh (Linux). It opens the app in your browser at a localhost address, usually http://localhost:3777."
    : "The chart library didn't load, so charts can't draw. An ad blocker or browser shield is the usual cause. Turn it off for this page and reload.";
  document.body.appendChild(chartBlocked);
}

// The app's own modules can fail to load, and then nothing draws. A content blocker is the usual
// cause: blockers match request paths against tracker lists, and one blocked import stops the
// whole module graph. A 404, a syntax error or an error thrown while a module runs does the same.
// app.js sets window.app once every module has loaded, so if it's missing after the page has
// loaded, say so. Script load errors don't bubble, so catch them in the capture phase. For a
// module the error lands on the entry script (app.js), not on the import that failed.
var failedScripts = [];
window.addEventListener("error", function (e) {
  var t = e.target;
  if (t && t.tagName === "SCRIPT" && t.src) failedScripts.push(t.src);
}, true);
window.addEventListener("load", function () {
  if (location.protocol === "file:" || window.app || document.getElementById("chartBlocked")) return;
  var appBlocked = document.createElement("div");
  appBlocked.id = "appBlocked";
  appBlocked.style.cssText = "position:fixed;left:50%;top:80px;transform:translateX(-50%);z-index:9999;max-width:480px;padding:14px 18px;border-radius:8px;background:#7a1f1f;color:#fff;font:14px/1.4 sans-serif";
  appBlocked.textContent = "TradeCraft didn't finish loading, so the chart and buttons can't start. A content blocker (uBlock Origin, Ghostery, a browser shield) is the usual cause: turn it off for this page and reload. The browser console names the file or error.";
  if (failedScripts.length) {
    var failed = document.createElement("div");
    failed.id = "appBlockedFile";
    failed.style.cssText = "margin-top:8px;font:12px/1.4 monospace;word-break:break-all";
    failed.textContent = "The browser reported a load error on " + failedScripts.join(", ") + ". For a module that is the entry file; the console names the import that failed.";
    appBlocked.appendChild(failed);
  }
  document.body.appendChild(appBlocked);
});
