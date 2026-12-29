// own.go: the person's own toolchains in ~/.taskframe/toolchains: making one from the tasks of a project, changing
// its name and description, and deleting it. The built-in toolchains are never touched.

package toolchain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"taskframe/internal/tasks"
)

const (
	maxName        = 80
	maxDescription = 400
)

// MakeInput is what the person says when a toolchain is made from a project: the folder name, the texts (English is
// needed, German is optional) and the tasks (a flow brings the tasks that it runs).
type MakeInput struct {
	ID          string
	Name        Texts
	Description Texts
	Tasks       []string
}

// MakeResult is the answer of Make. Extra lists the tasks whose folder has more than task.json: a toolchain keeps
// only task.json, so those files are not copied.
type MakeResult struct {
	ID    string   `json:"id"`
	Tasks []string `json:"tasks"`
	Extra []string `json:"extra"`
}

// cleanTexts trims the texts, drops empty ones and checks the length. English is needed for a name.
func cleanTexts(in Texts, limit int, needEnglish bool, what string) (Texts, error) {
	out := Texts{}
	for lang, text := range in {
		text = strings.TrimSpace(text)
		if lang != "de" && lang != "en" || text == "" {
			continue
		}
		if len([]rune(text)) > limit {
			return nil, fmt.Errorf("the %s is longer than %d characters", what, limit)
		}
		if strings.ContainsAny(text, "\r\n\x00") {
			return nil, fmt.Errorf("the %s must be one line", what)
		}
		out[lang] = text
	}
	if needEnglish && out["en"] == "" {
		return nil, fmt.Errorf("the %s needs an English text", what)
	}
	return out, nil
}

// Exists tells whether a toolchain with this id is built in or in ownDir.
func Exists(builtin fs.FS, ownDir, id string) bool {
	if _, err := fs.Stat(builtin, id); err == nil {
		return true
	}
	if ownDir == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(ownDir, id))
	return err == nil
}

// Make writes a new toolchain into ownDir from tasks of the project. It writes a temporary folder first, reads it
// back with the rules of Read, and only then puts it in its place: a toolchain that Add could not use is never made.
func Make(builtin fs.FS, ownDir, project string, in MakeInput, goos string) (MakeResult, error) {
	var res MakeResult
	if ownDir == "" {
		return res, errors.New("the program keeps nothing on this computer: no place for toolchains")
	}
	if !tasks.ValidID(in.ID) {
		return res, fmt.Errorf("%q is not a good name for a toolchain", in.ID)
	}
	if Exists(builtin, ownDir, in.ID) {
		return res, errors.New("exists")
	}
	name, err := cleanTexts(in.Name, maxName, true, "name")
	if err != nil {
		return res, err
	}
	desc, err := cleanTexts(in.Description, maxDescription, false, "description")
	if err != nil {
		return res, err
	}
	if len(in.Tasks) == 0 {
		return res, errors.New("no task was chosen")
	}
	loaded := tasks.Load(project, goos)
	if loaded.Info.Err != "" {
		return res, fmt.Errorf("%s %s", loaded.Info.Err, loaded.Info.Detail)
	}
	byID := map[string]tasks.Task{}
	for _, t := range loaded.Info.Tasks {
		byID[t.ID] = t
	}
	// the tasks, and the steps of the flows among them
	want := map[string]bool{}
	var visit func(id string) error
	visit = func(id string) error {
		if want[id] {
			return nil
		}
		task, ok := byID[id]
		if !ok {
			return fmt.Errorf("the project has no task %q", id)
		}
		if task.Problem != "" && task.Problem != "noCommand" {
			return fmt.Errorf("task %s has a problem (%s): a toolchain needs tasks that work", id, task.Problem)
		}
		want[id] = true
		for _, step := range task.Steps {
			if err := visit(step); err != nil {
				return err
			}
		}
		return nil
	}
	for _, id := range in.Tasks {
		if err := visit(id); err != nil {
			return res, err
		}
	}
	ids := make([]string, 0, len(want))
	for id := range want {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) > tasks.MaxTasks {
		return res, errors.New("too many tasks")
	}

	root, err := os.MkdirTemp(mustOwn(ownDir), ".make-")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(root)
	dir := filepath.Join(root, in.ID)
	var used []Item
	res = MakeResult{ID: in.ID, Tasks: ids, Extra: []string{}}
	for _, id := range ids {
		data, err := tasks.ReadTaskFile(project, id)
		if err != nil || data == nil {
			return MakeResult{}, fmt.Errorf("task %s: task.json can not be read", id)
		}
		used = append(used, Item{ID: id, Group: byID[id].Group})
		if err := os.MkdirAll(filepath.Join(dir, "tasks", id), 0o755); err != nil {
			return MakeResult{}, err
		}
		text := append(bytes.TrimRight(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), "\n"), '\n')
		if err := os.WriteFile(filepath.Join(dir, "tasks", id, "task.json"), text, 0o644); err != nil {
			return MakeResult{}, err
		}
		if entries, err := os.ReadDir(filepath.Join(project, tasks.Folder, id)); err == nil {
			for _, e := range entries {
				if e.Name() != "task.json" {
					res.Extra = append(res.Extra, id)
					break
				}
			}
		}
	}
	meta := metaFile{Name: name, Description: desc, Version: 1, Groups: groupsOf(loaded.Info.Groups, used)}
	if meta.Groups == nil {
		meta.Groups = []tasks.GroupDef{}
	}
	if err := writeMeta(filepath.Join(dir, "toolchain.json"), meta); err != nil {
		return MakeResult{}, err
	}
	if _, err := Read(os.DirFS(root), in.ID, SourceOwn, goos); err != nil {
		return MakeResult{}, fmt.Errorf("the toolchain would not work: %w", err)
	}
	if err := os.Rename(dir, filepath.Join(ownDir, in.ID)); err != nil {
		return MakeResult{}, err
	}
	return res, nil
}

