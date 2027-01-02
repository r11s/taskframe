// taskform.js: the form of the task editor as data, and its conversion to and from the text of task.json. No page
// and no Go in here (tested with Node). What the form does not know (anything new) is kept in "extra" (and, for a
// field, in its own "extra") and written back unchanged, so editing a task never loses a part of it.

function clean(words) {
  return words.filter(function keepWord(word) { return word !== ""; });
}

export const SYSTEMS = ["windows", "linux", "darwin", "default"];

// The keys in the order the files have them; the rest follows in the order it came.
const KEYS = ["title", "description", "group", "order", "auto", "command", "steps", "fields", "env", "okCodes", "when"];

// The keys of a field in the order the files have them, and the ones the form can show (the rest stays in extra).
const FIELD_KEYS = ["name", "label", "type", "default", "placeholder", "required", "secret", "options", "optionsFrom", "pattern"];

export function emptyField() {
  return {
  name: "", label: "", type: "text", default: "", placeholder: "", required: false, secret: false, pattern: "",
  hadType: true, // a text field that had no "type" in the file gets none when it is written back
  source: "list", // for a choice: "list" (options) or "command" (optionsFrom)
  options: [""], optionsFrom: [""],
  extra: [], // [[key, value]] of the keys of this field that the form does not know
};
}

// emptyForm: the form of a new task, every field at its start value.
export function emptyForm() {
  return {
    title: "", description: "", group: "", order: "0", auto: false,
    kind: "command", mode: "all", words: [""], systems: { windows: [""], linux: [""], darwin: [""], default: [""] },
    steps: [], exists: [], missing: [],
    fields: [], env: [], okCodes: "", // env: [{ name, value }]; okCodes: the text "1, 2"
    extra: [], // [[key, value]] of the keys that the form does not know
    hadOrder: false,
  };
}

function isStrings(value) {
  return Array.isArray(value) && value.every(function everyItem(item) { return typeof item === "string"; });
}
function pathList(value) {
  return typeof value === "string" ? [value] : isStrings(value) ? value : null;
}

// fromObject makes the form from the parsed task.json. The answer is { form } or { error } (a text for the person)
// when something in the file has a shape that the form can not show; then the JSON tab is the way.
function fromObject(obj) {
  if (obj === null || typeof obj !== "object" || Array.isArray(obj)) return { error: "the file is not an object" };
  const form = emptyForm();
  const extra = [];
  for (const [key, value] of Object.entries(obj)) {
    switch (key) {
      case "title": case "description": case "group":
        if (typeof value !== "string") return { error: `"${key}" is not a text` };
        form[key] = value;
        break;
      case "order":
        if (!Number.isInteger(value)) return { error: '"order" is not a whole number' };
        form.order = String(value);
        form.hadOrder = true;
        break;
      case "auto":
        if (typeof value !== "boolean") return { error: '"auto" is not true or false' };
        form.auto = value;
        break;
      case "command":
        if (isStrings(value)) {
          form.mode = "all";
          form.words = value.length ? [...value] : [""];
        } else if (value && typeof value === "object" && !Array.isArray(value)) {
          form.mode = "systems";
          for (const [system, words] of Object.entries(value)) {
            if (!SYSTEMS.includes(system)) return { error: `"command" names an unknown system: ${system}` };
            if (!isStrings(words)) return { error: `"command": the words for ${system} are not a list of texts` };
            form.systems[system] = words.length ? [...words] : [""];
          }
        } else {
          return { error: '"command" is not a list of words' };
        }
        break;
      case "steps":
        if (!isStrings(value)) return { error: '"steps" is not a list of task names' };
        form.steps = [...value];
        form.kind = value.length ? "flow" : "command";
        break;
      case "when": {
        if (value === null || typeof value !== "object" || Array.isArray(value)) return { error: '"when" is not an object' };
        for (const [key, paths] of Object.entries(value)) {
          const list = pathList(paths);
          if ((key !== "exists" && key !== "missing") || !list) return { error: `"when": ${key} is not understood` };
          form[key] = [...list];
        }
        break;
      }
      case "fields": {
        const parsed = fieldsFromValue(value);
        if (parsed.error) return parsed;
        form.fields = parsed.fields;
        break;
      }
      case "env":
        if (value === null || typeof value !== "object" || Array.isArray(value)) return { error: '"env" is not an object' };
        for (const [name, entry] of Object.entries(value)) {
          if (typeof entry !== "string") return { error: `"env": the value of ${name} is not a text` };
          form.env.push({ name, value: entry });
        }
        break;
      case "okCodes":
        if (!Array.isArray(value) || !value.every(Number.isInteger)) return { error: '"okCodes" is not a list of whole numbers' };
        form.okCodes = value.join(", ");
        break;
      default:
        extra.push([key, value]);
    }
  }
  // a file with steps and a command (or fields, env, okCodes): they stay as they are (the check says that it is wrong)
  if (form.kind === "flow") {
    for (const key of ["command", "fields", "env", "okCodes"]) if (key in obj) extra.push([key, obj[key]]);
    const blank = emptyForm();
    Object.assign(form, { mode: "all", words: [""], systems: blank.systems, fields: [], env: [], okCodes: "" });
  }
  form.extra = extra;
  return { form };
}

