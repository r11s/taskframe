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
}

// step is a task of a sequence with what the person put into its fields.
type step struct {
	id     string
	values map[string]string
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
	byID := map[string]*tasks.Task{}
	for i := range l.Info.Tasks {
		byID[l.Info.Tasks[i].ID] = &l.Info.Tasks[i]
	}
	// a flow stands for its steps
	var queue []string
	for _, id := range ids {
		task := byID[id]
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
	steps := make([]step, 0, len(queue))
	seen := map[string]bool{}
	for _, id := range queue {
		if seen[id] {
			continue // a task once
		}
		seen[id] = true
		task := byID[id]
		if task == nil {
			return RunResult{Err: "noTask", Detail: id, Task: id}
		}
		if _, ok := l.Commands[id]; !ok {
			return RunResult{Err: "problem", Detail: task.Problem, Task: id}
		}
		fields := task.Fields
		if tasks.HasDynamicChoices(fields) {
			// the lists are made by commands of the project: only when it is allowed
			if status := s.trustStatus(l.Info.Path); status != "" {
				return RunResult{Err: "untrusted", Detail: status, Command: task.Command, Task: id}
			}
			var bad tasks.Bad
			if fields, bad = tasks.ResolveChoices(l.Info.Path, fields); bad.Err != "" {
				return RunResult{Err: bad.Err, Detail: bad.Detail, Task: id}
			}
		}
		checked, bad := tasks.CheckValues(fields, values[id])
		if bad.Err != "" {
			return RunResult{Err: bad.Err, Detail: bad.Detail, Task: id}
		}
		steps = append(steps, step{id: id, values: checked})
	}
	// The condition of the first step is looked at now; those of the others when it is their turn (an earlier step
	// may be what makes them possible, like "git init" before "git add").
	first := byID[steps[0].id]
	if first.Blocked != "" {
		return RunResult{Err: "blocked", Detail: first.BlockedPath, Task: first.ID}
	}
	if status := s.trustStatus(l.Info.Path); status != "" {
		return RunResult{Err: "untrusted", Detail: status, Command: first.Command, Task: first.ID}
	}
	key := store.SameKey(l.Info.Path)
	q := &sequence{}
	s.mu.Lock()
	if s.seqs[key] != nil { // also between two steps of a sequence
		s.mu.Unlock()
		return RunResult{Err: "busy", Task: first.ID}
	}
	s.seqs[key] = q
	s.mu.Unlock()
	r, res := s.start(l.Info.Path, first.ID, l.Commands[first.ID], l.Env[first.ID], first.OkCodes, first.Command, steps[0].values, 1, len(steps))
	if res.Err != "" {
		s.mu.Lock()
		delete(s.seqs, key)
		s.mu.Unlock()
		return res
	}
	var flows []string // the flows that were asked for: they get the end of the whole sequence
	for _, id := range ids {
		if len(byID[id].Steps) > 0 {
			flows = append(flows, id)
		}
	}
	s.noteStarts(l.Info.Path, ids, byID)
	go s.follow(l.Info.Path, key, q, r, steps, flows)
	return res
}

// follow waits for each step and starts the next one.
func (s *Service) follow(project, key string, q *sequence, r *run, steps []step, flows []string) {
	began := time.Now()
	end := seqDoneEvent{Project: project, Total: len(steps), Ran: 1}
	for i := 0; ; i++ {
		<-r.ended
		switch {
		case r.cancelled.Load() || q.cancelled.Load():
			end.Stopped, end.Task = "cancelled", steps[i].id
		case r.code != 0:
			end.Stopped, end.Task, end.Code = "failed", steps[i].id, r.code
		}
		if end.Stopped != "" || i+1 == len(steps) {
			break
		}
		next := steps[i+1]
		l := tasks.Load(project, thisSystem)
		var task *tasks.Task
		for j := range l.Info.Tasks {
			if l.Info.Tasks[j].ID == next.id {
				task = &l.Info.Tasks[j]
			}
		}
		args, ok := l.Commands[next.id]
		switch {
		case l.Info.Err != "" || task == nil || !ok:
			end.Stopped, end.Task = "startFailed", next.id
			end.Detail = "the task is not there any more"
		case task.Blocked != "":
			end.Stopped, end.Task, end.Detail = "blocked", next.id, task.BlockedPath
		case s.trustStatus(project) != "":
			end.Stopped, end.Task = "untrusted", next.id
		}
		if end.Stopped != "" {
			break
		}
		var res RunResult
		r, res = s.start(project, next.id, args, l.Env[next.id], task.OkCodes, task.Command, next.values, i+2, len(steps))
		if res.Err != "" {
			end.Stopped, end.Task, end.Detail = res.Err, next.id, res.Detail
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
	for _, id := range flows {
		s.noteRun(project, id, seqRun(end))
	}
	s.emit("seq:done", end)
}

// seqRun is how a sequence ended, as it is kept (the window works out the same from the event: seqStatus in
// frontend/js/model.js).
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
func (s *Service) noteStarts(project string, ids []string, byID map[string]*tasks.Task) {
	if s.mem == nil {
		return
	}
	now := time.Now().UnixMilli()
	for _, id := range ids {
		if task := byID[id]; task != nil && !task.Auto {
			_ = s.mem.NoteStart(project, id, now)
		}
	}
}
