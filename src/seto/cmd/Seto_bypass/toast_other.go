//go:build !linux

package main

import "os/exec"

// 非 Linux 只用于在开发机上跑单测, 不切换身份
func setSystemCredential(cmd *exec.Cmd) {}

func runsAsSystem(cmd *exec.Cmd) bool { return false }
