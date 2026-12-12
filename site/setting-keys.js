// Display labels for game setting keys and section names. Site and desktop
// ships identical copies; tests/setting-keys.test.mjs enforces this. These are
// display-only: nothing here is written back into the game's config files.
(function (root, factory) {
  const dictionary = factory();
  if (typeof module !== "undefined" && module.exports) module.exports = dictionary;
  else root.LV_SETTING_KEYS = dictionary;
})(typeof globalThis !== "undefined" ? globalThis : this, function () {
  // key name -> Chinese label; English always uses the raw key.
  // Player-controlled INI keys must not reach Object.prototype (e.g. "toString").
  const keys = Object.assign(Object.create(null), {
    GameMouseSpeed: "鼠标速度",
    SystemMouseSpeed: "系统鼠标速度",
    CameraZoomOnMouseScroll: "鼠标滚轮缩放镜头",
    EnableLeftMouseButtonAttackMove: "左键攻击移动",
    DynamicCameraSpeed: "镜头速度",
    MapScrollSpeed: "地图滚动速度",
    KeyboardScrollSpeed: "键盘镜头",
    CfgVersion: "配置版本",
    Height: "高度",
    Width: "宽度",
    WindowMode: "窗口模式",
    evtSysMenu: "系统菜单键",
  });

  const sections = Object.assign(Object.create(null), {
    General: "常规",
    HUD: "界面",
    GameEvents: "游戏事件",
    Quickbinds: "快捷施法",
  });

  function label(key, lang) {
    if (lang !== "zh-CN") return key;
    return keys[key] || key;
  }

  function sectionLabel(section, lang) {
    if (!section) return section;
    const [head, ...rest] = String(section).split(".");
    const translated = lang === "zh-CN" ? (sections[head] || head) : head;
    return rest.length ? [translated, ...rest].join(".") : translated;
  }

  function line(primary, raw, translated) {
    return { primary, raw, showRaw: translated && primary !== raw };
  }

  function settingLine(key, lang) {
    return line(label(key, lang), key, lang === "zh-CN" && Boolean(keys[key]));
  }

  function sectionLine(section, lang) {
    if (!section) return line(section, section, false);
    const head = String(section).split(".")[0];
    return line(sectionLabel(section, lang), section, lang === "zh-CN" && Boolean(sections[head]));
  }

  function changeLine(section, key, lang) {
    const s = section == null ? "" : String(section);
    const k = key == null ? "" : String(key);
    const main = s && k
      ? `${sectionLabel(s, lang)}.${label(k, lang)}`
      : sectionLabel(s, lang) || label(k, lang);
    const raw = s && k ? `${s}.${k}` : s || k;
    const head = s.split(".")[0];
    const translated = lang === "zh-CN" && (Boolean(sections[head]) || Boolean(keys[k]));
    return line(main, raw, translated);
  }

  return { label, sectionLabel, settingLine, sectionLine, changeLine };
});
