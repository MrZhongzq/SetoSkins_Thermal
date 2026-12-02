# Seto_desc 常驻简介程序 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 用一个 Go 写的常驻程序 `Seto_desc` 替换 `system/Seto_description.sh`，刷新模块简介里的充放电信息，不再 fork 子进程，也不再反复重启 `mi_thermald`。

**Architecture:** 纯逻辑（简介文字、`module.prop` 替换、刷新调度、配置开关）与 sysfs 读取分开写，前者用表驱动单测，后者用临时目录模拟 `/sys`、`/proc`、`/dev/cpuset` 来测。产物由 `service.sh` 经 `lib/seto_launch.sh` 的 `seto_launch_bins` 自动拉起（它会启动 `system/Seto*` 下的非 `.sh` 文件）。二进制不进仓库，本地打包和 CI 时现编译。

**Tech Stack:** Go（只用标准库，`CGO_ENABLED=0 GOOS=linux GOARCH=arm64`）、Android shell、Python 打包脚本、GitHub Actions。

**Spec:** `docs/superpowers/specs/2026-12-03-seto-desc-daemon-design.md`

## Global Constraints

- Go 源码在 `src/seto_desc/`，`go.mod` 的模块名为 `seto_desc`，`go 1.22`；只用标准库
- 构建命令：`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o <输出> .`（在 `src/seto_desc/` 下执行）
- 产物路径（包内）：`system/Seto_desc`，权限 0755；不提交，`.gitignore` 加 `SetoSkins/system/Seto_desc`
- 配置文件：`<模块根>/配置.prop`，键 `模块简介显示充电信息`，去掉 `\r` 后值严格等于 `true` 才算开启
- 默认简介（功能关闭时）：`Multi-function thermal control for MIUI/HyperOS | Supports Magisk, KernelSU, SukiSU | Config: /data/adb/modules/SetoSkins/`
- 阈值：电流 < 200 mA 算接近 0；< 2000 mA 算缓慢；温度（`temp/10` 取整）> 48 算过热
- 电流方向：`current_now × minus > 0` 为充电。`minus` 取自 `<模块根>/system/minus`（内容 `-1` 或 `1`），文件不存在或内容无效时取 `-1`
- 刷新节奏：亮屏时每 2 秒唤醒一次，熄屏时每 10 秒唤醒一次。刷新条件：管理器在前台；或首次运行；或刚从熄屏变为亮屏；或亮屏且距上次刷新 ≥ 30 秒。熄屏不刷新
- 管理器包名：`com.topjohnwu.magisk`、`me.weishu.kernelsu`、`com.sukisu.ultra`、`com.rifsxd.ksunext`、`me.bmax.apatch`，另加启动时从 Magisk 数据库查到的隐藏包名
- 测试机及其注意事项见记忆 `test-device-wireless-adb`：尽量不重启，重启后无线调试要由用户手动重新打开；`tests/device/common.sh` 已有 mDNS 重连
- 提交信息结尾附：
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_0195kFSXT96jXVCDfC9777qb
  ```
- 工作在 `merge-upstream-z3` 分支（PR #1）上继续，不另开分支

## Review Focus

1. **`module.prop` 用 CRLF 换行，或 `description=` 不在第一行**：只替换那一行，其它行和换行符原样保留。→ Task 1 `TestReplaceDescriptionKeepsOtherLinesAndCRLF`
2. **管理器以多进程运行**（`com.x:remote`），或 `top-app` 里有已经退出的 PID：仍能正确判断前台，读失败不报错。→ Task 2 `TestManagerForegroundSubprocessAndDeadPid`
3. **没有背光节点的机型**：按亮屏处理，不会永远不刷新。→ Task 2 `TestScreenOnWithoutBacklightNodes`
4. **`minus` 文件内容带换行或为空**：回退到 `-1`，不会崩溃，也不会把方向判反。→ Task 2 `TestReadMinus`
5. **热重载连续两次**：只剩一个 `Seto_desc` 实例。→ Task 5 真机步骤

---

## 文件结构

| 文件 | 职责 | 任务 |
|---|---|---|
| `src/seto_desc/go.mod` | 模块定义 | 1 |
| `src/seto_desc/desc.go` | `Reading`、`Describe`、`DefaultDescription` | 1 |
| `src/seto_desc/prop.go` | `ReplaceDescription`、`WriteDescription`、`FeatureEnabled` | 1 |
| `src/seto_desc/sysfs.go` | `Sys`：读电池、亮屏、前台管理器、`minus` | 2 |
| `src/seto_desc/sched.go` | `Scheduler.Decide` 刷新决策 | 2 |
| `src/seto_desc/main.go` | 定位模块根、查隐藏包名、主循环 | 2 |
| `src/seto_desc/*_test.go` | 单测 | 1–2 |
| `tests/build_local.py`、`.github/workflows/build.yml`、`.gitignore`、`tests/lint.sh` | 构建接入 | 3 |
| `SetoSkins/system/Seto_description.sh`（删除）、`SetoSkins/lib/seto_launch.sh`、`tests/test_launch.sh`、`SetoSkins/system/Seto_fuckthermal.sh`、`SetoSkins/webroot/index.html`、`SetoSkins/service.sh`、`tests/webui/*.test.js`、`tests/device/check_paths.sh` | 接入与清理 | 4 |
| `SetoSkins.md` | 更新日志 | 5 |

---

### Task 1: 简介文字与 module.prop 读写（纯逻辑）

**Files:**
- Create: `src/seto_desc/go.mod`、`src/seto_desc/desc.go`、`src/seto_desc/prop.go`、`src/seto_desc/desc_test.go`、`src/seto_desc/prop_test.go`

**Interfaces:**
- Produces:
  - `type Reading struct { Capacity int; TempDeci int; CurrentUA int64; Plugged bool }`
  - `func Describe(r Reading, minus int) string`
  - `const DefaultDescription = "Multi-function thermal control for MIUI/HyperOS | Supports Magisk, KernelSU, SukiSU | Config: /data/adb/modules/SetoSkins/"`
  - `func ReplaceDescription(prop []byte, desc string) (out []byte, ok bool)`：替换第一行 `description=`，保留该行原来的换行符（`\n` 或 `\r\n`）和其它所有行；`desc` 里的 `\r`、`\n` 换成空格；找不到 `description=` 时 `ok=false`
  - `func WriteDescription(path, desc string) (changed bool, err error)`：读文件；`ReplaceDescription` 返回 `ok=false` 或内容不变时，不写，返回 `changed=false`；否则写 `path + ".seto_desc.tmp"`（0644）再 `os.Rename`
  - `func FeatureEnabled(cfgPath string) bool`

- [ ] **Step 1: 写 `desc_test.go`（表驱动）**

`TestDescribe`，以 `minus=-1` 为准（`CurrentUA` 为负表示充电），逐项断言**完整字符串**：

| 用例 | Reading | 期望 |
|---|---|---|
| unplugged_full | Cap 100, Temp 300, Cur +233000, Plugged false | `[ 🔋放电中 电量100% 温度30℃ 电流233mA ] Seto Thermal \| 使用WebUI配置` |
| full_idle | 100, 340, -120000, true | `[ 😊已充满 温度34℃ 电流120mA ]` |
| full_charging | 100, 340, -900000, true | `[ 😊已充满 温度34℃ 电流900mA ]` |
| full_but_draining | 100, 340, +900000, true | `[ 🔌插电放电 电量100% 温度34℃ 电流900mA ] Seto Thermal` |
| idle_80 | 80, 360, -150000, true | `[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal` |
| idle_boundary_199 | 80, 360, +199999, true | `[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal` |
| draining | 48, 480, +1500000, true | `[ 🔌插电放电 电量48% 温度48℃ 电流1500mA ] Seto Thermal` |
| hot | 61, 490, -1200000, true | `[ 🥵太烧了 电量61% 温度49℃ 电流1200mA ] Seto Thermal` |
| hot_boundary_48 | 61, 489, -1200000, true | `[ ⚠️充电缓慢 电量61% 温度48℃ 电流1200mA ] Seto Thermal` |
| slow | 61, 360, -800000, true | `[ ⚠️充电缓慢 电量61% 温度36℃ 电流800mA ] Seto Thermal` |
| fast_boundary_2000 | 61, 360, -2000000, true | `[ ✅充电中 电量61% 温度36℃ 电流2000mA ] Seto Thermal` |
| fast | 61, 360, -8030000, true | `[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal` |

外加 `TestDescribeMinusPositive`：`minus=1` 时 Cur `+8030000`、Plugged → `✅充电中 … 电流8030mA`。

- [ ] **Step 2: 写 `prop_test.go`**

- `TestReplaceDescriptionKeepsOtherLinesAndCRLF`：输入 `"id=SetoSkins\r\nname=X\r\ndescription=old\r\nversion=Z3.1\r\n"`，替换成 `"new"` → 只有第 3 行变为 `description=new\r\n`
- `TestReplaceDescriptionNoLine`：输入里没有 `description=` → `ok=false`
- `TestReplaceDescriptionSanitizesNewlines`：`desc="a\nb\r"` → 该行为 `description=a b `
- `TestWriteDescriptionAtomicAndSkipUnchanged`（用临时目录）：
  - 第一次写入返回 `changed=true`，文件内容正确，目录里没有残留的 `.seto_desc.tmp`；
  - 同样内容第二次写入返回 `changed=false`，mtime 不变（先把 mtime 设成过去的时间再比较）；
  - 文件里没有 `description=` 时返回 `changed=false` 且文件不变
- `TestFeatureEnabled`：`模块简介显示充电信息=true\r\n` → true；`=true ` → false；`=false` → false；键不存在 → false；文件不存在 → false

- [ ] **Step 3: 运行，确认失败**

Run: `cd src/seto_desc && go test ./...`
Expected: 编译失败（`undefined: Describe` 等）

- [ ] **Step 4: 实现 `desc.go`、`prop.go`**

`Describe` 按 Global Constraints 和 spec 的 7 行表**从上到下取第一个匹配**：
- `mA = |CurrentUA| / 1000`
- `T = TempDeci / 10`（取整）
- `charging = CurrentUA * minus > 0`
- 判断顺序：未插电 → 满电（`Cap==100 && (mA<200 || charging)`）→ `mA<200` → `!charging` → `T>48` → `mA<2000` → 正常充电

- [ ] **Step 5: 运行，确认通过**

Run: `cd src/seto_desc && go test ./... && go vet ./...`
Expected: `ok  seto_desc`，`vet` 无输出

- [ ] **Step 6: 提交**

`feat(seto_desc): 简介文字与 module.prop 原子替换`

---

### Task 2: sysfs 读取、刷新调度、主循环

**Files:**
- Create: `src/seto_desc/sysfs.go`、`src/seto_desc/sched.go`、`src/seto_desc/main.go`、`src/seto_desc/sysfs_test.go`、`src/seto_desc/sched_test.go`

**Interfaces:**
- Consumes: Task 1 的 `Reading`、`Describe`、`WriteDescription`、`FeatureEnabled`、`DefaultDescription`
- Produces:
  - `type Sys struct { Root string }`。所有路径都加 `Root` 前缀；设备上 `Root=""`，测试里指向临时目录
  - `func (s Sys) Read() Reading`：读
    - `/sys/class/power_supply/battery/capacity`
    - `/sys/class/power_supply/battery/temp`
    - `/sys/class/power_supply/battery/current_now`
    - `/sys/class/power_supply/usb/online`
    - `/sys/class/power_supply/wireless/online`

    读不到的数值按 0 处理；`usb` 或 `wireless` 任一为 `1` 即为 `Plugged`
  - `func (s Sys) ScreenOn() bool`：匹配 `/sys/class/backlight/*/brightness`，任一值大于 0 返回 true；一个节点都没有时也返回 true
  - `func (s Sys) ManagerForeground(pkgs []string) bool`：读 `/dev/cpuset/top-app/cgroup.procs` 里的每个 PID，再读 `/proc/<pid>/cmdline` 第一个 `\0` 之前的内容。等于某个包名，或以 `包名 + ":"` 开头，就返回 true；读不到的 PID 跳过
  - `func ReadMinus(path string) int`：内容 trim 后为 `"1"` 返回 1，其余情况一律返回 -1
  - `func ParseRequester(out string) string`：从 `magisk --sqlite` 的输出里取 `value=` 之后、到行尾的内容，trim 后返回；取不到返回 `""`
  - `type Scheduler struct`（内部状态：上次刷新时间、上一轮是否亮屏、是否已开始）
  - `func (s *Scheduler) Decide(now time.Time, screenOn, managerFg bool) (refresh bool, next time.Duration)`
  - `main()`：
    - 模块根 = `filepath.Dir(filepath.Dir(os.Executable()))`，即 `system/` 的上一级；
    - 配置 = `<根>/配置.prop`，`module.prop` = `<根>/module.prop`，`minus` = `<根>/system/minus`；
    - 启动时：开关没开，就把简介写成 `DefaultDescription` 后退出；
    - 用 `exec.Command("magisk", "--sqlite", "SELECT value FROM strings WHERE key='requester'")` 查一次隐藏包名，失败忽略；
    - 主循环：每轮调用 `Decide`；`refresh` 为真时 `WriteDescription(modProp, Describe(sys.Read(), minus))`；距上次检查开关满 30 秒时重读，关掉了就写回 `DefaultDescription` 并退出；`time.Sleep(next)`。

- [ ] **Step 1: 写 `sched_test.go`**

`t0` 为任意时间点，下面每一步都在同一个 `Scheduler` 上顺序执行：
1. 首次 `Decide(t0, true, false)` → `(true, 2s)`
2. `t0+2s` 亮屏、非前台 → `(false, 2s)`
3. `t0+30s` 亮屏、非前台 → `(true, 2s)`
4. `t0+32s` 亮屏、前台 → `(true, 2s)`
5. `t0+40s` 熄屏 → `(false, 10s)`
6. `t0+50s` 亮屏、非前台，距上次刷新只有 18 秒，但刚从熄屏亮起 → `(true, 2s)`
7. 熄屏期间即使 `managerFg=true` → `(false, 10s)`

- [ ] **Step 2: 写 `sysfs_test.go`（在临时目录里搭假的 `/sys`、`/proc`、`/dev/cpuset`）**

- `TestReadReading`：`capacity=61\n`、`temp=360`、`current_now=-8030000`、`usb/online=1` → `Reading{61,360,-8030000,true}`；只有 `wireless/online=1` 时 `Plugged=true`；两个 online 节点都没有时 `Plugged=false`
- `TestScreenOnWithoutBacklightNodes`：没有 backlight 目录 → true
- `TestScreenOnBrightness`：`panel0-backlight/brightness=0` → false；再加一个 `x/brightness=200` → true
- `TestManagerForegroundSubprocessAndDeadPid`：`cgroup.procs` 里写 `"100\n200\n300\n"`，其中 `/proc/100` 不存在，`/proc/200/cmdline` = `"fruk.sgb.dir:remote\x00"`，`/proc/300/cmdline` = `"com.other\x00"`。包名列表含 `fruk.sgb.dir` 时返回 true；只含 `com.topjohnwu.magisk` 时返回 false
- `TestReadMinus`：`"1\n"` → 1；`"-1"` → -1；`""` → -1；`"abc"` → -1；文件不存在 → -1
- `TestParseRequester`：`"key=requester|value=fruk.sgb.dir\n"`、`"value=fruk.sgb.dir\n"` → `fruk.sgb.dir`；`""` → `""`

- [ ] **Step 3: 运行，确认失败**

Run: `cd src/seto_desc && go test ./...`
Expected: 编译失败（`undefined: Scheduler` 等）

- [ ] **Step 4: 实现 `sched.go`、`sysfs.go`、`main.go`**

- [ ] **Step 5: 运行并交叉编译**

Run: `cd src/seto_desc && go test ./... && go vet ./... && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o ../../out/Seto_desc . && file ../../out/Seto_desc`
Expected: 测试全部 `ok`；`file` 输出包含 `ELF 64-bit LSB executable, ARM aarch64, ... statically linked`

- [ ] **Step 6: 提交**

`feat(seto_desc): sysfs 读取、亮屏/前台判断与刷新调度`

---

### Task 3: 构建接入

**Files:**
- Modify: `tests/build_local.py`、`.github/workflows/build.yml`、`.gitignore`、`tests/lint.sh`

**Interfaces:**
- Consumes: `src/seto_desc/`
- Produces: zip 里包含 `system/Seto_desc`（0755，arm64 ELF）

- [ ] **Step 1: `build_local.py` 打包前先编译**

用 `subprocess.run` 在 `src/seto_desc` 下执行 Global Constraints 里的构建命令，环境变量 `CGO_ENABLED=0`、`GOOS=linux`、`GOARCH=arm64`，输出到临时文件。编译失败或找不到 `go` 时，打印原因并返回 1。产物以 `system/Seto_desc` 写进 zip，`external_attr = 0o755 << 16`。仓库里如果有 `SetoSkins/system/Seto_desc` 这个残留文件，打包时跳过它。

- [ ] **Step 2: 验证本地打包**

Run: `python tests/build_local.py Z3.1 3100 && python -c "import zipfile;z=zipfile.ZipFile('out/SetoSkins_Thermal_Z3.1.zip');i=z.getinfo('system/Seto_desc');print(oct(i.external_attr>>16), z.read('system/Seto_desc')[:4], 'system/Seto_description.sh' in z.namelist())"`
Expected: `0o755 b'\x7fELF' ...`。最后一个值此时还是 True，Task 4 删掉脚本后会变成 False。

- [ ] **Step 3: `build.yml` 加构建步骤**

在 `2. Build module zip` 之前加两步：
- `actions/setup-go@v5`，`go-version-file: src/seto_desc/go.mod`；
- 一个 run 步骤：`cd src/seto_desc && go vet ./... && go test ./... && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$GITHUB_WORKSPACE/SetoSkins/system/Seto_desc" . && chmod 755 "$GITHUB_WORKSPACE/SetoSkins/system/Seto_desc"`

