// render.js: draws the view of the tasks from the state: the list, the form of the selected task, its steps, the output and
// the status line. It changes nothing but the page. What a click on the list does is told by project.js (listEvents).

import { language, t } from "./i18n.js";
import { groupOf, shownList } from "./lists.js";
import { FAVORITES, formatStamp, markOf } from "./model.js";
import { fieldsOf, isFlow, planOf, selectedTask, state, taskState, titleOf, valuesOf } from "./state.js";
import { $, agoText } from "./ui.js";
import { blockedText, groupVars, MARKS, problemText, renderFields, renderList, renderSteps, setFieldsDisabled, statusLine, updateSteps } from "./view.js";

function statuses() {
  const out = {};
  for (const [id, task] of state.tasks) out[id] = task.status;
  return out;
}

// What the list tells when the person clicks in it; project.js says what happens then (this file draws only).
export const listEvents = { select: function doNothing() {}, toggleGroup: function doNothing() {}, chooseView: function doNothing() {} };

// renderAll draws the list and the selected task again (the list: groups, marks, favorites).
export function renderAll() {
  if (!state.info?.hasTasks) return;
  const shown = shownList();
  const tabs = state.info.tasks.length > FAVORITES.max ? { view: shown.favorites ? "fav" : "all", onView: function onView(view) { return listEvents.chooseView(view); } } : null;
  const hint = shown.favorites && !shown.groups.length ? t("noFavorites", FAVORITES.max) : "";
  renderList($("list"), shown.groups, state.info.color, {
    selected: state.selected, running: state.running, statuses: statuses(), onSelect: function onSelect(id) { return listEvents.select(id); }, open: shown.open, onToggle: function onToggle(name) { return listEvents.toggleGroup(name); },
    tabs, hint, colorOf: shown.favorites ? groupOf : null,
  });
  renderTask();
}

// renderTask draws the selected task: head, command, inputs or steps, output and status.
export function renderTask() {
  const task = selectedTask();
  const form = $("task");
  if (!task) {
    $("task-title").textContent = t("noSelection");
    return;
  }
  const color = groupOf(task);
  for (const [name, value] of Object.entries(groupVars(color))) form.style.setProperty(name, value);
  $("task-title").textContent = task.title;
  const chip = $("task-group");
  chip.textContent = task.group.split("/").join(" › ");
  chip.classList.toggle("shown", task.group !== "");
  $("task-desc").textContent = task.description;
  const cmd = $("task-cmd");
  const flow = isFlow(task) && !task.problem;
  cmd.classList.toggle("problem", !!task.problem);
  cmd.hidden = flow; // a flow shows its steps instead
  $("task-cmd-label").textContent = task.problem ? "" : t("command");
  $("task-cmd-text").textContent = task.problem ? problemText(task) : task.command;
  const busy = state.busy;
  // The inputs of an ordinary task are above the output; those of a flow are with its steps.
  const fieldsKey = task.id + (flow ? "|flow" : JSON.stringify(fieldsOf(task)));
  if (state.fieldsKey !== fieldsKey) {
    state.fieldsKey = fieldsKey;
    if (flow) {
      $("fields").replaceChildren();
      $("fields").hidden = true;
    } else {
      const values = valuesOf(task);
      renderFields($("fields"), task.id, fieldsOf(task), values, function storeValue(name, text) { values[name] = text; });
    }
  }
  setFieldsDisabled($("fields"), busy);
  renderFlow(task, flow);
  $("task-block").textContent = blockedText(task);
  $("task-block").hidden = !task.blocked;
  $("start").disabled = busy || !!task.problem || !!task.blocked;
  $("cancel").hidden = !state.busy;
  $("cancel").disabled = state.cancelling;
  $("clear").disabled = state.busy;
  $("edit-task").disabled = state.busy;
  renderOutput();
  renderStatus();
}

// The steps of a flow, each with its inputs and how it went the last time.
function renderFlow(task, flow) {
  $("flow").hidden = !flow;
  if (!flow) {
    state.flowKey = "";
    return;
  }
  const steps = planOf(task);
  const key = task.id + steps.map(function mapStep(step) { return step.id + JSON.stringify(fieldsOf(step)); }).join("|");
  if (state.flowKey !== key) {
    state.flowKey = key;
    renderSteps($("flow-steps"), steps.map(function mapStep(step) { return { task: step, color: groupOf(step), values: valuesOf(step) }; }));
  }
  setFieldsDisabled($("flow-steps"), state.busy);
  updateFlow();
}

