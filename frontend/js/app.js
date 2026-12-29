// app.js: the controller of the window: what happens on the buttons and keys, and when Go sends output.
// The page is built by view.js, the state of tasks comes from model.js and output.js, Go is reached through backend.js.

import * as backend from "./backend.js";
import { language, t } from "./i18n.js";
import { OutputBuffer } from "./output.js";
import { agoParts, autoDue, formatStamp, defaultValues, fillVariables, hasVariables, endStatus, firstMissing, groupTasks, markOf, neighbourVisible, openGroups, pickTask, projectOfSearch, projectUrl, seqStatus, showCommand, visibleTasks, visualOrder } from "./model.js";
import { blockedText, fieldId, groupVars, MARKS, problemText, renderFields, renderList, renderRecent, renderSteps, setFieldsDisabled, setProjectColors, statusLine, updateSteps } from "./view.js";

const $ = id => document.getElementById(id);

const state = {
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
  startedAt: 0,
  tasks: new Map(),  // id -> { out, live (OutputBuffers), status, values (the inputs), shown (the command as it ran) }
  vars: {},          // the values of the variables for the defaults ({date} ...)
  choices: {},       // the lists that commands made: choiceKey -> { options, default, err }
  open: new Map(),   // group name -> open? (what the person chose, else project.json "collapsed")
  savedOpen: null,   // what the person chose, { name: true|false }; read from the storage with the first load
  fieldsKey: "",     // which task and fields the inputs on the page are for
  flowKey: "",       // the same for the steps of the selected flow
  ticker: 0,
  repaint: 0,
};

const taskState = id => {
  if (!state.tasks.has(id)) state.tasks.set(id, { out: new OutputBuffer(), live: null, status: null, values: null, shown: "", started: 0 });
  return state.tasks.get(id);
};

const choiceKey = (id, name) => id + "\u0000" + name;

// The fields of a task as the window shows them: a choice with a list made by a command gets the list it has now.
const fieldsOf = task => (task.fields ?? []).map(f => {
  if (!f.optionsFrom?.length) return f;
  const c = state.choices[choiceKey(task.id, f.name)];
  return { ...f, options: c?.options ?? [], default: c?.default ?? "", choicesNote: c ? (c.err || "none") : "" };
});

// The inputs of a task: what the person typed, completed with the defaults of fields that have none yet. Defaults may
// have variables ({date}, {git.files}); s.defaults remembers what a default was when it was filled in, so the window
// can tell an input that nobody touched (it gets the newer value) from one that was typed.
function valuesOf(task) {
  const s = taskState(task.id);
  s.values ??= {};
  s.defaults ??= {};
  for (const [name, value] of Object.entries(defaultValues(fieldsOf(task), state.vars))) {
    if (!(name in s.values)) {
      s.values[name] = value; // the same object, the inputs write into it
      s.defaults[name] = value;
    }
  }
  return s.values;
}

