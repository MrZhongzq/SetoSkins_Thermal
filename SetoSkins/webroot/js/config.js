// 配置文件 (key=value) 的纯逻辑, 浏览器里经 <script src> 加载为全局函数, node 测试里 require。
"use strict";

function isKeyLine(line) {
  const t = line.trim();
  return t !== "" && !t.startsWith("#") && line.indexOf("=") > 0;
}

// 值 = 第一个 '=' 之后的全部内容; 跳过注释和空行
function parseConfig(text) {
  const config = {};
  for (const raw of String(text).split("\n")) {
    const line = raw.replace(/\r$/, "");
    if (!isKeyLine(line)) continue;
    const i = line.indexOf("=");
    config[line.substring(0, i).trim()] = line.substring(i + 1);
  }
  return config;
}

// 按原文逐行替换已有键的值, 注释/顺序/空行保留; 原文没有的键追加到末尾; 输出以 \n 结尾
function applyConfigValues(originalText, values) {
  const done = new Set();
  const lines = String(originalText).replace(/\r/g, "").split("\n");
  if (lines.length && lines[lines.length - 1] === "") lines.pop();
  const out = lines.map((line) => {
    if (!isKeyLine(line)) return line;
    const key = line.substring(0, line.indexOf("=")).trim();
    if (!Object.prototype.hasOwnProperty.call(values, key) || done.has(key)) return line;
    done.add(key);
    return key + "=" + values[key];
  });
  for (const [key, val] of Object.entries(values)) {
    if (!done.has(key)) out.push(key + "=" + val);
  }
  return out.join("\n") + "\n";
}

if (typeof module !== "undefined") module.exports = { parseConfig, applyConfigValues };
