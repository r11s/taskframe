package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"taskframe/internal/store"
	"taskframe/internal/tasks"
)

func newToolchainService(t *testing.T) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	return New(Config{Memory: store.New(home), Version: "test"}), home
}

func TestToolchainList(t *testing.T) {
	s, home := newToolchainService(t)
	write(t, filepath.Join(home, "toolchains", "mine", "toolchain.json"), `{"name":{"en":"Mine"},"version":1}`)
	write(t, filepath.Join(home, "toolchains", "mine", "tasks", "hi", "task.json"), `{"title":"Hi","command":["echo","hi"]}`)
	list := s.Toolchains()
	got := map[string]string{}
	for _, tc := range list {
		got[tc.ID] = tc.Source
		if tc.Problem != "" {
			t.Errorf("%s: %s", tc.ID, tc.Problem)
		}
	}
	if got["git"] != "builtin" || got["go"] != "builtin" || got["mine"] != "own" {
		t.Fatalf("%v", got)
	}
	// a program that keeps nothing on disk has no own toolchains
	if n := len(New(Config{Memory: store.New("")}).Toolchains()); n != 2 {
		t.Fatalf("%d toolchains", n)
	}
}

func TestToolchainPlanAndAdd(t *testing.T) {
	s, _ := newToolchainService(t)
	project := t.TempDir()
	plan := s.ToolchainPlan(project, "go")
	if plan.Err != "" || len(plan.Plan.Items) == 0 || plan.Name["de"] != "Go" {
		t.Fatalf("%+v", plan)
	}
	if _, err := os.Stat(filepath.Join(project, ".tasks")); err == nil {
		t.Fatal("the plan wrote something")
	}
	if r := s.ToolchainPlan(project, "nope"); r.Err != "noToolchain" {
		t.Fatalf("%+v", r)
	}
	if r := s.AddToolchain(project, "nope", []string{"x"}); r.Err != "noToolchain" {
		t.Fatalf("%+v", r)
	}
	if r := s.AddToolchain(project, "go", []string{"missing"}); r.Err != "failed" {
		t.Fatalf("%+v", r)
	}
	r := s.AddToolchain(project, "go", []string{"go-check"})
	if r.Err != "" || len(r.Result.Added) != 3 {
		t.Fatalf("%+v", r)
	}
}

// A project that was allowed stays allowed after the program wrote into .tasks; one that was not allowed stays
// unknown; a change that someone else made is not covered.
func TestToolchainKeepsTrust(t *testing.T) {
	s, _ := newToolchainService(t)
	allowed := t.TempDir()
	write(t, filepath.Join(allowed, ".tasks", "own", "task.json"), `{"title":"Own","command":["echo","own"]}`)
	if r := s.Trust(allowed); r.Err != "" {
		t.Fatal(r)
	}
	fp, _ := tasks.Fingerprint(allowed)
	if !s.mem.Trusted(allowed, fp) {
		t.Fatal("not trusted")
	}
	if r := s.AddToolchain(allowed, "go", []string{"go-vet"}); r.Err != "" {
		t.Fatal(r)
	}
	fp, _ = tasks.Fingerprint(allowed)
	if !s.mem.Trusted(allowed, fp) {
		t.Fatal("the project asks again after the toolchain was added")
	}
	// someone else changes a task: asks again, also after the next addition by the program
	write(t, filepath.Join(allowed, ".tasks", "own", "task.json"), `{"title":"Own","command":["echo","changed"]}`)
	if r := s.AddToolchain(allowed, "go", []string{"go-test"}); r.Err != "" {
		t.Fatal(r)
	}
	fp, _ = tasks.Fingerprint(allowed)
	if s.mem.Trusted(allowed, fp) {
		t.Fatal("a change by someone else was allowed with the toolchain")
	}

	// a project that was never allowed
	fresh := t.TempDir()
	if r := s.AddToolchain(fresh, "git", []string{"git-status"}); r.Err != "" {
		t.Fatal(r)
	}
	fp, _ = tasks.Fingerprint(fresh)
	if s.mem.Trusted(fresh, fp) || s.mem.Known(fresh) {
		t.Fatal("a new project became trusted by adding a toolchain")
	}
	// and the tasks are there
	names := []string{}
	entries, _ := os.ReadDir(filepath.Join(fresh, ".tasks"))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if !strings.Contains(strings.Join(names, " "), "git-status") {
		t.Fatalf("%v", names)
	}
}

func TestMakeRenameDeleteToolchain(t *testing.T) {
	s, home := newToolchainService(t)
	project := t.TempDir()
	write(t, filepath.Join(project, ".tasks", "hi", "task.json"), `{"title":"Hi","command":["echo","hi"]}`)
	if r := s.MakeToolchain(project, "mine", "Meine", "Mine", "", "", []string{"hi"}); r.Err != "" || r.ID != "mine" || len(r.Tasks) != 1 {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(home, "toolchains", "mine", "tasks", "hi", "task.json")); err != nil {
		t.Fatal(err)
	}
	if r := s.MakeToolchain(project, "mine", "", "Mine", "", "", []string{"hi"}); r.Err != "exists" {
		t.Errorf("twice: %+v", r)
	}
	if r := s.MakeToolchain(project, "git", "", "Git", "", "", []string{"hi"}); r.Err != "exists" {
		t.Errorf("built in: %+v", r)
	}
	if r := s.MakeToolchain(project, "x", "", "", "", "", []string{"hi"}); r.Err != "failed" {
		t.Errorf("no name: %+v", r)
	}
	if r := s.MakeToolchain(project, "x", "", "X", "", "", []string{"nope"}); r.Err != "failed" {
		t.Errorf("no task: %+v", r)
	}
	if r := New(Config{Memory: store.New("")}).MakeToolchain(project, "x", "", "X", "", "", []string{"hi"}); r.Err != "noOwnFolder" {
		t.Errorf("no folder: %+v", r)
	}
	if r := s.ToolchainTexts("mine"); r.Err != "" || r.Name["de"] != "Meine" {
		t.Errorf("texts: %+v", r)
	}
	if r := s.ToolchainTexts("git"); r.Err != "noToolchain" {
		t.Errorf("texts of a built-in one: %+v", r)
	}
	if r := s.RenameToolchain("mine", "Neu", "New", "d", "e"); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.ToolchainTexts("mine"); r.Name["en"] != "New" || r.Description["en"] != "e" {
		t.Errorf("after rename: %+v", r)
	}
	if r := s.RenameToolchain("git", "", "x", "", ""); r.Err != "failed" {
		t.Errorf("rename built in: %+v", r)
	}
	if r := s.DeleteToolchain("git"); r.Err != "failed" {
		t.Errorf("delete built in: %+v", r)
	}
	// the project keeps what it got from the toolchain
	if r := s.AddToolchain(project, "mine", []string{"hi"}); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if r := s.DeleteToolchain("mine"); r.Err != "" {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Stat(filepath.Join(project, ".tasks", "hi", "task.json")); err != nil {
		t.Error("the project lost its task")
	}
	for _, tc := range s.Toolchains() {
		if tc.ID == "mine" {
			t.Error("still listed")
		}
	}
}
