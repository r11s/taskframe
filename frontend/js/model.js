// model.js: what the window knows about tasks, without the page (so node can test it): groups for the list,
// the state of a task after a run, how long it took, which task the arrow keys reach.

// hasId: is there an item with this id in the list?
export function hasId(list, id) {
  for (const item of list) {
    if (item.id === id) return true;
  }
  return false;
}

// findById: the item with this id, or undefined.
export function findById(list, id) {
  for (const item of list) {
    if (item.id === id) return item;
  }
  return undefined;
}

// firstWithoutProblem: the first item that has no problem, or undefined.
export function firstWithoutProblem(list) {
  for (const item of list) {
    if (!item.problem) return item;
  }
  return undefined;
}

// idsOf: the ids of the items, in the order of the list.
export function idsOf(list) {
  const ids = [];
  for (const item of list) ids.push(item.id);
  return ids;
}

// mapById: the items of the list by their id (a Map).
function mapById(list) {
  const byId = new Map();
  for (const item of list) byId.set(item.id, item);
  return byId;
}

// holdsTasks: the group has a task, or a group inside it has one.
function holdsTasks(group, all) {
  if (group.tasks.length > 0) return true;
  for (const child of all) {
    if (child.parent === group.name && child.tasks.length > 0) return true;
  }
  return false;
}

// groupTasks puts the tasks under their groups, in the order of the groups (the parent first, its subgroups after it).
// Tasks without a group come first (name ""). A group is left out when neither it nor a group inside it has a task.
// Every group has: name (the whole name, like "Git/Commit"), title (the last part), parent, level (0 or 1), color,
// collapsed (closed at the start), tasks.
export function groupTasks(tasks, groups) {
  const known = new Map();
  for (const group of groups) {
    known.set(group.name, {
      name: group.name, title: group.title ?? group.name, parent: group.parent ?? "", level: group.parent ? 1 : 0, color: group.color, collapsed: group.collapsed === true, tasks: [],
    });
  }
  const loose = { name: "", title: "", parent: "", level: 0, color: "", tasks: [] };
  for (const task of tasks) {
    const target = task.group === "" ? loose : known.get(task.group);
    if (target) target.tasks.push(task);
    else loose.tasks.push(task);
  }
  const all = [loose, ...known.values()];
  const kept = [];
  for (const group of all) {
    if (holdsTasks(group, all)) kept.push(group);
  }
  return kept;
}

// openGroups: for every group whether it is open. What the person chose (saved: { name: true|false }) counts,
// else a group is open unless project.json says "collapsed". A Map name -> boolean.
export function openGroups(groups, saved) {
  const out = new Map();
  for (const group of groups) out.set(group.name, typeof saved?.[group.name] === "boolean" ? saved[group.name] : !group.collapsed);
  return out;
}

// isHidden: the tasks of a group are not in the list when the group, or the group it is inside, is closed.
export function isHidden(group, open) {
  return open.get(group.name) === false || (!!group.parent && open.get(group.parent) === false);
}

// visibleTasks: the tasks that the list shows, in its order (for the arrow keys).
export function visibleTasks(groups, open) {
  const tasks = [];
  for (const group of groups) {
    if (!isHidden(group, open)) tasks.push(...group.tasks);
  }
  return tasks;
}

// neighbourVisible: the task that an arrow key reaches (delta -1 or +1) when closed groups are skipped. The selected
// task may itself be in a closed group; then the next visible one in that direction counts. The same one at the ends.
export function neighbourVisible(groups, open, current, delta) {
  const all = [];
  for (const group of groups) {
    const shown = !isHidden(group, open);
    for (const task of group.tasks) all.push({ id: task.id, shown });
  }
  const visible = [];
  let at = -1;
  for (const [index, entry] of all.entries()) {
    if (entry.shown) visible.push(entry);
    if (at < 0 && entry.id === current) at = index;
  }
  if (!visible.length) return current;
  if (at < 0) return visible[0].id;
  for (let i = at + delta; i >= 0 && i < all.length; i += delta) if (all[i].shown) return all[i].id;
  return all[at].shown ? current : visible[delta > 0 ? visible.length - 1 : 0].id;
}

// closedMark: what the head of a closed group shows of its tasks: "running", "fail" or "" (nothing to report); the names of marks.
// statuses: id -> status of the last run; tasks: the tasks of the group and of the groups inside it.
export function closedMark(tasks, statuses, running) {
  if (hasId(tasks, running)) return "running";
  for (const task of tasks) {
    if (statuses[task.id]?.kind === "failed") return "fail";
  }
  return "";
}

