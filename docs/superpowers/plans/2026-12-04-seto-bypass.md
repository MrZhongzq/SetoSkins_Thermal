# 闭环旁路 Seto_bypass 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增常驻程序 `Seto_bypass`。电池温度达到阈值、且在电荷泵直充时，按电池电流闭环调节电池目标电流（FCC），让电池不进不出；任何退出路径都恢复 FCC 和节点权限。

**Architecture:** 把 `src/seto_desc` 重组为多程序 Go 工程 `src/seto`：共用的 sysfs 读写放在 `internal/sysfs`，两个程序放在 `cmd/Seto_desc` 和 `cmd/Seto_bypass`。`Seto_bypass` 的核心是一个纯函数状态机 `Controller.Step(Sample) Action`，表驱动单测覆盖。I/O 层（读写节点、状态文件、日志、信号）薄薄一层包在外面，用临时目录模拟 `/sys` 测试。

**Tech Stack:** Go（只用标准库）、Android shell、WebUI（原生 JS + node 测试）、Python 打包脚本、GitHub Actions。

**Spec:** `docs/superpowers/specs/2026-12-04-seto-bypass-design.md`

## Global Constraints

- Go 工程：`src/seto/go.mod`，模块名 `seto`，`go 1.22`，只用标准库
- 构建（在 `src/seto` 下）：`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o <输出> ./cmd/<名字>`，产物为 `system/Seto_desc`、`system/Seto_bypass`（0755），不进仓库
- 配置文件 `<模块根>/旁路充电配置.prop` 新增键：`闭环旁路`（默认 false）、`闭环旁路温度`（默认 41，可带一位小数）、`闭环旁路最低电量`（默认 20）；退出温度 = 进入温度 − 1℃
- 控制常量（µA / mA / 次数 / 秒）：
  - `enterSamples=3`；`cpOnMA=300`（主、副电荷泵电流之和）；`cpOffMA=100`
  - `deadbandUA=150000`；`stepUA=200000`；`initTargetUA=2000000`；`floorUA=1600000`；`floorBumpUA=400000`
  - `cpDropSamples=2`（自适应下限）；`cpGoneExitSamples=3`（退出条件 4）
  - 轮询：旁路中 3s，未旁路 10s，重读配置 30s
- 节点：
  - FCC：`/sys/class/power_supply/battery/constant_charge_current`；档位：`battery/charge_control_limit`
  - 电池：`battery/current_now`、`temp`、`capacity`；插电：`usb/online`、`wireless/online`
  - 充电类型：`/sys/class/qcom-battery/real_type`（必须为 `PD_PPS`）
  - 电荷泵：`qcom-battery/bq2597x_bus_current` + `bq2597x_slave_bus_current`（mA）
  - Scene 旁路标志：`/dev/bypass`（内容为 `1` 表示在工作）
- 电流方向：`current_now × minus > 0` 为充电，`minus` 取自 `<模块根>/system/minus`（沿用 `Seto_desc` 的 `ReadMinus`）
- sysfs 写入：写之前 `chmod 644`（没有 w 位时 root 也打不开写）；退出时恢复原权限
- 状态文件 `/data/adb/SetoSkins/bypass_state`（内容 `fcc0 mode0`，一行，十进制 FCC + 八进制权限），写法与 `module.prop` 相同：唯一名字的临时文件 + fsync + rename
- 旁路标志 `/dev/seto_bypass`（旁路中内容 `1`）；日志 `<模块根>/bypass.log`，超过 256KB 时只保留最后 64KB
- 测试机注意事项见记忆 `test-device-wireless-adb`；尽量不重启
- 提交信息结尾附：
  ```
  Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>
  Claude-Session: https://claude.ai/code/session_0195kFSXT96jXVCDfC9777qb
  ```
- 在 `merge-upstream-z3` 分支（PR #1）上继续

## Review Focus

