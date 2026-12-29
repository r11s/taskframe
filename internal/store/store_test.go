package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMemory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "home")
	m := New(dir)
	if len(m.Recent()) != 0 {
		t.Error("empty at the start")
	}
	for i := 0; i < maxRecent+5; i++ {
		m.AddRecent(filepath.Join("p", string(rune('a'+i))))
	}
	list := m.Recent()
	if len(list) != maxRecent || list[0] != filepath.Join("p", string(rune('a'+maxRecent+4))) {
		t.Errorf("recent: %v", list)
	}
	m.AddRecent(filepath.Join("p", "d"))
	if list = m.Recent(); list[0] != filepath.Join("p", "d") || len(list) != maxRecent {
		t.Errorf("a project that is listed comes to the front, once: %v", list)
	}

	if m.Trusted("/x", "abc") || m.Known("/x") {
		t.Error("nothing is trusted at the start")
	}
	if err := m.Trust("/x", "abc"); err != nil {
		t.Fatal(err)
	}
	if !m.Trusted("/x", "abc") || m.Trusted("/x", "abd") || m.Trusted("/x", "") || !m.Known("/x") || m.Known("/y") {
		t.Error("trust")
	}
	// another memory object on the same folder: it is on the disk
	if !(New(dir)).Trusted("/x", "abc") {
		t.Error("trust is not on the disk")
	}
	if info, err := os.Stat(filepath.Join(dir, "trusted.json")); err != nil || info.Mode().Perm()&0o077 != 0 && filepath.Separator == '/' {
		t.Errorf("trusted.json: %v %v", info, err)
	}
	// a damaged file is an empty one
	os.WriteFile(filepath.Join(dir, "trusted.json"), []byte("{ nope"), 0o600)
	if m.Trusted("/x", "abc") {
		t.Error("a damaged file trusts nothing")
	}
	// no folder: nothing is kept, nothing fails
	none := New("")
	none.AddRecent("a")
	if none.Trust("a", "b") != nil || none.Trusted("a", "b") {
		t.Error("without a folder")
	}
}
