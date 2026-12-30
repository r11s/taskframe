// rules.go: the rules that Load applies to what a task.json says: the exit codes that count as ok, the environment, and
// the steps of a flow.

package tasks

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

// maxOkCodes is how many exit codes a task may list.
const maxOkCodes = 10

// checkOkCodes tests the "okCodes" of a task.json: whole numbers from 1 to 255, each once. The second result is ""
// or what is wrong. 0 always counts as success, so it need not be listed (and is dropped when it is).
func checkOkCodes(in []int) ([]int, string) {
	out := []int{}
	if len(in) > maxOkCodes {
		return nil, fmt.Sprintf("more than %d exit codes in okCodes", maxOkCodes)
	}
	for _, code := range in {
		if code < 0 || code > 255 {
			return nil, fmt.Sprintf("okCodes: %d is not an exit code (0 to 255)", code)
		}
		if code == 0 || containsInt(out, code) {
			continue
		}
		out = append(out, code)
	}
	return out, ""
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// checkEnv tests the "env" of a task.json and makes the "NAME=value" words for the program (in the order of the
// names). The second result is "" or what is wrong. TASKFRAME_ names are TaskFrame's own.
func checkEnv(env map[string]string) ([]string, string) {
	if len(env) > 20 {
		return nil, "more than 20 entries in env"
	}
	names := make([]string, 0, len(env))
	for name, value := range env {
		if !envName.MatchString(name) || strings.HasPrefix(strings.ToUpper(name), "TASKFRAME_") {
			return nil, fmt.Sprintf("env: %q is not a name for the environment", name)
		}
		if len(value) > 1000 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			return nil, fmt.Sprintf("env: the value of %s is not valid", name)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	pairs := make([]string, len(names))
	for i, name := range names {
		pairs[i] = name + "=" + env[name]
	}
	return pairs, ""
}

const maxSteps = 20

// checkFlows looks at the steps of every flow: each must be an ordinary task that can run. A flow with a wrong step
// can not run ("badSteps"). A flow that has no condition of its own is locked while its first step is (the later
// steps are looked at when their turn comes).
func checkFlows(tasks []Task) {
	byID := make(map[string]*Task, len(tasks))
	for i := range tasks {
		byID[tasks[i].ID] = &tasks[i]
	}
	for i := range tasks {
		flow := &tasks[i]
		if len(flow.Steps) == 0 || flow.Problem != "" {
			continue
		}
		if detail := checkSteps(flow, byID); detail != "" {
			flow.Problem, flow.Detail = "badSteps", detail
			continue
		}
		if flow.Blocked == "" {
			first := byID[flow.Steps[0]]
			flow.Blocked, flow.BlockedPath = first.Blocked, first.BlockedPath
		}
	}
}

// checkSteps says what is wrong with the steps of a flow ("" if nothing).
func checkSteps(flow *Task, byID map[string]*Task) string {
	if len(flow.Steps) > maxSteps {
		return fmt.Sprintf("more than %d steps", maxSteps)
	}
	seen := map[string]bool{}
	for _, id := range flow.Steps {
		step := byID[id]
		switch {
		case id == flow.ID:
			return "a flow can not have itself as a step"
		case step == nil:
			return fmt.Sprintf("step %q: there is no such task", id)
		case len(step.Steps) > 0:
			return fmt.Sprintf("step %q is a flow itself (a flow does not run flows)", id)
		case step.Problem != "":
			return fmt.Sprintf("step %q can not run (%s)", id, step.Problem)
		case seen[id]:
			return fmt.Sprintf("step %q is there twice", id)
		}
		seen[id] = true
	}
	return ""
}

// secretInCommand says what is wrong when a secret field is used as {name} in the command ("" if nothing): then the
// value would be in the command line, where other programs can read it. The program reads the environment instead.
func secretInCommand(fields []Field, args []string) string {
	for _, f := range fields {
		if !f.Secret {
			continue
		}
		for _, a := range args {
			if strings.Contains(a, "{"+f.Name+"}") {
				return fmt.Sprintf("field %q is a secret: not in the command, the program reads %s", f.Name, SecretEnv(f.Name))
			}
		}
	}
	return ""
}
