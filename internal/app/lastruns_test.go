package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"taskframe/internal/store"
)

func TestLastRunsOfTasksAndFlows(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "5", "c": "0"}, nil)
	write(t, filepath.Join(project, ".tasks", "ok", "task.json"), `{"title":"ok","steps":["a","c"]}`)
	write(t, filepath.Join(project, ".tasks", "bad", "task.json"), `{"title":"bad","steps":["a","b","c"]}`)
	s.Trust(project) // the tasks were added
	if got := s.LastRuns(project); got == nil || len(got) != 0 {
		t.Fatalf("nothing ran yet: %v", got)
	}

	// one task
	if r := s.Run(project, "a", nil); r.Err != "" {
		t.Fatal(r)
	}
	waitSeq(t, ev)
	got := s.LastRuns(project)
	if got["a"].Kind != "done" || got["a"].Code != 0 || got["a"].At == 0 || got["a"].Ms < 0 {
		t.Errorf("a: %+v", got["a"])
	}

	// a flow that goes through: the steps and the flow have a run
	if r := s.RunMany(project, []string{"ok"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	waitSeq(t, ev)
	got = s.LastRuns(project)
	if got["ok"].Kind != "done" || got["c"].Kind != "done" {
		t.Errorf("flow ok: %+v", got)
	}

	// a flow that fails at b: b and the flow failed, c was not run by this flow (it keeps the run from before)
	before := got["c"]
	if r := s.RunMany(project, []string{"bad"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	waitSeq(t, ev)
	got = s.LastRuns(project)
	if got["bad"].Kind != "failed" || got["bad"].Code != 5 || got["b"].Kind != "failed" || got["b"].Code != 5 {
		t.Errorf("flow bad: %+v", got)
	}
	if got["c"] != before {
		t.Errorf("c did not run: %+v, before %+v", got["c"], before)
	}

	// it is on the disk: another service on the same folder sees it
	s2 := New(Config{Memory: store.New(s.mem.Dir())})
	if s2.LastRuns(project)["bad"].Kind != "failed" {
		t.Error("not kept")
	}
	// a service without memory gives an empty answer, and does not fail
	if got := (&Service{}).LastRuns(project); len(got) != 0 {
		t.Errorf("no memory: %v", got)
	}
}

func TestLastRunOfACancelledTask(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"s": "sleep"}, nil)
	if r := s.RunMany(project, []string{"s"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	s.Cancel(project)
	waitSeq(t, ev)
	if got := s.LastRuns(project)["s"]; got.Kind != "cancelled" {
		t.Errorf("cancelled: %+v", got)
	}
}

func TestEndRunAndSeqRun(t *testing.T) {
	for _, c := range []struct {
		done doneEvent
		kind string
	}{
		{doneEvent{Code: 0}, "done"}, {doneEvent{Code: 3}, "failed"}, {doneEvent{Code: -1, Cancelled: true}, "cancelled"},
	} {
		if got := endRun(c.done); got.Kind != c.kind || got.Code != c.done.Code {
			t.Errorf("%+v: %+v", c.done, got)
		}
	}
	for _, c := range []struct {
		end  seqDoneEvent
		kind string
		code int
	}{
		{seqDoneEvent{}, "done", 0}, {seqDoneEvent{Stopped: "failed", Code: 7}, "failed", 7},
		{seqDoneEvent{Stopped: "cancelled"}, "cancelled", -1}, {seqDoneEvent{Stopped: "blocked"}, "startFailed", -1},
	} {
		if got := seqRun(c.end); got.Kind != c.kind || got.Code != c.code {
			t.Errorf("%+v: %+v", c.end, got)
		}
	}
}

func TestUsageCountsWhatThePersonStarts(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0", "b": "0", "c": "0"}, map[string]map[string]any{"c": {"auto": true}})
	write(t, filepath.Join(project, ".tasks", "flow", "task.json"), `{"title":"flow","steps":["a","b"]}`)
	s.Trust(project)
	if got := s.Usage(project); got == nil || len(got) != 0 {
		t.Fatalf("nothing yet: %v", got)
	}
	for _, id := range []string{"a", "flow", "c", "a"} {
		if r := s.RunMany(project, []string{id}, nil); r.Err != "" {
			t.Fatal(id, r)
		}
		waitSeq(t, ev)
	}
	var uses []string
	for _, u := range s.Usage(project) {
		if u.Last <= 0 {
			t.Errorf("no time: %+v", u)
		}
		uses = append(uses, u.Task+"="+strconv.Itoa(u.Count))
	}
	// a twice, the flow once (not its steps a and b), the auto task not at all
	if got := strings.Join(uses, " "); got != "a=2 flow=1" {
		t.Errorf("use: %q", got)
	}
	// a start that did not happen is not counted
	if r := s.RunMany(project, []string{"nothere"}, nil); r.Err == "" {
		t.Fatal("should fail")
	}
	if len(s.Usage(project)) != 2 {
		t.Error("a failed start was counted")
	}
	if got := (&Service{}).Usage(project); got == nil || len(got) != 0 {
		t.Errorf("no memory: %v", got)
	}
}
