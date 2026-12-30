package tasks

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeGroup(t *testing.T) {
	for in, want := range map[string]string{
		"Git":            "Git",
		"  Git ":         "Git",
		"Git/Commit":     "Git/Commit",
		" Git / Commit ": "Git/Commit",
		"Git/":           "Git",
		"/Git":           "Git",
		"/":              "",
		"":               "",
		"A/B/C":          "A/B/C",
	} {
		if got := normalizeGroup(in); got != want {
			t.Errorf("normalizeGroup(%q) = %q, want %q", in, got, want)
		}
	}
	if parent, title := splitGroup("Git/Commit"); parent != "Git" || title != "Commit" {
		t.Errorf("split: %q %q", parent, title)
	}
	if parent, title := splitGroup("Git"); parent != "" || title != "Git" {
		t.Errorf("split plain: %q %q", parent, title)
	}
}

func TestArrangeGroups(t *testing.T) {
	listed := []Group{
		{Name: "Git", Color: "#8250A8"},
		{Name: "Check", Color: "#2e8b6f"},
		{Name: "Git/Commit"},                                    // takes the color of Git
		{Name: "Git/Status", Color: "#112233", Collapsed: true}, // its own color; closed at the start
		{Name: "Build/Release"},                                 // the parent Build is made
	}
	tasks := []Task{{Group: "Git/Branches"}, {Group: "Other"}, {Group: "Git/Commit"}, {Group: "Check"}, {Group: ""}}
	got := arrangeGroups(listed, tasks)
	var names []string
	for _, g := range got {
		names = append(names, g.Name)
	}
	want := []string{"Git", "Git/Commit", "Git/Status", "Git/Branches", "Check", "Build", "Build/Release", "Other"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("order: %v, want %v", names, want)
	}
	by := map[string]Group{}
	for _, g := range got {
		by[g.Name] = g
	}
	if by["Git"].Color != "#8250a8" || by["Git/Commit"].Color != "#8250a8" || by["Git/Branches"].Color != "#8250a8" {
		t.Errorf("a group inside another has the color of the parent: %+v", got)
	}
	if by["Git/Status"].Color != "#112233" {
		t.Errorf("own color: %+v", by["Git/Status"])
	}
	for name, g := range by {
		if g.Collapsed != (name == "Git/Status") {
			t.Errorf("collapsed: %s %v", name, g.Collapsed)
		}
	}
	if by["Build"].Color != paletteColor("Build", 3) || by["Build/Release"].Color != by["Build"].Color {
		t.Errorf("made parent: %+v %+v", by["Build"], by["Build/Release"])
	}
	if g := by["Git/Commit"]; g.Parent != "Git" || g.Title != "Commit" {
		t.Errorf("parts: %+v", g)
	}
	if g := by["Other"]; g.Parent != "" || g.Title != "Other" {
		t.Errorf("plain: %+v", g)
	}
	if len(arrangeGroups(nil, nil)) != 0 {
		t.Error("no groups")
	}
}

func TestLoadProjectSubgroups(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".tasks", "a", "task.json"), `{"command":["x"],"group":" Git / Commit "}`)
	write(t, filepath.Join(dir, ".tasks", "b", "task.json"), `{"command":["x"],"group":"Git/Branches"}`)
	l := Load(dir, "linux")
	var names []string
	for _, g := range l.Info.Groups {
		names = append(names, g.Name)
	}
	if !reflect.DeepEqual(names, []string{"Git", "Git/Branches", "Git/Commit"}) && !reflect.DeepEqual(names, []string{"Git", "Git/Commit", "Git/Branches"}) {
		t.Errorf("groups: %v", names)
	}
	for _, task := range l.Info.Tasks {
		if task.ID == "a" && task.Group != "Git/Commit" {
			t.Errorf("task group: %q", task.Group)
		}
	}
}
