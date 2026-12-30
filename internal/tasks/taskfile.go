// taskfile.go: reading one task.json: the file as it is written, the command for a system, when a task may run, what
// the command looks like and how the placeholders in it are filled.

package tasks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
		fields, detail := checkFields(tf.Fields)
		if detail != "" {
			problem, task.Detail = "badFields", detail
		} else if detail = secretInCommand(fields, args); detail != "" {
			problem, task.Detail = "badFields", detail
		} else {
			task.Fields = fields
			task.Auto = task.Auto && !HasSecret(fields) // a task that needs a password never starts by itself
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
