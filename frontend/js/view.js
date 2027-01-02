// view.js: builds the parts of the page from plain data. It makes elements and sets text (never HTML, so
// nothing from a task.json can become markup), and it knows no Go call.

import { t, decimalSign } from "./i18n.js";
import { hasId, closedMark, formatDuration, isHidden, markOf, tcEffective, tcGroups, tcImplied, tcSteps, tcText } from "./model.js";
import { textOn } from "./color.js";

// el makes an element: element("button", { className: "x", onclick: fn }, "text", child).
export function element(tag, props = {}, ...children) {
  const node = document.createElement(tag);
  for (const [key, value] of Object.entries(props)) {
    if (key === "style") Object.assign(node.style, value);
    else if (key === "dataset") Object.assign(node.dataset, value);
    else if (key in node && key !== "list") node[key] = value;
    else node.setAttribute(key, value);
  }
  for (const child of children.flat()) {
    if (child === null || child === undefined || child === false) continue;
    node.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
  return node;
}

// tasksInside: the tasks of a group and of the groups inside it.
function tasksInside(groups, group) {
  const tasks = [];
  for (const other of groups) {
    if (other.name === group.name || other.parent === group.name) tasks.push(...other.tasks);
  }
  return tasks;
}

// optionElements: one option element for each text of a choice.
function optionElements(options) {
  const elements = [];
  for (const option of options) elements.push(element("option", { value: option }, option));
  return elements;
}

export const MARKS = { running: "●", ok: "✓", fail: "✗", stop: "■" };

// setProjectColors puts the color of the project (and the text on it) into the page.
export function setProjectColors(color) {
  const root = document.documentElement.style;
  root.setProperty("--project", color);
  root.setProperty("--project-text", textOn(color));
}

// groupVars are the colors of a group as style values.
export function groupVars(color) {
  return { "--group": color, "--group-text": textOn(color) };
}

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
    const tabs = element("div", { className: "list-tabs", role: "tablist" });
    for (const view of ["fav", "all"]) {
      const tab = element("button", { type: "button", className: "list-tab", role: "tab", dataset: { view }, title: t(view === "fav" ? "viewFavTip" : "viewAllTip") }, t(view === "fav" ? "viewFav" : "viewAll"));
      tab.setAttribute("aria-selected", String(options.tabs.view === view));
      tab.addEventListener("click", function onTabClick() { return options.tabs.onView(view); });
      tabs.append(tab);
    }
    container.append(tabs);
  }
  if (options.hint) container.append(element("p", { className: "list-hint" }, options.hint));
  const onlyLoose = groups.length === 1 && groups[0].name === "";
  for (const group of groups) {
    const color = group.color || projectColor;
    const title = group.name === "" ? (onlyLoose ? "" : t("ungrouped")) : group.title;
    const hidden = isHidden(group, options.open);
    const own = options.open.get(group.name) !== false;
    if (group.name !== "" && !(group.parent && options.open.get(group.parent) === false)) {
      const inside = tasksInside(groups, group);
      const mark = own ? "" : closedMark(inside, options.statuses, options.running);
      const head = element("button", {
        type: "button",
        className: classes("group-head", { sub: group.level, closed: !own, "holds-selected": !own && hasId(inside, options.selected) }),
        title: t(own ? "closeGroup" : "openGroup"),
        dataset: { group: group.name },
      }, element("span", { className: "chevron" }, own ? "▾" : "▸"), element("span", { className: "group-title" }, title), element("span", { className: `mark ${mark}` }, MARKS[mark] || ""));
      head.setAttribute("aria-expanded", String(own));
      setVars(head, groupVars(color));
      head.addEventListener("click", function onHeadClick() { return options.onToggle(group.name); });
      container.append(head);
    } else if (group.name === "" && !onlyLoose) {
      const head = element("div", { className: "group-head plain", role: "presentation" }, title);
      setVars(head, groupVars(color));
      container.append(head);
    }
    if (hidden) continue;
    for (const task of group.tasks) {
      const mark = markOf(options.statuses[task.id], options.running === task.id);
      const flow = (task.steps ?? []).length > 0;
      const item = element("button", {
        type: "button",
        className: classes("item", { problem: task.problem, blocked: task.blocked, flow, sub: group.level }),
        title: task.problem ? problemText(task) : task.blocked ? blockedText(task) : task.description || task.title,
        dataset: { id: task.id },
      }, element("span", { className: "item-title" }, task.title), element("span", { className: `mark ${mark}` }, MARKS[mark] || ""));
      item.setAttribute("aria-current", String(task.id === options.selected));
      setVars(item, groupVars(options.colorOf?.(task) || color));
      item.addEventListener("click", function onItemClick() { return options.onSelect(task.id); });
      container.append(item);
    }
  }
}

