// The editor of the inputs of a task: fields (text, choice with a list or a command), env, okCodes, the JSON that comes out,
// and that a flow shows none of it.
import { openPage, same, is, noErrors } from "./lib.mjs";

const mock = String.raw`
s.sources = {
  plain: JSON.stringify({ title: "Plain task", description: "No group.", order: 1, command: ["echo", "hi", "{x}", "{b}"], fields: [{ name: "x", label: "Eingabe", default: "{date}", required: true, pattern: "[a-z]+" }, { name: "b", type: "choice", options: ["main", "dev"], default: "dev" }, { name: "c", type: "choice", optionsFrom: ["git", "branch"] }], env: { A: "1" }, okCodes: [1] }, null, 2) + "\n",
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
  for (const [lang, ready] of [["en-US", "All right. Command: echo hi {x} {b}"], ["de-DE", "In Ordnung. Befehl: echo hi {x} {b}"]]) {
    const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang, height: 900, mock });
    const page = h.page;
    const names = () => page.evaluate("[...document.querySelectorAll('.ed-field .ed-fname')].map(i => i.value)");
    await h.click("#list .item:has-text('Plain task')", 200);
    await h.click("#edit-task", 500);
    is(await page.evaluate("document.querySelector('.ed-note') ? document.querySelector('.ed-note').innerText : '(none)'"), "(none)");
    same(await page.evaluate("[...document.querySelectorAll('.ed-field')].map(f => f.querySelector('.ed-fname').value + ':' + f.querySelector('select').value)"), ["x:text", "b:choice", "c:choice"]);
    same(await page.evaluate("[...document.querySelectorAll('.ed-env .ed-item')].map(r => [...r.querySelectorAll('input')].map(i => i.value).join('='))"), ["A=1"]);
    is(await page.inputValue("#ed-okcodes"), "1");
    same(await page.evaluate("[...document.querySelectorAll('[data-list=from-2] input')].map(i => i.value)"), ["git", "branch"], "the command that makes the list of field 3");
    same(await page.evaluate("[...document.querySelectorAll('[data-list=options-1] input')].map(i => i.value)"), ["main", "dev"], "the fixed list of field 2");
    is(await page.innerText("#editor-status"), ready);
    is(await h.prop("#editor-save", "disabled"), true);

    // a new field: the focus is in its name
    await page.click(".ed-fields + .ed-add");
    await h.settle();
    await page.keyboard.type("note");
    await h.settle();
    is(await page.evaluate("document.activeElement.className + ' ' + document.activeElement.value"), "ed-fname note");
    is(await page.evaluate("document.querySelectorAll('.ed-field').length"), 4);
    await page.selectOption(".ed-field:nth-child(2) select", "text");
    await h.click(".ed-field:nth-child(1) .ed-field-tools button:nth-of-type(2)");
    same(await names(), ["b", "x", "c", "note"], "field 1 moved down");
    await h.click(".ed-field:nth-child(3) .ed-field-tools button:nth-of-type(3)");
    same(await names(), ["b", "x", "note"], "field 3 removed");

    // a choice whose list comes from a command
    await page.click(".ed-fields + .ed-add");
    await h.settle();
    await page.keyboard.type("br");
    await page.selectOption(".ed-field:nth-child(4) select", "choice");
    await h.click(".ed-field:nth-child(4) input[value=command]");
    await page.click("[data-list=from-3] .ed-add");
    await page.keyboard.type("git");
    await page.click("[data-list=from-3] .ed-add");
    await page.keyboard.type("branch");
    await h.settle();
    await page.click(".ed-env .ed-add");
    await page.keyboard.type("GIT_X");
    await page.keyboard.press("Tab");
    await page.keyboard.type("0");
    await page.fill("#ed-okcodes", "1, 2");
    await h.settle(500);

    await h.click("#tab-json", 300);
    const obj = JSON.parse(await page.inputValue("#ed-json"));
    same(Object.keys(obj), ["title", "description", "order", "command", "fields", "env", "okCodes"]);
    same(obj.fields, [
      { name: "b", type: "text", default: "dev" },
      { name: "x", label: "Eingabe", default: "{date}", required: true, pattern: "[a-z]+" },
      { name: "note", type: "text" },
      { name: "br", type: "choice", optionsFrom: ["git", "branch"] },
    ]);
    same(obj.env, { A: "1", GIT_X: "0" });
    same(obj.okCodes, [1, 2]);
    await h.click("#tab-form", 300);
    is(await page.evaluate("document.querySelectorAll('.ed-field').length"), 4);
    is(await h.prop("#editor-save", "disabled"), false, "the changes can be saved");
    await page.keyboard.press("Control+s");
    await h.settle(600);
    is(await page.evaluate("JSON.stringify(JSON.parse(__s.saved[0][1]).okCodes)"), "[1,2]");

    // a flow has no inputs and no exit codes
    await h.click("#list .item:has-text('Status')", 200);
    await h.click("#edit-task", 500);
    is(await page.evaluate("!!document.querySelector('.ed-fields')"), false);
    is(await page.evaluate("!!document.getElementById('ed-okcodes')"), false);
    noErrors(h);
    await h.close();
  }
}