// Asks Go for the variables again and brings untouched inputs up to date (the files that changed, the time).
async function refreshVars() {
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
async function refreshChoices() {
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

const selectedTask = () => state.info?.tasks.find(task => task.id === state.selected) ?? null;
const storageKey = () => "taskframe.selected." + state.path;
const remember = () => { try { localStorage.setItem(storageKey(), state.selected); } catch { /* storage may be refused */ } };
const openKey = () => "taskframe.open." + state.path;
const saveOpen = () => { try { localStorage.setItem(openKey(), JSON.stringify(state.savedOpen)); } catch { /* storage may be refused */ } };
const recallOpen = () => { try { const stored = JSON.parse(localStorage.getItem(openKey())); return stored && typeof stored === "object" ? stored : {}; } catch { return {}; } };
const recall = () => { try { return localStorage.getItem(storageKey()) || ""; } catch { return ""; } };

// --- Messages and views ---

function showMessage(text) {
  $("message").textContent = text;
  $("message").hidden = !text;
}

const errorText = (code, detail) => (detail ? `${t("err_" + code)} (${detail})` : t("err_" + code));
const taskById = id => state.info?.tasks.find(task => task.id === id) ?? null;
const titleOf = id => taskById(id)?.title ?? id;
const stepsOf = task => task.steps ?? [];
const isFlow = task => stepsOf(task).length > 0;
// The tasks that a start of this task runs: its steps for a flow, else itself.
const planOf = task => (isFlow(task) ? stepsOf(task).map(taskById).filter(Boolean) : [task]);
const agoText = at => { const [key, n] = agoParts(Date.now() - at); return t(key, n); };

function setView(name) {
  document.body.dataset.view = name;
  $("reload").hidden = name !== "tasks" && name !== "empty";
}

function setTexts() {
  $("open").textContent = t("openProject");
  $("open").title = t("openProjectTitle");
  $("reload").title = t("reload");
  $("start-title").textContent = t("appName");
  $("start-hint").textContent = t("startHint");
  $("recent-title").textContent = t("recentProjects");
  $("empty-title").textContent = t("noTasksTitle");
  $("empty-text").textContent = t("noTasksText");
  $("empty-more").textContent = t("noTasksMore");
  $("create-example").textContent = t("createExample");
  $("empty-example").textContent = '{\n  "title": "Test",\n  "group": "Check",\n  "command": ["go", "test", "./..."]\n}\n';
  $("start").textContent = t("start");
  $("cancel").textContent = t("cancel");
  $("clear").textContent = t("clearOutput");
  $("task-cmd-label").textContent = t("command");
  $("trust-title").textContent = t("trustTitle");
  $("trust-text").textContent = t("trustText");
  $("trust-cancel").textContent = t("cancel");
  $("trust-allow").textContent = t("trustAllow");
}

// --- Loading a project ---

async function showStart() {
  state.path = "";
  state.info = null;
  document.title = t("appName");
  $("head-name").textContent = t("appName");
  $("head-path").textContent = "";
  setProjectColors("#6b5b4b");
  setView("start");
  backend.attach("", "");
  backend.version().then(v => { $("start-version").textContent = t("version", v); });
  renderRecent($("recent"), await backend.recent(), openPath);
}

// load reads the project again. first: the window has just been opened.
async function load(first = false) {
  const info = await backend.project(state.path);
  if (info.err) {
    state.info = null;
    $("head-name").textContent = state.path.split(/[\\/]/).filter(Boolean).pop() || state.path;
    $("head-path").textContent = state.path;
    setView("error");
    $("error-text").textContent = errorText(info.err, "");
    return;
  }
  const key = JSON.stringify(info);
  if (!first && key === state.infoKey && document.body.dataset.view !== "error") return; // nothing changed
  state.infoKey = key;
  state.info = info;
  document.title = info.name;
  $("head-name").textContent = info.name;
  $("head-path").textContent = info.path;
  setProjectColors(info.color);
  showMessage(info.notice ? `${t("notice")}: ${info.notice}` : "");
  if (first) backend.attach(info.path, info.name);
  if (!info.hasTasks) {
    setView("empty");
    return;
  }
  state.groups = groupTasks(info.tasks, info.groups);
  if (state.savedOpen === null) state.savedOpen = recallOpen();
  state.open = openGroups(state.groups, state.savedOpen);
  // The task from before stays selected; a new choice is made among the tasks that are in sight.
  const wanted = state.selected || recall();
  const everything = visualOrder(state.groups);
  const inSight = visibleTasks(state.groups, state.open);
  state.selected = pickTask(everything.some(task => task.id === wanted) || !inSight.length ? everything : inSight, wanted);
  setView("tasks");
  renderAll();
  if (first) autoStart(); // the task from before may be one that shows something
  refreshVars();
  refreshChoices();
}

// --- Drawing ---

function statuses() {
  const out = {};
  for (const [id, task] of state.tasks) out[id] = task.status;
  return out;
}

function renderAll() {
  if (!state.info?.hasTasks) return;
  renderList($("list"), state.groups, state.info.color, { selected: state.selected, running: state.running, statuses: statuses(), onSelect: select, open: state.open, onToggle: toggleGroup });
  renderTask();
}

// The group of the selected task gives the colors of its form.
function groupOf(task) {
  const group = state.groups.find(g => g.tasks.some(x => x.id === task.id));
  return group && group.color ? group.color : state.info.color;
}

function renderTask() {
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
      renderFields($("fields"), task.id, fieldsOf(task), values, (name, text) => { values[name] = text; });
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
  const key = task.id + steps.map(step => step.id + JSON.stringify(fieldsOf(step))).join("|");
  if (state.flowKey !== key) {
    state.flowKey = key;
    renderSteps($("flow-steps"), steps.map(step => ({ task: step, color: groupOf(step), values: valuesOf(step) })));
  }
  setFieldsDisabled($("flow-steps"), state.busy);
  updateFlow();
}

// Marks and times of the steps (these change without the steps being drawn again).
function updateFlow() {
  const task = selectedTask();
  if (!task || !isFlow(task) || $("flow").hidden) return;
  updateSteps($("flow-steps"), id => {
    const running = state.running === id;
    const status = taskState(id).status;
    const mark = markOf(status, running);
    if (running) return { mark, text: t("stepRunning") };
    if (!status) return { mark, text: t("stepNever") };
    const line = statusLine(status, 0);
    return { mark, text: `${line.text} · ${agoText(status.at)}` };
  });
}

// The output of a task as the shell would show it: the command, what it wrote, and how it ended. A flow shows this
// for each of its steps that has run.
function outputText(task) {
  const parts = [];
  for (const step of planOf(task)) {
    const s = taskState(step.id);
    const buffer = s.live ?? s.out;
    if (buffer.empty && !s.status && state.running !== step.id) continue; // has not run
    parts.push(`$ ${s.shown || step.command}`);
    if (buffer.dropped) parts.push(t("outputCut", buffer.dropped));
    const text = buffer.text().replace(/\n$/, "");
    if (text) parts.push(text);
    if (state.running !== step.id && s.status) {
      const line = statusLine(s.status, 0);
      parts.push(`${MARKS[markOf(s.status, false)] || "·"} ${line.text}`);
    }
    parts.push("");
  }
  return parts.join("\n").replace(/\n+$/, "\n");
}

function renderOutput() {
  const task = selectedTask();
  if (!task) return;
  // Above the output: when the run that it shows began (for a flow: its first step).
  const began = planOf(task).map(step => taskState(step.id).started).filter(ms => ms > 0);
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
  if (stick || planOf(task).some(step => taskState(step.id).live)) output.scrollTop = output.scrollHeight;
}

function renderStatus() {
  const task = selectedTask();
  if (!task) return;
  const s = taskState(task.id);
  let status = s.status;
  const flowRuns = state.busy && state.runFlow === task.id;
  if (state.running === task.id || flowRuns) status = { kind: state.cancelling ? "cancelling" : "running" };
  let line = statusLine(status, Date.now() - state.startedAt);
  if (flowRuns && !state.cancelling) line = { text: t("seqRunning", state.seqIndex, state.seqTotal, titleOf(state.running)), cls: "" };
  else if (state.busy && state.running !== task.id && state.seqTotal > 1) line = { text: t("statusSeq", state.seqIndex, state.seqTotal), cls: "" };
  else if (status?.at) line = { ...line, text: `${line.text} · ${agoText(status.at)}` };
  const node = $("status");
  node.textContent = line.text;
  node.className = line.cls;
}

// Output comes in small pieces: the page is drawn once per frame.
function repaintSoon() {
  if (state.repaint) return;
  state.repaint = requestAnimationFrame(() => {
    state.repaint = 0;
    renderOutput();
  });
}

// --- Selecting and running ---

// Opens or closes a group. The choice is kept for the project in the window's storage.
function toggleGroup(name) {
  state.savedOpen[name] = state.open.get(name) === false;
  state.open = openGroups(state.groups, state.savedOpen);
  saveOpen();
  renderAll();
  $("list").querySelector(`[data-group="${CSS.escape(name)}"]`)?.focus();
}

function select(id) {
  if (id === state.selected) return;
  state.selected = id;
  remember();
  renderAll();
  autoStart();
  refreshVars();
  refreshChoices();
}

// A task with "auto" (one that only shows something) starts when it is selected, if nothing else runs, it can run,
// its inputs are filled and its last run is not fresh. It does not ask for the permission: without it nothing happens.
function autoStart() {
  const task = selectedTask();
  if (!task?.auto || task.problem || task.blocked || state.busy || $("trust").open) return;
  if (firstMissing(fieldsOf(task), valuesOf(task))) return;
  if (!autoDue(taskState(task.id).status)) return;
  startTask(true);
}

async function askTrust(result, command) {
  $("trust-why").textContent = result.detail === "changed" ? t("trustChanged") : t("trustNew");
  const line = $("trust-command");
  line.replaceChildren(`${t("command")}:`, Object.assign(document.createElement("code"), { textContent: command }));
  const dialog = $("trust");
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise(resolve => {
    dialog.addEventListener("close", () => resolve(dialog.returnValue === "allow"), { once: true });
  });
}

// startTask runs the selected task: one program, or for a flow its steps one after the other.
async function startTask(auto = false) { // auto: started by the window itself, not by a click
  const task = selectedTask();
  if (!task || task.blocked || task.problem || state.busy) return;
  const plan = planOf(task);
  // A list that a command makes needs the permission of the project: that is asked now, by a click on Start.
  const waiting = plan.flatMap(step => (step.fields ?? []).map(f => state.choices[choiceKey(step.id, f.name)])).find(c => c?.err === "untrusted");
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
  const values = Object.fromEntries(plan.map(step => [step.id, { ...valuesOf(step) }]));
  showMessage(state.info.notice ? `${t("notice")}: ${state.info.notice}` : "");
  state.busy = true;
  state.cancelling = false;
  state.runFlow = isFlow(task) ? task.id : "";
  state.runValues = values;
  state.seqIndex = 0;
  state.seqTotal = plan.length;
  state.startedAt = Date.now();
  state.ticker = setInterval(() => { renderStatus(); updateFlow(); }, 250);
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
      showMessage(errorText(result.err, plan.length > 1 && result.task ? `${titleOf(result.task)}: ${result.detail}` : result.detail));
    }
    renderAll();
  }
}

