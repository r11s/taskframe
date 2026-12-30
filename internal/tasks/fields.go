// fields.go: the input fields of a task (the "fields" in task.json): what the person types or chooses before the
// start, and how it is checked. The values go into the words of the command as {name}; the command is never run by a
// shell, so a value is always one word and can not start another program.

package tasks

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const (
	maxFields = 12
	maxValue  = 2000 // bytes of one value
)

var fieldName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// SecretEnv is the name of the environment variable that a secret field reaches the program in.
func SecretEnv(name string) string { return "TASKFRAME_SECRET_" + strings.ToUpper(name) }

// Bad says what is wrong with the values of the fields: Err is "" (nothing is wrong), "fieldRequired", "badValue" or
// "choicesFailed"; Detail is the name of the field (or why).
type Bad struct {
	Err    string
	Detail string
}

// Field is one input of a task. Type is "text" (one line) or "choice" (one of Options). For a text field,
// Pattern (if there is one) must match the whole value. A Secret field (a password, a token) is a text field whose
// value is never kept anywhere and never put into the command: the program reads it from the environment variable
// SecretEnv(Name).
type Field struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Type        string   `json:"type"`
	Default     string   `json:"default"`
	Placeholder string   `json:"placeholder"`
	Required    bool     `json:"required"`
	Options     []string `json:"options"`
	// OptionsFrom is a command (a list of words) that makes the options, one on each line: a choice with a list that
	// is not fixed, like the branches. It is run when the window shows the field and when the task starts.
	OptionsFrom []string `json:"optionsFrom"`
	Pattern     string   `json:"pattern"`
	Secret      bool     `json:"secret"`
	re          *regexp.Regexp
}

// shown is the name of a field for the person.
func (f Field) shown() string {
	if f.Label != "" {
		return f.Label
	}
	return f.Name
}

// checkFields tests the fields of a task.json and completes them (type, default). The second result is "" or
// what is wrong, for the window.
func checkFields(in []Field) ([]Field, string) {
	if len(in) > maxFields {
		return nil, fmt.Sprintf("more than %d fields", maxFields)
	}
	seen := map[string]bool{}
	secretNames := map[string]bool{}
	out := make([]Field, 0, len(in))
	for i, f := range in {
		if !fieldName.MatchString(f.Name) {
			return nil, fmt.Sprintf("field %d: the name must be letters, digits and _, and start with a letter", i+1)
		}
		if f.Name == "project" || f.Name == "task" {
			return nil, fmt.Sprintf("field %q: the name is taken by {%s}", f.Name, f.Name)
		}
		if seen[f.Name] {
			return nil, fmt.Sprintf("field %q is there twice", f.Name)
		}
		seen[f.Name] = true
		f.Label = strings.TrimSpace(f.Label)
		switch f.Type {
		case "", "text":
			f.Type = "text"
			f.Options = nil
			if f.Pattern != "" {
				re, err := regexp.Compile(`^(?:` + f.Pattern + `)$`)
				if err != nil {
					return nil, fmt.Sprintf("field %q: pattern: %v", f.Name, err)
				}
				f.re = re
			}
		case "choice":
			if len(f.OptionsFrom) > 0 {
				if len(f.Options) > 0 {
					return nil, fmt.Sprintf("field %q: options or optionsFrom, not both", f.Name)
				}
				if detail := checkOptionsFrom(f.OptionsFrom); detail != "" {
					return nil, fmt.Sprintf("field %q: %s", f.Name, detail)
				}
				f.Required, f.Placeholder, f.Pattern = false, "", ""
				break
			}
			if len(f.Options) == 0 {
				return nil, fmt.Sprintf("field %q: a choice needs options", f.Name)
			}
			have := map[string]bool{}
			for _, o := range f.Options {
				if o == "" || have[o] {
					return nil, fmt.Sprintf("field %q: options must be different and not empty", f.Name)
				}
				have[o] = true
			}
			if !have[f.Default] {
				f.Default = f.Options[0]
			}
			f.Required, f.Placeholder, f.Pattern = false, "", ""
		default:
			return nil, fmt.Sprintf("field %q: unknown type %q (text or choice)", f.Name, f.Type)
		}
		if f.Secret {
			if f.Type != "text" {
				return nil, fmt.Sprintf("field %q: a secret is a text field", f.Name)
			}
			if f.Default != "" {
				return nil, fmt.Sprintf("field %q: a secret has no default (it would be written into task.json)", f.Name)
			}
			if secretNames[SecretEnv(f.Name)] {
				return nil, fmt.Sprintf("field %q: another secret has the same variable %s", f.Name, SecretEnv(f.Name))
			}
			secretNames[SecretEnv(f.Name)] = true
		}
		if f.Type == "text" && f.Default != "" && !strings.Contains(f.Default, "{") { // {date} and so on come later
			if _, bad := CheckValues([]Field{f}, map[string]string{}); bad.Err != "" {
				return nil, fmt.Sprintf("field %q: the default does not fit", f.Name)
			}
		}
		out = append(out, f)
	}
	return out, ""
}

// CheckValues takes what the window sent for the fields. The first result is the value of each field (the default for
// one that was not sent); in the second, Err is "" or what is wrong ("fieldRequired", "badValue"; Detail: the field).
func CheckValues(fields []Field, given map[string]string) (map[string]string, Bad) {
	values := make(map[string]string, len(fields))
	for _, f := range fields {
		v, sent := given[f.Name]
		if !sent {
			v = f.Default
		}
		if f.Type == "text" && !f.Secret { // blanks may belong to a password
			v = strings.TrimSpace(v)
		}
		if len(v) > maxValue || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return nil, Bad{Err: "badValue", Detail: f.shown()}
		}
		switch {
		case f.Type == "choice":
			if !contains(f.Options, v) {
				return nil, Bad{Err: "badValue", Detail: f.shown()}
			}
		case v == "":
			if f.Required {
				return nil, Bad{Err: "fieldRequired", Detail: f.shown()}
			}
		case f.re != nil && !f.re.MatchString(v):
			return nil, Bad{Err: "badValue", Detail: f.shown()}
		}
		values[f.Name] = v
	}
	return values, Bad{}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// HasSecret says whether one of the fields is secret.
func HasSecret(fields []Field) bool {
	for _, f := range fields {
		if f.Secret {
			return true
		}
	}
	return false
}
