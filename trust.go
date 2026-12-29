// trust.go: a task runs commands, and a project folder can come from anywhere (a download, a clone). So the
// first run of the tasks of a project, and every run after .tasks changed, needs the answer "yes" of the user.
// The fingerprint tells whether .tasks is as it was: it covers every file in it, not the files that a script
// calls from outside (build scripts of the project).

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

const maxFingerprintFile = 1 << 20

// fingerprint is a hash of the names and contents of all files in .tasks. A folder without .tasks has none ("", error).
func fingerprint(project string) (string, error) {
	root := filepath.Join(project, tasksFolder)
	if _, err := os.Stat(root); err != nil {
		return "", err
	}
	var names []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			names = append(names, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	h := sha256.New()
	for _, path := range names {
		rel, _ := filepath.Rel(root, path)
		h.Write([]byte(filepath.ToSlash(rel)))
		h.Write([]byte{0})
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if len(data) > maxFingerprintFile {
			data = data[:maxFingerprintFile]
		}
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
