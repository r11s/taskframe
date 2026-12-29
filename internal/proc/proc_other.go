//go:build !windows

// proc_other.go: Linux and macOS: a task gets a process group, so it ends with everything it started.

package proc

import (
	"os/exec"
	"syscall"
)

// Prepare: the program of a task is the leader of a group of its own.
func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// KillTree ends the group: first politely (SIGTERM), then, with force, for sure (SIGKILL).
func KillTree(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(-cmd.Process.Pid, sig); err != nil {
		_ = cmd.Process.Signal(sig)
	}
}
