// The variables in defaults ({date}, {git.files}), what the person typed stays, lists from commands, and the permission for them.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const T = (id, title, order, command, fields, steps = []) => ({ id, title, description: "", group: "Git", order, command, problem: "", detail: "", fields, steps, auto: false, blocked: "", blockedPath: "" });
const message = { name: "message", label: "Message", type: "text", default: "{date} {time} {git.files}", placeholder: "", required: true, options: null, optionsFrom: null };
const branch = { name: "name", label: "Branch", type: "choice", default: "", placeholder: "", required: false, options: null, optionsFrom: ["git", "branch"] };
const tasks = [T("commit", "Commit", 1, "git commit -m {message}", [message]), T("switch", "Switch branch", 2, "git switch {name}", [branch]), T("save", "Save", 0, "", [], ["commit"])];
const mock = `s.info.tasks = ${JSON.stringify(tasks)};
s.info.groups = ${JSON.stringify([{ name: "Git", title: "Git", parent: "", color: "#8250a8", collapsed: false }])};
s.vars = { date: '2026-12-29', time: '14:03', branch: 'main', 'git.count': '2', 'git.files': 'app.js, view.js' };
s.handlers.RunMany = (p, ids, values) => ({ run: 1, command: 'x', task: ids[0] });
s.choiceState = { err: '', options: ['main', 'dev'], default: 'main' };
s.choices = () => ({ ...s.choiceState });
`;
const P = "/work/demo";

export default async function (ctx) {
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", height: 700, wait: 600, mock });
  const val = selector => h.prop(selector, "value");
  const options = selector => h.page.evaluate(s => [...document.querySelectorAll(s + " option")].map(o => o.textContent), selector);
  await h.click("#list .item:has-text('Commit')", 300);
  ok((await h.calls()).includes("Variables"), "the variables were asked for");
  is(await val("#field-commit-message"), "2026-12-29 14:03 app.js, view.js", "the default is filled with the variables");

  // the person types: a later refresh does not overwrite
  await h.page.fill("#field-commit-message", "my own text");
  await h.page.evaluate("__s.vars = { date: '2026-12-30', time: '09:00', branch: 'main', 'git.count': '1', 'git.files': 'x.go' }");
  await h.click("#list .item:has-text('Switch')", 300);
  await h.click("#list .item:has-text('Commit')", 300);
  is(await val("#field-commit-message"), "my own text", "typed text stays");

  // what the person did not touch is brought up to date
  await h.page.fill("#field-commit-message", "2026-12-29 14:03 app.js, view.js");
  await h.click("#list .item:has-text('Save')", 300);
  is(await val("#flow-steps #field-commit-message"), "2026-12-30 09:00 x.go", "an untouched value follows the variables");

  // a list from a command
  await h.click("#list .item:has-text('Switch')", 300);
  same(await options("#field-switch-name"), ["main", "dev"]);
  is(await val("#field-switch-name"), "main");
  is(await h.prop("#field-switch-name", "disabled"), false);
  await h.page.selectOption("#field-switch-name", "dev");
  await h.click("#start", 200);
  is(await h.page.evaluate("JSON.stringify(__s.calls.filter(c => c[0]==='RunMany').map(c => c[3]))"), '[{"switch":{"name":"dev"}}]');
  await h.emit("task:started", { project: P, run: 1, task: "switch", index: 1, total: 1 });
  await h.emit("task:done", { project: P, run: 1, task: "switch", code: 0, cancelled: false, ms: 30 });
  await h.page.evaluate("__s.choiceState = { err: '', options: ['main', 'dev', 'new'], default: 'main' }"); // a branch was made
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 30 });
  await h.settle(300);
  same(await options("#field-switch-name"), ["main", "dev", "new"], "the list is read again after the run");

  // not allowed yet: the list stays empty, Start asks
  await h.page.evaluate("__s.choiceState = { err: 'untrusted', detail: 'new', options: [], default: '' }");
  await h.click("#list .item:has-text('Commit')", 200);
  await h.click("#list .item:has-text('Switch')", 300);
  is(await h.prop("#field-switch-name", "disabled"), true);
  await h.click("#start", 300);
  is(await h.prop("#trust", "open"), true, "Start asks for the permission");
  await h.page.evaluate("__s.choiceState = { err: '', options: ['main', 'dev'], default: 'main' }");
  await h.click("#trust-allow", 500);
  is(await h.page.evaluate("__s.trusted"), true);
  same(await options("#field-switch-name"), ["main", "dev"], "after the permission the list is there");
  is((await h.calls()).filter(c => c === "RunMany").length, 2, "and the task started");
  noErrors(h);
  await h.close();
}
