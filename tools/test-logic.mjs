// Tests of the logic in frontend/js that needs no window:  node tools/test-logic.mjs
// The texts (i18n.js), colors (color.js), output (output.js), the state of tasks (model.js), the forms (taskform.js) and
// the contract with Go (the calls and events of backend.js against the Go code).
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");
const js = path.join(root, "frontend", "js");
const load = name => import(pathToFileURL(path.join(js, name)));
const { texts, t, setLanguage } = await load("i18n.js");
const color = await load("color.js");
const { createOutputBuffer, stripAnsi, MAX_LINES } = await load("output.js");
const model = await load("model.js");
const form = await load("taskform.js");
let checks = 0;
const ok = (value, message) => { assert.ok(value, message); checks++; };
const eq = (actual, expected, message) => { assert.deepEqual(actual, expected, message); checks++; };

// ---------- Texts ----------

const keys = language => Object.keys(texts[language]).sort();
eq(keys("de"), keys("en"), "German and English have the same keys");
const placeholders = text => [...text.matchAll(/\{(\d+)\}/g)].map(m => m[1]).sort();
for (const key of Object.keys(texts.de)) {
  ok(texts.de[key].trim() !== "" && texts.en[key].trim() !== "", `empty text: ${key}`);
  eq(placeholders(texts.de[key]), placeholders(texts.en[key]), `placeholders differ: ${key}`);
}

