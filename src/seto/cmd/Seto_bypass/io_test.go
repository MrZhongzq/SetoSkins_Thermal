package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"seto/internal/sysfs"
)

// fakeDevice 在临时目录里搭出一台「热、插着小米充电器、电荷泵在工作」的手机
type fakeDevice struct {
	t    *testing.T
	root string
	dir  string // 状态文件 / 标志 / 日志 / 配置所在目录

	notify func(string) // 为 nil 时不弹
}

func newFake(t *testing.T) *fakeDevice {
	f := &fakeDevice{t: t, root: t.TempDir(), dir: t.TempDir()}
	f.set("sys/class/power_supply/usb/online", "1")
	f.set("sys/class/qcom-battery/real_type", "PD_PPS")
	f.set("sys/class/qcom-battery/bq2597x_bus_current", "800")
	f.set("sys/class/qcom-battery/bq2597x_slave_bus_current", "700")
	f.set("sys/class/power_supply/battery/charge_control_limit", "10")
	f.set("sys/class/power_supply/battery/temp", "460")
	f.set("sys/class/power_supply/battery/capacity", "60")
	f.set("sys/class/power_supply/battery/current_now", "0")
	f.set(fccNode[1:], "3000000")
	f.sys().Chmod(fccNode, 0444)
	os.WriteFile(f.cfg(), []byte("闭环旁路=true\n闭环旁路温度=41\n"), 0644)
	return f
}

func (f *fakeDevice) set(rel, v string) {
	p := filepath.Join(f.root, filepath.FromSlash(rel))
	os.MkdirAll(filepath.Dir(p), 0755)
	os.Chmod(p, 0644)
	if err := os.WriteFile(p, []byte(v+"\n"), 0644); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fakeDevice) sys() sysfs.Sys { return sysfs.Sys{Root: f.root} }
func (f *fakeDevice) cfg() string    { return filepath.Join(f.dir, "旁路充电配置.prop") }
func (f *fakeDevice) state() string  { return filepath.Join(f.dir, "bypass_state") }
func (f *fakeDevice) flag() string   { return filepath.Join(f.dir, "seto_bypass") }
func (f *fakeDevice) log() string    { return filepath.Join(f.dir, "bypass.log") }
func (f *fakeDevice) fcc() int64     { return f.sys().ReadInt(fccNode) }
func (f *fakeDevice) writable() bool {
	m, _ := f.sys().Mode(fccNode)
	return m&0200 != 0
}

