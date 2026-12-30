// Package store: what the program remembers between two runs, in ~/.taskframe: the list of recent projects, the
// projects whose tasks the user allowed to run (see tasks.Fingerprint), and how each task ended the last time (when,
// how long, with what code), and how often the user started each task (for the list of the tasks used most). No passwords
// and nothing from the output of a task.
//
// The files: store.go (the folder, reading and writing), projects.go (recent and allowed projects), runs.go (how the
// tasks ended), usage.go (how often they were started).
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ConfigDir is ~/.taskframe (TASKFRAME_HOME says another place, for tests).
func ConfigDir() string {
	if dir := os.Getenv("TASKFRAME_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".taskframe")
}

// SameKey is the name of a folder as it is compared: cleaned, and without case on Windows.
func SameKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// writeJSON writes a file in one piece: a program that stops in between leaves the old file.
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Memory is the files (recent.json, trusted.json, runs.json). dir "" keeps nothing on disk.
type Memory struct {
	dir string
	mu  sync.Mutex
}

// New is the memory in the folder dir ("" keeps nothing on disk).
func New(dir string) *Memory { return &Memory{dir: dir} }

func (m *Memory) read(name string, v any) {
	if m.dir == "" {
		return
	}
	if data, err := os.ReadFile(filepath.Join(m.dir, name)); err == nil {
		_ = json.Unmarshal(data, v)
	}
}

func (m *Memory) write(name string, v any) error {
	if m.dir == "" {
		return nil
	}
	return writeJSON(filepath.Join(m.dir, name), v)
}

// Dir is the folder of the memory ("" when it keeps nothing on disk).
func (m *Memory) Dir() string { return m.dir }
