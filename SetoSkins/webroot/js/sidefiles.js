// 附属配置文件 (分应用调速 / 旁路充电名单 / 无温控应用 / 旁路充电配置) 的解析与序列化。
"use strict";

const PKG_RE = /^[A-Za-z][\w]*(\.[A-Za-z][\w]*)+$/;

function contentLines(text) {
  return String(text).split("\n").map((l) => l.replace(/\r$/, "").trim()).filter((l) => l && !l.startsWith("#"));
}

// 每行 "<包名> <电流µA>"
function parsePkgCurrent(text) {
  return contentLines(text).map((l) => {
    const [pkg = "", current = ""] = l.split(/\s+/);
    return { pkg, current };
  });
}

function serializePkgCurrent(rows) {
  return rows.filter((r) => r.pkg.trim() || r.current.trim())
    .map((r) => r.pkg.trim() + " " + r.current.trim() + "\n").join("");
}

// 每行一个包名, 去重保序
function parsePkgList(text) {
  return [...new Set(contentLines(text))];
}

// prevText: 原文件内容, 保留它开头连续的 # 注释行 (如上游模板的「#填包名」)
function serializePkgList(list, prevText = "") {
  const header = [];
  for (const l of String(prevText).split("\n")) {
    const line = l.replace(/\r$/, "");
    if (!line.trim().startsWith("#")) break;
    header.push(line + "\n");
  }
  return header.join("") + [...new Set(list.map((s) => s.trim()).filter(Boolean))].map((p) => p + "\n").join("");
}

// 返回 [{ row, code: "bad_pkg" | "bad_current" }], 整行为空的忽略
function validatePkgCurrent(rows) {
  const issues = [];
  rows.forEach((r, i) => {
    const pkg = r.pkg.trim(), cur = r.current.trim();
    if (!pkg && !cur) return;
    if (!PKG_RE.test(pkg)) issues.push({ row: i, code: "bad_pkg" });
    if (!/^[1-9]\d*$/.test(cur)) issues.push({ row: i, code: "bad_current" });
  });
  return issues;
}

// 先读模块根; 文件不存在才回落到 system/cloud/ 下的模板 (空文件按空处理, 用户可能是故意清空的)
async function loadSideFile(execCmd, modDir, spec) {
  const r = await execCmd('cat "' + modDir + "/" + spec.path + '"');
  if (r.errno === 0) return r.stdout;
  if (!spec.template) return "";
  const t = await execCmd('cat "' + modDir + "/" + spec.template + '"');
  return t.errno === 0 ? t.stdout : "";
}

if (typeof module !== "undefined") {
  module.exports = { parsePkgCurrent, serializePkgCurrent, parsePkgList, serializePkgList, validatePkgCurrent, loadSideFile };
}
