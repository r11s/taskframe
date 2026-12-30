// Package tasks is the model: it reads a project, the folder .tasks with project.json (name, color, groups) and one
// folder per task with task.json (see docs/FORMAT.md), and checks what the person may type into the fields of a task.
// It knows nothing about windows or running tasks.
package tasks

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	// Folder is the name of the folder in a project that holds its tasks.
	Folder      = ".tasks"
	maxFileSize = 256 << 10 // project.json and task.json are small; anything larger is not read
	MaxTasks    = 200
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

type projectFile struct {
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	Groups []Group `json:"groups"`
}

type taskFile struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Group       string            `json:"group"`
	Order       int               `json:"order"`
	Command     json.RawMessage   `json:"command"`
	When        *whenFile         `json:"when"`
	Fields      []Field           `json:"fields"`
	Steps       []string          `json:"steps"`
	Auto        bool              `json:"auto"`
	Env         map[string]string `json:"env"`
	OkCodes     []int             `json:"okCodes"`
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

// parseTask reads one task.json (data) of the task with this id in the project abs. A task with a problem has Problem
// and Detail; one that can run as a program also gives its command words and environment.
func parseTask(id string, data []byte, goos, abs string) (task Task, args []string, env []string) {
	var tf taskFile
	task = Task{ID: id, Fields: []Field{}, Steps: []string{}, OkCodes: []int{}}
	if err := json.Unmarshal(data, &tf); err != nil {
		task.Title, task.Problem, task.Detail = id, "badJson", err.Error()
		return task, nil, nil
	}
	task.Title = strings.TrimSpace(tf.Title)
	if task.Title == "" {
		task.Title = id
	}
	task.Description = strings.TrimSpace(tf.Description)
	task.Group = normalizeGroup(tf.Group)
	task.Order = tf.Order
	task.Auto = tf.Auto && len(tf.Steps) == 0
	var problem string
	if len(tf.Steps) > 0 {
		// a flow: the tasks that it runs one after the other; it has no command, fields or environment of its own
		for _, step := range tf.Steps {
			task.Steps = append(task.Steps, strings.TrimSpace(step))
		}
		if len(tf.Command) > 0 && string(tf.Command) != "null" || len(tf.Fields) > 0 || len(tf.Env) > 0 || len(tf.OkCodes) > 0 {
			problem, task.Detail = "badSteps", "a task with steps has no command, fields, env or okCodes: it takes them from its steps"
		}
	} else {
		args, problem = commandFor(tf.Command, goos)
	}
	if problem == "" && tf.When != nil {
		if detail := checkWhen(tf.When); detail != "" {
			problem, task.Detail = "badWhen", detail
		} else {
			task.Blocked, task.BlockedPath = blockedBy(tf.When, abs)
		}
	}
	if problem == "" && len(task.Steps) == 0 {
		if fields, detail := checkFields(tf.Fields); detail != "" {
			problem, task.Detail = "badFields", detail
		} else {
			task.Fields = fields
		}
	}
	if problem == "" && len(task.Steps) == 0 {
		var detail string
		if env, detail = checkEnv(tf.Env); detail != "" {
			problem, task.Detail = "badEnv", detail
		}
	}
	if problem == "" && len(task.Steps) == 0 {
		codes, detail := checkOkCodes(tf.OkCodes)
		if detail != "" {
			problem, task.Detail = "badOkCodes", detail
		} else {
			task.OkCodes = codes
		}
	}
	if problem != "" {
		task.Problem = problem
	} else if len(task.Steps) == 0 {
		task.Command = displayCommand(args)
	}
	return task, args, env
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

// Expand puts the project folder, the task folder and the values of the fields into the words of a command. Every
// name is replaced once, in the text as it was: a value that contains "{project}" stays as it is.
func Expand(args []string, project, taskDir string, values map[string]string) []string {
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

// normalizeGroup is the name of a group as it is used: blanks around the parts removed, and "Parent/Child" kept only
// when both parts are there (else the slashes are dropped).
func normalizeGroup(name string) string {
	name = strings.TrimSpace(name)
	if i := strings.Index(name, "/"); i >= 0 {
		parent, child := strings.TrimSpace(name[:i]), strings.TrimSpace(name[i+1:])
		if parent != "" && child != "" {
			return parent + "/" + child
		}
		return strings.TrimSpace(strings.Trim(name, "/ \t"))
	}
	return name
}

// splitGroup is the parent and the title of a normalized group name.
func splitGroup(name string) (parent, title string) {
	if i := strings.Index(name, "/"); i > 0 {
		return name[:i], name[i+1:]
	}
	return "", name
}

// arrangeGroups makes the list of groups for the window: the ones of project.json first, in its order, then those that
// only a task names; a group inside another comes right after its parent (which is added if nobody listed it). A
// group has its own color if project.json gives a valid one; else a group inside another has the color of the parent,
// and a group of the top level one chosen from its name.
func arrangeGroups(listed []Group, tasks []Task) []Group {
	var names []string
	raw := map[string]string{}
	collapsed := map[string]bool{}
	add := func(name, color string) {
		if name == "" {
			return
		}
		if parent, _ := splitGroup(name); parent != "" {
			if _, ok := raw[parent]; !ok {
				names = append(names, parent)
				raw[parent] = ""
			}
		}
		if _, ok := raw[name]; ok {
			if raw[name] == "" && colorPattern.MatchString(color) {
				raw[name] = color
			}
			return
		}
		names = append(names, name)
		if colorPattern.MatchString(color) {
			raw[name] = strings.ToLower(color)
		} else {
			raw[name] = ""
		}
	}
	for _, g := range listed {
		add(normalizeGroup(g.Name), g.Color)
		if g.Collapsed && normalizeGroup(g.Name) != "" {
			collapsed[normalizeGroup(g.Name)] = true
		}
	}
	for _, task := range tasks {
		add(task.Group, "")
	}
	resolved := map[string]string{}
	out := make([]Group, 0, len(names))
	emit := func(name string) {
		parent, title := splitGroup(name)
		color := raw[name]
		if color == "" {
			if parent != "" {
				color = resolved[parent]
			} else {
				color = paletteColor(name, 3)
			}
		}
		resolved[name] = color
		out = append(out, Group{Name: name, Title: title, Parent: parent, Color: color, Collapsed: collapsed[name]})
	}
	for _, top := range names {
		if parent, _ := splitGroup(top); parent != "" {
			continue
		}
		emit(top)
		for _, name := range names {
			if parent, _ := splitGroup(name); parent == top {
				emit(name)
			}
		}
	}
	return out
}

func containsInt(list []int, n int) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}

// maxOkCodes is how many exit codes a task may list.
const maxOkCodes = 10

// checkOkCodes tests the "okCodes" of a task.json: whole numbers from 1 to 255, each once. The second result is ""
// or what is wrong. 0 always counts as success, so it need not be listed (and is dropped when it is).
func checkOkCodes(in []int) ([]int, string) {
	out := []int{}
	if len(in) > maxOkCodes {
		return nil, fmt.Sprintf("more than %d exit codes in okCodes", maxOkCodes)
	}
	for _, code := range in {
		if code < 0 || code > 255 {
			return nil, fmt.Sprintf("okCodes: %d is not an exit code (0 to 255)", code)
		}
		if code == 0 || containsInt(out, code) {
			continue
		}
		out = append(out, code)
	}
	return out, ""
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// checkEnv tests the "env" of a task.json and makes the "NAME=value" words for the program (in the order of the
// names). The second result is "" or what is wrong. TASKFRAME_ names are TaskFrame's own.
func checkEnv(env map[string]string) ([]string, string) {
	if len(env) > 20 {
		return nil, "more than 20 entries in env"
	}
	names := make([]string, 0, len(env))
	for name, value := range env {
		if !envName.MatchString(name) || strings.HasPrefix(strings.ToUpper(name), "TASKFRAME_") {
			return nil, fmt.Sprintf("env: %q is not a name for the environment", name)
		}
		if len(value) > 1000 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return nil, fmt.Sprintf("env: the value of %s is not valid", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	pairs := make([]string, len(names))
	for i, name := range names {
		pairs[i] = name + "=" + env[name]
	}
	return pairs, ""
}

const maxSteps = 20

// checkFlows looks at the steps of every flow: each must be an ordinary task that can run. A flow with a wrong step
// can not run ("badSteps"). A flow that has no condition of its own is locked while its first step is (the later
// steps are looked at when their turn comes).
func checkFlows(tasks []Task) {
	byID := make(map[string]*Task, len(tasks))
	for i := range tasks {
		byID[tasks[i].ID] = &tasks[i]
	}
	for i := range tasks {
		flow := &tasks[i]
		if len(flow.Steps) == 0 || flow.Problem != "" {
			continue
		}
		if detail := checkSteps(flow, byID); detail != "" {
			flow.Problem, flow.Detail = "badSteps", detail
			continue
		}
		if flow.Blocked == "" {
			first := byID[flow.Steps[0]]
			flow.Blocked, flow.BlockedPath = first.Blocked, first.BlockedPath
		}
	}
}

// checkSteps says what is wrong with the steps of a flow ("" if nothing).
func checkSteps(flow *Task, byID map[string]*Task) string {
	if len(flow.Steps) > maxSteps {
		return fmt.Sprintf("more than %d steps", maxSteps)
	}
	seen := map[string]bool{}
	for _, id := range flow.Steps {
		step := byID[id]
		switch {
		case id == flow.ID:
			return "a flow can not have itself as a step"
		case step == nil:
			return fmt.Sprintf("step %q: there is no such task", id)
		case len(step.Steps) > 0:
			return fmt.Sprintf("step %q is a flow itself (a flow does not run flows)", id)
		case step.Problem != "":
			return fmt.Sprintf("step %q can not run (%s)", id, step.Problem)
		case seen[id]:
			return fmt.Sprintf("step %q is there twice", id)
		}
		seen[id] = true
	}
	return ""
}
