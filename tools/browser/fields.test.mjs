// The inputs of a task: required fields, a choice, values kept per task, what Go says about a wrong value.
import { openPage, same, is, noErrors } from "./lib.mjs";

const mock = `
s.info.tasks.push(
  { id: "commit", title: "Commit", description: "Saves what was added.", group: "Git", order: 5, command: "git commit -m {message}", problem: "", detail: "", fields: [
    { name: "message", label: "Message", type: "text", default: "", placeholder: "What changed?", required: true, options: null, pattern: "" },
    { name: "mode", label: "Mode", type: "choice", default: "soft", placeholder: "", required: false, options: ["soft", "hard"], pattern: "" } ] },
  { id: "plain2", title: "Plain 2", description: "", group: "Git", order: 6, command: "echo", problem: "", detail: "", fields: [] });
s.trusted = true;
s.handlers.RunMany = (p, ids, values) => (s.runError ? { err: s.runError, detail: "Message" } : { run: 1, command: "git commit" });
`;
const end = (code, stopped) => `__emit('task:started', {project:'/work/demo', run:1, task:'commit', index:1, total:1});
  __emit('task:done', {project:'/work/demo', run:1, task:'commit', code:${code}, cancelled:false, ms:100});
  __emit('seq:done', {project:'/work/demo', total:1, ran:1, stopped:'${stopped}', task:'commit', detail:''})`;

export default async function (ctx) {
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang: "de-DE", mock });
  const fieldsVisible = () => h.page.evaluate("document.getElementById('fields').getClientRects().length > 0");
  await h.click("#list .item:has-text('Commit')", 150);
  is(await fieldsVisible(), true);
  same(await h.page.evaluate("[...document.querySelectorAll('#fields .field')].map(r => r.querySelector('label').textContent + ' / ' + r.querySelector('input,select').tagName)"),
    ["Message * / INPUT", "Mode / SELECT"], "a text input (required) and a choice");

  // required: Start with nothing typed
  await h.click("#start", 150);
  is(await h.text("#message"), "Bitte ausfüllen (Message)");
  is(await h.page.evaluate("document.activeElement.id"), "field-commit-message", "the focus goes to the field");
  is((await h.calls()).filter(c => c === "RunMany").length, 0, "nothing was started");

  // type, Enter starts
  await h.page.fill("#field-commit-message", "Fix the list");
  await h.page.selectOption("#field-commit-mode", "hard");
  await h.page.press("#field-commit-message", "Enter");
  await h.settle(200);
  same((await h.callsFull()).filter(c => c[0] === "RunMany").map(c => c.slice(1)), [["/work/demo", ["commit"], { commit: { message: "Fix the list", mode: "hard" } }]]);
  same(await h.page.evaluate("[...document.querySelectorAll('#fields input,#fields select')].map(i => i.disabled)"), [true, true], "the inputs are locked while it runs");

  // after a failure the values stay
  await h.page.evaluate(end(1, "failed"));
  await h.settle(150);
  is(await h.prop("#field-commit-message", "value"), "Fix the list");
  is(await h.prop("#field-commit-mode", "value"), "hard");
  is(await h.prop("#field-commit-message", "disabled"), false);

  // after success they go back to the defaults
  await h.click("#start", 150);
  await h.page.evaluate(end(0, ""));
  await h.settle(150);
  is(await h.prop("#field-commit-message", "value"), "");
  is(await h.prop("#field-commit-mode", "value"), "soft");

  // each task keeps its own values
  await h.page.fill("#field-commit-message", "second");
  await h.click("#list .item:has-text('Plain 2')", 100);
  is(await fieldsVisible(), false, "a task without fields shows none");
  await h.click("#list .item:has-text('Commit')", 100);
  is(await h.prop("#field-commit-message", "value"), "second");

  // Go says the value is wrong
  await h.page.evaluate("__s.runError = 'badValue'");
  await h.click("#start", 200);
  is(await h.text("#message"), "Diese Eingabe ist nicht erlaubt (Message)");
  is(await h.text("#status"), "Fertig in 100 ms · gerade eben", "the status is still the one of the last run");
  is(await h.prop("#start", "disabled"), false);
  noErrors(h);
  await h.close();
}
