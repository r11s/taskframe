// Package toolchain is a set of ready-made tasks and flows for one tool (Git, Go, ...) that can be copied into the
// .tasks of a project. A toolchain is a folder in the same format as .tasks:
//
//	<id>/toolchain.json         name and description (de and en), version, the groups
//	<id>/tasks/<task>/task.json  the tasks, as in a project
//
// Some toolchains come with the program (the folder builtin, built in), the person's own are in a folder of the
// user (~/.taskframe/toolchains). After adding, the tasks are ordinary tasks of the project: the toolchain is only
// the template. Adding never overwrites a task that is in the project already.
package toolchain

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"taskframe/internal/tasks"
)

//go:embed all:builtin
var builtinFiles embed.FS

// Builtin is the folder of the toolchains that come with the program.
func Builtin() fs.FS {
	sub, err := fs.Sub(builtinFiles, "builtin")
	if err != nil {
		panic(err) // the folder is built in: cannot fail
	}
	return sub
}

const (
	// SourceBuiltin and SourceOwn say where a toolchain comes from.
	SourceBuiltin = "builtin"
	SourceOwn     = "own"

	maxFile = 256 << 10
)

// Texts is a text in the languages of the window ("de", "en").
type Texts map[string]string

// Item is one task or flow of a toolchain.
type Item struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Group       string   `json:"group"`
	Order       int      `json:"order"`
	Flow        bool     `json:"flow"`
	Steps       []string `json:"steps"`
	// Command is the command as text for this system ("" for a flow), so that the person sees what it will run.
	Command string `json:"command"`
	// Problem is "" when the task works on this system, else the code of tasks.Task.Problem.
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
	data    []byte // task.json as it is in the toolchain
}

// Toolchain is a toolchain, read and checked.
type Toolchain struct {
	ID          string
	Source      string
	Name        Texts
	Description Texts
	Version     int
	Groups      []tasks.GroupDef
	Items       []Item
	goos        string // the system the commands were checked for
}

// Summary is a line of the list of toolchains. Problem is "" or what is wrong (then the toolchain cannot be added).
type Summary struct {
	ID          string `json:"id"`
	Source      string `json:"source"`
	Name        Texts  `json:"name"`
	Description Texts  `json:"description"`
	Version     int    `json:"version"`
	Count       int    `json:"count"`
	Problem     string `json:"problem"`
}

type metaFile struct {
	Name        Texts            `json:"name"`
	Description Texts            `json:"description"`
	Version     int              `json:"version"`
	Groups      []tasks.GroupDef `json:"groups"`
}

func readFile(fsys fs.FS, name string) ([]byte, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFile {
		return nil, fmt.Errorf("%s is too large", name)
	}
	return data, nil
}

