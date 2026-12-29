// service.go: the controller on the Go side: what the window can ask (the methods of TaskService are called from
// frontend/js/backend.js), and nothing else. The windows are in windows.go, the running of tasks in runner.go.

package main

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// TaskService is the service that Wails offers to the user interface.
type TaskService struct {
	app  *application.App
	mem  *memory
	emit func(name string, data any) // an event to all windows (they pick theirs by the project)

	mu       sync.Mutex
	runs     map[string]*run      // the task that runs, by project
	seqs     map[string]*sequence // the sequence that runs, by project
	nextRun  int
	wins     []*pwin
	quitting bool
}

func newTaskService(mem *memory) *TaskService {
	return &TaskService{mem: mem, runs: map[string]*run{}, seqs: map[string]*sequence{}, emit: func(string, any) {}}
}

// Result is the answer of the calls that give nothing else. Err is "" or a code.
type Result struct {
	Err    string `json:"err"`
	Detail string `json:"detail"`
}

// RecentEntry is a project of the list of recent projects.
type RecentEntry struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Version is the version of the program for the start view.
func (s *TaskService) Version() string { return describe(version, built, commit) }

// Project reads the project at path (the tasks as they are on the disk now).
func (s *TaskService) Project(path string) ProjectInfo {
	l := loadProject(path, thisSystem)
	if l.info.Err == "" {
		s.mem.addRecent(l.info.Path)
	}
	return l.info
}

// Recent lists the recent projects that still exist.
func (s *TaskService) Recent() []RecentEntry {
	list := []RecentEntry{}
	for _, path := range s.mem.recent() {
		if name, color, ok := projectHead(path); ok {
			list = append(list, RecentEntry{Path: path, Name: name, Color: color})
		}
	}
	return list
}

// trustStatus is "" when the tasks of the project may run, else "new" (never allowed) or "changed" (.tasks is
// not as it was when it was allowed).
func (s *TaskService) trustStatus(project string) string {
	fp, err := fingerprint(project)
	if err == nil && s.mem.trusted(project, fp) {
		return ""
	}
	if s.mem.known(project) {
		return "changed"
	}
	return "new"
}

// Trust is the "yes" of the user: the tasks of the project may run as they are now.
func (s *TaskService) Trust(project string) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	fp, err := fingerprint(abs)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	if err := s.mem.trust(abs, fp); err != nil {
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
func (s *TaskService) CreateExample(project string) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	dir := filepath.Join(abs, tasksFolder, "hello")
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
