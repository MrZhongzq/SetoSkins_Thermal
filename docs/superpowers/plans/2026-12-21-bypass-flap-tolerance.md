# 闭环旁路短暂断开时挂起 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 旁路中短暂断开（拔线 / 协议不是 PPS）时挂起而不退出；15 秒内恢复就立刻写回原目标，超时才按原流程退出。

**Architecture:** 改动集中在无 I/O 的控制器（`controller.go`），新增挂起状态，计时用 `Sample.Now`。Runner 只负责填 `Sample.Now`，主循环按 `ctrl.Interval()` 睡眠，挂起时间隔自动变成 1 秒。

**Tech Stack:** Go（`src/seto`）。

**Spec:** `docs/superpowers/specs/2026-12-21-bypass-flap-tolerance-design.md`

## Global Constraints

- `suspendGrace = 15 * time.Second`，`suspendInterval = time.Second`。
- 挂起触发：旁路中出现 `!s.Online` 或 `s.RealType != "PD_PPS"`。恢复条件：`s.Online && s.RealType == "PD_PPS" && s.CPMA > cpOnMA`。
- 挂起期间：不写入、不弹 Toast；`active` 保持为 true；名单离开计时（`appMiss`）冻结；跳过 cap / 外部改写判断。
- 挂起期间照常判断的退出条件：`config`、`low_soc`、`scene`、`cooled`。
- 日志 Reason：挂起时 `suspend reason=unplugged` 或 `suspend reason=not_pps`；恢复时 `resume after=<整秒>s`；超时退出时 `unplugged` 或 `not_pps`（Toast 不变）。
- 超时退出和其他退出一样写 `releaseUA`。
- 控制器不做任何 I/O。Go 代码要通过 `go vet`、`gofmt`（`tests/lint.sh`）。
- 不要写 `pd_verifed`、`constant_power`、`referance_power`、`cp_mode`。
- 真机部署：adb 命令行里不能出现程序名（`pkill -f` 会误杀）；部署后单独检查 `pidof`。

## Review Focus

1. **挂起期间真拔线后又插上了别的普通充电器（DCP / QC）**：15 秒后以 `not_pps` 退出，FCC 放开，之后不会因为挂起状态残留而去写入。→ Task 1 `TestSuspendExpiresWhenPPSNeverReturns`
2. **挂起期间名单应用不在前台**（熄屏充电时线松了）：离开计时不能因每秒一轮而提前触发。挂起结束后按原规则累计。→ Task 1 `TestSuspendFreezesAppMiss`
3. **连续抖动**（恢复后几秒内又断开）：每次都重新计时，不会把两次断开的时间累加成超时。→ Task 1 `TestSuspendRestartsGraceEachDrop`
4. **恢复那一轮的读数是驱动默认值 6A**：不能被当成外部改写而抬高或拉低 cap。→ Task 1 `TestResumeIgnoresDriverDefaultReadback`
5. **挂起中收到 SIGTERM（热重载）**：`Exit("stop")` 照常放开 FCC。→ Task 1 `TestStopWhileSuspended`

---

### Task 1: 控制器的挂起与恢复

**Files:**
- Modify: `src/seto/cmd/Seto_bypass/controller.go`
- Test: `src/seto/cmd/Seto_bypass/controller_test.go`

**Interfaces:**
- Produces：
  - `Sample.Now time.Time`；
  - 常量 `suspendGrace`、`suspendInterval`；
  - `Controller.Interval()` 在挂起时返回 `suspendInterval`；
  - `Controller.Suspended() bool`（给 Runner 测试和日志用）。

- [ ] **Step 1: 调整依赖「拔线立即退出」的旧测试**
  - `controller_test.go:200`、`:343`、`:368`：把用来触发退出的 `x.Online = false` / `s.Online = false` 改为 `TempDeci = 399`，期望的退出原因相应改为 `cooled`。
  - 第 200 行所在测试只断言 `a.FCC == releaseUA`；第 343、368 行同样只断言放开值。
  - `TestStepExitReasons`：删除 `unplugged`、`not_pps` 两条用例，它们由下面的挂起测试覆盖。

