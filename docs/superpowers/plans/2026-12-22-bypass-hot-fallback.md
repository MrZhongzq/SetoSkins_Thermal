# 闭环旁路高温回退保持 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 电池 ≥ 48.0℃ 时电荷泵掉线，判定为固件高温回退：保持旁路等待恢复，不误抬下限、不锁本次插电。

**Architecture:** 只改无 I/O 的控制器 `controller.go`，在挂起判断之后、电荷泵计数之前增加「高温保持」分支。

**Tech Stack:** Go（`src/seto`）。

**Spec:** `docs/superpowers/specs/2026-12-22-bypass-hot-fallback-design.md`

## Global Constraints

- `ffcHotDeci = 480`，`hotReleaseDeci = 470`，`hotGiveUp = 30 * time.Second`。
- 日志 Reason：`hot_hold`；`hot_resume after=<整秒>s`；放弃时按 `cp_gone` 退出，`block=false`。
- 保持期间不写入、不弹 Toast；跳过电荷泵计数、`cp_gone`、外部改写、自适应下限和闭环调节。
- 控制器不做 I/O；`go vet` 和 `gofmt` 要干净。

## Review Focus

1. **48.0℃ 前一轮电荷泵已经掉线**（读数 47.9℃）：自适应下限需要连续 2 轮掉线，下一轮 ≥ 48.0℃ 时必须先进入高温保持，而不是抬下限。→ `TestHotHoldBeatsFloorRaiseAcrossThreshold`
2. **保持中拔线**：走挂起；15 秒内恢复且电荷泵在工作时，同时清掉高温保持。→ `TestSuspendResumeClearsHotHold`
3. **保持中离开游戏**：`left_scene` 照常触发。→ `TestHotHoldStillLeavesScene`
4. **放弃后可以重新进入**：没有被锁。→ `TestHotHoldGivesUpUnblocked`
5. **47.0℃ 附近来回波动**：放弃计时在回升时清零。→ `TestHotHoldCoolTimerResets`

---

### Task 1: 高温保持

**Files:**
- Modify: `src/seto/cmd/Seto_bypass/controller.go`
- Test: `src/seto/cmd/Seto_bypass/controller_test.go`

- [ ] **Step 1: 写失败测试**

  辅助函数 `hotLost(sec int, temp int) Sample`：基于 `at(settled(2000000, 0), sec)`，设 `CPMA=50`、`TempDeci=temp`。

  - `TestHotHoldOnCPLossAt48`：
    - 进入后先做一次调低（喂 `BattUA=+500000` 的采样），让 `lastDir` 变成 down；
    - 喂 `hotLost(10, 480)`：得到 `Reason == "hot_hold" && !Write && !Exit`；
    - 再喂 `hotLost(13, 482)` 和 `hotLost(16, 484)`：都没有 `floor_raised`，没有 Exit。
  - `TestHotHoldResumesWhenCPReturns`：保持后喂 `at(settled(2000000, 0), 40)`（CPMA 1500、`TempDeci=476`），得到 `Write && FCC == 2000000 && Reason == "hot_resume after=30s"`（保持开始于 10 秒）。
  - `TestHotHoldGivesUpUnblocked`：
    - 保持开始于 10 秒；
    - 依次喂 `hotLost(20, 469)` 和 `hotLost(49, 469)`：都没有 Exit；
    - 喂 `hotLost(50, 469)`：得到 `Exit && Reason == "cp_gone" && FCC == releaseUA`；
    - 再连续喂 3 次 `hot()`：重新 `Enter`。
  - `TestHotHoldCoolTimerResets`：保持后依次喂 `hotLost(20, 469)`、`hotLost(40, 475)`、`hotLost(45, 469)`、`hotLost(74, 469)`：都没有 Exit；喂 `hotLost(75, 469)`：Exit。
  - `TestHotHoldBeatsFloorRaiseAcrossThreshold`：先调低，然后依次喂 `hotLost(10, 479)` 和 `hotLost(13, 480)`：没有 `floor_raised`，后者的 `Reason == "hot_hold"`。
  - `TestSuspendResumeClearsHotHold`：
    - 进入保持后喂 `offline(20)`：挂起；
    - 喂 `at(settled(6000000, 0), 25)`：恢复并写入；
    - 再喂 `hotLost(28, 460)`：走普通电荷泵逻辑，不是 `hot_hold`。
  - `TestHotHoldStillLeavesScene`：保持中连续喂 `leaveGraceRounds` 次 `AppHit=""` 的 `hotLost`，最后一次是 `left_scene` 退出。

- [ ] **Step 2: 跑测试确认失败**

  Run: `cd src/seto && go test ./cmd/Seto_bypass/ -run 'HotHold' 2>&1 | head`
  Expected: FAIL，旧逻辑会出现 `floor_raised`，或者 Reason 不对。

- [ ] **Step 3: 实现**

  - 新增字段 `hotHold bool`、`hotAt time.Time`、`hotCoolSince time.Time`。
  - 分支放在 `appMiss` 处理之后、`if s.CPMA <= cpOffMA` 之前：
    ```
    if !c.hotHold && s.CPMA <= cpOffMA && s.TempDeci >= ffcHotDeci {
        c.hotHold, c.hotAt, c.hotCoolSince = true, s.Now, time.Time{}
        return Action{Reason: "hot_hold"}
    }
    if c.hotHold {
        if s.CPMA > cpOnMA { 清零同挂起恢复, c.hotHold = false; write "hot_resume after=%ds" }
        if s.TempDeci < hotReleaseDeci {
            if c.hotCoolSince.IsZero() { c.hotCoolSince = s.Now }
            else if s.Now.Sub(c.hotCoolSince) >= hotGiveUp { return c.exit("cp_gone", false) }
        } else { c.hotCoolSince = time.Time{} }
        return Action{}
    }
    ```
  - `exit`、`AbortEnter` 以及挂起恢复分支都要清 `hotHold`。

- [ ] **Step 4: 全量回归**

  Run: `cd src/seto && gofmt -l . ; go vet ./... && go test -count=1 ./...` 和 `sh tests/lint.sh`
  Expected: 全部 PASS。

- [ ] **Step 5: 文档与提交**

  `SetoSkins.md` 闭环旁路一节加一行：
  > 电池到 48℃ 时充电固件会关掉快充（电荷泵停止，改走约 4W 的降压充电），旁路先保持等待，降温后快充恢复就立即接着限流，不会因此被锁住

  ```bash
  git add src/seto/cmd/Seto_bypass SetoSkins.md docs/superpowers
  git commit -m "feat(seto_bypass): 高温回退时保持旁路, 不误抬下限也不锁本次插电"
  ```

- [ ] **Step 6: 真机热部署**

  按 `memory/device-deploy-pitfalls` 的做法：adb 命令行里不带任何程序名；部署后单独执行一次 `pidof`。
