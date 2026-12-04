const test = require("node:test");
const assert = require("node:assert/strict");
const path = require("node:path");

const ROOT = path.resolve(__dirname, "..", "..");
const P = require(path.join(ROOT, "SetoSkins/webroot/js/apppicker.js"));

test("parseAppList skips malformed lines", () => {
  const apps = P.parseAppList("a.b\tA\t0\t1\nbad\n\nc.d\tC\t1\t2\n");
  assert.equal(apps.length, 2);
  assert.deepEqual(apps.map((a) => [a.pkg, a.label, a.system, a.updated]), [["a.b", "A", false, "1"], ["c.d", "C", true, "2"]]);
});

test("parsePmList strips package: prefix", () => {
  const apps = P.parsePmList("package:com.a.b\r\npackage:com.c.d\n", true);
  assert.deepEqual(apps, [
    { pkg: "com.a.b", label: "com.a.b", system: true, updated: "" },
    { pkg: "com.c.d", label: "com.c.d", system: true, updated: "" },
  ]);
});

const APPS = [
  { pkg: "z.app", label: "Zed", system: false },
  { pkg: "a.app", label: "Alpha", system: false },
  { pkg: "s.app", label: "Sys", system: true },
];

test("pickerRows puts checked first and keeps hidden", () => {
  const sel = new Set(["z.app", "s.app", "gone.app"]);
  let m = P.pickerRows(APPS, sel, false, "");
  assert.deepEqual(m.rows.map((r) => r.pkg), ["z.app", "a.app"]);
  assert.equal(m.rows[0].checked, true);
  assert.equal(m.rows[1].checked, false);
  assert.deepEqual(m.hidden, ["s.app", "gone.app"]);
  m = P.pickerRows(APPS, sel, true, "");
  assert.deepEqual(m.hidden, ["gone.app"]);
  assert.deepEqual(m.rows.slice(0, 2).map((r) => [r.pkg, r.checked]), [["s.app", true], ["z.app", true]]);
});

test("pickerRows query matches label or pkg, case-insensitive", () => {
  const sel = new Set(["z.app", "s.app", "gone.app"]);
  const base = P.pickerRows(APPS, sel, false, "").hidden;
  let m = P.pickerRows(APPS, sel, false, "alp");
  assert.deepEqual(m.rows.map((r) => r.pkg), ["a.app"]);
  assert.deepEqual(m.hidden, base);
  m = P.pickerRows(APPS, sel, false, "Z.APP");
  assert.deepEqual(m.rows.map((r) => r.pkg), ["z.app"]);
  assert.deepEqual(m.hidden, base);
});

test("appsCommand tries mounted dex then module dex", () => {
  const cmd = P.appsCommand("/data/adb/modules/SetoSkins");
  const at = (s) => cmd.indexOf(s);
  for (const s of ["/system/etc/seto/seto_toast.dex", "/data/adb/modules/SetoSkins/system/etc/seto/seto_toast.dex", "seto.Apps list", "exit 3"]) {
    assert.ok(at(s) >= 0, s + " missing: " + cmd);
  }
  assert.ok(at("/system/etc/seto/seto_toast.dex") < at("/data/adb/modules/SetoSkins/system"), cmd);
  assert.ok(at("exit 3") < at("seto.Apps list"), "must bail out before running: " + cmd);
});

test("iconsCommand passes cache dir and packages", () => {
  const cmd = P.iconsCommand("/data/adb/modules/SetoSkins", ["a.b", "c.d"]);
  assert.ok(cmd.includes("seto.Apps icons /data/adb/SetoSkins/icons a.b c.d"), cmd);
});

test("parseIcons maps package to base64", () => {
  assert.deepEqual(P.parseIcons("a.b\tiVBOR\nc.d\t\n"), { "a.b": "iVBOR", "c.d": "" });
});

test("pickerResult keeps old order, appends new picks", () => {
  assert.deepEqual(P.pickerResult(["b", "gone", "a"], new Set(["a", "gone", "n2", "n1"]), ["n2", "n1"]), ["gone", "a", "n2", "n1"]);
});
