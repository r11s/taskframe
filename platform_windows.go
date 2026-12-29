//go:build windows

// platform_windows.go: Windows: no console window for a task, and ending a task with everything it started.

package main

import (
	"os/exec"
	"strconv"
	"syscall"
)

const createNoWindow = 0x08000000

// prepare: the program of a task gets no console window of its own (TaskFrame has none).
func prepare(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// killTree ends the program and the programs it started. (taskkill ends all of them at once, force or not.)
func killTree(cmd *exec.Cmd, force bool) {
	if cmd.Process == nil {
		return
	}
	kill := exec.Command("taskkill", "/PID", strconv.Itoa(cmd.Process.Pid), "/T", "/F")
	kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = kill.Run()
}

// singleInstancePossible: can a second start of the program hand over to the first? (main.go)
func singleInstancePossible() bool { return true }
