package main

import "testing"

func TestDescribe(t *testing.T) {
	cases := []struct {
		name string
		r    Reading
		want string
	}{
		{"unplugged_full", Reading{100, 300, 233000, false}, "[ 🔋放电中 电量100% 温度30℃ 电流233mA ] Seto Thermal | 使用WebUI配置"},
		{"full_idle", Reading{100, 340, -120000, true}, "[ 😊已充满 温度34℃ 电流120mA ]"},
		{"full_charging", Reading{100, 340, -900000, true}, "[ 😊已充满 温度34℃ 电流900mA ]"},
		{"full_but_draining", Reading{100, 340, 900000, true}, "[ 🔌插电放电 电量100% 温度34℃ 电流900mA ] Seto Thermal"},
		{"idle_80", Reading{80, 360, -150000, true}, "[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal"},
		{"idle_boundary_199", Reading{80, 360, 199999, true}, "[ ⏸️未在充电 电量80% 温度36℃ ] Seto Thermal"},
		{"draining", Reading{48, 480, 1500000, true}, "[ 🔌插电放电 电量48% 温度48℃ 电流1500mA ] Seto Thermal"},
		{"hot", Reading{61, 490, -1200000, true}, "[ 🥵太烧了 电量61% 温度49℃ 电流1200mA ] Seto Thermal"},
		{"hot_boundary_48", Reading{61, 489, -1200000, true}, "[ ⚠️充电缓慢 电量61% 温度48℃ 电流1200mA ] Seto Thermal"},
		{"slow", Reading{61, 360, -800000, true}, "[ ⚠️充电缓慢 电量61% 温度36℃ 电流800mA ] Seto Thermal"},
		{"fast_boundary_2000", Reading{61, 360, -2000000, true}, "[ ✅充电中 电量61% 温度36℃ 电流2000mA ] Seto Thermal"},
		{"fast", Reading{61, 360, -8030000, true}, "[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal"},
	}
	for _, c := range cases {
		if got := Describe(c.r, -1); got != c.want {
			t.Errorf("%s:\n got  %q\n want %q", c.name, got, c.want)
		}
	}
}

func TestDescribeMinusPositive(t *testing.T) {
	got := Describe(Reading{61, 360, 8030000, true}, 1)
	want := "[ ✅充电中 电量61% 温度36℃ 电流8030mA ] Seto Thermal"
	if got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
