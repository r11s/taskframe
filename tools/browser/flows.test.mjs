// Groups (open and closed, remembered) and flows: the steps with their own inputs, marks while it runs, failure, success, blocked.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const T = (id, title, group, order, command, fields = [], steps = []) => ({ id, title, description: "", group, order, command, problem: "", detail: "", fields, steps, blocked: "", blockedPath: "" });
const text = (name, label, def, required, placeholder = "") => ({ name, label, type: "text", default: def, placeholder, required, options: null });
const tasks = [
  T("config", "Config", "Git/Settings", 1, "git config -l"),
  T("add", "Add", "Git/Commit", 1, "git add -v -- {path}", [text("path", "Path", ".", true)]),
  T("commit", "Commit", "Git/Commit", 2, "git commit -m {message}", [text("message", "Message", "", true, "What changed?")]),
  T("push", "Push", "Git/Commit", 3, "git push"),
  T("save", "Save", "Git/Commit", 0, "", [], ["add", "commit"]),
  T("saveall", "Save and push", "Git/Commit", 0, "", [], ["add", "commit", "push"]),
  T("vet", "Vet", "Check", 1, "go vet ./..."),
  T("check", "Check everything", "Check", 0, "", [], ["vet"]),
];
const groups = [
  { name: "Git", title: "Git", parent: "", color: "#8250a8" },
  { name: "Git/Settings", title: "Settings", parent: "Git", color: "#8250a8", collapsed: true },
  { name: "Git/Commit", title: "Commit", parent: "Git", color: "#8250a8" },
  { name: "Check", title: "Check", parent: "", color: "#2e8b6f" },
];
const mock = `s.info.tasks = ${JSON.stringify(tasks)};
s.info.groups = ${JSON.stringify(groups)};
s.trusted = true;
s.handlers.RunMany = (p, ids, values) => ({ run: 1, command: 'x', task: ids[0] });
`;
const P = "/work/demo";

