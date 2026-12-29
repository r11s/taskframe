//go:build windows

// platform_windows.go: Windows.

package main

// singleInstancePossible: can a second start of the program hand over to the first? (main.go)
func singleInstancePossible() bool { return true }