const FIELD_TEXTS = ["name", "label", "type", "default", "placeholder", "pattern"];

// fieldsFromValue makes the fields of the form from the "fields" of the file: { fields } or { error }.
function fieldsFromValue(value) {
  if (!Array.isArray(value)) return { error: '"fields" is not a list' };
  const fields = [];
  for (const [i, item] of value.entries()) {
    const number = i + 1;
    const where = `field ${number}`;
    if (item === null || typeof item !== "object" || Array.isArray(item)) return { error: `${where} is not an object` };
    const field = emptyField();
    field.hadType = "type" in item;
    for (const [key, entry] of Object.entries(item)) {
      if (FIELD_TEXTS.includes(key)) {
        if (typeof entry !== "string") return { error: `${where}: "${key}" is not a text` };
        field[key] = entry;
      } else if (key === "required" || key === "secret") {
        if (typeof entry !== "boolean") return { error: `${where}: "${key}" is not true or false` };
        field[key] = entry;
      } else if (key === "options" || key === "optionsFrom") {
        if (!isStrings(entry)) return { error: `${where}: "${key}" is not a list of texts` };
        field[key] = entry.length ? [...entry] : [""];
        if (key === "optionsFrom" && entry.length) field.source = "command";
      } else {
        field.extra.push([key, entry]);
      }
    }
    if (field.type === "") field.type = "text";
    if (field.type !== "text" && field.type !== "choice") return { error: `${where}: the type "${field.type}" is not text or choice` };
    fields.push(field);
  }
  return { fields };
}

// fieldToObject makes the object of one field for task.json (what does not apply to its type is left out).
function fieldToObject(field) {
  const out = {};
  function put(key, value) { if (value !== "" && value !== undefined) out[key] = value; }
  put("name", field.name);
  put("label", field.label);
  if (field.type !== "text" || field.hadType) out.type = field.type;
  if (!field.secret || field.type !== "text") put("default", field.default); // a secret has no default: it would be written into the file
  if (field.type === "text") {
    put("placeholder", field.placeholder);
    if (field.required) out.required = true;
    if (field.secret) out.secret = true;
    if (field.pattern !== "") out.pattern = field.pattern;
  } else if (field.source === "command") {
    out.optionsFrom = clean(field.optionsFrom);
  } else {
    out.options = clean(field.options);
  }
  const extra = new Map(field.extra);
  const sorted = {};
  for (const key of FIELD_KEYS) {
    if (key in out) sorted[key] = out[key];
    else if (extra.has(key)) sorted[key] = extra.get(key);
  }
  for (const [key, value] of field.extra) if (!(key in sorted)) sorted[key] = value;
  return sorted;
}

// okCodesToValue: "1, 2" -> [1, 2]; a word that is no whole number stays as text, so that the check says what is wrong.
export function okCodesToValue(text) {
  return text.split(/[\s,;]+/).filter(Boolean).map(function mapWord(word) { return /^-?\d+$/.test(word) ? Number.parseInt(word, 10) : word; });
}

