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

	notify    func(string) // 为 nil 时不弹
	statePath string       // 非空时代替默认状态文件路径
	dumpsys   string       // Dumpsys 的输出
	clock     time.Time    // 假时钟: 每次 Sleep 前进 d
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
	// 名单里有原神, 且原神在前台
	os.WriteFile(f.list(), []byte("#填包名\ncom.miHoYo.Yuanshen\n"), 0644)
	f.set("dev/cpuset/top-app/cgroup.procs", "100")
	f.set("proc/100/cmdline", "com.miHoYo.Yuanshen\x00")
	f.clock = time.Unix(1700000000, 0)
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
func (f *fakeDevice) list() string   { return filepath.Join(f.dir, "旁路充电名单.prop") }
func (f *fakeDevice) state() string {
	if f.statePath != "" {
		return f.statePath
	}
	return filepath.Join(f.dir, "bypass_state")
}
func (f *fakeDevice) flag() string { return filepath.Join(f.dir, "seto_bypass") }
func (f *fakeDevice) log() string  { return filepath.Join(f.dir, "bypass.log") }
func (f *fakeDevice) fcc() int64   { return f.sys().ReadInt(fccNode) }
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
		ListPath: f.list(), Dumpsys: func() (string, error) { return f.dumpsys, nil },
		Minus: -1, Now: func() time.Time { return f.clock }, Notify: f.notify,
		Sleep: func(d time.Duration) {
			f.clock = f.clock.Add(d)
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
	if f.fcc() != releaseUA || f.writable() || exists(f.state()) || exists(f.flag()) {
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
	if f.fcc() != releaseUA || f.writable() || exists(f.state()) || exists(f.flag()) {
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
	if f.fcc() != releaseUA || f.writable() || exists(f.state()) || exists(f.flag()) {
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

// breakNode / fixNode: 把 FCC 节点换成目录让写入失败, 再换回文件 (值 v, 权限 0444)
func (f *fakeDevice) breakNode() {
	p := filepath.Join(f.root, filepath.FromSlash(fccNode[1:]))
	os.Chmod(p, 0644)
	os.Remove(p)
	os.Mkdir(p, 0755)
}
func (f *fakeDevice) fixNode(v string) {
	p := filepath.Join(f.root, filepath.FromSlash(fccNode[1:]))
	os.Chmod(p, 0755) // Windows 上只读目录删不掉
	os.Remove(p)
	f.set(fccNode[1:], v)
	f.sys().Chmod(fccNode, 0444)
}

// I1: 状态文件写不进去就不进入 (否则被 kill -9 后没有恢复依据), 本次插电不再尝试
func TestRunAbortsEnterWhenStateCannotBeSaved(t *testing.T) {
	f := newFake(t)
	blocker := filepath.Join(f.dir, "blocker")
	os.WriteFile(blocker, nil, 0644) // 状态文件的目录其实是个文件
	f.statePath = filepath.Join(blocker, "bypass_state")
	var got []string
	f.notify = func(s string) { got = append(got, s) }
	f.run(nil, 8)
	if f.fcc() != 3000000 || f.writable() || exists(f.flag()) || len(got) != 0 {
		t.Fatalf("must not touch FCC: fcc=%d writable=%v flag=%v toasts=%q", f.fcc(), f.writable(), exists(f.flag()), got)
	}
	log, _ := os.ReadFile(f.log())
	if n := strings.Count(string(log), "enter_aborted"); n != 1 {
		t.Fatalf("want exactly one enter_aborted, got %d:\n%s", n, log)
	}
}

// I2: 退出时恢复写入失败, 状态文件要留着, 下一轮重试成功后才删
func TestRunRetriesFailedRestore(t *testing.T) {
	f := newFake(t)
	var stateAfterFail bool
	f.run(map[int]func(){
		3: func() { // 已进入; 节点坏掉, 同时降温触发退出
			f.breakNode()
			f.set("sys/class/power_supply/battery/temp", "399")
		},
		4: func() { // 退出时写入失败
			stateAfterFail = exists(f.state())
			f.fixNode("2000000")
		},
	}, 5)
	if !stateAfterFail {
		t.Fatal("state file must survive a failed restore")
	}
	if f.fcc() != releaseUA || f.writable() || exists(f.state()) {
		t.Fatalf("retry should restore: fcc=%d writable=%v state=%v", f.fcc(), f.writable(), exists(f.state()))
	}
}

// I2: 启动时恢复失败也留着状态文件, 下次启动再试
func TestRecoverKeepsStateWhenWriteFails(t *testing.T) {
	f := newFake(t)
	os.WriteFile(f.cfg(), []byte("闭环旁路=false\n"), 0644)
	SaveState(f.state(), State{FCC0: 3000000, Mode: 0444})
	f.breakNode()
	f.run(nil, 1)
	if !exists(f.state()) {
		t.Fatal("state file must be kept when restore fails")
	}
}

func (f *fakeDevice) logText() string { b, _ := os.ReadFile(f.log()); return string(b) }

func TestRunNoEnterWhenNotInTopApp(t *testing.T) {
	f := newFake(t)
	f.set("dev/cpuset/top-app/cgroup.procs", "")
	f.run(nil, 6)
	if f.fcc() != 3000000 || strings.Contains(f.logText(), "enter") {
		t.Fatalf("must not enter: fcc=%d log=%s", f.fcc(), f.logText())
	}
}

func TestRunEnterLogsHit(t *testing.T) {
	f := newFake(t)
	f.run(nil, 4)
	if !strings.Contains(f.logText(), "hit=top:com.miHoYo.Yuanshen") {
		t.Fatalf("log: %s", f.logText())
	}
}

func TestRunEnterViaVirtualDisplay(t *testing.T) {
	f := newFake(t)
	f.set("dev/cpuset/top-app/cgroup.procs", "")
	os.WriteFile(f.list(), []byte("org.eu.zzqhmbb.nznavi\n"), 0644)
	b, _ := os.ReadFile(filepath.Join("testdata", "dumpsys_display_aa.txt"))
	f.dumpsys = string(b)
	f.run(nil, 4)
	if !strings.Contains(f.logText(), "hit=vd:org.eu.zzqhmbb.nznavi") {
		t.Fatalf("log: %s", f.logText())
	}
}

func TestRunListEmptyLogsOnce(t *testing.T) {
	f := newFake(t)
	os.WriteFile(f.list(), []byte("#\n"), 0644)
	f.run(nil, 6)
	log := f.logText()
	if strings.Count(log, "list_empty") != 1 || strings.Contains(log, "enter") {
		t.Fatalf("log: %s", log)
	}
}

func TestRunListEmptiedWhileActive(t *testing.T) {
	f := newFake(t)
	f.run(map[int]func(){
		4: func() {
			os.WriteFile(f.list(), []byte("#\n"), 0644)
			f.set("dev/cpuset/top-app/cgroup.procs", "")
		},
	}, 30)
	log := f.logText()
	if !strings.Contains(log, "left_scene") || f.fcc() != releaseUA || exists(f.state()) {
		t.Fatalf("fcc=%d state=%v log=%s", f.fcc(), exists(f.state()), log)
	}
}

// 崩溃恢复同理: 不写回状态文件里的 FCC0 (那只是当时的投票最小值), 而是放开用户票
func TestRecoverReleasesUserVote(t *testing.T) {
	f := newFake(t)
	SaveState(f.state(), State{FCC0: 3000000, Mode: 0444})
	f.sys().Chmod(fccNode, 0644)
	f.set(fccNode[1:], "2000000")
	Recover(f.sys(), f.state(), func(string) {})
	if f.fcc() != releaseUA || exists(f.state()) {
		t.Fatalf("recover must write releaseUA: fcc=%d state=%v", f.fcc(), exists(f.state()))
	}
}

// 接口接触不良: 旁路中拔线约 2 秒再插回, 应挂起并恢复, 不退出、不弹 Toast
func TestRunSuspendsOnBriefUnplug(t *testing.T) {
	f := newFake(t)
	var got []string
	f.notify = func(s string) { got = append(got, s) }
	f.run(map[int]func(){
		4: func() {
			f.set("sys/class/power_supply/usb/online", "0")
			f.set("sys/class/qcom-battery/real_type", "Unknown")
			f.set("sys/class/qcom-battery/bq2597x_bus_current", "0")
			f.set("sys/class/qcom-battery/bq2597x_slave_bus_current", "0")
		},
		6: func() {
			f.set("sys/class/power_supply/usb/online", "1")
			f.set("sys/class/qcom-battery/real_type", "PD_PPS")
			f.set("sys/class/qcom-battery/bq2597x_bus_current", "800")
			f.set("sys/class/qcom-battery/bq2597x_slave_bus_current", "700")
		},
	}, 12)
	log := f.logText()
	if !strings.Contains(log, "suspend reason=unplugged") || !strings.Contains(log, "resume after=2s") {
		t.Fatalf("want suspend/resume pair:\n%s", log)
	}
	if strings.Contains(log, "Z unplugged fcc=") {
		t.Fatalf("brief unplug must not exit:\n%s", log)
	}
	if len(got) != 1 || !strings.Contains(got[0], "已进入") {
		t.Fatalf("only the enter toast expected: %q", got)
	}
}

// 真拔线: 挂起超过 15 秒必须按 unplugged 退出并放开 FCC (采样时间缺失会让挂起永不超时)
func TestRunUnplugTimesOut(t *testing.T) {
	f := newFake(t)
	f.run(map[int]func(){
		4: func() {
			f.set("sys/class/power_supply/usb/online", "0")
			f.set("sys/class/qcom-battery/real_type", "Unknown")
		},
	}, 24)
	log := f.logText()
	if !strings.Contains(log, "Z unplugged fcc=") || f.fcc() != releaseUA || exists(f.flag()) {
		t.Fatalf("long unplug must exit: fcc=%d flag=%v\n%s", f.fcc(), exists(f.flag()), log)
	}
}