- [ ] **Step 2: 写失败测试**

  先加辅助函数：`at(s Sample, sec int) Sample` 把 `s.Now` 设为 `time.Unix(1000+int64(sec), 0)`；`offline(sec)` 基于 `settled(2000000, 0)`，设 `Online=false`、`CPMA=0`、`RealType="Unknown"`。

  测试用例：
  - `TestSuspendOnShortUnplugThenResume`：
    - `enter(t)` 后喂 `offline(0)`：得到 `!a.Exit && !a.Write && strings.HasPrefix(a.Reason, "suspend reason=unplugged")`，并且 `c.Active() && c.Suspended() && c.Interval() == time.Second`；
    - 再喂 `at(settled(6000000, 0), 5)`（读数为驱动默认值、CPMA 1500）：得到 `a.Write && a.FCC == 2000000 && a.Reason == "resume after=5s"`，并且 `!c.Suspended() && c.Interval() == 3*time.Second`。
  - `TestSuspendOnNotPPS`：同上，断开改为 `RealType="DCP"`、`Online=true`，期望 Reason 为 `suspend reason=not_pps`。
  - `TestSuspendExpiresAfterGrace`：`offline(0)`；`offline(14)` 时没有 Exit；`offline(15)` 时 `a.Exit && a.Reason == "unplugged" && a.FCC == releaseUA && !c.Active()`。
  - `TestSuspendExpiresWhenPPSNeverReturns`：0 秒时 `RealType="DCP"`，15 秒时 `RealType="HVDCP_3"`，得到 `a.Exit && a.Reason == "not_pps"`。之后再喂一次相同采样：返回空 Action（`!a.Write`）。
  - `TestSuspendWaitsForChargePump`：`offline(0)`；5 秒时 PPS 回来但 `CPMA=0`，得到 `!a.Write && c.Suspended()`；6 秒时 `CPMA=1500`，得到 `a.Write && a.Reason == "resume after=6s"`。
  - `TestSuspendStillExitsWhenCooled`：`offline(0)`；3 秒时 `offline` 且 `TempDeci=399`，得到 `a.Exit && a.Reason == "cooled"`。
  - `TestSuspendFreezesAppMiss`：`offline(0)`，然后 1 到 12 秒每秒喂一次 `AppHit=""` 的 offline 采样：都没有 Exit；13 秒恢复（`AppHit` 非空）时有写入且没有 Exit。
  - `TestSuspendRestartsGraceEachDrop`：0 秒 offline，10 秒恢复，12 秒 offline，24 秒 offline 时没有 Exit；27 秒 offline 时 `a.Exit && a.Reason == "unplugged"`。
  - `TestResumeIgnoresDriverDefaultReadback`：恢复后再喂 3 轮 `at(settled(2000000, 0), 6..8)`，都没有 `Reason == "external"`。恢复后 cap 仍是 3000000：持续以 `BattUA=-500000` 喂入，目标最高只到 3000000。
  - `TestStopWhileSuspended`：`offline(0)` 后 `c.Exit("stop")` 得到 `Exit && Write && FCC == releaseUA`。

