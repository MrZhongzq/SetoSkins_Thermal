package main

import (
	"strings"
	"testing"
	"time"
)

var cfgOn = Config{Enabled: true, EnterDeci: 410, MinSOC: 20}

// hot: 插着小米充电器、电荷泵在工作、电池 46℃, 满足进入条件
func hot() Sample {
	return Sample{Online: true, RealType: "PD_PPS", CPMA: 1500, FCC: 3000000, CCL: 10, TempDeci: 460, SOC: 60,
		AppHit: "top:com.miHoYo.Yuanshen"}
}

// enter 连续喂 3 次 hot, 返回进入旁路后的控制器 (已写 2000000)
func enter(t *testing.T) *Controller {
	t.Helper()
	c := NewController(cfgOn)
	var a Action
	for i := 0; i < 3; i++ {
		a = c.Step(hot())
	}
	if !a.Enter || !a.Write || a.FCC != 2000000 || !c.Active() {
		t.Fatalf("enter: %+v active=%v", a, c.Active())
	}
	return c
}

// settled: 读回已经等于 fcc 的旁路中采样 (写入后的下一轮)
func settled(fcc, battUA int64) Sample {
	s := hot()
	s.FCC = fcc
	s.BattUA = battUA
	return s
}

func TestStepEntersAfterThreeEligible(t *testing.T) {
	c := NewController(cfgOn)
	for i := 0; i < 2; i++ {
		if a := c.Step(hot()); a.Enter || a.Write {
			t.Fatalf("step %d entered early: %+v", i, a)
		}
	}
	if a := c.Step(hot()); !a.Enter || a.FCC != 2000000 {
		t.Fatalf("third step: %+v", a)
	}
	if c.Interval().Seconds() != 3 {
		t.Fatalf("active interval %v", c.Interval())
	}
}

func TestStepNotEligible(t *testing.T) {
	breaks := map[string]func(*Sample, *Config){
		"qc":        func(s *Sample, c *Config) { s.RealType = "HVDCP_3" },
		"plain_pd":  func(s *Sample, c *Config) { s.RealType = "PD" },
		"cp_290":    func(s *Sample, c *Config) { s.CPMA = 290 },
		"temp_409":  func(s *Sample, c *Config) { s.TempDeci = 409 },
		"soc_19":    func(s *Sample, c *Config) { s.SOC = 19 },
		"scene":     func(s *Sample, c *Config) { s.SceneBypass = true },
		"legacy":    func(s *Sample, c *Config) { c.LegacyOn = true },
		"disabled":  func(s *Sample, c *Config) { c.Enabled = false },
		"unplugged": func(s *Sample, c *Config) { s.Online = false },
	}
	for name, brk := range breaks {
		cfg := cfgOn
		s := hot()
		brk(&s, &cfg)
		c := NewController(cfg)
		for i := 0; i < 5; i++ {
			if a := c.Step(s); a.Enter || a.Write {
				t.Errorf("%s: entered: %+v", name, a)
				break
			}
		}
		if c.Interval().Seconds() != 10 {
			t.Errorf("%s: idle interval %v", name, c.Interval())
		}
	}
}

func TestStepEligibilityMustBeConsecutive(t *testing.T) {
	c := NewController(cfgOn)
	c.Step(hot())
	c.Step(hot())
	cool := hot()
	cool.TempDeci = 400
	c.Step(cool)
	if a := c.Step(hot()); a.Enter {
		t.Fatal("counter should reset after an ineligible sample")
	}
}

func TestStepNoEnterWhenCapBelowFloor(t *testing.T) {
	c := NewController(cfgOn)
	s := hot()
	s.FCC = 1500000 // Scene 残留 / 温控压得很低
	var a Action
	for i := 0; i < 3; i++ {
		a = c.Step(s)
	}
	if a.Enter || a.Write || c.Active() {
		t.Fatalf("must not enter: %+v", a)
	}
	if a.Reason == "" {
		t.Fatal("should report why it did not enter")
	}
	// 只提示一次: 本次插电期间不再反复判定 (否则每 30 秒一条日志 / 一个 Toast)
	for i := 0; i < 9; i++ {
		if x := c.Step(s); x.Reason != "" || x.Enter {
			t.Fatalf("repeated after the first report: %+v", x)
		}
	}
	off := s
	off.Online = false
	c.Step(off)
	var again Action
	for i := 0; i < 3; i++ {
		again = c.Step(s)
	}
	if again.Reason == "" {
		t.Fatal("re-plug should allow one new report")
	}
}

