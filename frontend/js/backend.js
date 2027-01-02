// backend.js: the only file that knows Wails. All calls to the Go program and all events from it go
// through here (the Go side is cmd/taskframe/service.go and internal/app).

import { Call, Events } from "/wails/runtime.js";

const service = "main.TaskService.";

// The version for the start view.
export function version() {
  return Call.ByName(`${service}Version`);
}
// The project at path: { path, name, color, groups, tasks, hasTasks, notice, err, detail }.
export function project(path) {
  return Call.ByName(`${service}Project`, path);
}
// The recent projects: [{ path, name, color }].
export function recent() {
  return Call.ByName(`${service}Recent`);
}
// How the tasks and flows of the project ended the last time, by id: { kind ("done", "failed", "cancelled", "startFailed"),
// code, ms, at }. Go keeps it between two starts of the program (not the output).
export function lastRuns(path) {
  return Call.ByName(`${service}LastRuns`, path);
}
// How often the person started each task or flow of the project, and when the last time was: [{ task, count, last }].
// Go keeps it for good (not the output).
export function usage(path) {
  return Call.ByName(`${service}Usage`, path);
}
// This window shows the project (path "" for the start view): Go sets the title of the window.
export function attach(path, name) {
  return Call.ByName(`${service}Attach`, path, name);
}
// Shows a project in a window: { err, detail, navigate, focused, path }. navigate: this window shows it itself.
export function openProject(path) {
  return Call.ByName(`${service}OpenProject`, path);
}
// Lets the person choose a folder; the answer is the same ({ cancelled: true } if none).
export function chooseProject() {
  return Call.ByName(`${service}ChooseProject`);
}
// Starts the tasks one after the other (one task is a sequence of one): ids in this order, values: { id: { field: text } }.
// The answer: { err, detail, run, command, task } (task: the task an error is about). err "untrusted" (detail "new" or
// "changed"): ask, then trust and run again; "fieldRequired" and "badValue" (detail: the field). The window learns the
// rest from the events (below).
export function runMany(path, ids, values) {
  return Call.ByName(`${service}RunMany`, path, ids, values);
}
// Stops the task that runs in the project, and the ones that would follow.
export function cancel(path) {
  return Call.ByName(`${service}Cancel`, path);
}
// The person allowed the tasks of the project as they are now: { err, detail }.
export function trust(path) {
  return Call.ByName(`${service}Trust`, path);
}
// The values of the variables that the default of a text field may use ({date}, {time}, {datetime}, {branch},
// {git.count}, {git.files}): { name: text }.
export function variables(path) {
  return Call.ByName(`${service}Variables`, path);
}
// The list of choices that a command makes for a field ("optionsFrom"): { err, detail, options, default }.
// err "untrusted": the project is not allowed to run commands yet.
export function choices(path, id, field) {
  return Call.ByName(`${service}Choices`, path, id, field);
}
// Writes .tasks/hello/task.json: { err } ("exists" if it is there).
export function createExample(path) {
  return Call.ByName(`${service}CreateExample`, path);
}

// The toolchains: [{ id, source ("builtin" or "own"), name: { de, en }, description, version, count, problem }].
export function toolchains() {
  return Call.ByName(`${service}Toolchains`);
}
// What adding the toolchain to the project would do: { err, detail, name, plan }. Nothing is written.
export function toolchainPlan(path, id) {
  return Call.ByName(`${service}ToolchainPlan`, path, id);
}
// Adds the tasks (and what their flows need) to the project: { err, detail, result: { added, same, skipped, groups } }.
// A task that the project has already is never changed.
export function addToolchain(path, id, ids) {
  return Call.ByName(`${service}AddToolchain`, path, id, ids);
}

// Makes an own toolchain from tasks of the project (and the tasks that their flows run):
// { err ("exists", "noOwnFolder", "failed"), detail, id, tasks, extra }. extra: tasks whose folder has more than task.json.
export function makeToolchain(path, id, nameDe, nameEn, descDe, descEn, ids) {
  return Call.ByName(`${service}MakeToolchain`, path, id, nameDe, nameEn, descDe, descEn, ids);
}
// The name and the description of an own toolchain as they are in its file: { err, name, description } (both { de, en }).
export function toolchainTexts(id) {
  return Call.ByName(`${service}ToolchainTexts`, id);
}
// Changes the name and the description of an own toolchain: { err, detail }.
export function renameToolchain(id, nameDe, nameEn, descDe, descEn) {
  return Call.ByName(`${service}RenameToolchain`, id, nameDe, nameEn, descDe, descEn);
}
// Deletes an own toolchain (projects keep the tasks they got from it): { err, detail }.
export function deleteToolchain(id) {
  return Call.ByName(`${service}DeleteToolchain`, id);
}

// The text of task.json of a task as it is written: { err, detail, text }.
export function taskSource(path, id) {
  return Call.ByName(`${service}TaskSource`, path, id);
}
// Looks at the text of a task.json without writing: { err, detail, check: { valid, problem, detail, warn, breaks,
// command (as text for this system), text (the file as it would be written) } }. isNew: a task that does not exist yet.
export function checkTask(path, id, text, isNew) {
  return Call.ByName(`${service}CheckTask`, path, id, text, isNew);
}
// Writes the task (a new one, or the changed text of an old one): { err, detail }. err "invalid", "breaksFlow"
// (detail: the flows), "exists", "badId", "busy", "noTask" or "failed".
export function saveTask(path, id, text, isNew) {
  return Call.ByName(`${service}SaveTask`, path, id, text, isNew);
}
// Deletes a task: { err, detail }. err "usedByFlow" (detail: the flows) or "notEmpty" (detail: the other files).
export function deleteTask(path, id) {
  return Call.ByName(`${service}DeleteTask`, path, id);
}

// A step has started: { project, run, task, index, total } (index from 1). All windows get the events; the project says whose it is.
export function onStarted(handler) {
  return Events.On("task:started", function passData(event) { return handler(event.data); });
}
// A piece of output of a task: { project, run, task, text }.
export function onOutput(handler) {
  return Events.On("task:output", function passData(event) { return handler(event.data); });
}
// A task ended: { project, run, task, code, cancelled, ms, status } (status: how it ended, { kind, code, ms, at }).
export function onDone(handler) {
  return Events.On("task:done", function passData(event) { return handler(event.data); });
}
// The sequence is over: { project, total, ran, stopped ("" or failed, cancelled, blocked, untrusted, busy, startFailed), task, detail, code, ms, status }.
export function onSeqDone(handler) {
  return Events.On("seq:done", function passData(event) { return handler(event.data); });
}
