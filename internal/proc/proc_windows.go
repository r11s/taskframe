//go:build windows

// proc_windows.go: Windows: no console window for a task, and ending a task with everything it started.

package proc

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// Prepare: the program of a task gets no console window of its own (TaskFrame has none).
func Prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// KillTree ends the program and the programs it started. (taskkill ends all of them at once, force or not.)
func KillTree(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = kill.Run()
}
