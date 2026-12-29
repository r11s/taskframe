package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseChoices(t *testing.T) {
	got := parseChoices("main\n\n  dev  \nmain\nbad\x01line\nfeature/x\r\n" + strings.Repeat("x", 201) + "\n")
	if want := []string{"main", "dev", "feature/x"}; !reflect.DeepEqual(got, want) {
		t.Errorf("choices: %q, want %q", got, want)
	}
	var many strings.Builder
	for i := 0; i < 500; i++ {
		many.WriteString("b" + strings.Repeat("0", 3) + string(rune('a'+i%26)) + string(rune('a'+i/26%26)) + "\n")
	}
	if n := len(parseChoices(many.String())); n != maxChoices {
		t.Errorf("at most %d choices, got %d", maxChoices, n)
	}
}

func TestCheckFieldsOptionsFrom(t *testing.T) {
	ok, detail := checkFields([]Field{{Name: "branch", Type: "choice", OptionsFrom: []string{"git", "branch"}}})
	if detail != "" || len(ok) != 1 || ok[0].Type != "choice" || len(ok[0].OptionsFrom) != 2 {
		t.Errorf("a choice with optionsFrom: %v %+v", detail, ok)
	}
	for name, f := range map[string]Field{
		"both":    {Name: "a", Type: "choice", Options: []string{"x"}, OptionsFrom: []string{"git"}},
		"control": {Name: "a", Type: "choice", OptionsFrom: []string{"git", "a\x01b"}},
		"empty":   {Name: "a", Type: "choice", OptionsFrom: []string{" "}},
		"toomany": {Name: "a", Type: "choice", OptionsFrom: make([]string, 21)},
	} {
		if _, detail := checkFields([]Field{f}); detail == "" {
			t.Errorf("%s should be refused", name)
		}
	}
	// a text field may have a default with variables, whatever its pattern
	if _, detail := checkFields([]Field{{Name: "m", Default: "{date} {git.files}", Pattern: "[a-z]+"}}); detail != "" {
		t.Errorf("default with variables: %s", detail)
	}
}

// choiceProject makes a project with a task whose field "branch" has its list from the helper "choices".
func choiceProject(t *testing.T) (*TaskService, string) {
	t.Helper()
	t.Setenv("TASKFRAME_TEST_HELPER", "choices")
	project := t.TempDir()
	def := map[string]any{
		"title":   "Switch",
		"command": []string{os.Args[0], "{branch}"},
		"fields":  []map[string]any{{"name": "branch", "type": "choice", "optionsFrom": []string{os.Args[0]}, "default": "dev"}},
	}
	raw, _ := json.Marshal(def)
	write(t, filepath.Join(project, ".tasks", "switch", "task.json"), string(raw))
	s := newTaskService(&memory{dir: filepath.Join(t.TempDir(), "mem")})
	abs, _ := filepath.Abs(project)
	return s, abs
}

func TestChoicesNeedTrust(t *testing.T) {
	s, project := choiceProject(t)
	if r := s.Choices(project, "switch", "branch"); r.Err != "untrusted" || r.Detail != "new" || len(r.Options) != 0 {
		t.Errorf("not allowed yet: %+v", r)
	}
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "dev"}}); r.Err != "untrusted" {
		t.Errorf("a task with a list from a command asks first: %+v", r)
	}
	s.Trust(project)
	r := s.Choices(project, "switch", "branch")
	if r.Err != "" || !reflect.DeepEqual(r.Options, []string{"main", "dev", "feature/x"}) || r.Default != "dev" {
		t.Errorf("allowed: %+v", r)
	}
	if r := s.Choices(project, "switch", "nothing"); r.Err != "noField" {
		t.Errorf("unknown field: %+v", r)
	}
	if r := s.Choices(project, "ghost", "branch"); r.Err != "noField" {
		t.Errorf("unknown task: %+v", r)
	}
}

func TestChoicesCheckedAtStart(t *testing.T) {
	s, project := choiceProject(t)
	s.Trust(project)
	ev := newSink()
	s.emit = ev.emit
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "gone"}}); r.Err != "badValue" || r.Detail != "branch" {
		t.Errorf("a value that is not in the list: %+v", r)
	}
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "feature/x"}}); r.Err != "" {
		t.Fatalf("a value from the list: %+v", r)
	}
	waitSeq(t, ev)
}

func TestReadCommandLimits(t *testing.T) {
	t.Setenv("TASKFRAME_TEST_HELPER", "sleep")
	started := time.Now()
	if _, err := readCommand(t.TempDir(), []string{"definitely-not-a-program-xyz"}); err == nil {
		t.Error("a program that does not exist is an error")
	}
	if time.Since(started) > 3*time.Second {
		t.Error("slow")
	}
}
