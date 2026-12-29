// sequence.go: runs several tasks of a project one after the other (the ticked ones in the list). Everything that can
// be known beforehand is checked before the first one starts; what can change meanwhile (the condition "when", the
// permission) is looked at again before each step. The sequence stops at the first step that fails, is cancelled or
// can not start, and the steps after it do not run.

package main

import (
	"sync/atomic"
	"time"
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
func (s *TaskService) RunMany(project string, ids []string, values map[string]map[string]string) RunResult {
	if len(ids) == 0 || len(ids) > maxTasks {
		return RunResult{Err: "noTask"}
	}
	l := loadProject(project, thisSystem)
	if l.info.Err != "" {
		return RunResult{Err: "noProject", Detail: l.info.Detail}
	}
	byID := map[string]*Task{}
	for i := range l.info.Tasks {
		byID[l.info.Tasks[i].ID] = &l.info.Tasks[i]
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
		if _, ok := l.commands[id]; !ok {
			return RunResult{Err: "problem", Detail: task.Problem, Task: id}
		}
		fields := task.Fields
		if hasDynamicChoices(fields) {
			// the lists are made by commands of the project: only when it is allowed
			if status := s.trustStatus(l.info.Path); status != "" {
				return RunResult{Err: "untrusted", Detail: status, Command: task.Command, Task: id}
			}
			var bad RunResult
			if fields, bad = resolveChoices(l.info.Path, fields); bad.Err != "" {
				bad.Task = id
				return bad
			}
		}
		checked, bad := checkValues(fields, values[id])
		if bad.Err != "" {
			bad.Task = id
			return bad
		}
		steps = append(steps, step{id: id, values: checked})
	}
	// The condition of the first step is looked at now; those of the others when it is their turn (an earlier step
	// may be what makes them possible, like "git init" before "git add").
	first := byID[steps[0].id]
	if first.Blocked != "" {
		return RunResult{Err: "blocked", Detail: first.BlockedPath, Task: first.ID}
	}
	if status := s.trustStatus(l.info.Path); status != "" {
		return RunResult{Err: "untrusted", Detail: status, Command: first.Command, Task: first.ID}
	}
	key := sameKey(l.info.Path)
	q := &sequence{}
	s.mu.Lock()
	if s.seqs[key] != nil { // also between two steps of a sequence
		s.mu.Unlock()
		return RunResult{Err: "busy", Task: first.ID}
	}
	s.seqs[key] = q
	s.mu.Unlock()
	r, res := s.start(l.info.Path, first.ID, l.commands[first.ID], l.env[first.ID], first.Command, steps[0].values, 1, len(steps))
	if res.Err != "" {
		s.mu.Lock()
		delete(s.seqs, key)
		s.mu.Unlock()
		return res
	}
	go s.follow(l.info.Path, key, q, r, steps)
	return res
}

// follow waits for each step and starts the next one.
func (s *TaskService) follow(project, key string, q *sequence, r *run, steps []step) {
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
		l := loadProject(project, thisSystem)
		var task *Task
		for j := range l.info.Tasks {
			if l.info.Tasks[j].ID == next.id {
				task = &l.info.Tasks[j]
			}
		}
		args, ok := l.commands[next.id]
		switch {
		case l.info.Err != "" || task == nil || !ok:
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
		r, res = s.start(project, next.id, args, l.env[next.id], task.Command, next.values, i+2, len(steps))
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
	s.emit("seq:done", end)
}
