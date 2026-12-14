package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"seto/internal/atomicfile"
	"seto/internal/sysfs"
)

// State 是进入旁路前的 FCC 与节点权限, 用于异常退出 (kill -9、崩溃、断电) 后恢复。
type State struct {
	FCC0 int64
	Mode os.FileMode
}

// SaveState 以「fcc0 八进制权限」一行写入, 走原子写。
func SaveState(path string, st State) error {
	return atomicfile.Write(path, []byte(fmt.Sprintf("%d %o\n", st.FCC0, st.Mode)), 0600)
}

// LoadState 读状态文件; 不存在或格式不对都视为没有。
func LoadState(path string) (State, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return State{}, false
	}
	f := strings.Fields(string(b))
	if len(f) != 2 {
		return State{}, false
	}
	fcc, err1 := strconv.ParseInt(f[0], 10, 64)
	mode, err2 := strconv.ParseUint(f[1], 8, 32)
	if err1 != nil || err2 != nil || fcc <= 0 || mode > 0777 {
		return State{}, false
	}
	return State{FCC0: fcc, Mode: os.FileMode(mode)}, true
}

// Recover: 状态文件存在说明上次没走完退出流程: 放开 FCC 用户票 (写 releaseUA), 权限恢复成进入前。
// 只有 FCC 写入成功才删除状态文件, 失败时留着下一轮 / 下次启动再试。
func Recover(sys sysfs.Sys, statePath string, logf func(string)) {
	if st, ok, err := restoreState(sys, statePath); ok {
		logf(fmt.Sprintf("recover fcc=%d mode=%o err=%v", st.FCC0, st.Mode, err))
	}
}

// statePending: 有一份有效的状态文件等着恢复。
func statePending(statePath string) bool {
	_, ok := LoadState(statePath)
	return ok
}

// restoreState 按状态文件恢复; ok 表示有有效的状态文件 (无论恢复是否成功)。
func restoreState(sys sysfs.Sys, statePath string) (State, bool, error) {
	st, ok := LoadState(statePath)
	if !ok {
		os.Remove(statePath) // 损坏的状态文件也清掉
		return st, false, nil
	}
	// 不写回 FCC0: 那只是当时各方投票的最小值, 写回会变成一张锁死的用户票
	err := sys.WriteInt(fccNode, releaseUA)
	if err == nil {
		os.Remove(statePath)
	}
	if cerr := sys.Chmod(fccNode, st.Mode); err == nil {
		err = cerr
	}
	return st, true, err
}
