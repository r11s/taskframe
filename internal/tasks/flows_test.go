package tasks

import (
	"path/filepath"
	"testing"
)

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