// Read reads the toolchain with the folder name id from fsys (the folder that holds the toolchains) and checks it
// with the rules of a project: every task must load, flows may name only tasks of the toolchain. goos is the
// system that the commands are checked for.
func Read(fsys fs.FS, id, source, goos string) (*Toolchain, error) {
	if !tasks.ValidID(id) {
		return nil, fmt.Errorf("%q is not a good name for a toolchain", id)
	}
	meta, err := readFile(fsys, path.Join(id, "toolchain.json"))
	if err != nil {
		return nil, fmt.Errorf("toolchain.json: %w", err)
	}
	var mf metaFile
	if err := json.Unmarshal(meta, &mf); err != nil {
		return nil, fmt.Errorf("toolchain.json: %w", err)
	}
	tc := &Toolchain{ID: id, Source: source, Name: mf.Name, Description: mf.Description, Version: mf.Version, Groups: mf.Groups, goos: goos}
	if tc.Name == nil || strings.TrimSpace(tc.Name["en"]) == "" {
		return nil, errors.New("toolchain.json: name.en is missing")
	}
	if tc.Version < 1 {
		return nil, errors.New("toolchain.json: version must be 1 or more")
	}
	for _, g := range tc.Groups {
		if strings.TrimSpace(g.Name) == "" {
			return nil, errors.New("toolchain.json: a group has no name")
		}
	}
	entries, err := fs.ReadDir(fsys, path.Join(id, "tasks"))
	if err != nil {
		return nil, fmt.Errorf("tasks: %w", err)
	}
	raw := map[string][]byte{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if !tasks.ValidID(e.Name()) {
			return nil, fmt.Errorf("%q is not a good name for a task", e.Name())
		}
		data, err := readFile(fsys, path.Join(id, "tasks", e.Name(), "task.json"))
		if err != nil {
			return nil, fmt.Errorf("task %s: %w", e.Name(), err)
		}
		if !json.Valid(data) {
			return nil, fmt.Errorf("task %s: not valid JSON", e.Name())
		}
		raw[e.Name()] = data
	}
	if len(raw) == 0 {
		return nil, errors.New("the toolchain has no tasks")
	}
	if len(raw) > tasks.MaxTasks {
		return nil, errors.New("the toolchain has too many tasks")
	}
	// check the tasks like a project: write them to a temporary folder and load it
	tmp, err := os.MkdirTemp("", "taskframe-toolchain-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	for tid, data := range raw {
		if _, err := tasks.CreateTask(tmp, tid, data); err != nil {
			return nil, fmt.Errorf("task %s: %w", tid, err)
		}
	}
	loaded := tasks.Load(tmp, goos)
	if loaded.Info.Err != "" {
		return nil, fmt.Errorf("check: %s %s", loaded.Info.Err, loaded.Info.Detail)
	}
	for _, t := range loaded.Info.Tasks {
		item := Item{
			ID: t.ID, Title: t.Title, Description: t.Description, Group: t.Group, Order: t.Order,
			Flow: len(t.Steps) > 0, Steps: t.Steps, Command: t.Command, Problem: t.Problem, Detail: t.Detail, data: raw[t.ID],
		}
		if item.Problem != "" && item.Problem != "noCommand" {
			return nil, fmt.Errorf("task %s: %s %s", t.ID, t.Problem, t.Detail)
		}
		tc.Items = append(tc.Items, item)
	}
	// a flow takes its steps from the toolchain, and from a step that works on this system
	byID := map[string]Item{}
	for _, it := range tc.Items {
		byID[it.ID] = it
	}
	for _, it := range tc.Items {
		for _, step := range it.Steps {
			if _, ok := byID[step]; !ok {
				return nil, fmt.Errorf("flow %s: step %s is not in the toolchain", it.ID, step)
			}
		}
	}
	return tc, nil
}

// List gives the toolchains: the built-in ones, then those in ownDir ("" for none). A toolchain that cannot be read
// is listed with its Problem. A folder name that a built-in toolchain has is not used again.
func List(builtin fs.FS, ownDir, goos string) []Summary {
	out := []Summary{}
	seen := map[string]bool{}
	add := func(fsys fs.FS, source string) {
		entries, err := fs.ReadDir(fsys, ".")
		if err != nil {
			return
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			id := e.Name()
			if seen[id] {
				out = append(out, Summary{ID: id, Source: source, Name: Texts{"en": id}, Problem: "a toolchain with this name exists already"})
				continue
			}
			seen[id] = true
			tc, err := Read(fsys, id, source, goos)
			if err != nil {
				out = append(out, Summary{ID: id, Source: source, Name: Texts{"en": id}, Problem: err.Error()})
				continue
			}
			out = append(out, Summary{ID: id, Source: source, Name: tc.Name, Description: tc.Description, Version: tc.Version, Count: len(tc.Items)})
		}
	}
	add(builtin, SourceBuiltin)
	if ownDir != "" {
		if st, err := os.Stat(ownDir); err == nil && st.IsDir() {
			add(os.DirFS(ownDir), SourceOwn)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source == SourceBuiltin
		}
		return strings.ToLower(out[i].Name["en"]) < strings.ToLower(out[j].Name["en"])
	})
	return out
}

// Open reads the toolchain with this id: a built-in one, else one of ownDir.
func Open(builtin fs.FS, ownDir, id, goos string) (*Toolchain, error) {
	if _, err := fs.Stat(builtin, id); err == nil {
		return Read(builtin, id, SourceBuiltin, goos)
	}
	if ownDir == "" {
		return nil, fmt.Errorf("no toolchain %q", id)
	}
	if !tasks.ValidID(id) {
		return nil, fmt.Errorf("no toolchain %q", id)
	}
	if _, err := os.Stat(filepath.Join(ownDir, id)); err != nil {
		return nil, fmt.Errorf("no toolchain %q", id)
	}
	return Read(os.DirFS(ownDir), id, SourceOwn, goos)
}
