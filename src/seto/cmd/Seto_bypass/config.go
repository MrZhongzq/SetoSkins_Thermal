package main

import (
	"os"
	"strconv"
	"strings"
)

const (
	defaultEnterDeci = 410 // 41.0℃
	defaultMinSOC    = 20
	minEnterDeci     = 300
	maxEnterDeci     = 600
)

// Config 来自 <模块根>/旁路充电配置.prop。
type Config struct {
	Enabled   bool // 闭环旁路=true
	EnterDeci int  // 闭环旁路温度, 0.1℃; 退出温度 = EnterDeci-10
	MinSOC    int  // 闭环旁路最低电量
	LegacyOn  bool // 原有的 全局旁路 / 分应用旁路 开着 (互斥)
}

// LoadConfig 读配置; 缺键、非法值用默认, 文件不存在时功能关闭。
func LoadConfig(path string) Config {
	cfg := Config{EnterDeci: defaultEnterDeci, MinSOC: defaultMinSOC}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	vals := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if i := strings.Index(line, "="); i > 0 {
			if _, dup := vals[line[:i]]; !dup {
				vals[line[:i]] = line[i+1:]
			}
		}
	}
	cfg.Enabled = vals["闭环旁路"] == "true"
	cfg.LegacyOn = vals["全局旁路"] == "true" || vals["分应用旁路"] == "true"
	if d, ok := parseDeci(vals["闭环旁路温度"]); ok && d >= minEnterDeci && d <= maxEnterDeci {
		cfg.EnterDeci = d
	}
	if n, err := strconv.Atoi(strings.TrimSpace(vals["闭环旁路最低电量"])); err == nil && n >= 1 && n <= 99 {
		cfg.MinSOC = n
	}
	return cfg
}

// parseDeci 把 "41" / "41.5" / "41.55" 解析为 0.1℃ 整数 (多余的小数位截掉)。
func parseDeci(s string) (int, bool) {
	s = strings.TrimSpace(s)
	whole, frac, _ := strings.Cut(s, ".")
	w, err := strconv.Atoi(whole)
	if err != nil || w < 0 {
		return 0, false
	}
	d := 0
	if frac != "" {
		if frac[0] < '0' || frac[0] > '9' {
			return 0, false
		}
		for _, r := range frac {
			if r < '0' || r > '9' {
				return 0, false
			}
		}
		d = int(frac[0] - '0')
	}
	return w*10 + d, true
}
