// toolchains.js: the dialogs for toolchains (ready-made tasks for a tool): add one to the project, make an own one from the
// tasks of the project, change its name, delete it.

import * as backend from "./backend.js";
import { language, t } from "./i18n.js";
import { mkDefaultChosen, mkIds, mkImplied, tcAddIds, tcCounts, tcDefaultChosen, tcText, tcToggle } from "./model.js";
import { load } from "./project.js";
import { state } from "./state.js";
import { slugify, uniqueId, validId } from "./taskform.js";
import { $, askConfirm, errorText, showMessage } from "./ui.js";
import { renderMakeTasks, renderToolchainPlan, renderToolchains } from "./view.js";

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

// --- Toolchains ---

// showToolchain draws the dialog of the toolchains: the list, the text of the chosen one, its tasks and how many it would add.
function showToolchain() {
  const { list, selected, plan, chosen } = toolchain;
  renderToolchains($("tc-list"), list, selected, language, pickToolchain);
  const current = list.find(function findCandidate(candidate) { return candidate.id === selected; });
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
  renderToolchainPlan($("tc-plan"), plan, chosen, function onTick(id, ticked) {
    toolchain.chosen = tcToggle(toolchain.chosen, id, ticked);
    showToolchain();
  });
  const counts = tcCounts(plan, chosen);
  $("tc-summary").textContent = counts.add > 1 ? t("tcSummary", counts.add) : counts.add === 1 ? t("tcSummaryOne") : t("tcSummaryNothing");
  const existing = counts.same + counts.different;
  const existingText = t("tcExisting", existing, counts.different);
  if (existing > 0) $("tc-summary").textContent += ` ${existingText}`;
  $("tc-add").disabled = counts.add === 0;
}

function toolchainError(code, detail) {
  $("tc-summary").textContent = errorText(code, detail);
  $("tc-summary").className = "failed";
}

// pickToolchain chooses a toolchain and asks Go for its plan (the tasks it would add); the newest choice wins.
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

// openToolchains opens the dialog and chooses the first toolchain that works.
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
  const first = toolchain.list.find(function findCandidate(candidate) { return !candidate.problem; });
  if (!first) {
    showToolchain();
    return;
  }
  await pickToolchain(first.id);
}

// addToolchain adds the ticked tasks of the chosen toolchain to the project and reads the project again.
export async function addToolchain() {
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
    if (toolchain.list.some(function someCandidate(candidate) { return candidate.id === make.id; })) return t("tcmExists");
    if (mkIds(state.info.tasks, make.chosen).length === 0) return t("tcmNeedTasks");
  }
  return "";
}

// showMake draws the dialog of an own toolchain: the tasks to put in, the id, and what is wrong or how many tasks.
function showMake() {
  const tasks = state.info.tasks;
  let count = "";
  if (make.mode === "make") {
    renderMakeTasks($("tcm-tasks"), tasks, make.chosen, mkImplied(tasks, make.chosen), function onTick(id, ticked) {
      make.chosen = tcToggle(make.chosen, id, ticked);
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

// openMake opens the dialog to make a new own toolchain (mode "make") or to rename one (mode "rename").
async function openMake(mode) {
  const dialog = $("tcmake");
  if (dialog.open) return;
  make.mode = mode;
  make.idTouched = false;
  make.touched = false;
  make.chosen = mkDefaultChosen(state.info.tasks);
  for (const field of makeFields) $(`tcm-${field}`).value = "";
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
    make.id = uniqueId(slugify($("tcm-name-en").value), new Set(toolchain.list.map(function mapCandidate(candidate) { return candidate.id; })));
  }
  showMake();
  dialog.showModal();
  $("tcm-name-en").focus();
  $("tcm-name-en").select();
}

// confirmMake sends the new or renamed toolchain to Go and shows the list again.
async function confirmMake() {
  const problem = makeProblem();
  if (problem) {
    makeStatus(problem, true);
    return;
  }
  const [nameEn, nameDe, descEn, descDe] = ["name-en", "name-de", "desc-en", "desc-de"].map(function mapField(field) { return $(`tcm-${field}`).value.trim(); });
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
  const extraText = result.extra?.length ? t("tcmExtra", result.extra.join(", ")) : "";
  const note = extraText ? ` ${extraText}` : "";
  $("tc-summary").textContent = t("tcmMade", result.tasks.length) + note;
}

// deleteOwnToolchain asks first, then deletes the chosen toolchain of the person.
async function deleteOwnToolchain() {
  const current = toolchain.list.find(function findCandidate(candidate) { return candidate.id === toolchain.selected && candidate.source === "own"; });
  if (!current) return;
  const name = tcText(current.name, language) || current.id;
  if (!await askConfirm(t("tcDeleteTitle"), t("tcDeleteText", name), t("tcDelete"), true)) return;
  const result = await backend.deleteToolchain(current.id);
  if (result.err) {
    toolchainError(result.err, result.detail);
    return;
  }
  toolchain.list = (await backend.toolchains()) ?? [];
  const first = toolchain.list.find(function findCandidate(candidate) { return !candidate.problem; });
  if (first) await pickToolchain(first.id);
  else {
    toolchain.selected = "";
    toolchain.plan = null;
    showToolchain();
  }
}

// initToolchains connects the buttons of both dialogs.
export function initToolchains() {
  $("add-toolchain").addEventListener("click", openToolchains);
  $("empty-toolchain").addEventListener("click", openToolchains);
  $("tc-cancel").addEventListener("click", function onTcCancelClick() { return $("tc").close(); });
  $("tc-add").addEventListener("click", addToolchain);
  $("tc-make").addEventListener("click", function onTcMakeClick() { return openMake("make"); });
  $("tc-rename").addEventListener("click", function onTcRenameClick() { return openMake("rename"); });
  $("tc-delete").addEventListener("click", deleteOwnToolchain);
  $("tc-all").addEventListener("click", function onTcAllClick() {
    if (toolchain.plan) { toolchain.chosen = tcDefaultChosen(toolchain.plan); showToolchain(); }
  });
  $("tc-none").addEventListener("click", function onTcNoneClick() {
    if (toolchain.plan) { toolchain.chosen = new Set(); showToolchain(); }
  });
  $("tcm-cancel").addEventListener("click", function onTcmCancelClick() { return $("tcmake").close(); });
  $("tcm-ok").addEventListener("click", confirmMake);
  $("tcm-all").addEventListener("click", function onTcmAllClick() { make.chosen = mkDefaultChosen(state.info.tasks); showMake(); });
  $("tcm-none").addEventListener("click", function onTcmNoneClick() { make.chosen = new Set(); showMake(); });
  $("tcm-name-en").addEventListener("input", function onTcmNameEnInput() {
    if (make.mode === "make" && !make.idTouched) make.id = uniqueId(slugify($("tcm-name-en").value), new Set(toolchain.list.map(function mapCandidate(candidate) { return candidate.id; })));
    make.touched = true;
    showMake();
  });
  $("tcm-id").addEventListener("input", function onTcmIdInput() { make.id = $("tcm-id").value.trim(); make.idTouched = true; make.touched = true; showMake(); });
  for (const field of ["name-de", "desc-en", "desc-de"]) $(`tcm-${field}`).addEventListener("input", showMake);
}