function cancelTask() {
  if (!state.busy || state.cancelling) return;
  state.cancelling = true;
  backend.cancel(state.path);
  renderTask();
}

const mine = event => event.project === state.info?.path && state.busy;

function onStarted(event) {
  if (!mine(event)) return;
  const task = taskById(event.task);
  const s = taskState(event.task);
  state.running = event.task;
  state.seqIndex = event.index;
  state.seqTotal = event.total;
  state.startedAt = Date.now();
  s.live = new OutputBuffer();
  s.status = null;
  s.started = Date.now();
  s.shown = task ? showCommand(task.command, state.runValues[event.task]) : "";
  renderAll();
}

function onOutput(event) {
  if (!mine(event)) return;
  const s = taskState(event.task);
  if (s.live) s.live.push(event.text);
  if (planOf(selectedTask() ?? { steps: [], id: "" }).some(step => step.id === event.task)) repaintSoon();
}

function onDone(event) {
  if (!mine(event)) return;
  const s = taskState(event.task);
  if (s.live) {
    s.live.finish();
    s.out = s.live;
    s.live = null;
  }
  s.status = endStatus(event);
  if (event.code === 0 && !event.cancelled) {
    s.values = null; // done: the next time the inputs are empty again
    state.fieldsKey = "";
    state.flowKey = "";
  }
  state.running = "";
  renderAll();
}

