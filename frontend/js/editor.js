// editor.js: builds the form of the task editor from the data in taskform.js. Like view.js it makes elements and sets
// text, and calls no Go. Typing writes straight into the form and calls env.changed(); a change of the shape (a row
// added, a kind chosen) calls env.rebuild(selector to focus afterwards).

import { t } from "./i18n.js";
import { secretEnv } from "./model.js";
import { move, SYSTEMS, withoutIndex, extraKeys, emptyField } from "./taskform.js";
import { el } from "./view.js";

// The selector of the field in row n (counting from 1) of a list, to put the cursor there after a rebuild.
const focusRow = (name, n) => `.ed-list[data-list="${name}"] .ed-item:nth-child(${n}) input, .ed-list[data-list="${name}"] .ed-item:nth-child(${n}) select`;

// A list of texts in rows, each with up, down and remove. get/set: the array in the form; options: for rows that are a
// choice from a list ({ id, title }); name: marks the list for the focus after a rebuild.
function listEditor(env, { name, get, set, add, options = null, numbered = false, placeholder = "", mono = true }) {
  const items = get();
  const box = el("div", { className: "ed-list", dataset: { list: name } });
  items.forEach((value, i) => {
    let control;
    if (options) {
      control = el("select", { "aria-label": add }, el("option", { value: "" }, t("editStepPick")));
      const known = new Set(options.map(o => o.id));
      for (const o of options) control.append(el("option", { value: o.id }, o.title === o.id ? o.id : `${o.title} (${o.id})`));
      if (value && !known.has(value)) control.append(el("option", { value }, value));
      control.value = value;
      control.addEventListener("change", () => { get()[i] = control.value; env.changed(); });
    } else {
      control = el("input", { type: "text", value, placeholder, spellcheck: false, "aria-label": t("editWord") + " " + (i + 1) });
      if (!mono) control.style.fontFamily = "inherit";
      control.addEventListener("input", () => { get()[i] = control.value; env.changed(); });
    }
    const rebuild = (list, row) => { set(list); env.rebuild(row ? focusRow(name, row) : ""); };
    box.append(el("div", { className: "ed-item" },
      numbered ? el("span", { className: "ed-no" }, i + 1) : null,
      control,
      el("button", { type: "button", title: t("editUp"), disabled: i === 0, onclick: () => rebuild(move(get(), i, -1), i) }, "▲"),
      el("button", { type: "button", title: t("editDown"), disabled: i === items.length - 1, onclick: () => rebuild(move(get(), i, 1), i + 2) }, "▼"),
      el("button", { type: "button", title: t("editRemove"), onclick: () => rebuild(withoutIndex(get(), i), 0) }, "✕")));
  });
  box.append(el("button", { type: "button", className: "ed-add", onclick: () => { set([...get(), ""]); env.rebuild(focusRow(name, items.length + 1)); } }, add));
  return box;
}

const labelled = (text, control, hint) => [
  el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, text), control),
  ...(hint ? [el("p", { className: "ed-hint" }, hint)] : []),
];

const MAX_FIELDS = 12;
const MAX_ENV = 20;

// The selector of the first input of field n (counting from 1), to put the cursor there after a rebuild.
const focusField = n => `.ed-fields .ed-field:nth-child(${n}) .ed-fname`;

