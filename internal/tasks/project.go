// Package tasks is the model: it reads a project, the folder .tasks with project.json (name, color, groups) and one
// folder per task with task.json (see docs/FORMAT.md), and checks what the person may type into the fields of a task.
// It knows nothing about windows or running tasks.
//
// The files: project.go (the types and Load), taskfile.go (reading one task.json), groups.go (arranging the groups),
// rules.go (the rules for ok codes, env and flows), colors.go, fields.go, choices.go, vars.go and trust.go (what a task
// asks for and what the person allowed); taskfiles.go, groupfile.go, checktask.go and format.go (writing into .tasks).
package tasks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// Folder is the name of the folder in a project that holds its tasks.
	Folder      = ".tasks"
	maxFileSize = 256 << 10 // project.json and task.json are small; anything larger is not read
	MaxTasks    = 200
)

// Group is a heading in the list of tasks, with its color. A name like "Git/Commit" is the group "Commit" inside
// the group "Git" (two levels): then Parent is "Git" and Title is "Commit"; else Parent is "" and Title is the name.
type Group struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Parent string `json:"parent"`
	Color  string `json:"color"`
	// Collapsed: the group is closed when the window opens the project (the person can open and close it).
	Collapsed bool `json:"collapsed"`
}

// Task is one task as the window shows it. Problem is "" when it can run, else a code: "badJson",
// "noCommand" (none for this system), "badCommand", "badWhen", "badFields", "badEnv", "badOkCodes" or "badSteps"; Detail says more.
type Task struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Group       string  `json:"group"`
	Order       int     `json:"order"`
	Command     string  `json:"command"` // as text, for the window
	Fields      []Field `json:"fields"`
	// OkCodes are exit codes (besides 0) that count as success: a program that answers a question with 1.
	OkCodes []int `json:"okCodes"`
	// Steps is the list of ids of the tasks that a flow runs one after the other ("" for an ordinary task, which has
	// a Command). A flow has no command of its own.
	Steps []string `json:"steps"`
	// Auto: the window starts the task by itself when it is selected (a task that only shows something). Never set
	// for a flow.
	Auto    bool   `json:"auto"`
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
	// Blocked is "" when the condition "when" of the task holds (or there is none), else "exists" (a path that
	// must be missing is there) or "missing" (a path that must exist is not); BlockedPath is that path.
	Blocked     string `json:"blocked"`
	BlockedPath string `json:"blockedPath"`
}

// ProjectInfo is what the window gets. Err is "" or a code: "notFound", "notFolder". Notice is a problem with
// project.json (the project is shown anyway, with the default name and color).
type ProjectInfo struct {
	Path     string  `json:"path"`
	Name     string  `json:"name"`
	Color    string  `json:"color"`
	Groups   []Group `json:"groups"`
	Tasks    []Task  `json:"tasks"`
	HasTasks bool    `json:"hasTasks"`
	Notice   string  `json:"notice"`
	Err      string  `json:"err"`
	Detail   string  `json:"detail"`
}

// Exec is what runs for a task: the program with its arguments, and the extra environment ("NAME=value"). The window
// never gets it (it only gets the command as text, Task.Command).
type Exec struct {
	Args []string
	Env  []string
}

// Loaded is a project with what runs for each of its tasks (by the id; flows and tasks with a problem have none).
type Loaded struct {
	Info ProjectInfo
	Exec map[string]Exec
}

// projectName is the name of the folder; for a root it is the whole path.
func projectName(abs string) string {
	name := filepath.Base(abs)
	if name == "" || name == "." || name == string(filepath.Separator) || strings.HasSuffix(name, ":\\") {
		return abs
	}
	return name
}

