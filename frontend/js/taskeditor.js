// taskeditor.js: the editor of a task: the form and the JSON text, the check by Go while the person types, saving and
// deleting. The page of the editor is built by editor.js.

import * as backend from "./backend.js";
import { idsOf } from "./model.js";
import { renderEditorBody, renderEditorId } from "./editor.js";
import { t } from "./i18n.js";
import { load } from "./project.js";
import { isFlow, remember, state, taskById, titleOf } from "./state.js";
import { emptyForm, fromText, sameData, slugify, toObject, toText, uniqueId, validId } from "./taskform.js";
import { $, askConfirm, errorText, setView, showMessage } from "./ui.js";
import { problemText } from "./view.js";

function editorText() {
  return state.edit.tab === "json" ? state.edit.text : toText(state.edit.form);
}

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

// runEditorCheck tests the task of the editor (first here, then Go) and shows what is wrong, or that it is fine.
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
    const checked = result.check;
    if (checked.breaks?.length) setEditorStatus(t("editBreaks", checked.breaks.join(", ")), "bad");
    else if (!checked.valid) setEditorStatus(problemText({ problem: checked.problem, detail: checked.detail }), "bad");
    else if (checked.warn === "noCommand") setEditorStatus(t("editWarnNoCommand"), "");
    else setEditorStatus(checked.command ? t("editOk", checked.command) : t("editOkFlow"), "ok");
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

// groupNames: the names of the groups, each one once, without the group of the loose tasks ("").
function groupNames(groups) {
  const names = new Set();
  for (const group of groups) {
    if (group.name) names.add(group.name);
  }
  return [...names];
}

// choosableTasks: the tasks that a flow can take as a step: no flow, and not the task itself.
function choosableTasks(tasks, ownId) {
  const choices = [];
  for (const task of tasks) {
    if (!isFlow(task) && task.id !== ownId) choices.push({ id: task.id, title: task.title });
  }
  return choices;
}

function editorChanged() {
  const edit = state.edit;
  if (edit.isNew && !edit.idTouched && edit.tab === "form") { // the name follows the title until the person writes one
    edit.id = edit.form.title.trim() ? uniqueId(slugify(edit.form.title), new Set(idsOf(state.info.tasks))) : "";
    const field = $("ed-id");
    if (field) field.value = edit.id;
  }
  scheduleEditorCheck();
}

// drawEditor draws the editor again: title, tabs, the id and the body (form or JSON text).
function drawEditor() {
  const edit = state.edit;
  const head = t(edit.isNew ? "editHeadNew" : "editHeadOld");
  const known = !edit.isNew && taskById(edit.id);
  const title = known ? titleOf(edit.id) : "";
  $("editor-title").textContent = known ? `${head}: ${title}` : head;
  $("tab-form").setAttribute("aria-selected", String(edit.tab === "form"));
  $("tab-json").setAttribute("aria-selected", String(edit.tab === "json"));
  const env = {
    groups: groupNames(state.info.groups),
    tasks: choosableTasks(state.info.tasks, edit.id),
    changed: editorChanged,
    rebuild: function rebuild(selector) { drawEditor(); if (selector) $("editor-body").querySelector(selector)?.focus(); editorChanged(); },
  };
  renderEditorId($("editor-id"), edit, env);
  renderEditorBody($("editor-body"), edit, env);
}

// openEditor opens the editor for a task (id) or for a new one (null); a file that the form cannot show opens on the JSON tab.
export async function openEditor(id) {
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

// switchEditorTab changes between the form and the JSON text and carries the content over.
async function switchEditorTab(tab) {
  const edit = state.edit;
  if (!edit || edit.tab === tab) return;
  if (tab === "json") {
    const result = await backend.checkTask(state.path, edit.id || "x", editorText(), edit.isNew);
    let text = result.check?.text;
    if (!text) {
      const pretty = JSON.stringify(editorObject() ?? {}, null, 2);
      text = `${pretty}\n`;
    }
    edit.text = text;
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

// saveEditor writes the task (Go checks it again), then shows the list with the task selected.
export async function saveEditor() {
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

// deleteFromEditor asks first, then deletes the task file and shows the list.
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

// initEditor connects the buttons of the list and of the editor.
export function initEditor() {
  $("new-task").addEventListener("click", function onNewTaskClick() { return openEditor(null); });
  $("empty-new").addEventListener("click", function onEmptyNewClick() { return openEditor(null); });
  $("edit-task").addEventListener("click", function onEditTaskClick() { if (state.selected) openEditor(state.selected); });
  $("tab-form").addEventListener("click", function onTabFormClick() { return switchEditorTab("form"); });
  $("tab-json").addEventListener("click", function onTabJsonClick() { return switchEditorTab("json"); });
  $("editor-save").addEventListener("click", saveEditor);
  $("editor-cancel").addEventListener("click", cancelEditor);
  $("editor-delete").addEventListener("click", deleteFromEditor);
}
