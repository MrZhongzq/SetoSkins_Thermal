# 模块简介常驻刷新程序 Seto_desc — 设计

日期：2026-12-03　分支：`merge-upstream-z3`（PR #1）

## 意图

「模块简介显示充电信息」开启时，在 Magisk / KSU 管理器的模块列表里显示电量、温度，以及**充电或放电电流**。

现在由 `system/Seto_description.sh` 实现，是一个 shell 循环，有两个问题：
- 每 6 秒要 fork 一堆 `cat` / `sed`；
- 没充电时每 6 秒重启一次 `mi_thermald`，并把温控档位 `sconfig` 强制写回 1。这会覆盖系统、Scene、uperf 按场景切换的档位。2026-12-03 真机采样已确认：未充电时 `mi_thermald` 的 PID 每 6 秒变一次。

用户要的是：一个**常驻内存的程序**来做这件事，不再是进程循环。简介本来就是半静态的，刷新慢一些没关系，但打开管理器时看到的电流不能太旧。

## 目标

- 常驻的单个进程，读 sysfs 拿数据，稳态下**不 fork 子进程**
- 刷新节奏（用户已选）：管理器（Magisk / KSU 系）在前台时每 2 秒；其余亮屏时间每 30 秒；熄屏不刷新。打开管理器时第一眼最多看到 30 秒前的数据，下拉刷新一次就是 2 秒内的
- 只在简介文字变化时写 `module.prop`，写临时文件再 `rename`，原子替换
- 充电和放电时都显示电流
- 不再碰 `mi_thermald` 和 `sconfig`

## 非目标

- 不改 Seto 的闭源二进制（`SetoLog` 等，没有源码）
- 不做实时推送：管理器只在打开或下拉刷新列表时读 `module.prop`，这是管理器本身的限制
- 不改 WebUI 界面

## 反目标（技术上能跑但算失败的情况）

- 待机时常驻进程有可观的 CPU 占用或唤醒次数，比原来的 shell 循环还耗电
- 后台时每秒写存储
- 进程崩溃后把 `module.prop` 写坏或写成半截，导致管理器显示异常或模块列表解析失败

## 约束

- 运行环境：Android arm64，由 Magisk 或 KSU 以 root 启动；HyperOS 的 SELinux 上下文与其它 Seto 二进制相同
- `service.sh` 通过 `lib/seto_launch.sh` 的 `seto_launch_bins` 启动 `system/Seto*` 下所有非 `.sh` 的文件（`SetoLog` 除外），所以新程序放进 `system/` 会被自动拉起
- WebUI 热重载走 `seto_launch.sh restart`：先 stop 再 launch
- 配置读 `/data/adb/modules/SetoSkins/配置.prop`，键 `模块简介显示充电信息`
- Magisk 可能被隐藏成随机包名。本机是 `fruk.sgb.dir`，可用 `magisk --sqlite "SELECT value FROM strings WHERE key='requester'"` 查到

## 方案（已选 A）

| 方案 | 做法 | 取舍 |
|---|---|---|
| **A. Go 常驻程序（已选）** | 静态编译的 arm64 二进制，直接读 sysfs | 不 fork、易扩展；代价是多一套构建工具（Go），包体约 +2MB |
| B. 优化的 shell 循环 | 用内建 `read` 读文件，变化才写 | 无需新工具，但每轮仍要 fork 一次 `sleep`，本质还是进程循环，不符合用户要求 |
| C. 改 Seto 主程序 | 在 `SetoLog` 里顺带刷新简介 | 没有源码，不可行 |

用户选择 A，理由是「内存守护进程，而不是进程循环」。

## 用户已经定下的部分

- 简介只在 Magisk / KSU 里看，没有别处读，刷新慢一些可以接受
- `mi_thermald`：**开机时杀一次并写一次温控档位，之后不再动**，除非真的需要（例如 WebUI 保存温控设置后需要重新应用配置）

## 设计

### 程序 `Seto_desc`

- **源码**：`src/seto_desc/`（Go module，仅用标准库）
- **产物**：`SetoSkins/system/Seto_desc`，`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`，`-ldflags "-s -w"`
- **启动**：
  - `配置.prop` 里 `模块简介显示充电信息` 不是 `true` 时，恢复默认简介后立即退出；
  - 不需要等开机完成：`service.sh` 在 `wait_until_login`（开机完成且存储已解锁）之后才调用 `seto_launch_bins`，WebUI 热重载也必然在开机之后；
  - 查一次 Magisk 的随机包名（一次 `magisk --sqlite` 调用），结果缓存。查不到就只用固定包名清单。
- **主循环**：亮屏时每 2 秒唤醒一次，熄屏时每 10 秒唤醒一次（只检查屏幕状态和开关，不刷新）。熄屏 10 秒是**我的决定**：减少唤醒，深度休眠时计时器本来也不会触发。
  1. **判断亮屏**：`/sys/class/backlight/*/brightness` 里任一值大于 0 即为亮屏。找不到这类节点时一律按亮屏处理（**我的决定**）。
  2. **判断管理器是否在前台**（只在亮屏时做）：读 `/dev/cpuset/top-app/cgroup.procs` 里的每个 PID，再读 `/proc/<pid>/cmdline` 匹配管理器包名。包名清单：`com.topjohnwu.magisk`、启动时查到的隐藏包名、`me.weishu.kernelsu`、`com.sukisu.ultra`、`com.rifsxd.ksunext`、`me.bmax.apatch`。
  3. **刷新条件**：管理器在前台，或亮屏且距上次刷新已满 30 秒，或刚从熄屏变为亮屏。满足时读 `capacity`、`temp`、`current_now`、`usb/online`、`wireless/online`，生成简介文字；文字和上次不同才写。熄屏时不读也不写。
  4. **开关检查**：每 30 秒重读一次开关，被关掉时恢复默认简介并退出。
