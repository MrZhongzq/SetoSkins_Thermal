package main

import "fmt"

// DefaultDescription 是功能关闭时的模块简介。
const DefaultDescription = "Multi-function thermal control for MIUI/HyperOS | Supports Magisk, KernelSU, SukiSU | Config: /data/adb/modules/SetoSkins/"

const (
	idleMA      = 200  // 小于它视为电流接近 0
	slowMA      = 2000 // 充电电流小于它视为缓慢
	hotCelsius  = 48   // 温度大于它视为过热
	fullPercent = 100
)

// Reading 是一次采样的电池状态。
type Reading struct {
	Capacity  int   // 电量百分比
	TempDeci  int   // 电池温度, 0.1℃
	CurrentUA int64 // current_now 原始值, µA, 符号约定因机型而异
	Plugged   bool  // usb 或 wireless online
}

// Describe 生成简介文字。minus 决定电流符号: CurrentUA*minus > 0 为充电。
// 规则从上到下取第一个匹配, 见 docs/superpowers/specs/2026-12-03-seto-desc-daemon-design.md。
func Describe(r Reading, minus int) string {
	cur := r.CurrentUA
	if cur < 0 {
		cur = -cur
	}
	mA := cur / 1000
	t := r.TempDeci / 10
	charging := r.CurrentUA*int64(minus) > 0

	switch {
	case !r.Plugged:
		return fmt.Sprintf("[ 🔋放电中 电量%d%% 温度%d℃ 电流%dmA ] Seto Thermal | 使用WebUI配置", r.Capacity, t, mA)
	case r.Capacity == fullPercent && (mA < idleMA || charging):
		return fmt.Sprintf("[ 😊已充满 温度%d℃ 电流%dmA ]", t, mA)
	case mA < idleMA:
		return fmt.Sprintf("[ ⏸️未在充电 电量%d%% 温度%d℃ ] Seto Thermal", r.Capacity, t)
	case !charging:
		return fmt.Sprintf("[ 🔌插电放电 电量%d%% 温度%d℃ 电流%dmA ] Seto Thermal", r.Capacity, t, mA)
	case t > hotCelsius:
		return fmt.Sprintf("[ 🥵太烧了 电量%d%% 温度%d℃ 电流%dmA ] Seto Thermal", r.Capacity, t, mA)
	case mA < slowMA:
		return fmt.Sprintf("[ ⚠️充电缓慢 电量%d%% 温度%d℃ 电流%dmA ] Seto Thermal", r.Capacity, t, mA)
	default:
		return fmt.Sprintf("[ ✅充电中 电量%d%% 温度%d℃ 电流%dmA ] Seto Thermal", r.Capacity, t, mA)
	}
}
