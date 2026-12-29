// backend.js: the only file that knows Wails. All calls to the Go program and all events from it go
// through here (the Go side is service.go, runner.go and windows.go).

import { Call, Events } from "/wails/runtime.js";

const service = "main.TaskService.";

// The version for the start view.
export const version = () => Call.ByName(service + "Version");
// The project at path: { path, name, color, groups, tasks, hasTasks, notice, err, detail }.
export const project = path => Call.ByName(service + "Project", path);
// The recent projects: [{ path, name, color }].
export const recent = () => Call.ByName(service + "Recent");
// This window shows the project (path "" for the start view): Go sets the title of the window.
export const attach = (path, name) => Call.ByName(service + "Attach", path, name);
// Shows a project in a window: { err, detail, navigate, focused, path }. navigate: this window shows it itself.
export const openProject = path => Call.ByName(service + "OpenProject", path);
// Lets the person choose a folder; the answer is the same ({ cancelled: true } if none).
export const chooseProject = () => Call.ByName(service + "ChooseProject");
// Starts a task: { err, detail, run, command }. values: what the person put into the fields (name -> text).
// err "untrusted" (detail "new" or "changed"): ask, then trust and run again; "fieldRequired" and "badValue" (detail: the field).
export const run = (path, id, values) => Call.ByName(service + "Run", path, id, values);
// Stops the task that runs in the project.
export const cancel = path => Call.ByName(service + "Cancel", path);
// The person allowed the tasks of the project as they are now: { err, detail }.
export const trust = path => Call.ByName(service + "Trust", path);
// Writes .tasks/hello/task.json: { err } ("exists" if it is there).
export const createExample = path => Call.ByName(service + "CreateExample", path);

// A piece of output of a task: { project, run, text }. All windows get it; the project says whose it is.
export const onOutput = fn => Events.On("task:output", event => fn(event.data));
// A task ended: { project, run, code, cancelled, ms }.
export const onDone = fn => Events.On("task:done", event => fn(event.data));
