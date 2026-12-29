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
