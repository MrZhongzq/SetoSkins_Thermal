package main

import (
	"fmt"
	"os"
	"time"

	"seto/internal/sysfs"
)

const (
	fccNode    = "/sys/class/power_supply/battery/constant_charge_current"
	cfgRecheck = 30 * time.Second
)

// Runner 把 Controller 接到真实 (或测试里模拟的) 设备上。
type Runner struct {
	Sys       sysfs.Sys
	StatePath string                 // /data/adb/SetoSkins/bypass_state
	FlagPath  string                 // /dev/seto_bypass, 旁路中为 1, 供 Seto_desc 显示
	LogPath   string                 // <模块根>/bypass.log
	CfgPath   string                 // <模块根>/旁路充电配置.prop
	ListPath  string                 // <模块根>/旁路充电名单.prop, 只有名单应用在前台 / 投屏时才进入
	Dumpsys   func() (string, error) // `dumpsys display` 的输出; nil 时视为没有虚拟屏
	Minus     int                    // current_now 符号约定, 见 sysfs.ReadMinus
	Now       func() time.Time
	Sleep     func(time.Duration) // 主程序里会被 stop 打断
	Notify    func(string)        // 进入 / 退出时弹 Toast; nil 时不弹
}

func toSample(raw sysfs.ChargerRaw, minus int) Sample {
	return Sample{
		Online: raw.Online, RealType: raw.RealType, CPMA: raw.CPMA, FCC: raw.FCC, CCL: raw.CCL,
		TempDeci: raw.TempDeci, SOC: raw.SOC, BattUA: raw.CurrentUA * int64(minus), SceneBypass: raw.SceneBypass,
	}
}

func (r *Runner) logf(s string) {
	// 静态编译的 Go 在安卓上读不到系统时区, 统一记 UTC 并标明, 免得看日志时误会
	AppendLog(r.LogPath, r.Now().UTC().Format("2006-01-02 15:04:05")+"Z "+s)
}

// Run: 先恢复上次残留, 功能不可用就返回; 否则常驻, stop 关闭时若在旁路中先恢复再返回。
func (r *Runner) Run(stop <-chan struct{}) error {
	Recover(r.Sys, r.StatePath, r.logf)
	os.Remove(r.FlagPath)
	cfg := LoadConfig(r.CfgPath)
	if !cfg.Enabled || cfg.LegacyOn {
		return nil
	}
	ctrl := NewController(cfg)
	det := &AppDetector{Sys: r.Sys, Dumpsys: r.Dumpsys, Now: r.Now}
	apps := LoadPkgList(r.ListPath)
	emptyLogged := false
	checkList := func() {
		if len(apps) > 0 {
			emptyLogged = false
		} else if cfg.Enabled && !cfg.LegacyOn && !emptyLogged {
			emptyLogged = true
			r.logf("list_empty: 旁路充电名单为空, 闭环旁路不会进入")
		}
	}
	checkList()
	var mode os.FileMode = 0444
	lastCfg := r.Now()
	for {
		select {
		case <-stop:
			if ctrl.Active() {
				r.apply(ctrl.Exit("stop"), Sample{}, cfg, &mode)
			}
			return nil
		default:
		}
		if r.Now().Sub(lastCfg) >= cfgRecheck {
			lastCfg = r.Now()
			cfg = LoadConfig(r.CfgPath)
			ctrl.SetConfig(cfg)
			apps = LoadPkgList(r.ListPath)
			checkList()
		}
		if !ctrl.Active() && statePending(r.StatePath) {
			// 上次退出时恢复失败: 先重试, 成功前不进入 (否则会把旁路值当成原值存下来)
			if st, _, err := restoreState(r.Sys, r.StatePath); err == nil {
				r.logf(fmt.Sprintf("recover (retry) fcc=%d mode=%o", st.FCC0, st.Mode))
			} else {
				r.Sleep(ctrl.Interval())
				continue
			}
		}
		s := toSample(r.Sys.ReadCharger(), r.Minus)
		s.Now = r.Now() // 挂起计时用; 缺了它挂起永不超时
		if ctrl.NeedsApp(s) {
			s.AppHit = det.Hit(apps, ctrl.Active())
		}
		if !r.apply(ctrl.Step(s), s, cfg, &mode) {
			ctrl.AbortEnter()
		}
		if !ctrl.Active() && (!cfg.Enabled || cfg.LegacyOn) {
			return nil // 配置关闭: 已退出并恢复
		}
		r.Sleep(ctrl.Interval())
	}
}

// apply 执行控制器的 Action。返回 false 表示进入没能完成 (状态文件写不进去),
// 此时什么都没写, 调用方要 AbortEnter。
func (r *Runner) apply(a Action, s Sample, cfg Config, mode *os.FileMode) bool {
	if a.Enter {
		if m, err := r.Sys.Mode(fccNode); err == nil {
			*mode = m
		}
		// 先存恢复依据再动 FCC: 存不下就不进入, 否则被 kill -9 后没法恢复
		if err := SaveState(r.StatePath, State{FCC0: a.FCC0, Mode: *mode}); err != nil {
			r.logf("enter_aborted: save state failed: " + err.Error())
			return false
		}
		os.WriteFile(r.FlagPath, []byte("1"), 0644)
	}
	var werr error
	if a.Write {
		if werr = r.Sys.WriteInt(fccNode, a.FCC); werr != nil {
			r.logf(fmt.Sprintf("write fcc=%d failed: %v", a.FCC, werr))
		}
	}
	if a.Exit {
		r.Sys.Chmod(fccNode, *mode)
		if werr == nil {
			os.Remove(r.StatePath) // 恢复失败时留着, 下一轮重试
		}
		os.Remove(r.FlagPath)
	}
	if text := toastText(a, s, cfg); text != "" && r.Notify != nil {
		r.Notify(text)
	}
	if a.Reason != "" {
		line := fmt.Sprintf("%s fcc=%d batt=%dmA cp=%dmA temp=%d.%d soc=%d ccl=%d type=%s",
			a.Reason, a.FCC, s.BattUA/1000, s.CPMA, s.TempDeci/10, s.TempDeci%10, s.SOC, s.CCL, s.RealType)
		if a.Hit != "" {
			line += " hit=" + a.Hit
		}
		r.logf(line)
	}
	return true
}
