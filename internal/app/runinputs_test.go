package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taskframe/internal/tasks"
)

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
	for _, task := range tasks.Load(project, thisSystem).Info.Tasks {
		if task.ID == "c" && !strings.Contains(task.Command, "{message}") {
			t.Errorf("shown command: %s", task.Command)
		}
	}
}
func TestRunWithEnv(t *testing.T) {
	s, ev, project := testService(t, "env")
	raw, _ := json.Marshal(map[string]any{"title": "E", "command": []string{os.Args[0]}, "env": map[string]string{"TF_TEST_VAR": "from the task"}})
	write(t, filepath.Join(project, ".tasks", "t", "task.json"), string(raw))
	s.Trust(project)
	if r := s.Run(project, "t", nil); r.Err != "" {
		t.Fatal(r)
	}
	waitDone(t, ev)
	if out := ev.text(project); !strings.Contains(out, "TF_TEST_VAR=from the task") {
		t.Errorf("the program has the environment of the task:\n%s", out)
	}
	// a bad env makes the task unusable
	write(t, filepath.Join(project, ".tasks", "bad", "task.json"), `{"command":["x"],"env":{"A B":"c"}}`)
	for _, task := range tasks.Load(project, thisSystem).Info.Tasks {
		if task.ID == "bad" && (task.Problem != "badEnv" || task.Detail == "") {
			t.Errorf("bad env: %+v", task)
		}
	}
}
func TestRunFlow(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "0", "c": "7"}, nil)
	write(t, filepath.Join(project, ".tasks", "both", "task.json"), `{"title":"Both","steps":["a","b"]}`)
	write(t, filepath.Join(project, ".tasks", "bad", "task.json"), `{"title":"Bad","steps":["a","c","b"]}`)
	write(t, filepath.Join(project, ".tasks", "ghost", "task.json"), `{"title":"Ghost","steps":["a","nope"]}`)
	s.Trust(project)
	if r := s.RunMany(project, []string{"both"}, nil); r.Err != "" || r.Task != "a" {
		t.Fatalf("flow: %+v", r)
	}
	end := waitSeq(t, ev)
	if end.Stopped != "" || end.Total != 2 || end.Ran != 2 || end.Ms <= 0 {
		t.Errorf("end: %+v", end)
	}
	if got := ev.events(); got != "start:a done:a start:b done:b" {
		t.Errorf("order: %s", got)
	}
	// a flow that fails at its second step
	if r := s.Run(project, "bad", nil); r.Err != "" {
		t.Fatalf("bad flow: %+v", r)
	}
	if end := waitSeq(t, ev); end.Stopped != "failed" || end.Task != "c" || end.Code != 7 || end.Ran != 2 || end.Total != 3 {
		t.Errorf("failed flow: %+v", end)
	}
	// a flow with a wrong step does not start at all
	if r := s.RunMany(project, []string{"ghost"}, nil); r.Err != "problem" || r.Detail != "badSteps" || r.Task != "ghost" {
		t.Errorf("ghost: %+v", r)
	}
	// a flow and one of its tasks together: every task once
	if r := s.RunMany(project, []string{"a", "both"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	if end := waitSeq(t, ev); end.Total != 2 {
		t.Errorf("a task once: %+v", end)
	}
	// the inputs of the steps come by the id of the step
	write(t, filepath.Join(project, ".tasks", "in", "task.json"), `{"title":"In","command":["`+filepath.ToSlash(os.Args[0])+`","0","x","{m}"],"fields":[{"name":"m","required":true}]}`)
	write(t, filepath.Join(project, ".tasks", "inflow", "task.json"), `{"title":"Flow","steps":["a","in"]}`)
	s.Trust(project)
	if r := s.RunMany(project, []string{"inflow"}, nil); r.Err != "fieldRequired" || r.Task != "in" {
		t.Errorf("the input of a step is required: %+v", r)
	}
	if r := s.RunMany(project, []string{"inflow"}, map[string]map[string]string{"in": {"m": "hello"}}); r.Err != "" {
		t.Fatal(r)
	}
	waitSeq(t, ev)
}

func TestSecretFieldIsOnlyInTheEnvironment(t *testing.T) {
	s, ev, project := testService(t, "secret")
	raw, _ := json.Marshal(map[string]any{
		"title":   "Deploy",
		"command": []string{os.Args[0], "{user}"},
		"fields": []map[string]any{
			{"name": "user", "required": true},
			{"name": "pass", "required": true, "secret": true},
		},
	})
	write(t, filepath.Join(project, ".tasks", "d", "task.json"), string(raw))
	s.Trust(project)
	const password = "  Geh€im 123!  " // blanks belong to it, and so does the euro sign
	r := s.Run(project, "d", map[string]string{"user": "rainer", "pass": password})
	if r.Err != "" {
		t.Fatalf("run: %+v", r)
	}
	waitDone(t, ev)
	out := ev.text(project)
	if !strings.Contains(out, "TASKFRAME_SECRET_PASS="+password+" ") {
		t.Errorf("the program reads the secret from the environment, as it was typed:\n%s", out)
	}
	if !strings.Contains(out, "args=[rainer]") {
		t.Errorf("the plain value is a word of the command, the secret is not:\n%s", out)
	}
	// the secret is in no result and no event but the output of the program itself
	if strings.Contains(r.Command, "Geh") || strings.Contains(fmt.Sprintf("%+v", r), "Geh") {
		t.Errorf("the result of the start: %+v", r)
	}
	ev.mu.Lock()
	others := strings.Join(ev.other, "\n")
	ev.mu.Unlock()
	if strings.Contains(others, "Geh") {
		t.Errorf("an event carries the secret:\n%s", others)
	}
	// and nothing in the folder where the program remembers things
	filepath.Walk(s.mem.Dir(), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			if data, _ := os.ReadFile(path); strings.Contains(string(data), "Geh") {
				t.Errorf("%s keeps the secret:\n%s", path, data)
			}
		}
		return nil
	})
	// a secret that is required must be given; a wrong plain value is still wrong
	if r := s.Run(project, "d", map[string]string{"user": "rainer", "pass": ""}); r.Err != "fieldRequired" || r.Detail != "pass" {
		t.Errorf("an empty secret: %+v", r)
	}
}
