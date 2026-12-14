# 闭环旁路按名单触发 + 应用勾选列表 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 闭环旁路只在 `旁路充电名单.prop` 里的应用处于手机前台或正在投屏时才进入。WebUI 把两个包名名单从手填文本框改成可勾选的应用列表。

**Architecture:**
- **Go 守护进程 `Seto_bypass`**：新增「名单命中」检测，有两个来源：
  - top-app cgroup：查进程名；
  - `dumpsys display`：查 `state ON` 的虚拟屏的 owner。

  检测结果作为 `Sample.AppHit` 传给无 I/O 的控制器，由控制器决定进入、宽限和退出。
- **`seto_toast.dex`**：新增入口 `seto.Apps`，输出应用清单和图标。
- **WebUI**：新增纯函数模块 `apppicker.js`，以及 index.html 里的全屏选择页。

**Tech Stack:** Go 1.x（`src/seto`，静态 arm64），Java 8 + d8（`src/toast`），原生 JS WebUI（node:test 测试）。

**Spec:** `docs/superpowers/specs/2026-12-04-bypass-app-scene-design.md`

## Global Constraints

- 名单文件格式不变：每行一个包名，`#` 开头为注释。闭源的 `SetoCharge` 和 `Seto_fuckthermal.sh` 照旧读取。
- 名单为空时，闭环旁路永不进入。
- 离开场景的宽限时间为 30 秒；`left_scene` 不设置「本次插电不再进入」。
- 只有 `state ON` 的虚拟屏算命中；同一包名下残留的 OFF 条目不算。
- dumpsys 只在其他进入条件都满足时调用；旁路中最多每 10 秒调用一次。
- 控制器（`controller.go`）不做任何 I/O。场景字段名不要带 `Scene`，避免和现有的 `SceneBypass` 混淆。
- Toast 文案：`已退出闭环旁路：已离开名单应用`。
- 日志：`enter` 行追加 ` hit=top:<包>` 或 ` hit=vd:<包>`；`left_scene` 行追加最后一次命中的来源；名单为空时记 `list_empty`，同一状态不重复记。
- 「框架应用」的唯一过滤条件是 `FLAG_HAS_CODE` 为假。
- 不要写 `pd_verifed`、`constant_power`、`referance_power`、`cp_mode`。不要对 scene-daemon 用 strace。真机上改 sysfs 前要先征得用户同意，事后恢复原值。
- WebUI 文案：zh-CN 和 en 必须有；其他语言靠 `t()` 回落到 en。
- Go 代码必须通过 `go vet` 和 `gofmt`（`tests/lint.sh` 会检查）。

## Review Focus

1. **dumpsys 失败或输出格式变化**（命令不存在、超时、权限、输出为空）：应视为「虚拟屏未命中」，不能崩溃，也不能当成命中。→ Task 1 `TestDetectorDumpsysError`
2. **名单里有空行、CRLF、重复、行尾空格、注释**：解析结果要干净，否则会出现永不命中的包。→ Task 1 `TestLoadPkgList`
3. **旁路中名单被改成空，或改掉了正在命中的包**：30 秒宽限后应以 `left_scene` 退出，FCC 恢复。→ Task 3 `TestRunListEmptiedWhileActive`
4. **前缀相近的包**（勾了 `com.baidu.BaiduMap`，前台是 `com.baidu.BaiduMapX`，或者进程名是 `com.baidu.BaiduMap:remote`）：前者不能命中，后者要命中。→ Task 1 `TestTopAppPackage`
5. **保存时名单原文件头的注释和列表里没显示的包**：保存后都必须还在。→ Task 5 `pickerSave keeps hidden packages and header`

---

### Task 1: 名单命中检测（top-app + 虚拟屏）

**Files:**
- Modify: `src/seto/internal/sysfs/sysfs.go:73-95`（`ManagerForeground` 改为基于新函数）
- Test: `src/seto/internal/sysfs/sysfs_test.go`
- Create: `src/seto/cmd/Seto_bypass/apphit.go`
- Create: `src/seto/cmd/Seto_bypass/apphit_test.go`
- Create: `src/seto/cmd/Seto_bypass/testdata/dumpsys_display_aa.txt`

**Interfaces:**
- Produces:
  - `func (s sysfs.Sys) TopAppPackage(pkgs []string) string`：返回第一个命中的名单包名，没有命中返回 `""`。`ManagerForeground(pkgs)` 改为 `TopAppPackage(pkgs) != ""`。
  - `func ParseVirtualDisplayOwners(out string) map[string]bool`：返回 `state ON` 的虚拟屏 owner 包名集合。
  - `func LoadPkgList(path string) []string`：文件不存在时返回 nil。
  - `type AppDetector struct { Sys sysfs.Sys; Dumpsys func() (string, error); Now func() time.Time; last time.Time; owners map[string]bool }`
  - `func (d *AppDetector) Hit(pkgs []string, throttle bool) string`：返回 `"top:<包>"`、`"vd:<包>"` 或 `""`。先查 top-app，命中就直接返回，不调用 dumpsys。`throttle` 为 true 时，距上次 dumpsys 不足 `vdThrottle` 就沿用缓存的 owners。`pkgs` 为空时直接返回 `""`。
  - `const vdThrottle = 10 * time.Second`

