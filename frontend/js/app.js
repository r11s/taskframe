// app.js: the controller of the window: what happens on the buttons and keys, and when Go sends output.
// The page is built by view.js, the state of tasks comes from model.js and output.js, Go is reached through backend.js.

import * as backend from "./backend.js";
import { renderEditorBody, renderEditorId } from "./editor.js";
import { emptyForm, fromText, sameData, slugify, toObject, toText, uniqueId, validId } from "./taskform.js";
import { language, t } from "./i18n.js";
import { OutputBuffer } from "./output.js";
import { agoParts, autoDue, mkDefaultChosen, mkIds, mkImplied, tcAddIds, tcCounts, tcDefaultChosen, tcText, tcToggle, formatStamp, defaultValues, fillVariables, hasVariables, endStatus, favoriteTasks, FAVORITES, firstMissing, restoredStatus, groupTasks, markOf, neighbourVisible, openGroups, pickTask, projectOfSearch, projectUrl, seqStatus, showCommand, visibleTasks, visualOrder } from "./model.js";
import { blockedText, fieldId, groupVars, MARKS, problemText, renderFields, renderList, renderMakeTasks, renderRecent, renderSteps, renderToolchainPlan, renderToolchains, setFieldsDisabled, setProjectColors, statusLine, updateSteps } from "./view.js";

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
  edit: null,        // the task in the editor (see openEditor), or null
  startedAt: 0,
  usage: [],         // how often the person started each task (backend.usage): the favorites come from it
  listView: "",      // "fav", "all" or "" (not chosen yet: the favorites if there are any)
  tasks: new Map(),  // id -> { out, live (OutputBuffers), status, values (the inputs), shown (the command as it ran), restored (the status is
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

// The dialog "Make a toolchain" (also used to change the name of an own one).
const make = {
  mode: "make",      // "make" or "rename"
  id: "",            // the folder name: typed, or made from the English name until the person types in the field
  idTouched: false,
  touched: false,    // the person changed something: now a problem is shown
  chosen: new Set(), // the ids that are ticked
};

// The dialog "Add a toolchain".
const toolchain = {
  list: [],          // the toolchains (backend.toolchains)
  selected: "",      // the id that is chosen
  plan: null,        // what adding it would do (backend.toolchainPlan)
  chosen: new Set(), // the ids that are ticked
  token: 0,          // counts the readings, so that a late answer for another toolchain is ignored
};