- [ ] **Step 4: `.gitignore` 加 `SetoSkins/system/Seto_desc`；`tests/lint.sh` 在本机有 `go` 时跑 `go vet ./...`（在 `src/seto_desc` 下），失败计入 lint 失败**

- [ ] **Step 5: 验证**

Run: `bash tests/lint.sh && python -c "s=open('.github/workflows/build.yml',encoding='utf-8').read();assert 'setup-go' in s and 'GOARCH=arm64' in s;print('yml ok')"`
Expected: `lint OK`，`yml ok`

- [ ] **Step 6: 提交**

`build: 打包与 CI 时编译 Seto_desc`

---

### Task 4: 接入与清理

**Files:**
- Delete: `SetoSkins/system/Seto_description.sh`
- Modify: `SetoSkins/lib/seto_launch.sh`（`seto_stop_all` 停止列表）、`tests/test_launch.sh`、`SetoSkins/system/Seto_fuckthermal.sh`（末尾）、`SetoSkins/webroot/index.html`（`saveAndApply`）、`SetoSkins/service.sh`（第 149–150 行的注释）、`tests/webui/validate.test.js`、`tests/device/check_paths.sh`

**Interfaces:**
- Consumes: Task 3 的打包产物
- Produces: 真机上 `Seto_desc` 由 `seto_launch_bins` 拉起，由 `seto_stop_all` 停止

