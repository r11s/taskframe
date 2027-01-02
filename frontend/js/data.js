// data.js: what the window asks Go for besides running tasks: the variables for the defaults of the inputs, the lists that
// commands make, how often each task was started, and how the tasks ended the last time.

import * as backend from "./backend.js";
import { fillVariables, hasVariables, statusOf } from "./model.js";
import { renderAll } from "./render.js";
import { choiceKey, planOf, selectedTask, state, taskById, taskState } from "./state.js";

// Asks Go for the variables again and brings untouched inputs up to date (the files that changed, the time).
export async function refreshVars() {
  if (!state.path) return;
  const vars = (await backend.variables(state.path)) ?? {};
  state.vars = vars;
  let changed = false;
  for (const [id, taskData] of state.tasks) {
    const task = taskById(id);
    if (!task || !taskData.values) continue;
    for (const field of task.fields ?? []) {
      if (field.type === "choice" || !hasVariables(field.default)) continue;
      const fresh = fillVariables(field.default, vars);
      if (taskData.values[field.name] === taskData.defaults?.[field.name] && taskData.values[field.name] !== fresh) {
        taskData.values[field.name] = fresh;
        taskData.defaults[field.name] = fresh;
        changed = true;
      }
    }
  }
  if (changed) {
    state.fieldsKey = "";
    state.flowKey = "";
    renderAll();
  }
}

// Asks Go for the lists of choices that commands make, for the selected task (and the steps of a flow).
export async function refreshChoices() {
  const task = selectedTask();
  if (!task || !state.path) return;
  let changed = false;
  for (const step of planOf(task)) {
    for (const field of step.fields ?? []) {
      if (!field.optionsFrom?.length) continue;
      const reply = (await backend.choices(state.path, step.id, field.name)) ?? { err: "noField" };
      const next = reply.err ? { options: [], default: "", err: reply.err, detail: reply.detail ?? "" } : { options: reply.options ?? [], default: reply.default ?? "", err: "" };
      const key = choiceKey(step.id, field.name);
      if (JSON.stringify(next) === JSON.stringify(state.choices[key])) continue;
      state.choices[key] = next;
      changed = true;
      const taskData = taskState(step.id);
      if (taskData.values && !next.options.includes(taskData.values[field.name])) taskData.values[field.name] = next.default; // the list changed
    }
  }
  if (changed) {
    state.fieldsKey = "";
    state.flowKey = "";
    renderAll();
  }
}

// The use that Go kept: the favorites are the tasks used most.
export async function refreshUsage() {
  try {
    const usage = await backend.usage(state.path);
    state.usage = Array.isArray(usage) ? usage : [];
  } catch {
    state.usage = []; // no favorites is no reason to stop
  }
}

// How the tasks ended the last time the program ran (Go keeps it, not the output): the list and the status show "ended
// 5 min ago" again, so that the person does not run a task only to see when it ran.
export async function restoreRuns(info) {
  let runs;
  try {
    runs = await backend.lastRuns(info.path);
  } catch {
    return; // no time to show is no reason to stop
  }
  for (const task of info.tasks ?? []) {
    const status = statusOf(runs?.[task.id]);
    const taskData = taskState(task.id);
    if (!status || taskData.status || taskData.live) continue;
    taskData.status = status;
    taskData.restored = true;
    taskData.started = status.at - status.ms; // the head of the output says when that run began
  }
}