1. **读回滞后一轮**：刚写入的那一轮不能被判成外部改写，否则 `cap` 会一路降到下限、旁路失效。→ Task 2 `TestStepWriteLagIsNotExternal`
2. **进入前的 FCC 低于 1.6A**（Scene 残留 100mA、温控档位高）：不进入，也不写任何值。→ Task 2 `TestStepNoEnterWhenCapBelowFloor`
3. **SIGTERM 时正好在旁路中**（WebUI 热重载）：先恢复 FCC 和权限再退出。→ Task 3 `TestRunRestoresOnStop`
4. **状态文件残留**（上次被 kill -9）：启动时恢复，即使功能已关闭也要恢复。→ Task 3 `TestRecoverStateEvenWhenDisabled`
5. **温度带小数**：`41.5` 解析成 415；非法值回落 41。→ Task 2 `TestLoadConfig`

---

## 文件结构

| 文件 | 职责 | 任务 |
|---|---|---|
| `src/seto/go.mod` | 模块定义 | 1 |
| `src/seto/internal/sysfs/sysfs.go`（+ 测试） | `Sys`、`Reading`、`ReadMinus`、`ScreenOn`、`ManagerForeground`、`ReadInt`、`ReadString`、`Charger`、`WriteInt`、`Mode`、`Chmod` | 1、3 |
| `src/seto/internal/atomicfile/atomicfile.go`（+ 测试） | `Write(path, data)`：唯一临时名 + fsync + rename（从 `Seto_desc` 的 `WriteDescription` 抽出） | 1 |
| `src/seto/cmd/Seto_desc/*` | 原 `Seto_desc`（简介、调度、`module.prop`） | 1、4 |
| `src/seto/cmd/Seto_bypass/config.go` | `Config`、`LoadConfig` | 2 |
| `src/seto/cmd/Seto_bypass/controller.go` | `Sample`、`Action`、`Controller`、`Step`、`Interval` | 2 |
| `src/seto/cmd/Seto_bypass/state.go`、`log.go`、`main.go` | 状态文件、日志、主循环、信号 | 3 |
| `tests/build_local.py`、`.github/workflows/build.yml`、`tests/lint.sh`、`.gitignore` | 构建 | 1 |
| `SetoSkins/lib/seto_launch.sh`、`tests/test_launch.sh` | 冲突键与冲突程序集合 | 4 |
| `SetoSkins/旁路充电配置.prop` | 模板加三个键 | 4 |
| `SetoSkins/webroot/js/{schema,config}.js`、`index.html`、`tests/webui/*` | 字段、互斥、阻止保存、文案 | 5 |
| `SetoSkins.md` | 更新日志 | 6 |

---

### Task 1: 重组为多程序 Go 工程

**Files:**
- Move: `src/seto_desc/*` → `src/seto/cmd/Seto_desc/`（`go.mod` 改为 `src/seto/go.mod`，模块名 `seto`）
- Create: `src/seto/internal/sysfs/sysfs.go`（把 `Sys`、`Reading`、`ReadMinus`、`ScreenOn`、`ManagerForeground`、`ParseRequester` 和 `sysfs_test.go` 搬过来，改为导出），`src/seto/internal/atomicfile/atomicfile.go`（+ 测试）
- Modify: `tests/build_local.py`、`.github/workflows/build.yml`、`tests/lint.sh`、`.gitignore`

**Interfaces:**
- Produces:
  - `package sysfs`：`type Sys struct{ Root string }`、`type Reading struct{ Capacity, TempDeci int; CurrentUA int64; Plugged bool }`、`func (Sys) Read() Reading`、`func (Sys) ScreenOn() bool`、`func (Sys) ManagerForeground([]string) bool`、`func (Sys) ReadInt(abs string) int64`、`func (Sys) ReadString(abs string) string`（trim 后的内容，读不到为 `""`）、`func ReadMinus(path string) int`、`func ParseRequester(string) string`
  - `package atomicfile`：`func Write(path string, data []byte, perm os.FileMode) error`
  - `cmd/Seto_desc` 的 `WriteDescription` 改为调用 `atomicfile.Write`，行为不变
  - 构建命令对两个 `cmd` 都适用（`Seto_bypass` 在 Task 3 才有 main；本任务的构建脚本按「存在才编译」处理，否则 CI 会失败）

