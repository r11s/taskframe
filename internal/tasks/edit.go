// edit.go: what the editor needs beyond the writing of write.go: checking a task.json before it is saved (with
// the rules of Load, also for the flows that use the task), writing it in the layout of the other files, replacing and
// deleting a task.

package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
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
	scratch.Commands, scratch.Env = map[string][]string{}, map[string][]string{}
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

// ReplaceTask writes a new task.json for a task that exists (the old file is replaced whole, never half).
func ReplaceTask(project, id string, data []byte) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a good name for a task", id)
	}
	if len(data) > maxFileSize || !json.Valid(data) {
		return fmt.Errorf("task.json of %s is too large or not valid JSON", id)
	}
	root, _, err := tasksDir(project, false)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", dir)
	}
	return writeAtomic(dir, "task.json", normalizeText(data))
}

// NotEmptyError is the error of DeleteTask when the folder of the task holds more than task.json: the program
// deletes nothing that it did not write.
type NotEmptyError struct{ Names []string }

func (e *NotEmptyError) Error() string {
	return "the folder of the task holds other files: " + strings.Join(e.Names, ", ")
}

// DeleteTask deletes the folder of a task, if there is nothing else in it than task.json.
func DeleteTask(project, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a good name for a task", id)
	}
	root, _, err := tasksDir(project, false)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var others []string
	for _, e := range entries {
		if e.Name() != "task.json" {
			others = append(others, e.Name())
		}
	}
	if len(others) > 0 {
		return &NotEmptyError{Names: others}
	}
	if err := os.Remove(filepath.Join(dir, "task.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(dir)
}

// TasksUsing gives the ids of the flows of the project that have the task as a step.
func TasksUsing(project, id, goos string) []string {
	out := []string{}
	for _, t := range Load(project, goos).Info.Tasks {
		for _, step := range t.Steps {
			if step == id {
				out = append(out, t.ID)
				break
			}
		}
	}
	return out
}

// AsNotEmpty tells whether err is a NotEmptyError and gives it.
func AsNotEmpty(err error) (*NotEmptyError, bool) {
	var ne *NotEmptyError
	if errors.As(err, &ne) {
		return ne, true
	}
	return nil, false
}

// --- the layout of a task.json ---

// node is a piece of JSON with the order of its keys kept.
type node struct {
	kind  byte // 'o' object, 'a' array, 's' scalar
	text  string
	keys  []string
	items []node
}

func readNode(dec *json.Decoder) (node, error) {
	tok, err := dec.Token()
	if err != nil {
		return node{}, err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v == '{' {
			n := node{kind: 'o'}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return node{}, err
				}
				child, err := readNode(dec)
				if err != nil {
					return node{}, err
				}
				n.keys = append(n.keys, kt.(string))
				n.items = append(n.items, child)
			}
			_, err := dec.Token()
			return n, err
		}
		n := node{kind: 'a'}
		for dec.More() {
			child, err := readNode(dec)
			if err != nil {
				return node{}, err
			}
			n.items = append(n.items, child)
		}
		_, err := dec.Token()
		return n, err
	case string:
		return node{kind: 's', text: quote(v)}, nil
	case json.Number:
		return node{kind: 's', text: v.String()}, nil
	case bool:
		return node{kind: 's', text: strconv.FormatBool(v)}, nil
	case nil:
		return node{kind: 's', text: "null"}, nil
	}
	return node{}, errors.New("unexpected JSON")
}

// quote writes a string as JSON without turning < > & into \u escapes (commands have them).
func quote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(buf.String(), "\n")
}

const inlineWidth = 100

func (n node) write(buf *bytes.Buffer, indent string) {
	switch n.kind {
	case 's':
		buf.WriteString(n.text)
	case 'a':
		if len(n.items) == 0 {
			buf.WriteString("[]")
			return
		}
		simple := true
		parts := make([]string, len(n.items))
		for i, it := range n.items {
			if it.kind != 's' {
				simple = false
				break
			}
			parts[i] = it.text
		}
		if simple {
			line := "[" + strings.Join(parts, ", ") + "]"
			if len(indent)+len(line) <= inlineWidth {
				buf.WriteString(line)
				return
			}
		}
		buf.WriteString("[\n")
		for i, it := range n.items {
			buf.WriteString(indent + "  ")
			it.write(buf, indent+"  ")
			if i < len(n.items)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "]")
	case 'o':
		if len(n.items) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		for i, it := range n.items {
			buf.WriteString(indent + "  " + quote(n.keys[i]) + ": ")
			it.write(buf, indent+"  ")
			if i < len(n.items)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "}")
	}
}

// FormatTask writes a JSON text in the layout of the task files: two blanks, the order of the keys kept, lists of
// words on one line when they fit. LF line ends and one at the end.
func FormatTask(data []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	n, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("more than one value")
	}
	var buf bytes.Buffer
	n.write(&buf, "")
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
