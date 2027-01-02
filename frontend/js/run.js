// run.js: starting, following and cancelling what runs: the question about the permission, the events that Go sends
// while a task or a flow runs, and the output.

import * as backend from "./backend.js";
import { refreshChoices, refreshUsage, refreshVars } from "./data.js";
import { t } from "./i18n.js";
import { autoDue, firstMissing, hasId, showCommand, statusOf } from "./model.js";
import { createOutputBuffer } from "./output.js";
import { renderAll, renderStatus, renderTask, repaintSoon, updateFlow } from "./render.js";
import { choiceKey, fieldsOf, isFlow, planOf, selectedTask, state, stepsOf, taskById, taskState, titleOf, valuesOf } from "./state.js";
import { $, errorText, noticeText, showMessage } from "./ui.js";
import { fieldId } from "./view.js";

// A task with "auto" (one that only shows something) starts when it is selected, if nothing else runs, it can run,
// its inputs are filled and its last run is not fresh. It does not ask for the permission: without it nothing happens.
export function autoStart() {
  const task = selectedTask();
  if (!task?.auto || task.problem || task.blocked || state.busy || $("trust").open) return;
  if (firstMissing(fieldsOf(task), valuesOf(task))) return;
  const taskData = taskState(task.id);
  if (!autoDue(taskData.restored ? null : taskData.status)) return; // a status from before has no output: run again
  startTask(true);
}

// askTrust shows the question whether the task may run (first time, or its files changed) and waits for the answer.
async function askTrust(result, command) {
  $("trust-why").textContent = result.detail === "changed" ? t("trustChanged") : t("trustNew");
  const line = $("trust-command");
  const word = t("command");
  const label = `${word}:`;
  line.replaceChildren(label, Object.assign(document.createElement("code"), { textContent: command }));
  const dialog = $("trust");
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise(function waitForAnswer(resolve) {
    dialog.addEventListener("close", function onDialogClose() { return resolve(dialog.returnValue === "allow"); }, { once: true });
  });
}

// untrustedChoice: the first list of a command in the plan that waits for the trust of the project, or undefined.
function untrustedChoice(plan) {
  for (const step of plan) {
    for (const field of step.fields ?? []) {
      const choice = state.choices[choiceKey(step.id, field.name)];
      if (choice?.err === "untrusted") return choice;
    }
  }
  return undefined;
}

// startTask runs the selected task: one program, or for a flow its steps one after the other.
export async function startTask(auto = false) { // auto: started by the window itself, not by a click
  const task = selectedTask();
  if (!task || task.blocked || task.problem || state.busy) return;
  const plan = planOf(task);
  // A list that a command makes needs the permission of the project: that is asked now, by a click on Start.
  const waiting = untrustedChoice(plan);
  if (waiting && !auto) {
    if (!(await askTrust({ detail: waiting.detail }, plan[0].command))) return;
    const trusted = await backend.trust(state.path);
    if (trusted.err) {
      showMessage(errorText("failed", trusted.detail));
      return;
    }
    await refreshChoices();
  }
  for (const step of plan) {
    const missing = firstMissing(fieldsOf(step), valuesOf(step));
    if (missing) {
      const what = missing.label || missing.name;
      showMessage(errorText("fieldRequired", plan.length > 1 ? `${step.title}: ${what}` : what));
      document.getElementById(fieldId(step.id, missing.name))?.focus();
      return;
    }
  }
  const values = {};
  for (const step of plan) values[step.id] = { ...valuesOf(step) };
  showMessage(state.info.notice ? noticeText(state.info.notice) : "");
  state.busy = true;
  state.cancelling = false;
  state.runFlow = isFlow(task) ? task.id : "";
  state.runValues = values;
  state.seqIndex = 0;
  state.seqTotal = plan.length;
  state.startedAt = Date.now();
  state.ticker = setInterval(function tick() { renderStatus(); updateFlow(); }, 250);
  renderAll();

  let result = await backend.runMany(state.path, [task.id], values);
  if (result.err === "untrusted" && auto) {
    result = { err: "cancelled" }; // a task that starts by itself never asks: the person starts it with a click
  } else if (result.err === "untrusted") {
    if (await askTrust(result, result.command || plan[0].command)) {
      const trusted = await backend.trust(state.path);
      result = trusted.err ? { err: "failed", detail: trusted.detail } : await backend.runMany(state.path, [task.id], values);
    } else {
      result = { err: "cancelled" };
    }
  }
  forgetSecrets(plan, values); // sent (or refused): the window keeps no secret any longer
  if (result.err) {
    // Nothing started: the output from before stays.
    clearInterval(state.ticker);
    state.busy = false;
    state.runFlow = "";
    state.seqTotal = 0;
    if (result.err === "fieldRequired" || result.err === "badValue") {
      showMessage(errorText(result.err, result.detail)); // the inputs are wrong, not the task
    } else if (result.err !== "cancelled") {
      taskState(task.id).status = { kind: "startFailed", at: Date.now() };
      const detail = plan.length > 1 && result.task ? stepDetail(result) : result.detail;
      showMessage(errorText(result.err, detail));
    }
    renderAll();
  }
}