- [ ] **Step 1: 建 fixture `testdata/dumpsys_display_aa.txt`**

  内容取自 2026-12-04 的真机输出，节选后保留原格式（每条 `DisplayDeviceInfo{...}` 占一行，前面两个空格），至少包含：
  - 一条非 virtual 的内置屏（`uniqueId="local:..."`，`state ON`）；
  - 以下 virtual 条目：

  ```
  gearhead  CarVirtualDeviceActivityVD  state ON
  gearhead  TemplateCarFragment         state OFF
  org.eu.zzqhmbb.nznavi  CarAppService  state OFF
  org.eu.zzqhmbb.nznavi  navi-car       state ON
  com.baidu.BaiduMap     screen-mirror  state OFF
  ```

  实际行的形式如下（只改名称、包名、id 和 state）：
  ```
    DisplayDeviceInfo{"navi-car": uniqueId="virtual:org.eu.zzqhmbb.nznavi,10608,navi-car,9", 1190 x 700, modeId 15, renderFrameRate 60.0, type VIRTUAL, state ON, committedState UNKNOWN, owner org.eu.zzqhmbb.nznavi (uid 10608), FLAG_PRIVATE}
  ```
  其中 gearhead 写全称 `com.google.android.projection.gearhead`。

- [ ] **Step 2: 写失败测试**

  `apphit_test.go`：
  - `TestParseVirtualDisplayOwners`：读 fixture，结果恰好等于 `{"com.google.android.projection.gearhead": true, "org.eu.zzqhmbb.nznavi": true}`。`com.baidu.BaiduMap` 只有 OFF 条目，不在集合里。内置屏不算。空字符串输入返回空 map。
  - `TestLoadPkgList`：文件内容为 `"#填包名\r\ncom.a.b \n\ncom.a.b\ncom.c.d\r\n"`，结果为 `[]string{"com.a.b","com.c.d"}`；文件不存在时返回 nil。
  - `TestDetectorTopFirst`：假 sysfs 的 top-app 里有 `com.miHoYo.Yuanshen`，`Hit([]string{"com.miHoYo.Yuanshen"}, false)` 返回 `"top:com.miHoYo.Yuanshen"`，且 Dumpsys 的调用计数为 0。
  - `TestDetectorVirtualDisplay`：top-app 没有命中，Dumpsys 返回 fixture，`Hit([]string{"org.eu.zzqhmbb.nznavi"}, false)` 返回 `"vd:org.eu.zzqhmbb.nznavi"`；`Hit([]string{"com.baidu.BaiduMap"}, false)` 返回 `""`。
  - `TestDetectorThrottle`：`throttle=true` 时连续两次调用，Now 只前进 5 秒，Dumpsys 只被调用 1 次；Now 再前进 6 秒后第三次调用，计数变为 2。`throttle=false` 每次都调用。
  - `TestDetectorDumpsysError`：Dumpsys 返回 `("", errors.New("x"))`，`Hit` 返回 `""`，不 panic。
  - `TestDetectorEmptyList`：`Hit(nil, false)` 返回 `""`，Dumpsys 计数为 0。

  `sysfs_test.go`：
  - `TestTopAppPackage`：在 `Root` 下建 `dev/cpuset/top-app/cgroup.procs`，内容为 `"11\n12\n13\n"`；`proc/11/cmdline` 为 `"com.baidu.BaiduMapX\x00"`，`proc/12/cmdline` 为 `"com.baidu.BaiduMap:remote\x00"`，pid 13 的 cmdline 不存在。
    - `TopAppPackage([]string{"com.baidu.BaiduMap"})` 返回 `"com.baidu.BaiduMap"`（由 pid 12 命中）。
    - 只留 pid 11 时返回 `""`。
    - 原有的 `ManagerForeground` 测试保持通过。

- [ ] **Step 3: 跑测试确认失败**

  Run: `cd src/seto && go test ./internal/sysfs/ ./cmd/Seto_bypass/ -run 'TopAppPackage|ParseVirtual|LoadPkgList|Detector' -v`
  Expected: 编译失败，提示 `undefined: TopAppPackage / ParseVirtualDisplayOwners / LoadPkgList / AppDetector`。

