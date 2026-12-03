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
	StatePath string // /data/adb/SetoSkins/bypass_state
	FlagPath  string // /dev/seto_bypass, 旁路中为 1, 供 Seto_desc 显示
	LogPath   string // <模块根>/bypass.log
	CfgPath   string // <模块根>/旁路充电配置.prop
	Minus     int    // current_now 符号约定, 见 sysfs.ReadMinus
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
		}
		s := toSample(r.Sys.ReadCharger(), r.Minus)
		r.apply(ctrl.Step(s), s, cfg, &mode)
		if !ctrl.Active() && (!cfg.Enabled || cfg.LegacyOn) {
			return nil // 配置关闭: 已退出并恢复
		}
		r.Sleep(ctrl.Interval())
	}
}

func (r *Runner) apply(a Action, s Sample, cfg Config, mode *os.FileMode) {
	if a.Enter {
		fcc0 := r.Sys.ReadInt(fccNode)
		if m, err := r.Sys.Mode(fccNode); err == nil {
			*mode = m
		}
		if err := SaveState(r.StatePath, State{FCC0: fcc0, Mode: *mode}); err != nil {
			r.logf("save state failed: " + err.Error())
		}
		os.WriteFile(r.FlagPath, []byte("1"), 0644)
	}
	if a.Write {
		if err := r.Sys.WriteInt(fccNode, a.FCC); err != nil {
			r.logf(fmt.Sprintf("write fcc=%d failed: %v", a.FCC, err))
		}
	}
	if a.Exit {
		r.Sys.Chmod(fccNode, *mode)
		os.Remove(r.StatePath)
		os.Remove(r.FlagPath)
	}
	if text := toastText(a, s, cfg); text != "" && r.Notify != nil {
		r.Notify(text)
	}
	if a.Reason != "" {
		r.logf(fmt.Sprintf("%s fcc=%d batt=%dmA cp=%dmA temp=%d.%d soc=%d ccl=%d type=%s",
			a.Reason, a.FCC, s.BattUA/1000, s.CPMA, s.TempDeci/10, s.TempDeci%10, s.SOC, s.CCL, s.RealType))
	}
}