// One input field of the task: its own box with the controls for its kind.
function fieldEditor(env, form, i) {
  const f = form.fields[i];
  const text = (key, label, props = {}) => {
    const input = el("input", { type: "text", value: f[key], spellcheck: false, ...props });
    input.addEventListener("input", () => { f[key] = input.value; env.changed(); });
    return el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, label), input);
  };
  const rebuild = (list, n) => { form.fields = list; env.rebuild(n ? focusField(n) : ""); };
  const name = text("name", t("editFieldName"), { className: "ed-fname", maxLength: 40 });
  const type = el("select", {}, el("option", { value: "text" }, t("editFieldText")), el("option", { value: "choice" }, t("editFieldChoice")));
  type.value = f.type;
  type.addEventListener("change", () => { f.type = type.value; env.rebuild(""); });
  const box = el("fieldset", { className: "ed-field" },
    el("legend", {}, t("editFieldNo", i + 1)),
    el("div", { className: "ed-field-tools" },
      el("button", { type: "button", title: t("editUp"), disabled: i === 0, onclick: () => rebuild(move(form.fields, i, -1), i) }, "▲"),
      el("button", { type: "button", title: t("editDown"), disabled: i === form.fields.length - 1, onclick: () => rebuild(move(form.fields, i, 1), i + 2) }, "▼"),
      el("button", { type: "button", title: t("editRemove"), onclick: () => rebuild(withoutIndex(form.fields, i), 0) }, "✕")),
    name,
    text("label", t("editFieldLabel")),
    el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, t("editFieldType")), type));
  if (f.type === "text") {
    const required = el("input", { type: "checkbox", checked: f.required });
    required.addEventListener("change", () => { f.required = required.checked; env.changed(); });
    const secret = el("input", { type: "checkbox", checked: f.secret });
    secret.addEventListener("change", () => { f.secret = secret.checked; if (f.secret) f.default = ""; env.rebuild(""); });
    if (!f.secret) box.append(text("default", t("editFieldDefault")));
    box.append(
      text("placeholder", t("editFieldPlaceholder")),
      text("pattern", t("editFieldPattern")),
      el("p", { className: "ed-hint" }, t("editFieldPatternHint")),
      el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, ""), el("label", {}, required, " " + t("editFieldRequired"))),
      el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, ""), el("label", {}, secret, " " + t("editFieldSecret"))),
      el("p", { className: "ed-hint" }, t("editFieldSecretHint", secretEnv(f.name || "NAME"))));
  } else {
    const sources = el("div", { className: "ed-choices", role: "radiogroup" });
    for (const [value, label] of [["list", t("editFieldFixed")], ["command", t("editFieldFrom")]]) {
      const radio = el("input", { type: "radio", name: "ed-source-" + i, value, checked: f.source === value });
      radio.addEventListener("change", () => { f.source = value; env.rebuild(""); });
      sources.append(el("label", {}, radio, label));
    }
    box.append(text("default", t("editFieldDefault")), el("div", { className: "ed-row" }, el("span", { className: "ed-label" }, t("editFieldOptions")), sources));
    if (f.source === "command") {
      box.append(listEditor(env, { name: `from-${i}`, get: () => f.optionsFrom, set: v => { f.optionsFrom = v; }, add: t("editAddWord") }),
        el("p", { className: "ed-hint" }, t("editFieldFromHint")));
    } else {
      box.append(listEditor(env, { name: `options-${i}`, get: () => f.options, set: v => { f.options = v; }, add: t("editAddOption"), mono: false }));
    }
  }
  return box;
}

// renderEditorId shows the name of the task: a field for a new one, text for an old one.
export function renderEditorId(container, edit, env) {
  container.replaceChildren();
  const input = el("input", { type: "text", id: "ed-id", value: edit.id, spellcheck: false, maxLength: 64, disabled: !edit.isNew });
  input.addEventListener("input", () => { edit.id = input.value; edit.idTouched = true; env.changed(); });
  container.append(...labelled(t("editId"), input, edit.isNew ? t("editIdHint") : ""));
}

