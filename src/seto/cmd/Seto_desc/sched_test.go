package main

import (
	"testing"
	"time"
)

func TestSchedulerDecide(t *testing.T) {
	t0 := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	var s Scheduler
	steps := []struct {
		at        time.Duration
		screenOn  bool
		managerFg bool
		refresh   bool
		next      time.Duration
		why       string
	}{
		{0, true, false, true, 2 * time.Second, "first run"},
		{2 * time.Second, true, false, false, 2 * time.Second, "screen on, <30s"},
		{30 * time.Second, true, false, true, 2 * time.Second, "screen on, 30s elapsed"},
		{32 * time.Second, true, true, true, 2 * time.Second, "manager foreground"},
		{40 * time.Second, false, false, false, 10 * time.Second, "screen off"},
		{50 * time.Second, true, false, true, 2 * time.Second, "screen just turned on"},
		{60 * time.Second, false, true, false, 10 * time.Second, "screen off overrides foreground"},
	}
	for _, st := range steps {
		refresh, next := s.Decide(t0.Add(st.at), st.screenOn, st.managerFg)
		if refresh != st.refresh || next != st.next {
			t.Errorf("%s (t+%v): got (%v, %v) want (%v, %v)", st.why, st.at, refresh, next, st.refresh, st.next)
		}
	}
}
