// view.js: builds the parts of the page from plain data. It makes elements and sets text (never HTML, so
// nothing from a task.json can become markup), and it knows no Go call.

import { t, decimalSign } from "./i18n.js";
import { formatDuration, markOf } from "./model.js";
import { textOn } from "./color.js";

// el makes an element: el("button", { className: "x", onclick: fn }, "text", child).
export function el(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === "style") Object.assign(node.style, value);
    else if (key === "dataset") Object.assign(node.dataset, value);
    else if (key in node && key !== "list") node[key] = value;
    else node.setAttribute(key, value);
  }
  for (const child of children.flat()) {
    if (child == null || child === false) continue;
    node.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return node;
}

const MARKS = { running: "●", ok: "✓", fail: "✗", stop: "■" };

// setProjectColors puts the color of the project (and the text on it) into the page.
export function setProjectColors(color) {
  const root = document.documentElement.style;
  root.setProperty("--project", color);
  root.setProperty("--project-text", textOn(color));
}

// groupVars are the colors of a group as style values.
export const groupVars = color => ({ "--group": color, "--group-text": textOn(color) });

function setVars(node, vars) {
  for (const [name, value] of Object.entries(vars)) node.style.setProperty(name, value);
}

// renderList shows the groups with their tasks. options: { selected, running, statuses (id -> status), onSelect(id) }.
export function renderList(container, groups, projectColor, options) {
  container.replaceChildren();
  container.setAttribute("aria-label", t("tasksLabel"));
  const onlyLoose = groups.length === 1 && groups[0].name === "";
  for (const group of groups) {
    const color = group.color || projectColor;
    const head = el("div", { className: "group-head" + (group.name === "" ? " plain" : ""), role: "presentation" }, group.name === "" ? (onlyLoose ? "" : t("ungrouped")) : group.name);
    setVars(head, groupVars(color));
    if (!(onlyLoose && group.name === "")) container.append(head);
    for (const task of group.tasks) {
      const mark = markOf(options.statuses[task.id], options.running === task.id);
      const item = el("button", {
        type: "button",
        className: "item" + (task.problem ? " problem" : "") + (task.blocked ? " blocked" : ""),
        title: task.problem ? problemText(task) : task.blocked ? blockedText(task) : task.description || task.title,
        dataset: { id: task.id },
      }, el("span", { className: "item-title" }, task.title), el("span", { className: "mark " + mark }, MARKS[mark] || ""));
      item.setAttribute("aria-current", String(task.id === options.selected));
      setVars(item, groupVars(color));
      item.addEventListener("click", () => options.onSelect(task.id));
      container.append(item);
    }
  }
}

// fieldId is the id of the input of a field, so that its label and the window can find it.
export const fieldId = name => "field-" + name;

// renderFields makes the inputs of a task: a line for each field, a text input or a list of choices. values (name ->
// text) gives what stands in the inputs; onChange(name, text) says what the person typed.
export function renderFields(container, fields, values, onChange) {
  container.replaceChildren();
  container.hidden = fields.length === 0;
  container.setAttribute("aria-label", t("fieldsLabel"));
  for (const field of fields) {
    let input;
    if (field.type === "choice") {
      input = el("select", { id: fieldId(field.name) }, field.options.map(option => el("option", { value: option }, option)));
      input.value = values[field.name] ?? field.default;
    } else {
      input = el("input", {
        id: fieldId(field.name), type: "text", value: values[field.name] ?? "", placeholder: field.placeholder,
        autocomplete: "off", maxLength: 2000,
      });
    }
    if (field.required) input.setAttribute("aria-required", "true");
    input.addEventListener("input", () => onChange(field.name, input.value));
    const label = el("label", { htmlFor: fieldId(field.name) }, field.label || field.name, field.required && el("span", { className: "req", title: t("required") }, " *"));
    container.append(el("div", { className: "field" }, label, input));
  }
}

// setFieldsDisabled turns the inputs off while a task runs.
export function setFieldsDisabled(container, disabled) {
  for (const input of container.querySelectorAll("input, select")) input.disabled = disabled;
}

// blockedText says why a task is locked ("" if it is not).
export function blockedText(task) {
  return task.blocked ? t("blocked_" + task.blocked, task.blockedPath) : "";
}

// problemText says why a task cannot run.
export function problemText(task) {
  const text = t("problem_" + task.problem);
  return task.detail ? `${text}: ${task.detail}` : text;
}

// renderRecent fills the list of recent projects.
export function renderRecent(list, entries, onOpen) {
  list.replaceChildren();
  if (entries.length === 0) {
    list.append(el("li", { className: "recent-none" }, t("noRecent")));
    return;
  }
  for (const entry of entries) {
    const swatch = el("span", { className: "swatch" });
    swatch.style.background = entry.color;
    const button = el("button", { type: "button", title: entry.path }, swatch, el("span", { className: "recent-name" }, entry.name), el("span", { className: "recent-path" }, entry.path));
    button.addEventListener("click", () => onOpen(entry.path));
    list.append(el("li", {}, button));
  }
}

// statusLine is the text and the class of the state of a task. now: the milliseconds a running task has run.
export function statusLine(status, elapsed) {
  const dur = ms => formatDuration(ms, decimalSign());
  if (!status) return { text: t("statusIdle"), cls: "" };
  switch (status.kind) {
    case "running": return { text: t("statusRunning", dur(elapsed)), cls: "" };
    case "cancelling": return { text: t("cancelling"), cls: "" };
    case "done": return { text: t("statusDone", dur(status.ms)), cls: "done" };
    case "failed": return { text: t("statusFailed", status.code, dur(status.ms)), cls: "failed" };
    case "cancelled": return { text: t("statusCancelled", dur(status.ms)), cls: "" };
    case "startFailed": return { text: t("statusNotStarted"), cls: "failed" };
    default: return { text: t("statusIdle"), cls: "" };
  }
}
