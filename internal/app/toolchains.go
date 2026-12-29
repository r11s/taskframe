// toolchains.go: the toolchains for the window: the list, what adding one would do, and adding it. The files of
// a toolchain are copied into .tasks of the project (internal/toolchain); here only the permission is looked after:
// a project that was allowed before stays allowed after the program itself wrote into .tasks (what the person adds
// with a toolchain is what the person asked for), a project that was not allowed stays as it was, and a change
// made by someone else is not covered: its fingerprint does not match, so the question comes again.

package app

import (
	"path/filepath"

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
	var res toolchain.Result
	err = s.keepTrust(abs, func() error {
		var err error
		res, err = tc.Add(abs, ids)
		return err
	})
	if err != nil {
		return AddResult{Err: "failed", Detail: err.Error()}
	}
	return AddResult{Result: res}
}

// MakeResult is the answer of MakeToolchain. Err is "" or "exists" (the name is taken), "noOwnFolder" or "failed"
// (Detail says why).
type MakeResult struct {
	Err    string   `json:"err"`
	Detail string   `json:"detail"`
	ID     string   `json:"id"`
	Tasks  []string `json:"tasks"`
	Extra  []string `json:"extra"`
}

// toolchainTexts makes the texts of a name or description from the two languages.
func toolchainTexts(de, en string) toolchain.Texts { return toolchain.Texts{"de": de, "en": en} }

// MakeToolchain makes an own toolchain from tasks of the project (and the tasks that its flows run).
func (s *Service) MakeToolchain(project, id, nameDe, nameEn, descDe, descEn string, ids []string) MakeResult {
	own := s.ownToolchains()
	if own == "" {
		return MakeResult{Err: "noOwnFolder", Tasks: []string{}, Extra: []string{}}
	}
	abs, err := filepath.Abs(project)
	if err != nil {
		return MakeResult{Err: "failed", Detail: err.Error(), Tasks: []string{}, Extra: []string{}}
	}
	res, err := toolchain.Make(toolchain.Builtin(), own, abs, toolchain.MakeInput{
		ID: id, Name: toolchainTexts(nameDe, nameEn), Description: toolchainTexts(descDe, descEn), Tasks: ids,
	}, thisSystem)
	if err != nil {
		if err.Error() == "exists" {
			return MakeResult{Err: "exists", Tasks: []string{}, Extra: []string{}}
		}
		return MakeResult{Err: "failed", Detail: err.Error(), Tasks: []string{}, Extra: []string{}}
	}
	return MakeResult{ID: res.ID, Tasks: res.Tasks, Extra: res.Extra}
}

// ToolchainAnswer is the answer of RenameToolchain and DeleteToolchain: Err is "" or "failed".
type ToolchainAnswer struct {
	Err    string `json:"err"`
	Detail string `json:"detail"`
}

// RenameToolchain changes the name and the description of an own toolchain.
func (s *Service) RenameToolchain(id, nameDe, nameEn, descDe, descEn string) ToolchainAnswer {
	if err := toolchain.Rename(s.ownToolchains(), id, toolchainTexts(nameDe, nameEn), toolchainTexts(descDe, descEn)); err != nil {
		return ToolchainAnswer{Err: "failed", Detail: err.Error()}
	}
	return ToolchainAnswer{}
}

// DeleteToolchain deletes an own toolchain. A built-in one can not be deleted.
func (s *Service) DeleteToolchain(id string) ToolchainAnswer {
	if err := toolchain.Delete(s.ownToolchains(), id); err != nil {
		return ToolchainAnswer{Err: "failed", Detail: err.Error()}
	}
	return ToolchainAnswer{}
}

// ToolchainTexts gives the texts of an own toolchain as they are in its file (for the form that changes them).
func (s *Service) ToolchainTexts(id string) ToolchainTextsResult {
	list := s.Toolchains()
	for _, tc := range list {
		if tc.ID == id && tc.Source == toolchain.SourceOwn {
			return ToolchainTextsResult{Name: tc.Name, Description: tc.Description}
		}
	}
	return ToolchainTextsResult{Err: "noToolchain"}
}

// ToolchainTextsResult is the answer of ToolchainTexts.
type ToolchainTextsResult struct {
	Err         string          `json:"err"`
	Name        toolchain.Texts `json:"name"`
	Description toolchain.Texts `json:"description"`
}
