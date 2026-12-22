package main

import (
	"fmt"
	"time"
)

// 控制参数, 依据 2026-12-04 真机实测 (见 docs/superpowers/specs/2026-12-04-seto-bypass-design.md)
const (
	enterSamples      = 3       // 连续满足几次才进入
	cpOnMA            = 300     // 电荷泵电流之和大于它才算直充
	cpOffMA           = 100     // 小于等于它算电荷泵掉线
	deadbandUA        = 150000  // 电池电流死区 ±150mA
	stepUA            = 200000  // 每轮调整步长
	initTargetUA      = 2000000 // 进入时的初始目标
	floorUA           = 1600000 // 初始下限: 再低会掉出电荷泵直充 (1:1 实测临界在 1.0~1.5A)
	floorBumpUA       = 400000  // 自适应下限每次抬高
	cpDropSamples     = 2       // 调低后几轮内电荷泵掉线几次就抬下限
	cpGoneExitSamples = 3       // 目标已在上限仍掉线几次就退出
	extMismatchRounds = 2       // 读回连续几轮不一致算外部改写
	leaveGraceRounds  = 10      // 名单应用连续几轮没命中就退出 (10 × 3 秒 = 30 秒)

	// releaseUA: 退出 / 崩溃恢复时写入的值, 用来「放开」我们的用户票。
	// 驱动对 FCC 取各方投票 (温控档位 / 阶梯充电 / 高温保护 / 用户写入) 的最小值, 读数就是这个最小值,
	// 写入的值作为用户票一直保留到拔线。写回进入前的读数等于凭空加一张票: 2026-12-14 真机退出写 3A 后,
	// 温控 ccl 10→2 本该 12A, 读数一直 3A。写成上限后读数立刻变成档位表值 (12A), 真正的限流仍由其他票负责。
	// 21.9A 是真机 ccl=0 时见过的最大读数。
	releaseUA = 21900000

	activeInterval = 3 * time.Second
	idleInterval   = 10 * time.Second

	// 充电口接触不良时快充会断开约 5 秒再重连 (2026-12-14 实测)。旁路中断开先挂起:
	// suspendGrace 内恢复成电荷泵直充就立刻写回目标, 超时才退出; 挂起期间每 suspendInterval 查一次
	suspendGrace    = 15 * time.Second
	suspendInterval = time.Second

	// 电池到 48.0C 时充电固件关掉快充 (ffc 1->0, 电荷泵停, 改走约 4W 的 9V 降压; 2026-12-22 实测)。
	// 这时电荷泵掉线不是我们调低造成的: 保持旁路等待, 不抬下限、不锁本次插电;
	// 降到 hotReleaseDeci 以下满 hotGiveUp 仍没恢复才按 cp_gone 退出 (不锁)
	ffcHotDeci     = 480
	hotReleaseDeci = 470
	hotGiveUp      = 30 * time.Second
)

// Sample 是一轮采样。BattUA 已按 minus 换算: 正为给电池充电, 负为电池放电。
type Sample struct {
	Online      bool
	RealType    string
	CPMA        int64 // 主 + 副电荷泵输入电流
	FCC         int64 // constant_charge_current 读回值
	CCL         int   // charge_control_limit
	TempDeci    int
	SOC         int
	BattUA      int64
	SceneBypass bool // Scene 的旁路在工作
	// AppHit: 名单应用命中来源 "top:<包>" / "vd:<包>", "" 为没有命中 (见 apphit.go)。
	// 只在 NeedsApp 为 true 时由 I/O 层检测, 否则为 ""。
	AppHit string
	Now    time.Time // 采样时间, 挂起计时用 (控制器不做 I/O, 由 Runner 填)
}

// Action 是控制器要求 I/O 层做的事。
// Enter: 记录原 FCC/权限、chmod、写状态文件与标志, 然后写 FCC。
// Exit: 写 FCC (恢复值), 恢复权限, 删除状态文件与标志。
// Reason 非空时写日志。
type Action struct {
	Write  bool
	FCC    int64
	Enter  bool
	FCC0   int64 // Enter 时: 进入前的 FCC, 写进状态文件供异常恢复
	Exit   bool
	Reason string
	Hit    string // Enter / left_scene 时: 名单命中来源, 写进日志
}

