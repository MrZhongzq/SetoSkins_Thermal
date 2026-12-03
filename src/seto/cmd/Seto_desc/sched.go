package main

import "time"

const (
	pollScreenOn  = 2 * time.Second
	pollScreenOff = 10 * time.Second
	refreshEvery  = 30 * time.Second
)

// Scheduler 决定每一轮是否刷新简介, 以及下一轮多久后再来。
// 亮屏: 管理器在前台 / 首次运行 / 刚亮屏 / 距上次刷新满 30 秒 时刷新, 2 秒一轮。
// 熄屏: 不刷新, 10 秒一轮。
type Scheduler struct {
	started     bool
	screenWasOn bool
	last        time.Time
}

func (s *Scheduler) Decide(now time.Time, screenOn, managerFg bool) (bool, time.Duration) {
	if !screenOn {
		s.started = true
		s.screenWasOn = false
		return false, pollScreenOff
	}
	refresh := managerFg || !s.started || !s.screenWasOn || now.Sub(s.last) >= refreshEvery
	s.started = true
	s.screenWasOn = true
	if refresh {
		s.last = now
	}
	return refresh, pollScreenOn
}
