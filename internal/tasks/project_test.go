package tasks

import (
	"path/filepath"
	"reflect"
	"testing"
)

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

	l := Load(root, "linux")
	info := l.Info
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
	if !reflect.DeepEqual(l.Exec["a-status"].Args, []string{"git", "status"}) || l.Exec["c-bad"].Args != nil {
		t.Errorf("commands: %v", l.Exec)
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
	if l := Load(dir, "linux"); l.Info.Err != "" || l.Info.HasTasks || l.Info.Name != filepath.Base(dir) || l.Info.Color == "" {
		t.Errorf("without .tasks: %+v", l.Info)
	}
	// broken project.json: shown with the defaults and a notice
	write(t, filepath.Join(dir, ".tasks", "project.json"), `{`)
	if l := Load(dir, "linux"); l.Info.Notice == "" || l.Info.Name != filepath.Base(dir) {
		t.Errorf("broken project.json: %+v", l.Info)
	}
	// not found, not a folder
	if l := Load(filepath.Join(dir, "nope"), "linux"); l.Info.Err != "notFound" {
		t.Errorf("not found: %+v", l.Info)
	}
	file := filepath.Join(dir, "file.txt")
	write(t, file, "x")
	if l := Load(file, "linux"); l.Info.Err != "notFolder" {
		t.Errorf("not a folder: %+v", l.Info)
	}
	// a task.json that is too large is a problem of that task, not of the project
	write(t, filepath.Join(dir, ".tasks", "big", "task.json"), `{"command":["x"],"description":"`+string(make([]byte, maxFileSize))+`"}`)
	if l := Load(dir, "linux"); len(l.Info.Tasks) != 1 || l.Info.Tasks[0].Problem != "badJson" {
		t.Errorf("large file: %+v", l.Info.Tasks)
	}
}

func TestProjectHead(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".tasks", "project.json"), `{"name":"Named","color":"#112233"}`)
	name, color, ok := ProjectHead(dir)
	if !ok || name != "Named" || color != "#112233" {
		t.Errorf("head: %s %s %v", name, color, ok)
	}
	if _, _, ok := ProjectHead(filepath.Join(dir, "none")); ok {
		t.Error("a missing folder has no head")
	}
	// the head and the project agree on the color, also without a color of its own
	other := t.TempDir()
	_, c1, _ := ProjectHead(other)
	if c2 := Load(other, "linux").Info.Color; c1 != c2 {
		t.Errorf("colors differ: %s %s", c1, c2)
	}
}
