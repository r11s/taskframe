package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taskframe/internal/store"
)

// seqProject makes a service and a project; every task runs this test program as the helper "step". tasks: id ->
// what the step does (a number is the exit code, "sleep", "mkgit"); extra is added to task.json of a task.
func seqProject(t *testing.T, tasks map[string]string, extra map[string]map[string]any) (*Service, *sink, string) {
	t.Helper()
	t.Setenv("TASKFRAME_TEST_HELPER", "step")
	project := t.TempDir()
	for id, what := range tasks {
		def := map[string]any{"title": id, "command": []string{os.Args[0], what, id}}
		for k, v := range extra[id] {
			def[k] = v
		}
		raw, _ := json.Marshal(def)
		write(t, filepath.Join(project, ".tasks", id, "task.json"), string(raw))
	}
	s := New(Config{Memory: store.New(filepath.Join(t.TempDir(), "mem"))})
	ev := newSink()
	s.emit = ev.emit
	abs, _ := filepath.Abs(project)
	s.Trust(abs)
	return s, ev, abs
}

func waitSeq(t *testing.T, ev *sink) seqDoneEvent {
	t.Helper()
	select {
	case e := <-ev.seq:
		return e
	case <-time.After(20 * time.Second):
		t.Fatal("the sequence did not end")
		return seqDoneEvent{}
	}
}

func TestSequenceRunsInOrder(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "0", "c": "0"}, nil)
	if r := s.RunMany(project, []string{"a", "b", "c"}, nil); r.Err != "" {
		t.Fatalf("start: %+v", r)
	}
	end := waitSeq(t, ev)
	if end.Stopped != "" || end.Ran != 3 || end.Total != 3 {
		t.Errorf("end: %+v", end)
	}
	if got := ev.events(); got != "start:a done:a start:b done:b start:c done:c" {
		t.Errorf("order: %s", got)
	}
	for _, id := range []string{"a", "b", "c"} {
		if !strings.Contains(ev.text(project), "step ["+id+"]") {
			t.Errorf("no output of %s:\n%s", id, ev.text(project))
		}
	}
	// the project is free again
	if r := s.RunMany(project, []string{"a"}, nil); r.Err != "" {
		t.Errorf("again: %+v", r)
	}
	waitSeq(t, ev)
}

func TestSequenceStopsAtFailure(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "5", "c": "0"}, nil)
	if r := s.RunMany(project, []string{"a", "b", "c"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	end := waitSeq(t, ev)
	if end.Stopped != "failed" || end.Task != "b" || end.Ran != 2 || end.Total != 3 {
		t.Errorf("end: %+v", end)
	}
	if got := ev.events(); got != "start:a done:a start:b done:b" {
		t.Errorf("c must not run: %s", got)
	}
}

func TestSequenceConditionIsLookedAtAtTheStep(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"init": "mkgit", "add": "0"},
		map[string]map[string]any{"add": {"when": map[string]any{"exists": ".git"}}})
	// alone, "add" is locked
	if r := s.RunMany(project, []string{"add"}, nil); r.Err != "blocked" || r.Task != "add" || r.Detail != ".git" {
		t.Fatalf("alone: %+v", r)
	}
	// after "init" it is possible
	if r := s.RunMany(project, []string{"init", "add"}, nil); r.Err != "" {
		t.Fatalf("init, add: %+v", r)
	}
	if end := waitSeq(t, ev); end.Stopped != "" || end.Ran != 2 {
		t.Errorf("end: %+v", end)
	}
	// a step that is locked when its turn comes stops the sequence
	os.RemoveAll(filepath.Join(project, ".git"))
	write(t, filepath.Join(project, ".tasks", "first", "task.json"), mustJSON(map[string]any{"title": "first", "command": []string{os.Args[0], "0", "first"}}))
	s.Trust(project)
	if r := s.RunMany(project, []string{"first", "add"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	if end := waitSeq(t, ev); end.Stopped != "blocked" || end.Task != "add" || end.Detail != ".git" || end.Ran != 1 {
		t.Errorf("blocked: %+v", end)
	}
}

func mustJSON(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

func TestSequenceCancel(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "sleep", "b": "0"}, nil)
	if r := s.RunMany(project, []string{"a", "b"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	// a second start while the sequence runs
	if r := s.RunMany(project, []string{"b"}, nil); r.Err != "busy" {
		t.Errorf("busy: %+v", r)
	}
	time.Sleep(300 * time.Millisecond)
	s.Cancel(project)
	end := waitSeq(t, ev)
	if end.Stopped != "cancelled" || end.Task != "a" || end.Ran != 1 {
		t.Errorf("end: %+v", end)
	}
	if got := ev.events(); got != "start:a done:a" {
		t.Errorf("b must not run: %s", got)
	}
}

func TestSequenceNothingStartsOnABadStep(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "0"},
		map[string]map[string]any{"b": {"fields": []map[string]any{{"name": "m", "label": "Message", "required": true}}}})
	if r := s.RunMany(project, []string{"a", "b"}, nil); r.Err != "fieldRequired" || r.Task != "b" || r.Detail != "Message" {
		t.Errorf("missing input of the second step: %+v", r)
	}
	if r := s.RunMany(project, []string{"a", "nope"}, nil); r.Err != "noTask" || r.Task != "nope" {
		t.Errorf("unknown: %+v", r)
	}
	if r := s.RunMany(project, nil, nil); r.Err != "noTask" {
		t.Errorf("none: %+v", r)
	}
	if got := ev.events(); got != "" {
		t.Errorf("nothing may have started: %s", got)
	}
	// the inputs of each step go to its own command
	if r := s.RunMany(project, []string{"a", "b", "a"}, map[string]map[string]string{"b": {"m": "hello"}}); r.Err != "" {
		t.Fatal(r)
	}
	if end := waitSeq(t, ev); end.Total != 2 || end.Ran != 2 { // "a" twice is once
		t.Errorf("end: %+v", end)
	}
}

func TestSequenceNeedsTrust(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0"}, nil)
	write(t, filepath.Join(project, ".tasks", "a", "extra.txt"), "changed")
	if r := s.RunMany(project, []string{"a"}, nil); r.Err != "untrusted" || r.Detail != "changed" || r.Task != "a" {
		t.Errorf("%+v", r)
	}
	if got := ev.events(); got != "" {
		t.Errorf("nothing may have started: %s", got)
	}
}
