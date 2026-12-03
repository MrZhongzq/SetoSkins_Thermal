const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const ROOT = path.resolve(__dirname, "..", "..");
const { parseConfig, validateConfig, bypassLocks } = require(path.join(ROOT, "SetoSkins/webroot/js/config.js"));
const { CONFIG_LAYOUT } = require(path.join(ROOT, "SetoSkins/webroot/js/schema.js"));
const TEMPLATE = parseConfig(fs.readFileSync(path.join(ROOT, "SetoSkins/配置.prop"), "utf8"));
const HTML = fs.readFileSync(path.join(ROOT, "SetoSkins/webroot/index.html"), "utf8");

const codes = (cfg, bypass = {}) => validateConfig(cfg, bypass).map((x) => x.code).sort();
const T = "true";

// ---- validateConfig ----

test("thermal_with_empty_mount", () => {
  assert.deepEqual(codes({ 还原性能模式温控: T, 温控空文件挂载: T }), ["thermal_with_empty_mount"]);
  assert.deepEqual(codes({ 还原性能模式温控: T }), []);
  assert.deepEqual(codes({ 温控空文件挂载: T }), []);
});

test("thermal_restore_multi", () => {
  assert.deepEqual(codes({ 还原性能模式温控: T, 系统均衡式性能温控: T }), ["thermal_restore_multi"]);
  assert.deepEqual(codes({ 游戏均衡式性能温控: T, 还原性能模式温控: T, 还原均衡模式温控: T }), ["thermal_restore_multi"]);
});

test("game balanced + one restore is the allowed pair", () => {
  assert.deepEqual(codes({ 游戏均衡式性能温控: T, 还原均衡模式温控: T }), []);
  assert.deepEqual(codes({ 游戏均衡式性能温控: T, 还原性能模式温控: T }), []);
});

test("charge_conflict lists the counted keys", () => {
  const r = validateConfig({ 充电调速: T, 亮息屏调速: T, 修改最大电流数: "false" }, {});
  assert.deepEqual(r, [{ level: "error", code: "charge_conflict", keys: ["充电调速", "亮息屏调速"] }]);
  assert.deepEqual(codes({ 充电调速: T }), []);
});

test("charge_conflict counts bypass switches", () => {
  assert.deepEqual(codes({ 分应用调速: T }, { 全局旁路: T }), ["charge_conflict"]);
  assert.deepEqual(codes({ 分应用调速: T }, {}), []);
});

test("value must be exactly true", () => {
  assert.deepEqual(codes({ 充电调速: "true ", 亮息屏调速: T }), []);
});

test("jump_fix_with_empty_mount is a warning", () => {
  const r = validateConfig({ 跳电修复模式: T, 温控空文件挂载: T }, {});
  assert.deepEqual(r, [{ level: "warn", code: "jump_fix_with_empty_mount", keys: ["跳电修复模式", "温控空文件挂载"] }]);
});

test("jump_fix_overrides_restore warns when jump fix is on with a restore option", () => {
  const r = validateConfig({ 跳电修复模式: T, 还原性能模式温控: T }, {});
  assert.deepEqual(r, [{ level: "warn", code: "jump_fix_overrides_restore", keys: ["跳电修复模式", "还原性能模式温控"] }]);
  assert.deepEqual(codes({ 跳电修复模式: T }), []);
});

test("关闭logd is marked as reboot-required", () => {
  const it = CONFIG_LAYOUT.flatMap((g) => g.items).find((x) => x.key === "关闭logd");
  assert.equal(it.reboot, true);
});

test("upstream defaults are valid", () => {
  assert.deepEqual(codes(TEMPLATE), []);
});

// ---- schema 与上游模板一致 ----

const layoutKeys = () => {
  const out = [];
  for (const g of CONFIG_LAYOUT) for (const it of g.items) {
    out.push(it);
    for (const c of it.children || []) out.push(c);
  }
  return out;
};

test("every config item in the layout exists in upstream 配置.prop", () => {
  const missing = layoutKeys().filter((it) => it.type !== "textarea" && !(it.key in TEMPLATE)).map((it) => it.key);
  assert.deepEqual(missing, []);
});

test("every key in upstream 配置.prop is shown in the layout", () => {
  const shown = new Set(layoutKeys().map((it) => it.key));
  assert.deepEqual(Object.keys(TEMPLATE).filter((k) => !shown.has(k)), []);
});

test("黑白名单 is a select of 黑名单/白名单", () => {
  const it = layoutKeys().find((x) => x.key === "黑白名单");
  assert.equal(it.type, "select");
  assert.deepEqual(it.options, ["黑名单", "白名单"]);
});

// ---- 文案 ----

function langBlock(lang) {
  const start = HTML.indexOf(`"${lang}": {`);
  assert.ok(start > 0, lang);
  return HTML.slice(start, HTML.indexOf("\n  }", start));
}

test("every layout item has en and zh-CN labels", () => {
  for (const lang of ["en", "zh-CN"]) {
    const block = langBlock(lang);
    const missing = layoutKeys().filter((it) => !block.includes(`"cfg.${it.key}":`)).map((it) => it.key);
    assert.deepEqual(missing, [], lang);
  }
});

test("conflict messages exist in all four languages", () => {
  for (const lang of ["en", "zh-CN", "zh-TW", "ja"]) {
    const block = langBlock(lang);
    for (const k of ["conflict.title", "conflict.thermal_with_empty_mount", "conflict.thermal_restore_multi",
      "conflict.charge_conflict", "conflict.jump_fix_with_empty_mount", "conflict.jump_fix_overrides_restore", "conflict.bypass_mode_conflict", "btn.save_anyway", "btn.back"]) {
      assert.ok(block.includes(`"${k}":`), `${lang} ${k}`);
    }
  }
});

test("saveAndApply does not restart mi_thermald itself", () => {
  const start = HTML.indexOf("async function saveAndApply");
  assert.ok(start > 0);
  const body = HTML.slice(start, HTML.indexOf("\n}\n", start));
  assert.ok(!body.includes("mi_thermald"), "seto_launch.sh restart 已经会经 Seto_fuckthermal.sh 重启 mi_thermald");
});

// ---- 闭环旁路 ----

test("bypass_mode_conflict blocks save", () => {
  for (const legacy of ["全局旁路", "分应用旁路"]) {
    const r = validateConfig({}, { 闭环旁路: T, [legacy]: T });
    const hit = r.find((x) => x.code === "bypass_mode_conflict");
    assert.ok(hit, legacy);
    assert.equal(hit.level, "block");
    assert.ok(hit.keys.includes("闭环旁路") && hit.keys.includes(legacy));
  }
  assert.deepEqual(codes({}, { 闭环旁路: T }), []);
});

test("closed-loop bypass counts as charge control", () => {
  assert.deepEqual(codes({ 充电调速: T }, { 闭环旁路: T }), ["charge_conflict"]);
});

test("bypassLocks", () => {
  assert.deepEqual(bypassLocks({}), []);
  assert.deepEqual(bypassLocks({ 闭环旁路: T }), ["全局旁路", "分应用旁路"]);
  assert.deepEqual(bypassLocks({ 全局旁路: T }), ["闭环旁路"]);
  assert.deepEqual(bypassLocks({ 分应用旁路: T }), ["闭环旁路"]);
  assert.deepEqual(bypassLocks({ 闭环旁路: "false", 全局旁路: "false" }), []);
});

test("block-level issues hide the save-anyway button", () => {
  const start = HTML.indexOf("function confirmConflicts");
  const body = HTML.slice(start, HTML.indexOf("\n}\n", start));
  assert.match(body, /block/);
});
