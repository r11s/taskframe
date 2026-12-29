// project.go: the model. Reads a project: the folder .tasks with project.json (name, color, groups)
// and one folder per task with task.json (see FORMAT.md). It knows nothing about windows or processes.

package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
)

const (
	tasksFolder = ".tasks"
	maxFileSize = 256 << 10 // project.json and task.json are small; anything larger is not read
	maxTasks    = 200
)

// palette: the colors for projects and groups that name none. Muted, so that white or black text is readable.
var palette = []string{"#2f6fb3", "#2e8b6f", "#a35a17", "#8250a8", "#b0485a", "#4a7c2f", "#007c89", "#a1822a", "#5c6bc0", "#6b5b4b"}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// paletteColor is a color for a name, always the same one. offset makes groups differ from projects.
func paletteColor(name string, offset int) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(name)))
	return palette[(int(h.Sum32()%uint32(len(palette)))+offset)%len(palette)]
}

// colorOr is color if it is written as #rrggbb, else the color of the name.
func colorOr(color, name string, offset int) string {
	if colorPattern.MatchString(color) {
		return strings.ToLower(color)
	}
	return paletteColor(name, offset)
}

// Group is a heading in the list of tasks, with its color.
type Group struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

// Task is one task as the window shows it. Problem is "" when it can run, else a code: "badJson",
// "noCommand" (none for this system), "badCommand", "badWhen" or "badFields"; Detail says more.
type Task struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Group       string  `json:"group"`
	Order       int     `json:"order"`
	Command     string  `json:"command"` // as text, for the window
	Fields      []Field `json:"fields"`
	Problem     string  `json:"problem"`
	Detail      string  `json:"detail"`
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

// loaded is a project with the commands of its tasks (the window never gets them as a list of arguments).
type loaded struct {
	info     ProjectInfo
	commands map[string][]string // by the id of the task
}

type projectFile struct {
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	Groups []Group `json:"groups"`
}

type taskFile struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Group       string          `json:"group"`
	Order       int             `json:"order"`
	Command     json.RawMessage `json:"command"`
	When        *whenFile       `json:"when"`
	Fields      []Field         `json:"fields"`
}

// whenFile is the condition of a task: paths in the project folder that must be missing or must exist.
type whenFile struct {
	Missing pathList `json:"missing"`
	Exists  pathList `json:"exists"`
}

// pathList is one path or a list of paths.
type pathList []string

func (p *pathList) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*p = pathList{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return err
	}
	*p = many
	return nil
}

// readSmall reads a file that must not be large.
func readSmall(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxFileSize {
		return nil, fmt.Errorf("larger than %d KB", maxFileSize>>10)
	}
	return os.ReadFile(path)
}

// projectName is the name of the folder; for a root it is the whole path.
func projectName(abs string) string {
	name := filepath.Base(abs)
	if name == "" || name == "." || name == string(filepath.Separator) || strings.HasSuffix(name, ":\\") {
		return abs
	}
	return name
}

