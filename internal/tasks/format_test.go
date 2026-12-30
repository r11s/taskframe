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
