// command.go: everything that starts a program for a project goes through here, so that these rules stand in one
// place: a command runs only when the project is allowed (see Trust), and every program gets the same environment.
// The programs are the tasks themselves (start in runner.go) and the little reads that fill the form (the lists of
// choices, Git for the variables).

package app

import (
	"path/filepath"

	"taskframe/internal/proc"
	"taskframe/internal/tasks"
)

// commandEnv is what TaskFrame adds to the environment of every program it starts for a project: TASKFRAME_PROJECT,
// and for a program that belongs to a task TASKFRAME_TASK (its id) and TASKFRAME_TASK_DIR (its folder). task is ""
// for a read that belongs to no task.
func commandEnv(project, task string) []string {
	env := []string{"TASKFRAME_PROJECT=" + project}
	if task != "" {
		env = append(env, "TASKFRAME_TASK="+task, "TASKFRAME_TASK_DIR="+filepath.Join(project, tasks.Folder, task))
	}
	return env
}

// reader gives the function that runs the little reads of a project. When the project is not allowed to run anything
// (Trust), there is none: the result is nil, and the second result says why ("new" or "changed").
// extraEnv are "NAME=value" words that the read needs besides commandEnv.
func (s *Service) reader(project, task string, extraEnv ...string) (tasks.Reader, string) {
	if status := s.trustStatus(project); status != "" {
		return nil, status
	}
	env := append(commandEnv(project, task), extraEnv...)
	return func(words []string) (string, error) { return proc.Output(project, words, env...) }, ""
}