func TestStepDeadbandAndSteps(t *testing.T) {
	c := enter(t)
	if a := c.Step(settled(2000000, 100000)); a.Write {
		t.Fatalf("inside deadband wrote: %+v", a)
	}
	if a := c.Step(settled(2000000, 300000)); !a.Write || a.FCC != 1800000 {
		t.Fatalf("charging should lower target: %+v", a)
	}
	// 读回滞后: 仍是 2000000
	if a := c.Step(settled(2000000, -300000)); !a.Write || a.FCC != 2000000 {
		t.Fatalf("draining should raise target: %+v", a)
	}
}

func TestStepClampsToCapAndFloor(t *testing.T) {
	c := enter(t)
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		a := c.Step(settled(last, -500000))
		if a.Write {
			last = a.FCC
		}
	}
	if last != 3000000 {
		t.Fatalf("should stop at cap 3000000, got %d", last)
	}
	for i := 0; i < 15; i++ {
		a := c.Step(settled(last, 500000))
		if a.Write {
			last = a.FCC
		}
	}
	if last != 1600000 {
		t.Fatalf("should stop at floor 1600000, got %d", last)
	}
}

func TestStepWriteLagIsNotExternal(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 300000)) // 写 1800000
	// 写入后的下一轮, 读回仍是旧值 2000000; 再下一轮才是 1800000
	c.Step(settled(2000000, 0))
	c.Step(settled(1800000, 0))
	// 之后持续放电, 应能一直抬到原上限 3000000, 说明 cap 没被误降
	last := int64(1800000)
	for i := 0; i < 10; i++ {
		if a := c.Step(settled(last, -500000)); a.Write {
			last = a.FCC
		}
	}
	if last != 3000000 {
		t.Fatalf("cap wrongly lowered, reached %d", last)
	}
}

func TestStepExternalRewriteLowersCap(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 0))
	s := settled(2500000, 0)
	s.CCL = 11 // mi_thermald 换档
	c.Step(s)
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		x := settled(last, -500000)
		x.CCL = 11
		if a := c.Step(x); a.Write {
			if a.FCC > 2500000 {
				t.Fatalf("wrote %d above new cap 2500000", a.FCC)
			}
			last = a.FCC
		}
	}
	x := settled(last, 0)
	x.CCL = 11
	x.TempDeci = 399 // 退出 (拔线现在先挂起, 见 TestSuspend*)
	if a := c.Step(x); !a.Exit || a.FCC != releaseUA {
		t.Fatalf("exit releases the user vote, not min(fcc0, cap): %+v", a)
	}
}

func TestStepExternalByPersistentMismatch(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 0))
	c.Step(settled(2200000, 0)) // 第 1 轮不一致
	c.Step(settled(2200000, 0)) // 第 2 轮不一致 -> 外部改写, cap=2200000
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		if a := c.Step(settled(2200000, -500000)); a.Write {
			last = a.FCC
		}
	}
	if last != 2200000 {
		t.Fatalf("cap should follow external value 2200000, got %d", last)
	}
}

func TestStepAdaptiveFloor(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 300000)) // 调低到 1800000
	low := settled(1800000, 0)
	low.CPMA = 50
	c.Step(low)
	a := c.Step(low)
	if !a.Write || a.FCC != 2200000 {
		t.Fatalf("adaptive floor should write target+400000=2200000: %+v", a)
	}
	last := int64(2200000)
	for i := 0; i < 10; i++ {
		if a := c.Step(settled(last, 500000)); a.Write {
			last = a.FCC
		}
	}
	if last != 2200000 {
		t.Fatalf("must not go below raised floor 2200000, got %d", last)
	}
}

