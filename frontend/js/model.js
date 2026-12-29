// model.js: what the window knows about tasks, without the page (so node can test it): groups for the list,
// the state of a task after a run, how long it took, which task the arrow keys reach.

// groupTasks puts the tasks under their groups, in the order of the groups. Tasks without a group come first
// (name ""). Groups without a task are left out.
export function groupTasks(tasks, groups) {
  const known = new Map(groups.map(g => [g.name, { name: g.name, color: g.color, tasks: [] }]));
  const loose = { name: "", color: "", tasks: [] };
  for (const task of tasks) {
    const target = task.group === "" ? loose : known.get(task.group);
    if (target) target.tasks.push(task);
    else loose.tasks.push(task);
  }
  return [loose, ...known.values()].filter(g => g.tasks.length > 0);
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

// endStatus is the state of a task after the "task:done" event of Go: { kind, code, ms }.
// kind: "done" (code 0), "failed", "cancelled".
export function endStatus(done) {
  if (done.cancelled) return { kind: "cancelled", code: done.code, ms: done.ms };
  return { kind: done.code === 0 ? "done" : "failed", code: done.code, ms: done.ms };
}

// The mark of a state in the list: "" (never run), "running", "ok", "fail", "stop".
export function markOf(status, running) {
  if (running) return "running";
  if (!status) return "";
  return { done: "ok", failed: "fail", cancelled: "stop" }[status.kind] || "";
}

// projectUrl: the address a window loads for a project.
export const projectUrl = path => "/?project=" + encodeURIComponent(path);

// projectOfSearch: the project in the address of the page ("" if none).
export function projectOfSearch(search) {
  return new URLSearchParams(search).get("project") || "";
}

// defaultValues: the values of the fields of a task before the person types anything.
export const defaultValues = fields => Object.fromEntries(fields.map(f => [f.name, f.default ?? ""]));

// firstMissing: the first required text field with nothing in it (or null). A choice always has a value.
export const firstMissing = (fields, values) =>
  fields.find(f => f.required && f.type !== "choice" && String(values[f.name] ?? "").trim() === "") ?? null;