type direction int

const (
	dirNone direction = iota
	dirDown
	dirUp
)

// Controller 是闭环旁路的状态机, 不做任何 I/O。
type Controller struct {
	cfg Config

	eligibleRun int
	blocked     bool // 本次插电不再进入 (floor_over_cap / cap_below_floor)

	active      bool
	fcc0, cap   int64
	floor       int64
	target      int64
	lastWritten int64
	justWrote   bool // 上一轮写过 FCC: 本轮读回可能还是旧值
	mismatch    int
	lastCCL     int
	levelMoved  bool // 档位变了, 等第一个不是我们写的读回值当新上限
	lastDir     direction
	round       int // 旁路中的轮数
	downRound   int // 最近一次调低是第几轮
	cpLow       int
	appMiss     int    // 旁路中名单应用连续没命中的轮数
	lastHit     string // 旁路中最近一次命中来源

	suspended     bool      // 旁路中短暂断开, 等重连
	suspendAt     time.Time // 本次断开开始的时间
	suspendReason string    // unplugged / not_pps, 超时退出时用

	hotHold      bool      // 电池过热、固件关掉快充, 电荷泵掉线: 保持等待恢复
	hotAt        time.Time // 保持开始的时间
	hotCoolSince time.Time // 保持中电池降到 hotReleaseDeci 以下的起始时间, 零值为没降下来
}

func NewController(cfg Config) *Controller { return &Controller{cfg: cfg} }

func (c *Controller) SetConfig(cfg Config) { c.cfg = cfg }
func (c *Controller) Active() bool         { return c.active }
func (c *Controller) Suspended() bool      { return c.suspended }

func (c *Controller) Interval() time.Duration {
	if c.suspended {
		return suspendInterval
	}
	if c.active {
		return activeInterval
	}
	return idleInterval
}

func (c *Controller) usable() bool { return c.cfg.Enabled && !c.cfg.LegacyOn }

// baseEligible: 除名单命中外的进入条件
func (c *Controller) baseEligible(s Sample) bool {
	return c.usable() && !c.blocked && s.Online && s.RealType == "PD_PPS" && s.CPMA > cpOnMA &&
		s.TempDeci >= c.cfg.EnterDeci && s.SOC >= c.cfg.MinSOC && !s.SceneBypass
}

func (c *Controller) eligible(s Sample) bool { return c.baseEligible(s) && s.AppHit != "" }

// NeedsApp: 本轮是否要检测名单应用。旁路中每轮都要; 未旁路时只在其余条件都满足时才查,
// 免得平时 (尤其是 dumpsys) 白白耗电。
func (c *Controller) NeedsApp(s Sample) bool { return c.active || c.baseEligible(s) }

func (c *Controller) Step(s Sample) Action {
	if !s.Online {
		c.blocked = false
	}
	if !c.active {
		return c.stepIdle(s)
	}
	return c.stepActive(s)
}

func (c *Controller) stepIdle(s Sample) Action {
	if !c.eligible(s) {
		c.eligibleRun = 0
		return Action{}
	}
	c.eligibleRun++
	if c.eligibleRun < enterSamples {
		return Action{}
	}
	c.eligibleRun = 0
	if s.FCC <= 0 {
		return Action{} // 读失败: 这一轮不算, 下一轮重新判定
	}
	if s.FCC < floorUA {
		// 本次插电不再反复判定, 否则每 30 秒一条日志 / 一个 Toast
		c.blocked = true
		return Action{Reason: "cap_below_floor_on_enter"}
	}
	c.active = true
	c.fcc0, c.cap, c.floor = s.FCC, s.FCC, floorUA
	c.target = clamp(initTargetUA, c.floor, c.cap)
	c.lastCCL = s.CCL
	c.mismatch, c.cpLow, c.lastDir, c.levelMoved, c.round = 0, 0, dirNone, false, 0
	c.appMiss, c.lastHit = 0, s.AppHit
	return c.write(Action{Enter: true, FCC0: s.FCC, Reason: "enter", Hit: s.AppHit})
}

