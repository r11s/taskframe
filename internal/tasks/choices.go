package tasks

import (
	"strings"
	"unicode"
)

const (
	maxChoices     = 200
	maxChoiceBytes = 200
)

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

func HasDynamicChoices(fields []Field) bool {
	for _, f := range fields {
		if len(f.OptionsFrom) > 0 {
			return true
		}
	}
	return false
}

// Reader runs a command of the project and gives what it wrote. It is made by the controller, which decides whether
// the project may run commands at all; this package starts no program itself.
type Reader func(words []string) (string, error)

// ResolveChoices fills Options of the fields that have "optionsFrom" (a copy; the task keeps its fields), with the
// output of read.
func ResolveChoices(fields []Field, read Reader) ([]Field, Bad) {
	out := make([]Field, len(fields))
	copy(out, fields)
	for i, f := range out {
		if len(f.OptionsFrom) == 0 {
			continue
		}
		text, err := read(f.OptionsFrom)
		if err != nil {
			return nil, Bad{Err: "choicesFailed", Detail: f.shown() + ": " + err.Error()}
		}
		out[i].Options = parseChoices(text)
		if !contains(out[i].Options, out[i].Default) {
			out[i].Default = ""
			if len(out[i].Options) > 0 {
				out[i].Default = out[i].Options[0]
			}
		}
	}
	return out, Bad{}
}
