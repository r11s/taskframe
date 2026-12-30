package tasks

import (
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestOkCodes(t *testing.T) {
	for _, tc := range []struct {
		json    string
		problem string
		want    []int
	}{
		{`{"command":["x"]}`, "", []int{}},
		{`{"command":["x"],"okCodes":[1,2,1,0]}`, "", []int{1, 2}},
		{`{"command":["x"],"okCodes":[256]}`, "badOkCodes", nil},
		{`{"command":["x"],"okCodes":[-1]}`, "badOkCodes", nil},
		{`{"command":["x"],"okCodes":[1,2,3,4,5,6,7,8,9,10,11]}`, "badOkCodes", nil},
		{`{"steps":["a"],"okCodes":[1]}`, "badSteps", nil},
	} {
		task, _, _ := parseTask("t", []byte(tc.json), "linux", "/p")
		if task.Problem != tc.problem {
			t.Errorf("%s: problem %q, want %q (%s)", tc.json, task.Problem, tc.problem, task.Detail)
			continue
		}
		if tc.problem == "" && !reflect.DeepEqual(task.OkCodes, tc.want) {
			t.Errorf("%s: okCodes %v, want %v", tc.json, task.OkCodes, tc.want)
		}
	}
}

func TestCheckEnv(t *testing.T) {
	pairs, detail := checkEnv(map[string]string{"B_VAR": "2", "A_VAR": "x y"})
	if detail != "" || !reflect.DeepEqual(pairs, []string{"A_VAR=x y", "B_VAR=2"}) {
		t.Errorf("good: %v %q", pairs, detail)
	}
	if pairs, detail := checkEnv(nil); detail != "" || len(pairs) != 0 {
		t.Errorf("none: %v %q", pairs, detail)
	}
	for what, env := range map[string]map[string]string{
		"bad name":    {"A-B": "x"},
		"digit first": {"1A": "x"},
		"empty name":  {"": "x"},
		"own prefix":  {"taskframe_project": "x"},
		"newline":     {"A": "x\ny"},
		"long":        {"A": strings.Repeat("x", 1001)},
	} {
		if _, detail := checkEnv(env); detail == "" {
			t.Errorf("%s: accepted", what)
		}
	}
	many := map[string]string{}
	for i := 0; i < 21; i++ {
		many["V"+string(rune('A'+i))] = "x"
	}
	if _, detail := checkEnv(many); detail == "" {
		t.Error("too many")
	}
}

func TestBadEnvIsAProblem(t *testing.T) {
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "bad", "task.json"), `{"command":["x"],"env":{"A B":"c"}}`)
	found := false
	for _, task := range Load(project, runtime.GOOS).Info.Tasks {
		if task.ID == "bad" {
			found = true
			if task.Problem != "badEnv" || task.Detail == "" {
				t.Errorf("bad env: %+v", task)
			}
		}
	}
	if !found {
		t.Error("the task is listed")
	}
}

func flowTasks(t *testing.T, defs map[string]string) map[string]Task {
	t.Helper()
	dir := t.TempDir()
	for id, def := range defs {
		write(t, filepath.Join(dir, ".tasks", id, "task.json"), def)
	}
	by := map[string]Task{}
	for _, task := range Load(dir, "linux").Info.Tasks {
		by[task.ID] = task
	}
	return by
}

func TestLoadFlows(t *testing.T) {
	by := flowTasks(t, map[string]string{
		"a":        `{"command":["x"]}`,
		"b":        `{"command":["x"]}`,
		"locked":   `{"command":["x"],"when":{"exists":"nothing-here"}}`,
		"broken":   `{"title":"no command"}`,
		"ok":       `{"title":"Check","steps":["a"," b "]}`,
		"early":    `{"steps":["locked","a"]}`,
		"own":      `{"steps":["a"],"when":{"exists":"nothing-else"}}`,
		"missing":  `{"steps":["a","zzz"]}`,
		"nested":   `{"steps":["ok"]}`,
		"self":     `{"steps":["self"]}`,
		"twice":    `{"steps":["a","a"]}`,
		"badstep":  `{"steps":["broken"]}`,
		"both":     `{"steps":["a"],"command":["x"]}`,
		"fields":   `{"steps":["a"],"fields":[{"name":"x"}]}`,
		"auto":     `{"command":["x"],"auto":true}`,
		"autoflow": `{"steps":["a"],"auto":true}`,
		"many":     `{"steps":["a","b","a","b","a","b","a","b","a","b","a","b","a","b","a","b","a","b","a","b","a"]}`,
	})
	if f := by["ok"]; f.Problem != "" || len(f.Steps) != 2 || f.Steps[1] != "b" || f.Command != "" || f.Blocked != "" {
		t.Errorf("ok: %+v", f)
	}
	if f := by["early"]; f.Problem != "" || f.Blocked != "missing" || f.BlockedPath != "nothing-here" {
		t.Errorf("a flow is locked while its first step is: %+v", f)
	}
	if f := by["own"]; f.Blocked != "missing" || f.BlockedPath != "nothing-else" {
		t.Errorf("a flow with a condition of its own: %+v", f)
	}
	for _, id := range []string{"missing", "nested", "self", "twice", "badstep", "both", "fields", "many"} {
		if f := by[id]; f.Problem != "badSteps" || f.Detail == "" {
			t.Errorf("%s should be a problem: %+v", id, f)
		}
	}
	if !by["auto"].Auto || by["a"].Auto || by["autoflow"].Auto {
		t.Errorf("auto is for tasks with a command, not for flows: %v %v %v", by["auto"].Auto, by["a"].Auto, by["autoflow"].Auto)
	}
	if len(by["a"].Steps) != 0 || by["a"].Steps == nil {
		t.Errorf("an ordinary task has an empty list of steps: %#v", by["a"].Steps)
	}
}
