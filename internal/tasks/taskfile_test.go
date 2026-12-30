package tasks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCommandFor(t *testing.T) {
	cases := []struct {
		raw     string
		goos    string
		want    []string
		problem string
	}{
		{`["go","test","./..."]`, "linux", []string{"go", "test", "./..."}, ""},
		{`{"windows":["a.cmd"],"default":["a.sh"]}`, "windows", []string{"a.cmd"}, ""},
		{`{"windows":["a.cmd"],"default":["a.sh"]}`, "linux", []string{"a.sh"}, ""},
		{`{"windows":["a.cmd"]}`, "darwin", nil, "noCommand"},
		{`{"linux":["x"],"default":["y"]}`, "linux", []string{"x"}, ""},
		{`[]`, "linux", nil, "noCommand"},
		{`{}`, "linux", nil, "noCommand"},
		{``, "linux", nil, "noCommand"},
		{`null`, "linux", nil, "noCommand"},
		{`"go test"`, "linux", nil, "badCommand"},
		{`[""]`, "linux", nil, "badCommand"},
		{`{"default":[" "]}`, "linux", nil, "badCommand"},
		{`[1,2]`, "linux", nil, "badCommand"},
	}
	for _, c := range cases {
		got, problem := commandFor(json.RawMessage(c.raw), c.goos)
		if problem != c.problem || !reflect.DeepEqual(got, c.want) {
			t.Errorf("commandFor(%s, %s) = %v, %q; want %v, %q", c.raw, c.goos, got, problem, c.want, c.problem)
		}
	}
}

func TestDisplayAndExpand(t *testing.T) {
	if got := displayCommand([]string{"echo", "a b", "", `q"x`}); got != `echo "a b" "" "q\"x"` {
		t.Errorf("displayCommand: %s", got)
	}
	got := Expand([]string{"sh", "{task}/run.sh", "{project}", "{none}"}, "/p", "/p/.tasks/x", nil)
	if !reflect.DeepEqual(got, []string{"sh", "/p/.tasks/x/run.sh", "/p", "{none}"}) {
		t.Errorf("expand: %v", got)
	}
}

func TestWhen(t *testing.T) {
	project := t.TempDir()
	task := func(id, when string) {
		write(t, filepath.Join(project, ".tasks", id, "task.json"), `{"command":["x"],"when":`+when+`}`)
	}
	task("init", `{"missing":".git"}`)
	task("needs", `{"exists":["go.mod","sub/x"]}`)
	task("both", `{"missing":[".git"],"exists":["go.mod"]}`)
	task("outside", `{"missing":"../x"}`)
	task("absolute", `{"missing":"`+filepath.ToSlash(project)+`"}`)
	task("empty", `{"missing":[""]}`)
	task("wrongtype", `{"missing":5}`)
	write(t, filepath.Join(project, ".tasks", "plain", "task.json"), `{"command":["x"]}`)
	state := func() map[string]Task {
		out := map[string]Task{}
		for _, tk := range Load(project, "linux").Info.Tasks {
			out[tk.ID] = tk
		}
		return out
	}
	got := state()
	if got["init"].Blocked != "" || got["needs"].Blocked != "missing" || got["needs"].BlockedPath != "go.mod" || got["both"].Blocked != "missing" || got["plain"].Blocked != "" {
		t.Errorf("without .git and go.mod: %+v", got)
	}
	for _, id := range []string{"outside", "absolute", "empty", "wrongtype"} {
		if got[id].Problem != "badWhen" && got[id].Problem != "badJson" {
			t.Errorf("%s: %+v", id, got[id])
		}
	}
	if got["outside"].Problem != "badWhen" || got["outside"].Detail == "" {
		t.Errorf("a path outside the project: %+v", got["outside"])
	}
	write(t, filepath.Join(project, "go.mod"), "module x")
	write(t, filepath.Join(project, "sub", "x"), "")
	os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	got = state()
	if got["init"].Blocked != "exists" || got["init"].BlockedPath != ".git" || got["needs"].Blocked != "" || got["both"].Blocked != "exists" {
		t.Errorf("with .git and go.mod: %+v", got)
	}
}