const taskState = id => {
  if (!state.tasks.has(id)) state.tasks.set(id, { out: new OutputBuffer(), live: null, status: null, values: null, shown: "", started: 0, restored: false });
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
const viewKey = () => "taskframe.view." + state.path;
const saveView = () => { try { localStorage.setItem(viewKey(), state.listView); } catch { /* storage may be refused */ } };
const recallView = () => { try { const v = localStorage.getItem(viewKey()); return v === "fav" || v === "all" ? v : ""; } catch { return ""; } };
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
  $("add-toolchain").hidden = name !== "tasks" && name !== "empty";
  $("new-task").hidden = name !== "tasks" && name !== "empty";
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
  $("add-toolchain").textContent = t("addToolchain");
  $("add-toolchain").title = t("addToolchainTitle");
  $("empty-toolchain").textContent = t("addToolchain");
  $("empty-toolchain").title = t("addToolchainTitle");
  $("new-task").textContent = t("newTask");
  $("new-task").title = t("newTaskTitle");
  $("empty-new").textContent = t("newTask");
  $("empty-new").title = t("newTaskTitle");
  $("edit-task").textContent = t("editTask");
  $("edit-task").title = t("editTaskTitle");
  $("tab-form").textContent = t("editTabForm");
  $("tab-json").textContent = t("editTabJson");
  $("editor-save").textContent = t("editSave");
  $("editor-cancel").textContent = t("cancel");
  $("editor-delete").textContent = t("editDelete");
  $("tc-title").textContent = t("tcTitle");
  $("tc-intro").textContent = t("tcIntro");
  $("tc-all").textContent = t("tcAll");
  $("tc-none").textContent = t("tcNoneTicked");
  $("tc-note").textContent = t("tcNote");
  $("tc-cancel").textContent = t("cancel");
  $("tc-add").textContent = t("tcAdd");
  $("tc-make").textContent = t("tcMake");
  $("tc-make").title = t("tcMakeTitle");
  $("tc-rename").textContent = t("tcRename");
  $("tc-delete").textContent = t("tcDelete");
  $("tcm-intro").textContent = t("tcmIntro");
  $("tcm-name-en-label").textContent = t("tcmNameEn");
  $("tcm-name-de-label").textContent = t("tcmNameDe");
  $("tcm-desc-en-label").textContent = t("tcmDescEn");
  $("tcm-desc-de-label").textContent = t("tcmDescDe");
  $("tcm-id-label").textContent = t("tcmId");
  $("tcm-id-hint").textContent = t("tcmIdHint");
  $("tcm-tasks-help").textContent = t("tcmTasksHelp");
  $("tcm-all").textContent = t("tcmAll");
  $("tcm-none").textContent = t("tcNoneTicked");
  $("tcm-cancel").textContent = t("cancel");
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
// How the tasks ended the last time the program ran (Go keeps it, not the output): the list and the status show "ended
// 5 min ago" again, so that the person does not run a task only to see when it ran.
async function restoreRuns(info) {
  let runs;
  try {
    runs = await backend.lastRuns(info.path);
  } catch {
    return; // no time to show is no reason to stop
  }
  for (const task of info.tasks ?? []) {
    const status = restoredStatus(runs?.[task.id]);
    const s = taskState(task.id);
    if (!status || s.status || s.live) continue;
    s.status = status;
    s.restored = true;
    s.started = status.at - status.ms; // the head of the output says when that run began
  }
}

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
  if (state.edit) { // the editor is open: the project is read again when it closes
    state.info = info;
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
  if (first) {
    await restoreRuns(info);
    state.listView = recallView();
  }
  await refreshUsage();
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
  const shown = shownList();
  const inSight = visibleTasks(shown.groups, shown.open);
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

// The use that Go kept: the favorites are the tasks used most.
async function refreshUsage() {
  try {
    const usage = await backend.usage(state.path);
    state.usage = Array.isArray(usage) ? usage : [];
  } catch {
    state.usage = []; // no favorites is no reason to stop
  }
}

const favorites = () => (state.info ? favoriteTasks(visualOrder(state.groups), state.usage) : []);

// Which list the window shows: "fav" or "all". A project with few tasks needs no favorites. Not chosen yet: the
// favorites if there are any.
function effectiveView() {
  if (!state.info || state.info.tasks.length <= FAVORITES.max) return "all";
  return state.listView || (favorites().length ? "fav" : "all");
}

// What the list shows: its groups (the favorites are one list without heads) and which groups are open.
function shownList() {
  if (effectiveView() === "all") return { groups: state.groups, open: state.open, favorites: false };
  const tasks = favorites();
  return { groups: tasks.length ? [{ name: "", title: "", parent: "", level: 0, color: "", tasks }] : [], open: new Map(), favorites: true };
}

// The person picked "Favorites" or "All": the selected task stays if the list has it, else the first one is selected.
function chooseListView(view) {
  state.listView = view;
  saveView();
  const tasks = visualOrder(shownList().groups);
  if (tasks.length && !tasks.some(task => task.id === state.selected)) {
    select(tasks[0].id);
  } else {
    renderAll();
  }
  $("list").querySelector(`[data-view="${view}"]`)?.focus();
}

function renderAll() {
  if (!state.info?.hasTasks) return;
  const shown = shownList();
  const tabs = state.info.tasks.length > FAVORITES.max ? { view: shown.favorites ? "fav" : "all", onView: chooseListView } : null;
  const hint = shown.favorites && !shown.groups.length ? t("noFavorites", FAVORITES.max) : "";
  renderList($("list"), shown.groups, state.info.color, {
    selected: state.selected, running: state.running, statuses: statuses(), onSelect: select, open: shown.open, onToggle: toggleGroup,
    tabs, hint, colorOf: shown.favorites ? groupOf : null,
  });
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
      if (s.restored) parts.push(t("outputNotKept"));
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
  const s = taskState(task.id);
  if (!autoDue(s.restored ? null : s.status)) return; // a status from before has no output: run again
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
  s.restored = false;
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
  if (state.runFlow) {
    const flow = taskState(state.runFlow);
    flow.status = seqStatus(event);
    flow.restored = false;
  }
  const stoppedAt = event.stopped && !["failed", "cancelled"].includes(event.stopped);
  if (stoppedAt) showMessage(t("seqStopped_" + event.stopped, titleOf(event.task), event.detail));
  state.busy = false;
  state.cancelling = false;
  state.running = "";
  state.runFlow = "";
  state.seqTotal = 0;
  renderAll();
  refreshUsage().then(renderAll); // this start counts for the favorites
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

// --- Toolchains ---

function showToolchain() {
  const { list, selected, plan, chosen } = toolchain;
  renderToolchains($("tc-list"), list, selected, language, pickToolchain);
  const current = list.find(tc => tc.id === selected);
  $("tc-desc").textContent = current ? tcText(current.description, language) : "";
  const own = current?.source === "own";
  $("tc-rename").hidden = !own;
  $("tc-delete").hidden = !own;
  $("tc-make").disabled = !state.info?.tasks?.length;
  $("tc-summary").className = "";
  if (!plan) {
    $("tc-plan").replaceChildren(t(list.length ? "tcLoading" : "tcNone"));
    $("tc-summary").textContent = "";
    $("tc-add").disabled = true;
    return;
  }
  renderToolchainPlan($("tc-plan"), plan, chosen, (id, on) => {
    toolchain.chosen = tcToggle(toolchain.chosen, id, on);
    showToolchain();
  });
  const counts = tcCounts(plan, chosen);
  $("tc-summary").textContent = counts.add > 1 ? t("tcSummary", counts.add) : counts.add === 1 ? t("tcSummaryOne") : t("tcSummaryNothing");
  if (counts.same + counts.different > 0) $("tc-summary").textContent += " " + t("tcExisting", counts.same + counts.different, counts.different);
  $("tc-add").disabled = counts.add === 0;
}

function toolchainError(code, detail) {
  $("tc-summary").textContent = errorText(code, detail);
  $("tc-summary").className = "failed";
}

async function pickToolchain(id) {
  const token = ++toolchain.token;
  toolchain.selected = id;
  toolchain.plan = null;
  toolchain.chosen = new Set();
  showToolchain();
  const result = await backend.toolchainPlan(state.path, id);
  if (token !== toolchain.token) return; // the person chose another one meanwhile
  if (result.err) {
    toolchainError(result.err, result.detail);
    return;
  }
  toolchain.plan = result.plan;
  toolchain.chosen = tcDefaultChosen(result.plan);
  showToolchain();
}

async function openToolchains() {
  const dialog = $("tc");
  if (dialog.open) return;
  toolchain.list = [];
  toolchain.selected = "";
  toolchain.plan = null;
  toolchain.chosen = new Set();
  toolchain.token++;
  showToolchain();
  dialog.showModal();
  toolchain.list = (await backend.toolchains()) ?? [];
  const first = toolchain.list.find(tc => !tc.problem);
  if (!first) {
    showToolchain();
    return;
  }
  await pickToolchain(first.id);
}

async function addToolchain() {
  const { plan, selected, chosen } = toolchain;
  if (!plan) return;
  $("tc-add").disabled = true;
  const result = await backend.addToolchain(state.path, selected, tcAddIds(plan, chosen));
  if (result.err) {
    toolchainError(result.err, result.detail);
    $("tc-add").disabled = false;
    return;
  }
  $("tc").close();
  const added = result.result.added.length;
  const skipped = result.result.skipped.length;
  showMessage(added === 0 ? t("tcAddedNothing") : skipped > 0 ? t("tcAddedSkipped", added, skipped) : added === 1 ? t("tcAddedOne") : t("tcAdded", added));
  await load();
}

// --- Own toolchains: make, rename, delete ---

const makeFields = ["name-en", "name-de", "desc-en", "desc-de"];

function makeStatus(text, bad = false) {
  $("tcm-status").textContent = text;
  $("tcm-status").className = bad ? "failed" : "";
}

// What is wrong that Go need not be asked.
function makeProblem() {
  if ($("tcm-name-en").value.trim() === "") return t("tcmNeedName");
  if (make.mode === "make") {
    if (!validId(make.id)) return t("tcmBadId");
    if (toolchain.list.some(tc => tc.id === make.id)) return t("tcmExists");
    if (mkIds(state.info.tasks, make.chosen).length === 0) return t("tcmNeedTasks");
  }
  return "";
}

function showMake() {
  const tasks = state.info.tasks;
  let count = "";
  if (make.mode === "make") {
    renderMakeTasks($("tcm-tasks"), tasks, make.chosen, mkImplied(tasks, make.chosen), (id, on) => {
      make.chosen = tcToggle(make.chosen, id, on);
      make.touched = true;
      showMake();
    });
    const n = mkIds(tasks, make.chosen).length;
    count = n ? t("tcmCount", n) : "";
  }
  $("tcm-id").value = make.id;
  const problem = makeProblem();
  $("tcm-ok").disabled = problem !== "";
  if (problem && make.touched) makeStatus(problem, true);
  else makeStatus(count);
}

async function openMake(mode) {
  const dialog = $("tcmake");
  if (dialog.open) return;
  make.mode = mode;
  make.idTouched = false;
  make.touched = false;
  make.chosen = mkDefaultChosen(state.info.tasks);
  for (const f of makeFields) $("tcm-" + f).value = "";
  const renaming = mode === "rename";
  $("tcm-title").textContent = t(renaming ? "tcmTitleRename" : "tcmTitleMake");
  $("tcm-ok").textContent = t(renaming ? "tcmOkRename" : "tcmOkMake");
  $("tcm-id-row").hidden = renaming;
  $("tcm-id-hint").hidden = renaming;
  $("tcm-tasks-box").hidden = renaming;
  $("tcm-id").disabled = renaming;
  makeStatus("");
  $("tcm-ok").disabled = true;
  if (renaming) {
    make.id = toolchain.selected;
    const texts = await backend.toolchainTexts(make.id);
    if (texts.err) {
      toolchainError(texts.err, "");
      return;
    }
    $("tcm-name-en").value = texts.name?.en ?? "";
    $("tcm-name-de").value = texts.name?.de ?? "";
    $("tcm-desc-en").value = texts.description?.en ?? "";
    $("tcm-desc-de").value = texts.description?.de ?? "";
  } else {
    make.id = "";
    $("tcm-name-en").value = state.info.name ?? "";
    make.id = uniqueId(slugify($("tcm-name-en").value), new Set(toolchain.list.map(tc => tc.id)));
  }
  showMake();
  dialog.showModal();
  $("tcm-name-en").focus();
  $("tcm-name-en").select();
}

async function confirmMake() {
  const problem = makeProblem();
  if (problem) {
    makeStatus(problem, true);
    return;
  }
  const [nameEn, nameDe, descEn, descDe] = ["name-en", "name-de", "desc-en", "desc-de"].map(f => $("tcm-" + f).value.trim());
  $("tcm-ok").disabled = true;
  if (make.mode === "rename") {
    const result = await backend.renameToolchain(make.id, nameDe, nameEn, descDe, descEn);
    if (result.err) {
      makeStatus(errorText(result.err, result.detail), true);
      $("tcm-ok").disabled = false;
      return;
    }
    $("tcmake").close();
    toolchain.list = (await backend.toolchains()) ?? [];
    showToolchain();
    return;
  }
  const result = await backend.makeToolchain(state.path, make.id, nameDe, nameEn, descDe, descEn, mkIds(state.info.tasks, make.chosen));
  if (result.err) {
    makeStatus(result.err === "exists" ? t("tcmExists") : result.err === "noOwnFolder" ? t("tcmNoFolder") : errorText(result.err, result.detail), true);
    $("tcm-ok").disabled = false;
    return;
  }
  $("tcmake").close();
  toolchain.list = (await backend.toolchains()) ?? [];
  await pickToolchain(result.id);
  const note = result.extra?.length ? " " + t("tcmExtra", result.extra.join(", ")) : "";
  $("tc-summary").textContent = t("tcmMade", result.tasks.length) + note;
}

async function deleteOwnToolchain() {
  const current = toolchain.list.find(tc => tc.id === toolchain.selected && tc.source === "own");
  if (!current) return;
  const name = tcText(current.name, language) || current.id;
  if (!await askConfirm(t("tcDeleteTitle"), t("tcDeleteText", name), t("tcDelete"), true)) return;
  const result = await backend.deleteToolchain(current.id);
  if (result.err) {
    toolchainError(result.err, result.detail);
    return;
  }
  toolchain.list = (await backend.toolchains()) ?? [];
  const first = toolchain.list.find(tc => !tc.problem);
  if (first) await pickToolchain(first.id);
  else {
    toolchain.selected = "";
    toolchain.plan = null;
    showToolchain();
  }
}

// --- The editor of a task ---

// askConfirm shows a question with two buttons; true when the person says yes. danger: the yes button is red.
function askConfirm(title, text, yes, danger = false) {
  $("ask-title").textContent = title;
  $("ask-text").textContent = text;
  $("ask-ok").textContent = yes;
  $("ask-ok").className = danger ? "danger" : "";
  $("ask-cancel").textContent = t("cancel");
  const dialog = $("ask");
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise(resolve => dialog.addEventListener("close", () => resolve(dialog.returnValue === "yes"), { once: true }));
}

const editorText = () => (state.edit.tab === "json" ? state.edit.text : toText(state.edit.form));

function editorObject() {
  try { return JSON.parse(editorText()); } catch { return null; }
}

// The person changed something that is not yet saved? A new task counts as changed once it has a title or text.
function editorDirty() {
  const edit = state.edit;
  const now = editorObject();
  if (edit.isNew) return now !== null && !sameData(now, { title: "" });
  if (now !== null && edit.original !== null) return !sameData(now, edit.original);
  return editorText() !== edit.originalText;
}

// What is wrong that Go need not be asked: the name and the title, the text that is no JSON.
function editorLocalProblem() {
  const edit = state.edit;
  if (edit.isNew) {
    if (edit.id.trim() === "") return t("editNeedId");
    if (!validId(edit.id)) return t("err_badId");
    if (taskById(edit.id)) return t("err_exists");
  }
  if (edit.tab === "json") {
    try { JSON.parse(edit.text); } catch (error) { return t("editJsonBad", error.message); }
  } else if (edit.form.title.trim() === "") {
    return t("editNeedTitle");
  }
  return "";
}

function setEditorStatus(text, cls) {
  $("editor-status").textContent = text;
  $("editor-status").className = cls;
}

function updateEditorButtons() {
  const edit = state.edit;
  $("editor-save").disabled = !(edit.check?.valid && !edit.checking && editorDirty() && !editorLocalProblem());
  $("editor-delete").hidden = edit.isNew;
}

async function runEditorCheck() {
  const edit = state.edit;
  if (!edit) return;
  const token = ++edit.token;
  const local = editorLocalProblem();
  if (local) {
    edit.check = null;
    edit.checking = false;
    setEditorStatus(local, "bad");
    updateEditorButtons();
    return;
  }
  edit.checking = true;
  setEditorStatus(t("editChecking"), "");
  updateEditorButtons();
  const result = await backend.checkTask(state.path, edit.id, editorText(), edit.isNew);
  if (state.edit !== edit || token !== edit.token) return; // the person went on typing, or left
  edit.checking = false;
  edit.check = result.err ? null : result.check;
  if (result.err) {
    setEditorStatus(errorText(result.err, result.detail), "bad");
  } else {
    const c = result.check;
    if (c.breaks?.length) setEditorStatus(t("editBreaks", c.breaks.join(", ")), "bad");
    else if (!c.valid) setEditorStatus(problemText({ problem: c.problem, detail: c.detail }), "bad");
    else if (c.warn === "noCommand") setEditorStatus(t("editWarnNoCommand"), "");
    else setEditorStatus(c.command ? t("editOk", c.command) : t("editOkFlow"), "ok");
  }
  updateEditorButtons();
}

let checkTimer = 0;
function scheduleEditorCheck() {
  clearTimeout(checkTimer);
  if (state.edit) state.edit.checking = true;
  updateEditorButtons();
  checkTimer = setTimeout(runEditorCheck, 250);
}

function editorChanged() {
  const edit = state.edit;
  if (edit.isNew && !edit.idTouched && edit.tab === "form") { // the name follows the title until the person writes one
    edit.id = edit.form.title.trim() ? uniqueId(slugify(edit.form.title), new Set(state.info.tasks.map(task => task.id))) : "";
    const field = $("ed-id");
    if (field) field.value = edit.id;
  }
  scheduleEditorCheck();
}

function drawEditor() {
  const edit = state.edit;
  $("editor-title").textContent = t(edit.isNew ? "editHeadNew" : "editHeadOld") + (edit.isNew || !taskById(edit.id) ? "" : `: ${titleOf(edit.id)}`);
  $("tab-form").setAttribute("aria-selected", String(edit.tab === "form"));
  $("tab-json").setAttribute("aria-selected", String(edit.tab === "json"));
  const env = {
    groups: [...new Set(state.info.groups.map(group => group.name).filter(Boolean))],
    tasks: state.info.tasks.filter(task => !isFlow(task) && task.id !== edit.id).map(task => ({ id: task.id, title: task.title })),
    changed: editorChanged,
    rebuild: selector => { drawEditor(); if (selector) $("editor-body").querySelector(selector)?.focus(); editorChanged(); },
  };
  renderEditorId($("editor-id"), edit, env);
  renderEditorBody($("editor-body"), edit, env);
}

async function openEditor(id) {
  if (state.edit) return;
  if (state.busy) {
    showMessage(errorText("busy", ""));
    return;
  }
  let form = emptyForm();
  let text = "";
  let tab = "form";
  let note = "";
  let original = null;
  if (id) {
    const source = await backend.taskSource(state.path, id);
    if (source.err) {
      showMessage(errorText(source.err, source.detail));
      return;
    }
    text = source.text;
    try { original = JSON.parse(text); } catch { original = null; }
    const parsed = fromText(text);
    if (parsed.error) {
      tab = "json";
      note = parsed.error;
    } else {
      form = parsed.form;
      original = toObject(form); // the file as the form writes it: "no change" means the same as that
    }
  } else {
    form.group = taskById(state.selected)?.group ?? "";
  }
  state.edit = { id: id ?? "", isNew: !id, tab, form, text, original, originalText: text, idTouched: false, token: 0, check: null, checking: false };
  showMessage(note ? t("editFormCannot", note) : "");
  setView("edit");
  drawEditor();
  $("editor-body").querySelector("input, textarea")?.focus();
  runEditorCheck();
}

// closeEditor shows the tasks again (read anew: the file may have changed).
async function closeEditor() {
  clearTimeout(checkTimer);
  state.edit = null;
  state.infoKey = "";
  await load();
}

// cancelEditor leaves the editor; with changes it asks first. true when it left.
async function cancelEditor() {
  if (!state.edit) return true;
  if (editorDirty() && !(await askConfirm(t("editDiscardTitle"), t("editDiscardText"), t("editDiscard"), true))) return false;
  showMessage("");
  await closeEditor();
  return true;
}

async function switchEditorTab(tab) {
  const edit = state.edit;
  if (!edit || edit.tab === tab) return;
  if (tab === "json") {
    const result = await backend.checkTask(state.path, edit.id || "x", editorText(), edit.isNew);
    edit.text = result.check?.text || JSON.stringify(editorObject() ?? {}, null, 2) + "\n";
    edit.tab = "json";
  } else {
    const parsed = fromText(edit.text);
    if (parsed.error) {
      setEditorStatus(t("editFormCannot", parsed.error), "bad");
      return;
    }
    edit.form = parsed.form;
    edit.tab = "form";
    showMessage("");
  }
  drawEditor();
  runEditorCheck();
}

async function saveEditor() {
  const edit = state.edit;
  if (!edit || $("editor-save").disabled) return;
  $("editor-save").disabled = true;
  const result = await backend.saveTask(state.path, edit.id, editorText(), edit.isNew);
  if (state.edit !== edit) return;
  if (result.err) {
    setEditorStatus(errorText(result.err, result.detail), "bad");
    updateEditorButtons();
    return;
  }
  state.selected = edit.id;
  remember();
  await closeEditor();
  showMessage(t("editSaved"));
}

async function deleteFromEditor() {
  const edit = state.edit;
  if (!edit || edit.isNew) return;
  if (!(await askConfirm(t("editDeleteTitle"), t("editDeleteText", titleOf(edit.id), edit.id), t("editDelete"), true))) return;
  const result = await backend.deleteTask(state.path, edit.id);
  if (state.edit !== edit) return;
  if (result.err) {
    setEditorStatus(errorText(result.err, result.detail), "bad");
    return;
  }
  if (state.selected === edit.id) state.selected = "";
  await closeEditor();
  showMessage(t("editDeleted"));
}

// --- Keys ---

function onKey(event) {
  if (state.edit && document.body.dataset.view === "edit") {
    if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
      event.preventDefault();
      saveEditor();
    }
    return;
  }
  if (document.body.dataset.view !== "tasks" || $("trust").open || $("tc").open) return;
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
    const shown = shownList();
    const next = neighbourVisible(shown.groups, shown.open, state.selected, event.key === "ArrowDown" ? 1 : -1);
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
        s.restored = false;
        s.shown = "";
        s.started = 0;
      }
      renderAll();
    }
  });
  $("new-task").addEventListener("click", () => openEditor(null));
  $("empty-new").addEventListener("click", () => openEditor(null));
  $("edit-task").addEventListener("click", () => { if (state.selected) openEditor(state.selected); });
  $("tab-form").addEventListener("click", () => switchEditorTab("form"));
  $("tab-json").addEventListener("click", () => switchEditorTab("json"));
  $("editor-save").addEventListener("click", saveEditor);
  $("editor-cancel").addEventListener("click", cancelEditor);
  $("editor-delete").addEventListener("click", deleteFromEditor);
  $("ask-ok").addEventListener("click", () => $("ask").close("yes"));
  $("ask-cancel").addEventListener("click", () => $("ask").close("no"));
  $("add-toolchain").addEventListener("click", openToolchains);
  $("empty-toolchain").addEventListener("click", openToolchains);
  $("tc-cancel").addEventListener("click", () => $("tc").close());
  $("tc-add").addEventListener("click", addToolchain);
  $("tc-make").addEventListener("click", () => openMake("make"));
  $("tc-rename").addEventListener("click", () => openMake("rename"));
  $("tc-delete").addEventListener("click", deleteOwnToolchain);
  $("tcm-cancel").addEventListener("click", () => $("tcmake").close());
  $("tcm-ok").addEventListener("click", confirmMake);
  $("tcm-all").addEventListener("click", () => { make.chosen = mkDefaultChosen(state.info.tasks); showMake(); });
  $("tcm-none").addEventListener("click", () => { make.chosen = new Set(); showMake(); });
  $("tcm-name-en").addEventListener("input", () => {
    if (make.mode === "make" && !make.idTouched) make.id = uniqueId(slugify($("tcm-name-en").value), new Set(toolchain.list.map(tc => tc.id)));
    make.touched = true;
    showMake();
  });
  $("tcm-id").addEventListener("input", () => { make.id = $("tcm-id").value.trim(); make.idTouched = true; make.touched = true; showMake(); });
  for (const f of ["name-de", "desc-en", "desc-de"]) $("tcm-" + f).addEventListener("input", showMake);
  $("tc-all").addEventListener("click", () => {
    if (toolchain.plan) { toolchain.chosen = tcDefaultChosen(toolchain.plan); showToolchain(); }
  });
  $("tc-none").addEventListener("click", () => {
    if (toolchain.plan) { toolchain.chosen = new Set(); showToolchain(); }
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
  window.addEventListener("focus", () => { if (state.path && !state.busy && !state.edit) { load(); refreshVars(); refreshChoices(); } });

  state.path = projectOfSearch(location.search);
  if (!state.path) {
    await showStart();
    return;
  }
  await load(true);
}

main();