- [ ] **Step 4: 实现**

  - `ParseVirtualDisplayOwners`：按行扫描，只处理含 `uniqueId="virtual:` 的行。owner 取 `virtual:` 之后、第一个 `,` 之前的部分；`state` 取同一行中 `, state ` 后面的单词，等于 `ON` 才计入。
  - `LoadPkgList` 的规则与 WebUI 的 `parsePkgList` 一致：去掉 `\r`，trim，跳过空行和 `#` 开头的行，去重保序。

- [ ] **Step 5: 跑测试确认通过，然后跑 lint**

  Run: `cd src/seto && go test ./... && cd ../.. && sh tests/lint.sh`
  Expected: 全部 PASS，lint 无 FAIL。

- [ ] **Step 6: Commit**

  ```bash
  git add src/seto/internal/sysfs src/seto/cmd/Seto_bypass/apphit.go src/seto/cmd/Seto_bypass/apphit_test.go src/seto/cmd/Seto_bypass/testdata
  git commit -m "feat(seto_bypass): 名单命中检测 (top-app + 投屏虚拟屏)"
  ```

---

### Task 2: 控制器按名单进入，离开场景宽限 30 秒后退出

**Files:**
- Modify: `src/seto/cmd/Seto_bypass/controller.go`
- Modify: `src/seto/cmd/Seto_bypass/toast.go`（新增 `left_scene` 文案）
- Test: `src/seto/cmd/Seto_bypass/controller_test.go`、`toast_test.go`

**Interfaces:**
- Consumes: 无（`AppHit` 的取值格式见 Task 1：`"top:<包>"`、`"vd:<包>"` 或 `""`）。
- Produces:
  - `Sample.AppHit string`。
  - `Action.Hit string`：在 `Enter` 和 `left_scene` 时填写。
  - `func (c *Controller) NeedsApp(s Sample) bool`：旁路中恒为 true；未旁路时，「除名单外的其余进入条件」都满足才为 true（复用 `eligible` 拆出来的 `baseEligible`）。
  - `const leaveGraceRounds = 10`（`30s / activeInterval`）。
  - 退出原因 `"left_scene"`。

- [ ] **Step 1: 改测试辅助函数并写失败测试**

  - `hot()` 增加 `AppHit: "top:com.miHoYo.Yuanshen"`，这样所有现有测试默认都在场景里。
  - 新测试：
    - `TestStepNoEnterWithoutAppHit`：连续 5 次喂入 `AppHit=""` 的 hot，不进入，也不写 FCC。
    - `TestEnterCarriesHit`：`enter(t)` 返回的进入 Action 中 `Hit == "top:com.miHoYo.Yuanshen"`。为此 `enter` 辅助函数要把最后一个 Action 也返回，或者单独写一个测试。
    - `TestNeedsApp`：未旁路时，`hot()` 去掉 AppHit 后 `NeedsApp` 为 true；`TempDeci=399` 时为 false；`Online=false` 时为 false。旁路中即使温度不够也为 true。
    - `TestLeftSceneAfterGrace`：进入后，以 `settled(2000000, 0)` 且 `AppHit=""` 连续喂入：
      - 前 9 次没有 Exit；
      - 第 10 次 `Exit && Reason=="left_scene" && Hit=="top:com.miHoYo.Yuanshen" && FCC==3000000`。
    - `TestLeftSceneGraceResets`：进入后，无命中 9 次，命中 1 次，再无命中 9 次，全程没有 Exit。
    - `TestReenterAfterLeftScene`：`left_scene` 之后再连续喂 3 次 hot（有命中），重新 `Enter`。
  - `toast_test.go` 的 `TestToastText` 增加一条：`{Action{Exit: true, Reason: "left_scene"}, "已离开名单应用"}`。

- [ ] **Step 2: 跑测试确认失败**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -run 'AppHit|Hit|NeedsApp|LeftScene|Reenter|ToastText' -v`
  Expected: 编译失败（`AppHit` / `NeedsApp` 未定义）。

- [ ] **Step 3: 实现**

  - `eligible(s)` 改为 `baseEligible(s) && s.AppHit != ""`。
  - 进入时 `Action.Hit = s.AppHit`。
  - `stepActive`：
    - 在现有的 `switch` 退出条件之后、电荷泵检查之前，维护 `c.appMiss`（有命中时清零并记录 `c.lastHit = s.AppHit`，没有命中时加 1）；
    - `c.appMiss >= leaveGraceRounds` 时，执行 `exit("left_scene", false)`，并带上 `Hit: c.lastHit`；
    - 进入时把 `appMiss` 清零。
  - `toastText` 的 `switch` 增加 `case "left_scene": return "已退出闭环旁路：已离开名单应用"`。

- [ ] **Step 4: 跑全部测试确认通过**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -v 2>&1 | tail -5`
  Expected: `ok`，原有 38 个测试和新增测试全部 PASS。