- [ ] **Step 1: 搬移文件并修改 import，`atomicfile` 加测试**：`TestWriteReplacesAtomically`（写入内容正确、目录无残留临时文件、权限为传入值）、`TestWriteConcurrentNeverCorrupt`（沿用 `Seto_desc` 现有的并发测试）
- [ ] **Step 2: 运行，确认失败**：Run `cd src/seto && go test ./...`；Expected：`atomicfile` 未定义
- [ ] **Step 3: 实现 `atomicfile.Write`，`WriteDescription` 改用它**
- [ ] **Step 4: 运行**：Run `cd src/seto && go test ./... && go vet ./... && test -z "$(gofmt -l .)"`；Expected：全部 `ok`
- [ ] **Step 5: 改构建**
  - `build_local.py`：`GO_SRC = src/seto`；遍历 `("Seto_desc", "Seto_bypass")`，`cmd/<名>` 目录存在才编译，产物写进 zip 的 `system/<名>`；`EXCLUDE_REL` 加 `system/Seto_bypass`
  - `build.yml`：`go-version-file: src/seto/go.mod`；`cd src/seto && go vet ./... && go test ./...`，然后对每个存在的 `cmd/*` 编译到 `SetoSkins/system/<名>`
  - `lint.sh`：Go 检查目录改为 `src/seto`
  - `.gitignore`：加 `SetoSkins/system/Seto_bypass`
- [ ] **Step 6: 验证**：Run `bash tests/lint.sh && python tests/build_local.py Z3.1 3100 && python -c "import zipfile;z=zipfile.ZipFile('out/SetoSkins_Thermal_Z3.1.zip');print(z.read('system/Seto_desc')[:4])"`；Expected：`lint OK`、`b'\x7fELF'`
- [ ] **Step 7: 提交**：`refactor: Go 工程重组为 src/seto (internal/sysfs + cmd/Seto_desc), 为 Seto_bypass 做准备`

---

### Task 2: 配置解析与控制器状态机（纯逻辑）

**Files:**
- Create: `src/seto/cmd/Seto_bypass/config.go`、`controller.go`、`config_test.go`、`controller_test.go`

**Interfaces:**
- Produces:
  - `type Config struct{ Enabled bool; EnterDeci int; MinSOC int; LegacyOn bool }`
  - `func LoadConfig(path string) Config`：读 `旁路充电配置.prop`
    - `Enabled`：`闭环旁路` 严格等于 `true`
    - `EnterDeci`：`闭环旁路温度` 解析为 0.1℃，取一位小数（`41`→410、`41.5`→415、`41.55`→415）；空值、非法值、不在 30~60℃ 时用 410
    - `MinSOC`：`闭环旁路最低电量`，1~99 之外或非法时用 20
    - `LegacyOn`：`全局旁路` 或 `分应用旁路` 为 `true`
    - 文件不存在时，返回 `Enabled=false` 及其余默认值
  - `type Sample struct{ Online bool; RealType string; CPMA int64; FCC int64; CCL int; TempDeci int; SOC int; BattUA int64; SceneBypass bool }`（`BattUA` 已按 `minus` 换算，充电为正）
  - `type Action struct{ Write bool; FCC int64; Enter bool; Exit bool; Reason string }`。`Enter` 时 I/O 层负责记录 `fcc0` / 权限、chmod、写状态文件；`Exit` 时 `FCC` 为要恢复的值，I/O 层恢复权限、删除状态文件
  - `func NewController(cfg Config) *Controller`
  - `func (c *Controller) Step(s Sample) Action`
  - `func (c *Controller) Active() bool`
  - `func (c *Controller) Interval() time.Duration`：旁路中 3s，否则 10s
  - `func (c *Controller) SetConfig(cfg Config)`：配置变化时用；在旁路中且变为不可用时，下一次 `Step` 返回 `Exit`

