package proc

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

const (
	maxReadBytes = 64 * 1024
	readTimeout  = 5 * time.Second
)

// limited is a buffer that keeps the first maxReadBytes and drops the rest, so a program that writes without end
// can not fill the memory.
type limited struct{ buf bytes.Buffer }

func (l *limited) Write(p []byte) (int, error) {
	if room := maxReadBytes - l.buf.Len(); room > 0 {
		if len(p) < room {
			room = len(p)
		}
		l.buf.Write(p[:room])
	}
	return len(p), nil
}

// Output runs words in dir and gives what it wrote to stdout (the first 64 KB). It ends after 5 seconds. extraEnv
// are "NAME=value" words added to the environment. For the little reads that TaskFrame does itself, not for tasks.
func Output(dir string, words []string, extraEnv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, words[0], words[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	Prepare(cmd)
	var out limited
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("%s: took longer than %d s", words[0], int(readTimeout.Seconds()))
		}
		return "", fmt.Errorf("%s: %v", words[0], err)
	}
	return out.buf.String(), nil
}
