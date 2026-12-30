package toolchain

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"taskframe/internal/tasks"
)

var systems = []string{"windows", "linux", "darwin"}

func TestBuiltinToolchains(t *testing.T) {
	for _, goos := range systems {
		list := List(Builtin(), "", goos)
		ids := map[string]Summary{}
		for _, s := range list {
			ids[s.ID] = s
			if s.Problem != "" {
				t.Errorf("%s (%s): %s", s.ID, goos, s.Problem)
			}
			if s.Count == 0 || s.Version < 1 || s.Name["de"] == "" || s.Name["en"] == "" || s.Description["de"] == "" || s.Description["en"] == "" {
				t.Errorf("%s: incomplete: %+v", s.ID, s)
			}
			if s.Source != SourceBuiltin {
				t.Errorf("%s: source %s", s.ID, s.Source)
			}
		}
		if _, ok := ids["git"]; !ok {
			t.Error("no git toolchain")
		}
		if _, ok := ids["go"]; !ok {
			t.Error("no go toolchain")
		}
	}
}

// the tasks of the built-in toolchains run programs, a shell only with fixed words, and work on every system
func TestBuiltinTasksAreSafe(t *testing.T) {
	shells := map[string]bool{"sh": true, "bash": true, "zsh": true, "cmd": true, "powershell": true, "pwsh": true}
	for _, goos := range systems {
		for _, s := range List(Builtin(), "", goos) {
			tc, err := Read(Builtin(), s.ID, SourceBuiltin, goos)
			if err != nil {
				t.Fatal(err)
			}
			tmp := t.TempDir()
			for _, it := range tc.Items {
				if it.Problem != "" {
					t.Errorf("%s/%s on %s: %s", s.ID, it.ID, goos, it.Problem)
				}
				if _, err := tasks.CreateTask(tmp, it.ID, it.data); err != nil {
					t.Fatal(err)
				}
			}
			loaded := tasks.Load(tmp, goos)
			for id, exec := range loaded.Exec {
				args := exec.Args
				// a shell is allowed only with fixed words (cmd /c type .gitignore), never with a value that a person types
				if shells[strings.ToLower(strings.TrimSuffix(args[0], ".exe"))] && strings.Contains(tasksText(loaded, id), "{") {
					t.Errorf("%s/%s starts a shell with a placeholder: %v", s.ID, id, args)
				}
				for _, a := range args {
					if strings.Contains(a, "{project}") {
						t.Errorf("%s/%s: the built-in tasks must not depend on files of a project: %v", s.ID, id, args)
					}
				}
			}
			for _, it := range tc.Items {
				if !it.Flow && it.Problem == "" && it.Command == "" {
					t.Errorf("%s/%s: no command text for the person", s.ID, it.ID)
				}
			}
			for _, group := range tc.Items {
				if group.Group == "" {
					t.Errorf("%s/%s has no group", s.ID, group.ID)
				}
			}
			// every group that a task uses is defined in toolchain.json
			defined := map[string]bool{}
			for _, g := range tc.Groups {
				defined[g.Name] = true
			}
			for _, it := range tc.Items {
				if !defined[it.Group] {
					t.Errorf("%s/%s: group %q is not in toolchain.json", s.ID, it.ID, it.Group)
				}
			}
		}
	}
}

func openGit(t *testing.T) *Toolchain {
	t.Helper()
	tc, err := Read(Builtin(), "git", SourceBuiltin, "windows")
	if err != nil {
		t.Fatal(err)
	}
	return tc
}

// every file under the project is below .tasks
func onlyTasks(t *testing.T, project string) {
	t.Helper()
	_ = filepath.Walk(project, func(path string, info os.FileInfo, err error) error {
		if err != nil || path == project || info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(project, path)
		if !strings.HasPrefix(filepath.ToSlash(rel), ".tasks/") {
			t.Errorf("a file outside .tasks: %s", rel)
		}
		if strings.HasSuffix(rel, ".tmp") {
			t.Errorf("a temporary file is left: %s", rel)
		}
		return nil
	})
}