- [ ] **Step 3: 跑测试确认失败**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -run 'Suspend|Resume|Stop' 2>&1 | head`
  Expected: 编译失败，提示 `unknown field Now` / `c.Suspended undefined`。

- [ ] **Step 4: 实现**

  控制器新增字段：`suspended bool`、`suspendAt time.Time`、`suspendReason string`（取值 `unplugged` 或 `not_pps`）。

  `stepActive` 中各步骤的顺序：
  1. 依次判断 `config`、`low_soc`、`scene`、`cooled`，满足就退出（与现在相同，只是挪到断开判断之前）；
  2. 断开判断，伪代码如下：
     ```
     down := !s.Online || s.RealType != "PD_PPS"
     if down || c.suspended && s.CPMA <= cpOnMA {
         if !c.suspended {           // 本次断开的第一轮
             c.suspended, c.suspendAt = true, s.Now
             c.suspendReason = "unplugged" 或 "not_pps"
             return Action{Reason: "suspend reason=" + c.suspendReason}
         }
         if s.Now.Sub(c.suspendAt) >= suspendGrace { return c.exit(c.suspendReason, false) }
         return Action{}
     }
     if c.suspended {                // 恢复
         after := int(s.Now.Sub(c.suspendAt) / time.Second)
         c.suspended = false
         c.cpLow, c.mismatch, c.levelMoved, c.lastCCL = 0, 0, false, s.CCL
         return c.write(Action{Reason: fmt.Sprintf("resume after=%ds", after)})
     }
     ```
  3. 之后才是现有的 `appMiss` 累计、电荷泵检查、外部改写判断、闭环调节。

  另外两处：
  - `exit` 和 `AbortEnter` 都要清掉 `suspended`；
  - `round++` 放在恢复分支之后，挂起的轮次不计入。

- [ ] **Step 5: 跑测试确认通过**

  Run: `cd src/seto && gofmt -l . ; go vet ./... && go test ./...`
  Expected: gofmt 没有输出，全部 PASS。

- [ ] **Step 6: Commit**

  ```bash
  git add src/seto/cmd/Seto_bypass/controller.go src/seto/cmd/Seto_bypass/controller_test.go
  git commit -m "feat(seto_bypass): 短暂断开时挂起, 15 秒内恢复立即写回目标"
  ```

---

### Task 2: Runner 填入时间并验证端到端；文档；真机

**Files:**
- Modify: `src/seto/cmd/Seto_bypass/run.go`（`toSample` 之后设 `s.Now = r.Now()`）
- Test: `src/seto/cmd/Seto_bypass/io_test.go`
- Modify: `SetoSkins.md`（闭环旁路一节加一行说明）

**Interfaces:**
- Consumes: Task 1 的 `Sample.Now`、`Controller.Interval()`、`Controller.Suspended()`。

- [ ] **Step 1: 写失败测试 `TestRunSuspendsOnBriefUnplug`**

  在 fakeDevice 上 `f.run(hooks, 12)`，并收集 `f.notify`：
  - 第 4 次 sleep 时设 `usb/online=0`，`real_type=Unknown`，电荷泵电流两路都为 0；
  - 第 6 次 sleep 时恢复 `online=1`，`PD_PPS`，电荷泵电流 800 和 700。

  假时钟每次 sleep 前进 d，挂起时 d=1s。断言：
  - 日志包含 `suspend reason=unplugged` 和 `resume after=`；
  - 日志里没有以 `unplugged fcc=` 开头的退出行；
  - Toast 只有进入的那一条（结束时的 stop 不弹）。

- [ ] **Step 2: 跑测试确认失败**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -run TestRunSuspendsOnBriefUnplug -v`
  Expected: FAIL，日志里没有 `resume`：Runner 没有填 `Now`，零值时间导致第二轮就超时退出。

- [ ] **Step 3: 实现**

  在 `run.go` 主循环里，`toSample(...)` 之后设 `s.Now = r.Now()`。

- [ ] **Step 4: 全量回归**

  Run: `sh tests/lint.sh && sh tests/test_paths.sh && sh tests/test_launch.sh && sh tests/test_migrate.sh && node --test tests/webui/*.test.js && (cd src/seto && go test -count=1 ./...)`
  Expected: 全部 PASS。

- [ ] **Step 5: 文档**

  `SetoSkins.md` 闭环旁路一节加一行：
  > 充电口接触不良导致快充短暂断开时，旁路先挂起，15 秒内恢复就立即接着限流，不再退出后猛充

- [ ] **Step 6: Commit**

  ```bash
  git add src/seto/cmd/Seto_bypass SetoSkins.md
  git commit -m "feat(seto_bypass): Runner 填入采样时间, 挂起端到端测试"
  ```

- [ ] **Step 7: 真机**

  用 `python tests/build_local.py Z3.4 3400` 构建，取出 `system/Seto_bypass` 推到 `/data/local/tmp/Seto_bypass`。执行 `su -c "sh /data/local/tmp/deploy_bypass.sh"`，命令行里不能有程序名。部署后再单独执行一次，确认两个守护进程都在：

  ```sh
  su -c 'pidof Seto_bypass Seto_desc'
  ```

  等用户下次插线打游戏、接口抖动后，看 `bypass.log` 里有没有 `suspend` / `resume` 配对，没有 `unplugged` / `not_pps` 的退出。刷包需要用户同意，并且必须重启。
