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
  for (const [id, s] of state.tasks) {
    const task = taskById(id);
    if (!task || !s.values) continue;
    for (const f of task.fields ?? []) {
      if (f.type === "choice" || !hasVariables(f.default)) continue;
      const fresh = fillVariables(f.default, vars);
      if (s.values[f.name] === s.defaults?.[f.name] && s.values[f.name] !== fresh) {
        s.values[f.name] = fresh;
        s.defaults[f.name] = fresh;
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
    for (const f of step.fields ?? []) {
      if (!f.optionsFrom?.length) continue;
      const r = (await backend.choices(state.path, step.id, f.name)) ?? { err: "noField" };
      const next = r.err ? { options: [], default: "", err: r.err, detail: r.detail ?? "" } : { options: r.options ?? [], default: r.default ?? "", err: "" };
      const key = choiceKey(step.id, f.name);
      if (JSON.stringify(next) === JSON.stringify(state.choices[key])) continue;
      state.choices[key] = next;
      changed = true;
      const s = taskState(step.id);
      if (s.values && !next.options.includes(s.values[f.name])) s.values[f.name] = next.default; // the list changed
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
    const s = taskState(task.id);
    if (!status || s.status || s.live) continue;
    s.status = status;
    s.restored = true;
    s.started = status.at - status.ms; // the head of the output says when that run began
  }
}
