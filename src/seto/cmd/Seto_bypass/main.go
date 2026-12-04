// Seto_bypass: 闭环旁路。电池温度达到阈值、且在电荷泵直充 (PD_PPS) 时, 按电池电流闭环调节
// 电池目标电流 (constant_charge_current), 让充电器直接扛住整机负载、电池不进不出。
// 由 lib/seto_launch.sh 的 seto_launch_bins 拉起, seto_stop_all 用 SIGTERM 停止。
// 设计: docs/superpowers/specs/2026-12-04-seto-bypass-design.md
package main

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"seto/internal/sysfs"
)

func moduleRoot() string {
	if exe, err := os.Executable(); err == nil {
		return filepath.Dir(filepath.Dir(exe)) // <模块根>/system/Seto_bypass
	}
	return "/data/adb/modules/SetoSkins"
}

// dumpsysDisplay 取 `dumpsys display` 的输出 (投屏虚拟屏的 owner 与亮灭), 最多等 5 秒。
func dumpsysDisplay() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/system/bin/dumpsys", "display").Output()
	return string(out), err
}

func main() {
	runtime.GOMAXPROCS(1)
	root := moduleRoot()
	// dex 优先用 systemless 挂载出来的路径, 见 toast.go; 都没有时不弹 Toast
	dex := pickDex(mountedDex, filepath.Join(root, moduleDex), stagedDex)
	// 自检: Seto_bypass --toast "文字" 走与正式运行相同的路径弹一条 Toast, 用于排查「为什么不弹」
	if len(os.Args) == 3 && os.Args[1] == "--toast" {
		cmd := toastCommand(dex, os.Args[2])
		if cmd == nil {
			os.Stderr.WriteString("seto_toast.dex 不存在: " + dex + "\n")
			os.Exit(1)
		}
		out, err := cmd.CombinedOutput()
		os.Stdout.Write(out)
		if err != nil {
			os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
		return
	}
	stop := make(chan struct{})
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		<-sig
		close(stop)
	}()
	os.MkdirAll("/data/adb/SetoSkins", 0755)
	r := &Runner{
		Sys:       sysfs.Sys{},
		StatePath: "/data/adb/SetoSkins/bypass_state",
		FlagPath:  "/dev/seto_bypass",
		LogPath:   filepath.Join(root, "bypass.log"),
		CfgPath:   filepath.Join(root, "旁路充电配置.prop"),
		ListPath:  filepath.Join(root, "旁路充电名单.prop"),
		Dumpsys:   dumpsysDisplay,
		Minus:     sysfs.ReadMinus(filepath.Join(root, "system", "minus")),
		Now:       time.Now,
		Notify: func(text string) { // 不等 Toast 进程结束, 不阻塞控制循环
			if cmd := toastCommand(dex, text); cmd != nil && cmd.Start() == nil {
				go cmd.Wait()
			}
		},
		Sleep: func(d time.Duration) { // stop 时立刻醒来, 好在被 kill 前完成恢复
			select {
			case <-stop:
			case <-time.After(d):
			}
		},
	}
	r.Run(stop)
}
