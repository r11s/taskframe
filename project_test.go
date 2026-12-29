package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// write makes a file with its folders.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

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
	got := expand([]string{"sh", "{task}/run.sh", "{project}", "{none}"}, "/p", "/p/.tasks/x", nil)
	if !reflect.DeepEqual(got, []string{"sh", "/p/.tasks/x/run.sh", "/p", "{none}"}) {
		t.Errorf("expand: %v", got)
	}
}

func TestColors(t *testing.T) {
	if paletteColor("monacoframe", 0) != paletteColor("MonacoFrame", 0) {
		t.Error("the color of a name does not depend on the case")
	}
	if colorOr("#ABCDEF", "x", 0) != "#abcdef" {
		t.Error("a color is written in lower case")
	}
	for _, bad := range []string{"", "red", "#fff", "#12345g", "123456", "#1234567"} {
		if got := colorOr(bad, "x", 0); got != paletteColor("x", 0) {
			t.Errorf("colorOr(%q) = %s, want the color of the name", bad, got)
		}
	}
	for i := 0; i < 30; i++ {
		if !colorPattern.MatchString(paletteColor("name"+string(rune('a'+i)), 3)) {
			t.Fatal("a color of the palette is not #rrggbb")
		}
	}
}

func TestLoadProject(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "My Project")
	write(t, filepath.Join(root, ".tasks", "project.json"), `{"name":"  Mine ","color":"#2F6FB3","groups":[{"name":"Git","color":"#123456"},{"name":"Git"},{"name":"Zeta","color":"bad"},{"name":""}]}`)
	write(t, filepath.Join(root, ".tasks", "b-test", "task.json"), `{"title":"Test","group":"Check","order":2,"command":["go","test"]}`)
	write(t, filepath.Join(root, ".tasks", "a-status", "task.json"), `{"title":"Status","description":" d ","group":"Git","order":1,"command":{"default":["git","status"]}}`)
	write(t, filepath.Join(root, ".tasks", "c-bad", "task.json"), `{ nope`)
	write(t, filepath.Join(root, ".tasks", "d-nocmd", "task.json"), `{"title":"No command"}`)
	write(t, filepath.Join(root, ".tasks", "e-win", "task.json"), `{"title":"Windows only","command":{"windows":["x"]}}`)
	write(t, filepath.Join(root, ".tasks", "f-none", "readme.txt"), `not a task`)
	write(t, filepath.Join(root, ".tasks", ".hidden", "task.json"), `{"command":["x"]}`)

	l := loadProject(root, "linux")
	info := l.info
	if info.Err != "" || info.Name != "Mine" || info.Color != "#2f6fb3" || info.Notice != "" {
		t.Fatalf("project: %+v", info)
	}
	var ids []string
	for _, task := range info.Tasks {
		ids = append(ids, task.ID)
	}
	// order 0 first (by title), then 1, then 2
	if want := []string{"c-bad", "d-nocmd", "e-win", "a-status", "b-test"}; !reflect.DeepEqual(ids, want) {
		t.Errorf("tasks: %v, want %v", ids, want)
	}
	byID := map[string]Task{}
	for _, task := range info.Tasks {
		byID[task.ID] = task
	}
	if byID["c-bad"].Problem != "badJson" || byID["c-bad"].Title != "c-bad" {
		t.Errorf("bad json: %+v", byID["c-bad"])
	}
	if byID["d-nocmd"].Problem != "noCommand" || byID["e-win"].Problem != "noCommand" {
		t.Error("no command for this system")
	}
	if a := byID["a-status"]; a.Problem != "" || a.Description != "d" || a.Command != "git status" || a.Group != "Git" {
		t.Errorf("a-status: %+v", a)
	}
	if !reflect.DeepEqual(l.commands["a-status"], []string{"git", "status"}) || l.commands["c-bad"] != nil {
		t.Errorf("commands: %v", l.commands)
	}
	// groups: the listed ones first (no double, no empty name), then those only the tasks name
	var groups []string
	for _, g := range info.Groups {
		groups = append(groups, g.Name)
		if !colorPattern.MatchString(g.Color) {
			t.Errorf("group %s: color %s", g.Name, g.Color)
		}
	}
	if want := []string{"Git", "Zeta", "Check"}; !reflect.DeepEqual(groups, want) {
		t.Errorf("groups: %v, want %v", groups, want)
	}
	if info.Groups[0].Color != "#123456" || info.Groups[1].Color != paletteColor("Zeta", 3) {
		t.Errorf("group colors: %+v", info.Groups)
	}
	if !info.HasTasks {
		t.Error("HasTasks")
	}
}

func TestLoadProjectOthers(t *testing.T) {
	dir := t.TempDir()
	// no .tasks
	if l := loadProject(dir, "linux"); l.info.Err != "" || l.info.HasTasks || l.info.Name != filepath.Base(dir) || l.info.Color == "" {
		t.Errorf("without .tasks: %+v", l.info)
	}
	// broken project.json: shown with the defaults and a notice
	write(t, filepath.Join(dir, ".tasks", "project.json"), `{`)
	if l := loadProject(dir, "linux"); l.info.Notice == "" || l.info.Name != filepath.Base(dir) {
		t.Errorf("broken project.json: %+v", l.info)
	}
	// not found, not a folder
	if l := loadProject(filepath.Join(dir, "nope"), "linux"); l.info.Err != "notFound" {
		t.Errorf("not found: %+v", l.info)
	}
	file := filepath.Join(dir, "file.txt")
	write(t, file, "x")
	if l := loadProject(file, "linux"); l.info.Err != "notFolder" {
		t.Errorf("not a folder: %+v", l.info)
	}
	// a task.json that is too large is a problem of that task, not of the project
	write(t, filepath.Join(dir, ".tasks", "big", "task.json"), `{"command":["x"],"description":"`+string(make([]byte, maxFileSize))+`"}`)
	if l := loadProject(dir, "linux"); len(l.info.Tasks) != 1 || l.info.Tasks[0].Problem != "badJson" {
		t.Errorf("large file: %+v", l.info.Tasks)
	}
}

func TestProjectHead(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".tasks", "project.json"), `{"name":"Named","color":"#112233"}`)
	name, color, ok := projectHead(dir)
	if !ok || name != "Named" || color != "#112233" {
		t.Errorf("head: %s %s %v", name, color, ok)
	}
	if _, _, ok := projectHead(filepath.Join(dir, "none")); ok {
		t.Error("a missing folder has no head")
	}
	// the head and the project agree on the color, also without a color of its own
	other := t.TempDir()
	_, c1, _ := projectHead(other)
	if c2 := loadProject(other, "linux").info.Color; c1 != c2 {
		t.Errorf("colors differ: %s %s", c1, c2)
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
		for _, tk := range loadProject(project, "linux").info.Tasks {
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
