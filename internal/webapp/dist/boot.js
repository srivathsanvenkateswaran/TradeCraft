// Starts TradeCraft's WebAssembly page, and says why when it can't.
const load = document.getElementById("load");
const msg = document.getElementById("msg");
try {
  document.documentElement.dataset.theme = localStorage.getItem("tradecraft.theme") || "dark";
} catch {
  document.documentElement.dataset.theme = "dark"; // a browser that refuses storage
}
window.tcReady = () => {
  performance.mark("tc-first-chart");
  load.hidden = true;
};
(async () => {
  try {
    const canvas = document.createElement("canvas");
    if (!window.WebAssembly || !(canvas.getContext("webgl2") || canvas.getContext("webgl"))) {
      throw new Error("This browser can't run the new TradeCraft. Use a current Chrome, Firefox or Safari, or open the classic version.");
    }
    const res = await fetch("/app/app.wasm");
    if (!res.ok) throw new Error((await res.json()).error);
    const go = new Go(); // wasm_exec.js, which a server without the page doesn't have either
    const { instance } = await WebAssembly.instantiateStreaming(res, go.importObject);
    await go.run(instance);
    throw new Error("TradeCraft stopped. Reload the page.");
  } catch (e) {
    msg.textContent = e.message;
    load.hidden = false;
  }
})();
