package app

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"taskframe/internal/tasks"
)

func TestCommandEnv(t *testing.T) {
	project := filepath.Join(t.TempDir(), "p")
	if got := commandEnv(project, ""); !reflect.DeepEqual(got, []string{"TASKFRAME_PROJECT=" + project}) {
		t.Errorf("without a task: %v", got)
	}
	want := []string{"TASKFRAME_PROJECT=" + project, "TASKFRAME_TASK=build", "TASKFRAME_TASK_DIR=" + filepath.Join(project, ".tasks", "build")}
	if got := commandEnv(project, "build"); !reflect.DeepEqual(got, want) {
		t.Errorf("with a task: %v", got)
	}
}

// Every little read goes through reader: nothing runs for a project that is not allowed, and what runs gets the
// environment that tasks get, besides what the read adds itself.
func TestReaderNeedsTrustAndGivesTheEnvironment(t *testing.T) {
	t.Setenv("TASKFRAME_TEST_HELPER", "whoami")
	s := newTestService(t)
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "a", "task.json"), `{"title":"A","command":["x"]}`)
	if read, status := s.reader(project, "a"); read != nil || status != "new" {
		t.Fatalf("not allowed yet: %v %q", read != nil, status)
	}
	if r := s.Trust(project); r.Err != "" {
		t.Fatal(r)
	}
	read, status := s.reader(project, "a")
	if read == nil || status != "" {
		t.Fatalf("allowed: %v %q", read != nil, status)
	}
	out, err := read([]string{os.Args[0]})
	if err != nil {
		t.Fatal(err)
	}
	want := "project=" + project + " task=a dir=" + filepath.Join(project, ".tasks", "a")
	if strings.TrimSpace(out) != want {
		t.Errorf("a read knows where it runs:\n got %q\nwant %q", strings.TrimSpace(out), want)
	}
	write(t, filepath.Join(project, ".tasks", "a", "extra.txt"), "changed")
	if read, status := s.reader(project, "a"); read != nil || status != "changed" {
		t.Errorf("the tasks changed: %v %q", read != nil, status)
	}
}

// A task starts only through start, and start asks first, whoever calls it.
func TestStartIsTheGate(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"a": "0"}, nil)
	l := loadForTest(t, project)
	task := findTask(&l, "a")
	write(t, filepath.Join(project, ".tasks", "a", "extra.txt"), "changed")
	r, res := s.start(project, launch{task: task, exec: l.Exec["a"], index: 1, total: 1})
	if r != nil || res.Err != "untrusted" || res.Detail != "changed" || res.Task != "a" {
		t.Errorf("start without permission: %v %+v", r != nil, res)
	}
	if got := ev.events(); got != "" {
		t.Errorf("nothing may have started: %s", got)
	}
}

// The window gets how a run ended with the event; it is the same that is kept for the next start.
func TestEventsCarryTheStatus(t *testing.T) {
	s, ev, project := seqProject(t, map[string]string{"ok": "0", "bad": "5"}, nil)
	write(t, filepath.Join(project, ".tasks", "both", "task.json"), `{"title":"Both","steps":["ok","bad"]}`)
	s.Trust(project)
	if r := s.RunMany(project, []string{"both"}, nil); r.Err != "" {
		t.Fatal(r)
	}
	first, second := waitDone(t, ev), waitDone(t, ev)
	end := waitSeq(t, ev)
	if first.Status.Kind != "done" || first.Status.Code != 0 || first.Status.At == 0 {
		t.Errorf("first step: %+v", first.Status)
	}
	if second.Status.Kind != "failed" || second.Status.Code != 5 {
		t.Errorf("second step: %+v", second.Status)
	}
	if end.Status.Kind != "failed" || end.Status.Code != 5 || end.Status.Ms != end.Ms {
		t.Errorf("the flow: %+v", end.Status)
	}
	if kept := s.LastRuns(project)["both"]; kept != end.Status {
		t.Errorf("what is kept is what was sent:\n kept %+v\n sent %+v", kept, end.Status)
	}
}

func loadForTest(t *testing.T, project string) tasks.Loaded {
	t.Helper()
	l := tasks.Load(project, thisSystem)
	if l.Info.Err != "" {
		t.Fatal(l.Info.Err)
	}
	return l
}