// renderSteps shows the steps of a flow, each with its inputs. steps: [{ task, color, values }]. Marks and times
// are filled in by updateSteps.
export function renderSteps(container, steps) {
  container.replaceChildren();
  container.setAttribute("aria-label", t("stepsLabel"));
  // One item for each step of the flow: its head with the title and the mark, and its own inputs.
  for (const [index, { task, color, values }] of steps.entries()) {
    const fields = element("div", { className: "step-fields" });
    renderFields(fields, task.id, task.fields ?? [], values, function storeValue(name, text) { values[name] = text; });
    const head = element("div", { className: "step-head" },
      element("span", { className: "mark" }),
      element("span", { className: "step-no" }, String(index + 1)),
      element("strong", {}, task.title),
      element("code", {}, task.command),
      element("span", { className: "step-state" }));
    const item = element("li", { className: "step", dataset: { step: task.id } }, head, fields);
    setVars(item, groupVars(color));
    container.append(item);
  }
}

// updateSteps puts the state of each step into the list made by renderSteps. info(id) -> { mark, text }.
export function updateSteps(container, info) {
  for (const item of container.querySelectorAll(".step")) {
    const { mark, text } = info(item.dataset.step);
    const node = item.querySelector(".mark");
    node.className = `mark ${mark}`;
    node.textContent = MARKS[mark] || "";
    item.querySelector(".step-state").textContent = text;
  }
}

// fieldId is the id of the input of a field of a task, so that its label and the window can find it.
export function fieldId(task, name) {
  return `field-${task}-${name}`;
}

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
        input = element("select", { id: fieldId(task, field.name), disabled: true, dataset: { empty: "true" } }, element("option", { value: "" }, t(field.choicesNote === "untrusted" ? "choicesUntrusted" : field.choicesNote ? "choicesNone" : "choicesWait")));
      } else {
        input = element("select", { id: fieldId(task, field.name) }, optionElements(options));
        input.value = values[field.name] ?? field.default;
      }
    } else {
      input = element("input", {
        id: fieldId(task, field.name), type: field.secret ? "password" : "text", value: values[field.name] ?? "", placeholder: field.placeholder,
        autocomplete: field.secret ? "new-password" : "off", maxLength: 2000, spellcheck: false,
      });
    }
    if (field.required) input.setAttribute("aria-required", "true");
    input.addEventListener("input", function onInputInput() { return onChange(field.name, input.value); });
    const label = element("label", { htmlFor: fieldId(task, field.name) }, field.label || field.name, field.required && element("span", { className: "req", title: t("required") }, " *"));
    container.append(element("div", { className: "field" }, label, input));
  }
}

// setFieldsDisabled turns the inputs off while a task runs.
export function setFieldsDisabled(container, disabled) {
  for (const input of container.querySelectorAll("input, select")) input.disabled = disabled || input.dataset.empty === "true";
}

// blockedText says why a task is locked ("" if it is not).
export function blockedText(task) {
  return task.blocked ? t(`blocked_${task.blocked}`, task.blockedPath) : "";
}

// problemText says why a task cannot run.
export function problemText(task) {
  const text = t(`problem_${task.problem}`);
  return task.detail ? `${text}: ${task.detail}` : text;
}

// renderRecent fills the list of recent projects.
export function renderRecent(list, entries, onOpen) {
  list.replaceChildren();
  if (entries.length === 0) {
    list.append(element("li", { className: "recent-none" }, t("noRecent")));
    return;
  }
  for (const entry of entries) {
    const swatch = element("span", { className: "swatch" });
    swatch.style.background = entry.color;
    const button = element("button", { type: "button", title: entry.path }, swatch, element("span", { className: "recent-name" }, entry.name), element("span", { className: "recent-path" }, entry.path));
    button.addEventListener("click", function onButtonClick() { return onOpen(entry.path); });
    list.append(element("li", {}, button));
  }
}