// renderEditorBody builds the form (tab "form") or the text (tab "json"). env: { groups (names), tasks ([{ id, title }]
// that a flow may run), changed(), rebuild(selector) }.
export function renderEditorBody(container, edit, env) {
  container.replaceChildren();
  container.classList.toggle("json", edit.tab === "json");
  if (edit.tab === "json") {
    const area = el("textarea", { id: "ed-json", value: edit.text, spellcheck: false, wrap: "off", "aria-label": t("editTabJson") });
    area.addEventListener("input", () => { edit.text = area.value; env.changed(); });
    container.append(area);
    return;
  }
  const form = edit.form;
  const text = (key, id, props = {}) => {
    const input = el("input", { type: "text", id, value: form[key], ...props });
    input.addEventListener("input", () => { form[key] = input.value; env.changed(); });
    return input;
  };

  // the basics
  const description = el("textarea", { id: "ed-description", rows: 2, value: form.description });
  description.addEventListener("input", () => { form.description = description.value; env.changed(); });
  const order = el("input", { type: "number", id: "ed-order", step: 1, value: form.order });
  order.addEventListener("input", () => { form.order = order.value; env.changed(); });
  const group = text("group", "ed-group", { list: "ed-groups" });
  container.append(
    el("datalist", { id: "ed-groups" }, env.groups.map(name => el("option", { value: name }))),
    ...labelled(t("editTitleLabel"), text("title", "ed-title")),
    ...labelled(t("editDescription"), description),
    ...labelled(t("editGroup"), group, t("editGroupHint")),
    ...labelled(t("editOrder"), order));

  // the kind
  const kinds = el("div", { className: "ed-choices", role: "radiogroup" });
  for (const [value, label] of [["command", t("editKindCommand")], ["flow", t("editKindFlow")]]) {
    const radio = el("input", { type: "radio", name: "ed-kind", value, checked: form.kind === value });
    radio.addEventListener("change", () => { form.kind = value; if (value === "flow" && form.steps.length === 0) form.steps = [""]; env.rebuild(""); });
    kinds.append(el("label", {}, radio, label));
  }
  container.append(el("fieldset", { className: "ed-sec" }, el("legend", {}, t("editKind")), kinds));

  if (form.kind === "flow") {
    container.append(el("fieldset", { className: "ed-sec" },
      el("legend", {}, t("editSteps")),
      el("p", { className: "ed-help" }, t("editStepsHelp")),
      listEditor(env, { name: "steps", get: () => form.steps, set: v => { form.steps = v; }, add: t("editAddStep"), options: env.tasks, numbered: true })));
  } else {
    const auto = el("input", { type: "checkbox", id: "ed-auto", checked: form.auto });
    auto.addEventListener("change", () => { form.auto = auto.checked; env.changed(); });
    const modes = el("div", { className: "ed-choices", role: "radiogroup" });
    for (const [value, label] of [["all", t("editModeAll")], ["systems", t("editModeSystems")]]) {
      const radio = el("input", { type: "radio", name: "ed-mode", value, checked: form.mode === value });
      radio.addEventListener("change", () => { form.mode = value; env.rebuild(""); });
      modes.append(el("label", {}, radio, label));
    }
    const command = el("fieldset", { className: "ed-sec" }, el("legend", {}, t("editCommand")), modes);
    if (form.mode === "all") {
      command.append(listEditor(env, { name: "words", get: () => form.words, set: v => { form.words = v; }, add: t("editAddWord") }));
    } else {
      for (const system of SYSTEMS) {
        command.append(el("div", { className: "ed-system" }, el("h4", {}, t("editSystem_" + system)),
          listEditor(env, { name: "words-" + system, get: () => form.systems[system], set: v => { form.systems[system] = v; }, add: t("editAddWord") })));
      }
    }
    command.append(el("p", { className: "ed-help" }, t("editCommandHelp")));
    container.append(el("div", { className: "ed-row" }, el("label", { className: "ed-label", htmlFor: "ed-auto" }, ""), el("label", {}, auto, " " + t("editAuto"))), command);

    // the input fields
    const fields = el("div", { className: "ed-fields" }, form.fields.map((_, i) => fieldEditor(env, form, i)));
    container.append(el("fieldset", { className: "ed-sec" },
      el("legend", {}, t("editFields")),
      el("p", { className: "ed-help" }, t("editFieldsHelp")),
      fields,
      el("button", { type: "button", className: "ed-add", disabled: form.fields.length >= MAX_FIELDS, onclick: () => { form.fields = [...form.fields, emptyField()]; env.rebuild(focusField(form.fields.length)); } }, t("editAddField"))));

    // the environment
    const rows = el("div", { className: "ed-list ed-env", dataset: { list: "env" } });
    form.env.forEach((row, i) => {
      const name = el("input", { type: "text", value: row.name, placeholder: t("editEnvName"), spellcheck: false, "aria-label": t("editEnvName") + " " + (i + 1) });
      name.addEventListener("input", () => { row.name = name.value; env.changed(); });
      const value = el("input", { type: "text", value: row.value, placeholder: t("editEnvValue"), spellcheck: false, "aria-label": t("editEnvValue") + " " + (i + 1) });
      value.addEventListener("input", () => { row.value = value.value; env.changed(); });
      rows.append(el("div", { className: "ed-item" }, name, el("span", {}, "="), value,
        el("button", { type: "button", title: t("editRemove"), onclick: () => { form.env = withoutIndex(form.env, i); env.rebuild(""); } }, "✕")));
    });
    rows.append(el("button", { type: "button", className: "ed-add", disabled: form.env.length >= MAX_ENV, onclick: () => { form.env = [...form.env, { name: "", value: "" }]; env.rebuild(focusRow("env", form.env.length)); } }, t("editAddEnv")));
    container.append(el("fieldset", { className: "ed-sec" }, el("legend", {}, t("editEnv")), el("p", { className: "ed-help" }, t("editEnvHelp")), rows));

    // the exit codes that are fine
    const codes = el("input", { type: "text", id: "ed-okcodes", value: form.okCodes, placeholder: "1", spellcheck: false });
    codes.addEventListener("input", () => { form.okCodes = codes.value; env.changed(); });
    container.append(el("fieldset", { className: "ed-sec" }, el("legend", {}, t("editOkCodes")), el("p", { className: "ed-help" }, t("editOkCodesHelp")), codes));
  }

  // the condition
  container.append(el("fieldset", { className: "ed-sec" },
    el("legend", {}, t("editWhen")),
    el("p", { className: "ed-help" }, t("editWhenHelp")),
    el("h4", { className: "ed-help" }, t("editExists")),
    listEditor(env, { name: "exists", get: () => form.exists, set: v => { form.exists = v; }, add: t("editAddPath") }),
    el("h4", { className: "ed-help" }, t("editMissing")),
    listEditor(env, { name: "missing", get: () => form.missing, set: v => { form.missing = v; }, add: t("editAddPath") })));

  // what the form keeps without showing
  if (form.extra.length) container.append(el("p", { className: "ed-note" }, t("editExtra", extraKeys(form).join(", "))));
}
