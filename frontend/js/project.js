// project.js: which project the window shows: the start view, reading a project, selecting a task, opening and closing
// groups, the list or the favorites, and opening another project.

import * as backend from "./backend.js";
import { refreshChoices, refreshUsage, refreshVars, restoreRuns } from "./data.js";
import { t } from "./i18n.js";
import { shownList } from "./lists.js";
import { hasId, groupTasks, openGroups, pickTask, projectUrl, visibleTasks, visualOrder } from "./model.js";
import { listEvents, renderAll } from "./render.js";
import { autoStart } from "./run.js";
import { recall, recallOpen, recallView, remember, saveOpen, saveView, state } from "./state.js";
import { $, errorText, noticeText, setView, showMessage } from "./ui.js";
import { renderRecent, setProjectColors } from "./view.js";

// showStart shows the start page with the recent projects: no project is open then.
export async function showStart() {
  state.path = "";
  state.info = null;
  document.title = t("appName");
  $("head-name").textContent = t("appName");
  $("head-path").textContent = "";
  setProjectColors("#6b5b4b");
  setView("start");
  backend.attach("", "");
  backend.version().then(function showVersion(version) { $("start-version").textContent = t("version", version); });
  renderRecent($("recent"), await backend.recent(), openPath);
}

// lastPart: the last part of a path ("work/demo" -> "demo").
function lastPart(path) {
  const parts = path.split(/[\\/]/);
  for (let index = parts.length - 1; index >= 0; index--) {
    if (parts[index]) return parts[index];
  }
  return undefined;
}

// load reads the project again. first: the window has just been opened.
export async function load(first = false) {
  const info = await backend.project(state.path);
  if (info.err) {
    state.info = null;
    $("head-name").textContent = lastPart(state.path) || state.path;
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
  showMessage(info.notice ? noticeText(info.notice) : "");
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
  state.selected = pickTask(hasId(everything, wanted) || !inSight.length ? everything : inSight, wanted);
  setView("tasks");
  renderAll();
  if (first) autoStart(); // the task from before may be one that shows something
  refreshVars();
  refreshChoices();
}

// The person picked "Favorites" or "All": the selected task stays if the list has it, else the first one is selected.
function chooseListView(view) {
  state.listView = view;
  saveView();
  const tasks = visualOrder(shownList().groups);
  if (tasks.length && !hasId(tasks, state.selected)) {
    select(tasks[0].id);
  } else {
    renderAll();
  }
  $("list").querySelector(`[data-view="${view}"]`)?.focus();
}

// Opens or closes a group. The choice is kept for the project in the window's storage.
export function toggleGroup(name) {
  state.savedOpen[name] = state.open.get(name) === false;
  state.open = openGroups(state.groups, state.savedOpen);
  saveOpen();
  renderAll();
  const escaped = CSS.escape(name);
  $("list").querySelector(`[data-group="${escaped}"]`)?.focus();
}

export function select(id) {
  if (id === state.selected) return;
  state.selected = id;
  remember();
  renderAll();
  autoStart();
  refreshVars();
  refreshChoices();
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

async function openPath(path) {
  return handleOpen(await backend.openProject(path));
}
export async function chooseProject() {
  return handleOpen(await backend.chooseProject());
}

// initProject connects the buttons of the project and reads it again when the window gets the focus back.
export function initProject() {
  listEvents.select = select;
  listEvents.toggleGroup = toggleGroup;
  listEvents.chooseView = chooseListView;
  $("open").addEventListener("click", chooseProject);
  $("reload").addEventListener("click", function onReloadClick() { return load(); });
  $("create-example").addEventListener("click", async function onCreateExampleClick() {
    const result = await backend.createExample(state.path);
    showMessage(result.err && result.err !== "exists" ? errorText(result.err, result.detail) : "");
    await load();
  });
  // The files may have changed while another program was in front.
  window.addEventListener("focus", function onWindowFocus() { if (state.path && !state.busy && !state.edit) { load(); refreshVars(); refreshChoices(); } });
}
