package app

import (
	"os"
	"path/filepath"
	"testing"

	"taskframe/internal/store"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func storeKey(path string) string { return store.SameKey(path) }

// Run starts one task, as a sequence of one (the window only knows RunMany).
func (s *Service) Run(project, id string, values map[string]string) RunResult {
	return s.RunMany(project, []string{id}, map[string]map[string]string{id: values})
}