func TestStepFloorOverCapExitsAndBlocks(t *testing.T) {
	c := NewController(cfgOn)
	s := hot()
	s.FCC = 1800000
	for i := 0; i < 3; i++ {
		c.Step(s)
	}
	if !c.Active() {
		t.Fatal("should enter with cap 1800000")
	}
	c.Step(settled(1800000, 300000)) // 调低到 1600000
	low := settled(1600000, 0)
	low.FCC = 1600000
	low.CPMA = 50
	c.Step(low)
	a := c.Step(low) // floor = 2000000 > cap 1800000
	if !a.Exit || a.Reason != "floor_over_cap" || a.FCC != releaseUA {
		t.Fatalf("want exit floor_over_cap releasing the user vote: %+v", a)
	}
	for i := 0; i < 5; i++ {
		if x := c.Step(s); x.Enter {
			t.Fatal("blocked for the rest of this plug session")
		}
	}
	off := s
	off.Online = false
	c.Step(off)
	var e Action
	for i := 0; i < 3; i++ {
		e = c.Step(s)
	}
	if !e.Enter {
		t.Fatal("re-plug should clear the block")
	}
}

func TestStepExitReasons(t *testing.T) {
	cases := map[string]func(*Sample){
		"low_soc": func(s *Sample) { s.SOC = 19 },
		"scene":   func(s *Sample) { s.SceneBypass = true },
		"cooled":  func(s *Sample) { s.TempDeci = 399 },
	}
	for want, brk := range cases {
		c := enter(t)
		s := settled(2000000, 0)
		brk(&s)
		a := c.Step(s)
		if !a.Exit || a.Reason != want || a.FCC != releaseUA || c.Active() {
			t.Errorf("%s: %+v active=%v", want, a, c.Active())
		}
	}
}

func TestStepCooledHysteresis(t *testing.T) {
	c := enter(t)
	s := settled(2000000, 0)
	s.TempDeci = 400 // X-1 = 40.0℃, 还没低于它
	if a := c.Step(s); a.Exit {
		t.Fatalf("40.0℃ must not exit: %+v", a)
	}
}

func TestStepConfigDisabledExits(t *testing.T) {
	c := enter(t)
	c.SetConfig(Config{Enabled: false, EnterDeci: 410, MinSOC: 20})
	if a := c.Step(settled(2000000, 0)); !a.Exit || a.Reason != "config" {
		t.Fatalf("%+v", a)
	}
	c = enter(t)
	c.SetConfig(Config{Enabled: true, EnterDeci: 410, MinSOC: 20, LegacyOn: true})
	if a := c.Step(settled(2000000, 0)); !a.Exit || a.Reason != "config" {
		t.Fatalf("legacy on: %+v", a)
	}
}

func TestStepCpGoneAtCap(t *testing.T) {
	c := enter(t)
	last := int64(2000000)
	for i := 0; i < 10; i++ { // 抬到 cap
		if a := c.Step(settled(last, -500000)); a.Write {
			last = a.FCC
		}
	}
	gone := settled(3000000, 0)
	gone.CPMA = 80
	for i := 0; i < 2; i++ {
		if a := c.Step(gone); a.Exit || a.Write {
			t.Fatalf("cp low at cap, early action: %+v", a)
		}
	}
	if a := c.Step(gone); !a.Exit || a.Reason != "cp_gone" {
		t.Fatalf("third low sample at cap should exit cp_gone: %+v", a)
	}
}

func TestStepExitReleasesVote(t *testing.T) {
	c := enter(t)
	s := settled(2000000, 0)
	s.TempDeci = 399
	if a := c.Step(s); a.FCC != releaseUA {
		t.Fatalf("exit must release the user vote: %+v", a)
	}
}

