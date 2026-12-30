package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMemory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "home")
	m := New(dir)
	if len(m.Recent()) != 0 {
		t.Error("empty at the start")
	}
	for i := 0; i < maxRecent+5; i++ {
		m.AddRecent(filepath.Join("p", string(rune('a'+i))))
	}
	list := m.Recent()
	if len(list) != maxRecent || list[0] != filepath.Join("p", string(rune('a'+maxRecent+4))) {
		t.Errorf("recent: %v", list)
	}
	m.AddRecent(filepath.Join("p", "d"))
	if list = m.Recent(); list[0] != filepath.Join("p", "d") || len(list) != maxRecent {
		t.Errorf("a project that is listed comes to the front, once: %v", list)
	}

	if m.Trusted("/x", "abc") || m.Known("/x") {
		t.Error("nothing is trusted at the start")
	}
	if err := m.Trust("/x", "abc"); err != nil {
		t.Fatal(err)
	}
	if !m.Trusted("/x", "abc") || m.Trusted("/x", "abd") || m.Trusted("/x", "") || !m.Known("/x") || m.Known("/y") {
		t.Error("trust")
	}
	// another memory object on the same folder: it is on the disk
	if !(New(dir)).Trusted("/x", "abc") {
		t.Error("trust is not on the disk")
	}
	if info, err := os.Stat(filepath.Join(dir, "trusted.json")); err != nil || info.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("trusted.json: %v %v", info, err)
	}
	// a damaged file is an empty one
	os.WriteFile(filepath.Join(dir, "trusted.json"), []byte("{ nope"), 0o600)
	if m.Trusted("/x", "abc") {
		t.Error("a damaged file trusts nothing")
	}
	// no folder: nothing is kept, nothing fails
	none := New("")
	none.AddRecent("a")
	if none.Trust("a", "b") != nil || none.Trusted("a", "b") {
		t.Error("without a folder")
	}
}

func TestRuns(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "home")
	m := New(dir)
	if got := m.Runs("/p"); got == nil || len(got) != 0 {
		t.Fatalf("nothing yet: %v", got)
	}
	if err := m.NoteRun("/p", "build", Run{Kind: "failed", Code: 2, Ms: 1500, At: 1000}); err != nil {
		t.Fatal(err)
	}
	m.NoteRun("/p", "build", Run{Kind: "done", Ms: 900, At: 2000}) // the later run replaces the earlier one
	m.NoteRun("/p", "test", Run{Kind: "cancelled", Code: -1, Ms: 5, At: 3000})
	m.NoteRun("/q", "build", Run{Kind: "done", At: 4000})
	// what cannot be kept is left out
	m.NoteRun("/p", "", Run{Kind: "done", At: 1})
	m.NoteRun("/p", "x", Run{Kind: "", At: 1})
	m.NoteRun("/p", "x", Run{Kind: "done", At: 0})
	m.NoteRun("/p", "x", Run{Kind: "done", At: 1, Ms: -1})
	got := New(dir).Runs("/p") // another object on the same folder: it is on the disk
	if len(got) != 2 || got["build"] != (Run{Kind: "done", Ms: 900, At: 2000}) || got["test"].Kind != "cancelled" {
		t.Errorf("runs of /p: %+v", got)
	}
	if len(m.Runs("/q")) != 1 || len(m.Runs("/none")) != 0 {
		t.Error("projects are kept apart")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "runs.json"))
	if strings.Contains(string(data), "output") {
		t.Error("the file has no output")
	}
	if info, err := os.Stat(filepath.Join(dir, "runs.json")); err != nil || info.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("runs.json: %v %v", info, err)
	}
	// a file that was edited by hand: the wrong entries are ignored
	key, _ := json.Marshal(SameKey("/p")) // on Windows the key has backslashes
	os.WriteFile(filepath.Join(dir, "runs.json"), []byte(`{"projects":{`+string(key)+`:{"a":{"kind":"done","at":5},"b":{"kind":"","at":5},"c":{"kind":"done","at":-3}}}}`), 0o600)
	if got := m.Runs("/p"); len(got) != 1 || got["a"].At != 5 {
		t.Errorf("edited file: %+v", got)
	}
	os.WriteFile(filepath.Join(dir, "runs.json"), []byte("no json"), 0o600)
	if len(m.Runs("/p")) != 0 {
		t.Error("a broken file means: nothing kept")
	}
	if err := m.NoteRun("/p", "a", Run{Kind: "done", At: 1}); err != nil || len(m.Runs("/p")) != 1 {
		t.Error("a broken file is written anew")
	}
	// no folder: nothing on the disk, no error
	if err := New("").NoteRun("/p", "a", Run{Kind: "done", At: 1}); err != nil || len(New("").Runs("/p")) != 0 {
		t.Error("no folder")
	}
}

func TestRunsAreLimited(t *testing.T) {
	m := New(filepath.Join(t.TempDir(), "home"))
	for i := 1; i <= maxRunTasks+10; i++ {
		m.NoteRun("/p", "t"+strconv.Itoa(i), Run{Kind: "done", At: int64(i)})
	}
	got := m.Runs("/p")
	if len(got) != maxRunTasks || got["t1"].Kind != "" || got["t"+strconv.Itoa(maxRunTasks+10)].Kind != "done" {
		t.Errorf("tasks: %d, oldest gone: %v", len(got), got["t1"].Kind == "")
	}
	for i := 1; i <= maxRunProjects+5; i++ {
		m.NoteRun("/proj"+strconv.Itoa(i), "a", Run{Kind: "done", At: int64(1000 + i)})
	}
	if len(m.Runs("/proj1")) != 0 || len(m.Runs("/proj"+strconv.Itoa(maxRunProjects+5))) != 1 {
		t.Error("the project with the oldest run goes first")
	}
}
