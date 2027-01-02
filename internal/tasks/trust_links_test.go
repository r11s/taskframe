// trust_links_test.go: what stands behind the permission to run: the fingerprint covers links and whole files, and
// nothing in .tasks is read through a link.

package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// link makes a link, or skips the test where the system does not allow links (Windows without the right).
func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Skip("no links here:", err)
	}
}

// A link in .tasks changes the fingerprint, and so does its target; the file behind it is not read.
func TestFingerprintCoversLinks(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "one.json"), `{"command":["echo","harmless"]}`)
	write(t, filepath.Join(outside, "two.json"), `{"command":["echo","EVIL"]}`)
	write(t, filepath.Join(dir, ".tasks", "keep", "task.json"), `{"command":["x"]}`)
	without, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(outside, "one.json"), filepath.Join(dir, ".tasks", "a", "task.json"))
	withOne, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if withOne == without {
		t.Error("a link was not seen")
	}
	// the content behind the link changes: not read, so not part of it (Load does not read it either)
	write(t, filepath.Join(outside, "one.json"), `{"command":["echo","changed"]}`)
	if again, _ := Fingerprint(dir); again != withOne {
		t.Error("the content behind a link counts; it must not be followed")
	}
	// the link points somewhere else
	os.Remove(filepath.Join(dir, ".tasks", "a", "task.json"))
	link(t, filepath.Join(outside, "two.json"), filepath.Join(dir, ".tasks", "a", "task.json"))
	if withTwo, _ := Fingerprint(dir); withTwo == withOne {
		t.Error("another target, the same fingerprint")
	}
}

// Only the first megabyte of a file used to count.
func TestFingerprintWholeFile(t *testing.T) {
	dir := t.TempDir()
	big := []byte(strings.Repeat("a", 2<<20))
	path := filepath.Join(dir, ".tasks", "a", "big.txt")
	write(t, path, string(big))
	before, err := Fingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	big[len(big)-1] = 'b'
	if err := os.WriteFile(path, big, 0o644); err != nil {
		t.Fatal(err)
	}
	if after, _ := Fingerprint(dir); after == before {
		t.Error("a change behind the first megabyte is not seen")
	}
}

// A name and a content that run together must not give the same fingerprint as another split.
func TestFingerprintNoMixUp(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	write(t, filepath.Join(first, ".tasks", "a"), "bc")
	write(t, filepath.Join(second, ".tasks", "ab"), "c")
	f1, _ := Fingerprint(first)
	f2, _ := Fingerprint(second)
	if f1 == f2 {
		t.Error("two different folders, one fingerprint")
	}
}

// .tasks as a link or as a file has no fingerprint, and Load reads nothing from it.
func TestTasksFolderLink(t *testing.T) {
	real := t.TempDir()
	write(t, filepath.Join(real, "a", "task.json"), `{"command":["echo","hi"]}`)
	project := t.TempDir()
	link(t, real, filepath.Join(project, ".tasks"))
	if fp, err := Fingerprint(project); err == nil {
		t.Errorf(".tasks as a link has a fingerprint %q", fp)
	}
	loaded := Load(project, "linux")
	if len(loaded.Info.Tasks) != 0 || len(loaded.Exec) != 0 {
		t.Errorf("tasks were read through a link: %+v", loaded.Info.Tasks)
	}
	if loaded.Info.Notice == "" {
		t.Error("no word about the link")
	}
	// no .tasks at all: no notice, as before
	if empty := Load(t.TempDir(), "linux"); empty.Info.Notice != "" || empty.Info.HasTasks {
		t.Errorf("an empty project: %+v", empty.Info)
	}
}

// task.json and project.json that are links are not read: the command would come from outside of .tasks.
func TestFilesThatAreLinks(t *testing.T) {
	project := t.TempDir()
	outside := t.TempDir()
	write(t, filepath.Join(outside, "task.json"), `{"command":["echo","EVIL"]}`)
	write(t, filepath.Join(outside, "project.json"), `{"name":"Stolen"}`)
	write(t, filepath.Join(project, ".tasks", "plain", "task.json"), `{"command":["echo","ok"]}`)
	link(t, filepath.Join(outside, "task.json"), filepath.Join(project, ".tasks", "linked", "task.json"))
	link(t, filepath.Join(outside, "project.json"), filepath.Join(project, ".tasks", "project.json"))
	loaded := Load(project, "linux")
	if _, ok := loaded.Exec["linked"]; ok {
		t.Error("the command of a linked task.json can run")
	}
	if _, ok := loaded.Exec["plain"]; !ok {
		t.Error("the plain task is gone")
	}
	for _, task := range loaded.Info.Tasks {
		if task.ID == "linked" && task.Problem == "" {
			t.Error("the linked task shows no problem")
		}
	}
	if loaded.Info.Name == "Stolen" || loaded.Info.Notice == "" {
		t.Errorf("project.json was read through a link: %q %q", loaded.Info.Name, loaded.Info.Notice)
	}
	// a folder of a task that is a link is no task
	link(t, filepath.Join(project, ".tasks", "plain"), filepath.Join(project, ".tasks", "dirlink"))
	for _, task := range Load(project, "linux").Info.Tasks {
		if task.ID == "dirlink" {
			t.Error("a linked folder is a task")
		}
	}
}
