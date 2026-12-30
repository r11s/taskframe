// A stand-in for /wails/runtime.js: the window runs in a plain browser, the calls of backend.js are answered here.
// window.__s holds what the tests change (info, recent, handlers, calls); window.__emit sends an event to the window.
const s = (window.__s = { calls: [], listeners: {}, handlers: {} });
const info = {
  path: "/work/demo", name: "Demo Project", color: "#2f6fb3", notice: "", err: "", detail: "", hasTasks: true,
  groups: [{ name: "Git", color: "#2e8b6f" }, { name: "Release", color: "#b0485a" }],
  tasks: [
    { id: "log", title: "Log", description: "The last commits.", group: "Git", order: 0, command: "git log --oneline -15", problem: "", detail: "" },
    { id: "status", title: "Status", description: "", group: "Git", order: 1, command: "git status -sb", problem: "", detail: "" },
    { id: "build", title: "Build", description: "Builds the program for this system.", group: "Release", order: 0, command: 'powershell -File "C:/x y/build.ps1"', problem: "", detail: "" },
    { id: "broken", title: "Broken", description: "", group: "", order: 0, command: "", problem: "noCommand", detail: "" },
    { id: "init", title: "Init", description: "", group: "Git", order: -1, command: "git init", problem: "", detail: "", blocked: "exists", blockedPath: ".git" },
    { id: "plain", title: "Plain task", description: "No group.", group: "", order: 1, command: "echo hi", problem: "", detail: "" },
  ],
};
s.info = info;
s.recent = [{ path: "/work/demo", name: "Demo Project", color: "#2f6fb3" }, { path: "/work/other", name: "other", color: "#8250a8" }];
s.trusted = false;
s.handlers = {
  Version: () => "0.1.0 · test",
  Project: p => (p === "/work/demo" ? s.info : p === "/work/empty" ? { ...s.info, path: p, name: "empty", hasTasks: false, tasks: [], groups: [] } : { path: p, err: "notFound", detail: "no such folder" }),
  Recent: () => s.recent,
  Usage: () => (s.usage === undefined ? null : s.usage),
  LastRuns: () => (s.lastRuns === undefined ? null : s.lastRuns),
  Attach: () => null,
  OpenProject: p => (s.open ? s.open(p) : { navigate: true, path: p }),
  ChooseProject: () => ({ cancelled: true }),
  RunMany: (p, ids) => (!s.trusted ? { err: "untrusted", detail: s.trustDetail || "new", command: "git log" } : s.runError ? { err: s.runError, detail: "x" } : { run: 1, command: "git log" }),
  Variables: () => s.vars || { date: '2026-12-29', time: '14:03', datetime: '2026-12-29 14:03', branch: 'main', 'git.count': '2', 'git.files': 'app.js, view.js' },
  Choices: (p, id, f) => (s.choices ? s.choices(p, id, f) : { err: 'noField', options: [] }),
  Cancel: () => null,
  Trust: () => { s.trusted = true; return { err: "" }; },
  CreateExample: () => ({ err: "" }),
};
// Wails sends JSON: the record of a call is a copy, so that later changes of the arguments do not reach it.
export const Call = { ByName: async (name, ...args) => { s.calls.push(JSON.parse(JSON.stringify([name.replace("main.TaskService.", ""), ...args]))); const h = s.handlers[name.replace("main.TaskService.", "")]; return h ? h(...args) : null; } };
export const Events = { On(name, fn) { (s.listeners[name] ||= []).push(fn); } };
// What Go adds to the events: how the run ended (status: kind, code, ms, at). The tests send the plain events.
function statusFor(name, d) {
  if (d.status || (name !== "task:done" && name !== "seq:done")) return d;
  const at = Date.now();
  if (name === "task:done") return { ...d, status: { kind: d.cancelled ? "cancelled" : d.code === 0 ? "done" : "failed", code: d.code, ms: d.ms, at } };
  const kind = d.stopped === "" ? "done" : d.stopped === "failed" ? "failed" : d.stopped === "cancelled" ? "cancelled" : "startFailed";
  return { ...d, status: { kind, code: kind === "done" ? 0 : kind === "failed" ? d.code : -1, ms: d.ms ?? 0, at } };
}
window.__emit = (name, data) => (s.listeners[name] || []).forEach(f => f({ data: statusFor(name, data) }));
