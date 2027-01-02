// trust.go: a task runs commands, and a project folder can come from anywhere (a download, a clone). So the
// first run of the tasks of a project, and every run after .tasks changed, needs the answer "yes" of the user.
// The fingerprint tells whether .tasks is as it was: it covers every file in it completely, and the name and the target
// of every link, not the files that a script calls from outside (build scripts of the project). A link is never
// followed: Load does not read through links either, so what a link points at can change nothing that runs.

package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Fingerprint is a hash of the names and contents of all files in .tasks, and of the names and targets of the links.
// A folder without .tasks has none ("", error); so has a project where .tasks is a link or a file, not a folder.
func Fingerprint(project string) (string, error) {
	root := filepath.Join(project, Folder)
	if err := plainFolder(root); err != nil {
		return "", err
	}
	var names []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			names = append(names, path)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(names)
	sum := sha256.New()
	for _, path := range names {
		rel, _ := filepath.Rel(root, path)
		kind, digest, err := entryDigest(path)
		if err != nil {
			return "", err
		}
		sum.Write([]byte(filepath.ToSlash(rel)))
		sum.Write([]byte{0, kind})
		sum.Write(digest)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// entryDigest tells what a file of .tasks is and a hash of what makes it: 'F' a plain file (all of its content), 'L' a
// link (its target as written, the file behind it is not read), 'O' anything else (a pipe, a device: not opened).
func entryDigest(path string) (kind byte, digest []byte, err error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, nil, err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return 0, nil, err
		}
		sum := sha256.Sum256([]byte(target))
		return 'L', sum[:], nil
	case info.Mode().IsRegular():
		file, err := os.Open(path)
		if err != nil {
			return 0, nil, err
		}
		defer file.Close()
		sum := sha256.New()
		if _, err := io.Copy(sum, file); err != nil {
			return 0, nil, err
		}
		return 'F', sum.Sum(nil), nil
	}
	return 'O', nil, nil
}