// C1: FCC 节点读失败 (sysfs 返回 0) 不能当成外部改写, 否则 cap=0、退出时把 FCC 写成 0
func TestStepReadFailureIsNotExternal(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 0))
	for i := 0; i < 3; i++ {
		if a := c.Step(settled(0, 0)); a.Exit || (a.Write && a.FCC <= 0) {
			t.Fatalf("read failure round %d: %+v", i, a)
		}
	}
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		if a := c.Step(settled(last, -500000)); a.Write {
			last = a.FCC
		}
	}
	if last != 3000000 {
		t.Fatalf("cap must survive read failures, reached %d", last)
	}
	x := settled(last, 0)
	x.TempDeci = 399
	if a := c.Step(x); !a.Exit || a.FCC != releaseUA {
		t.Fatalf("exit must release the user vote: %+v", a)
	}
}

// C1: 进入那一刻 FCC 读失败, 不进入, 也不拉黑本次插电
func TestStepReadFailureAtEntryDoesNotBlock(t *testing.T) {
	c := NewController(cfgOn)
	s := hot()
	s.FCC = 0
	for i := 0; i < 3; i++ {
		if a := c.Step(s); a.Enter || a.Write || a.Reason != "" {
			t.Fatalf("must not act on failed read: %+v", a)
		}
	}
	var a Action
	for i := 0; i < 3; i++ {
		a = c.Step(hot())
	}
	if !a.Enter || a.FCC0 != 3000000 {
		t.Fatalf("should enter once the read works, carrying fcc0: %+v", a)
	}
}

// C2: 换档后读回仍是我们自己写的值 (实测 ccl 0→10 时 FCC 读回不变), 不能拿它当上限
func TestStepLevelChangeWithOwnReadbackKeepsCap(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 0))
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		x := settled(last, -500000)
		x.CCL = 11 + i%2 // 高温时 mi_thermald 频繁换档
		if a := c.Step(x); a.Write {
			last = a.FCC
		}
	}
	if last != 3000000 {
		t.Fatalf("level changes must not pull cap down to our own target, reached %d", last)
	}
}

// C2: 换档后读回滞后一轮才出现固件的新值, 出现时立即采用 (不必再等两轮)
func TestStepLevelChangeTakesFirstForeignReadback(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 0))
	x := settled(2000000, 0)
	x.CCL = 11
	c.Step(x) // 读回还是我们的值
	y := settled(2500000, 0)
	y.CCL = 11
	c.Step(y) // 固件的新值: cap=2500000
	last := int64(2000000)
	for i := 0; i < 10; i++ {
		z := settled(last, -500000)
		z.CCL = 11
		if a := c.Step(z); a.Write {
			if a.FCC > 2500000 {
				t.Fatalf("wrote %d above new cap 2500000", a.FCC)
			}
			last = a.FCC
		}
	}
	if last != 2500000 {
		t.Fatalf("should reach new cap 2500000, got %d", last)
	}
}

// I3: 自适应下限只针对「刚调低就掉出直充」; 很久以前的一次调低不算
func TestStepAdaptiveFloorNeedsRecentDown(t *testing.T) {
	c := enter(t)
	c.Step(settled(2000000, 300000)) // 调低到 1800000
	for i := 0; i < 6; i++ {
		c.Step(settled(1800000, 0)) // 死区内, 不再调整
	}
	low := settled(1800000, 0)
	low.CPMA = 50
	for i := 0; i < 2; i++ {
		if a := c.Step(low); a.Reason == "floor_raised" || a.Exit {
			t.Fatalf("stale down step must not raise the floor: %+v", a)
		}
	}
}

func TestStepNoEnterWithoutAppHit(t *testing.T) {
	c := NewController(cfgOn)
	s := hot()
	s.AppHit = ""
	for i := 0; i < 5; i++ {
		if a := c.Step(s); a.Enter || a.Write {
			t.Fatalf("entered without app hit: %+v", a)
		}
	}
}

func TestEnterCarriesHit(t *testing.T) {
	c := NewController(cfgOn)
	var a Action
	for i := 0; i < 3; i++ {
		a = c.Step(hot())
	}
	if !a.Enter || a.Hit != "top:com.miHoYo.Yuanshen" {
		t.Fatalf("enter action: %+v", a)
	}
}