// The whole run is over (also a run of one task).
function onSeqDone(event) {
  if (!mine(event)) return;
  clearInterval(state.ticker);
  if (state.runFlow) taskState(state.runFlow).status = seqStatus(event);
  const stoppedAt = event.stopped && !["failed", "cancelled"].includes(event.stopped);
  if (stoppedAt) showMessage(t("seqStopped_" + event.stopped, titleOf(event.task), event.detail));
  state.busy = false;
  state.cancelling = false;
  state.running = "";
  state.runFlow = "";
  state.seqTotal = 0;
  renderAll();
  refreshVars(); // the files changed, so the next message is a new one
  refreshChoices(); // a branch may have been made
}

// --- Opening projects ---

async function handleOpen(result) {
  if (result.cancelled || result.focused) return;
  if (result.err) {
    showMessage(errorText(result.err, result.detail));
    return;
  }
  if (result.navigate) location.href = projectUrl(result.path);
}

const openPath = async path => handleOpen(await backend.openProject(path));
const chooseProject = async () => handleOpen(await backend.chooseProject());

// --- Keys ---

function onKey(event) {
  if (document.body.dataset.view !== "tasks" || $("trust").open) return;
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
    event.preventDefault();
    startTask();
    return;
  }
  if (event.key === "F5") {
    event.preventDefault();
    load();
    return;
  }
  const inList = event.target.closest?.("#list");
  if (inList && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
    event.preventDefault();
    const next = neighbourVisible(state.groups, state.open, state.selected, event.key === "ArrowDown" ? 1 : -1);
    select(next);
    $("list").querySelector(`[data-id="${CSS.escape(next)}"]`)?.focus();
  }
}

