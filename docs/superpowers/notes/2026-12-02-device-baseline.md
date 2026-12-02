# 真机基线（合并上游后，未做任何修复）

设备：Xiaomi 14 Pro 23116PN5BC，HyperOS，Magisk `e8a58776-alpha`，无线调试（每次重启端口会变，见 `tests/device/common.sh`）。
构建：`python tests/build_local.py Z3.0-merge 3000`（commit `ca48135`），由 Z2.5 覆盖安装。
采集时间：2026-12-03 07:44（开机约 2 分钟，`service.sh` 已跑完，log.log 07:42:38 写入）。

Z2.5 原状态已备份到设备 `/sdcard/seto_z25_backup/`（`_persist/` 为 `/data/adb/SetoSkins` 的内容）。

## 附属配置文件位置（Task 7 依据）

| 文件 | 安装后位置 | 备注 |
|---|---|---|
| `配置.prop` | 模块根 | 上游覆盖安装后为模板默认值，Z2.5 的设置丢失（Task 4 要解决的问题） |
| `旁路充电配置.prop` | 模块根 | 随包安装在根 |
| `分应用调速.prop` | `system/cloud/` | 默认功能关闭时二进制未运行，没有被搬到模块根 |
| `旁路充电名单.prop` | `system/cloud/` | 同上 |
| `无温控应用.prop` | `system/cloud/` | 同上 |

→ WebUI 编辑页：读写模块根的路径；模块根不存在时用 `system/cloud/` 同名文件作模板（= 计划的 `loadSideFile` 回落逻辑）。

`/data/adb/SetoSkins/` 安装后为空目录；没有生成 `service.d/seto_restore_config.sh`（旧模块根没有 `无温控应用.prop` / `旁路充电配置.prop`）。

## 进程

只有 `SetoLog` 在运行。其余二进制在对应功能默认关闭时没有常驻（进程不存在），`Seto_description.sh` 在「模块简介显示充电信息=false」时退出。

## 温控档位覆盖（Task 2 依据）

- Z2.5：`/data/vendor/thermal/config` 共 52 个文件。
- 合并版：60 个文件。`/odm/etc` 下 58 个 `thermal-*.conf` 全部被覆盖；`/vendor/etc` 只有 `thermal-engine.conf` 和 `thermal-map.conf`（都在排除名单里）。
  → 上游单目录扫描（`/odm/etc`）在这台机器上已覆盖全部档位，**保持单目录，不改扫描范围**。
- **缺陷已确认**：以下文件被覆盖成 16 字节的 `thermal-per-huanji.conf`：
  `thermal-map-global.conf`、`thermal-map-n2t.conf`、`thermal-region-map.conf`（档位映射表）、`thermal-chg-only.conf`（充电过热保护），
  以及 camera / 4k / 8k 系列（本应只由「关闭相机温控」「关闭录制温控」两个开关管理）。

## 已知的上游遗留问题（不在本次计划范围内）

- `SetoSkins/system/cloud/thermal/seto2.sh` 语法错误（内层 `while` 缺 `done`，从 R1.8 起就有）。卸载时它会被搬进 `service.d` 执行，`bash -n` 无法通过。`tests/lint.sh` 已列为已知例外。
- 上游 `service.sh` 算出来的电池健康度「当前剩余百分比：121.926%」明显不合理（`charge_full / charge_full_design`）。未深究。