func TestNeedsApp(t *testing.T) {
	c := NewController(cfgOn)
	s := hot()
	s.AppHit = ""
	if !c.NeedsApp(s) {
		t.Error("all other conditions met: should need app check")
	}
	cold := s
	cold.TempDeci = 399
	if c.NeedsApp(cold) {
		t.Error("too cold: no need to check apps")
	}
	off := s
	off.Online = false
	if c.NeedsApp(off) {
		t.Error("unplugged: no need to check apps")
	}
	c = enter(t)
	if !c.NeedsApp(cold) {
		t.Error("active: always check apps")
	}
}

func missed() Sample {
	s := settled(2000000, 0)
	s.AppHit = ""
	return s
}

func TestLeftSceneAfterGrace(t *testing.T) {
	c := enter(t)
	for i := 1; i < leaveGraceRounds; i++ {
		if a := c.Step(missed()); a.Exit {
			t.Fatalf("round %d exited early: %+v", i, a)
		}
	}
	a := c.Step(missed())
	if !a.Exit || a.Reason != "left_scene" || a.Hit != "top:com.miHoYo.Yuanshen" || a.FCC != releaseUA {
		t.Fatalf("expected left_scene exit: %+v", a)
	}
	if leaveGraceRounds*activeInterval != 30*time.Second {
		t.Fatalf("grace must be 30s, got %v", leaveGraceRounds*activeInterval)
	}
}

func TestLeftSceneGraceResets(t *testing.T) {
	c := enter(t)
	for i := 0; i < leaveGraceRounds-1; i++ {
		if a := c.Step(missed()); a.Exit {
			t.Fatalf("exited: %+v", a)
		}
	}
	if a := c.Step(settled(2000000, 0)); a.Exit {
		t.Fatalf("hit round exited: %+v", a)
	}
	for i := 0; i < leaveGraceRounds-1; i++ {
		if a := c.Step(missed()); a.Exit {
			t.Fatalf("grace should have reset, exited at %d: %+v", i, a)
		}
	}
}

func TestReenterAfterLeftScene(t *testing.T) {
	c := enter(t)
	for i := 0; i < leaveGraceRounds; i++ {
		c.Step(missed())
	}
	if c.Active() {
		t.Fatal("should have left")
	}
	var a Action
	for i := 0; i < 3; i++ {
		a = c.Step(hot())
	}
	if !a.Enter {
		t.Fatalf("left_scene must not block re-entry: %+v", a)
	}
}

// 驱动对 FCC 取各方投票 (温控档位 / 阶梯充电 / 高温保护 / 用户写入) 的最小值, 读数就是这个最小值。
// 退出时写回进入前的读数等于凭空加一张用户票, 之后温控降档也放不开 (2026-12-14 真机: 退出写 3A 后
// ccl 10→2 本该 12A, 读数一直 3A, 要拔线才恢复)。退出必须把用户票写成上限 releaseUA。
func TestExitReleasesUserVote(t *testing.T) {
	c := enter(t)
	cold := settled(2000000, 0)
	cold.TempDeci = 399
	a := c.Step(cold)
	if !a.Exit || a.FCC != releaseUA {
		t.Fatalf("exit must write releaseUA (%d), got %+v", releaseUA, a)
	}
	if c.Exit("stop").Write {
		t.Fatal("not active any more: Exit must be a no-op")
	}
}

// ---- 短暂断开时挂起 (docs/superpowers/specs/2026-12-21-bypass-flap-tolerance-design.md) ----

func at(s Sample, sec int) Sample {
	s.Now = time.Unix(1000+int64(sec), 0)
	return s
}

// offline: 旁路中拔线那一轮 (接口接触不良)
func offline(sec int) Sample {
	s := settled(2000000, 0)
	s.Online, s.CPMA, s.RealType = false, 0, "Unknown"
	return at(s, sec)
}

