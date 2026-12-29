package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNameFiles(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"main.go"}, "main.go"},
		{[]string{"frontend/js/app.js", "README.md", "newdir/"}, "app.js, README.md, newdir/"},
		{[]string{"a", "b", "c", "d", "e", "f"}, "a, b, c, d +2"},
		{[]string{"we\x01ird"}, "we?ird"},
	}
	for _, c := range cases {
		if got := nameFiles(c.in); got != c.want {
			t.Errorf("nameFiles(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestChangedFiles(t *testing.T) {
	out := " M main.go\x00?? new dir/\x00R  new.txt\x00old.txt\x00A  added.go\x00 D gone.go\x00"
	got := strings.Join(changedFiles(out), "|")
	if want := "main.go|new dir/|new.txt|added.go|gone.go"; got != want {
		t.Errorf("changedFiles = %q, want %q", got, want)
	}
	if len(changedFiles("")) != 0 {
		t.Error("nothing changed")
	}
}

func TestProjectVariables(t *testing.T) {
	now := time.Date(2026, 12, 29, 14, 3, 7, 0, time.Local)
	plain := projectVariables(now, nil)
	if plain["date"] != "2026-12-29" || plain["time"] != "14:03" || plain["datetime"] != "2026-12-29 14:03" || plain["branch"] != "" || plain["git.files"] != "" {
		t.Errorf("without Git: %v", plain)
	}
	fake := func(args ...string) (string, error) {
		switch args[0] {
		case "symbolic-ref":
			return "main\n", nil
		case "status":
			return " M a.go\x00?? b.txt\x00", nil
		}
		return "", errors.New("unexpected")
	}
	v := projectVariables(now, fake)
	if v["branch"] != "main" || v["git.count"] != "2" || v["git.files"] != "a.go, b.txt" {
		t.Errorf("with Git: %v", v)
	}
	detached := projectVariables(now, func(args ...string) (string, error) {
		if args[0] == "symbolic-ref" {
			return "", errors.New("exit status 1") // a detached HEAD
		}
		return "", nil
	})
	if detached["branch"] != "" || detached["git.count"] != "0" || detached["git.files"] != "" {
		t.Errorf("detached head, nothing changed: %v", detached)
	}
	failing := projectVariables(now, func(args ...string) (string, error) { return "", errors.New("no repository") })
	if failing["branch"] != "" || failing["git.count"] != "" {
		t.Errorf("not a repository: %v", failing)
	}
}

func TestVariablesWithRealGit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	project := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", project, "-c", "user.email=a@b", "-c", "user.name=a"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-q", "-b", "work")
	write(t, filepath.Join(project, "one.txt"), "1")
	run("add", ".")
	run("commit", "-q", "-m", "one")
	write(t, filepath.Join(project, "one.txt"), "changed")
	write(t, filepath.Join(project, "sub", "two.txt"), "2")
	write(t, filepath.Join(project, ".tasks", "x", "task.json"), `{"command":["x"]}`)
	abs, _ := filepath.Abs(project)
	s := newTaskService(&memory{dir: filepath.Join(t.TempDir(), "mem")})
	if v := s.Variables(abs); v["branch"] != "" || v["git.count"] != "" || v["date"] == "" {
		t.Errorf("a project that was not allowed gets no values from Git: %v", v)
	}
	s.Trust(abs)
	v := s.Variables(abs)
	if v["branch"] != "work" || v["git.count"] != "3" || v["git.files"] != "one.txt, .tasks/, sub/" {
		t.Errorf("real Git: %v", v)
	}
}
