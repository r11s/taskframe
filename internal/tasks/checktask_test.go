package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