// fromText parses a text and makes the form: { form } or { error }.
export function fromText(text) {
  let obj;
  try { obj = JSON.parse(text); } catch (error) { return { error: String(error.message ?? error) }; }
  return fromObject(obj);
}

// toObject makes the object for task.json from the form, with the keys in the order of the files.
export function toObject(form) {
  const known = {};
  known.title = form.title;
  if (form.description !== "") known.description = form.description;
  if (form.group.trim() !== "") known.group = form.group.trim();
  const order = Number.parseInt(form.order, 10);
  if (Number.isInteger(order) && (order !== 0 || form.hadOrder)) known.order = order;
  const extraKeys = new Set(form.extra.map(function mapKey([key]) { return key; }));
  if (form.kind === "flow") {
    known.steps = clean(form.steps);
  } else {
    if (form.auto) known.auto = true;
    if (form.mode === "all") {
      const words = clean(form.words);
      if (words.length) known.command = words;
    } else {
      const bySystem = {};
      for (const system of SYSTEMS) {
        const words = clean(form.systems[system]);
        if (words.length) bySystem[system] = words;
      }
      if (Object.keys(bySystem).length) known.command = bySystem;
    }
  }
  if (form.kind !== "flow") {
    if (form.fields.length) known.fields = form.fields.map(fieldToObject);
    const env = {};
    for (const { name, value } of form.env) if (name.trim() !== "") env[name.trim()] = value;
    if (Object.keys(env).length) known.env = env;
    const codes = okCodesToValue(form.okCodes);
    if (codes.length) known.okCodes = codes;
  }
  const when = {};
  if (form.exists.some(function someExist(exist) { return exist !== ""; })) when.exists = form.exists.filter(function keepExist(exist) { return exist !== ""; });
  if (form.missing.some(function somePath(path) { return path !== ""; })) when.missing = form.missing.filter(function keepPath(path) { return path !== ""; });
  if (Object.keys(when).length) known.when = when;
  const out = {};
  for (const key of KEYS) {
    if (key in known) out[key] = known[key];
    else if (extraKeys.has(key)) out[key] = form.extra.find(function findK([k]) { return k === key; })[1];
  }
  for (const [key, value] of form.extra) if (!(key in out)) out[key] = value;
  return out;
}

export function toText(form) {
  return JSON.stringify(toObject(form));
}

// sameData: do two values say the same, whatever the order of the keys?
export function sameData(first, second) {
  function norm(value) {
    if (Array.isArray(value)) return value.map(norm);
    if (value && typeof value === "object") return Object.fromEntries(Object.keys(value).sort().map(function mapK(k) { return [k, norm(value[k])]; }));
    return value;
  }
  return JSON.stringify(norm(first)) === JSON.stringify(norm(second));
}

// slugify makes a task name from a title: "Mein Test (neu)" -> "mein-test-neu".
export function slugify(title) {
  const map = { ä: "ae", ö: "oe", ü: "ue", ß: "ss", é: "e", è: "e", à: "a", á: "a", ñ: "n", ç: "c" };
  const text = String(title).toLowerCase().replace(/[äöüßéèàáñç]/g, function replaceLetter(letter) { return map[letter]; }).replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40).replace(/-+$/g, "");
  return text || "task";
}

// A task name: the same rule as in Go (a folder of .tasks).
export function validId(id) {
  return /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(id);
}

// uniqueId: a name that no task has yet (slug, slug-2, slug-3 ...).
export function uniqueId(base, taken) {
  let id = base;
  for (let n = 2; taken.has(id); n++) id = `${base}-${n}`.slice(0, 64);
  return id;
}

// move: a copy of the list with the item at index i moved by delta (-1 up, +1 down); the same list when it can not move.
export function move(list, i, delta) {
  const j = i + delta;
  if (j < 0 || j >= list.length) return list;
  const copy = [...list];
  [copy[i], copy[j]] = [copy[j], copy[i]];
  return copy;
}

// withoutIndex: a copy of the list without the item at i.
export function withoutIndex(list, i) {
  return list.filter(function keepOthers(item, k) { return k !== i; });
}

// extraKeys: the names of the keys that the form keeps without showing them.
export function extraKeys(form) {
  return form.extra.map(function mapKey([key]) { return key; });
}