- [ ] **Step 5: Commit**

  ```bash
  git add src/seto/cmd/Seto_bypass/controller.go src/seto/cmd/Seto_bypass/controller_test.go src/seto/cmd/Seto_bypass/toast.go src/seto/cmd/Seto_bypass/toast_test.go
  git commit -m "feat(seto_bypass): 只在名单应用命中时进入, 离开 30 秒后退出"
  ```

---

### Task 3: Runner 接入名单与检测器

**Files:**
- Modify: `src/seto/cmd/Seto_bypass/run.go`
- Modify: `src/seto/cmd/Seto_bypass/main.go`
- Modify: `src/seto/cmd/Seto_bypass/io_test.go`（`fakeDevice` 增加名单、top-app 和 dumpsys 的设置）
- Modify: `SetoSkins/旁路充电配置.prop`（闭环旁路的注释补一句）

**Interfaces:**
- Consumes: Task 1 的 `LoadPkgList`、`AppDetector.Hit`；Task 2 的 `Sample.AppHit`、`Controller.NeedsApp`、`Action.Hit`。
- Produces:
  - `Runner.ListPath string`（`<模块根>/旁路充电名单.prop`）。
  - `Runner.Dumpsys func() (string, error)`：为 nil 时视为没有虚拟屏。

- [ ] **Step 1: 扩展 fakeDevice 并写失败测试**

  `fakeDevice` 的改动：
  - 新增 `list()`，返回 `f.dir/旁路充电名单.prop`；
  - `newFake` 默认写入名单 `"com.miHoYo.Yuanshen\n"`，并把这个包放进 top-app：`dev/cpuset/top-app/cgroup.procs` 为 `100`，`proc/100/cmdline` 为 `com.miHoYo.Yuanshen\x00`；
  - 新增 `dumpsys string` 字段，`run()` 注入 `Dumpsys: func() (string, error) { return f.dumpsys, nil }` 和 `ListPath: f.list()`。

  新测试：
  - `TestRunNoEnterWhenNotInTopApp`：清空 top-app，跑 6 轮，FCC 保持 3000000，日志不含 `enter`。
  - `TestRunEnterLogsHit`：默认场景下跑 4 轮，日志的 `enter` 行包含 `hit=top:com.miHoYo.Yuanshen`。
  - `TestRunEnterViaVirtualDisplay`：清空 top-app，名单写 `org.eu.zzqhmbb.nznavi`，`f.dumpsys` 设为 Task 1 的 fixture 内容，跑 4 轮后进入，日志含 `hit=vd:org.eu.zzqhmbb.nznavi`。
  - `TestRunListEmptyLogsOnce`：名单文件只有 `#填包名`，跑 6 轮，不进入，日志中 `list_empty` 恰好出现 1 次。
  - `TestRunListEmptiedWhileActive`：进入后在 hook 里把名单改成空，并清空 top-app。由于名单每 30 秒才重读一次（`cfgRecheck`），测试的 Now 要能推进；若现有 fake 用的是真实 `time.Now`，就为它增加可控时钟。验证最终退出原因为 `left_scene`、FCC 恢复为 3000000、状态文件被删除。
  - 现有的 `TestRunNotifiesOnEnterAndExit` 等测试，在默认名单和 top-app 设置下保持通过。

- [ ] **Step 2: 跑测试确认失败**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -run 'Run' -v`
  Expected: 编译失败（`ListPath` / `Dumpsys` 字段未定义）。

- [ ] **Step 3: 实现**

  Run 中：
  - 启动时和每次 `cfgRecheck` 时，执行 `apps = LoadPkgList(r.ListPath)`；
  - 维护 `emptyLogged bool`：`cfg.Enabled && !cfg.LegacyOn && len(apps)==0` 且尚未记过时，记 `list_empty`；名单非空时把它复位；
  - 每轮采样后，若 `ctrl.NeedsApp(s)`，则 `s.AppHit = det.Hit(apps, ctrl.Active())`。

  `apply` 的日志行：`a.Hit != ""` 时在末尾追加 ` hit=<a.Hit>`。

  `main.go`：
  - `ListPath: filepath.Join(root, "旁路充电名单.prop")`；
  - `Dumpsys`：执行 `/system/bin/dumpsys display` 并返回 stdout，超时 5 秒（`exec.CommandContext`）。

  `旁路充电配置.prop` 闭环旁路注释的第一行之后，加一行：
  `#只在「旁路充电名单」里的应用前台运行或投屏 (如 Android Auto、CarWith 下的地图) 时进入; 名单为空不会进入`

- [ ] **Step 4: 跑全部 Go 测试和 lint**

  Run: `cd src/seto && go test ./... && cd ../.. && sh tests/lint.sh && sh tests/test_paths.sh`
  Expected: 全部 PASS。

