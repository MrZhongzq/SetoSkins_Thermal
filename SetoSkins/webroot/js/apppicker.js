// 应用勾选列表 (旁路充电名单 / 无温控应用) 的纯函数部分: 解析 seto.Apps 输出、排序过滤、组装保存结果。
// 页面部分在 index.html 的 openPicker。
"use strict";

const ICON_CACHE = "/data/adb/SetoSkins/icons";

// seto.Apps list: 每行 包名\t应用名\t系统(0/1)\tlastUpdateTime
function parseAppList(tsv) {
  const out = [];
  for (const line of String(tsv).split("\n")) {
    const f = line.replace(/\r$/, "").split("\t");
    if (f.length < 4 || !f[0]) continue;
    out.push({ pkg: f[0], label: f[1] || f[0], system: f[2] === "1", updated: f[3] });
  }
  return out;
}

// 退路: `pm list packages -3 / -s` 的输出, 只有包名
function parsePmList(text, system) {
  const out = [];
  for (const line of String(text).split("\n")) {
    const m = line.trim().match(/^package:(.+)$/);
    if (m) out.push({ pkg: m[1], label: m[1], system: !!system, updated: "" });
  }
  return out;
}

// rows: 按系统应用开关与搜索词过滤, 已勾的在前, 组内按应用名排序。已勾选的系统应用不受开关影响, 始终显示。
// hidden: 已勾选但应用清单里没有 (已卸载 / 被过滤的 overlay) 的包, 与搜索词无关, 保持勾选顺序。
function pickerRows(apps, selected, showSystem, query) {
  const visible = apps.filter((a) => showSystem || !a.system || selected.has(a.pkg));
  const shown = new Set(visible.map((a) => a.pkg));
  const q = String(query || "").trim().toLowerCase();
  const rows = visible
    .filter((a) => !q || a.label.toLowerCase().includes(q) || a.pkg.toLowerCase().includes(q))
    .map((a) => ({ pkg: a.pkg, label: a.label, system: a.system, checked: selected.has(a.pkg) }))
    .sort((x, y) => (x.checked === y.checked ? x.label.localeCompare(y.label) : x.checked ? -1 : 1));
  const hidden = [...selected].filter((p) => !shown.has(p));
  return { rows, hidden };
}

// 保存结果: 原名单里仍勾选的按原顺序, 新勾选的按勾选先后接在后面 (避免每次保存都打乱文件)
function pickerResult(oldList, selected, addedOrder) {
  const kept = oldList.filter((p) => selected.has(p));
  const keptSet = new Set(kept);
  return kept.concat(addedOrder.filter((p) => selected.has(p) && !keptSet.has(p)));
}

// 依次找挂载出来的 dex、模块里的 dex; 都没有 exit 3 (WebUI 退回只显示包名)
function dexPick(modDir) {
  return 'D=/system/etc/seto/seto_toast.dex; [ -f "$D" ] || D="' + modDir + '/system/etc/seto/seto_toast.dex"; ' +
    '[ -f "$D" ] || exit 3; ';
}

function appsCommand(modDir) {
  return dexPick(modDir) + 'CLASSPATH="$D" timeout 20 app_process /system/bin seto.Apps list';
}

function iconsCommand(modDir, pkgs) {
  return dexPick(modDir) + 'CLASSPATH="$D" timeout 20 app_process /system/bin seto.Apps icons ' + ICON_CACHE + " " + pkgs.join(" ");
}

// seto.Apps icons: 每行 包名\tbase64 (取不到为空)
function parseIcons(text) {
  const out = {};
  for (const line of String(text).split("\n")) {
    const i = line.indexOf("\t");
    if (i > 0) out[line.slice(0, i)] = line.slice(i + 1).replace(/\r$/, "").trim();
  }
  return out;
}

if (typeof module !== "undefined") {
  module.exports = { parseAppList, parsePmList, pickerRows, pickerResult, appsCommand, iconsCommand, parseIcons };
}