func TestPlanOfAnEmptyProject(t *testing.T) {
	tc := openGit(t)
	dir := t.TempDir()
	plan, err := tc.Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != len(tc.Items) || plan.Room != tasks.MaxTasks {
		t.Fatalf("items %d room %d", len(plan.Items), plan.Room)
	}
	for _, pi := range plan.Items {
		if pi.Status != StatusNew {
			t.Errorf("%s: %s", pi.ID, pi.Status)
		}
		if pi.Flow && len(pi.Needs) == 0 {
			t.Errorf("flow %s needs nothing", pi.ID)
		}
	}
	sort.Strings(plan.NewGroups)
	if strings.Join(plan.NewGroups, ",") != "Git,Git/Branches,Git/Commit,Git/Settings,Git/Status" {
		t.Errorf("groups %v", plan.NewGroups)
	}
	if _, err := os.Stat(filepath.Join(dir, ".tasks")); err == nil {
		t.Fatal("a plan wrote something")
	}
}

func TestAddAFlow(t *testing.T) {
	tc := openGit(t)
	dir := t.TempDir()
	res, err := tc.Add(dir, []string{"git-save-push"})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(res.Added)
	if strings.Join(res.Added, ",") != "git-add,git-commit,git-push,git-save-push" {
		t.Fatalf("added %v", res.Added)
	}
	sort.Strings(res.Groups)
	if strings.Join(res.Groups, ",") != "Git,Git/Commit" {
		t.Fatalf("groups %v", res.Groups)
	}
	loaded := tasks.Load(dir, "windows")
	if len(loaded.Info.Tasks) != 4 {
		t.Fatalf("tasks %d", len(loaded.Info.Tasks))
	}
	for _, task := range loaded.Info.Tasks {
		if task.Problem != "" {
			t.Errorf("%s: %s %s", task.ID, task.Problem, task.Detail)
		}
	}
	onlyTasks(t, dir)
	// again: everything is there already
	res, err = tc.Add(dir, []string{"git-save-push"})
	if err != nil || len(res.Added) != 0 || len(res.Same) != 4 || len(res.Groups) != 0 {
		t.Fatalf("second time: %+v %v", res, err)
	}
	// the plan now says "same"
	plan, _ := tc.Plan(dir)
	same := 0
	for _, pi := range plan.Items {
		if pi.Status == StatusSame {
			same++
		}
	}
	if same != 4 {
		t.Fatalf("same %d", same)
	}
	for _, g := range plan.NewGroups {
		if g == "Git" || g == "Git/Commit" {
			t.Errorf("group %s would be added again", g)
		}
	}
}