- [ ] **Step 5: Commit**

  ```bash
  git add src/seto/cmd/Seto_bypass SetoSkins/旁路充电配置.prop
  git commit -m "feat(seto_bypass): 读取旁路充电名单, 日志记录命中来源"
  ```

---

### Task 4: dex 新增 `seto.Apps`（应用清单与图标）

**Files:**
- Create: `src/toast/seto/Apps.java`
- 检查: `tests/build_local.py:76` 和 `.github/workflows/build.yml` 的 dex 步骤，确认会编译 `src/toast` 下的全部 `*.java`（build_local 用的是 `rglob("*.java")`）；CI 若只列了 `Toast.java`，要改成通配。

**Interfaces:**
- Produces（命令行协议，供 Task 5 和 Task 6 使用）：
  - `app_process /system/bin seto.Apps list`：stdout 每行一个应用，字段用 TAB 分隔：
    ```
    <pkg>\t<label>\t<system:0|1>\t<lastUpdateTime 毫秒>
    ```
    - label 中的 `\t`、`\r`、`\n` 替换为空格；
    - 跳过 `(flags & FLAG_HAS_CODE) == 0` 的包；
    - `system` 为 `FLAG_SYSTEM` 或 `FLAG_UPDATED_SYSTEM_APP`；
    - 退出码为 0。
  - `app_process /system/bin seto.Apps icons <缓存目录> <pkg>...`：对每个包：
    - 若 `<缓存目录>/<pkg>.png` 存在，且其 `lastModified()` 等于该包的 `lastUpdateTime`，直接读取；
    - 否则把图标绘制成 96×96 的 PNG 写入，并 `setLastModified(lastUpdateTime)`；
    - 然后输出一行 `<pkg>\t<base64 PNG，无换行>`；
    - 包不存在或绘制失败时输出 `<pkg>\t`（值为空）。
  - Context 的获取方式与 `Toast.java` 相同（反射调用 `ActivityThread.systemMain().getSystemContext()`），并在 `Looper.prepareMainLooper()` 之后获取。

- [ ] **Step 1: 实现 `Apps.java`**

  - 用 `getInstalledApplications(0)` 列出应用，用 `loadLabel(pm)` 取应用名，用 `pm.getPackageInfo(pkg, 0).lastUpdateTime` 取更新时间。
  - 图标用 `loadIcon(pm)`，`setBounds(0, 0, 96, 96)` 后绘制到 `ARGB_8888` 的 Bitmap，再 `compress(PNG, 100, …)`。
  - 用 `android.util.Base64.NO_WRAP` 编码。
  - 缓存目录不存在时 `mkdirs()`。

- [ ] **Step 2: 本机编译 dex**

  Run: `python tests/build_local.py`
  Expected: 不出现 `warning: 没有 Android SDK`，也不出现 `error: d8 失败`；生成的 zip 里有 `system/etc/seto/seto_toast.dex`。

- [ ] **Step 3: 真机验证（先读写模块，不改 sysfs）**

  把新 dex 推到手机的 `/data/local/tmp/seto_toast.dex`，执行：

  ```sh
  su -c 'CLASSPATH=/data/local/tmp/seto_toast.dex app_process /system/bin seto.Apps list' | head
  su -c 'CLASSPATH=/data/local/tmp/seto_toast.dex app_process /system/bin seto.Apps list' | wc -l
  su -c 'CLASSPATH=/data/local/tmp/seto_toast.dex app_process /system/bin seto.Apps icons /data/adb/SetoSkins/icons com.miHoYo.Yuanshen com.not.exist' | cut -c1-80
  ```

  Expected：
  - `list` 有输出，行数明显少于 `pm list packages | wc -l`（当时为 738），说明 overlay 已被过滤；
  - 能看到 `com.miui.carlink` 和 `com.google.android.projection.gearhead`，`system` 字段为 1；
  - `icons` 对第一个包输出 `com.miHoYo.Yuanshen\tiVBOR…`，对 `com.not.exist` 输出空值；
  - 第二次执行 `icons` 时，PNG 的 mtime 不变（说明走了缓存）。

  如果 root 下 `systemMain()` 抛异常：改为与 Toast 相同，通过 `su 1000 -c` 以 uid 1000 运行；缓存目录改为 `/data/local/tmp/seto_icons`（uid 1000 可写）。把这一改动同步到 Task 6 的 `appsCommand`，并在 commit message 中注明。

- [ ] **Step 4: Commit**

  ```bash
  git add src/toast/seto/Apps.java .github/workflows/build.yml
  git commit -m "feat(toast): seto.Apps 输出应用清单与图标, 供 WebUI 勾选列表使用"
  ```

---

### Task 5: WebUI 纯函数：解析清单、组织列表、保存结果