- [ ] **Step 1: 写测试**

- `tests/test_launch.sh`：
  - `make_root` 的桩二进制里加 `Seto_desc`；
  - `test_launch_no_conflict` 断言 `Seto_desc` 被启动；
  - `test_launch_conflict_skips` 断言冲突跳过时 `Seto_desc` **仍被启动**；
  - `test_stop_all_kills_seto_processes` 断言 `pkill` 列表包含 `Seto_desc`。
- `tests/webui/validate.test.js` 新增 `saveAndApply does not restart mi_thermald itself`：从 `index.html` 里截取 `async function saveAndApply` 到下一个 `\n}\n` 之间的文本，断言其中不包含 `mi_thermald`。
- `tests/device/check_paths.sh` 新增 `thermald` 项：
  1. `run_ft`；
  2. 断言 `sconfig` 等于 `1`；
  3. 记下 `pidof mi_thermald`，`sleep 30` 后再取一次，断言两次相同。

- [ ] **Step 2: 运行，确认失败**

Run: `bash tests/test_launch.sh; node --test "tests/webui/*.test.js"`
Expected: `test_stop_all_kills_seto_processes` FAIL（列表里没有 `Seto_desc`）；`saveAndApply does not restart mi_thermald itself` FAIL

- [ ] **Step 3: 实现**

