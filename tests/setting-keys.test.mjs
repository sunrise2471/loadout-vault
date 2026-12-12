// Setting-key display dictionary: tests exercise the public label, sectionLine
// and changeLine behaviour (including untrusted keys), not the lookup table.
// The two shipped copies must stay byte-identical so site and desktop agree.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..");

const site = require(join(root, "site/setting-keys.js"));
const desktop = require(join(root, "frontend/dist/setting-keys.js"));

test("known key shows translated label in Chinese and raw key in English", () => {
  assert.equal(site.label("GameMouseSpeed", "zh-CN"), "鼠标速度");
  assert.equal(site.label("GameMouseSpeed", "en"), "GameMouseSpeed");
  assert.equal(desktop.label("GameMouseSpeed", "zh-CN"), "鼠标速度");
  assert.equal(desktop.label("GameMouseSpeed", "en"), "GameMouseSpeed");
});

test("unknown key falls back to the raw key in every language", () => {
  for (const dict of [site, desktop]) {
    for (const lang of ["zh-CN", "en"]) {
      assert.equal(dict.label("SomeBrandNewKey", lang), "SomeBrandNewKey");
    }
  }
});

test("fixed section names are translated, dynamic parts stay raw", () => {
  assert.equal(site.sectionLabel("General", "zh-CN"), "常规");
  assert.equal(site.sectionLabel("HUD", "zh-CN"), "界面");
  assert.equal(site.sectionLabel("GameEvents", "zh-CN"), "游戏事件");
  assert.equal(site.sectionLabel("Quickbinds.Ahri", "zh-CN"), "快捷施法.Ahri");
  assert.equal(site.sectionLabel("General", "en"), "General");
  assert.equal(site.sectionLabel("UnknownSection", "zh-CN"), "UnknownSection");
});

test("settingLine produces a primary label plus a raw line only when translated", () => {
  assert.deepEqual(site.settingLine("GameMouseSpeed", "zh-CN"), {
    primary: "鼠标速度", raw: "GameMouseSpeed", showRaw: true,
  });
  assert.deepEqual(site.settingLine("SomeBrandNewKey", "zh-CN"), {
    primary: "SomeBrandNewKey", raw: "SomeBrandNewKey", showRaw: false,
  });
  assert.deepEqual(site.settingLine("GameMouseSpeed", "en"), {
    primary: "GameMouseSpeed", raw: "GameMouseSpeed", showRaw: false,
  });
});

test("sectionLine keeps dynamic parts raw and only shows raw line when translated", () => {
  assert.deepEqual(site.sectionLine("Quickbinds.Ahri", "zh-CN"), {
    primary: "快捷施法.Ahri", raw: "Quickbinds.Ahri", showRaw: true,
  });
  assert.deepEqual(site.sectionLine("UnknownSection", "zh-CN"), {
    primary: "UnknownSection", raw: "UnknownSection", showRaw: false,
  });
  assert.deepEqual(site.sectionLine("General", "en"), {
    primary: "General", raw: "General", showRaw: false,
  });
});

test("changeLine combines translated section and key into one two-line label", () => {
  assert.deepEqual(site.changeLine("General", "GameMouseSpeed", "zh-CN"), {
    primary: "常规.鼠标速度",
    raw: "General.GameMouseSpeed",
    showRaw: true,
  });
  assert.deepEqual(site.changeLine("Quickbinds.Ahri", "GameMouseSpeed", "zh-CN"), {
    primary: "快捷施法.Ahri.鼠标速度",
    raw: "Quickbinds.Ahri.GameMouseSpeed",
    showRaw: true,
  });
  assert.deepEqual(site.changeLine("UnknownSection", "SomeNewKey", "zh-CN"), {
    primary: "UnknownSection.SomeNewKey",
    raw: "UnknownSection.SomeNewKey",
    showRaw: false,
  });
  assert.deepEqual(site.changeLine("General", "GameMouseSpeed", "en"), {
    primary: "General.GameMouseSpeed",
    raw: "General.GameMouseSpeed",
    showRaw: false,
  });
});

test("prototype keys never leak through the dictionary", () => {
  for (const dict of [site, desktop]) {
    for (const name of ["__proto__", "constructor", "toString"]) {
      assert.equal(dict.label(name, "zh-CN"), name);
      assert.equal(dict.sectionLabel(name, "zh-CN"), name);
      assert.deepEqual(dict.settingLine(name, "zh-CN"), {
        primary: name, raw: name, showRaw: false,
      });
    }
  }
});

test("changeLine handles empty and missing section/key without stray dots", () => {
  assert.deepEqual(site.changeLine("General", "", "zh-CN"), {
    primary: "常规", raw: "General", showRaw: true,
  });
  assert.deepEqual(site.changeLine("", "GameMouseSpeed", "zh-CN"), {
    primary: "鼠标速度", raw: "GameMouseSpeed", showRaw: true,
  });
  assert.deepEqual(site.changeLine("General", undefined, "zh-CN"), {
    primary: "常规", raw: "General", showRaw: true,
  });
  assert.deepEqual(site.changeLine("", "", "zh-CN"), {
    primary: "", raw: "", showRaw: false,
  });
});

test("site and desktop dictionaries stay byte-identical", () => {
  const a = readFileSync(join(root, "site/setting-keys.js"));
  const b = readFileSync(join(root, "frontend/dist/setting-keys.js"));
  assert.deepEqual(a, b);
});