**Files:**
- Create: `SetoSkins/webroot/js/apppicker.js`
- Modify: `SetoSkins/webroot/js/sidefiles.js`（`serializePkgList` 保留原文件开头的注释）
- Test: `tests/webui/apppicker.test.js`、`tests/webui/sidefiles.test.js`

**Interfaces:**
- Consumes: Task 4 的 TSV 协议。
- Produces（同时以浏览器全局变量和 `module.exports` 导出，与 `sidefiles.js` 的写法一致）：
  - `parseAppList(tsv) -> [{pkg, label, system: bool, updated: string}]`：跳过字段不足 4 个的行和空行。
  - `parsePmList(text, system: bool) -> [{pkg, label: pkg, system, updated: ""}]`：解析 `pm list packages` 的 `package:xxx` 行，作为退路。
  - `pickerRows(apps, selected: Set, showSystem, query) -> { rows: [{pkg, label, system, checked}], hidden: [pkg] }`：
    - `rows`：按 `showSystem` 过滤，再按 query 过滤（对 label 和 pkg 做不区分大小写的子串匹配）；已勾选的排前面，各组内按 `label.localeCompare` 排序。
    - `hidden`：在 `selected` 里、但不在当前 `rows`（**不考虑 query**，只考虑 apps 和 showSystem）中的包，保持 selected 的原顺序。
  - `appsCommand(modDir) -> string`：shell 命令。依次尝试 `/system/etc/seto/seto_toast.dex` 和 `<modDir>/system/etc/seto/seto_toast.dex`，用存在的那个执行 `seto.Apps list`；都不存在时 `exit 3`。
  - `iconsCommand(pkgs) -> string`：dex 的选择方式同上，缓存目录为 `/data/adb/SetoSkins/icons`。
  - `serializePkgList(list, prevText = "")`：输出 = prevText 开头连续的 `#` 行（各带 `\n`）+ 原有的逐行包名。不传 prevText 时，行为与现在一致。

- [ ] **Step 1: 写失败测试**

  `apppicker.test.js`：
  - `parseAppList skips malformed lines`：
    - 输入 `"a.b\tA\t0\t1\nbad\n\nc.d\tC\t1\t2\n"`；
    - 得到两项，`system` 分别为 false 和 true。
  - `parsePmList strips package: prefix`：
    - 输入 `"package:com.a.b\r\npackage:com.c.d\n"`，参数 `true`；
    - 得到两项，label 等于包名，`system` 为 true。
  - `pickerRows puts checked first and keeps hidden`：
    - apps 为 `[{pkg:"z.app",label:"Zed",system:false}, {pkg:"a.app",label:"Alpha",system:false}, {pkg:"s.app",label:"Sys",system:true}]`；
    - selected 为 `new Set(["z.app","s.app","gone.app"])`，`showSystem=false`，query 为 `""`；
    - 期望 rows 的 pkg 顺序为 `["z.app","a.app"]`，`z.app` 已勾选；hidden 为 `["s.app","gone.app"]`；
    - 把 `showSystem` 改为 true 后，hidden 为 `["gone.app"]`，rows 前两项为已勾选的 `s.app` 和 `z.app`（按 label 排序：Sys、Zed）。
  - `pickerRows query matches label or pkg, case-insensitive`：
    - query 为 `"alp"` 时，rows 只有 `a.app`；
    - query 为 `"Z.APP"` 时，rows 只有 `z.app`；
    - 两种情况下 hidden 都与 query 为空时相同。
  - `appsCommand tries mounted dex then module dex`：命令字符串依次包含 `/system/etc/seto/seto_toast.dex`、`<modDir>/system/etc/seto/seto_toast.dex`、`seto.Apps list` 和 `exit 3`。

  `sidefiles.test.js` 增加 `pickerSave keeps hidden packages and header`：
  - `serializePkgList(["com.a.b","gone.app"], "#填包名\n#第二行\ncom.old\n")` 的结果为 `"#填包名\n#第二行\ncom.a.b\ngone.app\n"`；
  - 原有的 `serializePkgList keeps order, one per line` 测试保持通过。

- [ ] **Step 2: 跑测试确认失败**

  Run: `node --test tests/webui/`
  Expected: `apppicker.test.js` 报 `Cannot find module`，新增的 sidefiles 用例失败。

- [ ] **Step 3: 实现 `apppicker.js` 并修改 `serializePkgList`**

- [ ] **Step 4: 跑测试确认通过**

  Run: `node --test tests/webui/`
  Expected: 全部 PASS（原有 47 个和新增用例）。

- [ ] **Step 5: Commit**

  ```bash
  git add SetoSkins/webroot/js/apppicker.js SetoSkins/webroot/js/sidefiles.js tests/webui
  git commit -m "feat(webui): 应用勾选列表的解析、排序与保存逻辑"
  ```

---

