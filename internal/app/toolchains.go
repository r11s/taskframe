// toolchains.go: the toolchains for the window: the list, what adding one would do, and adding it. The files of
// a toolchain are copied into .tasks of the project (internal/toolchain); here only the permission is looked after:
// a project that was allowed before stays allowed after the program itself wrote into .tasks (what the person adds
// with a toolchain is what the person asked for), a project that was not allowed stays as it was, and a change
// made by someone else is not covered: its fingerprint does not match, so the question comes again.

package app

import (
	"path/filepath"

	"taskframe/internal/tasks"
	"taskframe/internal/toolchain"
)

// ownToolchains is the folder of the toolchains of the person ("" when the program keeps nothing on disk).
func (s *Service) ownToolchains() string {
	if s.mem == nil || s.mem.Dir() == "" {
		return ""
	}
	return filepath.Join(s.mem.Dir(), "toolchains")
}

// Toolchains is the list of the toolchains: those of the program, then the own ones.
func (s *Service) Toolchains() []toolchain.Summary {
	return toolchain.List(toolchain.Builtin(), s.ownToolchains(), thisSystem)
}

// PlanResult is the answer of ToolchainPlan.
type PlanResult struct {
	Err    string          `json:"err"`
	Detail string          `json:"detail"`
	Plan   toolchain.Plan  `json:"plan"`
	Name   toolchain.Texts `json:"name"`
}

// ToolchainPlan says what adding the toolchain to the project would do (nothing is written).
func (s *Service) ToolchainPlan(project, id string) PlanResult {
	tc, err := toolchain.Open(toolchain.Builtin(), s.ownToolchains(), id, thisSystem)
	if err != nil {
		return PlanResult{Err: "noToolchain", Detail: err.Error()}
	}
	plan, err := tc.Plan(project)
	if err != nil {
		return PlanResult{Err: "failed", Detail: err.Error()}
	}
	return PlanResult{Plan: plan, Name: tc.Name}
}

// AddResult is the answer of AddToolchain.
type AddResult struct {
	Err    string           `json:"err"`
	Detail string           `json:"detail"`
	Result toolchain.Result `json:"result"`
}

// AddToolchain copies the chosen tasks of the toolchain into the project (see toolchain.Add).
func (s *Service) AddToolchain(project, id string, ids []string) AddResult {
	abs, err := filepath.Abs(project)
	if err != nil {
		return AddResult{Err: "failed", Detail: err.Error()}
	}
	tc, err := toolchain.Open(toolchain.Builtin(), s.ownToolchains(), id, thisSystem)
	if err != nil {
		return AddResult{Err: "noToolchain", Detail: err.Error()}
	}
	before, ferr := tasks.Fingerprint(abs)
	wasTrusted := ferr == nil && s.mem.Trusted(abs, before)
	res, err := tc.Add(abs, ids)
	if err != nil {
		return AddResult{Err: "failed", Detail: err.Error()}
	}
	if wasTrusted && len(res.Added)+len(res.Groups) > 0 {
		if after, err := tasks.Fingerprint(abs); err == nil {
			_ = s.mem.Trust(abs, after)
		}
	}
	return AddResult{Result: res}
}
