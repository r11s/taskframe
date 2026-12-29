package tasks

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readAll(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCreateTask(t *testing.T) {
	dir := t.TempDir()
	made, err := CreateTask(dir, "hello", []byte("{\"title\":\"x\"}\r\n\r\n"))
	if err != nil || !made {
		t.Fatalf("made %v err %v", made, err)
	}
	got := readAll(t, filepath.Join(dir, ".tasks", "hello", "task.json"))
	if got != "{\"title\":\"x\"}\n" {
		t.Fatalf("content %q", got)
	}
	// a second time: refused, the first stays
	made, err = CreateTask(dir, "hello", []byte(`{"title":"other"}`))
	if !errors.Is(err, ErrExists) || made {
		t.Fatalf("second: made %v err %v", made, err)
	}
	if !strings.Contains(readAll(t, filepath.Join(dir, ".tasks", "hello", "task.json")), `"x"`) {
		t.Fatal("the existing task was changed")
	}
	// the next one: .tasks is there, so it was not made again
	if made, err = CreateTask(dir, "two", []byte(`{}`)); err != nil || made {
		t.Fatalf("made %v err %v", made, err)
	}
	// no temporary files are left
	entries, _ := os.ReadDir(filepath.Join(dir, ".tasks", "hello"))
	if len(entries) != 1 {
		t.Fatalf("files left: %v", entries)
	}
}

func TestCreateTaskRefuses(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(filepath.Dir(dir), "escaped")
	for _, id := range []string{"", "..", "../escaped", "a/b", `a\b`, ".hidden", "x y", "-x", strings.Repeat("a", 65), "ä"} {
		if _, err := CreateTask(dir, id, []byte(`{}`)); err == nil {
			t.Errorf("id %q was accepted", id)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("something was written outside")
	}
	if _, err := CreateTask(dir, "ok", []byte(`{not json`)); err == nil {
		t.Error("invalid JSON was accepted")
	}
	if _, err := CreateTask(dir, "ok", bytes.Repeat([]byte(" "), maxFileSize+1)); err == nil {
		t.Error("a huge file was accepted")
	}
	if TaskExists(dir, "ok") {
		t.Error("a refused task left a folder")
	}
	// .tasks is a file
	file := t.TempDir()
	if err := os.WriteFile(filepath.Join(file, ".tasks"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateTask(file, "ok", []byte(`{}`)); err == nil {
		t.Error(".tasks as a file was accepted")
	}
	// .tasks is a link
	link := t.TempDir()
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(link, ".tasks")); err == nil {
		if _, err := CreateTask(link, "ok", []byte(`{}`)); err == nil {
			t.Error(".tasks as a link was accepted")
		}
		if entries, _ := os.ReadDir(target); len(entries) != 0 {
			t.Error("something was written through the link")
		}
	}
	// the project is not a folder
	if _, err := CreateTask(filepath.Join(dir, "missing"), "ok", []byte(`{}`)); err == nil {
		t.Error("a missing project was accepted")
	}
}

func TestRemoveTask(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"a", "b"} {
		if _, err := CreateTask(dir, id, []byte(`{}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveTask(dir, "a"); err != nil {
		t.Fatal(err)
	}
	if TaskExists(dir, "a") || !TaskExists(dir, "b") {
		t.Fatal("wrong task removed")
	}
	if err := RemoveTask(dir, "a"); err != nil {
		t.Fatal("removing a missing task is no error:", err)
	}
	if err := RemoveTask(dir, ".."); err == nil {
		t.Fatal("'..' was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, ".tasks")); err != nil {
		t.Fatal(".tasks is gone")
	}
	RemoveEmptyTasksDir(dir) // not empty: stays
	if _, err := os.Stat(filepath.Join(dir, ".tasks")); err != nil {
		t.Fatal(".tasks was removed while it is not empty")
	}
	_ = RemoveTask(dir, "b")
	RemoveEmptyTasksDir(dir)
	if _, err := os.Stat(filepath.Join(dir, ".tasks")); err == nil {
		t.Fatal(".tasks is still there")
	}
}

func TestSameJSON(t *testing.T) {
	if !SameJSON([]byte(`{"a":1,"b":[1,2]}`), []byte("{\n \"b\": [1, 2],\n \"a\": 1\n}")) {
		t.Error("the same content in another layout is not the same")
	}
	if SameJSON([]byte(`{"a":1}`), []byte(`{"a":2}`)) || SameJSON([]byte(`{`), []byte(`{}`)) {
		t.Error("different content is the same")
	}
}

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
