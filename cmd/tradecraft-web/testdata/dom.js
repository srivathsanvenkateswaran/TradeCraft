// As much of a browser as Gio's window and the page's input need, for browser_test.go: a window, a
// document, the element that Gio puts its canvas and its hidden text area in, and what a browser does with
// a key, the clipboard, a press, an input method and the focus. It is run in Node.
//
// The order of the events is the browsers' own, as far as it is known:
//   - the window's focus: Chrome 158, read from its events when the page lost and got the focus;
//   - the end of a composition: Chrome's (Input Events level 1), and WebKit's (level 2) from WebKit's own
//     test, LayoutTests/fast/events/input-events-ime-composition-expected.txt.
//
// The value of this script is the browser: what a test does as the user, and what it reads.
(() => {
  const g = globalThis;
  const saved = {};
  const define = (name, value) => {
    saved[name] = Object.getOwnPropertyDescriptor(g, name);
    Object.defineProperty(g, name, { value, configurable: true, writable: true });
  };

  class FakeEvent {
    constructor(type, init = {}) {
      Object.assign(this, { type, bubbles: false, cancelable: false, defaultPrevented: false, stopped: false, timeStamp: Math.floor(performance.now()) }, init);
    }
    preventDefault() { if (this.cancelable) this.defaultPrevented = true; }
    stopPropagation() { this.stopped = true; }
    stopImmediatePropagation() { this.stopped = this.ended = true; }
    getModifierState(m) { return !!{ Alt: this.altKey, Control: this.ctrlKey, Shift: this.shiftKey, Meta: this.metaKey }[m]; }
  }

  class Node {
    constructor(tag, parent) {
      Object.assign(this, { tag, parent, style: {}, listeners: [], selectionStart: 0, selectionEnd: 0, text: "" });
    }
    // A value set by a script puts the caret at its end.
    get value() { return this.text; }
    set value(s) { if (s !== this.text) { this.text = s; this.selectionStart = this.selectionEnd = s.length; } }
    addEventListener(type, fn, capture) { this.listeners.push({ type, fn, capture: !!capture }); }
    removeEventListener() {}
    appendChild(n) { n.parent = this; }
    querySelector() { return null; }
    getBoundingClientRect() { return { left: 0, top: 0, width: 400, height: 300 }; }
    getContext() { return null; }
    dispatchEvent(e) {
      e.target = this === win ? g : this;
      const path = [];
      for (let n = this; n; n = n.parent) path.push(n);
      const call = (n, at) => {
        for (const l of [...n.listeners]) {
          if (e.ended) return;
          if (l.type === e.type && (at === "target" || l.capture === (at === "capture"))) l.fn.call(n, e);
        }
      };
      for (const n of path.slice(1).reverse()) { if (e.stopped) return !e.defaultPrevented; call(n, "capture"); }
      if (!e.stopped) call(this, "target");
      if (e.bubbles) for (const n of path.slice(1)) { if (e.stopped) break; call(n, "bubble"); }
      return !e.defaultPrevented;
    }
    // A window without the focus remembers the element, and neither of them has an event.
    focus() {
      if (doc.activeElement === this) return;
      if (doc.activeElement === area) area.blur();
      doc.activeElement = this;
      if (hasFocus) this.dispatchEvent(new FakeEvent("focus"));
    }
    blur() {
      if (doc.activeElement !== this) return;
      doc.activeElement = body;
      if (hasFocus) this.dispatchEvent(new FakeEvent("blur"));
    }
  }

  let hasFocus = true, open = true, area = null, canvas = null;
  const win = new Node("window"), html = new Node("html", win), body = new Node("body", html), container = new Node("div", body);
  const doc = new Node("document");
  Object.assign(doc, {
    body, head: new Node("head"), documentElement: html, activeElement: body, hidden: false, title: "",
    hasFocus: () => hasFocus,
    getElementById: (id) => (id === "giowindow" ? container : null),
    querySelector: (q) => (q === "#giowindow textarea" ? area : null),
    createElement(tag) {
      const n = new Node(tag);
      n.ownerDocument = doc;
      if (tag === "textarea") area = n;
      if (tag === "canvas") canvas = n;
      return n;
    },
  });

  define("window", g);
  define("document", doc);
  define("addEventListener", win.addEventListener.bind(win));
  define("removeEventListener", () => {});
  define("Event", FakeEvent);
  define("InputEvent", FakeEvent);
  define("KeyboardEvent", FakeEvent);
  define("MouseEvent", FakeEvent);
  define("devicePixelRatio", 1);
  // The tab's history: a page before, and the page, opened with an address. A Back within the page is told with
  // popstate, and one that goes on to the page before leaves this one.
  class History {
    entries = ["http://before/", "/app?symbol=US%3AKO&interval=240"];
    at = 1;
    pushState(_, __, url) { this.entries = [...this.entries.slice(0, ++this.at), url]; }
    replaceState(_, __, url) { this.entries[this.at] = url; }
    back() {
      if (this.at > 0 && --this.at > 0) win.dispatchEvent(new FakeEvent("popstate"));
    }
  }
  define("history", new History());
  define("location", {
    assigned: [],
    get href() { return g.history.entries[g.history.at]; },
    get search() { return this.href.replace(/^[^?]*/, ""); },
    assign(url) { this.assigned.push(url); },
  });
  define("requestAnimationFrame", (fn) => setTimeout(() => { if (open) fn(0); }, 4));

  const send = (target, type, fields) => {
    const e = new FakeEvent(type, { bubbles: true, cancelable: true, ...fields });
    target.dispatchEvent(e);
    return e;
  };
  // put is the browser's own edit: s in the place of the text area's letters from..to.
  const put = (from, to, s) => {
    area.text = area.text.slice(0, from) + s + area.text.slice(to);
    area.selectionStart = area.selectionEnd = from + s.length;
  };
  const input = (inputType, data) => send(area, "input", { inputType, data, cancelable: false, isComposing: composing !== null });
  const clipboard = (type) => {
    let text = area.text.slice(area.selectionStart, area.selectionEnd);
    const e = send(doc.activeElement, type, { clipboardData: { setData(kind, s) { text = s; } } });
    if (type === "cut" && !e.defaultPrevented && doc.activeElement === area) {
      put(area.selectionStart, area.selectionEnd, "");
      input("deleteByCut", null);
    }
    return text;
  };
  const modifiers = (mods) => ({
    altKey: mods.includes("alt"), ctrlKey: mods.includes("ctrl"), shiftKey: mods.includes("shift"), metaKey: mods.includes("meta"),
  });
  const at = (x, y) => (x >= 0 && x < 400 && y >= 0 && y < 300 ? canvas : html);
  const list = (n, t) => ({ length: n, 0: t });
  const touch = (type, x, y, id, left) => {
    const t = { identifier: id, clientX: x, clientY: y };
    send(canvas, type, { changedTouches: list(1, t), targetTouches: list(left, t), ...modifiers("") });
  };
  let composing = null; // where in the text area the composed text is: {from, to}

  const browser = {
    area: () => area,
    canvas: () => canvas,
    focused: () => doc.activeElement.tag,

    // keydown is a key going down, and says whether it was cancelled. A letter is typed into the text area
    // if that has the focus after the event, and Ctrl or Command with A and Z are the browser's own there.
    keydown(key, code, mods = "", repeat = false) {
      const m = modifiers(mods);
      const e = send(doc.activeElement, "keydown", { key, code, keyCode: 0, repeat, ...m });
      if (e.defaultPrevented || doc.activeElement !== area) return e.defaultPrevented;
      if (m.ctrlKey && m.altKey || !m.ctrlKey && !m.metaKey) {
        if ([...key].length === 1) {
          put(area.selectionStart, area.selectionEnd, key);
          input("insertText", key);
        }
      } else if (code === "KeyA" && !m.shiftKey) {
        area.selectionStart = 0;
        area.selectionEnd = area.text.length;
      } else if (code === "KeyZ") {
        browser.undo();
      }
      return false;
    },
    keyup(key, code, mods = "") { send(doc.activeElement, "keyup", { key, code, keyCode: 0, ...modifiers(mods) }); },
    key(key, code, mods = "") {
      const cancelled = browser.keydown(key, code, mods);
      browser.keyup(key, code, mods);
      return cancelled;
    },
    // undo is Undo of the browser's Edit menu: the text area is without its last letter.
    undo() {
      if (send(area, "beforeinput", { inputType: "historyUndo" }).defaultPrevented) return;
      put(0, area.text.length, area.text.slice(0, -1));
      input("historyUndo", null);
    },

    // copy, cut and paste are the clipboard's events. The first two say what was put on it, and the browser
    // edits its text area unless they are cancelled.
    copy: () => clipboard("copy"),
    cut: () => clipboard("cut"),
    paste(s) {
      const e = send(doc.activeElement, "paste", { clipboardData: { getData: () => s } });
      if (e.defaultPrevented || doc.activeElement !== area) return;
      put(area.selectionStart, area.selectionEnd, s);
      input("insertFromPaste", null);
    },

    // leave is another window or tab coming to the front, and comeBack this one.
    leave() {
      hasFocus = false;
      if (doc.activeElement === area) area.dispatchEvent(new FakeEvent("blur"));
      win.dispatchEvent(new FakeEvent("blur"));
    },
    comeBack() {
      hasFocus = true;
      win.dispatchEvent(new FakeEvent("focus"));
      if (doc.activeElement === area) area.dispatchEvent(new FakeEvent("focus"));
    },

    // press and release are the mouse's button on the canvas. A press that isn't cancelled takes the focus
    // from the text area, since the canvas can't have it.
    press(x, y) {
      if (!send(canvas, "mousedown", { clientX: x, clientY: y, buttons: 1 }).defaultPrevented && doc.activeElement === area) area.blur();
    },
    release(x, y) { send(at(x, y), "mouseup", { clientX: x, clientY: y, buttons: 0, ...modifiers("") }); },
    // move is the mouse moving, with the button down or not. Outside the page the browser tells the root
    // element of it, and of a release, as long as the button that was pressed in the page is down: Chrome
    // 158's mouseup over the tab bar had the target HTML and its place, y -80.
    move(x, y, down) { send(at(x, y), "mousemove", { clientX: x, clientY: y, buttons: down ? 1 : 0, ...modifiers("") }); },
    // fingerDown and fingerUp are a finger that has the number id, the only one on the screen.
    fingerDown(x, y, id) { touch("touchstart", x, y, id, 1); },
    fingerUp(x, y, id) { touch("touchend", x, y, id, 0); },

    // compose is what an input method shows of its word so far. The first one starts the composition, in
    // the place of what is selected in the text area.
    compose(s) {
      if (!composing) {
        send(area, "compositionstart", { data: area.text.slice(area.selectionStart, area.selectionEnd), cancelable: false });
        composing = { from: area.selectionStart, to: area.selectionEnd };
      }
      put(composing.from, composing.to, s);
      composing.to = composing.from + s.length;
      input("insertCompositionText", s);
    },
    // commit ends the composition with s, "" when the user gave it up. webkit is for Safari's order.
    commit(s, webkit) {
      if (!webkit) {
        browser.compose(s);
      } else {
        put(composing.from, composing.to, "");
        input("deleteCompositionText", null);
        if (s !== "") {
          put(composing.from, composing.from, s);
          input("insertFromComposition", s);
        }
      }
      composing = null;
      send(area, "compositionend", { data: s, cancelable: false });
    },

    // close puts Node's globals back and lets Gio draw no more.
    close() {
      open = false;
      for (const [name, was] of Object.entries(saved)) {
        if (was) Object.defineProperty(g, name, was);
        else delete g[name];
      }
    },
  };
  return browser;
})()
