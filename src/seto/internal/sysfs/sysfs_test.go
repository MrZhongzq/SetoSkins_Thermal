package sysfs

import (
	"os"
	"path/filepath"
	"testing"
)

// put 在 root 下写一个文件, 自动建目录
func put(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReadReading(t *testing.T) {
	root := t.TempDir()
	put(t, root, "sys/class/power_supply/battery/capacity", "61\n")
	put(t, root, "sys/class/power_supply/battery/temp", "360\n")
	put(t, root, "sys/class/power_supply/battery/current_now", "-8030000\n")
	put(t, root, "sys/class/power_supply/usb/online", "1\n")
	got := Sys{Root: root}.Read()
	want := Reading{Capacity: 61, TempDeci: 360, CurrentUA: -8030000, Plugged: true}
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}

	put(t, root, "sys/class/power_supply/usb/online", "0\n")
	put(t, root, "sys/class/power_supply/wireless/online", "1\n")
	if !(Sys{Root: root}).Read().Plugged {
		t.Error("wireless online should count as plugged")
	}

	empty := t.TempDir()
	if r := (Sys{Root: empty}).Read(); r != (Reading{}) {
		t.Errorf("missing nodes should read as zero: %+v", r)
	}
}

func TestScreenOnWithoutBacklightNodes(t *testing.T) {
	if !(Sys{Root: t.TempDir()}).ScreenOn() {
		t.Fatal("no backlight nodes should be treated as screen on")
	}
}

func TestScreenOnBrightness(t *testing.T) {
	root := t.TempDir()
	put(t, root, "sys/class/backlight/panel0-backlight/brightness", "0\n")
	if (Sys{Root: root}).ScreenOn() {
		t.Fatal("brightness 0 should be screen off")
	}
	put(t, root, "sys/class/backlight/x/brightness", "200\n")
	if !(Sys{Root: root}).ScreenOn() {
		t.Fatal("any brightness > 0 should be screen on")
	}
}

func TestManagerForegroundSubprocessAndDeadPid(t *testing.T) {
	root := t.TempDir()
	put(t, root, "dev/cpuset/top-app/cgroup.procs", "100\n200\n300\n")
	put(t, root, "proc/200/cmdline", "fruk.sgb.dir:remote\x00")
	put(t, root, "proc/300/cmdline", "com.other\x00--flag\x00")
	s := Sys{Root: root}
	if !s.ManagerForeground([]string{"com.topjohnwu.magisk", "fruk.sgb.dir"}) {
		t.Error("subprocess of hidden magisk should count")
	}
	if s.ManagerForeground([]string{"com.topjohnwu.magisk"}) {
		t.Error("no manager in top-app")
	}
	if s.ManagerForeground([]string{"fruk.sgb"}) {
		t.Error("package prefix without ':' must not match")
	}
}

func TestReadMinus(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]int{"1\n": 1, "-1": -1, "": -1, "abc": -1, " 1 ": 1}
	i := 0
	for content, want := range cases {
		i++
		p := filepath.Join(dir, "m"+string(rune('a'+i)))
		os.WriteFile(p, []byte(content), 0644)
		if got := ReadMinus(p); got != want {
			t.Errorf("%q: got %d want %d", content, got, want)
		}
	}
	if ReadMinus(filepath.Join(dir, "missing")) != -1 {
		t.Error("missing file should be -1")
	}
}

func TestParseRequester(t *testing.T) {
	cases := map[string]string{
		"key=requester|value=fruk.sgb.dir\n": "fruk.sgb.dir",
		"value=fruk.sgb.dir\n":               "fruk.sgb.dir",
		"":                                   "",
		"error: no such table\n":             "",
	}
	for in, want := range cases {
		if got := ParseRequester(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}