- 删除 `system/Seto_description.sh`；
- `seto_stop_all` 里把 `Seto_description` 换成 `Seto_desc`；
- `Seto_fuckthermal.sh` 末尾的 `restart_mi_thermald` 之后加：最多等 10 秒（每秒检查一次 `pidof mi_thermald`），起来后再 `sleep 2`，然后 `echo 1 > /sys/class/thermal/thermal_message/sconfig`；
- 删除 `index.html` 里 `saveAndApply` 的 `// Restart thermal daemons` 整段 `execCmd`；
- 把 `service.sh` 的注释改成说明 `Seto_desc` 由 `seto_launch_bins` 启动。

- [ ] **Step 4: 运行，确认通过**

Run: `bash tests/lint.sh && bash tests/test_paths.sh && bash tests/test_launch.sh && bash tests/test_migrate.sh && node --test "tests/webui/*.test.js" && (cd src/seto_desc && go test ./...)`
Expected: 全部通过

- [ ] **Step 5: 真机检查 `thermald` 项**

Run:
```
bash tests/device/sync.sh system/Seto_fuckthermal.sh
adb push tests/device/check_paths.sh /data/local/tmp/
su -c 'sh /data/local/tmp/check_paths.sh thermald'
```
Expected: `PASS thermald`

- [ ] **Step 6: 提交**

