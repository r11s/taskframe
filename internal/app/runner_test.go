package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	_ "taskframe/internal/testhelper"
	"testing"
	"time"

	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

// sink collects what the service sends to the windows.
type sink struct {
	mu     sync.Mutex
	output map[string]*strings.Builder
	done   chan doneEvent
	seq    chan seqDoneEvent
	order  []string // "start:<task>" and "done:<task>", in the order they came
	other  []string // everything that was sent but the output, written out
}

func newSink() *sink {
	return &sink{output: map[string]*strings.Builder{}, done: make(chan doneEvent, 16), seq: make(chan seqDoneEvent, 4)}
}

func (e *sink) events() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.order, " ")
}

func (e *sink) emit(name string, data any) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, isOutput := data.(outputEvent); !isOutput {
		e.other = append(e.other, name+" "+fmt.Sprintf("%+v", data))
	}
	switch ev := data.(type) {
	case outputEvent:
		if e.output[ev.Project] == nil {
			e.output[ev.Project] = &strings.Builder{}
		}
		e.output[ev.Project].WriteString(ev.Text)
	case doneEvent:
		e.order = append(e.order, "done:"+ev.Task)
		e.done <- ev
	case startedEvent:
		e.order = append(e.order, "start:"+ev.Task)
	case seqDoneEvent:
		e.seq <- ev
	}
}

func (e *sink) text(project string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if b := e.output[project]; b != nil {
		return b.String()
	}
	return ""
}

// service makes a service with a project that has one task that runs this test program as a helper.
func testService(t *testing.T, helper string, extraArgs ...string) (*Service, *sink, string) {
	t.Helper()
	t.Setenv("TASKFRAME_TEST_HELPER", helper)
	project := t.TempDir()
	command := append([]string{os.Args[0]}, extraArgs...)
	raw, _ := json.Marshal(map[string]any{"title": "T", "command": command})
	write(t, filepath.Join(project, ".tasks", "t", "task.json"), string(raw))
	s := New(Config{Memory: store.New(filepath.Join(t.TempDir(), "mem"))})
	ev := newSink()
	s.emit = ev.emit
	abs, _ := filepath.Abs(project)
	return s, ev, abs
}

func waitDone(t *testing.T, ev *sink) doneEvent {
	t.Helper()
	select {
	case d := <-ev.done:
		return d
	case <-time.After(20 * time.Second):
		t.Fatal("the task did not end")
		return doneEvent{}
	}
}

func TestRunNeedsTrust(t *testing.T) {
	s, ev, project := testService(t, "echo")
	if r := s.Run(project, "t", nil); r.Err != "untrusted" || r.Detail != "new" {
		t.Fatalf("first run: %+v", r)
	}
	if r := s.Trust(project); r.Err != "" {
		t.Fatal(r)
	}
	if r := s.Run(project, "t", nil); r.Err != "" {
		t.Fatalf("after trust: %+v", r)
	}
	waitDone(t, ev)
	// .tasks changes: the question comes again, as "changed"
	write(t, filepath.Join(project, ".tasks", "t", "extra.sh"), "echo")
	if r := s.Run(project, "t", nil); r.Err != "untrusted" || r.Detail != "changed" {
		t.Fatalf("after a change: %+v", r)
	}
}