export default async function (ctx) {
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", height: 700, mock });
  const has = name => h.page.evaluate(n => !![...document.querySelectorAll("#list .item")].find(i => i.textContent.includes(n)), name);
  const heads = () => h.page.evaluate(() => [...document.querySelectorAll("#list .group-head")].map(g => g.textContent + (g.getAttribute("aria-expanded") === "false" ? " (closed)" : "")));
  const marks = pattern => h.page.evaluate(p => [...document.querySelectorAll("#list .item")].filter(i => new RegExp(p).test(i.textContent)).map(i => i.querySelector(".item-title").textContent + i.querySelector(".mark").textContent), pattern);
  const steps = () => h.page.evaluate(() => [...document.querySelectorAll(".step")].map(s => s.querySelector(".mark").textContent + " " + s.querySelector("strong").textContent + ": " + s.querySelector(".step-state").textContent));

  // groups: Settings is closed to begin with, "collapsed" in project.json
  same(await heads(), ["Tasks", "▾Git", "▸Settings (closed)", "▾Commit", "▾Check"]);
  is(await has("Config"), false, "a closed group shows no tasks");
  await h.click("#list .group-head:has-text('Settings')");
  is(await has("Config"), true, "opened");
  is(await h.page.evaluate("document.activeElement.dataset.group"), "Git/Settings", "the focus stays on the head");
  is(await h.page.evaluate("localStorage.getItem('taskframe.open./work/demo')"), '{"Git/Settings":true}', "what the person opened is remembered");
  await h.page.reload();
  await h.settle(500);
  is(await has("Config"), true, "still open after loading again");
  await h.click("#list .group-head:has-text('Git') >> nth=0");
  same(await heads(), ["Tasks", "▸Git (closed)", "▾Check"], "a closed group closes what is in it");
  same(await h.page.evaluate("[...document.querySelectorAll('#list .item')].map(i => i.textContent)"), ["Vet", "Check everything"], "only the tasks of the open groups");
  await h.click("#list .group-head:has-text('Git') >> nth=0");
  await h.click("#list .group-head:has-text('Settings')");

  // a flow
  is(await h.page.evaluate("document.querySelectorAll('#list input').length"), 0, "no checkboxes in the list");
  is(await h.page.evaluate("!!document.getElementById('start-seq')"), false);
  await h.click("#list .item:has-text('Save and push')", 150);
  is(await h.text("#task-title"), "Save and push");
  is(await h.prop("#task-cmd", "hidden"), true, "a flow has no command line");
  is(await h.page.evaluate("!document.getElementById('flow').hidden"), true, "the steps are shown");
  is(await h.prop("#fields", "hidden"), true, "no inputs of its own");
  same(await h.page.evaluate(() => [...document.querySelectorAll(".step")].map(s => s.querySelector("strong").textContent + " | " + s.querySelector(".step-state").textContent + " | " + [...s.querySelectorAll("label")].map(l => l.textContent.trim()).join(","))),
    ["Add | not run yet | Path *", "Commit | not run yet | Message *", "Push | not run yet | "], "the steps with the inputs of each");

  await h.click("#start", 150);
  is(await h.text("#message"), "Please fill in (Commit: Message)");
  is(await h.page.evaluate("document.activeElement.id"), "field-commit-message");
  is((await h.calls()).filter(c => c === "RunMany").length, 0);
  await h.page.fill("#field-commit-message", "Fix the list");
  await h.page.fill("#field-add-path", "src");
  await h.click("#start", 150);
  same((await h.callsFull()).filter(c => c[0] === "RunMany").map(c => c.slice(1)), [[P, ["saveall"], { add: { path: "src" }, commit: { message: "Fix the list" }, push: {} }]], "the values of all steps go along");
  same(await h.page.evaluate("[...document.querySelectorAll('#flow-steps input')].map(i => i.disabled)"), [true, true]);
  is(await h.prop("#clear", "disabled"), true);
  is(await h.text("#status"), "Running: step 0 of 3, ");

  await h.emit("task:started", { project: P, run: 1, task: "add", index: 1, total: 3 });
  await h.emit("task:output", { project: P, run: 1, task: "add", text: "add 'a.txt'\n" });
  is(await h.text("#task-title"), "Save and push", "the flow stays selected while its steps run");
  is(await h.text("#status"), "Running: step 1 of 3, Add");
  same(await h.page.evaluate("[...document.querySelectorAll('.step')].map(s => s.querySelector('.mark').textContent + s.querySelector('.step-state').textContent)"), ["●running …", "not run yet", "not run yet"]);
  await h.emit("task:done", { project: P, run: 1, task: "add", code: 0, cancelled: false, ms: 120 });
  await h.emit("task:started", { project: P, run: 2, task: "commit", index: 2, total: 3 });
  await h.emit("task:output", { project: P, run: 2, task: "commit", text: "boom\n" });
  await h.emit("task:done", { project: P, run: 2, task: "commit", code: 1, cancelled: false, ms: 80 });
  await h.emit("seq:done", { project: P, total: 3, ran: 2, stopped: "failed", task: "commit", detail: "", code: 1, ms: 260 });
  is(await h.text("#output"), "$ git add -v -- src\nadd 'a.txt'\n✓ Finished in 120 ms\n\n$ git commit -m \"Fix the list\"\nboom\n✗ Failed (code 1) after 80 ms\n", "the output of the steps, one after the other");
  is(await h.text("#status"), "Failed (code 1) after 260 ms · just now");
  is(await h.page.evaluate("document.getElementById('status').className"), "failed");
  is(await h.text("#message"), "");
  same(await marks(".*"), ["Add✓", "Commit✗", "Push", "Save", "Save and push✗", "Vet", "Check everything"], "marks in the list");
  same(await steps(), ["✓ Add: Finished in 120 ms · just now", "✗ Commit: Failed (code 1) after 80 ms · just now", " Push: not run yet"]);
  same(await h.page.evaluate("[document.getElementById('field-add-path').value, document.getElementById('field-commit-message').value]"), [".", "Fix the list"], "add (success) is reset, commit (failure) is kept");

  // an ordinary task still has its own view
  await h.click("#list .item:has-text('Commit') >> nth=0", 100);
  is(await h.text("#task-title"), "Commit");
  is(await h.prop("#flow", "hidden"), true);
  is(await h.page.evaluate("!document.getElementById('fields').hidden"), true);
  is(await h.text("#output"), "$ git commit -m \"Fix the list\"\nboom\n✗ Failed (code 1) after 80 ms\n", "its output is the one of its run in the flow");

  // a flow that succeeds
  await h.click("#list .item:has-text('Check everything')", 100);
  await h.click("#start", 100);
  await h.emit("task:started", { project: P, run: 5, task: "vet", index: 1, total: 1 });
  await h.emit("task:done", { project: P, run: 5, task: "vet", code: 0, cancelled: false, ms: 900 });
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 905 });
  is(await h.text("#status"), "Finished in 905 ms · just now");
  same(await marks("Check|Vet"), ["Vet✓", "Check everything✓"]);

  // a flow that can not go on
  await h.click("#start", 100);
  await h.emit("seq:done", { project: P, total: 3, ran: 1, stopped: "blocked", task: "vet", detail: ".git", code: 0, ms: 5 });
  is(await h.text("#message"), "Stopped: Vet is locked (.git).");
  is(await h.text("#status"), "Not started · just now");
  await h.click("#clear", 100);
  is(await h.text("#output"), "No output yet.");
  is(await h.text("#status"), "Ready");
  noErrors(h);
  await h.close();
}
