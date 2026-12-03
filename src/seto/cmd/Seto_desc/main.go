// Seto_desc: 常驻刷新 Magisk / KSU 模块简介里的充放电信息。
// 由 lib/seto_launch.sh 的 seto_launch_bins 拉起 (开机在 service.sh 的 wait_until_login 之后, 或 WebUI 热重载)。
// 设计: docs/superpowers/specs/2026-12-03-seto-desc-daemon-design.md
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"seto/internal/sysfs"
)

const cfgRecheck = 30 * time.Second

var defaultManagers = []string{
	"com.topjohnwu.magisk",
	"me.weishu.kernelsu",
	"com.sukisu.ultra",
	"com.rifsxd.ksunext",
	"me.bmax.apatch",
}

func moduleRoot() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(filepath.Dir(exe)) // <模块根>/system/Seto_desc
	}
	return "/data/adb/modules/SetoSkins"
}

// managers 返回管理器包名清单, 加上 Magisk 被隐藏后的随机包名 (查一次, 失败忽略)。
func managers() []string {
	pkgs := append([]string(nil), defaultManagers...)
	out, err := exec.Command("magisk", "--sqlite", "SELECT value FROM strings WHERE key='requester'").Output()
	if err == nil {
		if p := sysfs.ParseRequester(string(out)); p != "" {
			pkgs = append(pkgs, p)
		}
	}
	return pkgs
}

func main() {
	runtime.GOMAXPROCS(1)
	root := moduleRoot()
	cfg := filepath.Join(root, "配置.prop")
	prop := filepath.Join(root, "module.prop")

	if !FeatureEnabled(cfg) {
		WriteDescription(prop, DefaultDescription)
		return
	}
	minus := sysfs.ReadMinus(filepath.Join(root, "system", "minus"))
	pkgs := managers()

	var sys sysfs.Sys
	var sched Scheduler
	lastCfg := time.Now()
	for {
		now := time.Now()
		if now.Sub(lastCfg) >= cfgRecheck {
			lastCfg = now
			if !FeatureEnabled(cfg) {
				WriteDescription(prop, DefaultDescription)
				return
			}
		}
		screen := sys.ScreenOn()
		fg := screen && sys.ManagerForeground(pkgs)
		refresh, next := sched.Decide(now, screen, fg)
		if refresh {
			WriteDescription(prop, Describe(sys.Read(), minus, sys.ReadString("/dev/seto_bypass") == "1"))
		}
		time.Sleep(next)
	}
}