// Load reads the project at path. goos is the system the commands are for.
func Load(path, goos string) Loaded {
	out := Loaded{Exec: map[string]Exec{}}
	abs, err := filepath.Abs(path)
	if err != nil {
		out.Info = ProjectInfo{Path: path, Err: "notFound", Detail: err.Error()}
		return out
	}
	st, err := os.Stat(abs)
	if err != nil {
		out.Info = ProjectInfo{Path: abs, Err: "notFound", Detail: err.Error()}
		return out
	}
	if !st.IsDir() {
		out.Info = ProjectInfo{Path: abs, Err: "notFolder"}
		return out
	}
	info := ProjectInfo{Path: abs, Name: projectName(abs), Groups: []Group{}, Tasks: []Task{}}
	root := filepath.Join(abs, Folder)
	if err := plainFolder(root); err != nil {
		if !os.IsNotExist(err) {
			info.Notice = Folder + ": " + err.Error()
		}
		info.Color = colorOr("", info.Name, 0)
		out.Info = info
		return out
	}

	// project.json: name, color, groups
	var pj projectFile
	if data, err := readSmall(filepath.Join(root, "project.json")); err == nil {
		if err := json.Unmarshal(data, &pj); err != nil {
			info.Notice = "project.json: " + err.Error()
			pj = projectFile{}
		}
	} else if !os.IsNotExist(err) {
		info.Notice = "project.json: " + err.Error()
	}
	if strings.TrimSpace(pj.Name) != "" {
		info.Name = strings.TrimSpace(pj.Name)
	}
	info.Color = colorOr(pj.Color, info.Name, 0)
	// the tasks: one folder each, with task.json
	list, err := readTasks(root, abs, goos, &out)
	if err != nil {
		out.Info = info
		return out
	}
	info.Tasks = list
	checkFlows(info.Tasks)
	sort.SliceStable(info.Tasks, func(i, j int) bool {
		a, b := info.Tasks[i], info.Tasks[j]
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		if la, lb := strings.ToLower(a.Title), strings.ToLower(b.Title); la != lb {
			return la < lb
		}
		return a.ID < b.ID
	})
	info.Groups = arrangeGroups(pj.Groups, info.Tasks)
	info.HasTasks = len(info.Tasks) > 0
	out.Info = info
	return out
}

// readTasks reads the tasks in the folder .tasks (root) of the project abs: not yet looked at as a whole (checkFlows).
// The commands and environments of tasks that can run are put into out.
func readTasks(root, abs, goos string, out *Loaded) ([]Task, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var list []Task
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || len(list) >= MaxTasks {
			continue
		}
		id := entry.Name()
		data, err := readSmall(filepath.Join(root, id, "task.json"))
		if err != nil {
			if os.IsNotExist(err) {
				continue // a folder without task.json is no task
			}
			list = append(list, Task{ID: id, Title: id, Problem: "badJson", Detail: err.Error()})
			continue
		}
		task, args, env := parseTask(id, data, goos, abs)
		if task.Problem == "" && len(task.Steps) == 0 {
			out.Exec[id] = Exec{Args: args, Env: env}
		}
		list = append(list, task)
	}
	return list, nil
}

// ProjectHead is name and color of a project without its tasks (for the list of recent projects).
func ProjectHead(path string) (name, color string, ok bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", "", false
	}
	name = projectName(abs)
	var pj projectFile
	if data, err := readSmall(filepath.Join(abs, Folder, "project.json")); err == nil && json.Unmarshal(data, &pj) == nil {
		if strings.TrimSpace(pj.Name) != "" {
			name = strings.TrimSpace(pj.Name)
		}
		return name, colorOr(pj.Color, name, 0), true
	}
	return name, colorOr("", name, 0), true
}

// plainFolder is nil when path is a real folder: not a link to one, not a file. Nothing in .tasks is read through a link,
// because the fingerprint that the permission to run stands on does not follow links either.
func plainFolder(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", path)
	}
	return nil
}

// readSmall reads a plain file that must not be large (a link is refused).
func readSmall(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a plain file (links are not followed)", filepath.Base(path))
	}
	if info.Size() > maxFileSize {
		return nil, fmt.Errorf("larger than %d KB", maxFileSize>>10)
	}
	return os.ReadFile(path)
}
