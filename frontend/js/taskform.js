// taskform.js: the form of the task editor as data, and its conversion to and from the text of task.json. No page
// and no Go in here (tested with Node). What the form does not know (fields, env, anything new) is kept in "extra" and
// written back unchanged, so editing a task never loses a part of it.

export const SYSTEMS = ["windows", "linux", "darwin", "default"];

// The keys in the order the files have them; the rest follows in the order it came.
const KEYS = ["title", "description", "group", "order", "auto", "command", "steps", "fields", "env", "when"];

export function emptyForm() {
  return {
    title: "", description: "", group: "", order: "0", auto: false,
    kind: "command", mode: "all", words: [""], systems: { windows: [""], linux: [""], darwin: [""], default: [""] },
    steps: [], exists: [], missing: [],
    extra: [], // [[key, value]] of the keys that the form does not know
    hadOrder: false,
  };
}

const isStrings = value => Array.isArray(value) && value.every(item => typeof item === "string");
const pathList = value => (typeof value === "string" ? [value] : isStrings(value) ? value : null);

// fromObject makes the form from the parsed task.json. The answer is { form } or { error } (a text for the person)
// when something in the file has a shape that the form can not show; then the JSON tab is the way.
export function fromObject(obj) {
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
        for (const [k, v] of Object.entries(value)) {
          const list = pathList(v);
          if ((k !== "exists" && k !== "missing") || !list) return { error: `"when": ${k} is not understood` };
          form[k] = [...list];
        }
        break;
      }
      default:
        extra.push([key, value]);
    }
  }
  // a file with steps and a command: the command stays (the check will say that it is wrong)
  if (form.kind === "flow" && "command" in obj) {
    extra.push(["command", obj.command]);
    form.mode = "all";
    form.words = [""];
    form.systems = emptyForm().systems;
  }
  form.extra = extra;
  return { form };
}

// fromText parses a text and makes the form: { form } or { error }.
export function fromText(text) {
  let obj;
  try { obj = JSON.parse(text); } catch (error) { return { error: String(error.message ?? error) }; }
  return fromObject(obj);
}

const clean = words => words.filter(word => word !== "");

// toObject makes the object for task.json from the form, with the keys in the order of the files.
export function toObject(form) {
  const known = {};
  known.title = form.title;
  if (form.description !== "") known.description = form.description;
  if (form.group.trim() !== "") known.group = form.group.trim();
  const order = Number.parseInt(form.order, 10);
  if (Number.isInteger(order) && (order !== 0 || form.hadOrder)) known.order = order;
  const extraKeys = new Set(form.extra.map(([key]) => key));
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
  const when = {};
  if (form.exists.some(p => p !== "")) when.exists = form.exists.filter(p => p !== "");
  if (form.missing.some(p => p !== "")) when.missing = form.missing.filter(p => p !== "");
  if (Object.keys(when).length) known.when = when;
  const out = {};
  for (const key of KEYS) {
    if (key in known) out[key] = known[key];
    else if (extraKeys.has(key)) out[key] = form.extra.find(([k]) => k === key)[1];
  }
  for (const [key, value] of form.extra) if (!(key in out)) out[key] = value;
  return out;
}

export const toText = form => JSON.stringify(toObject(form));

// sameData: do two values say the same, whatever the order of the keys?
export function sameData(a, b) {
  const norm = value => {
    if (Array.isArray(value)) return value.map(norm);
    if (value && typeof value === "object") return Object.fromEntries(Object.keys(value).sort().map(k => [k, norm(value[k])]));
    return value;
  };
  return JSON.stringify(norm(a)) === JSON.stringify(norm(b));
}

// slugify makes a task name from a title: "Mein Test (neu)" -> "mein-test-neu".
export function slugify(title) {
  const map = { ä: "ae", ö: "oe", ü: "ue", ß: "ss", é: "e", è: "e", à: "a", á: "a", ñ: "n", ç: "c" };
  const text = String(title).toLowerCase().replace(/[äöüßéèàáñç]/g, c => map[c]).replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 40).replace(/-+$/g, "");
  return text || "task";
}

// A task name: the same rule as in Go (a folder of .tasks).
export const validId = id => /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/.test(id);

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
export const withoutIndex = (list, i) => list.filter((_, k) => k !== i);

// extraKeys: the names of the keys that the form keeps without showing them.
export const extraKeys = form => form.extra.map(([key]) => key);
