// Package sysfs 读取 (以及在 Seto_bypass 中写入) 充电相关的 sysfs 节点。
// 所有路径都加 Sys.Root 前缀: 设备上为空, 测试里指向临时目录。
package sysfs

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Sys struct{ Root string }

func (s Sys) path(abs string) string { return filepath.Join(s.Root, filepath.FromSlash(abs)) }

// ReadInt 读一个整数节点, 读不到或解析失败返回 0。
func (s Sys) ReadInt(abs string) int64 {
	b, err := os.ReadFile(s.path(abs))
	if err != nil {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// Reading 是一次采样的电池状态。
type Reading struct {
	Capacity  int   // 电量百分比
	TempDeci  int   // 电池温度, 0.1℃
	CurrentUA int64 // current_now 原始值, µA, 符号约定因机型而异
	Plugged   bool  // usb 或 wireless online
}

// ReadString 读一个文本节点, 去掉首尾空白; 读不到返回 ""。
func (s Sys) ReadString(abs string) string {
	b, err := os.ReadFile(s.path(abs))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (s Sys) Read() Reading {
	const ps = "/sys/class/power_supply/"
	return Reading{
		Capacity:  int(s.ReadInt(ps + "battery/capacity")),
		TempDeci:  int(s.ReadInt(ps + "battery/temp")),
		CurrentUA: s.ReadInt(ps + "battery/current_now"),
		Plugged:   s.ReadInt(ps+"usb/online") == 1 || s.ReadInt(ps+"wireless/online") == 1,
	}
}

// ScreenOn: 任一背光亮度 > 0 即亮屏; 没有背光节点的机型一律按亮屏处理。
func (s Sys) ScreenOn() bool {
	nodes, _ := filepath.Glob(s.path("/sys/class/backlight/*/brightness"))
	if len(nodes) == 0 {
		return true
	}
	for _, n := range nodes {
		if b, err := os.ReadFile(n); err == nil {
			if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v > 0 {
				return true
			}
		}
	}
	return false
}

// ManagerForeground: top-app cgroup 里有进程名等于某个包名, 或是它的子进程 (包名:xxx)。
func (s Sys) ManagerForeground(pkgs []string) bool {
	b, err := os.ReadFile(s.path("/dev/cpuset/top-app/cgroup.procs"))
	if err != nil {
		return false
	}
	for _, pid := range strings.Fields(string(b)) {
		cmd, err := os.ReadFile(s.path("/proc/" + pid + "/cmdline"))
		if err != nil {
			continue // 进程已退出
		}
		if i := bytes.IndexByte(cmd, 0); i >= 0 {
			cmd = cmd[:i]
		}
		name := string(cmd)
		for _, p := range pkgs {
			if name == p || strings.HasPrefix(name, p+":") {
				return true
			}
		}
	}
	return false
}

// ReadMinus 读电流符号覆盖文件: 内容为 1 时返回 1, 其余一律 -1 (负为充电)。
func ReadMinus(path string) int {
	b, err := os.ReadFile(path)
	if err == nil && strings.TrimSpace(string(b)) == "1" {
		return 1
	}
	return -1
}

// ParseRequester 从 `magisk --sqlite "SELECT value FROM strings WHERE key='requester'"` 的输出取隐藏包名。
func ParseRequester(out string) string {
	i := strings.Index(out, "value=")
	if i < 0 {
		return ""
	}
	v := out[i+len("value="):]
	if j := strings.IndexAny(v, "\r\n"); j >= 0 {
		v = v[:j]
	}
	return strings.TrimSpace(v)
}
