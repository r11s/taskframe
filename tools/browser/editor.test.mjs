// The task editor: form and JSON tab, words, new task, ids, per-system commands, flows, save and errors, questions on leaving,
// delete, a broken file. English in full, German for the texts.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const mock = String.raw`
s.sources = {
  plain: JSON.stringify({ title: "Plain task", description: "No group.", order: 1, command: ["echo", "hi"], fields: [{ name: "x" }], env: { A: "1" } }, null, 2) + "\n",
  log: JSON.stringify({ title: "Log", group: "Git", command: { windows: ["git", "log"], default: ["git", "log", "--oneline"] }, when: { exists: ".git" } }, null, 2) + "\n",
  status: JSON.stringify({ title: "Status", group: "Git", steps: ["log", "plain"] }, null, 2) + "\n",
  broken: "{ not json",
};
s.saved = [];
s.handlers.TaskSource = (p, id) => (s.sources[id] ? { err: "", text: s.sources[id] } : { err: "noTask" });
s.handlers.CheckTask = (p, id, text, isNew) => {
  if (isNew && s.info.tasks.some(t => t.id === id)) return { err: "exists" };
  let o; try { o = JSON.parse(text); } catch (e) { return { err: "", check: { valid: false, problem: "badJson", detail: e.message, warn: "", breaks: [], command: "", text: "" } }; }
  const bad = typeof o.command === "string";
  const flowBreak = s.breaks && id === s.breaks.id ? s.breaks.flows : [];
  return { err: "", check: { valid: !bad && !flowBreak.length, problem: bad ? "badCommand" : "", detail: "", warn: !o.command && !o.steps ? "noCommand" : "", breaks: flowBreak, command: Array.isArray(o.command) ? o.command.join(" ") : o.command ? "per system" : "", text: JSON.stringify(o, null, 2) + "\n" } };
};
s.handlers.SaveTask = (p, id, text, isNew) => { s.saved.push([id, text, isNew]); return s.saveError ? { err: s.saveError, detail: "boom" } : { err: "", detail: "" }; };
s.handlers.DeleteTask = (p, id) => (s.deleteError ? { err: s.deleteError, detail: "status" } : { err: "", detail: "" });
`;

export default async function (ctx) {
  // ---- English
  let h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", height: 760, mock });
  const page = h.page;
  const view = () => h.view();
  const values = selector => page.evaluate(s => [...document.querySelectorAll(s)].map(i => i.value), selector);
  const status = () => page.innerText("#editor-status");
  const saveDisabled = () => h.prop("#editor-save", "disabled");
  const saved = last => page.evaluate(n => JSON.stringify(__s.saved.slice(n).map(x => [x[0], JSON.parse(x[1]), x[2]])), last ? -1 : 0);

  await h.click("#list .item:has-text('Plain task')", 200);
  is(await page.innerText("#edit-task"), "Edit");
  await h.click("#edit-task", 500);
  is(await view(), "edit");
  is(await page.innerText("#editor-title"), "Edit task: Plain task");
  is(await page.inputValue("#ed-id"), "plain");
  is(await h.prop("#ed-id", "disabled"), true, "the id of an existing task does not change");
  is(await page.inputValue("#ed-title"), "Plain task");
  is(await page.inputValue("#ed-order"), "1");
  same(await values("[data-list=words] input"), ["echo", "hi"]);
  is(await page.evaluate("document.querySelector('.ed-note') ? document.querySelector('.ed-note').innerText : '(none)'"), "(none)");
  is(await page.evaluate("document.querySelectorAll('.ed-field').length"), 1);
  is(await status(), "All right. Command: echo hi");
  is(await saveDisabled(), true, "nothing changed, nothing to save");
  await page.fill("#ed-title", "Plain renamed");
  await h.settle(500);
  is(await saveDisabled(), false);

  // words: add one, move it up, remove one
  await page.click("[data-list=words] .ed-add");
  await h.settle();
  await page.keyboard.type("-n");
  await h.settle();
  same(await values("[data-list=words] input"), ["echo", "hi", "-n"]);
  is(await page.evaluate("document.activeElement.value"), "-n", "the new word has the focus");
  await h.click("[data-list=words] .ed-item:nth-child(3) button[title]:nth-of-type(1)");
  same(await values("[data-list=words] input"), ["echo", "-n", "hi"]);
  await h.click("[data-list=words] .ed-item:nth-child(2) button:nth-of-type(3)");
  same(await values("[data-list=words] input"), ["echo", "hi"]);

  // the JSON tab
  await h.click("#tab-json", 400);
  const json = await page.inputValue("#ed-json");
  ok(json.includes('"Plain renamed"') && json.includes('"fields"') && json.includes('"env"'), "the JSON has the change and keeps what the form does not know");
  await page.fill("#ed-json", "{ broken");
  await h.settle(500);
  ok((await status()).startsWith("The text is not valid JSON:"), await status());
  is(await saveDisabled(), true);
  await h.click("#tab-form", 300);
  ok((await status()).startsWith("The form can not show this file ("), "the form refuses what is no JSON: " + (await status()));
  is(await page.evaluate("document.getElementById('tab-json').getAttribute('aria-selected')"), "true", "and stays on the JSON tab");
  await page.fill("#ed-json", '{"title":"Plain via json","command":["echo","j"],"fields":[{"name":"x"}],"env":{"A":"1"},"zzz":1}');
  await h.settle(500);
  await h.click("#tab-form", 300);
  is(await page.inputValue("#ed-title"), "Plain via json");
  is(await page.innerText(".ed-note"), "The task has more: zzz. It is kept; you can change it in the JSON tab.");
  is(await page.evaluate("document.querySelectorAll('.ed-field').length"), 1);

  // save with Ctrl+S
  await page.keyboard.press("Control+s");
  await h.settle(600);
  is(await saved(false), JSON.stringify([["plain", { title: "Plain via json", command: ["echo", "j"], fields: [{ name: "x" }], env: { A: "1" }, zzz: 1 }, false]]));
  is(await page.evaluate("Object.keys(JSON.parse(__s.saved[0][1])).join(',')"), "title,command,fields,env,zzz", "the order of the keys is kept");
  is(await view(), "tasks");
  is(await page.innerText("#message"), "Saved.");

  // a new task
  await h.click("#new-task", 500);
  is(await page.innerText("#editor-title"), "New task");
  is(await h.prop("#ed-id", "disabled"), false);
  is(await h.prop("#editor-delete", "hidden"), true);
  is(await status(), "The name is missing.");
  await page.fill("#ed-title", "Mein Test (neu)");
  await h.settle();
  is(await page.inputValue("#ed-id"), "mein-test-neu", "the id is made from the title");
  await page.fill("#ed-id", "own-name");
  await page.fill("#ed-title", "Other title");
  await h.settle();
  is(await page.inputValue("#ed-id"), "own-name", "an own id stays");
  await page.fill("#ed-id", "log");
  await h.settle(500);
  is(await status(), "A task with this name exists already.");
  await page.fill("#ed-id", "own name");
  await h.settle(500);
  is(await status(), "This name is not allowed (letters, digits, - and _).");
  await page.fill("#ed-id", "own-name");
  await page.fill("[data-list=words] input", "go");
  await page.click("[data-list=words] .ed-add");
  await page.keyboard.type("test");
  await h.settle(500);
  is(await status(), "All right. Command: go test");

  // a command per system
  await page.check("input[name=ed-mode][value=systems]");
  await h.settle(200);
  same(await page.evaluate("[...document.querySelectorAll('.ed-system h4')].map(h => h.textContent)"), ["Windows", "Linux", "macOS", "All others"]);
  await page.fill("[data-list=words-windows] input", "cmd");
  await page.fill("[data-list=words-default] input", "sh");
  await h.settle();

  // a flow
  await page.check("input[name=ed-kind][value=flow]");
  await h.settle(200);
  same(await page.evaluate("[...document.querySelectorAll('[data-list=steps] select')[0].options].map(o => o.textContent)"),
    ["– choose a task –", "Log (log)", "Status (status)", "Build (build)", "Broken (broken)", "Init (init)", "Plain task (plain)"]);
  await page.selectOption("[data-list=steps] select", "log");
  await h.settle(500);
  is(await status(), "All right.");
  is(await page.evaluate("!document.getElementById('ed-auto')"), true, "a flow can not start by itself");
  await h.click("#editor-save", 500);
  is(await saved(true), JSON.stringify([["own-name", { title: "Other title", steps: ["log"] }, true]]));

  // a save that Go refuses stays in the editor
  await h.click("#new-task", 300);
  await page.fill("#ed-title", "Err");
  await h.settle(500);
  await page.evaluate("__s.saveError = 'breaksFlow'");
  await h.click("#editor-save", 400);
  is(await status(), "The change would break these flows (boom)");
  is(await view(), "edit");
  await page.evaluate("__s.saveError = ''");

  // leaving with changes asks
  await h.click("#editor-cancel", 300);
  is(await h.prop("#ask", "open"), true);
  is(await page.innerText("#ask-title"), "Discard the changes?");
  await h.click("#ask-cancel", 200);
  is(await view(), "edit", "kept editing");
  await h.click("#editor-cancel", 300);
  await h.click("#ask-ok", 500);
  is(await view(), "tasks", "discarded");

  // without changes it does not ask
  await h.click("#list .item:has-text('Log')");
  await h.click("#edit-task", 500);
  is(await page.evaluate("document.querySelector('input[name=ed-mode]:checked').value"), "systems");
  same(await values("[data-list=exists] input"), [".git"]);
  await h.click("#editor-cancel", 400);
  same(await page.evaluate("[document.body.dataset.view, document.getElementById('ask').open]"), ["tasks", false]);

  // delete
  await h.click("#list .item:has-text('Log')");
  await h.click("#edit-task", 500);
  await page.evaluate("__s.deleteError = 'usedByFlow'");
  await h.click("#editor-delete", 300);
  is(await page.innerText("#ask-title"), "Delete the task?");
  is(await page.innerText("#ask-text"), 'The task "Log" will be deleted (the folder .tasks/log). Only Git can undo that.');
  await h.click("#ask-ok", 400);
  is(await status(), "The task is a step in these flows (status)");
  is(await view(), "edit");
  await page.evaluate("__s.deleteError = ''");
  await h.click("#editor-delete", 300);
  await h.click("#ask-ok", 500);
  is(await view(), "tasks");
  is(await page.evaluate("JSON.stringify(__s.calls.filter(c => c[0]==='DeleteTask').pop())"), '["DeleteTask","/work/demo","log"]');
  is(await page.innerText("#message"), "Deleted.");

  // a file that is no JSON opens in the JSON tab
  await page.evaluate("__s.info.tasks.push({id:'broken',title:'broken',description:'',group:'',order:9,command:'',problem:'badJson',detail:'x'}); null");
  await page.keyboard.press("F5");
  await h.settle(500);
  await h.click("#list .item:has-text('broken')", 200);
  await h.click("#edit-task", 500);
  is(await page.evaluate("document.getElementById('tab-json').getAttribute('aria-selected')"), "true");
  ok((await page.innerText("#message")).startsWith("The form can not show this file ("), await page.innerText("#message"));
  noErrors(h);
  await h.close();

  // ---- German: the texts
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang: "de-DE", height: 760, mock });
  await h.click("#list .item:has-text('Plain task')", 200);
  is(await h.page.innerText("#edit-task"), "Bearbeiten");
  await h.click("#edit-task", 500);
  is(await h.page.innerText("#editor-status"), "In Ordnung. Befehl: echo hi");
  noErrors(h);
  await h.close();

  // ---- an empty project: the first task
  h = await openPage(ctx, { path: "?project=%2Fwork%2Fempty", height: 700, mock });
  await h.click("#empty-new", 400);
  is(await h.view(), "edit");
  await h.page.fill("#ed-title", "First");
  await h.page.fill("[data-list=words] input", "echo");
  await h.settle(500);
  await h.click("#editor-save", 500);
  is(await h.page.evaluate("JSON.stringify(__s.saved.map(x => x[0]))"), '["first"]');
  noErrors(h);
  await h.close();
}