`feat: 简介改由常驻程序 Seto_desc 刷新, mi_thermald 只在开机/热重载时重启一次`

---

### Task 5: 真机验证与更新日志

**Files:**
- Modify: `SetoSkins.md`（Z3.1 条目）

- [ ] **Step 1: 部署到运行中的模块（不重启）**

先 `python tests/build_local.py Z3.1 3100`。然后：
- 把 `out/` 里编出的 `Seto_desc` 推到 `/data/adb/modules/SetoSkins/system/Seto_desc`，`chmod 755`。不能用 `sync.sh`，它会对文件做 `sed`，会损坏二进制；
- 删除设备上的 `system/Seto_description.sh`；
- 执行 `sh /data/adb/modules/SetoSkins/lib/seto_launch.sh restart /data/adb/modules/SetoSkins`。

- [ ] **Step 2: 自动可测的项目**

在设备上用一段脚本逐项输出 PASS / FAIL：
- **单实例**：连续执行两次 restart，`pgrep -f Seto_desc | wc -l` 等于 1；
- **不 fork**：等 60 秒，期间每秒读一次 `/proc/<pid>/task` 下的线程数和 `/proc/<pid>/stat` 的 `utime+stime`。线程数不增长；60 秒内 CPU 时间增量 < 50 tick。同时在这 60 秒里每秒检查一次 `ps -A -o PPID` 中没有以该 PID 为父进程的进程；
- **简介内容**：
  - 插着线时，`description=` 匹配「已充满 / 未在充电 / 插电放电 / 太烧了 / 充电缓慢 / 充电中」之一；
  - 拔线时匹配「放电中」，等待时间 ≤ 32 秒，期间亮屏；
