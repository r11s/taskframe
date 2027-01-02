// state.js: what the window knows: the project of the window, the task that is selected, what runs, the output and
// the inputs of each task. Other files read and change it; only they draw (render.js) and talk to Go (data.js, run.js).

import { defaultValues, findById } from "./model.js";
import { createOutputBuffer } from "./output.js";

export const state = {
  path: "",          // the project of this window ("" for the start view)
  info: null,        // what Go says about it (backend.project)
  infoKey: "",       // the same as text, to see whether a new reading changed anything
  groups: [],        // the tasks by group, as the list shows them
  selected: "",      // the id of the task whose form is shown
  busy: false,       // a task or a flow runs in this project
  running: "",       // the id of the task that runs now (one at a time)
  runFlow: "",       // the id of the flow that was started ("" when one task was)
  runValues: {},     // what was typed for the tasks of the run, by task id
  seqIndex: 0,       // the step that runs, and how many there are
  seqTotal: 0,
  cancelling: false,
  edit: null,        // the task in the editor (see openEditor), or null
  startedAt: 0,
  usage: [],         // how often the person started each task (backend.usage): the favorites come from it
  listView: "",      // "fav", "all" or "" (not chosen yet: the favorites if there are any)
  tasks: new Map(),  // id -> { out, live (output buffers), status, values (the inputs), shown (the command as it ran), restored (the status is
  // from an earlier start of the program: there is no output) }
  vars: {},          // the values of the variables for the defaults ({date} ...)
  choices: {},       // the lists that commands made: choiceKey -> { options, default, err }
  open: new Map(),   // group name -> open? (what the person chose, else project.json "collapsed")
  savedOpen: null,   // what the person chose, { name: true|false }; read from the storage with the first load
  fieldsKey: "",     // which task and fields the inputs on the page are for
  flowKey: "",       // the same for the steps of the selected flow
  ticker: 0,
  repaint: 0,
};

export function taskState(id) {
  if (!state.tasks.has(id)) state.tasks.set(id, { out: createOutputBuffer(), live: null, status: null, values: null, shown: "", started: 0, restored: false });
  return state.tasks.get(id);
}

export function choiceKey(id, name) {
  return `${id}\u0000${name}`;
}

// The fields of a task as the window shows them: a choice with a list made by a command gets the list it has now.
export function fieldsOf(task) {
  const fields = [];
  for (const field of task.fields ?? []) {
    if (!field.optionsFrom?.length) {
      fields.push(field);
      continue;
    }
    const choice = state.choices[choiceKey(task.id, field.name)];
    fields.push({ ...field, options: choice?.options ?? [], default: choice?.default ?? "", choicesNote: choice ? (choice.err || "none") : "" });
  }
  return fields;
}

// The inputs of a task: what the person typed, completed with the defaults of fields that have none yet. Defaults may
// have variables ({date}, {git.files}); taskData.defaults remembers what a default was when it was filled in, so the window
// can tell an input that nobody touched (it gets the newer value) from one that was typed.
export function valuesOf(task) {
  const taskData = taskState(task.id);
  taskData.values ??= {};
  taskData.defaults ??= {};
  for (const [name, value] of Object.entries(defaultValues(fieldsOf(task), state.vars))) {
    if (!(name in taskData.values)) {
      taskData.values[name] = value; // the same object, the inputs write into it
      taskData.defaults[name] = value;
    }
  }
  return taskData.values;
}

export function taskById(id) {
  return findById(state.info?.tasks ?? [], id) ?? null;
}
export function titleOf(id) {
  return taskById(id)?.title ?? id;
}
export function stepsOf(task) {
  return task.steps ?? [];
}
export function isFlow(task) {
  return stepsOf(task).length > 0;
}
// The tasks that a start of this task runs: its steps for a flow, else itself.
export function planOf(task) {
  if (!isFlow(task)) return [task];
  const plan = [];
  for (const id of stepsOf(task)) {
    const step = taskById(id);
    if (step) plan.push(step);
  }
  return plan;
}

export function selectedTask() {
  return taskById(state.selected);
}
function storageKey() {
  return `taskframe.selected.${state.path}`;
}
export function remember() { try { localStorage.setItem(storageKey(), state.selected); } catch { /* storage may be refused */ } }
function openKey() {
  return `taskframe.open.${state.path}`;
}
export function saveOpen() { try { localStorage.setItem(openKey(), JSON.stringify(state.savedOpen)); } catch { /* storage may be refused */ } }
export function recallOpen() { try { const stored = JSON.parse(localStorage.getItem(openKey())); return stored && typeof stored === "object" ? stored : {}; } catch { return {}; } }
function viewKey() {
  return `taskframe.view.${state.path}`;
}
export function saveView() { try { localStorage.setItem(viewKey(), state.listView); } catch { /* storage may be refused */ } }
export function recallView() { try { const stored = localStorage.getItem(viewKey()); return stored === "fav" || stored === "all" ? stored : ""; } catch { return ""; } }
export function recall() { try { return localStorage.getItem(storageKey()) || ""; } catch { return ""; } }