// Marks and times of the steps (these change without the steps being drawn again).
export function updateFlow() {
  const task = selectedTask();
  if (!task || !isFlow(task) || $("flow").hidden) return;
  updateSteps($("flow-steps"), function stepLine(id) {
    const running = state.running === id;
    const status = taskState(id).status;
    const mark = markOf(status, running);
    if (running) return { mark, text: t("stepRunning") };
    if (!status) return { mark, text: t("stepNever") };
    const line = statusLine(status, 0);
    return { mark, text: withAgo(line.text, status.at) };
  });
}

// withAgo: the text of a status and how long ago it was, "failed (1) · 5 min ago".
function withAgo(text, at) {
  const ago = agoText(at);
  return `${text} · ${ago}`;
}

// The output of a task as the shell would show it: the command, what it wrote, and how it ended. A flow shows this
// for each of its steps that has run.
function outputText(task) {
  const parts = [];
  for (const step of planOf(task)) {
    const taskData = taskState(step.id);
    const buffer = taskData.live ?? taskData.out;
    if (buffer.empty && !taskData.status && state.running !== step.id) continue; // has not run
    const shown = taskData.shown || step.command;
    parts.push(`$ ${shown}`);
    if (buffer.dropped) parts.push(t("outputCut", buffer.dropped));
    const text = buffer.text().replace(/\n$/, "");
    if (text) parts.push(text);
    if (state.running !== step.id && taskData.status) {
      const line = statusLine(taskData.status, 0);
      const mark = MARKS[markOf(taskData.status, false)] || "·";
      parts.push(`${mark} ${line.text}`);
      if (taskData.restored) parts.push(t("outputNotKept"));
    }
    parts.push("");
  }
  return parts.join("\n").replace(/\n+$/, "\n");
}

// renderOutput writes the output of the selected task into the page and keeps it at the end while it grows.
function renderOutput() {
  const task = selectedTask();
  if (!task) return;
  // Above the output: when the run that it shows began (for a flow: its first step).
  const began = planOf(task).map(function mapStep(step) { return taskState(step.id).started; }).filter(function keepStart(start) { return start > 0; });
  const head = $("output-head");
  head.textContent = began.length ? formatStamp(Math.min(...began), language) : "";
  head.hidden = !began.length;
  const output = $("output");
  const stick = output.scrollHeight - output.scrollTop - output.clientHeight < 40;
  const text = outputText(task);
  if (text === "") {
    output.textContent = t("noOutput");
    output.classList.add("empty");
    return;
  }
  output.classList.remove("empty");
  output.textContent = text;
  if (stick || planOf(task).some(function someStep(step) { return taskState(step.id).live; })) output.scrollTop = output.scrollHeight;
}

// renderStatus shows how the selected task stands: running, how it ended and how long ago, or the step of a flow.
export function renderStatus() {
  const task = selectedTask();
  if (!task) return;
  const taskData = taskState(task.id);
  let status = taskData.status;
  const flowRuns = state.busy && state.runFlow === task.id;
  if (state.running === task.id || flowRuns) status = { kind: state.cancelling ? "cancelling" : "running" };
  let line = statusLine(status, Date.now() - state.startedAt);
  if (flowRuns && !state.cancelling) line = { text: t("seqRunning", state.seqIndex, state.seqTotal, titleOf(state.running)), cls: "" };
  else if (state.busy && state.running !== task.id && state.seqTotal > 1) line = { text: t("statusSeq", state.seqIndex, state.seqTotal), cls: "" };
  else if (status?.at) line = { ...line, text: withAgo(line.text, status.at) };
  const node = $("status");
  node.textContent = line.text;
  node.className = line.cls;
}

// Output comes in small pieces: the page is drawn once per frame.
export function repaintSoon() {
  if (state.repaint) return;
  state.repaint = requestAnimationFrame(function repaintNow() {
    state.repaint = 0;
    renderOutput();
  });
}

export function initRender() {
  // "5 min ago" gets older.
  setInterval(function refreshStatus() { if (state.info && !state.busy) { renderStatus(); updateFlow(); } }, 30000);
}
