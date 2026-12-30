// checktask.go: checking a task.json before it is saved, with the rules of Load (also for the flows that use the task).

package tasks

import (
	"encoding/json"
	"path/filepath"
	"sort"
)

// Check is the result of CheckTask.
type Check struct {
	// Valid: the text may be saved.
	Valid bool `json:"valid"`
	// Problem is "" or the code of what is wrong with the task (see Task.Problem); "badJson" for a text that is not
	// JSON, "badTask" for JSON that is not an object. Detail says more.
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
	// Warn is "noCommand" when the task has no command for this system (it can be saved: it may be for another one).
	Warn string `json:"warn"`
	// Breaks lists flows that work now and would not work with this task (the saving is refused).
	Breaks []string `json:"breaks"`
	// Command is the command as text for this system, Text the file as it would be written (when it is JSON).
	Command string `json:"command"`
	Text    string `json:"text"`
}

// CheckTask looks at a task.json (data) for the task with this id in the project, as Load would, without writing.
// The task need not exist yet. Flows that use the task are looked at too: a task that becomes a flow while another
// flow runs it would break that flow.
func CheckTask(project, id string, data []byte, goos string) Check {
	var generic any
	if err := json.Unmarshal(data, &generic); err != nil {
		return Check{Problem: "badJson", Detail: err.Error(), Breaks: []string{}}
	}
	if _, ok := generic.(map[string]any); !ok {
		return Check{Problem: "badTask", Detail: "the file must be an object { ... }", Breaks: []string{}}
	}
	res := Check{Breaks: []string{}}
	if text, err := FormatTask(data); err == nil {
		res.Text = string(text)
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		res.Problem, res.Detail = "failed", err.Error()
		return res
	}
	var scratch Loaded
	scratch.Exec = map[string]Exec{}
	before, _ := readTasks(filepath.Join(abs, Folder), abs, goos, &scratch) // no folder: no tasks yet
	candidate, _, _ := parseTask(id, data, goos, abs)
	var after []Task
	for _, t := range before {
		if t.ID != id {
			after = append(after, t)
		}
	}
	after = append(after, candidate)
	broken := map[string]bool{}
	checked := append([]Task(nil), before...)
	checkFlows(checked)
	for _, t := range checked {
		if t.Problem != "" {
			broken[t.ID] = true
		}
	}
	checkFlows(after)
	for _, t := range after {
		if t.ID == id {
			candidate = t
			continue
		}
		if t.Problem != "" && !broken[t.ID] {
			res.Breaks = append(res.Breaks, t.ID)
		}
	}
	sort.Strings(res.Breaks)
	res.Command = candidate.Command
	switch candidate.Problem {
	case "":
	case "noCommand":
		res.Warn = "noCommand"
	default:
		res.Problem, res.Detail = candidate.Problem, candidate.Detail
	}
	res.Valid = res.Problem == "" && len(res.Breaks) == 0
	return res
}