- **写入**：读 `module.prop`，只替换 `description=` 那一行，写 `module.prop.tmp` 后 `rename`。原文件读不到或没有 `description=` 行时，跳过这次写入。
- **简介文字**：电流统一显示绝对值，单位 mA。按下表**从上到下取第一个匹配**（我的决定，依据见下）：

| # | 条件 | 简介 |
|---|---|---|
| 1 | 未插电 | `[ 🔋放电中 电量86% 温度30℃ 电流233mA ] Seto Thermal \| 使用WebUI配置` |
| 2 | 插电，电量 100%，且电流 < 200 mA 或方向为充电 | `[ 😊已充满 温度34℃ 电流120mA ]` |
| 3 | 插电，电流 < 200 mA | `[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal` |
| 4 | 插电，电流方向为放电 | `[ 🔌插电放电 电量48% 温度48℃ 电流1500mA ] Seto Thermal` |
| 5 | 插电充电，温度 > 48℃ | `[ 🥵太烧了 电量61% 温度49℃ 电流1200mA ] Seto Thermal` |
| 6 | 插电充电，电流 < 2000 mA | `[ ⚠️充电缓慢 电量61% 温度36℃ 电流800mA ] Seto Thermal` |
| 7 | 插电充电 | `[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal` |

- **插电**：`/sys/class/power_supply/usb/online` 或 `wireless/online` 为 1。只依据这两个节点，不看 `status`。
- **方向**：插电时只看电流符号（见下一节），不看 `status`。这样能覆盖 `status` 不可靠的情况，比如旁路时有的机型仍报 `Charging`。
- **第 3 行「未在充电」**：覆盖 Seto 或 Scene 的旁路、停充、充电上限（停在 80%）等电流接近 0 的情况，不会误报成「插电放电」。
- **第 4 行「插电放电」**：插着线但电池明显在放电，比如 Scene 旁路高温时充电器供不上。这能直接在简介里看到掉电，有助排查。
- **高温优先于充电缓慢**：沿用旧脚本的顺序。
- **拔线时一律显示「放电中」**：即使电量 100%。这和旧脚本不同，旧脚本 100% 时总是显示「已充满」。

- **默认简介**（功能关闭时）：`Multi-function thermal control for MIUI/HyperOS | Supports Magisk, KernelSU, SukiSU | Config: /data/adb/modules/SetoSkins/`（沿用现有文案）。

### 电流方向的判断

只看 `current_now` 的符号。本机充电时 `current_now` 为负，所以负值算充电、正值算放电。

符号约定因机型而异，所以保留现有的 `system/minus` 覆盖文件（内容 `-1` 或 `1`）：存在时用它决定符号，不存在时默认 `-1`，即「负为充电」。

### 删掉的东西

- `system/Seto_description.sh` 整个删除，包括：
  - 每 6 秒重启 `mi_thermald` 和写 `sconfig=1`；
  - 「充电缓慢」时写 `usb/input_current_limited=0` 的副作用（**我的决定**）。新程序只负责显示，不改硬件节点；本机也没有这个节点。
- `lib/seto_launch.sh` 的 `seto_stop_all` 增加停止 `Seto_desc`；`tests/test_launch.sh` 里对应的断言同步更新。
- WebUI `saveAndApply` 里保存后额外重启 `mi_thermald` 的那段命令（**我的决定**）。`seto_launch.sh restart` 会重跑 `Seto_fuckthermal.sh`，它本身就会重启 `mi_thermald`，现在每次保存都重启两遍。只删逻辑，界面不变。

### 开机时的 mi_thermald 与温控档位

`Seto_fuckthermal.sh` 末尾已经调用一次 `restart_mi_thermald`，开机和 WebUI 热重载时各执行一次。

在它之后：**最多等 10 秒，直到 `pidof mi_thermald` 有结果，再等 2 秒**，然后写一次 `echo 1 > /sys/class/thermal/thermal_message/sconfig`。重启是异步的，立刻写可能被刚启动的进程覆盖，所以要等它起来（**我的决定**）。两者都只在开机和热重载时发生，之后不再碰。

### 构建

- 本地：`tests/build_local.py` 在打包前执行 `go build`（输出到临时目录再放进 zip），没有 Go 时报错退出
- CI：`build.yml` 加 `actions/setup-go`，在 zip 前执行同样的构建命令
- 二进制**不提交**进仓库（`.gitignore` 加 `SetoSkins/system/Seto_desc`），避免源码和产物不一致
- `promote.yml` 是从 pre-release zip 重新打包，不需要改

### 测试

- **Go 单元测试**（主机）：简介文字生成（各状态、阈值边界、`minus` 覆盖）；`module.prop` 替换（保留其它行、没有 `description=` 时不写、CRLF）；前台判断（用临时目录模拟 cgroup 和 `/proc`）
- **lint**：`go vet`
- **真机**：
  - 启动后 `ps -T` 线程数稳定；
  - 待机 10 分钟 CPU 时间增量接近 0；
  - 打开 Magisk 时简介 2 秒内更新；
  - 亮屏且管理器不在前台时，`module.prop` 的 mtime 每 30 秒最多变一次；熄屏 10 分钟内 mtime 不变；
  - 关掉开关后恢复默认简介并退出；
  - `seto_launch.sh restart` 后只剩一个实例；
  - `mi_thermald` 的 PID 在拔插充电器前后不变。

## 留给实现者决定的

- Go 代码内部的文件和函数拆分
- 前台检测读 `/proc/<pid>/cmdline` 失败（进程已退出）时，忽略即可
- 开关重读的确切间隔，30 秒左右即可
