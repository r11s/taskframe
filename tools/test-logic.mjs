// Tests of the logic in frontend/js that needs no window:  node tools/test-logic.mjs
// The texts (i18n.js), colors (color.js), output (output.js) and the state of tasks (model.js).
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");
const js = path.join(root, "frontend", "js");
const load = name => import(pathToFileURL(path.join(js, name)));
const { texts, t, setLanguage } = await load("i18n.js");
const color = await load("color.js");
const { OutputBuffer, stripAnsi, MAX_LINES } = await load("output.js");
const model = await load("model.js");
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
ok(used.size > 20, "found the texts the code uses");
for (const key of used) ok(key in texts.de, `t("${key}") is used but missing`);

// Texts that are put together: err_<code> for the codes of Go, problem_<code> for the problems of a task.
const goCodes = new Set();
for (const file of readdirSync(root).filter(name => name.endsWith(".go") && !name.endsWith("_test.go"))) {
  for (const m of readFileSync(path.join(root, file), "utf8").matchAll(/\bErr:\s*"(\w+)"/g)) goCodes.add(m[1]);
}
ok(goCodes.size >= 8, "found the error codes in the Go files");
for (const code of goCodes) {
  if (["untrusted", "exists"].includes(code)) continue; // the window handles these by itself
  ok(`err_${code}` in texts.de, `missing: err_${code}`);
}
const project = readFileSync(path.join(root, "project.go"), "utf8");
for (const code of ["badJson", "noCommand", "badCommand", "badWhen", "badFields"]) ok(`problem_${code}` in texts.de, `missing: problem_${code}`);
for (const code of ["fieldRequired", "badValue"]) ok(`err_${code}` in texts.de, `missing: err_${code}`);
ok(readFileSync(path.join(root, "fields.go"), "utf8").includes('"fieldRequired"'), "Go does not use fieldRequired");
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
const palette = [...project.matchAll(/"(#[0-9a-f]{6})"/g)].map(m => m[1]);
ok(palette.length === 10, "found the palette");
for (const c of palette) ok(color.contrast(color.textOn(c), c) >= 4.5, `contrast of text on ${c}`);

// ---------- Output ----------

eq(stripAnsi("\x1b[31mred\x1b[0m \x1b]0;title\x07ok \x1b[2K\x1b[1G."), "red ok .", "control codes are removed");
{
  const b = new OutputBuffer();
  b.push("one\ntw");
  b.push("o\r\nthree");
  eq(b.text(), "one\ntwo\nthree", "pieces are put together");
  b.push("\n");
  eq(b.text(), "one\ntwo\nthree\n", "a finished line ends with a newline");
}
{
  const b = new OutputBuffer();
  b.push("10%\r50%\r100%\ndone\n");
  eq(b.text(), "100%\ndone\n", "a carriage return writes over the line");
  b.push("a\r\nb\n");
  eq(b.text(), "100%\ndone\na\nb\n", "\\r\\n is a line end");
}
{
  const b = new OutputBuffer();
  b.push("x\x1b[3");
  b.push("1mred\x1b");
  b.push("[0m\n");
  eq(b.text(), "xred\n", "a control code in two pieces");
  b.push("end\x1b[");
  b.finish();
  ok(b.text().startsWith("xred\nend"), "an unfinished code at the end does not hang");
}
{
  const b = new OutputBuffer(10);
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
const flat = model.visualOrder(grouped);
eq(model.pickTask(flat, "c"), "c", "the wanted task");
eq(model.pickTask(flat, "gone"), "a", "else the first");
eq(model.pickTask([], "x"), "", "none");
eq(model.pickTask([{ id: "p", problem: "noCommand" }, { id: "q", problem: "" }], ""), "q", "the first task that can run");
eq(model.pickTask([{ id: "p", problem: "noCommand" }], ""), "p", "only tasks with problems: the first");
eq(model.neighbour(flat, "a", 1), "d", "down");
eq(model.neighbour(flat, "b", 1), "b", "the end stays");
eq(model.neighbour(flat, "a", -1), "a", "the start stays");
eq(model.neighbour(flat, "zzz", 1), "a", "unknown: the first");
eq(model.neighbour([], "a", 1), "", "no tasks");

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

eq(model.endStatus({ code: 0, cancelled: false, ms: 5 }), { kind: "done", code: 0, ms: 5 }, "done");
eq(model.endStatus({ code: 2, cancelled: false, ms: 5 }).kind, "failed", "failed");
eq(model.endStatus({ code: -1, cancelled: true, ms: 5 }).kind, "cancelled", "cancelled");
eq([model.markOf(null, false), model.markOf({ kind: "done" }, false), model.markOf({ kind: "failed" }, false), model.markOf({ kind: "cancelled" }, false), model.markOf({ kind: "done" }, true)], ["", "ok", "fail", "stop", "running"], "marks");

eq(model.projectUrl("C:\\Users\\a b\\p&q"), "/?project=C%3A%5CUsers%5Ca%20b%5Cp%26q", "the address of a project");
eq(model.projectOfSearch(model.projectUrl("/home/x y/p").slice(1)), "/home/x y/p", "the project from the address");
eq(model.projectOfSearch(""), "", "no project");

console.log(`logic: ok (${checks} checks)`);
