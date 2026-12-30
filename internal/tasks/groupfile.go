// groupfile.go: the groups in project.json: adding the ones that a toolchain brings (project.json is only extended,
// never rewritten), and reading the names that are listed there.

package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// GroupDef is a group as project.json lists it. Color "" means: the program chooses one.
type GroupDef struct {
	Name      string `json:"name"`
	Color     string `json:"color,omitempty"`
	Collapsed bool   `json:"collapsed,omitempty"`
}

// pair is one entry of the top level of project.json, in the order of the file.
type pair struct {
	key string
	raw json.RawMessage
}

// readPairs reads a JSON object as a list of key and raw value, keeping the order.
func readPairs(data []byte) ([]pair, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("project.json is not an object")
	}
	var out []pair
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := kt.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		out = append(out, pair{key, raw})
	}
	if _, err := dec.Token(); err != nil { // the closing brace
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("project.json has more than one value")
	}
	return out, nil
}

// AddGroups adds the groups to project.json (the file is made when there is none), except those with a name that
// is listed already: existing groups are never changed. added names the groups that were new. undo puts the file
// back as it was (also when nothing was added, then it does nothing).
func AddGroups(project string, groups []GroupDef) (added []string, undo func() error, err error) {
	undo = func() error { return nil }
	if len(groups) == 0 {
		return nil, undo, nil
	}
	root, _, err := tasksDir(project, true)
	if err != nil {
		return nil, undo, err
	}
	path := filepath.Join(root, "project.json")
	original, rerr := os.ReadFile(path)
	if rerr != nil && !os.IsNotExist(rerr) {
		return nil, undo, rerr
	}
	exists := rerr == nil
	var pairs []pair
	if exists {
		if len(original) > maxFileSize {
			return nil, undo, errors.New("project.json is too large")
		}
		if pairs, err = readPairs(original); err != nil {
			return nil, undo, fmt.Errorf("project.json: %w", err)
		}
	}
	// the list of groups in the file
	at := -1
	var list []json.RawMessage
	for i, p := range pairs {
		if p.key == "groups" {
			at = i
			if err := json.Unmarshal(p.raw, &list); err != nil {
				return nil, undo, fmt.Errorf("project.json: groups: %w", err)
			}
		}
	}
	have := map[string]bool{}
	for _, raw := range list {
		var g struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(raw, &g) == nil {
			have[normalizeGroup(g.Name)] = true
		}
	}
	for _, g := range groups {
		name := normalizeGroup(g.Name)
		if name == "" || have[name] {
			continue
		}
		g.Name = name
		raw, err := json.Marshal(g)
		if err != nil {
			return nil, undo, err
		}
		list = append(list, raw)
		have[name] = true
		added = append(added, name)
	}
	if len(added) == 0 {
		return nil, undo, nil
	}
	rawList, err := json.Marshal(list)
	if err != nil {
		return nil, undo, err
	}
	if at >= 0 {
		pairs[at].raw = rawList
	} else {
		pairs = append(pairs, pair{"groups", rawList})
	}
	var compact bytes.Buffer
	compact.WriteByte('{')
	for i, p := range pairs {
		if i > 0 {
			compact.WriteByte(',')
		}
		key, _ := json.Marshal(p.key)
		compact.Write(key)
		compact.WriteByte(':')
		compact.Write(p.raw)
	}
	compact.WriteByte('}')
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, compact.Bytes(), "", "  "); err != nil {
		return nil, undo, err
	}
	pretty.WriteByte('\n')
	if err := writeAtomic(root, "project.json", pretty.Bytes()); err != nil {
		return nil, undo, err
	}
	undo = func() error {
		if !exists {
			return os.Remove(path)
		}
		return writeAtomic(root, "project.json", original)
	}
	return added, undo, nil
}

// ListedGroups gives the names of the groups that project.json lists (not those that only tasks name).
func ListedGroups(project string) []string {
	abs, err := filepath.Abs(project)
	if err != nil {
		return nil
	}
	data, err := readSmall(filepath.Join(abs, Folder, "project.json"))
	if err != nil {
		return nil
	}
	var pj projectFile
	if json.Unmarshal(data, &pj) != nil {
		return nil
	}
	var out []string
	for _, g := range pj.Groups {
		if name := normalizeGroup(g.Name); name != "" {
			out = append(out, name)
		}
	}
	return out
}
