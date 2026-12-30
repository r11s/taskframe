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
// How the tasks and flows of the project ended the last time, by id: { kind ("done", "failed", "cancelled", "startFailed"),
// code, ms, at }. Go keeps it between two starts of the program (not the output).
export const lastRuns = path => Call.ByName(service + "LastRuns", path);
// How often the person started each task or flow of the project, and when the last time was: [{ task, count, last }].
// Go keeps it for good (not the output).
export const usage = path => Call.ByName(service + "Usage", path);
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

// The toolchains: [{ id, source ("builtin" or "own"), name: { de, en }, description, version, count, problem }].
export const toolchains = () => Call.ByName(service + "Toolchains");
// What adding the toolchain to the project would do: { err, detail, name, plan }. Nothing is written.
export const toolchainPlan = (path, id) => Call.ByName(service + "ToolchainPlan", path, id);
// Adds the tasks (and what their flows need) to the project: { err, detail, result: { added, same, skipped, groups } }.
// A task that the project has already is never changed.
export const addToolchain = (path, id, ids) => Call.ByName(service + "AddToolchain", path, id, ids);

// Makes an own toolchain from tasks of the project (and the tasks that their flows run):
// { err ("exists", "noOwnFolder", "failed"), detail, id, tasks, extra }. extra: tasks whose folder has more than task.json.
export const makeToolchain = (path, id, nameDe, nameEn, descDe, descEn, ids) =>
  Call.ByName(service + "MakeToolchain", path, id, nameDe, nameEn, descDe, descEn, ids);
// The name and the description of an own toolchain as they are in its file: { err, name, description } (both { de, en }).
export const toolchainTexts = id => Call.ByName(service + "ToolchainTexts", id);
// Changes the name and the description of an own toolchain: { err, detail }.
export const renameToolchain = (id, nameDe, nameEn, descDe, descEn) => Call.ByName(service + "RenameToolchain", id, nameDe, nameEn, descDe, descEn);
// Deletes an own toolchain (projects keep the tasks they got from it): { err, detail }.
export const deleteToolchain = id => Call.ByName(service + "DeleteToolchain", id);

// The text of task.json of a task as it is written: { err, detail, text }.
export const taskSource = (path, id) => Call.ByName(service + "TaskSource", path, id);
// Looks at the text of a task.json without writing: { err, detail, check: { valid, problem, detail, warn, breaks,
// command (as text for this system), text (the file as it would be written) } }. isNew: a task that does not exist yet.
export const checkTask = (path, id, text, isNew) => Call.ByName(service + "CheckTask", path, id, text, isNew);
// Writes the task (a new one, or the changed text of an old one): { err, detail }. err "invalid", "breaksFlow"
// (detail: the flows), "exists", "badId", "busy", "noTask" or "failed".
export const saveTask = (path, id, text, isNew) => Call.ByName(service + "SaveTask", path, id, text, isNew);
// Deletes a task: { err, detail }. err "usedByFlow" (detail: the flows) or "notEmpty" (detail: the other files).
export const deleteTask = (path, id) => Call.ByName(service + "DeleteTask", path, id);

// A step has started: { project, run, task, index, total } (index from 1). All windows get the events; the project says whose it is.
export const onStarted = fn => Events.On("task:started", event => fn(event.data));
// A piece of output of a task: { project, run, task, text }.
export const onOutput = fn => Events.On("task:output", event => fn(event.data));
// A task ended: { project, run, task, code, cancelled, ms }.
export const onDone = fn => Events.On("task:done", event => fn(event.data));
// The sequence is over: { project, total, ran, stopped ("" or failed, cancelled, blocked, untrusted, busy, startFailed), task, detail }.
export const onSeqDone = fn => Events.On("seq:done", event => fn(event.data));