// statusLine is the text and the class of the state of a task. now: the milliseconds a running task has run.
export function statusLine(status, elapsed) {
  function duration(millis) {
    return formatDuration(millis, decimalSign());
  }
  if (!status) return { text: t("statusIdle"), cls: "" };
  switch (status.kind) {
    case "running": return { text: t("statusRunning", duration(elapsed)), cls: "" };
    case "cancelling": return { text: t("cancelling"), cls: "" };
    case "done": return { text: t("statusDone", duration(status.ms)), cls: "done" };
    case "failed": return { text: t("statusFailed", status.code, duration(status.ms)), cls: "failed" };
    case "cancelled": return { text: t("statusCancelled", duration(status.ms)), cls: "" };
    case "startFailed": return { text: t("statusNotStarted"), cls: "failed" };
    default: return { text: t("statusIdle"), cls: "" };
  }
}

// classes: the class names of a part: the base name, then the name of each flag that is true, in the order given.
function classes(base, flags) {
  const names = [base];
  for (const [name, active] of Object.entries(flags)) if (active) names.push(name);
  return names.join(" ");
}

// renderToolchains shows the toolchains to choose from (one radio button each). list: the answer of backend.toolchains,
// selected: the id that is chosen, onPick(id).
export function renderToolchains(container, list, selected, lang, onPick) {
  container.replaceChildren();
  for (const entry of list) {
    const input = element("input", { type: "radio", name: "tc", value: entry.id, checked: entry.id === selected, disabled: !!entry.problem });
    input.addEventListener("change", function onInputChange() { return onPick(entry.id); });
    const name = tcText(entry.name, lang) || entry.id;
    container.append(element("label", { className: classes("tc-choice", { bad: entry.problem }) }, input,
      element("span", { className: "tc-name" }, name),
      element("span", { className: "tc-source" }, t(entry.source === "own" ? "tcOwn" : "tcBuiltin")),
      element("span", { className: "tc-count" }, entry.problem ? "" : t("tcCount", entry.count)),
      entry.problem ? element("span", { className: "tc-problem" }, entry.problem) : null));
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
    container.append(element("h3", { className: "tc-group" }, name || t("ungrouped")));
    for (const task of list) {
      const usable = !task.problem;
      const locked = implied.has(task.id);
      const input = element("input", { type: "checkbox", checked: usable && (chosen.has(task.id) || locked), disabled: !usable || locked, dataset: { id: task.id } });
      input.addEventListener("change", function onInputChange() { return onToggle(task.id, input.checked); });
      const flow = (task.steps ?? []).length > 0;
      const kind = usable ? "new" : "problem";
      const steps = flow ? task.steps.join(" → ") : "";
      const what = flow ? `▶ ${steps}` : task.command;
      const title = flow ? `▶ ${task.title}` : task.title;
      container.append(element("label", { className: `tc-row ${kind}`, title: task.description },
        input,
        element("span", { className: "tc-title" }, title),
        element("span", { className: "tc-state" }, !usable ? t("tcmProblem") : locked ? t("tcWithFlow") : ""),
        element("code", { className: "tc-what" }, what)));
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
    container.append(element("h3", { className: "tc-group" }, group.name || t("ungrouped")));
    for (const item of group.items) {
      const usable = item.status === "new" && !item.problem;
      const locked = implied.has(item.id);
      const input = element("input", { type: "checkbox", checked: effective.has(item.id), disabled: !usable || locked, dataset: { id: item.id } });
      input.addEventListener("change", function onInputChange() { return onToggle(item.id, input.checked); });
      const state = item.problem ? t("tcStatus_problem") : t(`tcStatus_${item.status}`);
      const steps = item.flow ? tcSteps(plan, item).join(" → ") : "";
      const what = item.flow ? `▶ ${steps}` : item.command;
      const kind = item.problem ? "problem" : item.status;
      const title = item.flow ? `▶ ${item.title}` : item.title;
      container.append(element("label", { className: `tc-row ${kind}`, title: item.description },
        input,
        element("span", { className: "tc-title" }, title),
        element("span", { className: "tc-state" }, locked ? t("tcWithFlow") : state),
        element("code", { className: "tc-what" }, what)));
    }
  }
}
