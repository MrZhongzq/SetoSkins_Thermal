package main

import "testing"

var cfgOn = Config{Enabled: true, EnterDeci: 410, MinSOC: 20}

// hot: 插着小米充电器、电荷泵在工作、电池 46℃, 满足进入条件
func hot() Sample {
	return Sample{Online: true, RealType: "PD_PPS", CPMA: 1500, FCC: 3000000, CCL: 10, TempDeci: 460, SOC: 60}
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
	x.Online = false
	if a := c.Step(x); !a.Exit || a.FCC != 2500000 {
		t.Fatalf("exit should restore min(fcc0, cap)=2500000: %+v", a)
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
	if !a.Exit || a.Reason != "floor_over_cap" || a.FCC != 1800000 {
		t.Fatalf("want exit floor_over_cap restoring 1800000: %+v", a)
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
		"unplugged": func(s *Sample) { s.Online = false },
		"not_pps":   func(s *Sample) { s.RealType = "HVDCP_3" },
		"low_soc":   func(s *Sample) { s.SOC = 19 },
		"scene":     func(s *Sample) { s.SceneBypass = true },
		"cooled":    func(s *Sample) { s.TempDeci = 399 },
	}
	for want, brk := range cases {
		c := enter(t)
		s := settled(2000000, 0)
		brk(&s)
		a := c.Step(s)
		if !a.Exit || a.Reason != want || a.FCC != 3000000 || c.Active() {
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

func TestStepExitRestoresMinFcc0Cap(t *testing.T) {
	c := enter(t)
	s := settled(2000000, 0)
	s.Online = false
	if a := c.Step(s); a.FCC != 3000000 {
		t.Fatalf("restore fcc0 when cap unchanged: %+v", a)
	}
}
