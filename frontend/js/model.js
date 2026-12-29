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
  for (const g of groups) out.set(g.name, typeof saved?.[g.name] === "boolean" ? saved[g.name] : !g.collapsed);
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

// neighbour: the id of the task that an arrow key reaches (delta -1 or +1), the same one at the ends.
export function neighbour(tasks, current, delta) {
  if (!tasks.length) return "";
  const at = tasks.findIndex(t => t.id === current);
  if (at < 0) return tasks[0].id;
  return tasks[Math.max(0, Math.min(tasks.length - 1, at + delta))].id;
}

// visualOrder: the tasks as the list shows them (by group), for the arrow keys.
export const visualOrder = groups => groups.flatMap(g => g.tasks);

// formatDuration: "340 ms", "3.4 s", "12 s", "1 min 5 s", "1 h 2 min". decimal: "." or ",".
export function formatDuration(ms, decimal = ".") {
  if (!(ms >= 0)) return "";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  if (ms < 10000) return `${(ms / 1000).toFixed(1).replace(".", decimal)} s`;
  const seconds = Math.round(ms / 1000);
  if (seconds < 60) return `${seconds} s`;
  if (seconds < 3600) {
    const s = seconds % 60;
    return s ? `${Math.floor(seconds / 60)} min ${s} s` : `${Math.floor(seconds / 60)} min`;
  }
  const m = Math.floor((seconds % 3600) / 60);
  return m ? `${Math.floor(seconds / 3600)} h ${m} min` : `${Math.floor(seconds / 3600)} h`;
}

// endStatus is the state of a task after the "task:done" event of Go: { kind, code, ms, at }.
// kind: "done" (code 0), "failed", "cancelled". at: when it ended (milliseconds since 1970).
export function endStatus(done, now = Date.now()) {
  if (done.cancelled) return { kind: "cancelled", code: done.code, ms: done.ms, at: now };
  return { kind: done.code === 0 ? "done" : "failed", code: done.code, ms: done.ms, at: now };
}

// seqStatus is the state of a flow after the "seq:done" event of Go: like endStatus; a sequence that could not go on
// (locked, no permission, could not start) is "startFailed".
export function seqStatus(end, now = Date.now()) {
  if (end.stopped === "") return { kind: "done", code: 0, ms: end.ms, at: now };
  if (end.stopped === "failed") return { kind: "failed", code: end.code, ms: end.ms, at: now };
  if (end.stopped === "cancelled") return { kind: "cancelled", code: -1, ms: end.ms, at: now };
  return { kind: "startFailed", code: -1, ms: end.ms, at: now };
}

// agoParts says how long ago something was, as the key of a text and a number: ["agoNow"], ["agoMin", 5], ["agoHour", 3],
// ["agoDay", 2]. A time in the future (the clocks differ a little) is "now".
export function agoParts(ms) {
  const minutes = Math.floor(Math.max(0, ms) / 60000);
  if (minutes < 1) return ["agoNow"];
  if (minutes < 60) return ["agoMin", minutes];
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return ["agoHour", hours];
  return ["agoDay", Math.floor(hours / 24)];
}

// showCommand is the command of a task as it stood when it ran: the names of its fields replaced by what was typed,
// a value with blanks in quotes. (For the person to read; Go runs the words as they are.)
export function showCommand(command, values = {}) {
  return command.replace(/\{([A-Za-z][A-Za-z0-9_]*)\}/g, (whole, name) => {
    if (!Object.hasOwn(values, name)) return whole;
    const value = String(values[name]);
    return value === "" || /[\s"]/.test(value) ? `"${value.replaceAll('"', '\\"')}"` : value;
  });
}

// The mark of a state in the list: "" (never run), "running", "ok", "fail", "stop".
export function markOf(status, running) {
  if (running) return "running";
  if (!status) return "";
  return { done: "ok", failed: "fail", cancelled: "stop" }[status.kind] || "";
}

// formatStamp: date and time of a moment, as the person reads them: "29.12.2026 14:32:05" (de) or
// "2026-12-29 14:32:05" (en), in the local time. "" for a moment that is not known.
export function formatStamp(ms, language = "en") {
  if (!(ms > 0)) return "";
  const d = new Date(ms);
  const two = n => String(n).padStart(2, "0");
  const day = language === "de" ? `${two(d.getDate())}.${two(d.getMonth() + 1)}.${d.getFullYear()}` : `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())}`;
  return `${day} ${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}`;
}

// autoDue: a task that starts by itself (auto) runs when it is selected, unless it ended less than minAge ms ago:
// then the output of that run is still good. status: the last result of the task or null.
export const autoDue = (status, now = Date.now(), minAge = 5000) => !status || !(status.at > 0) || now - status.at >= minAge;

// projectUrl: the address a window loads for a project.
export const projectUrl = path => "/?project=" + encodeURIComponent(path);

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
