// editor.js: builds the form of the task editor from the data in taskform.js. Like view.js it makes elements and sets
// text, and calls no Go. Typing writes straight into the form and calls env.changed(); a change of the shape (a row
// added, a kind chosen) calls env.rebuild(selector to focus afterwards).

import { t } from "./i18n.js";
import { idsOf, secretEnv } from "./model.js";
import { move, SYSTEMS, withoutIndex, extraKeys, emptyField } from "./taskform.js";
import { element } from "./view.js";

// The selector of the field in row n (counting from 1) of a list, to put the cursor there after a rebuild.
function focusRow(name, n) {
  return `.ed-list[data-list="${name}"] .ed-item:nth-child(${n}) input, .ed-list[data-list="${name}"] .ed-item:nth-child(${n}) select`;
}

// numberedLabel: the text and the position of an item (counting from 1), for the screen reader: "Word 3".
function numberedLabel(text, index) {
  const number = index + 1;
  return `${text} ${number}`;
}

// spaced: the text with a blank before it, to stand next to a checkbox.
function spaced(text) {
  return ` ${text}`;
}

// A list of texts in rows, each with up, down and remove. get/set: the array in the form; options: for rows that are a
// choice from a list ({ id, title }); name: marks the list for the focus after a rebuild.
function listEditor(env, { name, get, set, add, options = null, numbered = false, placeholder = "", mono = true }) {
  const items = get();
  const box = element("div", { className: "ed-list", dataset: { list: name } });
  // One row for each item of the list: its control (a select or an input) and the buttons up, down and remove.
  for (const [i, value] of items.entries()) {
    let control;
    if (options) {
      control = element("select", { "aria-label": add }, element("option", { value: "" }, t("editStepPick")));
      const known = new Set(idsOf(options));
      for (const option of options) control.append(element("option", { value: option.id }, option.title === option.id ? option.id : `${option.title} (${option.id})`));
      if (value && !known.has(value)) control.append(element("option", { value }, value));
      control.value = value;
      control.addEventListener("change", function onControlChange() { get()[i] = control.value; env.changed(); });
    } else {
      control = element("input", { type: "text", value, placeholder, spellcheck: false, "aria-label": numberedLabel(t("editWord"), i) });
      if (!mono) control.style.fontFamily = "inherit";
      control.addEventListener("input", function onControlInput() { get()[i] = control.value; env.changed(); });
    }
    function rebuild(list, row) { set(list); env.rebuild(row ? focusRow(name, row) : ""); }
    box.append(element("div", { className: "ed-item" },
      numbered ? element("span", { className: "ed-no" }, i + 1) : null,
      control,
      element("button", { type: "button", title: t("editUp"), disabled: i === 0, onclick: function onClick() { return rebuild(move(get(), i, -1), i); } }, "▲"),
      element("button", { type: "button", title: t("editDown"), disabled: i === items.length - 1, onclick: function onClick() { return rebuild(move(get(), i, 1), i + 2); } }, "▼"),
      element("button", { type: "button", title: t("editRemove"), onclick: function onClick() { return rebuild(withoutIndex(get(), i), 0); } }, "✕")));
  }
  box.append(element("button", { type: "button", className: "ed-add", onclick: function onClick() { set([...get(), ""]); env.rebuild(focusRow(name, items.length + 1)); } }, add));
  return box;
}

function labelled(text, control, hint) {
  return [
  element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, text), control),
  ...(hint ? [element("p", { className: "ed-hint" }, hint)] : []),
];
}

const MAX_FIELDS = 12;
const MAX_ENV = 20;

// The selector of the first input of field n (counting from 1), to put the cursor there after a rebuild.
function focusField(n) {
  return `.ed-fields .ed-field:nth-child(${n}) .ed-fname`;
}

// groupOptions: one option element for each group name (the list that the input of the group suggests).
function groupOptions(names) {
  const options = [];
  for (const name of names) options.push(element("option", { value: name }));
  return options;
}

