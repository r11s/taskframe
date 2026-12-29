// backend.js: the only file that knows Wails. All calls to the Go program and all events from it go
// through here (the Go side is cmd/taskframe/service.go and internal/app).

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
// Starts the tasks one after the other: ids in this order, values: { id: { field: text } }. The answer is the one of
// run (with task: the task an error is about). The window learns the rest from the events (below).
export const runMany = (path, ids, values) => Call.ByName(service + "RunMany", path, ids, values);
// Stops the task that runs in the project, and the ones that would follow.
export const cancel = path => Call.ByName(service + "Cancel", path);
// The person allowed the tasks of the project as they are now: { err, detail }.
export const trust = path => Call.ByName(service + "Trust", path);
// The values of the variables that the default of a text field may use ({date}, {time}, {datetime}, {branch},
// {git.count}, {git.files}): { name: text }.
export const variables = path => Call.ByName(service + "Variables", path);
// The list of choices that a command makes for a field ("optionsFrom"): { err, detail, options, default }.
// err "untrusted": the project is not allowed to run commands yet.
export const choices = (path, id, field) => Call.ByName(service + "Choices", path, id, field);
// Writes .tasks/hello/task.json: { err } ("exists" if it is there).
export const createExample = path => Call.ByName(service + "CreateExample", path);

// A step has started: { project, run, task, index, total } (index from 1). All windows get the events; the project says whose it is.
export const onStarted = fn => Events.On("task:started", event => fn(event.data));
// A piece of output of a task: { project, run, task, text }.
export const onOutput = fn => Events.On("task:output", event => fn(event.data));
// A task ended: { project, run, task, code, cancelled, ms }.
export const onDone = fn => Events.On("task:done", event => fn(event.data));
// The sequence is over: { project, total, ran, stopped ("" or failed, cancelled, blocked, untrusted, busy, startFailed), task, detail }.
export const onSeqDone = fn => Events.On("seq:done", event => fn(event.data));
