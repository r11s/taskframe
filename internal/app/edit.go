// edit.go: the editor of a task: reading its file, checking a text before it is saved, saving and deleting. The
// writing is in internal/tasks (write.go, edit.go). Here the rules about the running program are kept: nothing is
// saved or deleted while a task runs in the project, and a project that was allowed stays allowed after the person
// changed a task in this program (the person typed what is in there); a change made by someone else is not covered.

package app

import (
	"os"
	"path/filepath"
	"strings"

	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

// busy tells whether a task or a flow runs in the project.
func (s *Service) busy(abs string) bool {
	key := store.SameKey(abs)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runs[key] != nil || s.seqs[key] != nil
}

// keepTrust runs change and, when the project was allowed before and change worked, allows the new state.
func (s *Service) keepTrust(abs string, change func() error) error {
	before, ferr := tasks.Fingerprint(abs)
	was := ferr == nil && s.mem.Trusted(abs, before)
	if err := change(); err != nil {
		return err
	}
	if was {
		if after, err := tasks.Fingerprint(abs); err == nil {
			_ = s.mem.Trust(abs, after)
		}
	}
	return nil
}

// SourceResult is the answer of TaskSource: the text of task.json as it is written (formatted when it is valid JSON).
type SourceResult struct {
	Err    string `json:"err"`
	Detail string `json:"detail"`
	Text   string `json:"text"`
}

// TaskSource gives the text of task.json of a task for the editor.
func (s *Service) TaskSource(project, id string) SourceResult {
	abs, err := filepath.Abs(project)
	if err != nil {
		return SourceResult{Err: "failed", Detail: err.Error()}
	}
	data, err := tasks.ReadTaskFile(abs, id)
	if err != nil {
		return SourceResult{Err: "failed", Detail: err.Error()}
	}
	if data == nil {
		return SourceResult{Err: "noTask"}
	}
	if formatted, err := tasks.FormatTask(data); err == nil {
		data = formatted
	}
	return SourceResult{Text: string(data)}
}

// CheckResult is the answer of CheckTask. Err is "" or "badId" or "exists" (a new task with a name that is taken)
// or "noTask" (an old one that is gone); else Check says whether the text may be saved.
type CheckResult struct {
	Err    string      `json:"err"`
	Detail string      `json:"detail"`
	Check  tasks.Check `json:"check"`
}

func (s *Service) idError(abs, id string, isNew bool) string {
	switch {
	case isNew && !tasks.ValidID(id):
		return "badId"
	case isNew && tasks.TaskExists(abs, id):
		return "exists"
	case !isNew && !tasks.TaskExists(abs, id):
		return "noTask"
	}
	return ""
}

// CheckTask looks at the text of a task.json as the editor has it, with the rules of loading a project, and says
// how the file would look. Nothing is written.
func (s *Service) CheckTask(project, id, text string, isNew bool) CheckResult {
	abs, err := filepath.Abs(project)
	if err != nil {
		return CheckResult{Err: "failed", Detail: err.Error()}
	}
	if code := s.idError(abs, id, isNew); code != "" {
		return CheckResult{Err: code}
	}
	return CheckResult{Check: tasks.CheckTask(abs, id, []byte(text), thisSystem)}
}

// SaveTask writes the task: a new one (isNew) or the changed text of an old one. It does not write what CheckTask
// refuses.
func (s *Service) SaveTask(project, id, text string, isNew bool) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	if code := s.idError(abs, id, isNew); code != "" {
		return Result{Err: code}
	}
	if s.busy(abs) {
		return Result{Err: "busy"}
	}
	check := tasks.CheckTask(abs, id, []byte(text), thisSystem)
	if !check.Valid {
		detail := check.Problem
		if check.Detail != "" {
			detail += ": " + check.Detail
		}
		if len(check.Breaks) > 0 {
			detail = strings.Join(check.Breaks, ", ")
			return Result{Err: "breaksFlow", Detail: detail}
		}
		return Result{Err: "invalid", Detail: detail}
	}
	err = s.keepTrust(abs, func() error {
		if isNew {
			_, err := tasks.CreateTask(abs, id, []byte(check.Text))
			return err
		}
		return tasks.ReplaceTask(abs, id, []byte(check.Text))
	})
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	return Result{}
}

// DeleteTask deletes a task. It refuses while a flow uses the task (Detail: the flows) and when the folder of
// the task holds files other than task.json (Detail: their names): those are not deleted by this program.
func (s *Service) DeleteTask(project, id string) Result {
	abs, err := filepath.Abs(project)
	if err != nil {
		return Result{Err: "failed", Detail: err.Error()}
	}
	if code := s.idError(abs, id, false); code != "" {
		return Result{Err: code}
	}
	if s.busy(abs) {
		return Result{Err: "busy"}
	}
	if used := tasks.TasksUsing(abs, id, thisSystem); len(used) > 0 {
		return Result{Err: "usedByFlow", Detail: strings.Join(used, ", ")}
	}
	err = s.keepTrust(abs, func() error { return tasks.DeleteTask(abs, id) })
	if ne, ok := tasks.AsNotEmpty(err); ok {
		return Result{Err: "notEmpty", Detail: strings.Join(ne.Names, ", ")}
	}
	if err != nil {
		if os.IsNotExist(err) {
			return Result{Err: "noTask"}
		}
		return Result{Err: "failed", Detail: err.Error()}
	}
	return Result{}
}
