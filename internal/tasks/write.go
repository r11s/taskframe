// write.go: the only place where the program writes into the folder .tasks of a project. Everything that changes
// tasks (adding a toolchain, later the editor) goes through here, so the rules are in one place:
//   - only inside <project>/.tasks, only below a task id that is a plain name (no "..", no separators);
//   - a file is written whole under a temporary name and then renamed, so nobody sees half a file;
//   - an existing task is never overwritten (CreateTask refuses), project.json is only extended;
//   - the files are written with LF line ends, as .gitattributes of a project usually wants.
// Every change can be undone by the caller (the functions give back what is needed).

package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
)

// ErrExists is the error of CreateTask when the task is there already.
var ErrExists = errors.New("the task exists already")

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// ValidID tells whether id may be the folder name of a new task.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// GroupDef is a group as project.json lists it. Color "" means: the program chooses one.
type GroupDef struct {
	Name      string `json:"name"`
	Color     string `json:"color,omitempty"`
	Collapsed bool   `json:"collapsed,omitempty"`
}

// normalizeText makes LF line ends and exactly one at the end.
func normalizeText(data []byte) []byte {
	data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	data = bytes.TrimRight(data, "\n")
	return append(data, '\n')
}

// tasksDir is the folder .tasks of the project; with create it is made when it is missing. A link in its place
// (or a file) is refused: the program writes only into a real folder.
func tasksDir(project string, create bool) (root string, made bool, err error) {
	abs, err := filepath.Abs(project)
	if err != nil {
		return "", false, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", false, err
	}
	if !st.IsDir() {
		return "", false, fmt.Errorf("%s is not a folder", abs)
	}
	root = filepath.Join(abs, Folder)
	info, err := os.Lstat(root)
	switch {
	case err == nil:
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", false, fmt.Errorf("%s is not a plain folder", root)
		}
	case os.IsNotExist(err) && create:
		if err := os.Mkdir(root, 0o755); err != nil {
			return "", false, err
		}
		made = true
	default:
		return "", false, err
	}
	return root, made, nil
}

// writeAtomic writes data to dir/name through a temporary file in the same folder.
func writeAtomic(dir, name string, data []byte) error {
	tmp, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmpName)
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Rename(tmpName, filepath.Join(dir, name)); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// CreateTask writes .tasks/<id>/task.json with data (valid JSON). It refuses with ErrExists when the folder of the
// task is there already, whatever is in it. made is true when .tasks was made by this call.
func CreateTask(project, id string, data []byte) (made bool, err error) {
	if !ValidID(id) {
		return false, fmt.Errorf("%q is not a good name for a task", id)
	}
	if len(data) > maxFileSize {
		return false, fmt.Errorf("task.json of %s is too large", id)
	}
	if !json.Valid(data) {
		return false, fmt.Errorf("task.json of %s is not valid JSON", id)
	}
	root, made, err := tasksDir(project, true)
	if err != nil {
		return false, err
	}
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0o755); err != nil {
		if os.IsExist(err) {
			return made, ErrExists
		}
		return made, err
	}
	if err := writeAtomic(dir, "task.json", normalizeText(data)); err != nil {
		_ = os.Remove(dir) // only when empty; the temporary file is gone already
		return made, err
	}
	return made, nil
}

// RemoveTask removes the folder of a task that CreateTask made (for an undo). It removes only the folder of this
// id inside .tasks, and only a plain folder.
func RemoveTask(project, id string) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a good name for a task", id)
	}
	root, _, err := tasksDir(project, false)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", dir)
	}
	return os.RemoveAll(dir)
}

// RemoveEmptyTasksDir removes .tasks when it is empty (the undo of a call that made it).
func RemoveEmptyTasksDir(project string) {
	if root, _, err := tasksDir(project, false); err == nil {
		_ = os.Remove(root) // fails when it is not empty: good
	}
}

// ReadTaskFile gives the task.json of a task, or nil when there is none.
func ReadTaskFile(project, id string) ([]byte, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("%q is not a good name for a task", id)
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return nil, err
	}
	data, err := readSmall(filepath.Join(abs, Folder, id, "task.json"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	return data, err
}

// TaskExists tells whether the folder of a task is there (with or without task.json).
func TaskExists(project, id string) bool {
	if !ValidID(id) {
		return false
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return false
	}
	_, err = os.Lstat(filepath.Join(abs, Folder, id))
	return err == nil
}

// SameJSON tells whether two task.json texts say the same, whatever their layout.
func SameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x) // maps are written with sorted keys: comparable
	jb, _ := json.Marshal(y)
	return bytes.Equal(ja, jb)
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