**状态机规则**（实现必须逐条满足；判定用的常量见 Global Constraints）：

- **eligible(s)**：
  - `cfg.Enabled && !cfg.LegacyOn && s.Online && s.RealType == "PD_PPS" && s.CPMA > 300`
  - `&& s.TempDeci >= cfg.EnterDeci && s.SOC >= cfg.MinSOC && !s.SceneBypass`
  - `&&` 本次插电没有被拉黑（`blocked` 在 `!s.Online` 时清除）
- **未旁路**：
  - eligible 连续 3 次 → 若 `s.FCC < floorUA`，日志原因「上限低于直充下限」，不进入、计数清零；
  - 否则进入：`fcc0 = cap = s.FCC`，`floor = floorUA`，`target = clamp(initTargetUA, floor, cap)`，返回 `Action{Enter: true, Write: true, FCC: target}`
- **旁路中**，按顺序检查退出条件，命中即返回 `Exit{FCC: min(fcc0, cap)}`：
  - `!cfg.Enabled || cfg.LegacyOn` → `config`
  - `!s.Online` → `unplugged`
  - `s.RealType != "PD_PPS"` → `not_pps`
  - `s.SOC < cfg.MinSOC` → `low_soc`
  - `s.SceneBypass` → `scene`
  - `s.TempDeci < cfg.EnterDeci - 10` → `cooled`
  - `s.CPMA <= 100` 且 `target == cap`，连续 3 次 → `cp_gone`
- **外部改写**：
  - 跳过「上一轮刚写入」的那一轮；
  - 以下任一命中，就判为外部改写，并令 `cap = min(cap, s.FCC)`：
    - `s.CCL != 上一轮 CCL`
    - `s.FCC != lastWritten` 连续 2 轮
  - 若改写后 `cap < floor` → `Exit{reason: cap_below_floor}`，并拉黑本次插电
- **自适应下限**：
  - 上一轮动作是「调低」，且之后 `s.CPMA <= 100` 连续 2 次 → `floor = target + floorBumpUA`，`target = floor`，返回写入，日志原因 `floor_raised`
  - 若 `floor > cap` → `Exit{reason: floor_over_cap}`，并拉黑本次插电
- **调节**：
  - `s.BattUA > deadbandUA` → `target -= stepUA`
  - `s.BattUA < -deadbandUA` → `target += stepUA`
  - 截断到 `[floor, cap]`；与 `lastWritten` 不同时返回 `Write`

- [ ] **Step 1: 写 `config_test.go`**：`TestLoadConfig`（表驱动：缺文件；缺键；`41.5`→415；`41.55`→415；`abc`→410；`70`→410；`闭环旁路=true ` 带空格→false；`全局旁路=true`→LegacyOn）
- [ ] **Step 2: 写 `controller_test.go`**（用 helper `hot := Sample{Online: true, RealType: "PD_PPS", CPMA: 1500, FCC: 3000000, CCL: 10, TempDeci: 460, SOC: 60}`，各用例在其基础上改字段）：
  - `TestStepEntersAfterThreeEligible`：前两次 `Enter=false`，第 3 次 `Enter=true, Write=true, FCC=2000000`
  - `TestStepNotEligible`：表驱动，每次只破坏一个条件（QC 类型、CP 290mA、温度 409、SOC 19、`SceneBypass`、`LegacyOn`、`Enabled=false`、`Online=false`），连续 5 次都不进入
  - `TestStepNoEnterWhenCapBelowFloor`：`FCC=1500000` → 第 3 次不进入，也不写
  - `TestStepDeadbandAndSteps`：进入后，读回 FCC=2000000；`BattUA` 依次 +100000（不动）、+300000（写 1800000）、−300000（写 2000000）
  - `TestStepClampsToCapAndFloor`：连续放电抬到 `cap=3000000` 为止；连续充电降到 1600000 为止
  - `TestStepWriteLagIsNotExternal`：写入 1800000 后，下一轮读回仍是 2000000、`CCL` 不变 → `cap` 保持 3000000
  - `TestStepExternalRewriteLowersCap`：`CCL` 从 10 变 11，且 `FCC` 读回 2500000 → 之后不会写出大于 2500000 的值；退出时 `FCC=min(fcc0, cap)=2500000`
  - `TestStepAdaptiveFloor`：调低后 `CPMA=50` 连续 2 次 → 写 `target+400000`；之后不会写出低于新下限的值
  - `TestStepFloorOverCapExitsAndBlocks`：`cap=1800000` 时触发自适应下限 → `Exit`，原因 `floor_over_cap`；同一次插电再热也不进入；拔电（`Online=false`）后再插，可以再进入
  - `TestStepExitReasons`：表驱动 `unplugged` / `not_pps` / `low_soc` / `scene` / `cooled`（温度 400 退出、401 不退出）/ `config` / `cp_gone`（`target==cap` 且 CP≤100mA 连续 3 次）
  - `TestStepExitRestoresMinFcc0Cap`