func TestSuspendOnShortUnplugThenResume(t *testing.T) {
	c := enter(t)
	a := c.Step(offline(0))
	if a.Exit || a.Write || !strings.HasPrefix(a.Reason, "suspend reason=unplugged") {
		t.Fatalf("short unplug must suspend, not exit: %+v", a)
	}
	if !c.Active() || !c.Suspended() || c.Interval() != time.Second {
		t.Fatalf("suspended: active=%v suspended=%v interval=%v", c.Active(), c.Suspended(), c.Interval())
	}
	a = c.Step(at(settled(6000000, 0), 5)) // 重连后读数是驱动默认值
	if !a.Write || a.FCC != 2000000 || a.Reason != "resume after=5s" {
		t.Fatalf("resume must rewrite the target at once: %+v", a)
	}
	if c.Suspended() || c.Interval() != 3*time.Second {
		t.Fatalf("after resume: suspended=%v interval=%v", c.Suspended(), c.Interval())
	}
}

func TestSuspendOnNotPPS(t *testing.T) {
	c := enter(t)
	s := settled(2000000, 0)
	s.RealType, s.CPMA = "DCP", 0
	if a := c.Step(at(s, 0)); a.Exit || !strings.HasPrefix(a.Reason, "suspend reason=not_pps") {
		t.Fatalf("DCP blip must suspend: %+v", a)
	}
}

func TestSuspendExpiresAfterGrace(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	if a := c.Step(offline(14)); a.Exit {
		t.Fatalf("14s is within grace: %+v", a)
	}
	a := c.Step(offline(15))
	if !a.Exit || a.Reason != "unplugged" || a.FCC != releaseUA || c.Active() {
		t.Fatalf("15s must exit unplugged: %+v active=%v", a, c.Active())
	}
}

func TestSuspendExpiresWhenPPSNeverReturns(t *testing.T) {
	c := enter(t)
	s := settled(2000000, 0)
	s.RealType, s.CPMA = "DCP", 0
	c.Step(at(s, 0))
	s.RealType = "HVDCP_3"
	a := c.Step(at(s, 15))
	if !a.Exit || a.Reason != "not_pps" || a.FCC != releaseUA {
		t.Fatalf("must exit not_pps after grace: %+v", a)
	}
	if a := c.Step(at(s, 16)); a.Write {
		t.Fatalf("no writes after leaving: %+v", a)
	}
}

func TestSuspendWaitsForChargePump(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	back := settled(6000000, 0)
	back.CPMA = 0
	if a := c.Step(at(back, 5)); a.Write || !c.Suspended() {
		t.Fatalf("PPS without charge pump: keep waiting: %+v", a)
	}
	back.CPMA = 1500
	if a := c.Step(at(back, 6)); !a.Write || a.Reason != "resume after=6s" {
		t.Fatalf("resume once the charge pump is up: %+v", a)
	}
}

func TestSuspendStillExitsWhenCooled(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	cold := offline(3)
	cold.TempDeci = 399
	if a := c.Step(cold); !a.Exit || a.Reason != "cooled" {
		t.Fatalf("cooled while suspended must exit: %+v", a)
	}
}

func TestSuspendFreezesAppMiss(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	for sec := 1; sec <= 12; sec++ {
		s := offline(sec)
		s.AppHit = ""
		if a := c.Step(s); a.Exit {
			t.Fatalf("1s suspend rounds must not count toward left_scene: %ds %+v", sec, a)
		}
	}
	if a := c.Step(at(settled(6000000, 0), 13)); a.Exit || !a.Write {
		t.Fatalf("resume: %+v", a)
	}
}

func TestSuspendRestartsGraceEachDrop(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	c.Step(at(settled(6000000, 0), 10))
	c.Step(offline(12))
	if a := c.Step(offline(24)); a.Exit {
		t.Fatalf("grace must restart at each drop: %+v", a)
	}
	if a := c.Step(offline(27)); !a.Exit || a.Reason != "unplugged" {
		t.Fatalf("15s after the second drop: %+v", a)
	}
}

