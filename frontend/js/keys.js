// keys.js: the keys of the window: Ctrl+Enter starts, F5 reads the project again, the arrow keys move in the list,
// Ctrl+S saves in the editor.

import { shownList } from "./lists.js";
import { neighbourVisible } from "./model.js";
import { load, select } from "./project.js";
import { startTask } from "./run.js";
import { state } from "./state.js";
import { saveEditor } from "./taskeditor.js";
import { $ } from "./ui.js";

// onKey: Ctrl+S saves in the editor, Ctrl+Enter starts the task, F5 reads the project again, the arrows walk the list.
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
    const escaped = CSS.escape(next);
    $("list").querySelector(`[data-id="${escaped}"]`)?.focus();
  }
}

export function initKeys() {
  document.addEventListener("keydown", onKey);
}