- [ ] **Step 3: 运行，确认失败**：Run `cd src/seto && go test ./cmd/Seto_bypass/`；Expected：编译失败（未定义）
- [ ] **Step 4: 实现**
- [ ] **Step 5: 运行**：Run `cd src/seto && go test ./... && go vet ./...`；Expected：`ok`
- [ ] **Step 6: 提交**：`feat(seto_bypass): 配置解析与闭环控制状态机`

---

### Task 3: I/O 层：节点读写、状态文件、日志、主循环

**Files:**
- Modify: `src/seto/internal/sysfs/sysfs.go`（+ 测试）
- Create: `src/seto/cmd/Seto_bypass/state.go`、`log.go`、`main.go`、`run.go`、`io_test.go`

**Interfaces:**
- Consumes: Task 2 的 `Config`、`LoadConfig`、`Sample`、`Action`、`Controller`；Task 1 的 `sysfs.Sys`、`atomicfile.Write`、`sysfs.ReadMinus`
- Produces:
  - `type ChargerRaw struct{ Online bool; RealType string; CPMA, FCC int64; CCL, TempDeci, SOC int; CurrentUA int64; SceneBypass bool }`、`func (Sys) ReadCharger() ChargerRaw`（`sysfs` 只给原始读数，不依赖 `cmd` 包）；`cmd/Seto_bypass` 的 `toSample(raw ChargerRaw, minus int) Sample` 负责把 `CurrentUA` 换算成「充电为正」的 `BattUA`
  - `func (Sys) Mode(abs string) (os.FileMode, error)`、`func (Sys) Chmod(abs string, m os.FileMode) error`、`func (Sys) WriteInt(abs string, v int64) error`（先 `Chmod 0644` 再写，不负责还原）
  - `type State struct{ FCC0 int64; Mode os.FileMode }`、`func SaveState(path string, st State) error`（经 `atomicfile`）、`func LoadState(path string) (State, bool)`（格式错误视为没有）
  - `func Recover(sys sysfs.Sys, statePath string, logf func(string))`：状态文件存在时，写回 `FCC0`、恢复 `Mode`、删除状态文件
  - `func AppendLog(path, line string)`：超过 256KB 时先截断成最后 64KB（从完整行开始）再追加
  - `type Runner struct{ Sys sysfs.Sys; Root, StatePath, FlagPath, LogPath, CfgPath string; Minus int; Now func() time.Time; Sleep func(time.Duration) }`
  - `func (r *Runner) Run(stop <-chan struct{}) error`：
    1. `Recover`；
    2. `LoadConfig`，不可用就返回；
    3. 循环：`ReadCharger` → `Step` → 执行 `Action`；每 30s 重读配置并 `SetConfig`；`stop` 关闭时若在旁路中先执行退出恢复再返回
  - 执行 `Enter`：记录 `Mode(FCC节点)` → `SaveState{FCC0: 当前FCC, Mode}` → 写 `FlagPath`=`1` → 写 FCC → 日志
  - 执行 `Exit`：写 FCC → `Chmod(原Mode)` → 删除状态文件与 `FlagPath` → 日志（含原因）
  - `main()`：模块根取 `filepath.Dir(filepath.Dir(os.Executable()))`；`StatePath=/data/adb/SetoSkins/bypass_state`；`FlagPath=/dev/seto_bypass`；`LogPath=<根>/bypass.log`；`CfgPath=<根>/旁路充电配置.prop`；`signal.Notify(SIGTERM, SIGINT)` 关闭 `stop`；`runtime.GOMAXPROCS(1)`

