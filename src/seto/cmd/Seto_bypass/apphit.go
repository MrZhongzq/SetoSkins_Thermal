package main

import (
	"os"
	"strings"
	"time"

	"seto/internal/sysfs"
)

// 旁路中 dumpsys display 最多每 vdThrottle 调一次, 其间沿用上次结果
const vdThrottle = 10 * time.Second

// LoadPkgList 读名单文件: 每行一个包名, # 开头为注释, 去重保序 (与 WebUI 的 parsePkgList 一致)。
// 文件不存在返回 nil。
func LoadPkgList(path string) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}

// ParseVirtualDisplayOwners 从 `dumpsys display` 的输出取 state ON 的虚拟屏的 owner 包名。
// 条目形如: DisplayDeviceInfo{"navi-car": uniqueId="virtual:<包名>,<uid>,<名称>,<id>", ..., state ON, ...}
// 同一包名下常残留 OFF 的历史条目, 只认 ON。
func ParseVirtualDisplayOwners(out string) map[string]bool {
	owners := map[string]bool{}
	const key = `uniqueId="virtual:`
	for _, line := range strings.Split(out, "\n") {
		i := strings.Index(line, key)
		if i < 0 {
			continue
		}
		rest := line[i+len(key):]
		pkg, _, ok := strings.Cut(rest, ",")
		if !ok || pkg == "" {
			continue
		}
		j := strings.Index(rest, ", state ")
		if j < 0 {
			continue
		}
		state := rest[j+len(", state "):]
		if k := strings.IndexAny(state, ", }"); k >= 0 {
			state = state[:k]
		}
		if state == "ON" {
			owners[pkg] = true
		}
	}
	return owners
}

// AppDetector 判断名单里的应用是否「在场景里」: 手机前台 (top-app) 或正往投屏虚拟屏上画面。
type AppDetector struct {
	Sys     sysfs.Sys
	Dumpsys func() (string, error) // nil 时视为没有虚拟屏
	Now     func() time.Time

	last   time.Time
	owners map[string]bool
}

// Hit 返回 "top:<包>" / "vd:<包>" / ""。先查 top-app (便宜), 没命中再查虚拟屏。
// throttle 为 true (旁路中) 时距上次 dumpsys 不足 vdThrottle 就沿用缓存。dumpsys 失败视为未命中。
func (d *AppDetector) Hit(pkgs []string, throttle bool) string {
	if len(pkgs) == 0 {
		return ""
	}
	if p := d.Sys.TopAppPackage(pkgs); p != "" {
		return "top:" + p
	}
	if d.Dumpsys == nil {
		return ""
	}
	now := d.Now()
	if !throttle || d.owners == nil || now.Sub(d.last) >= vdThrottle {
		d.last = now
		d.owners = map[string]bool{}
		if out, err := d.Dumpsys(); err == nil {
			d.owners = ParseVirtualDisplayOwners(out)
		}
	}
	for _, p := range pkgs {
		if d.owners[p] {
			return "vd:" + p
		}
	}
	return ""
}
