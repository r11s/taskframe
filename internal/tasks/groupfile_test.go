package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddGroupsNewFile(t *testing.T) {
	dir := t.TempDir()
	added, undo, err := AddGroups(dir, []GroupDef{{Name: "Git", Color: "#8250a8"}, {Name: " Git / Commit ", Collapsed: true}})
	if err != nil || len(added) != 2 || added[1] != "Git/Commit" {
		t.Fatalf("added %v err %v", added, err)
	}
	got := readAll(t, filepath.Join(dir, ".tasks", "project.json"))
	if !strings.Contains(got, `"name": "Git/Commit"`) || !strings.Contains(got, `"collapsed": true`) || !strings.HasSuffix(got, "}\n") {
		t.Fatalf("project.json: %s", got)
	}
	if got := ListedGroups(dir); len(got) != 2 || got[0] != "Git" {
		t.Fatalf("listed %v", got)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tasks", "project.json")); err == nil {
		t.Fatal("undo left project.json")
	}
}

func TestAddGroupsKeepsTheFile(t *testing.T) {
	dir := t.TempDir()
	original := "{\r\n  \"name\": \"Mine\",\r\n  \"extra\": {\"keep\": [1, 2]},\r\n  \"color\": \"#112233\",\r\n  \"groups\": [{\"name\": \"Git\", \"color\": \"#445566\", \"note\": \"mine\"}]\r\n}\r\n"
	path := filepath.Join(dir, ".tasks", "project.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	// nothing new: the file is not touched
	added, _, err := AddGroups(dir, []GroupDef{{Name: "Git", Color: "#000000"}})
	if err != nil || len(added) != 0 || readAll(t, path) != original {
		t.Fatalf("added %v err %v, file changed: %v", added, err, readAll(t, path) != original)
	}
	added, undo, err := AddGroups(dir, []GroupDef{{Name: "Git", Color: "#000000"}, {Name: "Go", Color: "#007c89"}})
	if err != nil || len(added) != 1 || added[0] != "Go" {
		t.Fatalf("added %v err %v", added, err)
	}
	got := readAll(t, path)
	for _, want := range []string{`"name": "Mine"`, `"keep": [`, `"color": "#112233"`, `"note": "mine"`, `"color": "#445566"`, `"name": "Go"`} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing in:\n%s", want, got)
		}
	}
	if strings.Index(got, `"name": "Mine"`) > strings.Index(got, `"extra"`) || strings.Index(got, `"extra"`) > strings.Index(got, `"color"`) {
		t.Errorf("the order of the keys changed:\n%s", got)
	}
	if strings.Contains(got, `"color": "#000000"`) {
		t.Error("an existing group was changed")
	}
	if err := undo(); err != nil || readAll(t, path) != original {
		t.Fatalf("undo: %v, same as before: %v", err, readAll(t, path) == original)
	}
}

func TestAddGroupsBrokenFile(t *testing.T) {
	for _, text := range []string{"{not json", "[1,2]", `{"groups": 5}`, `{} {}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, ".tasks", "project.json")
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		_ = os.WriteFile(path, []byte(text), 0o644)
		if _, _, err := AddGroups(dir, []GroupDef{{Name: "Go"}}); err == nil {
			t.Errorf("%q was accepted", text)
		}
		if readAll(t, path) != text {
			t.Errorf("%q was changed", text)
		}
	}
}
