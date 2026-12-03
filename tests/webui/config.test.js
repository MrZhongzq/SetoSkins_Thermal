const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const ROOT = path.resolve(__dirname, "..", "..");
const { parseConfig, applyConfigValues } = require(path.join(ROOT, "SetoSkins/webroot/js/config.js"));
const TEMPLATE = fs.readFileSync(path.join(ROOT, "SetoSkins/配置.prop"), "utf8");
const Z25 = fs.readFileSync(path.join(ROOT, "tests/fixtures/z25_配置.prop"), "utf8");

test("parseConfig takes everything after first '='", () => {
  assert.deepEqual(parseConfig("a=1=2\n"), { a: "1=2" });
});

test("parseConfig skips comments and blanks", () => {
  assert.deepEqual(parseConfig("# x=1\n  # y=2\n\n   \nk=v\r\n"), { k: "v" });
});

test("parseConfig reads last line without newline", () => {
  assert.equal(parseConfig(Z25)["息屏限制电流"], "");
  assert.equal(parseConfig(Z25)["跳电修复模式"], "true");
});

test("applyConfigValues keeps empty and '=' values", () => {
  const out = applyConfigValues("一限温度阈值=40\n最大电流数=1\n", { 一限温度阈值: "", 最大电流数: "1=2" });
  assert.equal(out, "一限温度阈值=\n最大电流数=1=2\n");
});

test("applyConfigValues preserves comments and order", () => {
  const out = applyConfigValues(TEMPLATE, { 跳电修复模式: "true" });
  const a = TEMPLATE.replace(/\r/g, "").split("\n");
  const b = out.split("\n");
  const diff = [];
  for (let i = 0; i < Math.max(a.length, b.length); i++) if (a[i] !== b[i]) diff.push([a[i], b[i]]);
  // 模板结尾有换行时, 只差被替换的那一行
  assert.deepEqual(diff, [["跳电修复模式=false", "跳电修复模式=true"]]);
});

test("applyConfigValues appends unknown keys", () => {
  const out = applyConfigValues("# c\na=1\n", { a: "2", b: "3" });
  assert.equal(out, "# c\na=2\nb=3\n");
});

test("applyConfigValues handles missing trailing newline", () => {
  const out = applyConfigValues(Z25, { 息屏限制电流: "800000" });
  assert.ok(out.endsWith("息屏限制电流=800000\n"));
  assert.equal(out.match(/^息屏限制电流=/gm).length, 1);
});

test("applyConfigValues does not touch commented-out keys", () => {
  const out = applyConfigValues("#a=1\na=1\n", { a: "2" });
  assert.equal(out, "#a=1\na=2\n");
});
