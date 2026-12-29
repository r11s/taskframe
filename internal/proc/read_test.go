package proc

import (
	"testing"
	"time"
)

func TestOutputErrors(t *testing.T) {
	started := time.Now()
	if _, err := Output(t.TempDir(), []string{"definitely-not-a-program-xyz"}); err == nil {
		t.Error("a program that does not exist is an error")
	}
	if time.Since(started) > 3*time.Second {
		t.Error("slow")
	}
}

func TestLimited(t *testing.T) {
	var l limited
	chunk := make([]byte, 40*1024)
	for i := 0; i < 5; i++ {
		if n, err := l.Write(chunk); n != len(chunk) || err != nil {
			t.Fatalf("a write always works: %d %v", n, err)
		}
	}
	if l.buf.Len() != maxReadBytes {
		t.Errorf("kept %d bytes, want %d", l.buf.Len(), maxReadBytes)
	}
}
