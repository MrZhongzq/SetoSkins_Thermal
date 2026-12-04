const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");

const ROOT = path.resolve(__dirname, "..", "..");
const S = require(path.join(ROOT, "SetoSkins/webroot/js/sidefiles.js"));
const { SIDE_FILES } = require(path.join(ROOT, "SetoSkins/webroot/js/schema.js"));
const HTML = fs.readFileSync(path.join(ROOT, "SetoSkins/webroot/index.html"), "utf8");

test("parsePkgCurrent round trip", () => {
  const text = "com.miui.home 50000000\n";
  assert.deepEqual(S.parsePkgCurrent(text), [{ pkg: "com.miui.home", current: "50000000" }]);
  assert.equal(S.serializePkgCurrent(S.parsePkgCurrent(text)), text);
});

test("parsePkgCurrent tolerates tabs, CRLF and comments", () => {
  assert.deepEqual(S.parsePkgCurrent("#x\r\ncom.a.b\t1000\r\n\n"), [{ pkg: "com.a.b", current: "1000" }]);
});

test("serializePkgCurrent drops blank rows", () => {
  assert.equal(S.serializePkgCurrent([{ pkg: "", current: "" }, { pkg: "com.a.b", current: "1" }]), "com.a.b 1\n");
});

test("parsePkgList skips comment and dedups", () => {
  assert.deepEqual(S.parsePkgList("#填包名\ncom.a.b\ncom.a.b\n  com.c.d  \n"), ["com.a.b", "com.c.d"]);
});

test("parsePkgList of upstream template without newline", () => {
  assert.deepEqual(S.parsePkgList("#填包名"), []);
});

test("pickerSave keeps hidden packages and header", () => {
  assert.equal(S.serializePkgList(["com.a.b", "gone.app"], "#填包名\n#第二行\ncom.old\n"), "#填包名\n#第二行\ncom.a.b\ngone.app\n");
  assert.equal(S.serializePkgList(["com.a.b"], "#填包名"), "#填包名\ncom.a.b\n");
});

test("serializePkgList keeps order, one per line", () => {
  assert.equal(S.serializePkgList(["com.b.c", "com.a.b", "com.b.c"]), "com.b.c\ncom.a.b\n");
  assert.equal(S.serializePkgList([]), "");
});

test("validatePkgCurrent flags bad rows", () => {
  const r = S.validatePkgCurrent([{ pkg: "com.ok.app", current: "1000" }, { pkg: "abc", current: "x" }, { pkg: "com.a.b", current: "0" }]);
  assert.deepEqual(r, [
    { row: 1, code: "bad_pkg" }, { row: 1, code: "bad_current" },
    { row: 2, code: "bad_current" },
  ]);
});

test("validatePkgCurrent ignores fully blank rows", () => {
  assert.deepEqual(S.validatePkgCurrent([{ pkg: "", current: "" }]), []);
});

const spec = { id: "x", path: "分应用调速.prop", template: "system/cloud/分应用调速.prop", kind: "pkgcurrent" };
const fakeExec = (answers) => {
  const calls = [];
  const fn = async (cmd) => { calls.push(cmd); return answers.shift(); };
  fn.calls = calls;
  return fn;
};

test("loadSideFile reads the module root first", async () => {
  const exec = fakeExec([{ errno: 0, stdout: "com.a.b 1\n" }]);
  assert.equal(await S.loadSideFile(exec, "/m", spec), "com.a.b 1\n");
  assert.match(exec.calls[0], /"\/m\/分应用调速\.prop"/);
});

test("loadSideFile keeps an existing empty file", async () => {
  const exec = fakeExec([{ errno: 0, stdout: "" }]);
  assert.equal(await S.loadSideFile(exec, "/m", spec), "");
  assert.equal(exec.calls.length, 1);
});

test("loadSideFile falls back to template", async () => {
  const exec = fakeExec([{ errno: 1, stdout: "" }, { errno: 0, stdout: "com.miui.home 50000000" }]);
  assert.equal(await S.loadSideFile(exec, "/m", spec), "com.miui.home 50000000");
  assert.match(exec.calls[1], /"\/m\/system\/cloud\/分应用调速\.prop"/);
});

test("loadSideFile returns empty when both missing", async () => {
  const exec = fakeExec([{ errno: 1, stdout: "" }, { errno: 1, stdout: "" }]);
  assert.equal(await S.loadSideFile(exec, "/m", spec), "");
});

test("SIDE_FILES covers the four side files at module root", () => {
  assert.deepEqual(SIDE_FILES.map((f) => [f.path, f.kind]).sort(), [
    ["分应用调速.prop", "pkgcurrent"],
    ["旁路充电名单.prop", "pkglist"],
    ["无温控应用.prop", "pkglist"],
    ["旁路充电配置.prop", "kv"],
  ].sort());
  for (const f of SIDE_FILES) assert.ok(!f.path.includes("/"), f.path);
});

test("bypass kv fields match upstream 旁路充电配置.prop", () => {
  const { parseConfig } = require(path.join(ROOT, "SetoSkins/webroot/js/config.js"));
  const tpl = parseConfig(fs.readFileSync(path.join(ROOT, "SetoSkins/旁路充电配置.prop"), "utf8"));
  const bypass = SIDE_FILES.find((f) => f.kind === "kv");
  assert.deepEqual(bypass.fields.map((f) => f.key).sort(), Object.keys(tpl).sort());
});

test("picker i18n keys exist in en and zh-CN", () => {
  const keys = ["picker.save", "picker.search", "picker.show_system", "picker.hidden", "picker.discard",
    "picker.selected", "picker.edit", "picker.load_fail", "side.bypass_list_empty"];
  for (const lang of ["en", "zh-CN"]) {
    const start = HTML.indexOf(`"${lang}": {`);
    const block = HTML.slice(start, HTML.indexOf("\n  }", start));
    assert.deepEqual(keys.filter((k) => !block.includes(`"${k}":`)), [], lang);
  }
});

test("index.html loads apppicker.js before the inline script", () => {
  const tag = HTML.indexOf('<script src="js/apppicker.js"></script>');
  assert.ok(tag > 0);
  assert.ok(tag < HTML.search(/<script>\r?\n/));
});

test("pkglist sections no longer use a textarea", () => {
  assert.ok(!HTML.includes("side-textarea"));
});

test("side file labels exist in en and zh-CN", () => {
  for (const lang of ["en", "zh-CN"]) {
    const start = HTML.indexOf(`"${lang}": {`);
    const block = HTML.slice(start, HTML.indexOf("\n  }", start));
    const keys = ["tab.config", "tab.side", "side.bad_pkg", "side.bad_current", "side.add_row"];
    for (const f of SIDE_FILES) {
      keys.push("side." + f.id);
      for (const fld of f.fields || []) keys.push("bypass." + fld.key);
    }
    assert.deepEqual(keys.filter((k) => !block.includes(`"${k}":`)), [], lang);
  }
});
