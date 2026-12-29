package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatTask(t *testing.T) {
	in := `{"title":"A <b> & c","order":-1,"num":1.50,"big":1e3,"command":["git","log","--format=%h <%an>"],"when":{"exists":[".git"],"missing":[]},"fields":[{"name":"x","required":true}],"e":{},"s":"ä\"\\ \u00e9"}`
	out, err := FormatTask([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "title": "A <b> & c",
  "order": -1,
  "num": 1.50,
  "big": 1e3,
  "command": ["git", "log", "--format=%h <%an>"],
  "when": {
    "exists": [".git"],
    "missing": []
  },
  "fields": [
    {
      "name": "x",
      "required": true
    }
  ],
  "e": {},
  "s": "ä\"\\ é"
}
`
	if string(out) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	if !SameJSON([]byte(in), out) {
		t.Fatal("the content changed")
	}
	again, _ := FormatTask(out)
	if string(again) != string(out) {
		t.Fatal("not stable")
	}
	// a long list of words goes one word to a line
	long := `{"command":["` + strings.Repeat("word ", 30) + `","b"]}`
	out, _ = FormatTask([]byte(long))
	if !strings.Contains(string(out), "[\n    \"word") {
		t.Fatalf("long list: %s", out)
	}
	for _, bad := range []string{``, `{`, `{} {}`, `[1,`, `{"a":}`} {
		if _, err := FormatTask([]byte(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// the task files of this repository (and the toolchains) keep their meaning when formatted
func TestFormatTheTasksOfTheProject(t *testing.T) {
	roots := []string{"../../.tasks", "../toolchain/builtin"}
	n := 0
	for _, root := range roots {
		_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || info.Name() != "task.json" {
				return nil
			}
			data, _ := os.ReadFile(path)
			out, err := FormatTask(data)
			if err != nil || !SameJSON(data, out) {
				t.Errorf("%s: %v", path, err)
			}
			again, _ := FormatTask(out)
			if string(again) != string(out) {
				t.Errorf("%s: not stable", path)
			}
			n++
			return nil
		})
	}
	if n < 30 {
		t.Fatalf("only %d files", n)
	}
}

func projectWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for id, text := range files {
		if _, err := CreateTask(dir, id, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckTask(t *testing.T) {
	dir := projectWith(t, map[string]string{
		"a":    `{"title":"A","command":["echo","a"]}`,
		"b":    `{"title":"B","command":["echo","b"]}`,
		"flow": `{"title":"Flow","steps":["a","b"]}`,
		"lost": `{"title":"Lost","steps":["later"]}`,
	})
	ok := func(id, text string) Check { return CheckTask(dir, id, []byte(text), "linux") }

	c := ok("new", `{"title":"New","command":["git","status"]}`)
	if !c.Valid || c.Command != "git status" || !strings.HasSuffix(c.Text, "}\n") || len(c.Breaks) != 0 {
		t.Fatalf("%+v", c)
	}
	if c := ok("a", `{"title":"A2","command":["echo","two words"]}`); !c.Valid || c.Command != `echo "two words"` {
		t.Fatalf("replace: %+v", c)
	}
	for text, problem := range map[string]string{
		`{`:                                 "badJson",
		`[1]`:                               "badTask",
		`{"title":"x","command":"echo hi"}`: "badCommand",
		`{"title":"x","command":[""]}`:      "badCommand",
		`{"title":"x","command":["a"],"when":{"exists":["../x"]}}`: "badWhen",
		`{"title":"x","steps":["nope"]}`:                           "badSteps",
		`{"title":"x","steps":["a","a"]}`:                          "badSteps",
		`{"title":"x","steps":["x"]}`:                              "badSteps",
		`{"title":"x","steps":["flow"]}`:                           "badSteps",
		`{"title":"x","steps":["a"],"command":["echo"]}`:           "badSteps",
		`{"title":"x","command":["a"],"fields":[{"name":"1bad"}]}`: "badFields",
		`{"title":"x","command":["a"],"env":{"1=":"x"}}`:           "badEnv",
	} {
		c := ok("x", text)
		if c.Valid || c.Problem != problem {
			t.Errorf("%s: want %s, got %+v", text, problem, c)
		}
	}
	// no command for this system: allowed, with a warning
	c = ok("win", `{"title":"W","command":{"windows":["cmd"]}}`)
	if !c.Valid || c.Warn != "noCommand" || c.Problem != "" {
		t.Fatalf("%+v", c)
	}
	// a flow that is broken now is not the fault of a new task; the new task "later" repairs it
	c = ok("later", `{"title":"Later","command":["echo"]}`)
	if !c.Valid || len(c.Breaks) != 0 {
		t.Fatalf("%+v", c)
	}
	// "a" becomes a flow: "flow" would run a flow
	c = ok("a", `{"title":"A","steps":["b"]}`)
	if c.Valid || len(c.Breaks) != 1 || c.Breaks[0] != "flow" {
		t.Fatalf("%+v", c)
	}
	// "b" loses its command for this system: "flow" can not run it
	c = ok("b", `{"title":"B","command":{"windows":["x"]}}`)
	if c.Valid && len(c.Breaks) == 0 {
		t.Fatalf("%+v", c)
	}
	// a project without .tasks
	if c := CheckTask(t.TempDir(), "first", []byte(`{"command":["go","test"]}`), "linux"); !c.Valid {
		t.Fatalf("%+v", c)
	}
	// nothing was written
	if _, err := os.Stat(filepath.Join(dir, ".tasks", "x")); err == nil {
		t.Fatal("a check wrote something")
	}
}

func TestReplaceAndDelete(t *testing.T) {
	dir := projectWith(t, map[string]string{
		"a":    `{"title":"A","command":["echo","a"]}`,
		"b":    `{"title":"B","command":["echo","b"]}`,
		"flow": `{"title":"Flow","steps":["a","b"]}`,
	})
	if err := ReplaceTask(dir, "a", []byte("{\"title\":\"A2\",\"command\":[\"echo\"]}\r\n")); err != nil {
		t.Fatal(err)
	}
	got, _ := ReadTaskFile(dir, "a")
	if string(got) != "{\"title\":\"A2\",\"command\":[\"echo\"]}\n" {
		t.Fatalf("%q", got)
	}
	if err := ReplaceTask(dir, "missing", []byte(`{}`)); err == nil {
		t.Error("a task that is not there was replaced")
	}
	if err := ReplaceTask(dir, "../a", []byte(`{}`)); err == nil {
		t.Error("a bad id was accepted")
	}
	if err := ReplaceTask(dir, "a", []byte(`{`)); err == nil {
		t.Error("invalid JSON was accepted")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, ".tasks", "a"))
	if len(entries) != 1 {
		t.Fatalf("files: %v", entries)
	}
	if used := TasksUsing(dir, "a", "linux"); len(used) != 1 || used[0] != "flow" {
		t.Fatalf("%v", used)
	}
	if used := TasksUsing(dir, "flow", "linux"); len(used) != 0 {
		t.Fatalf("%v", used)
	}
	// a folder with another file is not deleted
	if err := os.WriteFile(filepath.Join(dir, ".tasks", "b", "run.sh"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := DeleteTask(dir, "b")
	ne, ok := AsNotEmpty(err)
	if !ok || len(ne.Names) != 1 || ne.Names[0] != "run.sh" {
		t.Fatalf("%v", err)
	}
	if !TaskExists(dir, "b") {
		t.Fatal("the folder is gone")
	}
	if err := DeleteTask(dir, "flow"); err != nil {
		t.Fatal(err)
	}
	if TaskExists(dir, "flow") || !TaskExists(dir, "a") {
		t.Fatal("wrong task deleted")
	}
	if err := DeleteTask(dir, "flow"); err == nil {
		t.Error("deleting a missing task worked")
	}
	if err := DeleteTask(dir, ".."); err == nil {
		t.Error("a bad id was accepted")
	}
}