// loadProject reads the project at path. goos is the system the commands are for.
func loadProject(path, goos string) loaded {
	out := loaded{commands: map[string][]string{}}
	abs, err := filepath.Abs(path)
	if err != nil {
		out.info = ProjectInfo{Path: path, Err: "notFound", Detail: err.Error()}
		return out
	}
	st, err := os.Stat(abs)
	if err != nil {
		out.info = ProjectInfo{Path: abs, Err: "notFound", Detail: err.Error()}
		return out
	}
	if !st.IsDir() {
		out.info = ProjectInfo{Path: abs, Err: "notFolder"}
		return out
	}
	info := ProjectInfo{Path: abs, Name: projectName(abs), Groups: []Group{}, Tasks: []Task{}}
	root := filepath.Join(abs, tasksFolder)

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
	seen := map[string]bool{}
	for _, g := range pj.Groups {
		name := strings.TrimSpace(g.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		info.Groups = append(info.Groups, Group{Name: name, Color: colorOr(g.Color, name, 3)})
	}

	// the tasks: one folder each, with task.json
	entries, err := os.ReadDir(root)
	if err != nil {
		out.info = info
		return out
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || len(info.Tasks) >= maxTasks {
			continue
		}
		id := entry.Name()
		data, err := readSmall(filepath.Join(root, id, "task.json"))
		if err != nil {
			if os.IsNotExist(err) {
				continue // a folder without task.json is no task
			}
			info.Tasks = append(info.Tasks, Task{ID: id, Title: id, Problem: "badJson", Detail: err.Error()})
			continue
		}
		var tf taskFile
		task := Task{ID: id, Fields: []Field{}}
		if err := json.Unmarshal(data, &tf); err != nil {
			task.Title, task.Problem, task.Detail = id, "badJson", err.Error()
			info.Tasks = append(info.Tasks, task)
			continue
		}
		task.Title = strings.TrimSpace(tf.Title)
		if task.Title == "" {
			task.Title = id
		}
		task.Description = strings.TrimSpace(tf.Description)
		task.Group = strings.TrimSpace(tf.Group)
		task.Order = tf.Order
		args, problem := commandFor(tf.Command, goos)
		if problem == "" && tf.When != nil {
			if detail := checkWhen(tf.When); detail != "" {
				problem, task.Detail = "badWhen", detail
			} else {
				task.Blocked, task.BlockedPath = blockedBy(tf.When, abs)
			}
		}
		if problem == "" {
			if fields, detail := checkFields(tf.Fields); detail != "" {
				problem, task.Detail = "badFields", detail
			} else {
				task.Fields = fields
			}
		}
		if problem != "" {
			task.Problem = problem
		} else {
			task.Command = displayCommand(args)
			out.commands[id] = args
		}
		info.Tasks = append(info.Tasks, task)
	}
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
	// groups that only the tasks name come after the listed ones
	for _, task := range info.Tasks {
		if task.Group != "" && !seen[task.Group] {
			seen[task.Group] = true
			info.Groups = append(info.Groups, Group{Name: task.Group, Color: paletteColor(task.Group, 3)})
		}
	}
	info.HasTasks = len(info.Tasks) > 0
	out.info = info
	return out
}

// commandFor takes the command of a task.json: a list of words, or an object with a list for each system
// ("windows", "linux", "darwin") and "default". The second result is "" or the code of the problem.
func commandFor(raw json.RawMessage, goos string) ([]string, string) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, "noCommand"
	}
	var list []string
	if json.Unmarshal(raw, &list) != nil {
		var bySystem map[string][]string
		if json.Unmarshal(raw, &bySystem) != nil {
			return nil, "badCommand"
		}
		var ok bool
		if list, ok = bySystem[goos]; !ok {
			if list, ok = bySystem["default"]; !ok {
				return nil, "noCommand"
			}
		}
	}
	if len(list) == 0 {
		return nil, "noCommand"
	}
	if strings.TrimSpace(list[0]) == "" {
		return nil, "badCommand"
	}
	return list, ""
}

// checkWhen says what is wrong with a condition ("" if nothing): a path must lie inside the project folder.
func checkWhen(w *whenFile) string {
	for _, list := range []pathList{w.Missing, w.Exists} {
		for _, p := range list {
			if p == "" || !filepath.IsLocal(filepath.FromSlash(p)) {
				return fmt.Sprintf("%q is not a path inside the project", p)
			}
		}
	}
	return ""
}

// blockedBy looks at the disk: "" when the condition holds, else why not and the path that is the reason.
func blockedBy(w *whenFile, project string) (reason, path string) {
	for _, p := range w.Missing {
		if _, err := os.Lstat(filepath.Join(project, filepath.FromSlash(p))); err == nil {
			return "exists", p
		}
	}
	for _, p := range w.Exists {
		if _, err := os.Lstat(filepath.Join(project, filepath.FromSlash(p))); err != nil {
			return "missing", p
		}
	}
	return "", ""
}

// displayCommand is the command as one line for the window; words with spaces are in quotes.
func displayCommand(args []string) string {
	words := make([]string, len(args))
	for i, a := range args {
		if a == "" || strings.ContainsAny(a, " \t\"") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		words[i] = a
	}
	return strings.Join(words, " ")
}

// expand puts the project folder, the task folder and the values of the fields into the words of a command. Every
// name is replaced once, in the text as it was: a value that contains "{project}" stays as it is.
func expand(args []string, project, taskDir string, values map[string]string) []string {
	out := make([]string, len(args))
	pairs := []string{"{project}", project, "{task}", taskDir}
	for name, value := range values {
		pairs = append(pairs, "{"+name+"}", value)
	}
	replacer := strings.NewReplacer(pairs...)
	for i, a := range args {
		out[i] = replacer.Replace(a)
	}
	return out
}

// projectHead is name and color of a project without its tasks (for the list of recent projects).
func projectHead(path string) (name, color string, ok bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", "", false
	}
	name = projectName(abs)
	var pj projectFile
	if data, err := readSmall(filepath.Join(abs, tasksFolder, "project.json")); err == nil && json.Unmarshal(data, &pj) == nil {
		if strings.TrimSpace(pj.Name) != "" {
			name = strings.TrimSpace(pj.Name)
		}
		return name, colorOr(pj.Color, name, 0), true
	}
	return name, colorOr("", name, 0), true
}

// thisSystem is the name of the system for the commands.
var thisSystem = runtime.GOOS
