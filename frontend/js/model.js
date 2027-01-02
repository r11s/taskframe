// model.js: what the window knows about tasks, without the page (so node can test it): groups for the list,
// the state of a task after a run, how long it took, which task the arrow keys reach.

// groupTasks puts the tasks under their groups, in the order of the groups (the parent first, its subgroups after it).
// Tasks without a group come first (name ""). A group is left out when neither it nor a group inside it has a task.
// Every group has: name (the whole name, like "Git/Commit"), title (the last part), parent, level (0 or 1), color,
// collapsed (closed at the start), tasks.
export function groupTasks(tasks, groups) {
  const known = new Map(groups.map(g => [g.name, {
    name: g.name, title: g.title ?? g.name, parent: g.parent ?? "", level: g.parent ? 1 : 0, color: g.color, collapsed: g.collapsed === true, tasks: [],
  }]));
  const loose = { name: "", title: "", parent: "", level: 0, color: "", tasks: [] };
  for (const task of tasks) {
    const target = task.group === "" ? loose : known.get(task.group);
    if (target) target.tasks.push(task);
    else loose.tasks.push(task);
  }
  const all = [loose, ...known.values()];
  return all.filter(g => g.tasks.length > 0 || all.some(c => c.parent === g.name && c.tasks.length > 0));
}

// openGroups: for every group whether it is open. What the person chose (saved: { name: true|false }) counts,
// else a group is open unless project.json says "collapsed". A Map name -> boolean.
export function openGroups(groups, saved) {
  const out = new Map();
  for (const group of groups) out.set(group.name, typeof saved?.[group.name] === "boolean" ? saved[group.name] : !group.collapsed);
  return out;
}

// isHidden: the tasks of a group are not in the list when the group, or the group it is inside, is closed.
export const isHidden = (group, open) => open.get(group.name) === false || (!!group.parent && open.get(group.parent) === false);

// visibleTasks: the tasks that the list shows, in its order (for the arrow keys).
export const visibleTasks = (groups, open) => groups.filter(g => !isHidden(g, open)).flatMap(g => g.tasks);

// neighbourVisible: the task that an arrow key reaches (delta -1 or +1) when closed groups are skipped. The selected
// task may itself be in a closed group; then the next visible one in that direction counts. The same one at the ends.
export function neighbourVisible(groups, open, current, delta) {
  const all = groups.flatMap(g => g.tasks.map(task => ({ id: task.id, shown: !isHidden(g, open) })));
  const visible = all.filter(x => x.shown);
  if (!visible.length) return current;
  const at = all.findIndex(x => x.id === current);
  if (at < 0) return visible[0].id;
  for (let i = at + delta; i >= 0 && i < all.length; i += delta) if (all[i].shown) return all[i].id;
  return all[at].shown ? current : visible[delta > 0 ? visible.length - 1 : 0].id;
}

// closedMark: what the head of a closed group shows of its tasks: "running", "fail" or "" (nothing to report); the names of marks.
// statuses: id -> status of the last run; tasks: the tasks of the group and of the groups inside it.
export function closedMark(tasks, statuses, running) {
  if (tasks.some(task => task.id === running)) return "running";
  if (tasks.some(task => statuses[task.id]?.kind === "failed")) return "fail";
  return "";
}

// pickTask: the task that is selected after loading: the one that was selected before, else the first one
// that can run, else the first.
export function pickTask(tasks, wanted) {
  if (tasks.some(t => t.id === wanted)) return wanted;
  const first = tasks.find(t => !t.problem) ?? tasks[0];
  return first ? first.id : "";
}