- [ ] **Step 1: 写 `io_test.go`**（临时目录模拟 `Root`，所有绝对路径都加 `Root` 前缀；`Sleep` 注入为空函数，用计数控制循环轮数）：
  - `TestReadCharger`：各节点为假文件 → 原始读数正确；`/dev/bypass` 不存在 → `SceneBypass=false`；内容 `1` → true
  - `TestWriteIntChmodsReadOnlyNode`：节点设为 0444 → `WriteInt` 成功，之后权限为 0644
  - `TestSaveLoadState`、`TestLoadStateCorrupt`（内容 `abc`→不存在）
  - `TestRecoverStateEvenWhenDisabled`：状态文件 `100000 444`、配置关闭 → `Run` 返回后 FCC 节点为 `100000`、权限 0444、状态文件被删除
  - `TestRunEntersAndExitsOnCool`：假节点为「热 + PPS + CP 1500」，跑 3 轮后 FCC 被写成 2000000、状态文件和标志存在；把温度改成 400 再跑 1 轮 → FCC 恢复为 3000000、权限恢复为 0444、状态文件和标志都被删除、日志里有 `cooled`
  - `TestRunRestoresOnStop`：进入旁路后关闭 `stop` → 返回前已恢复（同上断言，日志原因 `stop`）
  - `TestAppendLogTruncates`：写入超过 256KB → 文件 ≤ 64KB + 一行，且以完整行开头
- [ ] **Step 2: 运行，确认失败**：Run `cd src/seto && go test ./...`；Expected：编译失败
- [ ] **Step 3: 实现**
- [ ] **Step 4: 运行并交叉编译**：Run `cd src/seto && go test ./... && go vet ./... && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o ../../out/Seto_bypass ./cmd/Seto_bypass && file ../../out/Seto_bypass`；Expected：`ok`；`ELF 64-bit LSB executable, ARM aarch64, ... statically linked`
- [ ] **Step 5: 提交**：`feat(seto_bypass): 节点读写、状态文件异常恢复、日志与主循环`

---

### Task 4: 模块侧接入（启动冲突规则、模板、简介显示）

**Files:**
- Modify: `SetoSkins/lib/seto_launch.sh`、`tests/test_launch.sh`、`SetoSkins/旁路充电配置.prop`、`src/seto/cmd/Seto_desc/desc.go`（+ 测试）、`src/seto/cmd/Seto_desc/main.go`

**Interfaces:**
- Consumes: Task 3 写的 `/dev/seto_bypass`
- Produces:
  - `seto_conflict_count` 的旁路键为 `全局旁路 分应用旁路 闭环旁路`；`SETO_CONFLICT_BINS` 末尾加 `Seto_bypass`
  - `Seto_desc` 的 `Describe(r Reading, minus int, bypass bool) string`：在「未插电」之后插入规则：`r.Plugged && bypass` → `[ 🔁闭环旁路中 电量%d%% 温度%d℃ 电池电流%dmA ] Seto Thermal`（电流取绝对值）
  - `Seto_desc` 每次刷新时读 `/dev/seto_bypass`，内容为 `1` 才算 `true`

