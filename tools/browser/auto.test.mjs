// Tasks that start by themselves when they are selected ("auto"): not twice within 5 s, not when a field is empty,
// not when the project is not allowed yet (no question then).
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const T = (id, title, order, command, auto = false, fields = []) => ({ id, title, description: "", group: "Info", order, command, problem: "", detail: "", fields, steps: [], auto, blocked: "", blockedPath: "" });
const tasks = [
  T("status", "Status", 1, "git status -sb", true), T("log", "Log", 2, "git log", true), T("commit", "Commit", 3, "git commit"),
  T("find", "Find", 4, "git grep {what}", true, [{ name: "what", label: "What", type: "text", default: "", placeholder: "", required: true, options: null }]),
];
const mock = `s.info.tasks = ${JSON.stringify(tasks)};
s.info.groups = ${JSON.stringify([{ name: "Info", title: "Info", parent: "", color: "#2e8b6f", collapsed: false }])};
s.handlers.RunMany = (p, ids, values) => ({ run: 1, command: 'x', task: ids[0] });
`;
const P = "/work/demo";
const finish = async (h, run, task) => {
  await h.emit("task:started", { project: P, run, task, index: 1, total: 1 });
  await h.emit("task:done", { project: P, run, task, code: 0, cancelled: false, ms: 30 });
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 30 });
};

export default async function (ctx) {
  let h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang: "de-DE", height: 700, mock });
  const runs = () => h.page.evaluate("__s.calls.filter(c => c[0]==='RunMany').map(c => c[2][0])");
  const headHidden = () => h.prop("#output-head", "hidden");
  is(await h.text("#task-title"), "Status", "the first task is selected");
  same(await runs(), ["status"], "and it started by itself");
  is(await headHidden(), true, "no date above the output while it has no end yet");

  await h.emit("task:started", { project: P, run: 1, task: "status", index: 1, total: 1 });
  await h.emit("task:output", { project: P, run: 1, task: "status", text: "## main\n" });
  await h.emit("task:done", { project: P, run: 1, task: "status", code: 0, cancelled: false, ms: 30 });
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 30 });
  ok(/^\d\d\.\d\d\.\d{4} \d\d:\d\d:\d\d$/.test(await h.text("#output-head")), "date and time of the run, in the format of the language");
  is(await headHidden(), false);

  await h.click("#list .item:has-text('Log')", 150);
  same(await runs(), ["status", "log"], "selecting Log starts it");
  is(await headHidden(), true, "the other task has no date yet");
  await finish(h, 2, "log");
  await h.click("#list .item:has-text('Status')", 150);
  same(await runs(), ["status", "log"], "back to Status within 5 s: no new run");
  is(await h.text("#output"), "$ git status -sb\n## main\n✓ Fertig in 30 ms\n");
  await h.click("#list .item:has-text('Commit')", 150);
  same(await runs(), ["status", "log"], "a task that is not auto does not start");
  await h.click("#list .item:has-text('Find')", 150);
  same(await runs(), ["status", "log"], "an auto task with an empty required field does not start");
  await h.settle(5300);
  await h.click("#list .item:has-text('Status')", 150);
  same(await runs(), ["status", "log", "status"], "after 5 s it is due again");
  noErrors(h);
  await h.close();

  // the project is not allowed yet: nothing starts and nothing asks
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", height: 700, mock: mock.replace("({ run: 1, command: 'x', task: ids[0] })", "({ err: 'untrusted', detail: 'new', command: 'x' })") });
  is(await h.prop("#trust", "open"), false, "no question for what starts by itself");
  is(await h.prop("#start", "disabled"), false);
  is(await h.text("#message"), "");
  await h.click("#start", 200);
  is(await h.prop("#trust", "open"), true, "the question comes when the person starts");
  noErrors(h);
  await h.close();
}