// stepDetail: the detail of an error with the title of the step that it happened in.
function stepDetail(result) {
  const title = titleOf(result.task);
  return `${title}: ${result.detail}`;
}

// forgetSecrets takes the secrets out of everything that the window keeps: the copy that was sent and the inputs, which
// are empty again whatever came of the run. A secret is never kept, not even until the next start.
function forgetSecrets(plan, sent) {
  for (const step of plan) {
    for (const field of step.fields ?? []) {
      if (!field.secret) continue;
      delete sent[step.id]?.[field.name];
      const own = taskState(step.id).values;
      if (own) own[field.name] = "";
    }
  }
  state.fieldsKey = "";
  state.flowKey = "";
  renderAll();
}

function cancelTask() {
  if (!state.busy || state.cancelling) return;
  state.cancelling = true;
  backend.cancel(state.path);
  renderTask();
}

function mine(event) {
  return event.project === state.info?.path && state.busy;
}

// onStarted: the program of a task began; its output starts empty and the window shows it as running.
export function onStarted(event) {
  if (!mine(event)) return;
  const task = taskById(event.task);
  const taskData = taskState(event.task);
  state.running = event.task;
  state.seqIndex = event.index;
  state.seqTotal = event.total;
  state.startedAt = Date.now();
  taskData.live = createOutputBuffer();
  taskData.status = null;
  taskData.restored = false;
  taskData.started = Date.now();
  taskData.shown = task ? showCommand(task.command, state.runValues[event.task], task.fields) : "";
  renderAll();
}

export function onOutput(event) {
  if (!mine(event)) return;
  const taskData = taskState(event.task);
  if (taskData.live) taskData.live.push(event.text);
  if (hasId(planOf(selectedTask() ?? { steps: [], id: "" }), event.task)) repaintSoon();
}

// onDone: the program of a task ended; the output is complete, the status says how it went.
export function onDone(event) {
  if (!mine(event)) return;
  const taskData = taskState(event.task);
  if (taskData.live) {
    taskData.live.finish();
    taskData.out = taskData.live;
    taskData.live = null;
  }
  taskData.status = statusOf(event.status);
  if (taskData.status?.kind === "done") {
    taskData.values = null; // done: the next time the inputs are empty again
    state.fieldsKey = "";
    state.flowKey = "";
  }
  state.running = "";
  renderAll();
}

// The whole run is over (also a run of one task).
export async function onSeqDone(event) {
  if (!mine(event)) return;
  clearInterval(state.ticker);
  if (state.runFlow) {
    const flow = taskState(state.runFlow);
    flow.status = statusOf(event.status);
    flow.restored = false;
  }
  const stoppedAt = event.stopped && !["failed", "cancelled"].includes(event.stopped);
  if (stoppedAt) showMessage(t(`seqStopped_${event.stopped}`, titleOf(event.task), event.detail));
  state.busy = false;
  state.cancelling = false;
  state.running = "";
  state.runFlow = "";
  state.seqTotal = 0;
  renderAll();
  refreshVars(); // the files changed, so the next message is a new one
  refreshChoices(); // a branch may have been made
  await refreshUsage(); // this start counts for the favorites
  renderAll();
}

// Clears the output and the status of the selected task (and of its steps).
function clearOutput() {
  const task = selectedTask();
  if (!task || state.busy) return;
  for (const id of [task.id, ...stepsOf(task)]) {
    const taskData = taskState(id);
    taskData.out.clear();
    taskData.status = null;
    taskData.restored = false;
    taskData.shown = "";
    taskData.started = 0;
  }
  renderAll();
}

// Enter in an input starts the task.
function startOnEnter(event) {
  if (event.key === "Enter" && event.target.tagName === "INPUT" && !event.isComposing) {
    event.preventDefault();
    startTask();
  }
}

// initRun connects the buttons of the task and the events that Go sends while a program runs.
export function initRun() {
  $("start").addEventListener("click", function onStartClick() { return startTask(); });
  $("cancel").addEventListener("click", cancelTask);
  $("clear").addEventListener("click", clearOutput);
  $("trust-cancel").addEventListener("click", function onTrustCancelClick() { return $("trust").close("cancel"); });
  $("trust-allow").addEventListener("click", function onTrustAllowClick() { return $("trust").close("allow"); });
  $("fields").addEventListener("keydown", startOnEnter);
  $("flow-steps").addEventListener("keydown", startOnEnter);
  backend.onStarted(onStarted);
  backend.onOutput(onOutput);
  backend.onDone(onDone);
  backend.onSeqDone(onSeqDone);
}
