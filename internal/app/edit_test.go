package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taskframe/internal/tasks"
)

func TestEditorCheckSaveDelete(t *testing.T) {
	s, _ := newToolchainService(t)
	project := t.TempDir()

	// a new task: check, then save
	good := `{"title":"Hello","command":["echo","hi"]}`
	if r := s.CheckTask(project, "hello", good, true); r.Err != "" || !r.Check.Valid || r.Check.Command != "echo hi" {
		t.Fatalf("%+v", r)
	}
	if r := s.CheckTask(project, "../x", good, true); r.Err != "badId" {
		t.Fatalf("%+v", r)
	}
	if r := s.CheckTask(project, "nope", good, false); r.Err != "noTask" {
		t.Fatalf("%+v", r)
	}
	if r := s.SaveTask(project, "hello", good, true); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.SaveTask(project, "hello", good, true); r.Err != "exists" {
		t.Fatalf("a second new task with the same id: %+v", r)
	}
	if r := s.CheckTask(project, "hello", good, true); r.Err != "exists" {
		t.Fatalf("%+v", r)
	}
	src := s.TaskSource(project, "hello")
	if src.Err != "" || src.Text != "{\n  \"title\": \"Hello\",\n  \"command\": [\"echo\", \"hi\"]\n}\n" {
		t.Fatalf("%+v", src)
	}
	if r := s.TaskSource(project, "nope"); r.Err != "noTask" {
		t.Fatalf("%+v", r)
	}

	// change it
	if r := s.SaveTask(project, "hello", `{"title":"Hello 2","command":["echo","two"]}`, false); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if got := s.TaskSource(project, "hello").Text; !strings.Contains(got, "Hello 2") {
		t.Fatal(got)
	}
	// an invalid text is not saved
	before := s.TaskSource(project, "hello").Text
	for text, code := range map[string]string{`{`: "invalid", `{"title":"x","command":"echo"}`: "invalid"} {
		if r := s.SaveTask(project, "hello", text, false); r.Err != code {
			t.Fatalf("%s: %+v", text, r)
		}
	}
	if s.TaskSource(project, "hello").Text != before {
		t.Fatal("the file changed")
	}

	// a flow uses it: no delete; a change that breaks the flow is refused
	if r := s.SaveTask(project, "run", `{"title":"Run","steps":["hello"]}`, true); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteTask(project, "hello"); r.Err != "usedByFlow" || r.Detail != "run" {
		t.Fatalf("%+v", r)
	}
	if r := s.SaveTask(project, "hello", `{"title":"Hello","steps":["run"]}`, false); r.Err != "breaksFlow" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteTask(project, "run"); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteTask(project, "hello"); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteTask(project, "hello"); r.Err != "noTask" {
		t.Fatalf("%+v", r)
	}

	// other files in the folder of a task: not deleted
	s.SaveTask(project, "keep", good, true)
	write(t, filepath.Join(project, ".tasks", "keep", "script.sh"), "echo")
	if r := s.DeleteTask(project, "keep"); r.Err != "notEmpty" || r.Detail != "script.sh" {
		t.Fatalf("%+v", r)
	}
	if !tasks.TaskExists(project, "keep") {
		t.Fatal("deleted")
	}
}

func TestEditorKeepsTrustAndRespectsRuns(t *testing.T) {
	s, _ := newToolchainService(t)
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "own", "task.json"), `{"title":"Own","command":["echo","own"]}`)
	if r := s.Trust(project); r.Err != "" {
		t.Fatal(r)
	}
	trusted := func() bool { fp, _ := tasks.Fingerprint(project); return s.mem.Trusted(project, fp) }
	if r := s.SaveTask(project, "own", `{"title":"Own","command":["echo","changed"]}`, false); r.Err != "" || !trusted() {
		t.Fatalf("%+v trusted %v", r, trusted())
	}
	if r := s.SaveTask(project, "more", `{"title":"More","command":["echo"]}`, true); r.Err != "" || !trusted() {
		t.Fatalf("%+v trusted %v", r, trusted())
	}
	if r := s.DeleteTask(project, "more"); r.Err != "" || !trusted() {
		t.Fatalf("%+v trusted %v", r, trusted())
	}
	// someone else changes a file: not trusted any more, also after the next save of this program
	write(t, filepath.Join(project, ".tasks", "own", "task.json"), `{"title":"Own","command":["echo","elsewhere"]}`)
	if trusted() {
		t.Fatal("still trusted")
	}
	if r := s.SaveTask(project, "x", `{"title":"X","command":["echo"]}`, true); r.Err != "" || trusted() {
		t.Fatalf("%+v trusted %v", r, trusted())
	}
	// a project that was never allowed stays so
	fresh := t.TempDir()
	if r := s.SaveTask(fresh, "a", `{"title":"A","command":["echo"]}`, true); r.Err != "" || s.mem.Known(fresh) {
		t.Fatalf("%+v", r)
	}

	// nothing is saved or deleted while a task runs
	s.mu.Lock()
	s.runs[storeKey(project)] = &run{}
	s.mu.Unlock()
	if r := s.SaveTask(project, "own", `{"title":"Own","command":["echo"]}`, false); r.Err != "busy" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteTask(project, "own"); r.Err != "busy" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(project, ".tasks", "own", "task.json")); err != nil {
		t.Fatal(err)
	}
}