// --- Start ---

async function main() {
  setTexts();
  $("open").addEventListener("click", chooseProject);
  $("reload").addEventListener("click", () => load());
  $("start").addEventListener("click", () => startTask());
  $("cancel").addEventListener("click", cancelTask);
  $("clear").addEventListener("click", () => {
    const task = selectedTask();
    if (task && !state.busy) {
      for (const id of [task.id, ...stepsOf(task)]) {
        const s = taskState(id);
        s.out.clear();
        s.status = null;
        s.shown = "";
        s.started = 0;
      }
      renderAll();
    }
  });
  $("create-example").addEventListener("click", async () => {
    const result = await backend.createExample(state.path);
    showMessage(result.err && result.err !== "exists" ? errorText(result.err, result.detail) : "");
    await load();
  });
  $("trust-cancel").addEventListener("click", () => $("trust").close("cancel"));
  $("trust-allow").addEventListener("click", () => $("trust").close("allow"));
  $("fields").addEventListener("keydown", event => {
    if (event.key === "Enter" && event.target.tagName === "INPUT" && !event.isComposing) {
      event.preventDefault();
      startTask();
    }
  });
  $("flow-steps").addEventListener("keydown", event => {
    if (event.key === "Enter" && event.target.tagName === "INPUT" && !event.isComposing) {
      event.preventDefault();
      startTask();
    }
  });
  document.addEventListener("keydown", onKey);
  backend.onStarted(onStarted);
  backend.onOutput(onOutput);
  backend.onDone(onDone);
  backend.onSeqDone(onSeqDone);
  // "5 min ago" gets older.
  setInterval(() => { if (state.info && !state.busy) { renderStatus(); updateFlow(); } }, 30000);
  // The files may have changed while another program was in front.
  window.addEventListener("focus", () => { if (state.path && !state.busy) { load(); refreshVars(); refreshChoices(); } });

  state.path = projectOfSearch(location.search);
  if (!state.path) {
    await showStart();
    return;
  }
  await load(true);
}

main();
