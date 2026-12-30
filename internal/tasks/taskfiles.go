// taskfiles.go: the only place where the program writes a task into the folder .tasks of a project. Everything that
// changes tasks (adding a toolchain, the editor) goes through here, so the rules are in one place:
//   - only inside <project>/.tasks, only below a task id that is a plain name (no "..", no separators);
//   - a file is written whole under a temporary name and then renamed, so nobody sees half a file;
//   - a new task never overwrites an existing one (CreateTask refuses);
//   - the files are written with LF line ends, as .gitattributes of a project usually wants.
// Every change can be undone by the caller (the functions give back what is needed).

package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrExists is the error of CreateTask when the task is there already.
var ErrExists = errors.New("the task exists already")

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// ValidID tells whether id may be the folder name of a new task.
func ValidID(id string) bool { return idPattern.MatchString(id) }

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

// ReplaceTask writes a new task.json for a task that exists (the old file is replaced whole, never half).
func ReplaceTask(project, id string, data []byte) error {
	if !ValidID(id) {
		return fmt.Errorf("%q is not a good name for a task", id)
	}
	if len(data) > maxFileSize || !json.Valid(data) {
		return fmt.Errorf("task.json of %s is too large or not valid JSON", id)
	}
	root, _, err := tasksDir(project, false)
	if err != nil {
		return err
	}
	dir := filepath.Join(root, id)
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", dir)
	}
	return writeAtomic(dir, "task.json", normalizeText(data))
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

// DeleteTask deletes the folder of a task, if there is nothing else in it than task.json.
func DeleteTask(project, id string) error {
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
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("%s is not a plain folder", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var others []string
	for _, e := range entries {
		if e.Name() != "task.json" {
			others = append(others, e.Name())
		}
	}
	if len(others) > 0 {
		return &NotEmptyError{Names: others}
	}
	if err := os.Remove(filepath.Join(dir, "task.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Remove(dir)
}

// NotEmptyError is the error of DeleteTask when the folder of the task holds more than task.json: the program
// deletes nothing that it did not write.
type NotEmptyError struct{ Names []string }

func (e *NotEmptyError) Error() string {
	return "the folder of the task holds other files: " + strings.Join(e.Names, ", ")
}

// AsNotEmpty tells whether err is a NotEmptyError and gives it.
func AsNotEmpty(err error) (*NotEmptyError, bool) {
	var ne *NotEmptyError
	if errors.As(err, &ne) {
		return ne, true
	}
	return nil, false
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

// TasksUsing gives the ids of the flows of the project that have the task as a step.
func TasksUsing(project, id, goos string) []string {
	out := []string{}
	for _, t := range Load(project, goos).Info.Tasks {
		for _, step := range t.Steps {
			if step == id {
				out = append(out, t.ID)
				break
			}
		}
	}
	return out
}