// mustOwn makes sure ownDir is there and gives it back.
func mustOwn(ownDir string) string {
	_ = os.MkdirAll(ownDir, 0o755)
	return ownDir
}

func writeMeta(path string, meta metaFile) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// groupsOf is the groups of the project that the tasks use, and the group above each one.
func groupsOf(groups []tasks.Group, items []Item) []tasks.GroupDef {
	used := map[string]bool{}
	for _, it := range items {
		g := strings.TrimSpace(it.Group)
		if g == "" {
			continue
		}
		used[g] = true
		if i := strings.Index(g, "/"); i > 0 {
			used[g[:i]] = true
		}
	}
	var out []tasks.GroupDef
	for _, g := range groups {
		if used[g.Name] {
			out = append(out, tasks.GroupDef{Name: g.Name, Color: g.Color, Collapsed: g.Collapsed})
		}
	}
	return out
}

// ownFolder is the folder of an own toolchain, when there is one (not a link, a real folder).
func ownFolder(ownDir, id string) (string, error) {
	if ownDir == "" || !tasks.ValidID(id) {
		return "", fmt.Errorf("no toolchain %q", id)
	}
	dir := filepath.Join(ownDir, id)
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("no toolchain %q", id)
	}
	return dir, nil
}

// Rename changes the name and the description of an own toolchain; the tasks stay as they are.
func Rename(ownDir, id string, name, description Texts) error {
	dir, err := ownFolder(ownDir, id)
	if err != nil {
		return err
	}
	if name, err = cleanTexts(name, maxName, true, "name"); err != nil {
		return err
	}
	if description, err = cleanTexts(description, maxDescription, false, "description"); err != nil {
		return err
	}
	path := filepath.Join(dir, "toolchain.json")
	data, err := readFile(os.DirFS(dir), "toolchain.json")
	if err != nil {
		return err
	}
	var all map[string]json.RawMessage // keeps whatever else the file says
	if err := json.Unmarshal(data, &all); err != nil {
		return fmt.Errorf("toolchain.json: %w", err)
	}
	all["name"], _ = json.Marshal(name)
	if len(description) > 0 {
		all["description"], _ = json.Marshal(description)
	} else {
		delete(all, "description")
	}
	out, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// Delete removes an own toolchain (its folder). Projects that got tasks from it keep them.
func Delete(ownDir, id string) error {
	dir, err := ownFolder(ownDir, id)
	if err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
