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

// 模块会静默忽略的开关组合, 规则照抄 Seto_fuckthermal.sh 与 lib/seto_launch.sh。
// config: 配置.prop 解析结果; bypass: 旁路充电配置.prop 解析结果
// 返回 [{ level: "block"|"error"|"warn", code, keys }]; block 级别不允许「仍然保存」
const THERMAL_RESTORE_KEYS = ["还原性能模式温控", "还原均衡模式温控", "游戏均衡式性能温控", "系统均衡式性能温控"];
const CHARGE_KEYS = ["修改最大电流数", "充电调速", "自定义阶梯模式", "亮息屏调速", "当电流低于阈值执行停充", "分应用调速", "无温控应用"];
const BYPASS_KEYS = ["全局旁路", "分应用旁路", "闭环旁路"];
// 闭环旁路 (Seto_bypass) 与原有旁路 (SetoCharge 执行) 互斥
const LEGACY_BYPASS_KEYS = ["全局旁路", "分应用旁路"];

// 互斥的另一侧开着时, 应禁用的开关键名
function bypassLocks(bypass) {
  const on = (k) => (bypass || {})[k] === "true";
  if (on("闭环旁路")) return [...LEGACY_BYPASS_KEYS];
  if (LEGACY_BYPASS_KEYS.some(on)) return ["闭环旁路"];
  return [];
}

function validateConfig(config, bypass) {
  const on = (obj, k) => (obj || {})[k] === "true";
  const issues = [];

  const restoreOn = THERMAL_RESTORE_KEYS.filter((k) => on(config, k));
  if (restoreOn.length >= 1 && on(config, "温控空文件挂载")) {
    issues.push({ level: "error", code: "thermal_with_empty_mount", keys: [...restoreOn, "温控空文件挂载"] });
  } else if (restoreOn.length >= 2) {
    const allowedPair = restoreOn.length === 2 && on(config, "游戏均衡式性能温控") &&
      (on(config, "还原性能模式温控") || on(config, "还原均衡模式温控"));
    if (!allowedPair) issues.push({ level: "error", code: "thermal_restore_multi", keys: restoreOn });
  }

  const legacyOn = LEGACY_BYPASS_KEYS.filter((k) => on(bypass, k));
  if (on(bypass, "闭环旁路") && legacyOn.length) {
    issues.push({ level: "block", code: "bypass_mode_conflict", keys: ["闭环旁路", ...legacyOn] });
  }

  const chargeOn = [...CHARGE_KEYS.filter((k) => on(config, k)), ...BYPASS_KEYS.filter((k) => on(bypass, k))];
  if (chargeOn.length >= 2) issues.push({ level: "error", code: "charge_conflict", keys: chargeOn });

  if (on(config, "跳电修复模式") && on(config, "温控空文件挂载")) {
    issues.push({ level: "warn", code: "jump_fix_with_empty_mount", keys: ["跳电修复模式", "温控空文件挂载"] });
  }
  // 跳电修复在脚本最后把所有档位统一换成跳电修复配置, 会盖掉还原类选项恢复出来的原厂档位
  if (on(config, "跳电修复模式") && restoreOn.length) {
    issues.push({ level: "warn", code: "jump_fix_overrides_restore", keys: ["跳电修复模式", ...restoreOn] });
  }
  return issues;
}

if (typeof module !== "undefined") module.exports = { parseConfig, applyConfigValues, validateConfig, bypassLocks };
