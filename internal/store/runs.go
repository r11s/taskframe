// runs.go: how each task ended the last time. Only the status is kept, never the output.

package store

const (
	maxRunProjects = 60  // projects whose last runs are kept
	maxRunTasks    = 300 // tasks of a project (also for the use of the tasks)
	maxRunText     = 40  // the length of a kind
)

// Run is how a task or flow ended the last time. Kind is "done", "failed", "cancelled" or "startFailed"; At is when it
// ended and Ms how long it took (milliseconds); Code is the exit code. The output is not kept.
type Run struct {
	Kind string `json:"kind"`
	Code int    `json:"code"`
	Ms   int64  `json:"ms"`
	At   int64  `json:"at"` // milliseconds since 1970
}

type runsFile struct {
	Projects map[string]map[string]Run `json:"projects"` // folder -> task id -> how it ended
}

// valid: is this something that can be kept? A kind is a short word, the times are not negative.
func (r Run) valid() bool {
	return r.Kind != "" && len(r.Kind) <= maxRunText && r.At > 0 && r.Ms >= 0
}

// NoteRun keeps how the task ended in the project, in place of what was kept before. The memory is small: of the
// projects only the maxRunProjects with the latest runs stay, of a project the maxRunTasks latest.
func (m *Memory) NoteRun(project, task string, run Run) error {
	if task == "" || len(task) > 200 || !run.valid() {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f runsFile
	m.read("runs.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]map[string]Run{}
	}
	key := SameKey(project)
	if f.Projects[key] == nil {
		f.Projects[key] = map[string]Run{}
	}
	f.Projects[key][task] = run
	for len(f.Projects[key]) > maxRunTasks {
		drop, old := "", int64(0)
		for id, r := range f.Projects[key] {
			if id != task && (drop == "" || r.At < old) {
				drop, old = id, r.At
			}
		}
		delete(f.Projects[key], drop)
	}
	for len(f.Projects) > maxRunProjects {
		drop, old := "", int64(0)
		for k, runs := range f.Projects {
			latest := int64(0)
			for _, r := range runs {
				latest = max(latest, r.At)
			}
			if k != key && (drop == "" || latest < old) {
				drop, old = k, latest
			}
		}
		delete(f.Projects, drop)
	}
	return m.write("runs.json", f)
}

// Runs gives how the tasks of the project ended the last time, by task id (never nil).
func (m *Memory) Runs(project string) map[string]Run {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f runsFile
	m.read("runs.json", &f)
	out := map[string]Run{}
	for id, run := range f.Projects[SameKey(project)] {
		if run.valid() { // the file may have been edited by hand
			out[id] = run
		}
	}
	return out
}