### Task 6: WebUI 选择页、摘要入口与空名单提示

**Files:**
- Modify: `SetoSkins/webroot/index.html`：
  - `renderSideList`（约第 1378 行）换成摘要和「编辑」按钮；
  - 新增选择页 DOM 与样式；
  - 引入 `js/apppicker.js`；
  - 新增 i18n 键；
  - 从 `saveSideFiles` 中抽出 `writeSideFile`。
- Test: `tests/webui/sidefiles.test.js`（静态检查 HTML）

**Interfaces:**
- Consumes: Task 5 的全部函数；Task 4 的 TSV 协议。
- Produces:
  - `async function writeSideFile(st, content) -> bool`：从现有 `saveSideFiles` 的循环体中抽出，写模块根和 `/data/adb/SetoSkins/` 两处。`saveSideFiles` 改为调用它。
  - `function openPicker(specId)`。

- [ ] **Step 1: 写失败测试（静态检查 HTML）**

  在 `sidefiles.test.js` 中增加：
  - `picker i18n keys exist in en and zh-CN`：
    - 以下键在 HTML 的 en 段和 zh-CN 段中都存在：`picker.save`、`picker.search`、`picker.show_system`、`picker.hidden`、`picker.discard`、`picker.selected`、`picker.edit`、`picker.load_fail`、`side.bypass_list_empty`；
    - 用现有 `side file labels exist in en and zh-CN` 测试的方法提取。
  - `index.html loads apppicker.js`：HTML 包含 `<script src="js/apppicker.js"></script>`，且位于内联主脚本之前。
  - `pkglist sections no longer use a textarea`：HTML 中不再出现 `side-textarea`。

- [ ] **Step 2: 跑测试确认失败**

  Run: `node --test tests/webui/`
  Expected: 上面 3 个用例失败。

- [ ] **Step 3: 实现**

  **摘要**：pkglist 小节显示 `t("picker.selected")` 和当前包数（如「已选 3 个应用」），再加一个「编辑」按钮，点击后调用 `openPicker(spec.id)`。

  **选择页**：一个 `position: fixed; inset: 0` 的全屏层，盖住主页面与 save-bar。
  - **顶栏**：左侧 `←`，中间为小节标题，**右上角**为 `t("picker.save")` 按钮。
  - **顶栏下方**：搜索框，以及「显示系统应用」开关（默认关闭，不持久化）。
  - **列表**：每行包含勾选框、24px 图标位（加载前为空白占位）、应用名和小字包名。
  - **列表底部**：`t("picker.hidden")` 小节，列出 `hidden` 中的包，只显示包名。

  **打开流程**：
  - `execCmd(appsCommand(modDir))`：
    - 成功时用 `parseAppList` 解析；
    - errno 为 3 或解析为空时，退回到 `pm list packages -3` 和 `pm list packages -s`，用 `parsePmList` 解析，并在列表顶部提示 `t("picker.load_fail")`（只显示包名）。
  - 选中集合用当前 `st.list` 初始化。
  - 排序只在打开时，以及搜索或开关变化时计算一次。勾选与取消只改选中集合和勾选框，不重新渲染。

  **图标**：
  - 用 `IntersectionObserver` 收集进入可视区的行的 pkg，每 200ms 或凑满 30 个时，执行一次 `iconsCommand(batch)`；
  - 把返回结果设为对应 `<img>` 的 `src="data:image/png;base64,..."`；
  - 本页面生命周期内用 Map 缓存，已经请求过的包不再重复请求；
  - 退路模式（只有包名）下不加载图标。

  **保存**：
  - `content = serializePkgList([...st.list 中仍勾选的包按原顺序, ...新勾选的包按勾选先后], st.text)`。保持原有顺序，避免每次保存都打乱名单文件；与搜索词和系统应用开关无关；
  - 调用 `writeSideFile(st, content)`；
  - 成功时：
    - 更新 `st.list`、`st.text`，设置 `st.dirty = false`；
    - 执行与 `saveAndApply` 相同的 restart 命令（`sh "<modDir>/lib/seto_launch.sh" restart "<modDir>"`）；
    - 关闭选择页，`renderSide()`，`showToast(t("msg.saved"))`；
  - 失败时：留在选择页，`showToast(t("msg.save_fail"), true)`。

  **返回**：有改动时用页面内的确认条（不用 `confirm()`）询问 `t("picker.discard")`，确认后关闭选择页。

  **空名单提示**：在 `renderSideKv` 中，若 `st.values["闭环旁路"] === "true"` 且 `sideState.bypass_list.list.length === 0`，就在「闭环旁路」这一行下方插入一行警示文字 `t("side.bypass_list_empty")`。

  **文案**：

  | 键 | zh-CN | en |
  |---|---|---|
  | `picker.save` | 保存 | Save |
  | `picker.search` | 搜索应用名或包名 | Search name or package |
  | `picker.show_system` | 显示系统应用 | Show system apps |
  | `picker.hidden` | 名单中但未在列表显示 | In the list but not shown above |
  | `picker.discard` | 放弃未保存的改动？ | Discard unsaved changes? |
  | `picker.selected` | 已选 {n} 个应用 | {n} apps selected |
  | `picker.edit` | 编辑 | Edit |
  | `picker.load_fail` | 读取应用名失败，只显示包名 | Could not read app names; showing package names |
  | `side.bypass_list_empty` | 名单为空，闭环旁路不会进入。请到 附属配置 → 旁路充电名单 勾选应用 | The list is empty, so closed-loop bypass will never start. Pick apps under More → Bypass Charging Apps |

  同时修改两个说明键：
  - `side.bypass_list.desc`：
    - zh-CN 改为「闭环旁路只在这些应用前台运行或投屏时进入。车机导航：Android Auto 勾 Android Auto 或导航应用；CarWith 勾地图应用（如百度地图）。」
    - en 改为「Closed-loop bypass only starts while one of these apps is in the foreground or projecting to a car screen. Android Auto: pick Android Auto or the navigation app; CarWith: pick the map app (e.g. Baidu Maps).」
  - `side.no_thermal.desc`：去掉「每行一个包名」，zh-CN 与 en 都只保留「需在主要配置里开启…」这一句。

