package main

import (
	"testing"

	"seto/internal/sysfs"
)

// rd 构造一次采样: 电量, 温度(0.1℃), current_now(µA), 是否插电
func rd(capacity, tempDeci int, currentUA int64, plugged bool) sysfs.Reading {
	return sysfs.Reading{Capacity: capacity, TempDeci: tempDeci, CurrentUA: currentUA, Plugged: plugged}
}

func TestDescribe(t *testing.T) {
	cases := []struct {
		name string
		r    sysfs.Reading
		want string
	}{
		{"unplugged_full", rd(100, 300, 233000, false), "[ 🔋放电中 电量100% 温度30℃ 电流233mA ] Seto Thermal | 使用WebUI配置"},
		{"full_idle", rd(100, 340, -120000, true), "[ 😊已充满 温度34℃ 电流120mA ]"},
		{"full_charging", rd(100, 340, -900000, true), "[ 😊已充满 温度34℃ 电流900mA ]"},
		{"full_but_draining", rd(100, 340, 900000, true), "[ 🔌插电放电 电量100% 温度34℃ 电流900mA ] Seto Thermal"},
		{"idle_80", rd(80, 360, -150000, true), "[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal"},
		{"idle_boundary_199", rd(80, 360, 199999, true), "[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal"},
		{"draining", rd(48, 480, 1500000, true), "[ 🔌插电放电 电量48% 温度48℃ 电流1500mA ] Seto Thermal"},
		{"hot", rd(61, 490, -1200000, true), "[ 🥵太烧了 电量61% 温度49℃ 电流1200mA ] Seto Thermal"},
		{"hot_boundary_48", rd(61, 489, -1200000, true), "[ ⚠️充电缓慢 电量61% 温度48℃ 电流1200mA ] Seto Thermal"},
		{"slow", rd(61, 360, -800000, true), "[ ⚠️充电缓慢 电量61% 温度36℃ 电流800mA ] Seto Thermal"},
		{"fast_boundary_2000", rd(61, 360, -2000000, true), "[ ✅充电中 电量61% 温度36℃ 电流2000mA ] Seto Thermal"},
		{"fast", rd(61, 360, -8030000, true), "[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal"},
	}
	for _, c := range cases {
		if got := Describe(c.r, -1, false); got != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.want)
		}
	}
}

func TestDescribeMinusPositive(t *testing.T) {
	got := Describe(rd(61, 360, 8030000, true), 1, false)
	want := "[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}

func TestDescribeBypass(t *testing.T) {
	cases := []struct {
		name string
		r    sysfs.Reading
		want string
	}{
		{"bypass_row", rd(58, 460, -120000, true), "[ 🔁闭环旁路中 电量58% 温度46℃ 电池电流120mA ] Seto Thermal"},
		{"bypass_full", rd(100, 460, 0, true), "[ 🔁闭环旁路中 电量100% 温度46℃ 电池电流0mA ] Seto Thermal"},
		{"bypass_unplugged", rd(58, 460, 300000, false), "[ 🔋放电中 电量58% 温度46℃ 电流300mA ] Seto Thermal | 使用WebUI配置"},
	}
	for _, c := range cases {
		if got := Describe(c.r, -1, true); got != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.want)
		}
	}
}
