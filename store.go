// store.go: what the program remembers between two runs, in ~/.taskframe: the list of recent projects and
// the projects whose tasks the user allowed to run (trust.go). No passwords and nothing from the output of a task.

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

const maxRecent = 12

// configDir is ~/.taskframe (TASKFRAME_HOME says another place, for tests).
func configDir() string {
	if dir := os.Getenv("TASKFRAME_HOME"); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".taskframe")
}

// sameKey is the name of a folder as it is compared: cleaned, and without case on Windows.
func sameKey(path string) string {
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

// memory is the two files. dir "" keeps nothing on disk.
type memory struct {
	dir string
	mu  sync.Mutex
}

type trustFile struct {
	Projects map[string]string `json:"projects"` // folder -> fingerprint of .tasks
}

type recentFile struct {
	Projects []string `json:"projects"`
}

func (m *memory) read(name string, v any) {
	if m.dir == "" {
		return
	}
	if data, err := os.ReadFile(filepath.Join(m.dir, name)); err == nil {
		_ = json.Unmarshal(data, v)
	}
}

func (m *memory) write(name string, v any) error {
	if m.dir == "" {
		return nil
	}
	return writeJSON(filepath.Join(m.dir, name), v)
}

// recent lists the recent projects, the last one first.
func (m *memory) recent() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	return f.Projects
}

// addRecent puts a project to the front of the list.
func (m *memory) addRecent(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	list := []string{path}
	for _, p := range f.Projects {
		if sameKey(p) != sameKey(path) && len(list) < maxRecent {
			list = append(list, p)
		}
	}
	_ = m.write("recent.json", recentFile{Projects: list})
}

// trusted: did the user allow the tasks of this project as they are now (fingerprint)?
func (m *memory) trusted(project, fingerprint string) bool {
	if fingerprint == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	return f.Projects[sameKey(project)] == fingerprint
}

// known: was the project allowed once (so a new fingerprint means "changed", not "new")?
func (m *memory) known(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	_, ok := f.Projects[sameKey(project)]
	return ok
}

// trust remembers that the tasks of the project may run as they are now.
func (m *memory) trust(project, fingerprint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]string{}
	}
	f.Projects[sameKey(project)] = fingerprint
	return m.write("trusted.json", f)
}