- [ ] **Step 1: 写测试**
  - `test_launch.sh`：
    - `test_conflict_count_counts_closed_loop_bypass`：`闭环旁路=true` 加 `充电调速=true` → 2；
    - `test_launch_conflict_skips` 断言 `Seto_bypass` 也被跳过；
    - 桩二进制列表加上 `Seto_bypass`；
    - `test_stop_all_kills_seto_processes` 断言整行包含 `pkill -f Seto_bypass`。
  - `desc_test.go` 增加用例：
    - `bypass_row`：`Reading{58, 460, -120000, true}`、`bypass=true` → `[ 🔁闭环旁路中 电量58% 温度46℃ 电池电流120mA ] Seto Thermal`；
    - `bypass_unplugged`：`Plugged=false` 且 `bypass=true` → 仍显示「放电中」。
  - 原有用例改成传 `bypass=false`。
- [ ] **Step 2: 运行，确认失败**：Run `bash tests/test_launch.sh; cd src/seto && go test ./cmd/Seto_desc/`；Expected：相关用例 FAIL / 编译失败
- [ ] **Step 3: 实现**
  - 模板 `旁路充电配置.prop` 末尾追加：
    ```
    #————————————
    #闭环旁路: 电池温度达到「闭环旁路温度」且在电荷泵直充 (PPS) 时, 让充电器直接给手机供电, 电池不进不出
    #降到「闭环旁路温度」-1 度以下退出。与上面的全局旁路 / 分应用旁路互斥, 只能开一个
    闭环旁路=false
    闭环旁路温度=41
    闭环旁路最低电量=20
    ```
- [ ] **Step 4: 运行**：Run `bash tests/lint.sh && bash tests/test_launch.sh && bash tests/test_paths.sh && bash tests/test_migrate.sh && (cd src/seto && go test ./...)`；Expected：全部通过
- [ ] **Step 5: 提交**：`feat: 闭环旁路接入启动冲突规则与简介显示, 模板加配置键`

---

### Task 5: WebUI

**Files:**
- Modify: `SetoSkins/webroot/js/schema.js`、`SetoSkins/webroot/js/config.js`、`SetoSkins/webroot/index.html`、`tests/webui/validate.test.js`、`tests/webui/sidefiles.test.js`

**Interfaces:**
- Produces:
  - `SIDE_FILES` 里 `bypass` 的 `fields` 追加：`{key:"闭环旁路",type:"toggle"}`、`{key:"闭环旁路温度",type:"number"}`、`{key:"闭环旁路最低电量",type:"number"}`
  - `config.js`：
    - `BYPASS_KEYS` 加 `"闭环旁路"`；
    - `validateConfig` 新增 `{level:"block", code:"bypass_mode_conflict", keys:[...]}`：`bypass.闭环旁路` 为 true，且 `全局旁路` / `分应用旁路` 任一为 true 时触发；
    - 新增 `function bypassLocks(bypass) -> string[]`：返回应禁用的开关键名。`闭环旁路` 开着时返回 `["全局旁路","分应用旁路"]`；后两者任一开着时返回 `["闭环旁路"]`；都没开时返回 `[]`
  - `index.html`：
    - `confirmConflicts` 遇到任一 `block` 级别时隐藏「仍然保存」按钮；
    - `renderSideKv` 渲染开关时，按 `bypassLocks(st.values)` 设置 `disabled`，开关变化后重新渲染这一节；
    - 打开 `闭环旁路` 时 toast 提示「请在 Scene 等工具里关闭旁路」；
    - 补齐四种语言的文案：`bypass.闭环旁路` / `.tip`、`bypass.闭环旁路温度` / `.tip`、`bypass.闭环旁路最低电量`、`conflict.bypass_mode_conflict`、`side.bypass_scene_hint`

- [ ] **Step 1: 写测试**
  - `validate.test.js`：
    - `bypass_mode_conflict blocks save`：`validateConfig({}, {闭环旁路:"true", 全局旁路:"true"})` 含 `{level:"block", code:"bypass_mode_conflict"}`；
    - `closed-loop bypass counts as charge control`：`{充电调速:"true"}` 加 `{闭环旁路:"true"}` → 含 `charge_conflict`；
    - `bypassLocks`：三种情况的表；
    - `conflict messages exist` 的键表加上 `conflict.bypass_mode_conflict`。
  - `sidefiles.test.js`：`bypass kv fields match upstream 旁路充电配置.prop` 会因模板新增键自动覆盖到；`side file labels exist` 自动覆盖新字段。
