// view.js: builds the parts of the page from plain data. It makes elements and sets text (never HTML, so
// nothing from a task.json can become markup), and it knows no Go call.

import { t, decimalSign } from "./i18n.js";
import { closedMark, formatDuration, isHidden, markOf, tcEffective, tcGroups, tcImplied, tcSteps, tcText } from "./model.js";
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

export const MARKS = { running: "●", ok: "✓", fail: "✗", stop: "■" };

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

// renderList shows the groups with their tasks. A group inside another is indented under it; a flow (a task that runs
// other tasks) has a ▶ before its name. A group head is a button that opens and closes the group; the head of a
// closed group shows when something in it runs or has failed. options: { selected, running, statuses (id -> status),
// open (Map name -> boolean), onSelect(id), onToggle(name), colorOf(task) (a color for each task: the list of favorites
// has no group heads), tabs ({ view: "fav" | "all", onView(view) }: "Favorites | All" above the list), hint (a text when
// there is nothing to list) }.
export function renderList(container, groups, projectColor, options) {
  container.replaceChildren();
  container.setAttribute("aria-label", t("tasksLabel"));
  if (options.tabs) {
    const tabs = el("div", { className: "list-tabs", role: "tablist" });
    for (const view of ["fav", "all"]) {
      const tab = el("button", { type: "button", className: "list-tab", role: "tab", dataset: { view }, title: t(view === "fav" ? "viewFavTip" : "viewAllTip") }, t(view === "fav" ? "viewFav" : "viewAll"));
      tab.setAttribute("aria-selected", String(options.tabs.view === view));
      tab.addEventListener("click", () => options.tabs.onView(view));
      tabs.append(tab);
    }
    container.append(tabs);
  }
  if (options.hint) container.append(el("p", { className: "list-hint" }, options.hint));
  const onlyLoose = groups.length === 1 && groups[0].name === "";
  for (const group of groups) {
    const color = group.color || projectColor;
    const title = group.name === "" ? (onlyLoose ? "" : t("ungrouped")) : group.title;
    const hidden = isHidden(group, options.open);
    const own = options.open.get(group.name) !== false;
    if (group.name !== "" && !(group.parent && options.open.get(group.parent) === false)) {
      const inside = groups.filter(g => g.name === group.name || g.parent === group.name).flatMap(g => g.tasks);
      const mark = own ? "" : closedMark(inside, options.statuses, options.running);
      const head = el("button", {
        type: "button",
        className: "group-head" + (group.level ? " sub" : "") + (own ? "" : " closed") + (!own && inside.some(task => task.id === options.selected) ? " holds-selected" : ""),
        title: t(own ? "closeGroup" : "openGroup"),
        dataset: { group: group.name },
      }, el("span", { className: "chevron" }, own ? "▾" : "▸"), el("span", { className: "group-title" }, title), el("span", { className: "mark " + mark }, MARKS[mark] || ""));
      head.setAttribute("aria-expanded", String(own));
      setVars(head, groupVars(color));
      head.addEventListener("click", () => options.onToggle(group.name));
      container.append(head);
    } else if (group.name === "" && !onlyLoose) {
      const head = el("div", { className: "group-head plain", role: "presentation" }, title);
      setVars(head, groupVars(color));
      container.append(head);
    }
    if (hidden) continue;
    for (const task of group.tasks) {
      const mark = markOf(options.statuses[task.id], options.running === task.id);
      const flow = (task.steps ?? []).length > 0;
      const item = el("button", {
        type: "button",
        className: "item" + (task.problem ? " problem" : "") + (task.blocked ? " blocked" : "") + (flow ? " flow" : "") + (group.level ? " sub" : ""),
        title: task.problem ? problemText(task) : task.blocked ? blockedText(task) : task.description || task.title,
        dataset: { id: task.id },
      }, el("span", { className: "item-title" }, task.title), el("span", { className: "mark " + mark }, MARKS[mark] || ""));
      item.setAttribute("aria-current", String(task.id === options.selected));
      setVars(item, groupVars(options.colorOf?.(task) || color));
      item.addEventListener("click", () => options.onSelect(task.id));
      container.append(item);
    }
  }
}

// renderSteps shows the steps of a flow, each with its inputs. steps: [{ task, color, values }]. Marks and times
// are filled in by updateSteps.
export function renderSteps(container, steps) {
  container.replaceChildren();
  container.setAttribute("aria-label", t("stepsLabel"));
  steps.forEach(({ task, color, values }, index) => {
    const fields = el("div", { className: "step-fields" });
    renderFields(fields, task.id, task.fields ?? [], values, (name, text) => { values[name] = text; });
    const head = el("div", { className: "step-head" },
      el("span", { className: "mark" }),
      el("span", { className: "step-no" }, String(index + 1)),
      el("strong", {}, task.title),
      el("code", {}, task.command),
      el("span", { className: "step-state" }));
    const item = el("li", { className: "step", dataset: { step: task.id } }, head, fields);
    setVars(item, groupVars(color));
    container.append(item);
  });
}

// updateSteps puts the state of each step into the list made by renderSteps. info(id) -> { mark, text }.
export function updateSteps(container, info) {
  for (const item of container.querySelectorAll(".step")) {
    const { mark, text } = info(item.dataset.step);
    const node = item.querySelector(".mark");
    node.className = "mark " + mark;
    node.textContent = MARKS[mark] || "";
    item.querySelector(".step-state").textContent = text;
  }
}

// fieldId is the id of the input of a field of a task, so that its label and the window can find it.
export const fieldId = (task, name) => `field-${task}-${name}`;