// Every text that the code asks for with t("name") exists.
const used = new Set();
for (const file of readdirSync(js).filter(name => name.endsWith(".js"))) {
  const source = readFileSync(path.join(js, file), "utf8");
  for (const m of source.matchAll(/\bt\("([A-Za-z0-9_]+)"\s*[,)]/g)) used.add(m[1]);
}
// Every module imports what it uses from the others (a missing import only shows when that line runs).
{
  const files = readdirSync(js).filter(name => name.endsWith(".js") && name !== "backend.js");
  const sources = new Map(files.map(file => [file, readFileSync(path.join(js, file), "utf8")]));
  const offers = new Map();
  for (const [file, source] of sources) {
    for (const m of source.matchAll(/^export (?:async )?(?:function|const|let|class) ([\w$]+)/gm)) offers.set(m[1], [...(offers.get(m[1]) ?? []), file]);
  }
  const bare = source => source
    .replace(/\/\*[\s\S]*?\*\//g, "")
    .replace(/\/\/[^\n]*/g, "")
    .replace(/"(?:\\.|[^"\\\n])*"/g, '""')
    .replace(/'(?:\\.|[^'\\\n])*'/g, "''")
    .replace(/`(?:\\.|[^`\\])*`/g, m => [...m.matchAll(/\$\{([^}]*)\}/g)].map(x => x[1]).join(" ; "));
  for (const [file, source] of sources) {
    const code = bare(source);
    const imported = new Set([...source.matchAll(/^import \{([^}]*)\}/gm)].flatMap(m => m[1].split(",").map(x => x.trim().split(" as ").pop())));
    for (const [name, where] of offers) {
      if (where.includes(file) || imported.has(name)) continue;
      const pattern = name === "$" ? "(?<![\\w$.])\\$\\(" : `(?<![\\w$.-])${name}(?![\\w$-])(?!\\s*:(?!:))`;
      const used = new RegExp(pattern).test(code) || (name !== "$" && new RegExp(`\\.\\.\\.${name}\\b`).test(code));
      // A parameter or a local variable of that name is not the import.
      const local = new RegExp(`(?:\\b(?:const|let|var)\\s+(?:\\{[^}]*)?\\b${name}\\b|\\([^()]*\\b${name}\\b[^()]*\\)\\s*=>|(?<![\\w$.])${name}\\s*=>|\\bfunction\\s*\\w*\\([^)]*\\b${name}\\b)`).test(code);
      ok(!used || local, `${file} uses ${name} (from ${where.join(", ")}) without importing it`);
    }
  }
}

// The texts that index.html asks for (data-i18n and data-i18n-title) exist too, and each key is asked for only once per element.
const page = readFileSync(path.join(root, "frontend", "index.html"), "utf8");
for (const m of page.matchAll(/\bdata-i18n(?:-title)?="([A-Za-z0-9_]+)"/g)) used.add(m[1]);
ok(used.size > 20, "found the texts the code uses");
for (const key of used) ok(key in texts.de, `t("${key}") is used but missing`);

// Texts that are put together: err_<code> for the codes of Go, problem_<code> for the problems of a task.
const goCodes = new Set();
// all Go files of the program (not the tests)
function goFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap(entry => {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) return goFiles(full);
    return entry.name.endsWith(".go") && !entry.name.endsWith("_test.go") ? [full] : [];
  });
}
const goSources = ["internal", "cmd"].flatMap(dir => goFiles(path.join(root, dir)));
for (const file of goSources) {
  for (const m of readFileSync(file, "utf8").matchAll(/\bErr:\s*"(\w+)"/g)) goCodes.add(m[1]);
}
ok(goCodes.size >= 8, "found the error codes in the Go files");
for (const code of goCodes) {
  if (["untrusted", "exists"].includes(code)) continue; // the window handles these by itself
  ok(`err_${code}` in texts.de, `missing: err_${code}`);
}
const tasksDir = path.join(root, "internal", "tasks");
const project = readdirSync(tasksDir).filter(name => name.endsWith(".go") && !name.endsWith("_test.go")).map(name => readFileSync(path.join(tasksDir, name), "utf8")).join("\n");
for (const code of ["badJson", "noCommand", "badCommand", "badWhen", "badFields", "badEnv", "badSteps"]) ok(`problem_${code}` in texts.de, `missing: problem_${code}`);
for (const key of ["stepsLabel", "stepRunning", "stepNever", "agoNow", "agoMin", "agoHour", "agoDay"]) ok(key in texts.de, `missing: ${key}`);
for (const code of ["failed", "cancelled", "blocked", "untrusted", "startFailed", "busy"]) ok(`seqStopped_${code}` in texts.de, `missing: seqStopped_${code}`);
const sequenceGo = readFileSync(path.join(root, "internal", "app", "sequence.go"), "utf8");
for (const code of ["failed", "cancelled", "blocked", "untrusted"]) ok(sequenceGo.includes(`"${code}"`), `Go does not use ${code} in a sequence`);
for (const code of ["fieldRequired", "badValue"]) ok(`err_${code}` in texts.de, `missing: err_${code}`);
ok(readFileSync(path.join(root, "internal", "tasks", "fields.go"), "utf8").includes('"fieldRequired"'), "Go does not use fieldRequired");
for (const kind of ["noCommand", "badCommand"]) ok(project.includes(`"${kind}"`), `Go does not use ${kind}`);

setLanguage("de");
eq(t("statusDone", "3 s"), "Fertig in 3 s", "the placeholder is filled in");
setLanguage("en");
eq(t("statusFailed", 2, "5 s"), "Failed (code 2) after 5 s", "placeholders in English");
for (const kind of ["exists", "missing"]) ok(`blocked_${kind}` in texts.de && `blocked_${kind}` in texts.en, `missing: blocked_${kind}`);
for (const kind of ["exists", "missing"]) ok(project.includes(`"${kind}"`), `Go does not use ${kind}`);
eq(t("nope"), "nope", "an unknown key is shown as it is");
setLanguage("de");

// ---------- Colors ----------

eq(color.isHex("#2f6fb3"), true, "hex color");
for (const bad of ["", "red", "#fff", "#12345g", "2f6fb3", null, undefined, 5]) eq(color.isHex(bad), false, `not a color: ${bad}`);
ok(Math.abs(color.contrast("#000000", "#ffffff") - 21) < 0.01, "black on white is 21");
ok(Math.abs(color.contrast("#777777", "#777777") - 1) < 0.001, "the same color is 1");
eq(color.textOn("#ffffff"), "#111111", "dark text on white");
eq(color.textOn("#000000"), "#ffffff", "white text on black");
eq(color.textOn("#2f6fb3"), "#ffffff", "white text on blue");
eq(color.textOn("#ffd54f"), "#111111", "dark text on yellow");
eq(color.textOn("nonsense"), "#111111", "a wrong color gives dark text");
// The palette of Go: text on every color has a contrast of at least 4.5.
ok(project.includes('"TASKFRAME_SECRET_"') && project.includes('json:"secret"'), "Go: the secret variable and the field");
const palette = [...project.matchAll(/"(#[0-9a-f]{6})"/g)].map(m => m[1]);
ok(palette.length === 10, "found the palette");
for (const c of palette) ok(color.contrast(color.textOn(c), c) >= 4.5, `contrast of text on ${c}`);

// ---------- Output ----------

eq(stripAnsi("\x1b[31mred\x1b[0m \x1b]0;title\x07ok \x1b[2K\x1b[1G."), "red ok .", "control codes are removed");
{
  const b = createOutputBuffer();
  b.push("one\ntw");
  b.push("o\r\nthree");
  eq(b.text(), "one\ntwo\nthree", "pieces are put together");
  b.push("\n");
  eq(b.text(), "one\ntwo\nthree\n", "a finished line ends with a newline");
}
{
  const b = createOutputBuffer();
  b.push("10%\r50%\r100%\ndone\n");
  eq(b.text(), "100%\ndone\n", "a carriage return writes over the line");
  b.push("a\r\nb\n");
  eq(b.text(), "100%\ndone\na\nb\n", "\\r\\n is a line end");
}
{
  const b = createOutputBuffer();
  b.push("x\x1b[3");
  b.push("1mred\x1b");
  b.push("[0m\n");
  eq(b.text(), "xred\n", "a control code in two pieces");
  b.push("end\x1b[");
  b.finish();
  ok(b.text().startsWith("xred\nend"), "an unfinished code at the end does not hang");
}
{
  const b = createOutputBuffer(10);
  for (let i = 0; i < 25; i++) b.push(`line ${i}\n`);
  eq(b.lines.length, 10, "only the last lines are kept");
  eq(b.dropped, 15, "cut lines are counted");
  eq(b.lines[0], "line 15", "the first kept line");
  b.clear();
  ok(b.empty && b.dropped === 0 && b.text() === "", "clear");
  ok(MAX_LINES >= 1000, "a sensible limit");
}

// ---------- Tasks ----------

const task = (id, group = "") => ({ id, title: id, group });
const groups = [{ name: "Git", color: "#111111" }, { name: "Check", color: "#222222" }, { name: "Empty", color: "#333333" }];
const grouped = model.groupTasks([task("a"), task("b", "Check"), task("c", "Git"), task("d", "Other"), task("e", "Git")], groups);
eq(grouped.map(g => [g.name, g.tasks.map(x => x.id)]), [["", ["a", "d"]], ["Git", ["c", "e"]], ["Check", ["b"]]], "groups in order, loose first, empty ones left out");
eq(model.groupTasks([], groups), [], "no tasks, no groups");
eq(model.visualOrder(grouped).map(x => x.id), ["a", "d", "c", "e", "b"], "the order of the list");
{
  // groups inside groups: the parent has a heading even without tasks of its own; a group without tasks is left out
  const tree = [
    { name: "Git", title: "Git", parent: "", color: "#1" },
    { name: "Git/Commit", title: "Commit", parent: "Git", color: "#1" },
    { name: "Git/Status", title: "Status", parent: "Git", color: "#1" },
    { name: "Git/Empty", title: "Empty", parent: "Git", color: "#1" },
    { name: "Check", title: "Check", parent: "", color: "#2" },
    { name: "Unused", title: "Unused", parent: "", color: "#3" },
  ];
  const result = model.groupTasks([task("a", "Git/Commit"), task("b", "Git/Status"), task("c", "Check"), task("d", "Git/Commit"), task("e")], tree);
  eq(result.map(g => g.name), ["", "Git", "Git/Commit", "Git/Status", "Check"], "headings, parents first");
  eq(result.map(g => g.level), [0, 0, 1, 1, 0], "levels");
  eq(result.find(g => g.name === "Git").tasks, [], "a parent without tasks of its own");
  eq(result.find(g => g.name === "Git/Commit").tasks.map(x => x.id), ["a", "d"], "tasks of a subgroup");
  eq(result.find(g => g.name === "Git/Commit").title, "Commit", "the title of a subgroup");
  eq(model.visualOrder(result).map(x => x.id), ["e", "a", "d", "b", "c"], "the order of the list with subgroups");
  eq(model.groupTasks([task("x", "Nowhere/Sub")], tree).map(g => g.name), [""], "an unknown group is shown with the loose tasks");
}
const flat = model.visualOrder(grouped);
eq(model.pickTask(flat, "c"), "c", "the wanted task");
eq(model.pickTask(flat, "gone"), "a", "else the first");
eq(model.pickTask([], "x"), "", "none");
eq(model.pickTask([{ id: "p", problem: "noCommand" }, { id: "q", problem: "" }], ""), "q", "the first task that can run");
eq(model.pickTask([{ id: "p", problem: "noCommand" }], ""), "p", "only tasks with problems: the first");

eq(model.defaultValues([{ name: "a", default: "x" }, { name: "b" }]), { a: "x", b: "" }, "default values");
eq(model.defaultValues([]), {}, "no fields, no values");
const req = [{ name: "m", required: true, type: "text" }, { name: "c", required: true, type: "choice" }, { name: "o", type: "text" }];
eq(model.firstMissing(req, { m: "  ", c: "", o: "" })?.name, "m", "a blank required text is missing");
eq(model.firstMissing(req, { m: "x", c: "", o: "" }), null, "a choice always has a value; optional fields may be empty");
eq(model.firstMissing(req, {})?.name, "m", "nothing typed");
eq(model.firstMissing([], {}), null, "no fields");
eq(model.formatDuration(0), "0 ms", "0");
eq(model.formatDuration(340), "340 ms", "ms");
eq(model.formatDuration(3400), "3.4 s", "one decimal");
eq(model.formatDuration(3400, ","), "3,4 s", "German decimal sign");
eq(model.formatDuration(12400), "12 s", "seconds");
eq(model.formatDuration(65000), "1 min 5 s", "minutes");
eq(model.formatDuration(120000), "2 min", "full minutes");
eq(model.formatDuration(3720000), "1 h 2 min", "hours");
eq(model.formatDuration(7200000), "2 h", "full hours");
eq(model.formatDuration(-1), "", "no negative time");

// The favorites fill themselves from how often each task was started.
{
  const task = (id, extra = {}) => ({ id, title: id, ...extra });
  const tasks = ["a", "b", "c", "d", "e", "f", "g", "auto", "bad"].map(id => task(id, id === "auto" ? { auto: true } : id === "bad" ? { problem: "noCommand" } : {}));
  const use = (id, count, last = 1000) => ({ task: id, count, last });
  const ids = list => list.map(x => x.id).join("");
  const fav = (usage, rules) => ids(model.favoriteTasks(tasks, usage, rules));
  eq(fav([]), "", "favorites: no use");
  eq(fav(undefined), "", "favorites: use missing");
  eq(fav([use("c", 2), use("a", 3)]), "ac", "favorites: by title, not by count");
  eq(fav([use("a", 1), use("b", 2)]), "ab", "favorites: a task started once counts");
  {
    const titled = [task("x1", { title: "Zeta" }), task("x2", { title: "alpha" }), task("x3", { title: "Beta 10" }), task("x4", { title: "Beta 9" }), task("x5", { title: "Ärger" }), task("x6", { title: "alpha" })];
    eq(ids(model.favoriteTasks(titled, titled.map(x => use(x.id, 1)), { max: 6 })), "x2x6x5x4x3x1", "favorites: sorted by title, without case, numbers as numbers, the same title by id");
    eq(ids(model.favoriteTasks(titled, [use("x1", 5), use("x2", 4)], { max: 6 })), "x2x1", "favorites: by title whatever the use");
  }
  eq(fav([use("a", 0), use("b", 1), { task: "c", count: -2, last: 5 }]), "b", "favorites: a task that was never started is no favorite");
  eq(fav(["a", "b", "c", "d", "e", "f"].map((id, i) => use(id, 2 + i))), "bcdef", "favorites: at most five, the most started");
  eq(fav(["a", "b", "c", "d", "e", "f"].map((id, i) => use(id, 3, 1000 + (i === 2 ? 0 : i)))), "abdef", "favorites: the same number: the one started last");
  eq(fav([use("a", 4, 1)]), "a", "favorites: there is no age: what was used long ago stays");
  eq(fav([use("auto", 9), use("bad", 9), use("gone", 9)]), "", "favorites: no auto task, no task with a problem, no task that is not there");
  eq(fav([null, 5, "x", {}, { task: "a" }, { count: 3 }, { task: "a", count: "3" }, { task: "a", count: NaN }, use("a", 2)]), "a", "favorites: wrong entries are ignored");
  eq(fav([{ task: "a", count: 3 }]), "a", "favorites: a missing time is no reason to leave a task out");
  eq(fav(["a", "b", "c"].map((id, i) => use(id, 3 - i)), { max: 2 }), "ab", "favorites: the rules are the ones given");
  eq(model.FAVORITES, { max: 5 }, "favorites: the rules");
}
// How a run ended, from Go (the field status of the events, and backend.lastRuns): used as it is, or not at all. The window
// does not work it out itself.
eq(model.statusOf({ kind: "done", code: 0, ms: 5, at: 99 }), { kind: "done", code: 0, ms: 5, at: 99 }, "status: done");
eq(model.statusOf({ kind: "failed", code: 2, ms: 0, at: 1, extra: "x" }), { kind: "failed", code: 2, ms: 0, at: 1 }, "status: only the known fields");
for (const kind of ["cancelled", "startFailed"]) eq(model.statusOf({ kind, code: -1, ms: 1, at: 1 })?.kind, kind, "status: " + kind);
for (const bad of [null, undefined, "x", 5, {}, { kind: "running", code: 0, ms: 1, at: 1 }, { kind: "done", code: 0, ms: 1, at: 0 },
  { kind: "done", code: 0, ms: -1, at: 1 }, { kind: "done", code: "0", ms: 1, at: 1 }, { kind: "done", code: 0, ms: NaN, at: 1 }, { kind: "done", ms: 1, at: 1 }]) {
  eq(model.statusOf(bad), null, "status: not usable: " + JSON.stringify(bad));
}
eq(model.agoParts(5000), ["agoNow"], "just now");
eq(model.agoParts(-5000), ["agoNow"], "a clock that is a little ahead");
eq(model.agoParts(5 * 60000 + 1), ["agoMin", 5], "minutes");
eq(model.agoParts(3 * 3600000), ["agoHour", 3], "hours");
eq(model.agoParts(49 * 3600000), ["agoDay", 2], "days");
eq(model.showCommand("git commit -m {message} -- {path} {project}", { message: "fix the list", path: "." }), 'git commit -m "fix the list" -- . {project}', "the command as it ran");
eq(model.secretEnv("pass"), "TASKFRAME_SECRET_PASS", "the variable of a secret field");
eq(model.SECRET_STARS, "**********", "ten stars");
eq(model.showCommand("deploy.sh {user}", { user: "rainer", pass: "Hunter2" }, [{ name: "user" }, { name: "pass", secret: true }]), "deploy.sh rainer  [TASKFRAME_SECRET_PASS=**********]", "a secret shows as ten stars and never as its value");
eq(model.showCommand("a {x}", { x: "1" }, [{ name: "x" }]), "a 1", "no secret, no note");
eq(model.showCommand("echo {x}", { x: "" }), 'echo ""', "an empty value");
eq(model.showCommand("echo {x}", { x: 'a"b' }), 'echo "a\\"b"', "a quote in a value");
eq([model.markOf(null, false), model.markOf({ kind: "done" }, false), model.markOf({ kind: "failed" }, false), model.markOf({ kind: "cancelled" }, false), model.markOf({ kind: "done" }, true)], ["", "ok", "fail", "stop", "running"], "marks");

eq(model.projectUrl("C:\\Users\\a b\\p&q"), "/?project=C%3A%5CUsers%5Ca%20b%5Cp%26q", "the address of a project");
eq(model.projectOfSearch(model.projectUrl("/home/x y/p").slice(1)), "/home/x y/p", "the project from the address");
eq(model.projectOfSearch(""), "", "no project");

// --- Closed groups ---
{
  const made = model.groupTasks([{ id: "a", group: "G" }], [{ name: "G", title: "G", parent: "", color: "#000000", collapsed: true }]);
  eq(made.find(g => g.name === "G").collapsed, true, "groupTasks keeps collapsed");
  const tasksOf = (...ids) => ids.map(id => ({ id }));
  const gs = [
    { name: "Check", parent: "", collapsed: false, tasks: tasksOf("vet") },
    { name: "Git", parent: "", tasks: [] },
    { name: "Git/Settings", parent: "Git", collapsed: true, tasks: tasksOf("config") },
    { name: "Git/Commit", parent: "Git", tasks: tasksOf("add", "commit") },
  ];
  const open = model.openGroups(gs, {});
  eq([...open], [["Check", true], ["Git", true], ["Git/Settings", false], ["Git/Commit", true]], "collapsed from project.json");
  eq(model.openGroups(gs, { "Git/Settings": true, Check: false }).get("Git/Settings"), true, "the person's choice beats the default");
  eq(model.openGroups(gs, { Check: "yes" }).get("Check"), true, "a saved value that is no boolean is ignored");
  eq(model.visibleTasks(gs, open).map(x => x.id), ["vet", "add", "commit"], "closed group hides its tasks");
  const git = new Map(open).set("Git", false);
  eq(model.visibleTasks(gs, git).map(x => x.id), ["vet"], "a closed parent hides the groups inside");
  eq(model.neighbourVisible(gs, open, "vet", 1), "add", "arrow down skips the closed group");
  eq(model.neighbourVisible(gs, open, "add", -1), "vet", "arrow up skips the closed group");
  eq(model.neighbourVisible(gs, open, "commit", 1), "commit", "the same at the end");
  eq(model.neighbourVisible(gs, open, "config", 1), "add", "from a task in a closed group: the next visible");
  eq(model.neighbourVisible(gs, open, "config", -1), "vet", "and the one before");
  eq(model.neighbourVisible(gs, open, "gone", 1), "vet", "an unknown task: the first visible");
  eq(model.neighbourVisible(gs, new Map([["Check", false], ["Git", false]]), "vet", 1), "vet", "nothing visible: stay");
  eq(model.closedMark(tasksOf("a", "b"), {}, "b"), "running", "a task runs");
  eq(model.closedMark(tasksOf("a", "b"), { a: { kind: "failed" }, b: { kind: "done" } }, ""), "fail", "a task failed");
  eq(model.closedMark(tasksOf("a"), { a: { kind: "done" } }, ""), "", "nothing to report");
}


// --- Date and time above the output; tasks that start by themselves ---
{
  const at = new Date(2026, 11, 29, 14, 3, 7).getTime();
  eq(model.formatStamp(at, "de"), "29.12.2026 14:03:07", "date and time, German");
  eq(model.formatStamp(at, "en"), "2026-12-29 14:03:07", "date and time, English");
  eq(model.formatStamp(0, "de"), "", "no moment");
  eq(model.formatStamp(undefined, "de"), "", "unknown moment");
  eq(model.autoDue(null, 1000), true, "never run: due");
  eq(model.autoDue({ kind: "done", at: 1000 }, 3000), false, "ended 2 s ago: still fresh");
  eq(model.autoDue({ kind: "done", at: 1000 }, 6000), true, "ended 5 s ago: due");
  eq(model.autoDue({ kind: "failed", at: 1000 }, 2000), false, "also after a failure");
  eq(model.autoDue({ kind: "startFailed" }, 2000), true, "a status without a time: due");
}

// --- Variables in defaults and lists from commands ---
{
  const vars = { date: "2026-12-29", time: "14:03", branch: "main", "git.files": "a.js, b.js +2", "git.count": "4" };
  eq(model.fillVariables("{date} {time} {git.files}", vars), "2026-12-29 14:03 a.js, b.js +2", "variables filled in");
  eq(model.fillVariables("on {branch}: {git.count} files", vars), "on main: 4 files", "more than one kind");
  eq(model.fillVariables("{date} {git.files}", { date: "d", "git.files": "" }), "d", "an empty variable leaves no blank");
  eq(model.fillVariables("{unknown} {date}", vars), "{unknown} 2026-12-29", "a name that is no variable stays");
  eq(model.fillVariables("{date}", {}), "{date}", "no values yet: stays as it is");
  eq(model.fillVariables("plain  text ", vars), "plain  text ", "no variable: not touched");
  eq(model.fillVariables("{constructor} {toString}", vars), "{constructor} {toString}", "names of Object are no variables");
  eq(model.fillVariables(undefined, vars), "", "no text");
  eq(model.hasVariables("a {date} b"), true, "has a variable");
  eq(model.hasVariables("a {Date} b {x y}"), false, "no variable");
  const fields = [{ name: "message", default: "{date} {git.files}" }, { name: "scope", default: "local" }];
  eq(model.defaultValues(fields, vars), { message: "2026-12-29 a.js, b.js +2", scope: "local" }, "defaults with variables");
  eq(model.defaultValues(fields), { message: "{date} {git.files}", scope: "local" }, "defaults without values");
  const list = { name: "branch", type: "choice", optionsFrom: ["git", "branch"], options: [] };
  eq(model.firstMissing([list], { branch: "" })?.name, "branch", "an empty list from a command: missing");
  eq(model.firstMissing([list], { branch: "main" }), null, "a value from the list");
  eq(model.firstMissing([{ name: "mode", type: "choice", options: ["a", "b"] }], { mode: "" }), null, "a fixed choice is never missing");
}

// ---------- Toolchains (the dialog) ----------

{
  const item = (id, extra = {}) => ({ id, title: id.toUpperCase(), description: "", group: "G", flow: false, steps: [], command: "run " + id, problem: "", status: "new", needs: [], ...extra });
  const plan = {
    items: [
      item("a"), item("b"), item("c", { status: "same" }), item("d", { status: "different" }), item("e", { problem: "noCommand" }),
      item("flow", { flow: true, steps: ["a", "c"], command: "", needs: ["a"] }),
      item("other", { group: "H" }),
    ],
    newGroups: ["G", "H"], room: 100,
  };
  eq([...model.tcDefaultChosen(plan)], ["a", "b", "flow", "other"], "tc: all new and usable tasks are ticked at first");
  eq([...model.tcImplied(plan, new Set(["flow"]))], ["a"], "tc: a flow brings the new tasks it needs");
  eq([...model.tcImplied(plan, new Set(["b"]))], [], "tc: a plain task brings nothing");
  eq([...model.tcEffective(plan, new Set(["flow"]))].sort(), ["a", "flow"], "tc: effective = ticked + implied");
  eq([...model.tcEffective(plan, new Set(["c", "d", "e"]))], [], "tc: same, different and problem tasks are never added");
  eq(model.tcAddIds(plan, new Set(["other", "flow"])), ["a", "flow", "other"], "tc: ids in the order of the plan");
  eq([...model.tcToggle(new Set(["a"]), "b", true)].sort(), ["a", "b"], "tc: toggle on");
  eq([...model.tcToggle(new Set(["a", "b"]), "b", false)], ["a"], "tc: toggle off");
  const before = new Set(["a"]);
  model.tcToggle(before, "x", true);
  eq([...before], ["a"], "tc: toggle does not change the old set");
  eq(model.tcGroups(plan).map(g => [g.name, g.items.length]), [["G", 6], ["H", 1]], "tc: groups in the order of the plan");
  eq(model.tcCounts(plan, new Set(["b"])), { add: 1, same: 1, different: 1 }, "tc: counts");
  eq(model.tcSteps(plan, plan.items[5]), ["A", "C"], "tc: the titles of the steps");
  eq(model.tcSteps(plan, item("x", { flow: true, steps: ["zzz"] })), ["zzz"], "tc: an unknown step is shown as its id");
  eq(model.tcText({ de: "Hallo", en: "Hello" }, "de"), "Hallo", "tc: text in German");
  eq(model.tcText({ en: "Hello" }, "de"), "Hello", "tc: English as the fallback");
  eq(model.tcText(undefined, "de"), "", "tc: no text");
}

// ---------- Making a toolchain from a project ----------

{
  const tasks = [
    { id: "a", title: "A", steps: [] },
    { id: "b", title: "B", steps: [] },
    { id: "bad", title: "Bad", steps: [], problem: "badCommand" },
    { id: "f", title: "F", steps: ["a", "g"] },
    { id: "g", title: "G", steps: ["b"] },
  ];
  eq([...model.mkDefaultChosen(tasks)], ["a", "b", "f", "g"], "mk: at first all tasks that work are ticked");
  eq([...model.mkImplied(tasks, new Set(["f"]))].sort(), ["a", "b", "g"], "mk: a flow brings its steps, also those of a flow among them");
  eq(model.mkIds(tasks, new Set(["f"])), ["a", "b", "f", "g"], "mk: the ids in the order of the list");
  eq(model.mkIds(tasks, new Set(["b"])), ["b"], "mk: one task");
  eq(model.mkIds(tasks, new Set(["bad"])), [], "mk: a task with a problem is never sent");
  eq(model.mkIds(tasks, new Set()), [], "mk: nothing ticked");
  eq([...model.mkImplied([{ id: "x", steps: ["y"] }, { id: "y", steps: ["x"] }], new Set(["x"]))].sort(), ["x", "y"], "mk: flows that run each other do not loop forever");
}

// ---------- The form of the task editor ----------

{
  const text = `{
    "title": "Commit", "description": "Saves.", "group": "Git/Commit", "order": 2,
    "command": ["git", "commit", "-m", "{message}"],
    "fields": [{ "name": "message", "required": true }],
    "env": { "A": "1" },
    "when": { "exists": ".git" },
    "future": { "x": [1, 2] }
  }`;
  const { form: f, error } = form.fromText(text);
  ok(!error, "form: the file is understood");
  eq([f.title, f.group, f.order, f.kind, f.mode, f.words, f.exists, f.missing], ["Commit", "Git/Commit", "2", "command", "all", ["git", "commit", "-m", "{message}"], [".git"], []], "form: the parts");
  eq(form.extraKeys(f), ["future"], "form: what it does not know is kept");
  eq([f.fields.length, f.fields[0].name, f.fields[0].required, f.fields[0].type, f.env], [1, "message", true, "text", [{ name: "A", value: "1" }]], "form: fields and env are shown");
  const back = form.toObject(f);
  eq(Object.keys(back), ["title", "description", "group", "order", "command", "fields", "env", "when", "future"], "form: the keys come in the order of the files");
  ok(form.sameData(back, { ...JSON.parse(text), fields: [{ name: "message", required: true }], when: { exists: [".git"] } }), "form: nothing is lost on the way back");
  // a secret field: the flag goes through the form, and a secret has no default in the file
  {
    const secretText = '{"title":"D","command":["d.sh"],"fields":[{"name":"pass","label":"Password","default":"x","required":true,"secret":true}]}';
    const parsed = form.fromText(secretText).form;
    eq(parsed.fields[0].secret, true, "form: secret is read");
    eq(form.toObject(parsed).fields[0], { name: "pass", label: "Password", required: true, secret: true }, "form: a secret is written without a default");
    eq(form.fromText('{"title":"D","command":["d.sh"],"fields":[{"name":"p","secret":"yes"}]}').error !== undefined, true, "form: secret must be true or false");
    eq(form.toObject(form.fromText('{"title":"D","command":["d.sh"],"fields":[{"name":"p","default":"a"}]}').form).fields[0], { name: "p", default: "a" }, "form: a plain field keeps its default");
  }
  eq(form.toObject({ ...f, auto: true }).auto, true, "form: auto");
  eq(Object.keys(form.toObject({ ...f, auto: true })).slice(3, 6), ["order", "auto", "command"], "form: auto stands before the command");

  // flows
  const flow = form.fromText('{"title":"Save","steps":["add","commit"],"when":{"missing":[".x"]}}').form;
  eq([flow.kind, flow.steps, flow.missing], ["flow", ["add", "commit"], [".x"]], "form: a flow");
  eq(form.toObject(flow), { title: "Save", steps: ["add", "commit"], when: { missing: [".x"] } }, "form: a flow goes back");
  eq(form.toObject({ ...flow, auto: true }).auto, undefined, "form: a flow is never auto");
  const odd = form.fromText('{"title":"X","steps":["a"],"command":["b"]}').form;
  eq(form.toObject(odd), { title: "X", steps: ["a"], command: ["b"] }, "form: a flow with a command keeps it (the check says it is wrong)");
  eq(form.toObject({ ...flow, kind: "command", words: ["echo", "", "hi"] }).command, ["echo", "hi"], "form: empty words are dropped");

  // commands per system
  const sys = form.fromText('{"title":"B","command":{"windows":["cmd","/c"],"default":["sh"]}}').form;
  eq([sys.mode, sys.systems.windows, sys.systems.default, sys.systems.linux], ["systems", ["cmd", "/c"], ["sh"], [""]], "form: per system");
  eq(form.toObject(sys).command, { windows: ["cmd", "/c"], default: ["sh"] }, "form: per system goes back, empty systems are left out");
  eq(form.toObject({ ...sys, mode: "all", words: ["x"] }).command, ["x"], "form: back to one command");

  // omitted values
  const blank = form.emptyForm();
  blank.title = "T";
  eq(form.toObject(blank), { title: "T" }, "form: an empty form has only the title");
  eq(form.toObject({ ...blank, words: ["go", "test"], group: " Check ", order: "3", description: "d", exists: ["go.mod", ""] }),
    { title: "T", description: "d", group: "Check", order: 3, command: ["go", "test"], when: { exists: ["go.mod"] } }, "form: the values");
  eq(form.toObject({ ...blank, order: "0" }).order, undefined, "form: order 0 is left out");
  eq(form.toObject({ ...form.fromText('{"title":"T","order":0}').form }).order, 0, "form: an order that was there stays");
  eq(form.toObject({ ...blank, order: "x" }).order, undefined, "form: no number, no order");

  // fields, env, okCodes
  const full = `{"title":"B","command":["git","switch","{branch}"],
    "fields":[{"name":"branch","label":"Branch","type":"choice","optionsFrom":["git","branch"],"default":"main","future":true},
              {"name":"kind","type":"choice","options":["a","b"],"default":"b"},
              {"name":"m","label":"Message","default":"{date}","placeholder":"p","required":true,"pattern":"[a-z]+"}],
    "env":{"GIT_TERMINAL_PROMPT":"0","B":""},"okCodes":[1,2]}`;
  const ff = form.fromText(full).form;
  eq(ff.fields.map(x => [x.name, x.type, x.source]), [["branch", "choice", "command"], ["kind", "choice", "list"], ["m", "text", "list"]], "form: kinds of fields");
  eq(form.toObject(ff).fields[2].type, undefined, "form: a text field without a type gets none");
  eq([ff.fields[0].optionsFrom, ff.fields[1].options, ff.fields[0].extra], [["git", "branch"], ["a", "b"], [["future", true]]], "form: options, optionsFrom, unknown key of a field");
  eq([ff.okCodes, ff.env.length], ["1, 2", 2], "form: okCodes as text, env rows");
  ok(form.sameData(form.toObject(ff), JSON.parse(full)), "form: fields, env and okCodes go back unchanged");
  eq(Object.keys(form.toObject(ff)), ["title", "command", "fields", "env", "okCodes"], "form: keys in order");
  eq(Object.keys(form.toObject({ ...ff, fields: [{ ...ff.fields[2], hadType: true }] }).fields[0]), ["name", "label", "type", "default", "placeholder", "required", "pattern"], "form: keys of a field in order");
  // what does not apply to a kind is left out, but stays in the form
  const sw = { ...ff, fields: ff.fields.map((x, i) => (i === 2 ? { ...x, type: "choice", options: ["x", ""] } : x)) };
  eq(form.toObject(sw).fields[2], { name: "m", label: "Message", type: "choice", default: "{date}", options: ["x"] }, "form: a text field made a choice");
  const nf = { ...form.emptyField(), name: "n" };
  eq(form.toObject({ ...blank, fields: [nf] }).fields, [{ name: "n", type: "text" }], "form: a new field");
  eq(form.toObject({ ...blank, fields: [{ ...nf, type: "choice", source: "command", optionsFrom: ["x", ""] }] }).fields, [{ name: "n", type: "choice", optionsFrom: ["x"] }], "form: a list from a command");
  eq(form.toObject({ ...blank, env: [{ name: " A ", value: "1" }, { name: "", value: "z" }] }).env, { A: "1" }, "form: env rows without a name are left out");
  eq(form.toObject({ ...blank, okCodes: "1 ; 2,x" }).okCodes, [1, 2, "x"], "form: okCodes, a bad word stays so that the check can say it");
  eq(form.okCodesToValue(""), [], "form: no okCodes");
  const flowX = form.fromText('{"title":"F","steps":["a"],"fields":[{"name":"q"}],"env":{"A":"1"},"okCodes":[1]}').form;
  eq([flowX.fields, flowX.env, flowX.okCodes, form.extraKeys(flowX)], [[], [], "", ["fields", "env", "okCodes"]], "form: a flow keeps fields, env and okCodes as they are");
  eq(Object.keys(form.toObject(flowX)), ["title", "steps", "fields", "env", "okCodes"], "form: and writes them back");
  for (const bad of ['{"fields":{}}', '{"fields":[1]}', '{"fields":[{"name":5}]}', '{"fields":[{"required":"yes"}]}', '{"fields":[{"options":"a"}]}', '{"fields":[{"type":"area"}]}', '{"env":[]}', '{"env":{"A":1}}', '{"okCodes":"1"}', '{"okCodes":[1.5]}']) {
    ok(form.fromText(bad).error, `form: ${bad} is refused with a text`);
  }

  // what the form can not show
  for (const bad of ['[1]', '{"title":5}', '{"order":1.5}', '{"auto":"yes"}', '{"command":"echo"}', '{"command":{"amiga":["x"]}}', '{"command":{"windows":"x"}}', '{"steps":"a"}', '{"when":[]}', '{"when":{"never":["x"]}}', "{"]) {
    ok(form.fromText(bad).error, `form: ${bad} is refused with a text`);
  }
  eq(form.fromText('{"title":"T","when":{"exists":".git"}}').form.exists, [".git"], "form: a single path");

  // helpers
  eq(form.slugify("Mein Test (neu)!"), "mein-test-neu", "slug");
  eq(form.slugify("Größe & Maß"), "groesse-mass", "slug: umlauts");
  eq(form.slugify("日本"), "task", "slug: nothing left");
  eq(form.slugify("a".repeat(60)).length, 40, "slug: not too long");
  ok(form.validId("git-add") && form.validId("A_1") && !form.validId("-x") && !form.validId("a b") && !form.validId("") && !form.validId("a/b") && !form.validId("ä"), "valid ids");
  eq(form.uniqueId("test", new Set(["test", "test-2"])), "test-3", "unique id");
  eq(form.uniqueId("test", new Set()), "test", "unique id: free");
  eq(form.move(["a", "b", "c"], 1, -1), ["b", "a", "c"], "move up");
  eq(form.move(["a", "b", "c"], 1, 1), ["a", "c", "b"], "move down");
  eq(form.move(["a", "b"], 0, -1), ["a", "b"], "move at the top");
  eq(form.withoutIndex(["a", "b", "c"], 1), ["a", "c"], "remove");
  ok(form.sameData({ a: 1, b: { c: [1, { d: 2, e: 3 }] } }, { b: { c: [1, { e: 3, d: 2 }] }, a: 1 }), "sameData ignores the order of keys");
  ok(!form.sameData({ a: [1, 2] }, { a: [2, 1] }), "sameData keeps the order of lists");
}

// ---------- The contract between the window and Go ----------
// frontend/js/backend.js calls the methods of the Wails service by name and listens to events by name. A typo there
// shows only when the call is made, so the names are compared with the Go code here.
{
  const read = (...parts) => readFileSync(path.join(root, ...parts), "utf8");
  const backend = read("frontend", "js", "backend.js");
  const goService = read("cmd", "taskframe", "service.go");

  const called = [...backend.matchAll(/Call\.ByName\(`\$\{service\}([A-Za-z]+)`/g)].map(m => m[1]);
  const offered = [...goService.matchAll(/^func \(\w+ \*TaskService\) ([A-Z]\w*)\(/gm)].map(m => m[1]);
  ok(called.length > 20 && offered.length > 20, "found the calls and the methods");
  eq(new Set(called).size, called.length, "backend.js: no method is wrapped twice");
  eq([...new Set(called)].sort(), [...new Set(offered)].sort(), "backend.js calls exactly the methods of TaskService");
  ok(/const service = "main\.TaskService\."/.test(backend), "the service name is main.TaskService (package main, type TaskService)");
  ok(/^type TaskService struct/m.test(goService) && /^package main/m.test(goService), "TaskService is in package main");

  // The events: the names that Go emits are the names that the window listens to, and the other way round.
  const emitted = new Set();
  const goDir = path.join(root, "internal", "app");
  for (const file of readdirSync(goDir).filter(name => name.endsWith(".go") && !name.endsWith("_test.go"))) {
    for (const m of readFileSync(path.join(goDir, file), "utf8").matchAll(/\.emit\("([a-z]+:[a-z]+)"/g)) emitted.add(m[1]);
  }
  const listened = new Set([...backend.matchAll(/Events\.On\("([a-z]+:[a-z]+)"/g)].map(m => m[1]));
  eq([...emitted].sort(), [...listened].sort(), "events: Go emits what the window listens to");
  eq([...emitted].sort(), ["seq:done", "task:done", "task:output", "task:started"], "the four events");

  // What the window uses of backend.js exists, and what backend.js offers is used (the exception is named here).
  const exported = [...backend.matchAll(/^export (?:const|function) (\w+)/gm)].map(m => m[1]);
  const usedBy = new Map();
  for (const file of readdirSync(js).filter(name => name.endsWith(".js") && name !== "backend.js")) {
    const raw = read("frontend", "js", file);
    const source = raw.split("\n").filter(line => !line.startsWith("import "))
      .map(line => line.replace(/\s*\/\/.*$/, "")).join("\n");
    for (const m of source.matchAll(/\bbackend\.(\w+)/g)) usedBy.set(m[1], file);
    if (/\bbackend\./.test(source)) ok(/^import \* as backend from "\.\/backend\.js";$/m.test(raw), `${file} imports backend.js as "backend"`);
  }
  for (const [name, file] of usedBy) ok(exported.includes(name), `${file} uses backend.${name}, backend.js has no such export`);
  eq(exported.filter(name => !usedBy.has(name)), [], "backend.js exports nothing that the window does not use");

  // The fields that the window reads from the events are in the Go types.
  const goRunner = read("internal", "app", "runner.go") + read("internal", "app", "sequence.go");
  for (const field of ["project", "run", "task", "index", "total", "text", "code", "cancelled", "ms", "ran", "stopped", "detail", "status"]) {
    ok(goRunner.includes(`json:"${field}`), `event field "${field}" exists in Go`);
  }
}

console.log(`logic: ok (${checks} checks)`);
