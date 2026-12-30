// usage.go: how often each task was started (for the list of the tasks used most).

package store

import (
	"sort"
)

const maxUseProjects = 200

// Use is how often the user started a task or flow of a project, and when the last time was. The count does not
// run out: what was started most half a year ago is still the favorite when the project is taken up again.
type Use struct {
	Task  string `json:"task"`
	Count int    `json:"count"`
	Last  int64  `json:"last"` // milliseconds since 1970
}

type usageFile struct {
	Projects map[string]map[string]Use `json:"projects"` // folder -> task id -> use
}

// NoteStart counts a start of the task at the moment at. Of a project the maxRunTasks most used tasks stay, of the
// projects the maxUseProjects with the latest starts.
func (m *Memory) NoteStart(project, task string, at int64) error {
	if task == "" || len(task) > 200 || at <= 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f usageFile
	m.read("usage.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]map[string]Use{}
	}
	key := SameKey(project)
	if f.Projects[key] == nil {
		f.Projects[key] = map[string]Use{}
	}
	use := f.Projects[key][task]
	if use.Count < 1<<30 {
		use.Count++
	}
	use.Task, use.Last = task, max(use.Last, at)
	f.Projects[key][task] = use
	for len(f.Projects[key]) > maxRunTasks { // the one that is used least goes, the older one first
		drop := ""
		for id, u := range f.Projects[key] {
			d := f.Projects[key][drop]
			if id != task && (drop == "" || u.Count < d.Count || u.Count == d.Count && u.Last < d.Last) {
				drop = id
			}
		}
		delete(f.Projects[key], drop)
	}
	for len(f.Projects) > maxUseProjects {
		drop, old := "", int64(0)
		for k, uses := range f.Projects {
			latest := int64(0)
			for _, u := range uses {
				latest = max(latest, u.Last)
			}
			if k != key && (drop == "" || latest < old) {
				drop, old = k, latest
			}
		}
		delete(f.Projects, drop)
	}
	return m.write("usage.json", f)
}

// Usage gives how often each task of the project was started (never nil), by task id.
func (m *Memory) Usage(project string) []Use {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f usageFile
	m.read("usage.json", &f)
	out := []Use{}
	for id, u := range f.Projects[SameKey(project)] {
		if id != "" && u.Count > 0 && u.Last > 0 { // the file may have been edited by hand
			u.Task = id
			out = append(out, u)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Task < out[j].Task })
	return out
}
