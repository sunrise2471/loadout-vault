// Detail modal: one snapshot, its summary grid, lazy settings and download
// link. app.js owns the page and passes its scroll-lock callbacks to bind().
(() => {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const core = window.LVCore;
  const {
    t,
    el,
    safeFileStem,
    pointerNotch,
    attackLabel,
    regionLabel,
    platformKey,
    platformLabel,
    displayTitle,
    roleTag,
    summaryCell,
    cacheSources,
    cacheMark,
    renderFullSettings,
    downloadUrl,
    loadProfileSettings,
    copyText,
  } = core;

  let handlers = {};
  let activeProfile = null;
  let lastFocus = null;
  let copyTimer = null;

  // Samples are tiny demo fixtures, not full player configs. The "完整设置"
  // fold is therefore a subset; say so instead of letting the label imply
  // otherwise.
  function renderSampleNote(profile) {
    const old = document.getElementById("detailSampleNote");
    if (old) old.remove();
    if (profile.source !== "sample") return;
    const note = el("p", "detail-sample-note", t("detail.sampleNote"));
    note.id = "detailSampleNote";
    const head = $("detail").querySelector(".detail-head");
    if (head) head.after(note);
  }

  async function copyLink() {
    if (!activeProfile || !activeProfile.id) return;
    const url = location.origin + "/?snap=" + encodeURIComponent(activeProfile.id);
    const ok = await copyText(url);
    const button = $("copyLinkBtn");
    button.textContent = ok ? t("detail.copied") : t("detail.copyFailed");
    clearTimeout(copyTimer);
    copyTimer = setTimeout(() => {
      button.textContent = t("detail.copyLink");
    }, 1500);
  }

  function open(profile, focus = true, remember = focus) {
    if (remember) lastFocus = document.activeElement;
    activeProfile = profile;
    const kind = profile.source === "community" ? t("detail.community") : t("detail.sample");
    $("detailTitle").textContent = displayTitle(profile);
    const primary = [
      kind,
      regionLabel(profile.region),
      platformLabel(platformKey(profile), profile.platformName),
    ].filter(Boolean);
    const secondary = [
      profile.mouse,
      profile.cfgVersion ? t("detail.client", { version: profile.cfgVersion }) : "",
    ].filter(Boolean);
    const detailMeta = $("detailMeta");
    detailMeta.textContent = "";
    const primaryRow = el("span", "meta-row");
    primaryRow.append(roleTag(profile.role));
    for (const part of primary) {
      const item = el("span", "meta-item", part);
      item.title = part;
      primaryRow.append(item);
    }
    detailMeta.append(primaryRow);
    if (secondary.length) {
      const secondaryRow = el("span", "meta-row");
      for (const part of secondary) {
        const item = el("span", "meta-item", part);
        item.title = part;
        secondaryRow.append(item);
      }
      detailMeta.append(secondaryRow);
    }
    renderSampleNote(profile);
    const summary = profile.summary || {};
    // The three in-game sliders get the ruler treatment; the rest stay cells.
    window.LVKeys.renderRulers($("detailRulers"), summary, t, (key) => cacheMark(summary, key));
    const grid = $("summaryGrid");
    grid.textContent = "";
    grid.append(
      summaryCell((attackLabel(summary.attackMove) || "—") + cacheMark(summary, "attackMove"), t("detail.attack")),
      summaryCell(profile.resolution || "—", t("detail.resolution")),
    );
    const cacheNote = $("cacheNote");
    if (cacheNote) cacheNote.hidden = !cacheSources(summary);
    if (profile.dpi) grid.append(summaryCell(profile.dpi + " DPI", t("detail.dpi")));
    if (profile.osPointerSpeed) {
      grid.append(summaryCell(`${pointerNotch(profile.osPointerSpeed)}/11`, t("detail.pointer")));
    }
    // The display the snapshot was taken on: its own resolution, refresh rate
    // and Windows scaling. The monitor resolution is not the game resolution
    // above (windowed mode differs), so it stays in this cell.
    const desktop = profile.desktop || {};
    const desktopBits = [];
    if (Number(desktop.width) && Number(desktop.height)) {
      desktopBits.push(`${Number(desktop.width)}×${Number(desktop.height)}`);
    }
    const refresh = Number(desktop.refreshHz) || 0;
    const scale = Number(desktop.scalePercent) || 0;
    if (refresh) desktopBits.push(`${refresh}Hz`);
    if (scale) desktopBits.push(`${scale}%`);
    if (desktopBits.length) grid.append(summaryCell(desktopBits.join(" / "), t("detail.desktopEnv")));
    renderFullSettings(profile);
    const details = document.querySelector(".full-settings");
    if (details) details.hidden = false;
    const hasSettings = profile.settings && Object.keys(profile.settings).length > 0;
    if (!hasSettings && profile.source === "community") {
      $("settingsBody").textContent = "";
      $("settingsBody").append(el("p", "settings-note", t("detail.settingsLoading")));
      loadProfileSettings(profile).then((settings) => {
        if (activeProfile !== profile) return;
        if (settings && Object.keys(settings).length) {
          profile.settings = settings;
          renderFullSettings(profile);
        } else {
          $("settingsBody").textContent = "";
          $("settingsBody").append(el("p", "settings-note", t("detail.uploadOnly")));
        }
      }).catch(() => {
        if (activeProfile !== profile) return;
        $("settingsBody").textContent = "";
        $("settingsBody").append(el("p", "settings-note", t("detail.uploadFailed")));
      });
    } else if (!hasSettings) {
      $("settingsBody").textContent = "";
      $("settingsBody").append(el("p", "settings-note", t("detail.uploadOnly")));
    }
    const download = $("downloadBtn");
    const url = downloadUrl(profile);
    if (url) {
      download.href = url;
      const fileName = profile.file
        ? profile.file.split("/").pop()
        : `loadout-${safeFileStem(displayTitle(profile) || profile.id)}.lvs`;
      download.setAttribute("download", fileName);
      download.removeAttribute("aria-disabled");
      download.textContent = t("detail.download");
    } else {
      download.removeAttribute("href");
      download.setAttribute("aria-disabled", "true");
      download.textContent = t("detail.unavailable");
    }
    $("detail").hidden = false;
    if (focus) $("closeBtn").focus();
    if (handlers.onOpen) handlers.onOpen();
  }

  function close() {
    $("detail").hidden = true;
    activeProfile = null;
    if (handlers.onClose) handlers.onClose();
    // The opener card can be gone after a language switch rebuilt the grid.
    // Fall back to the first card, then to search, so focus never lands on body.
    let target = lastFocus && lastFocus.isConnected && typeof lastFocus.focus === "function"
      ? lastFocus
      : document.querySelector(".card");
    if (!target) target = document.getElementById("search");
    if (target && typeof target.focus === "function") target.focus();
    lastFocus = null;
  }

  function requestClose() {
    if (handlers.onRequestClose) handlers.onRequestClose();
    else close();
  }

  function bind(options) {
    handlers = options || {};
    $("closeBtn").addEventListener("click", requestClose);
    $("copyLinkBtn").addEventListener("click", copyLink);
    $("detail").addEventListener("click", (event) => {
      if (event.target === $("detail")) requestClose();
    });
  }

  window.LVDetail = {
    bind,
    open,
    close,
    isOpen: () => !$("detail").hidden,
    refresh() {
      if (activeProfile) open(activeProfile, false);
    },
  };
})();
