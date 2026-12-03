//go:build linux

package main

import (
	"os/exec"
	"syscall"
)

const systemUID = 1000

func setSystemCredential(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: systemUID, Gid: systemUID}}
}

func runsAsSystem(cmd *exec.Cmd) bool {
	a := cmd.SysProcAttr
	return a != nil && a.Credential != nil && a.Credential.Uid == systemUID && a.Credential.Gid == systemUID
}