func (c *Controller) stepActive(s Sample) Action {
	// 退出条件, 按顺序; 断开 (拔线 / 不是 PPS) 不直接退出, 见下面的挂起
	switch {
	case !c.usable():
		return c.exit("config", false)
	case s.SOC < c.cfg.MinSOC:
		return c.exit("low_soc", false)
	case s.SceneBypass:
		return c.exit("scene", false)
	case s.TempDeci < c.cfg.EnterDeci-10:
		return c.exit("cooled", false)
	}

	// 挂起: 断开时不写、不弹 Toast, 也不做 cap / 外部改写判断 (断开时读数是驱动默认值);
	// 重连且电荷泵起来后立刻写回目标, 超过 suspendGrace 才按断开原因退出
	down := !s.Online || s.RealType != "PD_PPS"
	// 高温保持中重连: 固件可能仍在回退 (电荷泵没起来), 不在挂起里干等, 写回限流后回到保持
	if down || (c.suspended && s.CPMA <= cpOnMA && !c.hotHold) {
		if !c.suspended {
			c.suspended, c.suspendAt = true, s.Now
			c.suspendReason = "not_pps"
			if !s.Online {
				c.suspendReason = "unplugged"
			}
			return Action{Reason: "suspend reason=" + c.suspendReason}
		}
		if s.Now.Sub(c.suspendAt) >= suspendGrace {
			return c.exit(c.suspendReason, false)
		}
		return Action{}
	}
	if c.suspended {
		after := int(s.Now.Sub(c.suspendAt) / time.Second)
		c.suspended = false
		c.cpLow, c.mismatch, c.levelMoved, c.lastCCL = 0, 0, false, s.CCL
		c.lastDir = dirNone // 断开前的调低不能算到重连后的电荷泵掉线上 (否则误抬下限)
		if s.CPMA > cpOnMA {
			c.hotHold = false // 电荷泵已经起来, 高温回退也结束了
		}
		return c.write(Action{Reason: fmt.Sprintf("resume after=%ds", after)})
	}

	wasJust := c.justWrote
	c.justWrote = false
	c.round++

	// 离开场景: 名单应用连续 leaveGraceRounds 轮没命中才退出 (切出去回条消息不算)
	if s.AppHit != "" {
		c.appMiss, c.lastHit = 0, s.AppHit
	} else if c.appMiss++; c.appMiss >= leaveGraceRounds {
		a := c.exit("left_scene", false)
		a.Hit = c.lastHit
		return a
	}

	// 高温回退保持: 放在电荷泵计数 / 自适应下限之前, 免得把固件的掉线算到我们头上
	if !c.hotHold && s.CPMA <= cpOffMA && s.TempDeci >= ffcHotDeci {
		c.hotHold, c.hotAt, c.hotCoolSince = true, s.Now, time.Time{}
		return Action{Reason: "hot_hold"}
	}
	if c.hotHold {
		if s.CPMA > cpOnMA {
			after := int(s.Now.Sub(c.hotAt) / time.Second)
			c.hotHold = false
			c.cpLow, c.mismatch, c.levelMoved, c.lastCCL, c.lastDir = 0, 0, false, s.CCL, dirNone
			return c.write(Action{Reason: fmt.Sprintf("hot_resume after=%ds", after)})
		}
		// 降到 48C 以下固件可能已恢复快充, 电荷泵仍没回来且电池在放电: 目标可能太低, 继续往上调
		// (48C 以上固件切断电荷泵, 写了也没用)
		if s.TempDeci < ffcHotDeci && s.BattUA < -deadbandUA && c.target < c.cap {
			c.target = clamp(c.target+stepUA, c.floor, c.cap)
			c.lastDir = dirUp
			return c.write(Action{})
		}
		if s.TempDeci >= hotReleaseDeci {
			c.hotCoolSince = time.Time{}
		} else if c.hotCoolSince.IsZero() {
			c.hotCoolSince = s.Now
		} else if s.Now.Sub(c.hotCoolSince) >= hotGiveUp {
			return c.exit("cp_gone", false)
		}
		return Action{}
	}

	if s.CPMA <= cpOffMA {
		c.cpLow++
	} else {
		c.cpLow = 0
	}
	if c.cpLow >= cpGoneExitSamples && c.target == c.cap {
		return c.exit("cp_gone", false)
	}

	// 外部改写: 读回不是我们写的值。刚写入那一轮读回可能还是旧值, 不判定;
	// 读失败 (sysfs 返回 0) 不判定, 否则 cap 会变成 0。
	// 档位变化本身不说明上限是多少 (实测换档时 FCC 读回常常不变), 只是让下一个
	// 外来读回值立即生效, 不必再等 extMismatchRounds 轮。
	if s.CCL != c.lastCCL {
		c.levelMoved = true
		c.lastCCL = s.CCL
	}
	external := false
	if !wasJust && s.FCC > 0 {
		if s.FCC != c.lastWritten {
			c.mismatch++
		} else {
			c.mismatch = 0
		}
		if c.mismatch >= extMismatchRounds || (c.levelMoved && c.mismatch > 0) {
			external = true
			c.levelMoved = false
		}
	}
	reason := ""
	if external {
		c.mismatch = 0
		if s.FCC < c.cap {
			c.cap = s.FCC
		}
		if c.cap < c.floor {
			return c.exit("cap_below_floor", true)
		}
		c.lastWritten = s.FCC // 让下面重新写回我们的目标
		reason = "external"
	}

	// 自适应下限: 是我们刚调低导致掉出直充 (调低后 cpDropSamples 轮内)
	if c.cpLow >= cpDropSamples && c.lastDir == dirDown && c.round-c.downRound <= cpDropSamples {
		c.floor = c.target + floorBumpUA
		if c.floor > c.cap {
			return c.exit("floor_over_cap", true)
		}
		c.target = c.floor
		c.cpLow = 0
		c.lastDir = dirUp
		return c.write(Action{Reason: "floor_raised"})
	}

	// 闭环调节
	switch {
	case s.BattUA > deadbandUA:
		c.target -= stepUA
	case s.BattUA < -deadbandUA:
		c.target += stepUA
	}
	c.target = clamp(c.target, c.floor, c.cap)
	if c.target != c.lastWritten {
		if c.target < c.lastWritten {
			c.lastDir = dirDown
			c.downRound = c.round
		} else {
			c.lastDir = dirUp
		}
		return c.write(Action{Reason: reason})
	}
	return Action{Reason: reason}
}

// Exit 强制退出旁路 (收到 SIGTERM 等), 返回恢复用的 Action; 不在旁路中时返回空 Action。
func (c *Controller) Exit(reason string) Action {
	if !c.active {
		return Action{}
	}
	return c.exit(reason, false)
}

// AbortEnter: I/O 层没能完成进入 (状态文件写不进去), 当作没进入, 本次插电不再尝试。
func (c *Controller) AbortEnter() {
	c.active, c.suspended, c.hotHold = false, false, false
	c.eligibleRun = 0
	c.blocked = true
}

func (c *Controller) write(a Action) Action {
	a.Write = true
	a.FCC = c.target
	c.lastWritten = c.target
	c.justWrote = true
	return a
}

// exit 放开用户票 (写 releaseUA), 不写回进入前的读数, 见 releaseUA 的说明
func (c *Controller) exit(reason string, block bool) Action {
	c.active, c.suspended, c.hotHold = false, false, false
	c.eligibleRun = 0
	if block {
		c.blocked = true
	}
	return Action{Exit: true, Write: true, FCC: releaseUA, Reason: reason}
}

func clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
