package tasks

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFingerprint(t *testing.T) {
	dir := t.TempDir()
	if _, err := Fingerprint(dir); err == nil {
		t.Error("no .tasks, no fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "task.json"), `{"command":["x"]}`)
	f1, err := Fingerprint(dir)
	if err != nil || len(f1) != 64 {
		t.Fatalf("%q %v", f1, err)
	}
	if f2, _ := Fingerprint(dir); f1 != f2 {
		t.Error("the same files, the same fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "run.sh"), "echo hi")
	f3, _ := Fingerprint(dir)
	if f3 == f1 {
		t.Error("a new file changes the fingerprint")
	}
	write(t, filepath.Join(dir, ".tasks", "a", "run.sh"), "echo hello")
	if f4, _ := Fingerprint(dir); f4 == f3 {
		t.Error("a changed file changes the fingerprint")
	}
	// the same content under another name is another fingerprint
	os.Rename(filepath.Join(dir, ".tasks", "a", "run.sh"), filepath.Join(dir, ".tasks", "a", "go.sh"))
	if f5, _ := Fingerprint(dir); f5 == f3 {
		t.Error("a name counts")
	}
}
