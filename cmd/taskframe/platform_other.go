//go:build !windows

// platform_other.go: Linux and macOS.

package main

import (
	"os"
	"path/filepath"
	"runtime"
)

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
