// ui.js: what every part of the window needs: the element by its id, the line for messages, which view is shown, the
// question with two buttons, and the texts that are in index.html.

import { t } from "./i18n.js";
import { agoParts } from "./model.js";

export function $(id) {
  return document.getElementById(id);
}

export function showMessage(text) {
  $("message").textContent = text;
  $("message").hidden = !text;
}

export function errorText(code, detail) {
  const text = t(`err_${code}`);
  return detail ? `${text} (${detail})` : text;
}

// noticeText: the notice of a project with its label, "Notice: ...".
export function noticeText(notice) {
  const label = t("notice");
  return `${label}: ${notice}`;
}

export function agoText(at) { const [key, n] = agoParts(Date.now() - at); return t(key, n); }

export function setView(name) {
  document.body.dataset.view = name;
  $("reload").hidden = name !== "tasks" && name !== "empty";
  $("add-toolchain").hidden = name !== "tasks" && name !== "empty";
  $("new-task").hidden = name !== "tasks" && name !== "empty";
}

// askConfirm shows a question with two buttons; true when the person says yes. danger: the yes button is red.
export function askConfirm(title, text, yes, danger = false) {
  $("ask-title").textContent = title;
  $("ask-text").textContent = text;
  $("ask-ok").textContent = yes;
  $("ask-ok").className = danger ? "danger" : "";
  $("ask-cancel").textContent = t("cancel");
  const dialog = $("ask");
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise(function waitForClose(resolve) { return dialog.addEventListener("close", function onDialogClose() { return resolve(dialog.returnValue === "yes"); }, { once: true }); });
}

export function initUi() {
  $("ask-ok").addEventListener("click", function onAskOkClick() { return $("ask").close("yes"); });
  $("ask-cancel").addEventListener("click", function onAskCancelClick() { return $("ask").close("no"); });
}

// The texts of index.html: data-i18n="key" is the text of the element, data-i18n-title="key" its tooltip.
export function applyTexts() {
  for (const node of document.querySelectorAll("[data-i18n]")) node.textContent = t(node.dataset.i18n);
  for (const node of document.querySelectorAll("[data-i18n-title]")) node.title = t(node.dataset.i18nTitle);
}
