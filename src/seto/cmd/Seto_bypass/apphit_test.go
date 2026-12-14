package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"seto/internal/sysfs"
)

func readFixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "dumpsys_display_aa.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseVirtualDisplayOwners(t *testing.T) {
	got := ParseVirtualDisplayOwners(readFixture(t))
	want := map[string]bool{"com.google.android.projection.gearhead": true, "org.eu.zzqhmbb.nznavi": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := ParseVirtualDisplayOwners(""); len(got) != 0 {
		t.Fatalf("empty input: %v", got)
	}
}

func TestLoadPkgList(t *testing.T) {
	p := filepath.Join(t.TempDir(), "旁路充电名单.prop")
	os.WriteFile(p, []byte("#填包名\r\ncom.a.b \n\ncom.a.b\ncom.c.d\r\n"), 0644)
	if got := LoadPkgList(p); !reflect.DeepEqual(got, []string{"com.a.b", "com.c.d"}) {
		t.Fatalf("got %q", got)
	}
	if got := LoadPkgList(p + ".missing"); got != nil {
		t.Fatalf("missing file: %q", got)
	}
}

// fakeDetector: 假 sysfs (top-app 里放 topPkgs) + 计数的 dumpsys + 可控时钟
type fakeDetector struct {
	d     *AppDetector
	calls int
	out   string
	err   error
	now   time.Time
}

func newDetector(t *testing.T, topPkgs ...string) *fakeDetector {
	root := t.TempDir()
	procs := ""
	for i, p := range topPkgs {
		pid := string(rune('1'+i)) + "00"
		procs += pid + "\n"
		os.MkdirAll(filepath.Join(root, "proc", pid), 0755)
		os.WriteFile(filepath.Join(root, "proc", pid, "cmdline"), []byte(p+"\x00"), 0644)
	}
	os.MkdirAll(filepath.Join(root, "dev", "cpuset", "top-app"), 0755)
	os.WriteFile(filepath.Join(root, "dev", "cpuset", "top-app", "cgroup.procs"), []byte(procs), 0644)
	f := &fakeDetector{now: time.Unix(1000, 0)}
	f.d = &AppDetector{
		Sys:     sysfs.Sys{Root: root},
		Dumpsys: func() (string, error) { f.calls++; return f.out, f.err },
		Now:     func() time.Time { return f.now },
	}
	return f
}

func TestDetectorTopFirst(t *testing.T) {
	f := newDetector(t, "com.miHoYo.Yuanshen")
	if got := f.d.Hit([]string{"com.miHoYo.Yuanshen"}, false); got != "top:com.miHoYo.Yuanshen" {
		t.Fatalf("got %q", got)
	}
	if f.calls != 0 {
		t.Fatalf("top-app hit must not run dumpsys, calls=%d", f.calls)
	}
}

func TestDetectorVirtualDisplay(t *testing.T) {
	f := newDetector(t, "com.tencent.mm")
	f.out = readFixture(t)
	if got := f.d.Hit([]string{"org.eu.zzqhmbb.nznavi"}, false); got != "vd:org.eu.zzqhmbb.nznavi" {
		t.Fatalf("got %q", got)
	}
	if got := f.d.Hit([]string{"com.baidu.BaiduMap"}, false); got != "" {
		t.Fatalf("OFF display must not hit, got %q", got)
	}
}

func TestDetectorThrottle(t *testing.T) {
	f := newDetector(t)
	f.out = readFixture(t)
	pkgs := []string{"org.eu.zzqhmbb.nznavi"}
	f.d.Hit(pkgs, true)
	f.now = f.now.Add(5 * time.Second)
	if got := f.d.Hit(pkgs, true); got != "vd:org.eu.zzqhmbb.nznavi" || f.calls != 1 {
		t.Fatalf("within 10s should reuse cache: got %q calls=%d", got, f.calls)
	}
	f.now = f.now.Add(6 * time.Second)
	f.d.Hit(pkgs, true)
	if f.calls != 2 {
		t.Fatalf("after 10s should refresh, calls=%d", f.calls)
	}
	f.d.Hit(pkgs, false)
	f.d.Hit(pkgs, false)
	if f.calls != 4 {
		t.Fatalf("throttle=false must always run, calls=%d", f.calls)
	}
}

func TestDetectorDumpsysError(t *testing.T) {
	f := newDetector(t)
	f.err = errors.New("x")
	if got := f.d.Hit([]string{"org.eu.zzqhmbb.nznavi"}, false); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestDetectorEmptyList(t *testing.T) {
	f := newDetector(t)
	f.out = readFixture(t)
	if got := f.d.Hit(nil, false); got != "" || f.calls != 0 {
		t.Fatalf("got %q calls=%d", got, f.calls)
	}
}