// fieldEditors: the boxes of all input fields of the form.
function fieldEditors(env, form) {
  const editors = [];
  for (let index = 0; index < form.fields.length; index++) editors.push(fieldEditor(env, form, index));
  return editors;
}

// One input field of the task: its own box with the controls for its kind.
function fieldEditor(env, form, i) {
  const field = form.fields[i];
  function text(key, label, props = {}) {
    const input = element("input", { type: "text", value: field[key], spellcheck: false, ...props });
    input.addEventListener("input", function onInputInput() { field[key] = input.value; env.changed(); });
    return element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, label), input);
  }
  function rebuild(list, n) { form.fields = list; env.rebuild(n ? focusField(n) : ""); }
  const name = text("name", t("editFieldName"), { className: "ed-fname", maxLength: 40 });
  const type = element("select", {}, element("option", { value: "text" }, t("editFieldText")), element("option", { value: "choice" }, t("editFieldChoice")));
  type.value = field.type;
  type.addEventListener("change", function onTypeChange() { field.type = type.value; env.rebuild(""); });
  const box = element("fieldset", { className: "ed-field" },
    element("legend", {}, t("editFieldNo", i + 1)),
    element("div", { className: "ed-field-tools" },
      element("button", { type: "button", title: t("editUp"), disabled: i === 0, onclick: function onClick() { return rebuild(move(form.fields, i, -1), i); } }, "▲"),
      element("button", { type: "button", title: t("editDown"), disabled: i === form.fields.length - 1, onclick: function onClick() { return rebuild(move(form.fields, i, 1), i + 2); } }, "▼"),
      element("button", { type: "button", title: t("editRemove"), onclick: function onClick() { return rebuild(withoutIndex(form.fields, i), 0); } }, "✕")),
    name,
    text("label", t("editFieldLabel")),
    element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, t("editFieldType")), type));
  if (field.type === "text") {
    const required = element("input", { type: "checkbox", checked: field.required });
    required.addEventListener("change", function onRequiredChange() { field.required = required.checked; env.changed(); });
    const secret = element("input", { type: "checkbox", checked: field.secret });
    secret.addEventListener("change", function onSecretChange() { field.secret = secret.checked; if (field.secret) field.default = ""; env.rebuild(""); });
    if (!field.secret) box.append(text("default", t("editFieldDefault")));
    box.append(
      text("placeholder", t("editFieldPlaceholder")),
      text("pattern", t("editFieldPattern")),
      element("p", { className: "ed-hint" }, t("editFieldPatternHint")),
      element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, ""), element("label", {}, required, spaced(t("editFieldRequired")))),
      element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, ""), element("label", {}, secret, spaced(t("editFieldSecret")))),
      element("p", { className: "ed-hint" }, t("editFieldSecretHint", secretEnv(field.name || "NAME"))));
  } else {
    const sources = element("div", { className: "ed-choices", role: "radiogroup" });
    for (const [value, label] of [["list", t("editFieldFixed")], ["command", t("editFieldFrom")]]) {
      const radio = element("input", { type: "radio", name: `ed-source-${i}`, value, checked: field.source === value });
      radio.addEventListener("change", function onRadioChange() { field.source = value; env.rebuild(""); });
      sources.append(element("label", {}, radio, label));
    }
    box.append(text("default", t("editFieldDefault")), element("div", { className: "ed-row" }, element("span", { className: "ed-label" }, t("editFieldOptions")), sources));
    if (field.source === "command") {
      box.append(listEditor(env, { name: `from-${i}`, get: function getValue() { return field.optionsFrom; }, set: function setValue(list) { field.optionsFrom = list; }, add: t("editAddWord") }),
        element("p", { className: "ed-hint" }, t("editFieldFromHint")));
    } else {
      box.append(listEditor(env, { name: `options-${i}`, get: function getValue() { return field.options; }, set: function setValue(list) { field.options = list; }, add: t("editAddOption"), mono: false }));
    }
  }
  return box;
}

