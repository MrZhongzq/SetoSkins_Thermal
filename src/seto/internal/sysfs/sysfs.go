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
func (s Sys) ManagerForeground(pkgs []string) bool { return s.TopAppPackage(pkgs) != "" }

// top-app 的两个 cgroup: 调度优化模块 (如 asoul_affinity_opt) 会把游戏挪进自己的 cpuset,
// 但 cpu 控制器 (cpuctl) 仍是 top-app, 所以两处都查
var topAppProcs = []string{"/dev/cpuset/top-app/cgroup.procs", "/dev/cpuctl/top-app/cgroup.procs"}

// TopAppPackage 返回 top-app cgroup 里第一个命中的包名 (进程名等于包名或以「包名:」开头), 没有返回 ""。
// 熄屏后原前台应用会被移出 top-app (2026-12-04 实测), 所以熄屏时不会命中。
func (s Sys) TopAppPackage(pkgs []string) string {
	if len(pkgs) == 0 {
		return ""
	}
	var pids []string
	for _, f := range topAppProcs {
		if b, err := os.ReadFile(s.path(f)); err == nil {
			pids = append(pids, strings.Fields(string(b))...)
		}
	}
	for _, pid := range pids {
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
				return p
			}
		}
	}
	return ""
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

// ChargerRaw 是闭环旁路需要的一轮原始读数 (不做方向换算)。
type ChargerRaw struct {
	Online      bool   // usb 或 wireless online
	RealType    string // qcom-battery/real_type, 例如 PD_PPS / HVDCP_3 / PD
	CPMA        int64  // 主 + 副电荷泵输入电流, mA
	FCC         int64  // battery/constant_charge_current, µA
	CCL         int    // battery/charge_control_limit, 温控档位
	TempDeci    int    // 电池温度, 0.1℃
	SOC         int    // 电量
	CurrentUA   int64  // battery/current_now 原始值
	SceneBypass bool   // Scene 的旁路在工作 (/dev/bypass 为 1)
}

const (
	psy  = "/sys/class/power_supply/"
	qbat = "/sys/class/qcom-battery/"
)

func (s Sys) ReadCharger() ChargerRaw {
	return ChargerRaw{
		Online:      s.ReadInt(psy+"usb/online") == 1 || s.ReadInt(psy+"wireless/online") == 1,
		RealType:    s.ReadString(qbat + "real_type"),
		CPMA:        s.ReadInt(qbat+"bq2597x_bus_current") + s.ReadInt(qbat+"bq2597x_slave_bus_current"),
		FCC:         s.ReadInt(psy + "battery/constant_charge_current"),
		CCL:         int(s.ReadInt(psy + "battery/charge_control_limit")),
		TempDeci:    int(s.ReadInt(psy + "battery/temp")),
		SOC:         int(s.ReadInt(psy + "battery/capacity")),
		CurrentUA:   s.ReadInt(psy + "battery/current_now"),
		SceneBypass: s.ReadString("/dev/bypass") == "1",
	}
}

// Mode 返回节点的权限位。
func (s Sys) Mode(abs string) (os.FileMode, error) {
	st, err := os.Stat(s.path(abs))
	if err != nil {
		return 0, err
	}
	return st.Mode().Perm(), nil
}

func (s Sys) Chmod(abs string, m os.FileMode) error { return os.Chmod(s.path(abs), m) }

// WriteInt 写一个整数节点。sysfs 节点没有 w 位时 root 也打不开写 (kernfs 在 open 时检查,
// CAP_DAC_OVERRIDE 绕不过去), 所以先 chmod 0644; 不负责还原权限。
func (s Sys) WriteInt(abs string, v int64) error {
	if err := s.Chmod(abs, 0644); err != nil {
		return err
	}
	f, err := os.OpenFile(s.path(abs), os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(strconv.FormatInt(v, 10))
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}