- **刷新频率**：亮屏、管理器不在前台时，观察 2 分钟，`module.prop` 的 mtime 相邻两次变化至少间隔 28 秒；
- **开关关闭**：把开关改成 `false` 后 restart → 30 秒内简介恢复为 `DefaultDescription`，进程退出；改回 `true` 后再 restart。

- [ ] **Step 3: 需要用户配合的项目（一次性说明，请用户按顺序操作）**

1. 打开 Magisk 的模块页，停留 10 秒。Expected：这段时间 mtime 至少变化 2 次（电流会变）；
2. 熄屏 10 分钟。Expected：这期间 mtime 不变；
3. 拔掉充电器、过 1 分钟再插上。Expected：`mi_thermald` 的 PID 全程不变。

- [ ] **Step 4: 更新 `SetoSkins.md` 的 Z3.1 条目**

在「保留 WebUI」后面加一节「模块简介改为常驻程序刷新」，3–4 行：
- 充电和放电电流都显示，新增「未在充电」「插电放电」两种状态；
- 管理器在前台时每 2 秒刷新，熄屏不刷新；
- 不再每 6 秒重启温控进程，也不再强制改写温控档位。

- [ ] **Step 5: 全量回归并提交**

Run: `bash tests/lint.sh && bash tests/test_paths.sh && bash tests/test_launch.sh && bash tests/test_migrate.sh && node --test "tests/webui/*.test.js" && (cd src/seto_desc && go test ./...)`
Expected: 全部通过

提交：`docs: 更新日志加入 Seto_desc`，然后 push 到 PR 分支。
