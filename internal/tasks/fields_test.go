package tasks

import (
	"encoding/json"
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
	values, bad := CheckValues(fields, map[string]string{"message": "  fix it  ", "other": "ignored"})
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
		if _, got := CheckValues(fields, c.given); got.Err != c.err || got.Detail != c.who {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	if _, got := CheckValues(fields, map[string]string{"message": "ä ö ü 日本語", "branch": "feature/x-1.2"}); got.Err != "" {
		t.Errorf("good values: %+v", got)
	}
}

func TestExpandWithValues(t *testing.T) {
	got := Expand([]string{"git", "commit", "-m", "{message}", "{project}"}, "/p", "/p/.tasks/x",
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
	l := Load(dir, "linux")
	by := map[string]Task{}
	for _, task := range l.Info.Tasks {
		by[task.ID] = task
	}
	if len(by["ok"].Fields) != 1 || by["ok"].Problem != "" {
		t.Errorf("ok: %+v", by["ok"])
	}
	if by["bad"].Problem != "badFields" || by["bad"].Detail == "" {
		t.Errorf("bad: %+v", by["bad"])
	}
	if _, ok := l.Exec["bad"]; ok {
		t.Error("a task with bad fields must not run")
	}
	raw, _ := json.Marshal(by["none"])
	if !strings.Contains(string(raw), `"fields":[]`) {
		t.Errorf("a task without fields has an empty list for the window: %s", raw)
	}
}

func TestSecretFields(t *testing.T) {
	good, detail := checkFields([]Field{{Name: "pass", Secret: true, Required: true}, {Name: "token", Secret: true}})
	if detail != "" || !good[0].Secret || !good[1].Secret || !HasSecret(good) {
		t.Fatalf("two secrets: %q %+v", detail, good)
	}
	if HasSecret([]Field{{Name: "a"}}) {
		t.Error("a field that is not secret")
	}
	if got := SecretEnv("pass"); got != "TASKFRAME_SECRET_PASS" {
		t.Errorf("the variable: %s", got)
	}
	// what a secret must not be
	bad := map[string][]Field{
		"a choice":          {{Name: "p", Type: "choice", Options: []string{"a"}, Secret: true}},
		"with a default":    {{Name: "p", Secret: true, Default: "hunter2"}},
		"the same variable": {{Name: "pass", Secret: true}, {Name: "PASS", Secret: true}},
	}
	for what, fields := range bad {
		if _, detail := checkFields(fields); detail == "" {
			t.Errorf("%s: should be refused", what)
		}
	}
	// the same names without secret are fine: the rule is about the variable
	if _, detail := checkFields([]Field{{Name: "pass"}, {Name: "PASS"}}); detail != "" {
		t.Errorf("plain fields: %s", detail)
	}
	// a secret keeps its blanks, a plain text does not
	values, badValue := CheckValues([]Field{{Name: "p", Type: "text", Secret: true}, {Name: "q", Type: "text"}}, map[string]string{"p": "  a b  ", "q": "  a b  "})
	if badValue.Err != "" || values["p"] != "  a b  " || values["q"] != "a b" {
		t.Errorf("blanks: %+v %+v", values, badValue)
	}
	// a secret is required when it says so, and a control character is refused without telling the value
	if _, badValue := CheckValues([]Field{{Name: "p", Type: "text", Secret: true, Required: true, Label: "Password"}}, map[string]string{"p": ""}); badValue.Err != "fieldRequired" || badValue.Detail != "Password" {
		t.Errorf("required: %+v", badValue)
	}
	if _, badValue := CheckValues([]Field{{Name: "p", Type: "text", Secret: true}}, map[string]string{"p": "abc\ndef"}); badValue.Err != "badValue" || strings.Contains(badValue.Detail, "abc") {
		t.Errorf("control character: %+v", badValue)
	}
}

func TestSecretInTheCommand(t *testing.T) {
	project := projectWith(t, map[string]string{
		"ok":    `{"command":["deploy.sh","{user}"],"fields":[{"name":"user"},{"name":"pass","secret":true}],"auto":true}`,
		"leaks": `{"command":["deploy.sh","--password={pass}"],"fields":[{"name":"pass","secret":true}]}`,
		"plain": `{"command":["deploy.sh","--password={pass}"],"fields":[{"name":"pass"}]}`,
	})
	byID := map[string]Task{}
	for _, task := range Load(project, "linux").Info.Tasks {
		byID[task.ID] = task
	}
	if task := byID["ok"]; task.Problem != "" || !task.Fields[1].Secret {
		t.Errorf("a secret that is not in the command: %+v", task)
	} else if task.Auto {
		t.Error("a task with a secret never starts by itself")
	}
	if task := byID["leaks"]; task.Problem != "badFields" || !strings.Contains(task.Detail, "TASKFRAME_SECRET_PASS") {
		t.Errorf("a secret in the command line: %+v", task)
	}
	if task := byID["plain"]; task.Problem != "" {
		t.Errorf("a plain field may be in the command: %+v", task)
	}
	// the editor checks with the same rule
	if c := CheckTask(project, "x", []byte(`{"command":["a","{p}"],"fields":[{"name":"p","secret":true}]}`), "linux"); c.Problem != "badFields" {
		t.Errorf("CheckTask: %+v", c)
	}
}