// pickTask: the task that is selected after loading: the one that was selected before, else the first one
// that can run, else the first.
export function pickTask(tasks, wanted) {
  if (hasId(tasks, wanted)) return wanted;
  let first = tasks[0];
  for (const task of tasks) {
    if (!task.problem) {
      first = task;
      break;
    }
  }
  return first ? first.id : "";
}

// visualOrder: the tasks as the list shows them (by group), for the arrow keys.
export function visualOrder(groups) {
  const tasks = [];
  for (const group of groups) tasks.push(...group.tasks);
  return tasks;
}

// formatDuration: "340 ms", "3.4 s", "12 s", "1 min 5 s", "1 h 2 min". decimal: "." or ",".
export function formatDuration(millis, decimal = ".") {
  if (!(millis >= 0)) return "";
  if (millis < 1000) {
    const rounded = Math.round(millis);
    return `${rounded} ms`;
  }
  if (millis < 10000) {
    const tenths = (millis / 1000).toFixed(1).replace(".", decimal);
    return `${tenths} s`;
  }
  const seconds = Math.round(millis / 1000);
  if (seconds < 60) return `${seconds} s`;
  if (seconds < 3600) {
    const minutes = Math.floor(seconds / 60);
    const rest = seconds % 60;
    return rest ? `${minutes} min ${rest} s` : `${minutes} min`;
  }
  const hours = Math.floor(seconds / 3600);
  const minutesLeft = Math.floor((seconds % 3600) / 60);
  return minutesLeft ? `${hours} h ${minutesLeft} min` : `${hours} h`;
}

// The list of favorites fills itself: the tasks that the person started most often, for good (what was favorite half a
// year ago is still it when the project is taken up again).
export const FAVORITES = { max: 5 }; // at most 5 tasks

// favoriteTasks picks the favorites out of tasks (the tasks of the project in the order of the list) from the use that
// Go kept (backend.usage: [{ task, count, last }]). A task counts that is there, has no problem and does not start by
// itself (auto: its starts say nothing); a task that was never started is no favorite. The most started come first when
// there are more than rules.max; the same number: the one started last. The answer is sorted by title (not by the
// count): which tasks are in it changes now and then, but the order stays something the person can find a task by. The answer is in the order of tasks, so that the list does not jump about.
export function favoriteTasks(tasks, usage, rules = FAVORITES) {
  const eligible = new Map();
  for (const task of tasks) {
    if (!task.auto && !task.problem) eligible.set(task.id, task);
  }
  const used = [];
  for (const entry of Array.isArray(usage) ? usage : []) {
    if (!entry || !eligible.has(entry.task) || !Number.isFinite(entry.count) || entry.count < 1) continue;
    used.push({ id: entry.task, count: entry.count, last: Number.isFinite(entry.last) ? entry.last : 0 });
  }
  const best = used.sort(byUse).slice(0, rules.max);
  const ids = new Set(idsOf(best));
  const picked = [];
  for (const task of tasks) {
    if (ids.has(task.id)) picked.push(task);
  }
  return picked.sort(byTitle);
}

// byUse orders the use of tasks: the most started first, the same number: the one started last.
function byUse(left, right) {
  return right.count - left.count || right.last - left.last;
}

const TITLE_ORDER = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

// byTitle orders tasks by their title (numbers as numbers, no difference of case), then by id.
function byTitle(left, right) {
  return TITLE_ORDER.compare(left.title, right.title) || (left.id < right.id ? -1 : 1);
}

// statusOf is the state of a task or flow from how Go says it ended: { kind, code, ms, at }. Go works this out once, for the
// events "task:done" and "seq:done" (their field status) and for what it keeps (backend.lastRuns); the window only checks it.
// kind: "done", "failed", "cancelled" or "startFailed" (a flow that could not go on: locked, no permission, could not
// start). at: when it ended (milliseconds since 1970). null if there is none or it cannot be used (the file may have
// been edited).
export function statusOf(run) {
  if (!run || typeof run !== "object") return null;
  if (!["done", "failed", "cancelled", "startFailed"].includes(run.kind)) return null;
  const { code, ms: duration, at } = run;
  if (!Number.isFinite(code) || !Number.isFinite(duration) || !Number.isFinite(at) || duration < 0 || at <= 0) return null;
  return { kind: run.kind, code, ms: duration, at };
}

// agoParts says how long ago something was, as the key of a text and a number: ["agoNow"], ["agoMin", 5], ["agoHour", 3],
// ["agoDay", 2]. A time in the future (the clocks differ a little) is "now".
export function agoParts(millis) {
  const minutes = Math.floor(Math.max(0, millis) / 60000);
  if (minutes < 1) return ["agoNow"];
  if (minutes < 60) return ["agoMin", minutes];
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return ["agoHour", hours];
  return ["agoDay", Math.floor(hours / 24)];
}