// runner 的 Sleep 回调: 第 n 次 sleep 时执行 hooks[n]; stop 在 hooks 用完后关闭
func (f *fakeDevice) run(hooks map[int]func(), last int) {
	stop := make(chan struct{})
	n := 0
	r := &Runner{
		Sys: f.sys(), StatePath: f.state(), FlagPath: f.flag(), LogPath: f.log(), CfgPath: f.cfg(),
		Minus: -1, Now: time.Now, Notify: f.notify,
		Sleep: func(time.Duration) {
			n++
			if h := hooks[n]; h != nil {
				h()
			}
			if n >= last {
				select {
				case <-stop:
				default:
					close(stop)
				}
			}
		},
	}
	if err := r.Run(stop); err != nil {
		f.t.Fatal(err)
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestSaveLoadState(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bypass_state")
	if err := SaveState(p, State{FCC0: 3000000, Mode: 0444}); err != nil {
		t.Fatal(err)
	}
	st, ok := LoadState(p)
	if !ok || st != (State{FCC0: 3000000, Mode: 0444}) {
		t.Fatalf("%+v %v", st, ok)
	}
}

func TestLoadStateCorrupt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bypass_state")
	for _, bad := range []string{"abc", "", "3000000", "3000000 9z9"} {
		os.WriteFile(p, []byte(bad), 0644)
		if _, ok := LoadState(p); ok {
			t.Errorf("%q should be treated as absent", bad)
		}
	}
}

func TestRecoverStateEvenWhenDisabled(t *testing.T) {
	f := newFake(t)
	os.WriteFile(f.cfg(), []byte("闭环旁路=false\n"), 0644)
	f.set(fccNode[1:], "2000000") // 上次旁路中被 kill -9, 节点停在旁路值
	SaveState(f.state(), State{FCC0: 100000, Mode: 0444})
	os.WriteFile(f.flag(), []byte("1"), 0644)
	f.run(nil, 1)
	if f.fcc() != 100000 || f.writable() || exists(f.state()) || exists(f.flag()) {
		t.Fatalf("fcc=%d writable=%v state=%v flag=%v", f.fcc(), f.writable(), exists(f.state()), exists(f.flag()))
	}
}

func TestRunEntersAndExitsOnCool(t *testing.T) {
	f := newFake(t)
	var during struct {
		fcc        int64
		state, flg bool
	}
	f.run(map[int]func(){
		3: func() { // 第 3 次采样后已进入
			during.fcc, during.state, during.flg = f.fcc(), exists(f.state()), exists(f.flag())
			f.set("sys/class/power_supply/battery/temp", "399")
		},
	}, 4)
	if during.fcc != 2000000 || !during.state || !during.flg {
		t.Fatalf("while in bypass: %+v", during)
	}
	if f.fcc() != 3000000 || f.writable() || exists(f.state()) || exists(f.flag()) {
		t.Fatalf("after cool: fcc=%d writable=%v state=%v flag=%v", f.fcc(), f.writable(), exists(f.state()), exists(f.flag()))
	}
	log, _ := os.ReadFile(f.log())
	if !strings.Contains(string(log), "enter") || !strings.Contains(string(log), "cooled") {
		t.Fatalf("log: %s", log)
	}
}

func TestRunRestoresOnStop(t *testing.T) {
	f := newFake(t)
	f.run(nil, 4) // 进入后第 4 次 sleep 时 stop
	if f.fcc() != 3000000 || f.writable() || exists(f.state()) || exists(f.flag()) {
		t.Fatalf("after stop: fcc=%d writable=%v state=%v flag=%v", f.fcc(), f.writable(), exists(f.state()), exists(f.flag()))
	}
	log, _ := os.ReadFile(f.log())
	if !strings.Contains(string(log), "stop") {
		t.Fatalf("log: %s", log)
	}
}

func TestRunExitsImmediatelyWhenDisabled(t *testing.T) {
	f := newFake(t)
	os.WriteFile(f.cfg(), []byte("闭环旁路=true\n全局旁路=true\n"), 0644)
	f.run(nil, 1)
	if f.fcc() != 3000000 || exists(f.state()) {
		t.Fatal("must not touch anything when mutually-exclusive legacy bypass is on")
	}
}

func TestAppendLogTruncates(t *testing.T) {
	p := filepath.Join(t.TempDir(), "bypass.log")
	line := strings.Repeat("x", 99) // 每行 100 字节含换行
	// 写到刚超过 256KB, 再追加一行触发截断: 结果应是「最后约 64KB + 新的一行」
	for i := 0; i < 2630; i++ { // 263000 字节 > 262144
		AppendLog(p, line)
	}
	AppendLog(p, line)
	b, _ := os.ReadFile(p)
	if len(b) > 64*1024+1024 || len(b) < 64*1024-100 {
		t.Fatalf("want ~64KB after truncation, got %d bytes", len(b))
	}
	// 截断后继续追加不会无限增长: 总量始终不超过上限 + 一行
	for i := 0; i < 3000; i++ {
		AppendLog(p, line)
	}
	if b, _ = os.ReadFile(p); len(b) > 256*1024+100 {
		t.Fatalf("grew past the cap: %d bytes", len(b))
	}
	if !strings.HasSuffix(string(b), line+"\n") {
		t.Fatal("last line lost")
	}
	if !strings.HasPrefix(string(b), line) {
		t.Fatal("should start at a line boundary")
	}
}