- [ ] **Step 4: 跑测试确认通过**

  Run: `node --test tests/webui/ && sh tests/lint.sh`
  Expected: 全部 PASS。

- [ ] **Step 5: 真机验证**

  用 `python tests/build_local.py` 打包，装到手机后重启（让 dex 挂载生效）。在 KSU WebUI Standalone 中打开 附属配置 → 旁路充电名单 → 编辑，确认：
  - 列表有应用名和图标，滚动时图标陆续出现；
  - 打开「显示系统应用」后能看到 CarWith 和 Android Auto；
  - 搜索 `yuan` 能找到原神；
  - 勾选原神后点右上角保存，回到附属配置页显示「已选 1 个应用」；
  - `cat` 名单文件，开头的 `#填包名` 还在，最后一行是原神的包名；
  - 「无温控应用名单」的编辑页同样可用，保存后 `com.miui.home` 等原有条目还在。

- [ ] **Step 6: Commit**

  ```bash
  git add SetoSkins/webroot/index.html tests/webui/sidefiles.test.js
  git commit -m "feat(webui): 旁路充电名单 / 无温控应用改为勾选列表, 保存在右上角"
  ```

---

### Task 7: 端到端真机验证与文档

**Files:**
- Modify: `SetoSkins.md`（更新日志）
- Modify: `docs/superpowers/specs/2026-12-04-seto-bypass-design.md`（「非目标」里「不做按应用旁路」那条改为指向新设计）

- [ ] **Step 1: 真机验证闭环旁路**（只读观察 `bypass.log`。旁路本身会写 FCC，这是功能的正常行为，退出时会恢复）

  1. 名单只勾原神，熄屏充电烘到阈值（或直接在电池温度达到阈值时熄屏充电）：`bypass.log` 里没有 `enter`。
  2. 亮屏打开原神并满足条件：出现 `enter ... hit=top:com.miHoYo.Yuanshen`，并弹出进入的 Toast。
  3. 切到微信超过 30 秒：出现 `left_scene ... hit=top:com.miHoYo.Yuanshen`，弹出「已离开名单应用」，`constant_charge_current` 恢复为进入前的值。
  4. （可选，需要 DHU 可用）勾 Navi，AA 投屏后熄屏、满足条件，出现 `hit=vd:org.eu.zzqhmbb.nznavi`。顺带切到 AA 的音乐界面，`dumpsys display` 中 `navi-car` 是否变成 OFF，结果记到设计文档的「实测依据」。

- [ ] **Step 2: 全量回归**

  Run: `sh tests/lint.sh && sh tests/test_paths.sh && sh tests/test_launch.sh && sh tests/test_migrate.sh && node --test tests/webui/ && (cd src/seto && go test ./...)`
  Expected: 全部 PASS。

- [ ] **Step 3: 更新文档**

  在 `SetoSkins.md` 的闭环旁路一节补充：
  - 「只在名单应用前台运行或投屏时进入，离开 30 秒后退出」；
  - 「附属配置里的两个名单改为勾选列表」。

- [ ] **Step 4: Commit 并推送**

  ```bash
  git add SetoSkins.md docs/superpowers/specs/2026-12-04-seto-bypass-design.md docs/superpowers/specs/2026-12-04-bypass-app-scene-design.md
  git commit -m "docs: 闭环旁路按名单触发 + 勾选列表"
  git push
  ```