// SECRET_STARS stands for the value of a secret field wherever the window shows that there is one: always ten
// stars, so that not even the length is told.
export const SECRET_STARS = "**********";

// secretEnv is the environment variable that a secret field reaches the program in (the same as tasks.SecretEnv in Go).
export function secretEnv(name) {
  const upper = String(name).toUpperCase();
  return `TASKFRAME_SECRET_${upper}`;
}

// secretItem: the line "VARIABLE=**********" that shows a secret field without its value.
function secretItem(field) {
  const variable = secretEnv(field.name);
  return `${variable}=${SECRET_STARS}`;
}

// showCommand is the command of a task as it stood when it ran: the names of its fields replaced by what was typed,
// a value with blanks in quotes. (For the person to read; Go runs the words as they are.) A secret field is not in the
// command; the line says only which variable carries it: [TASKFRAME_SECRET_PASS=**********].
export function showCommand(command, values = {}, fields = []) {
  const shown = command.replace(/\{([A-Za-z][A-Za-z0-9_]*)\}/g, function replaceWhole(whole, name) {
    if (!Object.hasOwn(values, name)) return whole;
    const value = String(values[name]);
    if (value !== "" && !/[\s"]/.test(value)) return value;
    const escaped = value.replaceAll('"', '\\"');
    return `"${escaped}"`;
  });
  const secrets = [];
  for (const field of fields) {
    if (field.secret) secrets.push(secretItem(field));
  }
  const list = secrets.join(" ");
  return secrets.length ? `${shown}  [${list}]` : shown;
}

// The mark of a state in the list: "" (never run), "running", "ok", "fail", "stop".
export function markOf(status, running) {
  if (running) return "running";
  if (!status) return "";
  return { done: "ok", failed: "fail", cancelled: "stop" }[status.kind] || "";
}

// formatStamp: date and time of a moment, as the person reads them: "29.12.2026 14:32:05" (de) or
// "2026-12-29 14:32:05" (en), in the local time. "" for a moment that is not known.
export function formatStamp(millis, language = "en") {
  if (!(millis > 0)) return "";
  const date = new Date(millis);
  function two(n) {
    return String(n).padStart(2, "0");
  }
  const year = date.getFullYear();
  const month = two(date.getMonth() + 1);
  const dayOfMonth = two(date.getDate());
  const hours = two(date.getHours());
  const minutes = two(date.getMinutes());
  const seconds = two(date.getSeconds());
  const day = language === "de" ? `${dayOfMonth}.${month}.${year}` : `${year}-${month}-${dayOfMonth}`;
  return `${day} ${hours}:${minutes}:${seconds}`;
}

// autoDue: a task that starts by itself (auto) runs when it is selected, unless it ended less than minAge ms ago:
// then the output of that run is still good. status: the last result of the task or null.
export function autoDue(status, now = Date.now(), minAge = 5000) {
  return !status || !(status.at > 0) || now - status.at >= minAge;
}

// projectUrl: the address a window loads for a project.
export function projectUrl(path) {
  const encoded = encodeURIComponent(path);
  return `/?project=${encoded}`;
}

// projectOfSearch: the project in the address of the page ("" if none).
export function projectOfSearch(search) {
  return new URLSearchParams(search).get("project") || "";
}

// fillVariables puts the values of the variables into a text: "{date} {git.files}" -> "2026-12-29 a.js, b.js". A
// name that is not a variable stays as it is. When something was filled in, blanks are tidied (an empty variable leaves
// no double blank and none at the ends).
export function fillVariables(text, vars) {
  let filled = false;
  const out = String(text ?? "").replace(/\{([a-z][a-z.]*)\}/g, function replaceWhole(whole, name) {
    if (!vars || !Object.hasOwn(vars, name)) return whole;
    filled = true;
    return vars[name];
  });
  return filled ? out.replace(/ {2,}/g, " ").trim() : out;
}

// hasVariables: does a text have a {name} in it?
export function hasVariables(text) {
  return /\{[a-z][a-z.]*\}/.test(String(text ?? ""));
}

// defaultValues: the values of the fields of a task before the person types anything (variables filled in).
export function defaultValues(fields, vars) {
  const values = {};
  for (const field of fields) values[field.name] = fillVariables(field.default ?? "", vars);
  return values;
}

// firstMissing: the first field that needs something and has nothing: a required text field, or a choice from a list
// that a command makes when the list is empty. Other choices always have a value.
export function firstMissing(fields, values) {
  for (const field of fields) {
    if (String(values[field.name] ?? "").trim() !== "") continue;
    if (field.type === "choice" ? field.optionsFrom?.length > 0 : field.required) return field;
  }
  return null;
}

// --- Toolchains (the dialog "Add a toolchain") ---
// A plan is what Go says: { items: [{ id, title, description, group, flow, steps, command, problem, status
// ("new", "same", "different"), needs: [ids of new tasks that a flow brings along] }], newGroups, room }.
// "chosen" is the set of ids that the person ticked.

// tcText: a text of a toolchain in the language, else English, else "".
export function tcText(texts, lang) {
  return (texts && (texts[lang] || texts.en)) || "";
}

// tcUsable: can this task of a toolchain be added (it is new, and it works on this system)?
function tcUsable(item) {
  return item.status === "new" && !item.problem;
}

// tcDefaultChosen: at first all new tasks are ticked.
export function tcDefaultChosen(plan) {
  return usableIds(plan);
}

// usableIds: the ids of the tasks of the plan that can be added.
function usableIds(plan) {
  const ids = new Set();
  for (const item of plan.items) {
    if (tcUsable(item)) ids.add(item.id);
  }
  return ids;
}

// tcImplied: the tasks that a ticked flow brings along (they are added even when not ticked themselves).
export function tcImplied(plan, chosen) {
  const byId = mapById(plan.items);
  const out = new Set();
  for (const id of chosen) {
    const item = byId.get(id);
    if (item?.flow && tcUsable(item)) for (const need of item.needs ?? []) out.add(need);
  }
  return out;
}

// tcEffective: everything that would be added: the ticked tasks and what the flows among them bring.
export function tcEffective(plan, chosen) {
  const usable = usableIds(plan);
  const out = new Set();
  for (const id of chosen) {
    if (usable.has(id)) out.add(id);
  }
  for (const id of tcImplied(plan, chosen)) if (usable.has(id)) out.add(id);
  return out;
}

// tcToggle: the set with id ticked or not (a new set).
export function tcToggle(chosen, id, ticked) {
  const next = new Set(chosen);
  if (ticked) next.add(id);
  else next.delete(id);
  return next;
}

// tcAddIds: the ids to send to Go, in the order of the plan.
export function tcAddIds(plan, chosen) {
  const effective = tcEffective(plan, chosen);
  const ids = [];
  for (const item of plan.items) {
    if (effective.has(item.id)) ids.push(item.id);
  }
  return ids;
}

// tcGroups: the tasks of the plan by group, in the order of the plan.
export function tcGroups(plan) {
  const groups = [];
  const byName = new Map();
  for (const item of plan.items) {
    let group = byName.get(item.group);
    if (!group) {
      group = { name: item.group, items: [] };
      groups.push(group);
      byName.set(item.group, group);
    }
    group.items.push(item);
  }
  return groups;
}

// tcCounts: how many tasks would be added, are there already (same), or are there in another form (different).
export function tcCounts(plan, chosen) {
  function count(status) {
    let found = 0;
    for (const item of plan.items) {
      if (item.status === status) found++;
    }
    return found;
  }
  return { add: tcEffective(plan, chosen).size, same: count("same"), different: count("different") };
}

// tcSteps: the titles of the steps of a flow, in order (an id that the plan does not know is shown as it is).
export function tcSteps(plan, item) {
  const byId = mapById(plan.items);
  const titles = [];
  for (const id of item.steps ?? []) titles.push(byId.get(id)?.title ?? id);
  return titles;
}

// --- Making an own toolchain from the tasks of a project (the dialog "Make a toolchain") ---
// tasks: [{ id, title, group, steps, problem }] as the window has them; chosen: Set of the ticked ids.

// mkUsable: a task with a problem is not taken into a toolchain (the toolchain would not work).
function mkUsable(task) {
  return !task.problem;
}

// mkDefaultChosen: at first all tasks that work are ticked.
export function mkDefaultChosen(tasks) {
  const ids = new Set();
  for (const task of tasks) {
    if (mkUsable(task)) ids.add(task.id);
  }
  return ids;
}

// mkImplied: the tasks that the ticked flows run, also those of flows among them (they come along).
export function mkImplied(tasks, chosen) {
  const byId = mapById(tasks);
  const out = new Set();
  function visit(id) {
    for (const step of byId.get(id)?.steps ?? []) {
      if (!out.has(step)) { out.add(step); visit(step); }
    }
  }
  for (const id of chosen) visit(id);
  return out;
}

// mkIds: what goes to Go, in the order of the list: the ticked tasks and what their flows run.
export function mkIds(tasks, chosen) {
  const implied = mkImplied(tasks, chosen);
  const ids = [];
  for (const task of tasks) {
    if (mkUsable(task) && (chosen.has(task.id) || implied.has(task.id))) ids.push(task.id);
  }
  return ids;
}
