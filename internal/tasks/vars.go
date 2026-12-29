package tasks

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// maxNamedFiles is how many file names {git.files} lists before it says "+3".
const maxNamedFiles = 4

// Variables makes the values of the variables that the default of a text field may use: {date}, {time},
// {datetime}, {stardate}, {branch}, {git.count}, {git.files} ({projectname} is added by the service). git runs a Git command in the project and gives its output; it is nil
// when Git must not be asked (then only the date and the time are filled in).
func Variables(now time.Time, git func(args ...string) (string, error)) map[string]string {
	vars := map[string]string{
		"date":        now.Format("2006-01-02"),
		"time":        now.Format("15:04"),
		"datetime":    now.Format("2006-01-02 15:04"),
		"stardate":    fmt.Sprintf("%d.%03d", now.Year(), now.YearDay()),
		"branch":      "",
		"git.count":   "",
		"git.files":   "",
		"projectname": "",
	}
	if git == nil {
		return vars
	}
	// symbolic-ref also works before the first commit, and fails (so no name) on a detached HEAD
	if out, err := git("symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		vars["branch"] = strings.TrimSpace(out)
	}
	if out, err := git("status", "--porcelain=v1", "-z"); err == nil {
		files := changedFiles(out)
		vars["git.count"] = fmt.Sprint(len(files))
		vars["git.files"] = nameFiles(files)
	}
	return vars
}

// changedFiles reads the output of "git status --porcelain=v1 -z": entries "XY path", and for a rename or a copy
// the old name as an extra entry that is skipped. Folders that are new (a "/" at the end) count as one.
func changedFiles(out string) []string {
	var files []string
	parts := strings.Split(out, "\x00")
	for i := 0; i < len(parts); i++ {
		entry := parts[i]
		if len(entry) < 4 {
			continue
		}
		if entry[0] == 'R' || entry[0] == 'C' || entry[1] == 'R' || entry[1] == 'C' {
			i++ // the old name
		}
		files = append(files, entry[3:])
	}
	return files
}

// nameFiles is a short list of the names of files: "app.js, view.js +3". Only the last part of each path counts.
func nameFiles(files []string) string {
	var names []string
	for _, f := range files {
		name := filepath.Base(strings.TrimSuffix(filepath.ToSlash(f), "/"))
		if strings.HasSuffix(f, "/") {
			name += "/"
		}
		names = append(names, strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return '?'
			}
			return r
		}, name))
	}
	if len(names) <= maxNamedFiles {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s +%d", strings.Join(names[:maxNamedFiles], ", "), len(names)-maxNamedFiles)
}