func TestResumeIgnoresDriverDefaultReadback(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	c.Step(at(settled(6000000, 0), 5))
	for sec := 6; sec <= 8; sec++ {
		if a := c.Step(at(settled(2000000, 0), sec)); a.Reason == "external" {
			t.Fatalf("driver default readback must not count as external: %+v", a)
		}
	}
	cur := int64(2000000) // 读回等于上一次写入, 持续放电 -> 目标一路抬高, 最高应停在 cap
	for i := 0; i < 15; i++ {
		if a := c.Step(at(settled(cur, -500000), 9+i)); a.Write {
			cur = a.FCC
		}
	}
	if cur != 3000000 {
		t.Fatalf("cap must stay 3000000 after resume, reached %d", cur)
	}
}

func TestStopWhileSuspended(t *testing.T) {
	c := enter(t)
	c.Step(offline(0))
	if a := c.Exit("stop"); !a.Exit || !a.Write || a.FCC != releaseUA {
		t.Fatalf("stop while suspended must release: %+v", a)
	}
}

// 审阅 Important 1: 断开前刚调低过, 恢复后电荷泵短暂掉线 (接口松动), 不能当成「我们调低导致掉出直充」去抬下限
func TestResumeDoesNotBlamePreDropStepDown(t *testing.T) {
	c := enter(t)                                // 写了 2000000
	c.Step(at(settled(2000000, -500000), 1))     // 放电 -> 抬到 2200000
	a := c.Step(at(settled(2200000, 500000), 2)) // 充电 -> 调低到 2000000
	if !a.Write || a.FCC != 2000000 {
		t.Fatalf("setup: expected a step down: %+v", a)
	}
	c.Step(offline(3))
	c.Step(at(settled(6000000, 0), 8)) // 恢复, 写回 2000000
	for sec := 9; sec <= 10; sec++ {
		s := at(settled(2000000, 0), sec)
		s.CPMA = 50
		if a := c.Step(s); a.Reason == "floor_raised" || a.Exit {
			t.Fatalf("a charge-pump dip after resume must not raise the floor: %+v", a)
		}
	}
}

// ---- 高温回退保持 (docs/superpowers/specs/2026-12-22-bypass-hot-fallback-design.md) ----

// hotLost: 电池过热、固件关掉快充那一轮 (电荷泵掉线)
func hotLost(sec, temp int) Sample {
	s := at(settled(2000000, 0), sec)
	s.CPMA, s.TempDeci = 50, temp
	return s
}

// stepDown: 进入后先抬一次再调低一次, 让「刚调低过」成立 (自适应下限的前提)
func stepDown(t *testing.T) *Controller {
	t.Helper()
	c := enter(t)
	c.Step(at(settled(2000000, -500000), 1))
	if a := c.Step(at(settled(2200000, 500000), 2)); !a.Write || a.FCC != 2000000 {
		t.Fatalf("setup step down: %+v", a)
	}
	return c
}

func TestHotHoldOnCPLossAt48(t *testing.T) {
	c := stepDown(t)
	if a := c.Step(hotLost(10, 480)); a.Reason != "hot_hold" || a.Write || a.Exit {
		t.Fatalf("CP loss at 48.0C must hold: %+v", a)
	}
	for _, sec := range []int{13, 16} {
		if a := c.Step(hotLost(sec, 482)); a.Reason == "floor_raised" || a.Exit {
			t.Fatalf("hot fallback must not raise the floor or exit: %+v", a)
		}
	}
}

func TestHotHoldResumesWhenCPReturns(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	back := at(settled(2000000, 0), 40)
	back.TempDeci = 476
	if a := c.Step(back); !a.Write || a.FCC != 2000000 || a.Reason != "hot_resume after=30s" {
		t.Fatalf("resume once CP is back: %+v", a)
	}
}

