//go:build !windows

// platform_other.go: Linux and macOS: a task gets a process group, so it ends with everything it started.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// prepare: the program of a task is the leader of a group of its own.
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killTree ends the group: first politely (SIGTERM), then, with force, for sure (SIGKILL).
func killTree(cmd *exec.Cmd, force bool) {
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

// singleInstancePossible: can a second start of the program hand over to the first? (main.go)
// On Linux that goes over the session bus of the desktop; without one, or when the variable
// TASKFRAME_NO_SINGLE_INSTANCE is set, every start is a program of its own.
func singleInstancePossible() bool {
	if os.Getenv("TASKFRAME_NO_SINGLE_INSTANCE") != "" {
		return false
	}
	if runtime.GOOS == "darwin" {
		return true
	}
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "bus")); err == nil {
			return true
		}
	}
	return false
}
