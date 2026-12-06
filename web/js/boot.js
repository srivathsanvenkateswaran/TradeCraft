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

// The app's own modules can be blocked too: content blockers match file names against tracker
// lists, and one blocked import stops the whole app before it draws anything. app.js sets
// window.app once every module has loaded, so if it's missing when the page has loaded, say why.
window.addEventListener("load", function () {
  if (location.protocol === "file:" || window.app || document.getElementById("chartBlocked")) return;
  var appBlocked = document.createElement("div");
  appBlocked.id = "appBlocked";
  appBlocked.style.cssText = "position:fixed;left:50%;top:80px;transform:translateX(-50%);z-index:9999;max-width:480px;padding:14px 18px;border-radius:8px;background:#7a1f1f;color:#fff;font:14px/1.4 sans-serif";
  appBlocked.textContent = "Part of TradeCraft didn't load, so the chart and buttons can't start. A content blocker (uBlock Origin, Ghostery, a browser shield) is the usual cause. Turn it off for this page and reload, or check the browser console for the blocked file.";
  document.body.appendChild(appBlocked);
});
