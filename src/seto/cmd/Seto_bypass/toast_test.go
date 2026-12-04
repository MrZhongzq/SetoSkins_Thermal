package main

import (
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestToastText(t *testing.T) {
	s := Sample{TempDeci: 462, SOC: 18}
	cfg := Config{EnterDeci: 410, MinSOC: 20}
	cases := []struct {
		a    Action
		want string // 期望包含的片段; "" 表示不弹
	}{
		{Action{Enter: true, Reason: "enter"}, "已进入闭环旁路"},
		{Action{Enter: true, Reason: "enter"}, "46.2℃"},
		{Action{Exit: true, Reason: "cooled"}, "电池降到 46.2℃"},
		{Action{Exit: true, Reason: "unplugged"}, "已拔线"},
		{Action{Exit: true, Reason: "not_pps"}, "不是电荷泵直充"},
		{Action{Exit: true, Reason: "low_soc"}, "电量低于 20%"},
		{Action{Exit: true, Reason: "scene"}, "Scene"},
		{Action{Exit: true, Reason: "cp_gone"}, "电荷泵"},
		{Action{Exit: true, Reason: "floor_over_cap"}, "本次插电不再进入"},
		{Action{Exit: true, Reason: "cap_below_floor"}, "本次插电不再进入"},
		{Action{Reason: "cap_below_floor_on_enter"}, "本次插电不进入"},
		{Action{Exit: true, Reason: "config"}, "已关闭"},
		{Action{Exit: true, Reason: "left_scene"}, "已离开名单应用"},
		{Action{Exit: true, Reason: "stop"}, ""}, // 热重载: 不弹, 否则每次 WebUI 保存都先弹退出
		{Action{Write: true, Reason: "floor_raised"}, ""},
		{Action{Write: true, Reason: "external"}, ""},
		{Action{}, ""},
	}
	for _, c := range cases {
		got := toastText(c.a, s, cfg)
		if c.want == "" {
			if got != "" {
				t.Errorf("%s: should not toast, got %q", c.a.Reason, got)
			}
			continue
		}
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: %q does not contain %q", c.a.Reason, got, c.want)
		}
	}
}

func TestRunNotifiesOnEnterAndExit(t *testing.T) {
	f := newFake(t)
	var got []string
	f.notify = func(s string) { got = append(got, s) }
	f.run(map[int]func(){
		3: func() { f.set("sys/class/power_supply/battery/temp", "399") },
	}, 4)
	if len(got) != 2 || !strings.Contains(got[0], "已进入") || !strings.Contains(got[1], "降到 39.9℃") {
		t.Fatalf("notifications: %q", got)
	}
}

func TestRunDoesNotNotifyOnStop(t *testing.T) {
	f := newFake(t)
	var got []string
	f.notify = func(s string) { got = append(got, s) }
	f.run(nil, 4)
	if len(got) != 1 || !strings.Contains(got[0], "已进入") {
		t.Fatalf("stop must not toast: %q", got)
	}
}

func TestToastCommandRunsAsSystem(t *testing.T) {
	dir := t.TempDir()
	dex := dir + "/seto_toast.dex"
	if cmd := toastCommand(dex, "hi"); cmd != nil {
		t.Fatal("missing dex must disable toasts")
	}
	os.WriteFile(dex, []byte("x"), 0644)
	cmd := toastCommand(dex, "hi")
	if cmd == nil {
		t.Fatal("expected a command")
	}
	if cmd.Path != "/system/bin/app_process" || strings.Join(cmd.Args, " ") != "app_process /system/bin seto.Toast hi" {
		t.Fatalf("cmd: %s %v", cmd.Path, cmd.Args)
	}
	found := false
	for _, e := range cmd.Env {
		if e == "CLASSPATH="+dex {
			found = true
		}
	}
	if !found {
		t.Fatalf("env: %v", cmd.Env)
	}
	if cmd.Dir != "/" {
		t.Fatalf("cwd must be / (uid 1000 cannot enter /data/adb), got %q", cmd.Dir)
	}
	if runtime.GOOS == "linux" && !runsAsSystem(cmd) {
		t.Fatal("toast must run as uid 1000 (system): enqueueToast checks caller == package android")
	}
}

// dex 在 /data/adb 下 (700 root), system 用户进不去, 要先复制到所有人可读的位置
func TestStageDex(t *testing.T) {
	dir := t.TempDir()
	src, dst := dir+"/src.dex", dir+"/staged.dex"
	if stageDex(src, dst) {
		t.Fatal("missing source must report false")
	}
	os.WriteFile(src, []byte("dex\n035"), 0600)
	if !stageDex(src, dst) {
		t.Fatal("stage failed")
	}
	if b, _ := os.ReadFile(dst); string(b) != "dex\n035" {
		t.Fatalf("content %q", b)
	}
	if runtime.GOOS == "linux" {
		if st, _ := os.Stat(dst); st.Mode().Perm() != 0644 {
			t.Fatalf("staged dex must be world-readable, got %v", st.Mode().Perm())
		}
	}
}

// 优先用 Magisk systemless 挂载出来的 /system/etc/seto/seto_toast.dex (所有用户可读, 卸载模块即消失);
// 挂载不存在 (刚装完未重启 / 未挂载) 时才复制到 /dev (tmpfs, 重启清空)
func TestPickDex(t *testing.T) {
	dir := t.TempDir()
	mounted, module, staged := dir+"/mounted.dex", dir+"/module.dex", dir+"/staged.dex"
	if got := pickDex(mounted, module, staged); got != "" {
		t.Fatalf("nothing available: got %q", got)
	}
	os.WriteFile(module, []byte("dex"), 0600)
	if got := pickDex(mounted, module, staged); got != staged {
		t.Fatalf("fallback should stage to %q, got %q", staged, got)
	}
	os.Remove(staged)
	os.WriteFile(mounted, []byte("dex"), 0644)
	if got := pickDex(mounted, module, staged); got != mounted {
		t.Fatalf("mounted path should win, got %q", got)
	}
	if _, err := os.Stat(staged); err == nil {
		t.Fatal("must not stage a copy when the mounted path exists")
	}
}
