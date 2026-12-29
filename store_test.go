package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMemory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "home")
	m := &memory{dir: dir}
	if len(m.recent()) != 0 {
		t.Error("empty at the start")
	}
	for i := 0; i < maxRecent+5; i++ {
		m.addRecent(filepath.Join("p", string(rune('a'+i))))
	}
	list := m.recent()
	if len(list) != maxRecent || list[0] != filepath.Join("p", string(rune('a'+maxRecent+4))) {
		t.Errorf("recent: %v", list)
	}
	m.addRecent(filepath.Join("p", "d"))
	if list = m.recent(); list[0] != filepath.Join("p", "d") || len(list) != maxRecent {
		t.Errorf("a project that is listed comes to the front, once: %v", list)
	}

	if m.trusted("/x", "abc") || m.known("/x") {
		t.Error("nothing is trusted at the start")
	}
	if err := m.trust("/x", "abc"); err != nil {
		t.Fatal(err)
	}
	if !m.trusted("/x", "abc") || m.trusted("/x", "abd") || m.trusted("/x", "") || !m.known("/x") || m.known("/y") {
		t.Error("trust")
	}
	// another memory object on the same folder: it is on the disk
	if !(&memory{dir: dir}).trusted("/x", "abc") {
		t.Error("trust is not on the disk")
	}
	if info, err := os.Stat(filepath.Join(dir, "trusted.json")); err != nil || info.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("trusted.json: %v %v", info, err)
	}
	// a damaged file is an empty one
	os.WriteFile(filepath.Join(dir, "trusted.json"), []byte("{ nope"), 0o600)
	if m.trusted("/x", "abc") {
		t.Error("a damaged file trusts nothing")
	}
	// no folder: nothing is kept, nothing fails
	none := &memory{}
	none.addRecent("a")
	if none.trust("a", "b") != nil || none.trusted("a", "b") {
		t.Error("without a folder")
	}
}

func TestFingerprint(t *testing.T) {
	dir := t.TempDir()
	if _, err := fingerprint(dir); err == nil {
		t.Error("no .tasks, no fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "task.json"), `{"command":["x"]}`)
	f1, err := fingerprint(dir)
	if err != nil || len(f1) != 64 {
		t.Fatalf("%q %v", f1, err)
	}
	if f2, _ := fingerprint(dir); f1 != f2 {
		t.Error("the same files, the same fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "run.sh"), "echo hi")
	f3, _ := fingerprint(dir)
	if f3 == f1 {
		t.Error("a new file changes the fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "run.sh"), "echo hello")
	if f4, _ := fingerprint(dir); f4 == f3 {
		t.Error("a changed file changes the fingerprint")
	}
	// the same content under another name is another fingerprint
	os.Rename(filepath.Join(dir, ".tasks", "a", "run.sh"), filepath.Join(dir, ".tasks", "a", "go.sh"))
	if f5, _ := fingerprint(dir); f5 == f3 {
		t.Error("a name counts")
	}
}
