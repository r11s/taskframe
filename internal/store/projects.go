// projects.go: the recent projects and the projects whose tasks the person allowed to run.

package store

const maxRecent = 12

type trustFile struct {
	Projects map[string]string `json:"projects"` // folder -> fingerprint of .tasks
}

type recentFile struct {
	Projects []string `json:"projects"`
}

// recent lists the recent projects, the last one first.
func (m *Memory) Recent() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	return f.Projects
}

// addRecent puts a project to the front of the list.
func (m *Memory) AddRecent(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f recentFile
	m.read("recent.json", &f)
	list := []string{path}
	for _, p := range f.Projects {
		if SameKey(p) != SameKey(path) && len(list) < maxRecent {
			list = append(list, p)
		}
	}
	_ = m.write("recent.json", recentFile{Projects: list})
}

// trusted: did the user allow the tasks of this project as they are now (fingerprint)?
func (m *Memory) Trusted(project, fingerprint string) bool {
	if fingerprint == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	return f.Projects[SameKey(project)] == fingerprint
}

// known: was the project allowed once (so a new fingerprint means "changed", not "new")?
func (m *Memory) Known(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	_, ok := f.Projects[SameKey(project)]
	return ok
}

// trust remembers that the tasks of the project may run as they are now.
func (m *Memory) Trust(project, fingerprint string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var f trustFile
	m.read("trusted.json", &f)
	if f.Projects == nil {
		f.Projects = map[string]string{}
	}
	f.Projects[SameKey(project)] = fingerprint
	return m.write("trusted.json", f)
}
