package app

import (
	"os"
	"path/filepath"
	"testing"

	"taskframe/internal/store"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	return New(Config{Memory: store.New(filepath.Join(t.TempDir(), "mem")), Version: "9.9.9"})
}

func TestVersion(t *testing.T) {
	if got := newTestService(t).Version(); got != "9.9.9" {
		t.Errorf("Version: %q", got)
	}
}

// Project loads the project and remembers it as a recent one, but only when it could be read.
func TestProjectIsRememberedWhenItLoads(t *testing.T) {
	s := newTestService(t)
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "hello", "task.json"), `{"title":"Hello","command":{"default":["echo","x"]}}`)

	info := s.Project(project)
	if info.Err != "" {
		t.Fatalf("Project: err %q", info.Err)
	}
	if got := s.mem.Recent(); len(got) != 1 || store.SameKey(got[0]) != store.SameKey(project) {
		t.Errorf("recent after loading: %v", got)
	}

	missing := filepath.Join(t.TempDir(), "nothing here")
	if info := s.Project(missing); info.Err == "" {
		t.Error("a folder that is not there gave no error")
	}
	if got := s.mem.Recent(); len(got) != 1 {
		t.Errorf("a project that did not load must not be remembered: %v", got)
	}
}

func TestRecentListsOnlyWhatIsStillThere(t *testing.T) {
	s := newTestService(t)
	if got := s.Recent(); got == nil || len(got) != 0 {
		t.Errorf("empty list must be an empty list (JSON []), not %#v", got)
	}
	a, b, gone := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "gone")
	write(t, filepath.Join(a, ".tasks", "project.json"), `{"name":"Alpha","color":"#336699"}`)
	if err := os.MkdirAll(gone, 0o755); err != nil {
		t.Fatal(err)
	}
	s.mem.AddRecent(gone)
	s.mem.AddRecent(b)
	s.mem.AddRecent(a) // the newest first
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}

	list := s.Recent()
	if len(list) != 2 {
		t.Fatalf("Recent: %v", list)
	}
	if list[0].Name != "Alpha" || list[0].Color != "#336699" || store.SameKey(list[0].Path) != store.SameKey(a) {
		t.Errorf("first entry: %+v", list[0])
	}
	if list[1].Name != filepath.Base(b) || list[1].Color == "" {
		t.Errorf("second entry gets its name from the folder and a color of its own: %+v", list[1])
	}
}

func TestTrustOfAProject(t *testing.T) {
	s := newTestService(t)
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "a", "task.json"), `{"title":"A","command":{"default":["echo","a"]}}`)
	if got := s.trustStatus(project); got != "new" {
		t.Errorf("never allowed: %q", got)
	}
	if r := s.Trust(project); r.Err != "" {
		t.Fatalf("Trust: %+v", r)
	}
	if got := s.trustStatus(project); got != "" {
		t.Errorf("after Trust: %q", got)
	}
	write(t, filepath.Join(project, ".tasks", "b", "task.json"), `{"title":"B","command":{"default":["echo","b"]}}`)
	if got := s.trustStatus(project); got != "changed" {
		t.Errorf("a task was added: %q", got)
	}
	if r := s.Trust(filepath.Join(t.TempDir(), "nothing")); r.Err != "failed" {
		t.Errorf("Trust of a folder without tasks: %+v", r)
	}
}

// startDir is the folder of the project that was open last, else the home folder.
func TestStartDir(t *testing.T) {
	s := newTestService(t)
	home, _ := os.UserHomeDir()
	if got := s.startDir(); got != home {
		t.Errorf("without recent projects: %q, want %q", got, home)
	}
	parent := t.TempDir()
	project := filepath.Join(parent, "p")
	s.mem.AddRecent(project)
	if got := s.startDir(); got != parent {
		t.Errorf("with a recent project: %q, want %q", got, parent)
	}
}

// open reports a path that is no folder before it touches any window.
func TestOpenRefusesWhatIsNoFolder(t *testing.T) {
	s := newTestService(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	write(t, file, "x")
	if r := s.open(nil, filepath.Join(dir, "missing")); r.Err != "notFound" {
		t.Errorf("missing: %+v", r)
	}
	if r := s.open(nil, file); r.Err != "notFolder" {
		t.Errorf("a file: %+v", r)
	}
	if len(s.wins) != 0 {
		t.Error("no window may open for a refused path")
	}
}

// place: what happens with a project that is to be shown, from the projects of the windows.
func TestPlace(t *testing.T) {
	a, b := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	cases := []struct {
		name      string
		projects  []string
		from      int
		project   string
		act       placement
		target    int
		closeFrom bool
	}{
		{"no window yet", nil, -1, a, openNewWindow, -1, false},
		{"called without a window", []string{b}, -1, a, openNewWindow, -1, false},
		{"the window has a project: a new one opens", []string{b}, 0, a, openNewWindow, -1, false},
		{"the window has none: it shows the project", []string{""}, 0, a, showHere, 0, false},
		{"another window has it", []string{b, a}, 0, a, focusExisting, 1, false},
		{"the same window has it", []string{a}, 0, a, focusExisting, 0, false},
		{"the empty window that asked is closed", []string{"", a}, 0, a, focusExisting, 1, true},
		{"a start view is no owner of a project", []string{"", ""}, 1, a, showHere, 1, false},
		{"called without a window, another has it", []string{a}, -1, a, focusExisting, 0, false},
	}
	for _, c := range cases {
		act, target, closeFrom := place(c.projects, c.from, c.project)
		if act != c.act || target != c.target || closeFrom != c.closeFrom {
			t.Errorf("%s: got (%v, %d, %v), want (%v, %d, %v)", c.name, act, target, closeFrom, c.act, c.target, c.closeFrom)
		}
	}
}
