// Keycaps and rulers are implemented twice: the gallery renders summary
// values, the desktop renders plan changes. The parsing rule must not drift
// between them, and a kept or missing slider must never look like a write.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

const here = dirname(fileURLToPath(import.meta.url));

// A minimal DOM node. The scripts only need createElement, textContent,
// append, classList and style; querySelector is used by decorateRow.
class FakeNode {
  constructor(tag) {
    this.tagName = String(tag).toUpperCase();
    this.children = [];
    this.className = "";
    this.title = "";
    this.style = {};
    this._text = "";
    this._classes = new Set();
    this.classList = {
      add: (...names) => names.forEach((name) => this._classes.add(name)),
      remove: (...names) => names.forEach((name) => this._classes.delete(name)),
      contains: (name) => this._classes.has(name),
    };
  }

  get textContent() {
    return this._text;
  }

  set textContent(value) {
    this._text = String(value);
    if (this._text === "") this.children = [];
  }

  append(...nodes) {
    this.children.push(...nodes);
  }

  querySelector(selector) {
    const wanted = selector.startsWith(".") ? selector.slice(1) : "";
    const visit = (node) => {
      for (const child of node.children || []) {
        if (wanted && child._classes?.has(wanted)) return child;
        const found = visit(child);
        if (found) return found;
      }
      return null;
    };
    return visit(this);
  }
}

function loadKeycaps(relativePath) {
  const window = {};
  const document = { createElement: (tag) => new FakeNode(tag) };
  const source = readFileSync(join(here, "..", relativePath), "utf8");
  vm.runInNewContext(source, { window, document });
  return window.LVKeys;
}

const site = loadKeycaps("site/keycaps.js");
const desktop = loadKeycaps("frontend/dist/keycaps.js");

test("both keycaps implementations parse bindings identically", () => {
  const cases = [
    ["[Esc]", ["Esc"]],
    [" [b] ", ["b"]],
    ["[Shift][A]", ["Shift", "A"]],
    ["[a][b][c]", ["a", "b", "c"]],
    ["[Shift] [A]", null],
    ["Button 2", null],
    ["[Shift", null],
    ["[A]x[B]", null],
    ["", null],
    [null, null],
    [undefined, null],
    ["[][]", null],
  ];
  for (const [input, expected] of cases) {
    for (const [name, impl] of [["site", site], ["desktop", desktop]]) {
      // Arrays from the vm context have a different prototype; compare values.
      const actual = JSON.parse(JSON.stringify(impl.parseBinding(input)));
      assert.deepEqual(actual, expected, `${name} parseBinding(${JSON.stringify(input)})`);
    }
  }
});

test("desktop rulers only paint update/add keys", () => {
  const changes = [
    { file: "game.cfg", key: "GameMouseSpeed", action: "update", old: "11", new: "7" },
    { file: "game.cfg", key: "DynamicCameraSpeed", action: "keep-hardware", old: "0.5", new: "0.4" },
    { file: "PersistedSettings.json:Game.cfg", key: "KeyboardScrollSpeed", action: "add", old: "", new: "0.1" },
  ];
  const t = (key, vars) => (vars ? `${key}:${vars.from}->${vars.to}` : key);
  const container = new FakeNode("div");
  assert.equal(desktop.renderRulers(container, changes, t), true);
  assert.equal(container.children.length, 2, "the kept camera speed gets no ruler");

  const [mouse, keyboard] = container.children;
  assert.equal(mouse.children[0].children[1].textContent, "35");
  assert.equal(mouse.children[1].children[0].style.width, "55%");
  assert.equal(mouse.children[1].children[1].style.left, "35%");
  assert.equal(mouse.children[3].textContent, "ruler.fromTo:55->35");

  assert.equal(keyboard.children[0].children[1].textContent, "10");
  assert.equal(keyboard.children[1].children[0].style.width, "0%");
  assert.equal(keyboard.children[1].children[1].style.left, "10%", "the snapshot value still gets a cursor");
  assert.equal(keyboard.children[3].textContent, "ruler.noLocal");
});

test("desktop rulers never clamp an invalid value to zero", () => {
  const t = (key) => key;
  const kept = [{ file: "game.cfg", key: "GameMouseSpeed", action: "keep-hardware", old: "11", new: "7" }];
  assert.equal(desktop.renderRulers(new FakeNode("div"), kept, t), false);

  const outOfRange = [
    { file: "game.cfg", key: "GameMouseSpeed", action: "update", old: "30", new: "21" },
    { file: "game.cfg", key: "DynamicCameraSpeed", action: "update", old: "1.5", new: "-0.1" },
  ];
  assert.equal(desktop.renderRulers(new FakeNode("div"), outOfRange, t), false);

  const missing = [{ file: "game.cfg", key: "GameMouseSpeed", action: "update", old: "", new: "" }];
  assert.equal(desktop.renderRulers(new FakeNode("div"), missing, t), false);
});

test("site gauges draw an empty track for a missing value", () => {
  const container = new FakeNode("div");
  site.renderRulers(
    container,
    { mouseSpeed: 55, cameraSpeed: null, keyboardCamera: 0 },
    (key) => key,
    (key) => (key === "keyboardCamera" ? "cache" : ""),
  );
  assert.equal(container.children.length, 3);

  const [mouse, camera, keyboard] = container.children;
  assert.equal(mouse.children[0].children[1].textContent, "55");
  assert.equal(mouse.children[1].children[1].style.left, "55%");

  assert.equal(camera.children[0].children[1].textContent, "—");
  assert.equal(camera.children[1].children[0].style.width, "0%");
  assert.equal(camera.children[1].children.length, 1, "a missing value has no cursor");

  assert.equal(keyboard.children[0].children[1].textContent, "0 *");
  assert.equal(keyboard.children[1].children[1].style.left, "0%");
});

test("desktop keycaps only decorate input.ini rows, including the mirror", () => {
  const makeRow = () => {
    const row = new FakeNode("div");
    const oldCell = new FakeNode("span");
    oldCell.classList.add("old");
    oldCell.textContent = "[Shift][A]";
    const newCell = new FakeNode("span");
    newCell.classList.add("new");
    newCell.textContent = "Button 2";
    row.append(oldCell, newCell);
    return { row, oldCell, newCell };
  };

  const direct = makeRow();
  desktop.decorateRow(direct.row, { file: "input.ini" });
  assert.equal(direct.oldCell.children.length, 1);
  assert.equal(direct.oldCell.children[0].children.length, 2);
  assert.equal(direct.oldCell.children[0].children[0].textContent, "Shift");
  assert.equal(direct.oldCell.children[0].children[1].textContent, "A");
  assert.equal(direct.oldCell.title, "[Shift][A]");
  assert.equal(direct.newCell.children.length, 0, "a free-form value stays plain text");

  const mirror = makeRow();
  desktop.decorateRow(mirror.row, { file: "PersistedSettings.json:Input.ini" });
  assert.equal(mirror.oldCell.children[0].children.length, 2);

  const unrelated = makeRow();
  desktop.decorateRow(unrelated.row, { file: "game.cfg" });
  assert.equal(unrelated.oldCell.children.length, 0);
});
