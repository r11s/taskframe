// formdata.go: the two calls that read something for the form without running a task: the variables for the defaults of
// the fields, and the lists of choices that a command makes.

package app

import (
	"path/filepath"
	"time"

	"taskframe/internal/tasks"
)

// Variables gives the values of the variables for a project ({date}, {time}, {datetime}, {branch}, {git.count},
// {git.files}, {stardate}, {projectname}). date, time, stardate and projectname are always there. The values from Git only when the project is allowed to run things:
// Git can run programs that a repository names in its own configuration, and a project that was never allowed must not
// get that for free.
func (s *Service) Variables(project string) map[string]string {
	abs, err := filepath.Abs(project)
	if err != nil {
		abs = project
	}
	var git func(args ...string) (string, error)
	// no optional locks: reading must not disturb a commit
	if read, _ := s.reader(abs, "", "GIT_OPTIONAL_LOCKS=0"); read != nil {
		git = func(args ...string) (string, error) {
			// fsmonitor is a program that a repository can name
			return read(append([]string{"git", "-c", "core.fsmonitor=false", "-C", abs}, args...))
		}
	}
	vars := tasks.Variables(time.Now(), git)
	if name, _, ok := tasks.ProjectHead(abs); ok {
		vars["projectname"] = name
	}
	return vars
}

// ChoicesResult is the answer of Choices. Err is "" or "notFound", "noField", "untrusted" (Detail "new" or "changed"),
// "choicesFailed" (Detail says why).
type ChoicesResult struct {
	Err     string   `json:"err"`
	Detail  string   `json:"detail"`
	Options []string `json:"options"`
	Default string   `json:"default"`
}

// Choices makes the list of choices of a field with "optionsFrom". It runs the command of the task.json, so it only
// does that when the project is allowed (see Trust); until then the window shows the field without a list.
func (s *Service) Choices(project, id, field string) ChoicesResult {
	l := tasks.Load(project, thisSystem)
	if l.Info.Err != "" {
		return ChoicesResult{Err: "notFound", Options: []string{}}
	}
	for _, task := range l.Info.Tasks {
		if task.ID != id {
			continue
		}
		for _, f := range task.Fields {
			if f.Name != field || len(f.OptionsFrom) == 0 {
				continue
			}
			read, status := s.reader(l.Info.Path, id)
			if read == nil {
				return ChoicesResult{Err: "untrusted", Detail: status, Options: []string{}}
			}
			fields, bad := tasks.ResolveChoices([]tasks.Field{f}, read)
			if bad.Err != "" {
				return ChoicesResult{Err: bad.Err, Detail: bad.Detail, Options: []string{}}
			}
			return ChoicesResult{Options: fields[0].Options, Default: fields[0].Default}
		}
	}
	return ChoicesResult{Err: "noField", Options: []string{}}
}
