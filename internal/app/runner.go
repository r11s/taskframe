// runner.go: runs one task as a program of the system and sends its output to the window. Only one task runs
// at a time in a project. The output of the program (standard output and error together) goes to the window in
// pieces every 40 ms, so a task that writes a lot does not flood the window.

package app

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

	"taskframe/internal/proc"
	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

const flushEvery = 40 * time.Millisecond

// outputEvent is a piece of output, doneEvent the end of a run. The window knows its project by Project.
type outputEvent struct {
	Project string `json:"project"`
	Run     int    `json:"run"`
	Task    string `json:"task"`
	Text    string `json:"text"`
}

// doneEvent: a task ended. Status is how it ended, as the window shows it and as it is kept for the next start
// (store.Run): the window does not work this out again.
type doneEvent struct {
	Project   string    `json:"project"`
	Run       int       `json:"run"`
	Task      string    `json:"task"`
	Code      int       `json:"code"`
	Cancelled bool      `json:"cancelled"`
	Ms        int64     `json:"ms"`
	Status    store.Run `json:"status"`
}

// run is a task that is running.
type run struct {
	id        int
	project   string
	task      string
	cmd       *exec.Cmd
	cancelled atomic.Bool
	finished  chan struct{} // the program and its output are over
	ended     chan struct{} // the "task:done" event has been sent; code is valid from here on
	code      int
	okCodes   []int // exit codes (besides 0) that count as success
}

// RunResult is the answer to RunMany. Err is "" (it started), or "noProject", "noTask", "problem", "blocked"
// (the condition "when" of the task does not hold; Detail: the path), "untrusted" (Detail: "new" or "changed"),
// "fieldRequired" or "badValue" (Detail: the field), "busy" or "startFailed". Task is the task that the error is about.
type RunResult struct {
	Err     string `json:"err"`
	Detail  string `json:"detail"`
	Task    string `json:"task"`
	Run     int    `json:"run"`
	Command string `json:"command"`
}

// launch is a task that is to start: the task, what runs for it, what the person put into its fields, and its place in
// the sequence (index counts from 1).
type launch struct {
	task   *tasks.Task
	exec   tasks.Exec
	values map[string]string
	index  int
	total  int
}

// start runs the command of a task in the folder of the project. This is the one place where a task starts, so here
// the project must be allowed (see Trust), also for the second step of a flow.
func (s *Service) start(project string, l launch) (*run, RunResult) {
	id := l.task.ID
	if status := s.trustStatus(project); status != "" {
		return nil, RunResult{Err: "untrusted", Detail: status, Command: l.task.Command, Task: id}
	}
	key := store.SameKey(project)
	s.mu.Lock()
	if s.runs[key] != nil {
		s.mu.Unlock()
		return nil, RunResult{Err: "busy", Task: id}
	}
	taskDir := filepath.Join(project, tasks.Folder, id)
	plain, secret := splitSecrets(l.task.Fields, l.values)
	words := tasks.Expand(l.exec.Args, project, taskDir, plain)
	cmd := exec.Command(words[0], words[1:]...)
	cmd.Dir = project
	cmd.Env = append(append(append(os.Environ(), l.exec.Env...), commandEnv(project, id)...), secret...)
	proc.Prepare(cmd)
	reader, writer, err := os.Pipe()
	if err != nil {
		s.mu.Unlock()
		return nil, RunResult{Err: "startFailed", Detail: err.Error(), Task: id}
	}
	cmd.Stdout, cmd.Stderr = writer, writer
	if err := cmd.Start(); err != nil {
		s.mu.Unlock()
		reader.Close()
		writer.Close()
		return nil, RunResult{Err: "startFailed", Detail: startError(err, words[0]), Task: id}
	}
	writer.Close() // only the program writes now
	s.nextRun++
	r := &run{id: s.nextRun, project: project, task: id, okCodes: l.task.OkCodes, cmd: cmd, finished: make(chan struct{}), ended: make(chan struct{})}
	s.runs[key] = r
	s.mu.Unlock()
	s.emit("task:started", startedEvent{Project: project, Run: r.id, Task: id, Index: l.index, Total: l.total}) // before any output
	go s.pump(r, reader, key)
	return r, RunResult{Run: r.id, Task: id, Command: l.task.Command}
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
func (s *Service) pump(r *run, source *os.File, key string) {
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
			s.emit("task:output", outputEvent{Project: r.project, Run: r.id, Task: r.task, Text: text})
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
		// a code that the task lists is an answer, not a failure: it is reported as 0 so that the window, a flow and
		// everything after it treat it as success
		for _, ok := range r.okCodes {
			if code == ok {
				code = 0
				break
			}
		}
	}
	s.mu.Lock()
	delete(s.runs, key)
	s.mu.Unlock()
	close(r.finished)
	r.code = code
	done := doneEvent{Project: r.project, Run: r.id, Task: r.task, Code: code, Cancelled: r.cancelled.Load(), Ms: time.Since(began).Milliseconds()}
	done.Status = endRun(done)
	s.noteRun(r.project, r.task, done.Status)
	s.emit("task:done", done)
	close(r.ended)
}

// Cancel stops the task that runs in the project, with everything it started.
func (s *Service) Cancel(project string) {
	abs, err := filepath.Abs(project)
	if err != nil {
		return
	}
	s.cancelKey(store.SameKey(abs))
}

func (s *Service) cancelKey(key string) {
	s.mu.Lock()
	r := s.runs[key]
	if q := s.seqs[key]; q != nil {
		q.cancelled.Store(true) // the steps that follow do not start either
	}
	s.mu.Unlock()
	if r == nil {
		return
	}
	r.cancelled.Store(true)
	proc.KillTree(r.cmd, false)
	go func() {
		select {
		case <-r.finished:
		case <-time.After(3 * time.Second):
			proc.KillTree(r.cmd, true)
		}
	}()
}

// stopAll ends every run (the program ends).
func (s *Service) stopAll() {
	s.mu.Lock()
	var runs []*run
	for _, r := range s.runs {
		runs = append(runs, r)
	}
	for _, q := range s.seqs {
		q.cancelled.Store(true)
	}
	s.mu.Unlock()
	for _, r := range runs {
		r.cancelled.Store(true)
		proc.KillTree(r.cmd, true)
	}
}

// endRun is how the task ended: it goes to the window with the event and is kept for the next start of the program.
func endRun(done doneEvent) store.Run {
	kind := "failed"
	switch {
	case done.Cancelled:
		kind = "cancelled"
	case done.Code == 0:
		kind = "done"
	}
	return store.Run{Kind: kind, Code: done.Code, Ms: done.Ms, At: time.Now().UnixMilli()}
}

// noteRun keeps how a task or flow ended, so that the window can show "5 min ago" after the program was started anew.
// A failure to write it is no failure of the task: the time is only not there the next time.
func (s *Service) noteRun(project, task string, run store.Run) {
	if s.mem != nil {
		_ = s.mem.NoteRun(project, task, run)
	}
}

// splitSecrets divides the values of the fields: the plain ones go into the words of the command, the secret ones only
// into the environment of the program (NAME=value), never into the command line.
func splitSecrets(fields []tasks.Field, values map[string]string) (plain map[string]string, secret []string) {
	plain = make(map[string]string, len(values))
	for name, value := range values {
		plain[name] = value
	}
	for _, f := range fields {
		if f.Secret {
			secret = append(secret, tasks.SecretEnv(f.Name)+"="+values[f.Name])
			delete(plain, f.Name)
		}
	}
	return plain, secret
}
