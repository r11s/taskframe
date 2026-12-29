// app.js: the controller of the window: what happens on the buttons and keys, and when Go sends output.
// The page is built by view.js, the state of tasks comes from model.js and output.js, Go is reached through backend.js.

import * as backend from "./backend.js";
import { t } from "./i18n.js";
import { OutputBuffer } from "./output.js";
import { defaultValues, endStatus, firstMissing, groupTasks, neighbour, pickTask, projectOfSearch, projectUrl, visualOrder } from "./model.js";
import { blockedText, fieldId, groupVars, problemText, renderFields, renderList, renderRecent, setFieldsDisabled, setProjectColors, statusLine } from "./view.js";

const $ = id => document.getElementById(id);

const state = {
  path: "",          // the project of this window ("" for the start view)
  info: null,        // what Go says about it (backend.project)
  infoKey: "",       // the same as text, to see whether a new reading changed anything
  groups: [],        // the tasks by group, as the list shows them
  selected: "",      // the id of the task whose form is shown
  running: "",       // the id of the task that runs (one at a time)
  cancelling: false,
  startedAt: 0,
  tasks: new Map(),  // id -> { out: OutputBuffer, live: OutputBuffer | null, status, values (the inputs) | null }
  fieldsKey: "",     // which task and fields the inputs on the page are for
  ticker: 0,
  repaint: 0,
};

const taskState = id => {
  if (!state.tasks.has(id)) state.tasks.set(id, { out: new OutputBuffer(), live: null, status: null, values: null });
  return state.tasks.get(id);
};

const fieldsOf = task => task.fields ?? [];

// The inputs of a task: what the person typed, completed with the defaults of fields that have none yet.
function valuesOf(task) {
  const s = taskState(task.id);
  s.values ??= {};
  for (const [name, value] of Object.entries(defaultValues(fieldsOf(task)))) {
    if (!(name in s.values)) s.values[name] = value; // the same object, the inputs write into it
  }
  return s.values;
}

const selectedTask = () => state.info?.tasks.find(task => task.id === state.selected) ?? null;
const storageKey = () => "taskframe.selected." + state.path;
const remember = () => { try { localStorage.setItem(storageKey(), state.selected); } catch { /* storage may be refused */ } };
const recall = () => { try { return localStorage.getItem(storageKey()) || ""; } catch { return ""; } };

// --- Messages and views ---

function showMessage(text) {
  $("message").textContent = text;
  $("message").hidden = !text;
}

const errorText = (code, detail) => (detail ? `${t("err_" + code)} (${detail})` : t("err_" + code));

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
  state.selected = pickTask(visualOrder(state.groups), state.selected || recall());
  setView("tasks");
  renderAll();
}

// --- Drawing ---

function statuses() {
  const out = {};
  for (const [id, task] of state.tasks) out[id] = task.status;
  return out;
}

function renderAll() {
  if (!state.info?.hasTasks) return;
  renderList($("list"), state.groups, state.info.color, { selected: state.selected, running: state.running, statuses: statuses(), onSelect: select });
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
  chip.textContent = task.group;
  chip.classList.toggle("shown", task.group !== "");
  $("task-desc").textContent = task.description;
  const cmd = $("task-cmd");
  cmd.classList.toggle("problem", !!task.problem);
  $("task-cmd-label").textContent = task.problem ? "" : t("command");
  $("task-cmd-text").textContent = task.problem ? problemText(task) : task.command;
  const busy = state.running !== "";
  const fieldsKey = task.id + JSON.stringify(fieldsOf(task));
  if (state.fieldsKey !== fieldsKey) {
    state.fieldsKey = fieldsKey;
    const values = valuesOf(task);
    renderFields($("fields"), fieldsOf(task), values, (name, text) => { values[name] = text; });
  }
  setFieldsDisabled($("fields"), busy);
  $("task-block").textContent = blockedText(task);
  $("task-block").hidden = !task.blocked;
  $("start").disabled = busy || !!task.problem || !!task.blocked;
  $("cancel").hidden = !(state.running === task.id);
  $("cancel").disabled = state.cancelling;
  $("clear").disabled = state.running === task.id;
  renderOutput();
  renderStatus();
}