// renderFields makes the inputs of a task: a line for each field, a text input or a list of choices. values (name ->
// text) gives what stands in the inputs; onChange(name, text) says what the person typed. task is the id of the task.
export function renderFields(container, task, fields, values, onChange) {
  container.replaceChildren();
  container.hidden = fields.length === 0;
  container.setAttribute("aria-label", t("fieldsLabel"));
  for (const field of fields) {
    let input;
    if (field.type === "choice") {
      const options = field.options ?? [];
      if (options.length === 0) {
        // a list that a command makes and that is not there (yet): the person sees why
        input = el("select", { id: fieldId(task, field.name), disabled: true, dataset: { empty: "true" } }, el("option", { value: "" }, t(field.choicesNote === "untrusted" ? "choicesUntrusted" : field.choicesNote ? "choicesNone" : "choicesWait")));
      } else {
        input = el("select", { id: fieldId(task, field.name) }, options.map(option => el("option", { value: option }, option)));
        input.value = values[field.name] ?? field.default;
      }
    } else {
      input = el("input", {
        id: fieldId(task, field.name), type: field.secret ? "password" : "text", value: values[field.name] ?? "", placeholder: field.placeholder,
        autocomplete: field.secret ? "new-password" : "off", maxLength: 2000, spellcheck: false,
      });
    }
    if (field.required) input.setAttribute("aria-required", "true");
    input.addEventListener("input", () => onChange(field.name, input.value));
    const label = el("label", { htmlFor: fieldId(task, field.name) }, field.label || field.name, field.required && el("span", { className: "req", title: t("required") }, " *"));
    container.append(el("div", { className: "field" }, label, input));
  }
}

// setFieldsDisabled turns the inputs off while a task runs.
export function setFieldsDisabled(container, disabled) {
  for (const input of container.querySelectorAll("input, select")) input.disabled = disabled || input.dataset.empty === "true";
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

// renderToolchains shows the toolchains to choose from (one radio button each). list: the answer of backend.toolchains,
// selected: the id that is chosen, onPick(id).
export function renderToolchains(container, list, selected, lang, onPick) {
  container.replaceChildren();
  for (const tc of list) {
    const input = el("input", { type: "radio", name: "tc", value: tc.id, checked: tc.id === selected, disabled: !!tc.problem });
    input.addEventListener("change", () => onPick(tc.id));
    const name = tcText(tc.name, lang) || tc.id;
    container.append(el("label", { className: "tc-choice" + (tc.problem ? " bad" : "") }, input,
      el("span", { className: "tc-name" }, name),
      el("span", { className: "tc-source" }, t(tc.source === "own" ? "tcOwn" : "tcBuiltin")),
      el("span", { className: "tc-count" }, tc.problem ? "" : t("tcCount", tc.count)),
      tc.problem ? el("span", { className: "tc-problem" }, tc.problem) : null));
  }
}

// renderMakeTasks shows the tasks of the project to take into a new toolchain, by group, each with a check box.
// A task that a ticked flow runs is ticked and locked. tasks: the tasks of the project; implied: Set of ids.
export function renderMakeTasks(container, tasks, chosen, implied, onToggle) {
  container.replaceChildren();
  const groups = new Map(); // in the order in which the groups first appear
  for (const task of tasks) {
    const name = task.group || "";
    if (!groups.has(name)) groups.set(name, []);
    groups.get(name).push(task);
  }
  for (const [name, list] of groups) {
    container.append(el("h3", { className: "tc-group" }, name || t("ungrouped")));
    for (const task of list) {
      const usable = !task.problem;
      const locked = implied.has(task.id);
      const input = el("input", { type: "checkbox", checked: usable && (chosen.has(task.id) || locked), disabled: !usable || locked, dataset: { id: task.id } });
      input.addEventListener("change", () => onToggle(task.id, input.checked));
      const flow = (task.steps ?? []).length > 0;
      container.append(el("label", { className: "tc-row " + (usable ? "new" : "problem"), title: task.description },
        input,
        el("span", { className: "tc-title" }, (flow ? "▶ " : "") + task.title),
        el("span", { className: "tc-state" }, !usable ? t("tcmProblem") : locked ? t("tcWithFlow") : ""),
        el("code", { className: "tc-what" }, flow ? "▶ " + task.steps.join(" → ") : task.command)));
    }
  }
}

// renderToolchainPlan shows what adding would do: the tasks by group, each with a check box, its state in the project
// and what it runs. plan: see model.js; chosen: Set of the ticked ids; onToggle(id, on).
export function renderToolchainPlan(container, plan, chosen, onToggle) {
  container.replaceChildren();
  const implied = tcImplied(plan, chosen);
  const effective = tcEffective(plan, chosen);
  for (const group of tcGroups(plan)) {
    container.append(el("h3", { className: "tc-group" }, group.name || t("ungrouped")));
    for (const item of group.items) {
      const usable = item.status === "new" && !item.problem;
      const locked = implied.has(item.id);
      const input = el("input", { type: "checkbox", checked: effective.has(item.id), disabled: !usable || locked, dataset: { id: item.id } });
      input.addEventListener("change", () => onToggle(item.id, input.checked));
      const state = item.problem ? t("tcStatus_problem") : t("tcStatus_" + item.status);
      const what = item.flow ? "▶ " + tcSteps(plan, item).join(" → ") : item.command;
      container.append(el("label", { className: "tc-row " + (item.problem ? "problem" : item.status), title: item.description },
        input,
        el("span", { className: "tc-title" }, (item.flow ? "▶ " : "") + item.title),
        el("span", { className: "tc-state" }, locked ? t("tcWithFlow") : state),
        el("code", { className: "tc-what" }, what)));
    }
  }
}
