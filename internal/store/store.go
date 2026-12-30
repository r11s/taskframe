// Package store: what the program remembers between two runs, in ~/.taskframe: the list of recent projects, the
// projects whose tasks the user allowed to run (see tasks.Fingerprint), and how each task ended the last time (when,
// how long, with what code), and how often the user started each task (for the list of the tasks used most). No passwords
// and nothing from the output of a task.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

const (
	maxRecent      = 12
	maxRunProjects = 60  // projects whose last runs are kept
	maxRunTasks    = 300 // tasks of a project
	maxRunText     = 40  // the length of a kind
	maxUseProjects = 200 // projects whose use is kept (a project that is left alone for months must still be there)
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

type trustFile struct {
	Projects map[string]string `json:"projects"` // folder -> fingerprint of .tasks
}

type recentFile struct {
	Projects []string `json:"projects"`
}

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

// recent lists the recent projects, the last one first.
func (m *Memory) Recent() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	return f.Projects
}

// addRecent puts a project to the front of the list.
func (m *Memory) AddRecent(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	list := []string{path}
	for _, p := range f.Projects {
		if SameKey(p) != SameKey(path) && len(list) < maxRecent {
			list = append(list, p)
		}
	}
	_ = m.write("recent.json", recentFile{Projects: list})
}

// trusted: did the user allow the tasks of this project as they are now (fingerprint)?
func (m *Memory) Trusted(project, fingerprint string) bool {
	if fingerprint == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	return f.Projects[SameKey(project)] == fingerprint
}

// known: was the project allowed once (so a new fingerprint means "changed", not "new")?
func (m *Memory) Known(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	_, ok := f.Projects[SameKey(project)]
	return ok
}

// trust remembers that the tasks of the project may run as they are now.
func (m *Memory) Trust(project, fingerprint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]string{}
	}
	f.Projects[SameKey(project)] = fingerprint
	return m.write("trusted.json", f)
}

// Dir is the folder of the memory ("" when it keeps nothing on disk).
func (m *Memory) Dir() string { return m.dir }

// Run is how a task or flow ended the last time. Kind is "done", "failed", "cancelled" or "startFailed"; At is when it
// ended and Ms how long it took (milliseconds); Code is the exit code. The output is not kept.
type Run struct {
	Kind string `json:"kind"`
	Code int    `json:"code"`
	Ms   int64  `json:"ms"`
	At   int64  `json:"at"` // milliseconds since 1970
}

type runsFile struct {
	Projects map[string]map[string]Run `json:"projects"` // folder -> task id -> how it ended
}

// valid: is this something that can be kept? A kind is a short word, the times are not negative.
func (r Run) valid() bool {
	return r.Kind != "" && len(r.Kind) <= maxRunText && r.At > 0 && r.Ms >= 0
}

// NoteRun keeps how the task ended in the project, in place of what was kept before. The memory is small: of the
// projects only the maxRunProjects with the latest runs stay, of a project the maxRunTasks latest.
func (m *Memory) NoteRun(project, task string, run Run) error {
	if task == "" || len(task) > 200 || !run.valid() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f runsFile
	m.read("runs.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]map[string]Run{}
	}
	key := SameKey(project)
	if f.Projects[key] == nil {
		f.Projects[key] = map[string]Run{}
	}
	f.Projects[key][task] = run
	for len(f.Projects[key]) > maxRunTasks {
		drop, old := "", int64(0)
		for id, r := range f.Projects[key] {
			if id != task && (drop == "" || r.At < old) {
				drop, old = id, r.At
			}
		}
		delete(f.Projects[key], drop)
	}
	for len(f.Projects) > maxRunProjects {
		drop, old := "", int64(0)
		for k, runs := range f.Projects {
			latest := int64(0)
			for _, r := range runs {
				latest = max(latest, r.At)
			}
			if k != key && (drop == "" || latest < old) {
				drop, old = k, latest
			}
		}
		delete(f.Projects, drop)
	}
	return m.write("runs.json", f)
}

// Runs gives how the tasks of the project ended the last time, by task id (never nil).
func (m *Memory) Runs(project string) map[string]Run {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f runsFile
	m.read("runs.json", &f)
	out := map[string]Run{}
	for id, run := range f.Projects[SameKey(project)] {
		if run.valid() { // the file may have been edited by hand
			out[id] = run
		}
	}
	return out
}

// Use is how often the user started a task or flow of a project, and when the last time was. The count does not
// run out: what was started most half a year ago is still the favorite when the project is taken up again.
type Use struct {
	Task  string `json:"task"`
	Count int    `json:"count"`
	Last  int64  `json:"last"` // milliseconds since 1970
}

type usageFile struct {
	Projects map[string]map[string]Use `json:"projects"` // folder -> task id -> use
}

// NoteStart counts a start of the task at the moment at. Of a project the maxRunTasks most used tasks stay, of the
// projects the maxUseProjects with the latest starts.
func (m *Memory) NoteStart(project, task string, at int64) error {
	if task == "" || len(task) > 200 || at <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f usageFile
	m.read("usage.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]map[string]Use{}
	}
	key := SameKey(project)
	if f.Projects[key] == nil {
		f.Projects[key] = map[string]Use{}
	}
	use := f.Projects[key][task]
	if use.Count < 1<<30 {
		use.Count++
	}
	use.Task, use.Last = task, max(use.Last, at)
	f.Projects[key][task] = use
	for len(f.Projects[key]) > maxRunTasks { // the one that is used least goes, the older one first
		drop := ""
		for id, u := range f.Projects[key] {
			d := f.Projects[key][drop]
			if id != task && (drop == "" || u.Count < d.Count || u.Count == d.Count && u.Last < d.Last) {
				drop = id
			}
		}
		delete(f.Projects[key], drop)
	}
	for len(f.Projects) > maxUseProjects {
		drop, old := "", int64(0)
		for k, uses := range f.Projects {
			latest := int64(0)
			for _, u := range uses {
				latest = max(latest, u.Last)
			}
			if k != key && (drop == "" || latest < old) {
				drop, old = k, latest
			}
		}
		delete(f.Projects, drop)
	}
	return m.write("usage.json", f)
}

// Usage gives how often each task of the project was started (never nil), by task id.
func (m *Memory) Usage(project string) []Use {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f usageFile
	m.read("usage.json", &f)
	out := []Use{}
	for id, u := range f.Projects[SameKey(project)] {
		if id != "" && u.Count > 0 && u.Last > 0 { // the file may have been edited by hand
			u.Task = id
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Task < out[j].Task })
	return out
}
