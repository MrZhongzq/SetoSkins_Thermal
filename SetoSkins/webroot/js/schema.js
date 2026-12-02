// WebUI 配置页布局, 键名以上游 SetoSkins/配置.prop 为准 (tests/webui/validate.test.js 校验两边一致)。
// type: toggle | number | select (options) | textarea (非配置键, 编辑附属文件)
// reboot: true 表示热重载无法生效, 需重启 (界面显示提示角标)
"use strict";

const CONFIG_LAYOUT = [
  {
    section: "sec.display",
    items: [
      { key: "模块简介显示充电信息", type: "toggle" },
      { key: "简洁版配置", type: "toggle" },
    ],
  },
  {
    section: "sec.charging",
    items: [
      { key: "开启充电Log", type: "toggle" },
      { key: "修改最大电流数", type: "toggle", children: [
        { key: "最大电流数", type: "number" },
      ] },
    ],
  },
  {
    section: "sec.thermal",
    items: [
      { key: "温控空文件挂载", type: "toggle" },
      { key: "还原性能模式温控", type: "toggle" },
      { key: "还原均衡模式温控", type: "toggle" },
      { key: "系统均衡式性能温控", type: "toggle" },
      { key: "游戏均衡式性能温控", type: "toggle" },
      { key: "默认温控强制高刷", type: "toggle", reboot: true },
      { key: "跳电修复模式", type: "toggle" },
    ],
  },
  {
    section: "sec.charge_speed",
    items: [
      { key: "充电调速", type: "toggle", children: [
        { key: "一限温度阈值", type: "number" },
        { key: "一限限制电流", type: "number" },
        { key: "二限温度阈值", type: "number" },
        { key: "二限限制电流", type: "number" },
        { key: "三限温度阈值", type: "number" },
        { key: "三限限制电流", type: "number" },
        { key: "延迟温度阈值", type: "number" },
      ] },
    ],
  },
  {
    section: "sec.step_charge",
    items: [
      { key: "自定义阶梯模式", type: "toggle", children: [
        { key: "一限电量阈值", type: "number" },
        { key: "一限电量限制电流", type: "number" },
        { key: "二限电量阈值", type: "number" },
        { key: "二限电量限制电流", type: "number" },
        { key: "三限电量阈值", type: "number" },
        { key: "三限电量限制电流", type: "number" },
      ] },
    ],
  },
  {
    section: "sec.screen_charge",
    items: [
      { key: "亮息屏调速", type: "toggle", children: [
        { key: "亮屏限制电流", type: "number" },
        { key: "息屏限制电流", type: "number" },
      ] },
    ],
  },
  {
    section: "sec.app_charge",
    items: [
      { key: "分应用调速", type: "toggle" },
    ],
  },
  {
    section: "sec.charge_stop",
    items: [
      { key: "当电流低于阈值执行停充", type: "toggle", children: [
        { key: "电量多少检测阈值", type: "number" },
        { key: "电流阈值", type: "number" },
        { key: "降低到多少电量恢复充电", type: "number" },
      ] },
    ],
  },
  {
    section: "sec.thermal_opts",
    items: [
      { key: "关闭录制温控", type: "toggle" },
      { key: "关闭相机温控", type: "toggle" },
    ],
  },
  {
    section: "sec.app_thermal",
    items: [
      { key: "无温控应用", type: "toggle", children: [
        { key: "黑白名单", type: "select", options: ["黑名单", "白名单"] },
        { key: "无温控应用列表", type: "textarea" },
      ] },
    ],
  },
  {
    section: "sec.miui",
    items: [
      { key: "全局高刷（和dfps冲突）", type: "toggle" },
      { key: "关闭logd", type: "toggle" },
      { key: "关闭millet", type: "toggle" },
      { key: "关闭锁游戏分辨率（记得游戏加速选高质量）", type: "toggle" },
      { key: "加快部分游戏启动速度", type: "toggle" },
    ],
  },
];

if (typeof module !== "undefined") module.exports = { CONFIG_LAYOUT };