// renderEditorId shows the name of the task: a field for a new one, text for an old one.
export function renderEditorId(container, edit, env) {
  container.replaceChildren();
  const input = element("input", { type: "text", id: "ed-id", value: edit.id, spellcheck: false, maxLength: 64, disabled: !edit.isNew });
  input.addEventListener("input", function onInputInput() { edit.id = input.value; edit.idTouched = true; env.changed(); });
  container.append(...labelled(t("editId"), input, edit.isNew ? t("editIdHint") : ""));
}

// renderEditorBody builds the form (tab "form") or the text (tab "json"). env: { groups (names), tasks ([{ id, title }]
// that a flow may run), changed(), rebuild(selector) }.
export function renderEditorBody(container, edit, env) {
  container.replaceChildren();
  container.classList.toggle("json", edit.tab === "json");
  if (edit.tab === "json") {
    const area = element("textarea", { id: "ed-json", value: edit.text, spellcheck: false, wrap: "off", "aria-label": t("editTabJson") });
    area.addEventListener("input", function onAreaInput() { edit.text = area.value; env.changed(); });
    container.append(area);
    return;
  }
  const form = edit.form;
  function text(key, id, props = {}) {
    const input = element("input", { type: "text", id, value: form[key], ...props });
    input.addEventListener("input", function onInputInput() { form[key] = input.value; env.changed(); });
    return input;
  }

  // the basics
  const description = element("textarea", { id: "ed-description", rows: 2, value: form.description });
  description.addEventListener("input", function onDescriptionInput() { form.description = description.value; env.changed(); });
  const order = element("input", { type: "number", id: "ed-order", step: 1, value: form.order });
  order.addEventListener("input", function onOrderInput() { form.order = order.value; env.changed(); });
  const group = text("group", "ed-group", { list: "ed-groups" });
  container.append(
    element("datalist", { id: "ed-groups" }, groupOptions(env.groups)),
    ...labelled(t("editTitleLabel"), text("title", "ed-title")),
    ...labelled(t("editDescription"), description),
    ...labelled(t("editGroup"), group, t("editGroupHint")),
    ...labelled(t("editOrder"), order));

  // the kind
  const kinds = element("div", { className: "ed-choices", role: "radiogroup" });
  for (const [value, label] of [["command", t("editKindCommand")], ["flow", t("editKindFlow")]]) {
    const radio = element("input", { type: "radio", name: "ed-kind", value, checked: form.kind === value });
    radio.addEventListener("change", function onRadioChange() { form.kind = value; if (value === "flow" && form.steps.length === 0) form.steps = [""]; env.rebuild(""); });
    kinds.append(element("label", {}, radio, label));
  }
  container.append(element("fieldset", { className: "ed-sec" }, element("legend", {}, t("editKind")), kinds));

  if (form.kind === "flow") {
    container.append(element("fieldset", { className: "ed-sec" },
      element("legend", {}, t("editSteps")),
      element("p", { className: "ed-help" }, t("editStepsHelp")),
      listEditor(env, { name: "steps", get: function getValue() { return form.steps; }, set: function setValue(list) { form.steps = list; }, add: t("editAddStep"), options: env.tasks, numbered: true })));
  } else {
    const auto = element("input", { type: "checkbox", id: "ed-auto", checked: form.auto });
    auto.addEventListener("change", function onAutoChange() { form.auto = auto.checked; env.changed(); });
    const modes = element("div", { className: "ed-choices", role: "radiogroup" });
    for (const [value, label] of [["all", t("editModeAll")], ["systems", t("editModeSystems")]]) {
      const radio = element("input", { type: "radio", name: "ed-mode", value, checked: form.mode === value });
      radio.addEventListener("change", function onRadioChange() { form.mode = value; env.rebuild(""); });
      modes.append(element("label", {}, radio, label));
    }
    const command = element("fieldset", { className: "ed-sec" }, element("legend", {}, t("editCommand")), modes);
    if (form.mode === "all") {
      command.append(listEditor(env, { name: "words", get: function getValue() { return form.words; }, set: function setValue(list) { form.words = list; }, add: t("editAddWord") }));
    } else {
      for (const system of SYSTEMS) {
        command.append(element("div", { className: "ed-system" }, element("h4", {}, t(`editSystem_${system}`)),
          listEditor(env, { name: `words-${system}`, get: function getValue() { return form.systems[system]; }, set: function setValue(list) { form.systems[system] = list; }, add: t("editAddWord") })));
      }
    }
    command.append(element("p", { className: "ed-help" }, t("editCommandHelp")));
    container.append(element("div", { className: "ed-row" }, element("label", { className: "ed-label", htmlFor: "ed-auto" }, ""), element("label", {}, auto, spaced(t("editAuto")))), command);

    // the input fields
    const fields = element("div", { className: "ed-fields" }, fieldEditors(env, form));
    container.append(element("fieldset", { className: "ed-sec" },
      element("legend", {}, t("editFields")),
      element("p", { className: "ed-help" }, t("editFieldsHelp")),
      fields,
      element("button", { type: "button", className: "ed-add", disabled: form.fields.length >= MAX_FIELDS, onclick: function onClick() { form.fields = [...form.fields, emptyField()]; env.rebuild(focusField(form.fields.length)); } }, t("editAddField"))));

    // the environment
    const rows = element("div", { className: "ed-list ed-env", dataset: { list: "env" } });
    for (const [i, row] of form.env.entries()) {
      const name = element("input", { type: "text", value: row.name, placeholder: t("editEnvName"), spellcheck: false, "aria-label": numberedLabel(t("editEnvName"), i) });
      name.addEventListener("input", function onNameInput() { row.name = name.value; env.changed(); });
      const value = element("input", { type: "text", value: row.value, placeholder: t("editEnvValue"), spellcheck: false, "aria-label": numberedLabel(t("editEnvValue"), i) });
      value.addEventListener("input", function onValueInput() { row.value = value.value; env.changed(); });
      rows.append(element("div", { className: "ed-item" }, name, element("span", {}, "="), value,
        element("button", { type: "button", title: t("editRemove"), onclick: function onClick() { form.env = withoutIndex(form.env, i); env.rebuild(""); } }, "✕")));
    }
    rows.append(element("button", { type: "button", className: "ed-add", disabled: form.env.length >= MAX_ENV, onclick: function onClick() { form.env = [...form.env, { name: "", value: "" }]; env.rebuild(focusRow("env", form.env.length)); } }, t("editAddEnv")));
    container.append(element("fieldset", { className: "ed-sec" }, element("legend", {}, t("editEnv")), element("p", { className: "ed-help" }, t("editEnvHelp")), rows));

    // the exit codes that are fine
    const codes = element("input", { type: "text", id: "ed-okcodes", value: form.okCodes, placeholder: "1", spellcheck: false });
    codes.addEventListener("input", function onCodesInput() { form.okCodes = codes.value; env.changed(); });
    container.append(element("fieldset", { className: "ed-sec" }, element("legend", {}, t("editOkCodes")), element("p", { className: "ed-help" }, t("editOkCodesHelp")), codes));
  }

  // the condition
  container.append(element("fieldset", { className: "ed-sec" },
    element("legend", {}, t("editWhen")),
    element("p", { className: "ed-help" }, t("editWhenHelp")),
    element("h4", { className: "ed-help" }, t("editExists")),
    listEditor(env, { name: "exists", get: function getValue() { return form.exists; }, set: function setValue(list) { form.exists = list; }, add: t("editAddPath") }),
    element("h4", { className: "ed-help" }, t("editMissing")),
    listEditor(env, { name: "missing", get: function getValue() { return form.missing; }, set: function setValue(list) { form.missing = list; }, add: t("editAddPath") })));

  // what the form keeps without showing
  if (form.extra.length) container.append(element("p", { className: "ed-note" }, t("editExtra", extraKeys(form).join(", "))));
}
