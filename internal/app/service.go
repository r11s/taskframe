// Package app is the controller on the Go side: what the window can ask (frontend/js/backend.js calls the methods of
// the Wails service in cmd/taskframe, which hands them on to Service), the running of tasks and flows (runner.go,
// sequence.go) and the windows (windows.go).
package app

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

// thisSystem is the name of the system for the commands.
var thisSystem = runtime.GOOS

// Config is what the program gives to the service: where it remembers things, and its version for the start view.
type Config struct {
	Memory  *store.Memory
	Version string
}

// Service is what the user interface can ask. The Wails service in cmd/taskframe offers its methods to the window.
type Service struct {
	app     *application.App
	mem     *store.Memory
	version string
	emit    func(name string, data any) // an event to all windows (they pick theirs by the project)

	mu       sync.Mutex
	runs     map[string]*run      // the task that runs, by project
	seqs     map[string]*sequence // the sequence that runs, by project
	nextRun  int
	wins     []*pwin
	quitting bool
}

// New makes the service.
func New(cfg Config) *Service {
	return &Service{mem: cfg.Memory, version: cfg.Version, runs: map[string]*run{}, seqs: map[string]*sequence{}, emit: func(string, any) {}}
}

// Start tells the service the application it runs in; events to the windows go through it.
func (s *Service) Start(app *application.App) {
	s.app = app
	s.emit = func(name string, data any) { app.Event.Emit(name, data) }
}

// Result is the answer of the calls that give nothing else. Err is "" or a code.
type Result struct {
	Err    string `json:"err"`
	Detail string `json:"detail"`
}

// LastRuns tells how the tasks and flows of the project ended the last time (by id): { kind, code, ms, at }. The window
// shows "ended 5 min ago" with it, also after the program was started anew.
func (s *Service) LastRuns(project string) map[string]store.Run {
	abs, err := filepath.Abs(project)
	if err != nil || s.mem == nil {
		return map[string]store.Run{}
	}
	return s.mem.Runs(abs)
}

// Usage tells how often the person started each task or flow of the project, and when the last time was (by task id).
// The window picks the favorites from it: the tasks used most.
func (s *Service) Usage(project string) []store.Use {
	abs, err := filepath.Abs(project)
	if err != nil || s.mem == nil {
		return []store.Use{}
	}
	return s.mem.Usage(abs)
}

// RecentEntry is a project of the list of recent projects.
type RecentEntry struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Version is the version of the program for the start view.
func (s *Service) Version() string { return s.version }

// Project reads the project at path (the tasks as they are on the disk now).
func (s *Service) Project(path string) tasks.ProjectInfo {
	l := tasks.Load(path, thisSystem)
	if l.Info.Err == "" {
		s.mem.AddRecent(l.Info.Path)
	}
	return l.Info
}

// Recent lists the recent projects that still exist.
func (s *Service) Recent() []RecentEntry {
	list := []RecentEntry{}
	for _, path := range s.mem.Recent() {
		if name, color, ok := tasks.ProjectHead(path); ok {
			list = append(list, RecentEntry{Path: path, Name: name, Color: color})
		}
	}
	return list
}

// trustStatus is "" when the tasks of the project may run, else "new" (never allowed) or "changed" (.tasks is
// not as it was when it was allowed).
func (s *Service) trustStatus(project string) string {
	fp, err := tasks.Fingerprint(project)
	if err == nil && s.mem.Trusted(project, fp) {
		return ""
	}
	if s.mem.Known(project) {
		return "changed"
	}
	return "new"
}

// Trust is the "yes" of the user: the tasks of the project may run as they are now.
func (s *Service) Trust(project string) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	fp, err := tasks.Fingerprint(abs)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	if err := s.mem.Trust(abs, fp); err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	return Result{}
}

// exampleTask is the task that "Create an example task" writes.
const exampleTask = `{
  "title": "Hello",
  "description": "An example task: it writes a line. Change it or copy this folder for your own tasks.",
  "group": "Example",
  "command": {
    "windows": ["cmd", "/c", "echo", "Hello from TaskFrame"],
    "default": ["echo", "Hello from TaskFrame"]
  }
}
`

// CreateExample writes .tasks/hello/task.json in the project (not over an existing one).
func (s *Service) CreateExample(project string) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	dir := filepath.Join(abs, tasks.Folder, "hello")
	file := filepath.Join(dir, "task.json")
	if _, err := os.Stat(file); err == nil {
		return Result{Err: "exists"}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	if err := os.WriteFile(file, []byte(exampleTask), 0o644); err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	return Result{}
}
