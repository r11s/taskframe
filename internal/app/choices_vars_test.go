package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"taskframe/internal/store"
)

func choiceProject(t *testing.T) (*Service, string) {
	t.Helper()
	t.Setenv("TASKFRAME_TEST_HELPER", "choices")
	project := t.TempDir()
	def := map[string]any{
		"title":   "Switch",
		"command": []string{os.Args[0], "{branch}"},
		"fields":  []map[string]any{{"name": "branch", "type": "choice", "optionsFrom": []string{os.Args[0]}, "default": "dev"}},
	}
	raw, _ := json.Marshal(def)
	write(t, filepath.Join(project, ".tasks", "switch", "task.json"), string(raw))
	s := New(Config{Memory: store.New(filepath.Join(t.TempDir(), "mem"))})
	abs, _ := filepath.Abs(project)
	return s, abs
}

func TestChoicesNeedTrust(t *testing.T) {
	s, project := choiceProject(t)
	if r := s.Choices(project, "switch", "branch"); r.Err != "untrusted" || r.Detail != "new" || len(r.Options) != 0 {
		t.Errorf("not allowed yet: %+v", r)
	}
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "dev"}}); r.Err != "untrusted" {
		t.Errorf("a task with a list from a command asks first: %+v", r)
	}
	s.Trust(project)
	r := s.Choices(project, "switch", "branch")
	if r.Err != "" || !reflect.DeepEqual(r.Options, []string{"main", "dev", "feature/x"}) || r.Default != "dev" {
		t.Errorf("allowed: %+v", r)
	}
	if r := s.Choices(project, "switch", "nothing"); r.Err != "noField" {
		t.Errorf("unknown field: %+v", r)
	}
	if r := s.Choices(project, "ghost", "branch"); r.Err != "noField" {
		t.Errorf("unknown task: %+v", r)
	}
}

func TestChoicesCheckedAtStart(t *testing.T) {
	s, project := choiceProject(t)
	s.Trust(project)
	ev := newSink()
	s.emit = ev.emit
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "gone"}}); r.Err != "badValue" || r.Detail != "branch" {
		t.Errorf("a value that is not in the list: %+v", r)
	}
	if r := s.RunMany(project, []string{"switch"}, map[string]map[string]string{"switch": {"branch": "feature/x"}}); r.Err != "" {
		t.Fatalf("a value from the list: %+v", r)
	}
	waitSeq(t, ev)
}

func TestVariablesWithRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	project := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", project, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "work")
	write(t, filepath.Join(project, "one.txt"), "1")
	run("add", ".")
	run("commit", "-q", "-m", "one")
	write(t, filepath.Join(project, "one.txt"), "changed")
	write(t, filepath.Join(project, "sub", "two.txt"), "2")
	write(t, filepath.Join(project, ".tasks", "x", "task.json"), `{"command":["x"]}`)
	abs, _ := filepath.Abs(project)
	s := New(Config{Memory: store.New(filepath.Join(t.TempDir(), "mem"))})
	if v := s.Variables(abs); v["branch"] != "" || v["git.count"] != "" || v["date"] == "" {
		t.Errorf("a project that was not allowed gets no values from Git: %v", v)
	}
	s.Trust(abs)
	v := s.Variables(abs)
	if v["branch"] != "work" || v["git.count"] != "3" || v["git.files"] != "one.txt, .tasks/, sub/" {
		t.Errorf("real Git: %v", v)
	}
}

func TestStardateAndProjectName(t *testing.T) {
	s := New(Config{Memory: store.New(t.TempDir())})
	project := filepath.Join(t.TempDir(), "my-project")
	write(t, filepath.Join(project, ".tasks", "project.json"), `{"name":"Named"}`)
	v := s.Variables(project)
	if want := time.Now().Format("2006") + "."; !strings.HasPrefix(v["stardate"], want) || len(v["stardate"]) != 8 {
		t.Errorf("stardate: %q", v["stardate"])
	}
	if v["projectname"] != "Named" {
		t.Errorf("projectname: %q", v["projectname"])
	}
	plain := filepath.Join(t.TempDir(), "folder-name")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if v := s.Variables(plain); v["projectname"] != "folder-name" {
		t.Errorf("projectname without project.json: %q", v["projectname"])
	}
}
