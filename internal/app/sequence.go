// sequence.go: runs several tasks of a project one after the other (the steps of a flow). Everything that can
// be known beforehand is checked before the first one starts; what can change meanwhile (the condition "when", the
// permission) is looked at again before each step. The sequence stops at the first step that fails, is cancelled or
// can not start, and the steps after it do not run.

package app

import (
	"sync/atomic"
	"time"

	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

// sequence is the state of a sequence that runs (one at a time in a project).
type sequence struct {
	cancelled atomic.Bool
}

// startedEvent: a step of a sequence has started. Index counts from 1.
type startedEvent struct {
	Project string `json:"project"`
	Run     int    `json:"run"`
	Task    string `json:"task"`
	Index   int    `json:"index"`
	Total   int    `json:"total"`
}

// seqDoneEvent: the sequence is over. Stopped is "" when every step ended with code 0, else why it stopped:
// "failed" (a program ended with another code than 0), "cancelled", "blocked", "untrusted", "busy" or "startFailed".
// Task is the step it stopped at, Ran the number of steps that started.
type seqDoneEvent struct {
	Project string `json:"project"`
	Total   int    `json:"total"`
	Ran     int    `json:"ran"`
	Stopped string `json:"stopped"`
	Task    string `json:"task"`
	Detail  string `json:"detail"`
	Code    int    `json:"code"` // the exit code of the step that failed
	Ms      int64  `json:"ms"`   // how long the whole sequence took
	// Status is how the sequence ended, as the window shows it and as it is kept for a flow (store.Run).
	Status store.Run `json:"status"`
}

// RunMany starts the tasks ids one after the other, in this order (a flow among them is replaced by its steps).
// values has the inputs of each task by its id.
// Whatever is wrong with the first step, or with the inputs of any step, is the answer; nothing runs then. Else the
// first step has started when it returns, and the window learns the rest from the events "task:started",
// "task:output", "task:done" and, at the end, "seq:done".
func (s *Service) RunMany(project string, ids []string, values map[string]map[string]string) RunResult {
	if len(ids) == 0 || len(ids) > tasks.MaxTasks {
		return RunResult{Err: "noTask"}
	}
	l := tasks.Load(project, thisSystem)
	if l.Info.Err != "" {
		return RunResult{Err: "noProject", Detail: l.Info.Detail}
	}
	// a flow stands for its steps
	var queue []string
	for _, id := range ids {
		task := findTask(&l, id)
		switch {
		case task == nil:
			return RunResult{Err: "noTask", Detail: id, Task: id}
		case len(task.Steps) == 0:
			queue = append(queue, id)
		case task.Problem != "":
			return RunResult{Err: "problem", Detail: task.Problem, Task: id}
		case task.Blocked != "":
			return RunResult{Err: "blocked", Detail: task.BlockedPath, Task: id}
		default:
			queue = append(queue, task.Steps...)
		}
	}
	var plan []launch
	seen := map[string]bool{}
	for _, id := range queue {
		if seen[id] {
			continue // a task once
		}
		seen[id] = true
		// The condition "when" of the first step is looked at now; those of the others when it is their turn (an
		// earlier step may be what makes them possible, like "git init" before "git add").
		task, res := startable(&l, id, len(plan) == 0)
		if res.Err != "" {
			return res
		}
		fields := task.Fields
		if tasks.HasDynamicChoices(fields) {
			// the lists are made by commands of the project: only when it is allowed
			read, status := s.reader(l.Info.Path, id)
			if read == nil {
				return RunResult{Err: "untrusted", Detail: status, Command: task.Command, Task: id}
			}
			var bad tasks.Bad
			if fields, bad = tasks.ResolveChoices(fields, read); bad.Err != "" {
				return RunResult{Err: bad.Err, Detail: bad.Detail, Task: id}
			}
		}
		checked, bad := tasks.CheckValues(fields, values[id])
		if bad.Err != "" {
			return RunResult{Err: bad.Err, Detail: bad.Detail, Task: id}
		}
		plan = append(plan, launch{task: task, exec: l.Exec[id], values: checked, index: len(plan) + 1})
	}
	for i := range plan {
		plan[i].total = len(plan)
	}
	key := store.SameKey(l.Info.Path)
	q := &sequence{}
	s.mu.Lock()
	if s.seqs[key] != nil { // also between two steps of a sequence
		s.mu.Unlock()
		return RunResult{Err: "busy", Task: plan[0].task.ID}
	}
	s.seqs[key] = q
	s.mu.Unlock()
	r, res := s.start(l.Info.Path, plan[0])
	if res.Err != "" {
		s.mu.Lock()
		delete(s.seqs, key)
		s.mu.Unlock()
		return res
	}
	var flows []string // the flows that were asked for: they get the end of the whole sequence
	for _, id := range ids {
		if len(findTask(&l, id).Steps) > 0 {
			flows = append(flows, id)
		}
	}
	s.noteStarts(l.Info.Path, ids, &l)
	go s.follow(l.Info.Path, key, q, r, plan, flows)
	return res
}

// findTask is the task of a loaded project (nil if there is none).
func findTask(l *tasks.Loaded, id string) *tasks.Task {
	for i := range l.Info.Tasks {
		if l.Info.Tasks[i].ID == id {
			return &l.Info.Tasks[i]
		}
	}
	return nil
}

// startable is the check that a step has to pass before it starts, for the first step and for each step after it: the
// task is there and has something to run, and (when checkWhen) its condition "when" holds. The answer is the task,
// or the RunResult that says what is wrong ("noTask", "problem", "blocked").
func startable(l *tasks.Loaded, id string, checkWhen bool) (*tasks.Task, RunResult) {
	task := findTask(l, id)
	switch {
	case task == nil:
		return nil, RunResult{Err: "noTask", Detail: id, Task: id}
	case l.Exec[id].Args == nil:
		return nil, RunResult{Err: "problem", Detail: task.Problem, Task: id}
	case checkWhen && task.Blocked != "":
		return nil, RunResult{Err: "blocked", Detail: task.BlockedPath, Task: id}
	}
	return task, RunResult{}
}

// follow waits for each step and starts the next one.
func (s *Service) follow(project, key string, q *sequence, r *run, plan []launch, flows []string) {
	began := time.Now()
	end := seqDoneEvent{Project: project, Total: len(plan), Ran: 1}
	for i := 0; ; i++ {
		<-r.ended
		switch {
		case r.cancelled.Load() || q.cancelled.Load():
			end.Stopped, end.Task = "cancelled", plan[i].task.ID
		case r.code != 0:
			end.Stopped, end.Task, end.Code = "failed", plan[i].task.ID, r.code
		}
		if end.Stopped != "" || i+1 == len(plan) {
			break
		}
		// the project may have changed meanwhile: the next step is looked at as it is now
		next := plan[i+1]
		l := tasks.Load(project, thisSystem)
		var res RunResult
		if l.Info.Err != "" {
			res = RunResult{Err: "problem"}
		} else {
			next.task, res = startable(&l, next.task.ID, true)
			next.exec = l.Exec[plan[i+1].task.ID]
		}
		if res.Err == "" {
			r, res = s.start(project, next)
		}
		if res.Err != "" {
			end.Stopped, end.Task, end.Detail = res.Err, plan[i+1].task.ID, res.Detail
			if res.Err == "noTask" || res.Err == "problem" {
				end.Stopped, end.Detail = "startFailed", "the task is not there any more"
			}
			break
		}
		end.Ran++
	}
	s.mu.Lock()
	if s.seqs[key] == q {
		delete(s.seqs, key)
	}
	s.mu.Unlock()
	end.Ms = time.Since(began).Milliseconds()
	end.Status = seqRun(end)
	for _, id := range flows {
		s.noteRun(project, id, end.Status)
	}
	s.emit("seq:done", end)
}

// seqRun is how a sequence ended: it goes to the window with the event and is kept for a flow.
func seqRun(end seqDoneEvent) store.Run {
	run := store.Run{Kind: "startFailed", Code: -1, Ms: end.Ms, At: time.Now().UnixMilli()}
	switch end.Stopped {
	case "":
		run.Kind, run.Code = "done", 0
	case "failed":
		run.Kind, run.Code = "failed", end.Code
	case "cancelled":
		run.Kind = "cancelled"
	}
	return run
}

// noteStarts counts that the person started these tasks, for the list of the tasks used most. A flow counts once, not
// with its steps. A task with "auto" is left out: it starts when it is selected, which says nothing about its use.
func (s *Service) noteStarts(project string, ids []string, l *tasks.Loaded) {
	if s.mem == nil {
		return
	}
	now := time.Now().UnixMilli()
	for _, id := range ids {
		if task := findTask(l, id); task != nil && !task.Auto {
			_ = s.mem.NoteStart(project, id, now)
		}
	}
}
