package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCheckFields(t *testing.T) {
	good, detail := checkFields([]Field{
		{Name: "message", Label: " Message ", Required: true},
		{Name: "mode", Type: "choice", Options: []string{"a", "b"}, Default: "zzz", Required: true, Pattern: "x"},
		{Name: "name", Type: "text", Options: []string{"ignored"}, Pattern: `[a-z]+`, Default: "abc"},
	})
	if detail != "" {
		t.Fatal(detail)
	}
	if good[0].Type != "text" || good[0].Label != "Message" {
		t.Errorf("text: %+v", good[0])
	}
	if good[1].Default != "a" || good[1].Required || good[1].Pattern != "" {
		t.Errorf("choice: %+v", good[1])
	}
	if good[2].Options != nil || good[2].re == nil {
		t.Errorf("name: %+v", good[2])
	}
	tooMany := make([]Field, maxFields+1)
	bad := map[string][]Field{
		"empty name":    {{Name: ""}},
		"name with -":   {{Name: "a-b"}},
		"digit first":   {{Name: "1a"}},
		"project taken": {{Name: "project"}},
		"task taken":    {{Name: "task"}},
		"twice":         {{Name: "a"}, {Name: "a"}},
		"unknown type":  {{Name: "a", Type: "date"}},
		"no options":    {{Name: "a", Type: "choice"}},
		"empty option":  {{Name: "a", Type: "choice", Options: []string{"x", ""}}},
		"same option":   {{Name: "a", Type: "choice", Options: []string{"x", "x"}}},
		"bad pattern":   {{Name: "a", Pattern: "("}},
		"bad default":   {{Name: "a", Pattern: "[a-z]+", Default: "A1"}},
		"too many":      tooMany,
	}
	for what, fields := range bad {
		if _, detail := checkFields(fields); detail == "" {
			t.Errorf("%s: accepted", what)
		}
	}
	if out, detail := checkFields(nil); detail != "" || len(out) != 0 {
		t.Errorf("none: %v %q", out, detail)
	}
}

func TestCheckValues(t *testing.T) {
	fields, detail := checkFields([]Field{
		{Name: "message", Label: "Message", Required: true},
		{Name: "branch", Pattern: `[A-Za-z0-9][A-Za-z0-9._/-]*`, Default: "main"},
		{Name: "mode", Type: "choice", Options: []string{"soft", "hard"}},
	})
	if detail != "" {
		t.Fatal(detail)
	}
	values, bad := checkValues(fields, map[string]string{"message": "  fix it  ", "other": "ignored"})
	if bad.Err != "" {
		t.Fatal(bad)
	}
	if !reflect.DeepEqual(values, map[string]string{"message": "fix it", "branch": "main", "mode": "soft"}) {
		t.Errorf("values: %v", values)
	}
	cases := []struct {
		name  string
		given map[string]string
		err   string
		who   string
	}{
		{"missing", nil, "fieldRequired", "Message"},
		{"blank", map[string]string{"message": "   "}, "fieldRequired", "Message"},
		{"newline", map[string]string{"message": "a\nb"}, "badValue", "Message"},
		{"control", map[string]string{"message": "a\x00b"}, "badValue", "Message"},
		{"too long", map[string]string{"message": strings.Repeat("x", maxValue+1)}, "badValue", "Message"},
		{"pattern", map[string]string{"message": "m", "branch": "-D"}, "badValue", "branch"},
		{"pattern whole", map[string]string{"message": "m", "branch": "ok name"}, "badValue", "branch"},
		{"not an option", map[string]string{"message": "m", "mode": "mixed"}, "badValue", "mode"},
	}
	for _, c := range cases {
		if _, got := checkValues(fields, c.given); got.Err != c.err || got.Detail != c.who {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	if _, got := checkValues(fields, map[string]string{"message": "ä ö ü 日本語", "branch": "feature/x-1.2"}); got.Err != "" {
		t.Errorf("good values: %+v", got)
	}
}

func TestExpandWithValues(t *testing.T) {
	got := expand([]string{"git", "commit", "-m", "{message}", "{project}"}, "/p", "/p/.tasks/x",
		map[string]string{"message": "see {project} and {task} {message}"})
	want := []string{"git", "commit", "-m", "see {project} and {task} {message}", "/p"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("a value is not expanded again: %v", got)
	}
}

func TestLoadProjectFields(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".tasks", "ok", "task.json"), `{"title":"Ok","command":["echo","{message}"],"fields":[{"name":"message","required":true}]}`)
	write(t, filepath.Join(dir, ".tasks", "bad", "task.json"), `{"title":"Bad","command":["echo"],"fields":[{"name":"x","type":"date"}]}`)
	write(t, filepath.Join(dir, ".tasks", "none", "task.json"), `{"title":"None","command":["echo"]}`)
	l := loadProject(dir, "linux")
	by := map[string]Task{}
	for _, task := range l.info.Tasks {
		by[task.ID] = task
	}
	if len(by["ok"].Fields) != 1 || by["ok"].Problem != "" {
		t.Errorf("ok: %+v", by["ok"])
	}
	if by["bad"].Problem != "badFields" || by["bad"].Detail == "" {
		t.Errorf("bad: %+v", by["bad"])
	}
	if _, ok := l.commands["bad"]; ok {
		t.Error("a task with bad fields must not run")
	}
	raw, _ := json.Marshal(by["none"])
	if !strings.Contains(string(raw), `"fields":[]`) {
		t.Errorf("a task without fields has an empty list for the window: %s", raw)
	}
}

func TestRunWithFields(t *testing.T) {
	s, ev, project := testService(t, "echo")
	raw, _ := json.Marshal(map[string]any{
		"title":   "Commit",
		"command": []string{os.Args[0], "-m", "{message}", "{mode}"},
		"fields": []map[string]any{
			{"name": "message", "label": "Message", "required": true},
			{"name": "mode", "type": "choice", "options": []string{"soft", "hard"}},
		},
	})
	write(t, filepath.Join(project, ".tasks", "c", "task.json"), string(raw))
	s.Trust(project)
	// nothing is started with a wrong value, and the person is not asked about trust first
	if r := s.Run(project, "c", map[string]string{}); r.Err != "fieldRequired" || r.Detail != "Message" {
		t.Fatalf("missing: %+v", r)
	}
	if r := s.Run(project, "c", map[string]string{"message": "x", "mode": "mixed"}); r.Err != "badValue" || r.Detail != "mode" {
		t.Fatalf("bad choice: %+v", r)
	}
	// one word, whatever is in it: no shell, no second expansion
	value := `fix "quotes" & $(rm -rf x); {project}`
	if r := s.Run(project, "c", map[string]string{"message": value, "mode": "hard"}); r.Err != "" {
		t.Fatalf("run: %+v", r)
	}
	waitDone(t, ev)
	if out := ev.text(project); !strings.Contains(out, "args: [-m "+value+" hard]") {
		t.Errorf("the value arrived as one word:\n%s", out)
	}
	// a task shows the command with the names, not with the values
	for _, task := range loadProject(project, thisSystem).info.Tasks {
		if task.ID == "c" && !strings.Contains(task.Command, "{message}") {
			t.Errorf("shown command: %s", task.Command)
		}
	}
}
