// runner.go: runs one task as a program of the system and sends its output to the window. Only one task runs
// at a time in a project. The output of the program (standard output and error together) goes to the window in
// pieces every 40 ms, so a task that writes a lot does not flood the window.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const flushEvery = 40 * time.Millisecond

// outputEvent is a piece of output, doneEvent the end of a run. The window knows its project by Project.
type outputEvent struct {
	Project string `json:"project"`
	Run     int    `json:"run"`
	Text    string `json:"text"`
}

type doneEvent struct {
	Project   string `json:"project"`
	Run       int    `json:"run"`
	Code      int    `json:"code"`
	Cancelled bool   `json:"cancelled"`
	Ms        int64  `json:"ms"`
}

// run is a task that is running.
type run struct {
	id        int
	project   string
	cmd       *exec.Cmd
	cancelled atomic.Bool
	finished  chan struct{}
}

// RunResult is the answer to Run. Err is "" (it started), or "noProject", "noTask", "problem", "blocked"
// (the condition "when" of the task does not hold; Detail: the path), "untrusted" (Detail: "new" or "changed"),
// "fieldRequired" or "badValue" (Detail: the field), "busy" or "startFailed".
type RunResult struct {
	Err     string `json:"err"`
	Detail  string `json:"detail"`
	Run     int    `json:"run"`
	Command string `json:"command"`
}

// Run starts a task. The task is found by its id in the project as it is now on the disk: the window cannot name
// a program by itself. values are what the person put into the fields of the task (by the name of the field).
func (s *TaskService) Run(project, id string, values map[string]string) RunResult {
	l := loadProject(project, thisSystem)
	if l.info.Err != "" {
		return RunResult{Err: "noProject", Detail: l.info.Detail}
	}
	var task *Task
	for i := range l.info.Tasks {
		if l.info.Tasks[i].ID == id {
			task = &l.info.Tasks[i]
		}
	}
	if task == nil {
		return RunResult{Err: "noTask", Detail: id}
	}
	args, ok := l.commands[id]
	if !ok {
		return RunResult{Err: "problem", Detail: task.Problem}
	}
	// The condition is looked at again now, not as it was when the window read the project.
	if task.Blocked != "" {
		return RunResult{Err: "blocked", Detail: task.BlockedPath}
	}
	checked, bad := checkValues(task.Fields, values)
	if bad.Err != "" {
		return bad
	}
	if status := s.trustStatus(l.info.Path); status != "" {
		return RunResult{Err: "untrusted", Detail: status, Command: task.Command}
	}
	return s.start(l.info.Path, id, args, task.Command, checked)
}

// start runs the command in the folder of the project.
func (s *TaskService) start(project, id string, args []string, shown string, values map[string]string) RunResult {
	key := sameKey(project)
	s.mu.Lock()
	if s.runs[key] != nil {
		s.mu.Unlock()
		return RunResult{Err: "busy"}
	}
	taskDir := filepath.Join(project, tasksFolder, id)
	words := expand(args, project, taskDir, values)
	cmd := exec.Command(words[0], words[1:]...)
	cmd.Dir = project
	cmd.Env = append(os.Environ(), "TASKFRAME_PROJECT="+project, "TASKFRAME_TASK="+id, "TASKFRAME_TASK_DIR="+taskDir)
	prepare(cmd)
	reader, writer, err := os.Pipe()
	if err != nil {
		s.mu.Unlock()
		return RunResult{Err: "startFailed", Detail: err.Error()}
	}
	cmd.Stdout, cmd.Stderr = writer, writer
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		reader.Close()
		writer.Close()
		return RunResult{Err: "startFailed", Detail: startError(err, words[0])}
	}
	writer.Close() // only the program writes now
	s.nextRun++
	r := &run{id: s.nextRun, project: project, cmd: cmd, finished: make(chan struct{})}
	s.runs[key] = r
	s.mu.Unlock()
	go s.pump(r, reader, key)
	return RunResult{Run: r.id, Command: shown}
}

// startError says in a few words why a program did not start.
func startError(err error, name string) string {
	if pe, ok := err.(*exec.Error); ok {
		return fmt.Sprintf("%s: %v", pe.Name, pe.Err)
	}
	if pe, ok := err.(*os.PathError); ok {
		return fmt.Sprintf("%s: %v", name, pe.Err)
	}
	return err.Error()
}

// pump reads the output until the program has ended, and tells the window how it ended.
func (s *TaskService) pump(r *run, source *os.File, key string) {
	began := time.Now()
	exited := make(chan error, 1)
	go func() { exited <- r.cmd.Wait() }()

	var (
		mu      sync.Mutex // the text that waits
		flushMu sync.Mutex // one piece after the other
		pending strings.Builder
		timer   *time.Timer
	)
	flush := func() {
		flushMu.Lock()
		defer flushMu.Unlock()
		mu.Lock()
		text := pending.String()
		pending.Reset()
		timer = nil
		mu.Unlock()
		if text != "" {
			s.emit("task:output", outputEvent{Project: r.project, Run: r.id, Text: text})
		}
	}
	add := func(text string) {
		if text == "" {
			return
		}
		mu.Lock()
		pending.WriteString(text)
		if timer == nil {
			timer = time.AfterFunc(flushEvery, flush)
		}
		mu.Unlock()
	}

	dec := &decoder{oem: runtime.GOOS == "windows"}
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 8192)
		for {
			n, err := source.Read(buf)
			if n > 0 {
				add(dec.write(buf[:n]))
			}
			if err != nil {
				return
			}
		}
	}()

	waitErr := <-exited
	// A program that started others may leave the pipe open: after the end of the program only a moment is waited.
	select {
	case <-readerDone:
	case <-time.After(500 * time.Millisecond):
		source.Close()
		<-readerDone
	}
	source.Close()
	add(dec.finish())
	mu.Lock()
	if timer != nil {
		timer.Stop()
	}
	mu.Unlock()
	flush()

	code := 0
	if waitErr != nil {
		code = -1
		if ee, ok := waitErr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	s.mu.Lock()
	delete(s.runs, key)
	s.mu.Unlock()
	close(r.finished)
	s.emit("task:done", doneEvent{Project: r.project, Run: r.id, Code: code, Cancelled: r.cancelled.Load(), Ms: time.Since(began).Milliseconds()})
}

// Cancel stops the task that runs in the project, with everything it started.
func (s *TaskService) Cancel(project string) {
	abs, err := filepath.Abs(project)
	if err != nil {
		return
	}
	s.cancelKey(sameKey(abs))
}

func (s *TaskService) cancelKey(key string) {
	s.mu.Lock()
	r := s.runs[key]
	s.mu.Unlock()
	if r == nil {
		return
	}
	r.cancelled.Store(true)
	killTree(r.cmd, false)
	go func() {
		select {
		case <-r.finished:
		case <-time.After(3 * time.Second):
			killTree(r.cmd, true)
		}
	}()
}

// stopAll ends every run (the program ends).
func (s *TaskService) stopAll() {
	s.mu.Lock()
	var runs []*run
	for _, r := range s.runs {
		runs = append(runs, r)
	}
	s.mu.Unlock()
	for _, r := range runs {
		r.cancelled.Store(true)
		killTree(r.cmd, true)
	}
}