function renderOutput() {
  const task = selectedTask();
  if (!task) return;
  const s = taskState(task.id);
  const buffer = s.live ?? s.out;
  const output = $("output");
  const stick = output.scrollHeight - output.scrollTop - output.clientHeight < 40;
  if (buffer.empty) {
    output.textContent = t("noOutput");
    output.classList.add("empty");
    return;
  }
  output.classList.remove("empty");
  output.textContent = (buffer.dropped ? t("outputCut", buffer.dropped) + "\n" : "") + buffer.text();
  if (stick || s.live) output.scrollTop = output.scrollHeight;
}

function renderStatus() {
  const task = selectedTask();
  if (!task) return;
  const s = taskState(task.id);
  let status = s.status;
  if (state.running === task.id) status = { kind: state.cancelling ? "cancelling" : "running" };
  const line = statusLine(status, Date.now() - state.startedAt);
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

function select(id) {
  if (id === state.selected) return;
  state.selected = id;
  remember();
  renderAll();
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

async function startTask() {
  const task = selectedTask();
  if (!task || state.running || task.problem || task.blocked) return;
  const s = taskState(task.id);
  const values = { ...valuesOf(task) };
  const missing = firstMissing(fieldsOf(task), values);
  if (missing) {
    showMessage(errorText("fieldRequired", missing.label || missing.name));
    document.getElementById(fieldId(missing.name))?.focus();
    return;
  }
  showMessage(state.info.notice ? `${t("notice")}: ${state.info.notice}` : "");
  state.running = task.id;
  state.cancelling = false;
  state.startedAt = Date.now();
  s.live = new OutputBuffer();
  state.ticker = setInterval(renderStatus, 250);
  renderAll();

  let result = await backend.run(state.path, task.id, values);
  if (result.err === "untrusted") {
    if (await askTrust(result, result.command || task.command)) {
      const trusted = await backend.trust(state.path);
      if (trusted.err) {
        result = { err: "failed", detail: trusted.detail };
      } else {
        result = await backend.run(state.path, task.id, values);
      }
    } else {
      result = { err: "cancelled" };
    }
  }
  if (result.err) {
    // It did not start: the output from before stays.
    clearInterval(state.ticker);
    s.live = null;
    state.running = "";
    if (result.err === "fieldRequired" || result.err === "badValue") {
      showMessage(errorText(result.err, result.detail)); // the inputs are wrong, not the task
    } else if (result.err !== "cancelled") {
      s.status = { kind: "startFailed" };
      showMessage(errorText(result.err, result.detail));
    }
    renderAll();
  }
}

function cancelTask() {
  if (!state.running || state.cancelling) return;
  state.cancelling = true;
  backend.cancel(state.path);
  renderTask();
}

function onOutput(event) {
  if (event.project !== state.info?.path || !state.running) return;
  const s = taskState(state.running);
  if (s.live) s.live.push(event.text);
  if (state.selected === state.running) repaintSoon();
}

function onDone(event) {
  if (event.project !== state.info?.path || !state.running) return;
  const s = taskState(state.running);
  clearInterval(state.ticker);
  if (s.live) {
    s.live.finish();
    s.out = s.live;
    s.live = null;
  }
  s.status = endStatus(event);
  if (event.code === 0 && !event.cancelled) {
    s.values = null; // done: the next time the inputs are empty again
    state.fieldsKey = "";
  }
  state.running = "";
  state.cancelling = false;
  renderAll();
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
    const next = neighbour(visualOrder(state.groups), state.selected, event.key === "ArrowDown" ? 1 : -1);
    select(next);
    $("list").querySelector(`[data-id="${CSS.escape(next)}"]`)?.focus();
  }
}

// --- Start ---

async function main() {
  setTexts();
  $("open").addEventListener("click", chooseProject);
  $("reload").addEventListener("click", () => load());
  $("start").addEventListener("click", startTask);
  $("cancel").addEventListener("click", cancelTask);
  $("clear").addEventListener("click", () => {
    const task = selectedTask();
    if (task && !state.running) {
      const s = taskState(task.id);
      s.out.clear();
      s.status = null;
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
  document.addEventListener("keydown", onKey);
  backend.onOutput(onOutput);
  backend.onDone(onDone);
  // The files may have changed while another program was in front.
  window.addEventListener("focus", () => { if (state.path && !state.running) load(); });

  state.path = projectOfSearch(location.search);
  if (!state.path) {
    await showStart();
    return;
  }
  await load(true);
}

main();
