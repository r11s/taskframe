package tasks

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