- [ ] **Step 2: 运行，确认失败**：Run `node --test "tests/webui/*.test.js"`；Expected：新增用例 FAIL
- [ ] **Step 3: 实现**
- [ ] **Step 4: 运行**：Run `bash tests/lint.sh && node --test "tests/webui/*.test.js"`；Expected：全部通过
- [ ] **Step 5: 浏览器冒烟**（`node tests/webui/bridge.js` + 浏览器打开 `http://127.0.0.1:8765/`，设备只读，不保存）：
  - 打开 `闭环旁路` → `全局旁路` / `分应用旁路` 变灰；
  - 先用 JS 把两边都设成 true，再调用 `saveAndApply` → 对话框出现，且没有「仍然保存」按钮；点「返回修改」后设备上的文件不变。
- [ ] **Step 6: 提交**：`feat(webui): 闭环旁路开关与参数, 与原有旁路互斥并阻止同时开启`

---

### Task 6: 真机验证与更新日志

**Files:**
- Modify: `SetoSkins.md`
- Create: `tests/device/monitor_bypass.sh`（每 2 秒记录：时间、`Seto_bypass` 的 pid、FCC 及权限、`CCL`、电池电流、两个电荷泵电流、`usb/voltage_now`、温度、电量、`/dev/seto_bypass`、`/dev/bypass`，以及 `SetoCharge` / `Seto_temp_threshold` / `SetoStop` / `SetoSpecificApp` / `SetoSpecificCurrent` 是否在运行）

- [ ] **Step 1: 部署（不重启）**
  - 编译出两个二进制，推到 `<模块根>/system/` 并 `chmod 755`；
  - 推送 `lib/seto_launch.sh`、`旁路充电配置.prop`（用 `sync.sh` 推送脚本，二进制不能用它）；
  - 在设备配置里设 `闭环旁路=true`、`闭环旁路温度=41`，`全局旁路`、`分应用旁路` 保持 false；
  - 执行 `seto_launch.sh restart`。
- [ ] **Step 2: 自动可测的项目**
  - 恰好一个 `Seto_bypass` 实例，连续两次 restart 后仍是一个；
  - 只开闭环旁路时，五个闭源充电程序都不常驻；
  - `kill -9 Seto_bypass`，手工放一个状态文件 `1234567 444`，再启动 → FCC 被写成 1234567、权限 444、状态文件消失。**做之前先读出 FCC 原值和权限，做完写回原值。**
- [ ] **Step 3: 需要用户配合的项目（一次性说明）**
  1. 确认 Scene 的旁路已关。插小米 120W，打原神直到电池 ≥ 41℃，再继续玩 5 分钟；
  2. 拔掉充电器。

  Expected：
  - 日志有 `enter`；
  - 旁路期间电池电流在 ±150mA 内的样本占比 ≥ 80%；
  - 电荷泵电流一直 > 0，`usb/voltage_now` 没有跳到 9V（没有掉进降压）；
  - 简介显示「🔁闭环旁路中」；
  - 拔线后日志有 `unplugged`，FCC 回到 `min(fcc0, cap)`，权限回到原值，标志文件消失。
- [ ] **Step 4: 用 QC 或普通 PD 充电器插 1 分钟（可选，用户方便时做）**：不进入旁路
- [ ] **Step 5: 更新 `SetoSkins.md` 的 Z3.1 条目**，加一节「闭环旁路」，3~4 行
- [ ] **Step 6: 全量回归并提交**：Run `bash tests/lint.sh && bash tests/test_paths.sh && bash tests/test_launch.sh && bash tests/test_migrate.sh && node --test "tests/webui/*.test.js" && (cd src/seto && go test ./...)`；Expected：全部通过。提交 `docs: 更新日志加入闭环旁路`，推送到 PR 分支
