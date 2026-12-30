// service.go: the Wails service. The window calls its methods by name (frontend/js/backend.js: "main.TaskService.Run"
// and so on), so the type stays here in package main with this name. Every method hands the call on to internal/app,
// where the work is done. main_test.go checks that no method of app.Service is forgotten.

package main

import (
	"context"

	"taskframe/internal/app"
	"taskframe/internal/store"
	"taskframe/internal/tasks"
	"taskframe/internal/toolchain"
)

// TaskService is the service that Wails offers to the user interface.
type TaskService struct {
	svc *app.Service
}

func (t *TaskService) Version() string { return t.svc.Version() }

func (t *TaskService) Project(path string) tasks.ProjectInfo { return t.svc.Project(path) }

func (t *TaskService) Recent() []app.RecentEntry { return t.svc.Recent() }

func (t *TaskService) LastRuns(project string) map[string]store.Run { return t.svc.LastRuns(project) }

func (t *TaskService) Usage(project string) []store.Use { return t.svc.Usage(project) }

func (t *TaskService) Trust(project string) app.Result { return t.svc.Trust(project) }

func (t *TaskService) CreateExample(project string) app.Result { return t.svc.CreateExample(project) }

func (t *TaskService) Toolchains() []toolchain.Summary { return t.svc.Toolchains() }

func (t *TaskService) ToolchainPlan(project, id string) app.PlanResult {
	return t.svc.ToolchainPlan(project, id)
}

func (t *TaskService) AddToolchain(project, id string, ids []string) app.AddResult {
	return t.svc.AddToolchain(project, id, ids)
}

func (t *TaskService) MakeToolchain(project, id, nameDe, nameEn, descDe, descEn string, ids []string) app.MakeResult {
	return t.svc.MakeToolchain(project, id, nameDe, nameEn, descDe, descEn, ids)
}

func (t *TaskService) RenameToolchain(id, nameDe, nameEn, descDe, descEn string) app.ToolchainAnswer {
	return t.svc.RenameToolchain(id, nameDe, nameEn, descDe, descEn)
}

func (t *TaskService) DeleteToolchain(id string) app.ToolchainAnswer {
	return t.svc.DeleteToolchain(id)
}

func (t *TaskService) ToolchainTexts(id string) app.ToolchainTextsResult {
	return t.svc.ToolchainTexts(id)
}

func (t *TaskService) TaskSource(project, id string) app.SourceResult {
	return t.svc.TaskSource(project, id)
}

func (t *TaskService) CheckTask(project, id, text string, isNew bool) app.CheckResult {
	return t.svc.CheckTask(project, id, text, isNew)
}

func (t *TaskService) SaveTask(project, id, text string, isNew bool) app.Result {
	return t.svc.SaveTask(project, id, text, isNew)
}

func (t *TaskService) DeleteTask(project, id string) app.Result { return t.svc.DeleteTask(project, id) }

func (t *TaskService) Variables(project string) map[string]string { return t.svc.Variables(project) }

func (t *TaskService) Choices(project, id, field string) app.ChoicesResult {
	return t.svc.Choices(project, id, field)
}

func (t *TaskService) Run(project, id string, values map[string]string) app.RunResult {
	return t.svc.Run(project, id, values)
}

func (t *TaskService) RunMany(project string, ids []string, values map[string]map[string]string) app.RunResult {
	return t.svc.RunMany(project, ids, values)
}

func (t *TaskService) Cancel(project string) { t.svc.Cancel(project) }

func (t *TaskService) Attach(ctx context.Context, project, name string) {
	t.svc.Attach(ctx, project, name)
}

func (t *TaskService) OpenProject(ctx context.Context, path string) app.OpenResult {
	return t.svc.OpenProject(ctx, path)
}

func (t *TaskService) ChooseProject(ctx context.Context) app.OpenResult {
	return t.svc.ChooseProject(ctx)
}
