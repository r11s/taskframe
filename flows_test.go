package main

import (
	"os"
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
	for _, task := range loadProject(dir, "linux").info.Tasks {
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