func TestHotHoldGivesUpUnblocked(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	for _, sec := range []int{20, 49} {
		if a := c.Step(hotLost(sec, 469)); a.Exit {
			t.Fatalf("%ds: still within the give-up window: %+v", sec, a)
		}
	}
	a := c.Step(hotLost(50, 469))
	if !a.Exit || a.Reason != "cp_gone" || a.FCC != releaseUA {
		t.Fatalf("give up as cp_gone after 30s cool without CP: %+v", a)
	}
	var e Action
	for i := 0; i < 3; i++ {
		e = c.Step(hot())
	}
	if !e.Enter {
		t.Fatalf("giving up must not block re-entry: %+v", e)
	}
}

func TestHotHoldCoolTimerResets(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	for _, s := range []Sample{hotLost(20, 469), hotLost(40, 475), hotLost(45, 469), hotLost(74, 469)} {
		if a := c.Step(s); a.Exit {
			t.Fatalf("cool timer must restart after re-heating: %+v", a)
		}
	}
	if a := c.Step(hotLost(75, 469)); !a.Exit {
		t.Fatalf("30s after the second cool-down: %+v", a)
	}
}

func TestHotHoldBeatsFloorRaiseAcrossThreshold(t *testing.T) {
	c := stepDown(t)
	if a := c.Step(hotLost(10, 479)); a.Reason == "floor_raised" {
		t.Fatalf("one low sample must not raise the floor: %+v", a)
	}
	if a := c.Step(hotLost(13, 480)); a.Reason != "hot_hold" {
		t.Fatalf("at 48.0C the CP loss is the firmware's, must hold: %+v", a)
	}
}

func TestSuspendResumeClearsHotHold(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	c.Step(offline(20))
	if a := c.Step(at(settled(6000000, 0), 25)); !a.Write {
		t.Fatalf("resume from suspend: %+v", a)
	}
	if a := c.Step(hotLost(28, 460)); a.Reason == "hot_hold" || c.hotHold {
		t.Fatalf("suspend resume must clear the hot hold: %+v hold=%v", a, c.hotHold)
	}
}

func TestHotHoldStillLeavesScene(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	var a Action
	for i := 0; i < leaveGraceRounds; i++ {
		s := hotLost(13+3*i, 482)
		s.AppHit = ""
		a = c.Step(s)
	}
	if !a.Exit || a.Reason != "left_scene" {
		t.Fatalf("leaving the game still exits while holding: %+v", a)
	}
}

// 审阅 Important 1: 降到 48C 以下、固件可能已恢复快充, 但电荷泵没回来且电池在放电 ->
// 我们的目标可能太低, 保持中也要往上调; 48C 以上固件切断电荷泵, 不写
func TestHotHoldRaisesTargetBelow48WhenDischarging(t *testing.T) {
	c := stepDown(t) // 目标 2000000
	c.Step(hotLost(10, 480))
	s := hotLost(20, 485)
	s.BattUA = -1200000
	if a := c.Step(s); a.Write {
		t.Fatalf("at >=48C the firmware cut the CP: no writes: %+v", a)
	}
	s = hotLost(23, 475)
	s.BattUA = -1200000
	if a := c.Step(s); !a.Write || a.FCC != 2200000 || !c.hotHold {
		t.Fatalf("below 48C with CP absent and discharging: raise target, keep holding: %+v hold=%v", a, c.hotHold)
	}
}

// 审阅 Important 2: 保持中接口抖动, 重连后固件仍在回退 (电荷泵没起来) -> 写回限流, 回到保持, 不在 15 秒后退出
func TestFlapDuringHotHoldKeepsHolding(t *testing.T) {
	c := stepDown(t)
	c.Step(hotLost(10, 480))
	c.Step(offline(12))
	back := hotLost(14, 476)
	if a := c.Step(back); !a.Write || a.FCC != 2000000 || c.Suspended() || !c.hotHold {
		t.Fatalf("reconnect while holding: rewrite our vote, back to the hold: %+v susp=%v hold=%v", a, c.Suspended(), c.hotHold)
	}
	if a := c.Step(hotLost(30, 476)); a.Exit {
		t.Fatalf("must not time out as unplugged: %+v", a)
	}
}
