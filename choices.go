// choices.go: lists of choices that a command makes ("optionsFrom" of a field, like the branches of a project), and
// the little commands that TaskFrame itself runs to read something (not tasks: nothing is shown or logged).

package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

const (
	maxChoices     = 200
	maxChoiceBytes = 200
	maxReadBytes   = 64 * 1024
	readTimeout    = 5 * time.Second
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

// readCommand runs words in dir and gives what it wrote to stdout. It ends after readTimeout.
func readCommand(dir string, words []string, extraEnv ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, words[0], words[1:]...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), extraEnv...)
	prepare(cmd)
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

// parseChoices makes the list of choices from the lines of an output: blank lines, lines with control characters and
// repeated lines are left out.
func parseChoices(output string) []string {
	var list []string
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || len(line) > maxChoiceBytes || seen[line] || strings.IndexFunc(line, unicode.IsControl) >= 0 {
			continue
		}
		seen[line] = true
		list = append(list, line)
		if len(list) == maxChoices {
			break
		}
	}
	return list
}

// checkOptionsFrom tests the "optionsFrom" of a field: a command as a list of words.
func checkOptionsFrom(words []string) string {
	if len(words) > 20 {
		return "optionsFrom: more than 20 words"
	}
	for _, w := range words {
		if strings.IndexFunc(w, unicode.IsControl) >= 0 || len(w) > 1000 {
			return "optionsFrom: a word is not valid"
		}
	}
	if strings.TrimSpace(words[0]) == "" {
		return "optionsFrom: the program is empty"
	}
	return ""
}

func hasDynamicChoices(fields []Field) bool {
	for _, f := range fields {
		if len(f.OptionsFrom) > 0 {
			return true
		}
	}
	return false
}

// resolveChoices fills Options of the fields that have "optionsFrom" (a copy; the task keeps its fields). The caller has
// made sure that the project is allowed to run commands.
func resolveChoices(project string, fields []Field) ([]Field, RunResult) {
	out := make([]Field, len(fields))
	copy(out, fields)
	for i, f := range out {
		if len(f.OptionsFrom) == 0 {
			continue
		}
		text, err := readCommand(project, f.OptionsFrom, "TASKFRAME_PROJECT="+project)
		if err != nil {
			return nil, RunResult{Err: "choicesFailed", Detail: f.shown() + ": " + err.Error()}
		}
		out[i].Options = parseChoices(text)
		if !contains(out[i].Options, out[i].Default) {
			out[i].Default = ""
			if len(out[i].Options) > 0 {
				out[i].Default = out[i].Options[0]
			}
		}
	}
	return out, RunResult{}
}

// ChoicesResult is the answer of Choices. Err is "" or "notFound", "noField", "untrusted" (Detail "new" or "changed"),
// "choicesFailed" (Detail says why).
type ChoicesResult struct {
	Err     string   `json:"err"`
	Detail  string   `json:"detail"`
	Options []string `json:"options"`
	Default string   `json:"default"`
}

// Choices makes the list of choices of a field with "optionsFrom". It runs the command of the task.json, so it only
// does that when the project is allowed (see Trust); until then the window shows the field without a list.
func (s *TaskService) Choices(project, id, field string) ChoicesResult {
	l := loadProject(project, thisSystem)
	if l.info.Err != "" {
		return ChoicesResult{Err: "notFound", Options: []string{}}
	}
	for _, task := range l.info.Tasks {
		if task.ID != id {
			continue
		}
		for _, f := range task.Fields {
			if f.Name != field || len(f.OptionsFrom) == 0 {
				continue
			}
			if status := s.trustStatus(l.info.Path); status != "" {
				return ChoicesResult{Err: "untrusted", Detail: status, Options: []string{}}
			}
			fields, bad := resolveChoices(l.info.Path, []Field{f})
			if bad.Err != "" {
				return ChoicesResult{Err: bad.Err, Detail: bad.Detail, Options: []string{}}
			}
			return ChoicesResult{Options: fields[0].Options, Default: fields[0].Default}
		}
	}
	return ChoicesResult{Err: "noField", Options: []string{}}
}
