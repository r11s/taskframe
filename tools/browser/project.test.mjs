// The start view, a project, running a task (events, cancel, failure, success), the question about trust, languages.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const done = (project, run, code, extra = {}) => ({ project, run, task: "log", code, cancelled: false, ms: 340, ...extra });
const seqEnd = { project: "/work/demo", total: 1, ran: 1, stopped: "", task: "", detail: "" };

export default async function (ctx) {
  // ---- start view and a project
  let h = await openPage(ctx);
  is(await h.view(), "start", "start view");
  is(await h.text("#head-name"), "TaskFrame");
  same(await h.page.evaluate("[...document.querySelectorAll('#recent button')].map(b => b.querySelector('.recent-name').textContent)"), ["Demo Project", "other"], "recent projects");
  is(await h.text("#start-version"), "Version 0.1.0 · test");
  await h.click("#recent button >> nth=0", 600);
  ok(h.page.url().endsWith("/?project=%2Fwork%2Fdemo"), "the click on a recent project loads it: " + h.page.url());
  is(await h.view(), "tasks");

  is(await h.text("#head-name"), "Demo Project");
  is(await h.css("#head", "backgroundColor"), "rgb(47, 111, 179)", "head in the color of the project");
  is(await h.css("#head", "color"), "rgb(255, 255, 255)", "readable text on it");
  is(await h.text("#head-path"), "/work/demo");
  is(await h.page.title(), "Demo Project");
  same(await h.items(), ["Tasks", "  Broken", "  Plain task *", "▾Git", "  Log", "  Status", "  Init", "▾Release", "  Build"], "the list: tasks without group first, then the groups");
  is(await h.text("#task-title"), "Plain task");
  is(await h.text("#task-cmd-text"), "echo hi");
  is(await h.text("#output"), "No output yet.");
  is(await h.text("#status"), "Ready");
  is(await h.visible("#cancel"), false);

  // arrow keys in the list
  await h.page.focus("#list .item >> nth=0");
  await h.page.keyboard.press("ArrowDown");
  await h.page.keyboard.press("ArrowDown");
  await h.settle();
  is(await h.text("#task-title"), "Status", "two steps down");
  is(await h.page.evaluate("document.getElementById('task').style.getPropertyValue('--group')"), "#2e8b6f", "the form takes the color of the group");

  // a task with a problem can not start
  await h.click("#list .item:has-text('Broken')");
  is(await h.prop("#start", "disabled"), true);
  is(await h.text("#task-cmd-text"), "No command for this system");

  // ---- run: untrusted, the question, allow
  await h.click("#list .item:has-text('Log')");
  await h.click("#start", 300);
  is(await h.prop("#trust", "open"), true, "the trust dialog opens");
  is(await h.text("#trust-why"), "You have not allowed the tasks of this project yet.");
  is(await h.text("#trust-command"), "Command:git log");
  await h.click("#trust-allow", 300);
  same((await h.calls()).slice(-3), ["RunMany", "Trust", "RunMany"], "run, allow, run again");
  is(await h.visible("#cancel"), true, "running: cancel is there");
  is(await h.prop("#start", "disabled"), true, "running: start is off");
  await h.emit("task:started", { project: "/work/demo", run: 1, task: "log", index: 1, total: 1 });
  await h.emit("task:output", { project: "/work/other", run: 9, text: "WRONG PROJECT\n" });
  await h.emit("task:output", { project: "/work/demo", run: 1, task: "log", text: "abc123 first commit\n\x1b[32mgreen\x1b[0m line\nprogre" });
  await h.emit("task:output", { project: "/work/demo", run: 1, task: "log", text: "ss 10%\rprogress 100%\n" });
  is(await h.text("#output"), "$ git log --oneline -15\nabc123 first commit\ngreen line\nprogress 100%\n", "output: colors stripped, \\r replaces the line, other project ignored");

  // cancel
  await h.click("#cancel");
  is(await h.text("#status"), "Cancelling …");
  is(await h.prop("#cancel", "disabled"), true);
  await h.emit("task:done", done("/work/demo", 1, -1, { cancelled: true, ms: 3200 }));
  await h.emit("seq:done", seqEnd);
  is(await h.text("#status"), "Cancelled after 3.2 s · just now");
  is(await h.visible("#cancel"), false);

  // failed with code 2
  await h.click("#start", 200);
  await h.emit("task:started", { project: "/work/demo", run: 2, task: "log", index: 1, total: 1 });
  await h.emit("task:output", { project: "/work/demo", run: 2, task: "log", text: "second run\n" });
  await h.emit("task:done", done("/work/demo", 2, 2, { ms: 12400 }));
  await h.emit("seq:done", seqEnd);
  is(await h.text("#status"), "Failed (code 2) after 12 s · just now");
  is(await h.page.evaluate("document.getElementById('status').className"), "failed");
  is(await h.text("#output"), "$ git log --oneline -15\nsecond run\n✗ Failed (code 2) after 12 s\n");

  // done
  await h.click("#start");
  await h.emit("task:started", { project: "/work/demo", run: 3, task: "log", index: 1, total: 1 });
  await h.emit("task:done", done("/work/demo", 3, 0));
  await h.emit("seq:done", seqEnd);
  is(await h.text("#status"), "Finished in 340 ms · just now");
  is(await h.page.evaluate("document.getElementById('status').className"), "done");
  is(await h.text("#output"), "$ git log --oneline -15\n✓ Finished in 340 ms\n");

  // the output of each task stays with it
  await h.click("#list .item:has-text('Status')");
  is(await h.text("#output"), "No output yet.");
  is(await h.text("#status"), "Ready");
  await h.click("#list .item:has-text('Log')");
  await h.click("#clear");
  is(await h.text("#output"), "No output yet.", "cleared");

  // a start that does not work: busy
  await h.page.evaluate("__s.runError = 'busy'");
  await h.click("#start", 200);
  is(await h.text("#message"), "A task is running in this project already. (x)");
  is(await h.prop("#start", "disabled"), false, "nothing runs, start is free");

  // the tasks changed since they were allowed
  await h.page.evaluate("__s.runError = ''; __s.trusted = false; __s.trustDetail = 'changed'");
  await h.click("#start", 300);
  is(await h.text("#trust-why"), "The folder .tasks has changed since you allowed the tasks.");
  await h.click("#trust-cancel", 200);
  is(await h.prop("#start", "disabled"), false, "said no: nothing runs");
  is(await h.text("#message"), "");
  noErrors(h);
  await h.close();

  // ---- German, dark
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", scheme: "dark", lang: "de-DE" });
  is(await h.text("#start"), "Start");
  is(await h.text("#clear"), "Ausgabe löschen");
  is(await h.text("#status"), "Bereit");
  is(await h.text("#task-cmd-label"), "Befehl");
  noErrors(h);
  await h.close();

  // ---- a project without tasks, a folder that is not there
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fempty" });
  is(await h.view(), "empty");
  is(await h.text("#empty-title"), "This project has no tasks yet");
  is(await h.visible("#create-example"), true);
  await h.click("#create-example", 300);
  same(await h.calls(), ["Project", "Attach", "LastRuns", "Usage", "CreateExample", "Project"], "the example is made, the project is read again");
  await h.close();
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fgone" });
  is(await h.view(), "error");
  is(await h.text("#error-text"), "The folder was not found.");
  is(await h.text("#head-name"), "gone");
  noErrors(h);
  await h.close();

  // ---- a task that is locked ("exists": .git is there)
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo" });
  await h.click("#list .item:has-text('Init')");
  is(await h.prop("#start", "disabled"), true);
  is(await h.text("#task-block"), "Locked: .git exists already.");
  is(await h.visible("#task-block"), true);
  is(await h.page.evaluate("document.querySelector('.item.blocked')?.className"), "item blocked");
  const before = (await h.calls()).length;
  await h.page.keyboard.press("Control+Enter");
  await h.settle(200);
  is((await h.calls()).length, before, "Ctrl+Enter on a locked task starts nothing");
  await h.click("#list .item:has-text('Log')");
  is(await h.visible("#task-block"), false);
  is(await h.prop("#start", "disabled"), false);
  noErrors(h);
  await h.close();
}