// visualOrder: the tasks as the list shows them (by group), for the arrow keys.
export const visualOrder = groups => groups.flatMap(group => group.tasks);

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
  const eligible = new Map(tasks.filter(task => !task.auto && !task.problem).map(task => [task.id, task]));
  const best = (Array.isArray(usage) ? usage : [])
    .filter(u => u && eligible.has(u.task) && Number.isFinite(u.count) && u.count >= 1)
    .map(u => ({ id: u.task, count: u.count, last: Number.isFinite(u.last) ? u.last : 0 }))
    .sort((a, b) => b.count - a.count || b.last - a.last)
    .slice(0, rules.max);
  const ids = new Set(best.map(e => e.id));
  const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
  return tasks.filter(task => ids.has(task.id)).sort((a, b) => collator.compare(a.title, b.title) || (a.id < b.id ? -1 : 1));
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
  const shown = command.replace(/\{([A-Za-z][A-Za-z0-9_]*)\}/g, (whole, name) => {
    if (!Object.hasOwn(values, name)) return whole;
    const value = String(values[name]);
    if (value !== "" && !/[\s"]/.test(value)) return value;
    const escaped = value.replaceAll('"', '\\"');
    return `"${escaped}"`;
  });
  const secrets = fields.filter(field => field.secret).map(secretItem);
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
  const two = n => String(n).padStart(2, "0");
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
export const autoDue = (status, now = Date.now(), minAge = 5000) => !status || !(status.at > 0) || now - status.at >= minAge;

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
  const out = String(text ?? "").replace(/\{([a-z][a-z.]*)\}/g, (whole, name) => {
    if (!vars || !Object.hasOwn(vars, name)) return whole;
    filled = true;
    return vars[name];
  });
  return filled ? out.replace(/ {2,}/g, " ").trim() : out;
}

// hasVariables: does a text have a {name} in it?
export const hasVariables = text => /\{[a-z][a-z.]*\}/.test(String(text ?? ""));

// defaultValues: the values of the fields of a task before the person types anything (variables filled in).
export const defaultValues = (fields, vars) => Object.fromEntries(fields.map(f => [f.name, fillVariables(f.default ?? "", vars)]));

// firstMissing: the first field that needs something and has nothing: a required text field, or a choice from a list
// that a command makes when the list is empty. Other choices always have a value.
export const firstMissing = (fields, values) =>
  fields.find(f => String(values[f.name] ?? "").trim() === "" && (f.type === "choice" ? f.optionsFrom?.length > 0 : f.required)) ?? null;

// --- Toolchains (the dialog "Add a toolchain") ---
// A plan is what Go says: { items: [{ id, title, description, group, flow, steps, command, problem, status
// ("new", "same", "different"), needs: [ids of new tasks that a flow brings along] }], newGroups, room }.
// "chosen" is the set of ids that the person ticked.

// tcText: a text of a toolchain in the language, else English, else "".
export const tcText = (texts, lang) => (texts && (texts[lang] || texts.en)) || "";

// tcUsable: can this task of a toolchain be added (it is new, and it works on this system)?
const tcUsable = item => item.status === "new" && !item.problem;

// tcDefaultChosen: at first all new tasks are ticked.
export const tcDefaultChosen = plan => new Set(plan.items.filter(tcUsable).map(item => item.id));

// tcImplied: the tasks that a ticked flow brings along (they are added even when not ticked themselves).
export function tcImplied(plan, chosen) {
  const byId = new Map(plan.items.map(item => [item.id, item]));
  const out = new Set();
  for (const id of chosen) {
    const item = byId.get(id);
    if (item?.flow && tcUsable(item)) for (const need of item.needs ?? []) out.add(need);
  }
  return out;
}

// tcEffective: everything that would be added: the ticked tasks and what the flows among them bring.
export function tcEffective(plan, chosen) {
  const usable = new Set(plan.items.filter(tcUsable).map(item => item.id));
  const out = new Set([...chosen].filter(id => usable.has(id)));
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
export const tcAddIds = (plan, chosen) => plan.items.filter(item => tcEffective(plan, chosen).has(item.id)).map(item => item.id);

// tcGroups: the tasks of the plan by group, in the order of the plan.
export function tcGroups(plan) {
  const groups = [];
  for (const item of plan.items) {
    let group = groups.find(g => g.name === item.group);
    if (!group) {
      group = { name: item.group, items: [] };
      groups.push(group);
    }
    group.items.push(item);
  }
  return groups;
}

// tcCounts: how many tasks would be added, are there already (same), or are there in another form (different).
export function tcCounts(plan, chosen) {
  const count = status => plan.items.filter(item => item.status === status).length;
  return { add: tcEffective(plan, chosen).size, same: count("same"), different: count("different") };
}

// tcSteps: the titles of the steps of a flow, in order (an id that the plan does not know is shown as it is).
export function tcSteps(plan, item) {
  const byId = new Map(plan.items.map(i => [i.id, i]));
  return (item.steps ?? []).map(id => byId.get(id)?.title ?? id);
}

// --- Making an own toolchain from the tasks of a project (the dialog "Make a toolchain") ---
// tasks: [{ id, title, group, steps, problem }] as the window has them; chosen: Set of the ticked ids.

// mkUsable: a task with a problem is not taken into a toolchain (the toolchain would not work).
const mkUsable = task => !task.problem;

// mkDefaultChosen: at first all tasks that work are ticked.
export const mkDefaultChosen = tasks => new Set(tasks.filter(mkUsable).map(task => task.id));

// mkImplied: the tasks that the ticked flows run, also those of flows among them (they come along).
export function mkImplied(tasks, chosen) {
  const byId = new Map(tasks.map(task => [task.id, task]));
  const out = new Set();
  const visit = id => {
    for (const step of byId.get(id)?.steps ?? []) {
      if (!out.has(step)) { out.add(step); visit(step); }
    }
  };
  for (const id of chosen) visit(id);
  return out;
}

// mkIds: what goes to Go, in the order of the list: the ticked tasks and what their flows run.
export function mkIds(tasks, chosen) {
  const implied = mkImplied(tasks, chosen);
  return tasks.filter(task => mkUsable(task) && (chosen.has(task.id) || implied.has(task.id))).map(task => task.id);
}