func TestRunOutputAndCode(t *testing.T) {
	s, ev, project := testService(t, "echo", "with space", "x")
	s.Trust(project)
	r := s.Run(project, "t", nil)
	if r.Err != "" || r.Run == 0 || r.Command == "" {
		t.Fatalf("run: %+v", r)
	}
	done := waitDone(t, ev)
	if done.Code != 3 || done.Cancelled || done.Project != project || done.Run != r.Run {
		t.Errorf("done: %+v", done)
	}
	out := ev.text(project)
	for _, want := range []string{"line one", "line two (error output)", "project=true task=t", "args: [with space x]"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	// after the end a new run may start
	if r := s.Run(project, "t", nil); r.Err != "" {
		t.Errorf("second run: %+v", r)
	}
	waitDone(t, ev)
}

func TestRunErrors(t *testing.T) {
	s, _, project := testService(t, "echo")
	s.Trust(project)
	if r := s.Run(project, "nope", nil); r.Err != "noTask" {
		t.Errorf("no task: %+v", r)
	}
	if r := s.Run(filepath.Join(project, "missing"), "t", nil); r.Err != "noProject" {
		t.Errorf("no project: %+v", r)
	}
	// a task id is a name in .tasks, never a path
	if r := s.Run(project, "../../x", nil); r.Err != "noTask" {
		t.Errorf("path as id: %+v", r)
	}
	write(t, filepath.Join(project, ".tasks", "bad", "task.json"), `{"title":"x"}`)
	s.Trust(project)
	if r := s.Run(project, "bad", nil); r.Err != "problem" || r.Detail != "noCommand" {
		t.Errorf("problem: %+v", r)
	}
	write(t, filepath.Join(project, ".tasks", "missing", "task.json"), `{"command":["no-such-program-xyz"]}`)
	s.Trust(project)
	if r := s.Run(project, "missing", nil); r.Err != "startFailed" || r.Detail == "" {
		t.Errorf("start failed: %+v", r)
	}
}

func TestRunOEMOutput(t *testing.T) {
	s, ev, project := testService(t, "oem")
	s.Trust(project)
	s.Run(project, "t", nil)
	waitDone(t, ev)
	got := ev.text(project)
	if filepath.Separator == '\\' {
		if !strings.Contains(got, "gäng") || !strings.Contains(got, "üß") {
			t.Errorf("code page 850: %q", got)
		}
	} else if !strings.Contains(got, "g\u0084ng") {
		t.Errorf("Latin-1: %q", got)
	}
}

func TestCancelAndBusy(t *testing.T) {
	s, ev, project := testService(t, "sleep")
	s.Trust(project)
	if r := s.Run(project, "t", nil); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.Run(project, "t", nil); r.Err != "busy" {
		t.Errorf("second run while one runs: %+v", r)
	}
	// wait for the first output, then cancel
	for i := 0; i < 200 && !strings.Contains(ev.text(project), "started"); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(ev.text(project), "started") {
		t.Fatal("no output")
	}
	began := time.Now()
	s.Cancel(project)
	done := waitDone(t, ev)
	if !done.Cancelled || time.Since(began) > 10*time.Second {
		t.Errorf("cancel: %+v after %v", done, time.Since(began))
	}
	// The project is busy until the sequence is over (the event after the last "task:done"), not only until the task ended.
	waitSeq(t, ev)
	if r := s.Run(project, "t", nil); r.Err != "" { // free again
		t.Errorf("after the end: %+v", r)
	}
	s.stopAll()
	waitDone(t, ev)
}

func TestExample(t *testing.T) {
	dir := t.TempDir()
	s := New(Config{Memory: store.New("")})
	if r := s.CreateExample(dir); r.Err != "" {
		t.Fatal(r)
	}
	if r := s.CreateExample(dir); r.Err != "exists" {
		t.Errorf("second time: %+v", r)
	}
	for _, goos := range []string{"windows", "linux", "darwin"} {
		l := tasks.Load(dir, goos)
		if len(l.Info.Tasks) != 1 || l.Info.Tasks[0].Problem != "" || l.Info.Tasks[0].Group != "Example" {
			t.Errorf("%s: %+v", goos, l.Info.Tasks)
		}
	}
}

func TestProjectArg(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "sub", "f.txt"), "x")
	write(t, filepath.Join(dir, "file.txt"), "x")
	if got := projectArg([]string{"-psn_0_1", "", "file.txt", "sub"}, dir); got != filepath.Join(dir, "sub") {
		t.Errorf("relative: %s", got)
	}
	if got := projectArg([]string{dir}, ""); got != dir {
		t.Errorf("absolute: %s", got)
	}
	if got := projectArg([]string{"file.txt", "none"}, dir); got != "" {
		t.Errorf("no folder: %s", got)
	}
}

func TestRunBlocked(t *testing.T) {
	s, ev, project := testService(t, "echo")
	raw, _ := json.Marshal(map[string]any{"title": "Init", "command": []string{os.Args[0]}, "when": map[string]any{"missing": ".git"}})
	write(t, filepath.Join(project, ".tasks", "init", "task.json"), string(raw))
	s.Trust(project)
	// no .git: it runs
	if r := s.Run(project, "init", nil); r.Err != "" {
		t.Fatalf("no .git: %+v", r)
	}
	waitDone(t, ev)
	// .git is there: the service refuses, whatever the window thinks
	os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	if r := s.Run(project, "init", nil); r.Err != "blocked" || r.Detail != ".git" {
		t.Errorf("with .git: %+v", r)
	}
}

func TestRunOkCodes(t *testing.T) {
	for _, tc := range []struct {
		ok   []int
		want int
	}{{[]int{3}, 0}, {[]int{1, 3}, 0}, {[]int{4}, 3}, {nil, 3}} {
		s, ev, project := testService(t, "echo")
		raw, _ := json.Marshal(map[string]any{"title": "T", "command": []string{os.Args[0]}, "okCodes": tc.ok})
		write(t, filepath.Join(project, ".tasks", "t", "task.json"), string(raw))
		s.Trust(project)
		if r := s.Run(project, "t", nil); r.Err != "" {
			t.Fatalf("%v: %+v", tc.ok, r)
		}
		if done := waitDone(t, ev); done.Code != tc.want {
			t.Errorf("okCodes %v: the program ended with 3, reported %d, want %d", tc.ok, done.Code, tc.want)
		}
	}
}

func TestOkCodesInAFlowStepKeepTheFlowGoing(t *testing.T) {
	s, ev, project := testService(t, "echo")
	raw, _ := json.Marshal(map[string]any{"title": "T", "command": []string{os.Args[0]}, "okCodes": []int{3}})
	write(t, filepath.Join(project, ".tasks", "t", "task.json"), string(raw))
	write(t, filepath.Join(project, ".tasks", "u", "task.json"), string(raw))
	write(t, filepath.Join(project, ".tasks", "f", "task.json"), `{"title":"F","steps":["t","u"]}`)
	s.Trust(project)
	if r := s.Run(project, "f", nil); r.Err != "" {
		t.Fatal(r)
	}
	select {
	case end := <-ev.seq:
		if end.Stopped != "" {
			t.Fatalf("the flow stopped: %+v", end)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the flow did not end")
	}
}