func TestAddKeepsOwnVersions(t *testing.T) {
	tc := openGit(t)
	dir := t.TempDir()
	own := `{"title":"My add","group":"Mine","command":["git","add","-A"]}`
	if _, err := tasks.CreateTask(dir, "git-add", []byte(own)); err != nil {
		t.Fatal(err)
	}
	res, err := tc.Add(dir, []string{"git-save"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Skipped, ",") != "git-add" || strings.Join(res.Added, ",") != "git-commit,git-save" {
		t.Fatalf("%+v", res)
	}
	got, _ := tasks.ReadTaskFile(dir, "git-add")
	if string(got) != own+"\n" {
		t.Fatalf("the own task was changed: %s", got)
	}
	// the flow works with the own task
	for _, task := range tasks.Load(dir, "windows").Info.Tasks {
		if task.Problem != "" {
			t.Errorf("%s: %s %s", task.ID, task.Problem, task.Detail)
		}
	}
}

func TestAddUndoesWhenTheProjectWouldBreak(t *testing.T) {
	root := t.TempDir()
	// a toolchain with a task "inner" and a flow "outer" that runs it
	for id, text := range map[string]string{
		"tools/tasks/inner/task.json": `{"title":"Inner","group":"T","command":["echo","x"]}`,
		"tools/tasks/outer/task.json": `{"title":"Outer","group":"T","steps":["inner"]}`,
		"tools/toolchain.json":        `{"name":{"en":"Tools"},"version":1,"groups":[{"name":"T","color":"#112233"}]}`,
	} {
		p := filepath.Join(root, filepath.FromSlash(id))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	tc, err := Read(os.DirFS(root), "tools", SourceOwn, "linux")
	if err != nil {
		t.Fatal(err)
	}
	// the project has an "inner" that is a flow itself: a flow in a flow is not allowed
	project := t.TempDir()
	for id, text := range map[string]string{
		"x":     `{"title":"X","command":["echo","x"]}`,
		"inner": `{"title":"Own inner","steps":["x"]}`,
	} {
		if _, err := tasks.CreateTask(project, id, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := tasks.Fingerprint(project)
	res, err := tc.Add(project, []string{"outer"})
	if err == nil {
		t.Fatalf("this must fail: %+v", res)
	}
	if len(res.Added) != 0 {
		t.Fatalf("added %v", res.Added)
	}
	if after, _ := tasks.Fingerprint(project); after != before {
		t.Fatal(".tasks is not as it was")
	}
	if tasks.TaskExists(project, "outer") {
		t.Fatal("outer is left")
	}
}

func TestAddRefuses(t *testing.T) {
	tc := openGit(t)
	dir := t.TempDir()
	if _, err := tc.Add(dir, nil); err == nil {
		t.Error("no ids")
	}
	if _, err := tc.Add(dir, []string{"nope"}); err == nil {
		t.Error("unknown id")
	}
	if _, err := tc.Add(filepath.Join(dir, "missing"), []string{"git-add"}); err == nil {
		t.Error("missing project")
	}
	if _, err := os.Stat(filepath.Join(dir, ".tasks")); err == nil {
		t.Error("something was written")
	}
}

func TestOwnToolchains(t *testing.T) {
	own := t.TempDir()
	write := func(path, text string) {
		p := filepath.Join(own, filepath.FromSlash(path))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("mine/toolchain.json", `{"name":{"en":"Mine","de":"Meine"},"version":2,"groups":[]}`)
	write("mine/tasks/hi/task.json", `{"title":"Hi","command":["echo","hi"]}`)
	write("broken/toolchain.json", `{"name":{"en":"Broken"},"version":1}`)
	write("broken/tasks/bad/task.json", `{"title":"Bad","command":"echo hi"}`)
	write("git/toolchain.json", `{"name":{"en":"Fake git"},"version":1}`)
	write("git/tasks/x/task.json", `{"command":["echo"]}`)
	write("noname/toolchain.json", `{"version":1}`)
	list := List(Builtin(), own, "linux")
	byKey := map[string]Summary{}
	for _, s := range list {
		byKey[s.Source+"/"+s.ID] = s
	}
	if s := byKey["own/mine"]; s.Problem != "" || s.Count != 1 || s.Version != 2 {
		t.Errorf("mine: %+v", s)
	}
	for _, key := range []string{"own/broken", "own/git", "own/noname"} {
		if byKey[key].Problem == "" {
			t.Errorf("%s: no problem reported", key)
		}
	}
	if byKey["builtin/git"].Problem != "" {
		t.Error("the built-in git was spoiled by an own one")
	}
	if list[0].Source != SourceBuiltin {
		t.Error("the built-in ones come first")
	}
	if _, err := Open(Builtin(), own, "mine", "linux"); err != nil {
		t.Error(err)
	}
	if tc, err := Open(Builtin(), own, "git", "linux"); err != nil || tc.Source != SourceBuiltin {
		t.Errorf("git: %v", err)
	}
	for _, id := range []string{"missing", "../x", ""} {
		if _, err := Open(Builtin(), own, id, "linux"); err == nil {
			t.Errorf("%q was opened", id)
		}
	}
}

// tasksText is the command of a task as the person sees it, before the placeholders are filled (for the check above).
func tasksText(loaded tasks.Loaded, id string) string {
	for _, t := range loaded.Info.Tasks {
		if t.ID == id {
			return t.Command
		}
	}
	return ""
}

func TestListIsNeverNil(t *testing.T) {
	empty := fstest.MapFS{}
	if list := List(empty, "", "linux"); list == nil || len(list) != 0 {
		t.Fatalf("%#v", list)
	}
}
