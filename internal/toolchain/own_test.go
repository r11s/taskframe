package toolchain

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeProject(t *testing.T) string {
	t.Helper()
	project := t.TempDir()
	put := func(path, text string) {
		p := filepath.Join(project, ".tasks", filepath.FromSlash(path))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("project.json", `{"name":"P","groups":[{"name":"Mine","color":"#336699"},{"name":"Mine/Sub","collapsed":true},{"name":"Other"}]}`)
	put("one/task.json", `{"title":"One","group":"Mine/Sub","command":["echo","1"]}`)
	put("two/task.json", `{"title":"Two","group":"Other","command":["echo","2"],"okCodes":[1]}`)
	put("both/task.json", "{\"title\":\"Both\",\"steps\":[\"one\",\"two\"]}\r\n")
	put("script/task.json", `{"title":"Script","command":["sh","{task}/run.sh"]}`)
	put("script/run.sh", "echo")
	put("bad/task.json", `{"title":"Bad","command":"echo"}`)
	return project
}

func TestMakeFromAProject(t *testing.T) {
	project, own := makeProject(t), filepath.Join(t.TempDir(), "toolchains") // the folder does not exist yet
	res, err := Make(Builtin(), own, project, MakeInput{ID: "mine", Name: Texts{"en": " Mine ", "de": ""}, Description: Texts{"en": "d"}, Tasks: []string{"both"}}, "linux")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Tasks, ",") != "both,one,two" || len(res.Extra) != 0 {
		t.Fatalf("%+v", res)
	}
	tc, err := Open(Builtin(), own, "mine", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if tc.Source != SourceOwn || tc.Name["en"] != "Mine" || tc.Name["de"] != "" || tc.Version != 1 || len(tc.Items) != 3 {
		t.Fatalf("%+v", tc)
	}
	var groups []string
	for _, g := range tc.Groups {
		groups = append(groups, g.Name)
	}
	if strings.Join(groups, ",") != "Mine,Mine/Sub,Other" || !tc.Groups[1].Collapsed || tc.Groups[0].Color != "#336699" {
		t.Errorf("groups: %+v", tc.Groups)
	}
	data, _ := os.ReadFile(filepath.Join(own, "mine", "tasks", "both", "task.json"))
	if strings.Contains(string(data), "\r") || !strings.HasSuffix(string(data), "}\n") {
		t.Errorf("task.json: %q", data)
	}
	// nothing is left over
	if entries, _ := os.ReadDir(own); len(entries) != 1 {
		t.Errorf("leftovers: %v", entries)
	}
	// it can be added to another project, and the exit codes came along
	other := t.TempDir()
	if res, err := tc.Add(other, []string{"both"}); err != nil || len(res.Added) != 3 {
		t.Fatalf("add: %+v %v", res, err)
	}
	if text, _ := os.ReadFile(filepath.Join(other, ".tasks", "two", "task.json")); !strings.Contains(string(text), "okCodes") {
		t.Errorf("two: %s", text)
	}
}

func TestMakeRefuses(t *testing.T) {
	project, own := makeProject(t), t.TempDir()
	ok := MakeInput{ID: "mine", Name: Texts{"en": "Mine"}, Tasks: []string{"one"}}
	with := func(f func(*MakeInput)) MakeInput { in := ok; f(&in); return in }
	cases := map[string]MakeInput{
		"exists (built in)": with(func(in *MakeInput) { in.ID = "git" }),
		"bad id":            with(func(in *MakeInput) { in.ID = "../x" }),
		"no english name":   with(func(in *MakeInput) { in.Name = Texts{"de": "Meine"} }),
		"long name":         with(func(in *MakeInput) { in.Name = Texts{"en": strings.Repeat("x", 81)} }),
		"two lines":         with(func(in *MakeInput) { in.Description = Texts{"en": "a\nb"} }),
		"no tasks":          with(func(in *MakeInput) { in.Tasks = nil }),
		"missing task":      with(func(in *MakeInput) { in.Tasks = []string{"nope"} }),
		"task with problem": with(func(in *MakeInput) { in.Tasks = []string{"bad"} }),
	}
	for name, in := range cases {
		if _, err := Make(Builtin(), own, project, in, "linux"); err == nil {
			t.Errorf("%s: made", name)
		}
	}
	if entries, _ := os.ReadDir(own); len(entries) != 0 {
		t.Errorf("a refused toolchain left %v", entries)
	}
	if _, err := Make(Builtin(), "", project, ok, "linux"); err == nil {
		t.Error("made without a folder")
	}
	if _, err := Make(Builtin(), own, project, ok, "linux"); err != nil {
		t.Fatal(err)
	}
	if _, err := Make(Builtin(), own, project, ok, "linux"); err == nil || err.Error() != "exists" {
		t.Errorf("a second time: %v", err)
	}
}

func TestMakeSaysWhenFilesStayBehind(t *testing.T) {
	project, own := makeProject(t), t.TempDir()
	res, err := Make(Builtin(), own, project, MakeInput{ID: "s", Name: Texts{"en": "S"}, Tasks: []string{"script", "one"}}, "linux")
	if err != nil || strings.Join(res.Extra, ",") != "script" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestRenameAndDeleteOwn(t *testing.T) {
	project, own := makeProject(t), t.TempDir()
	if _, err := Make(Builtin(), own, project, MakeInput{ID: "mine", Name: Texts{"en": "Mine"}, Tasks: []string{"one"}}, "linux"); err != nil {
		t.Fatal(err)
	}
	if err := Rename(own, "mine", Texts{"en": "New", "de": "Neu"}, Texts{"de": "Beschreibung"}); err != nil {
		t.Fatal(err)
	}
	tc, err := Open(Builtin(), own, "mine", "linux")
	if err != nil || tc.Name["de"] != "Neu" || tc.Name["en"] != "New" || tc.Description["de"] != "Beschreibung" || len(tc.Items) != 1 || tc.Version != 1 {
		t.Fatalf("%+v %v", tc, err)
	}
	if err := Rename(own, "mine", Texts{"de": "nur deutsch"}, nil); err == nil {
		t.Error("renamed without English")
	}
	if tc, _ := Open(Builtin(), own, "mine", "linux"); tc.Name["en"] != "New" {
		t.Error("a refused rename changed the file")
	}
	for _, id := range []string{"git", "nope", "../mine", ""} {
		if Rename(own, id, Texts{"en": "x"}, nil) == nil || Delete(own, id) == nil {
			t.Errorf("%q: renamed or deleted", id)
		}
	}
	if _, err := Open(Builtin(), "", "git", "linux"); err != nil {
		t.Fatal(err)
	}
	if err := Delete(own, "mine"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(own, "mine")); err == nil {
		t.Error("still there")
	}
	if Delete("", "mine") == nil {
		t.Error("deleted with no folder")
	}
}
