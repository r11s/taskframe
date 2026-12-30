// A secret field: a password input, never kept, empty after every start, only ten stars where the window shows it.
import { openPage, same, is, ok, noErrors } from "./lib.mjs";

const mock = `
s.info.tasks.push(
  { id: "deploy", title: "Deploy", description: "", group: "Publish", order: 1, command: "deploy.sh {user}", problem: "", detail: "", auto: false, fields: [
    { name: "user", label: "User", type: "text", default: "", placeholder: "", required: true, options: null, pattern: "", secret: false },
    { name: "pass", label: "Password", type: "text", default: "", placeholder: "", required: true, options: null, pattern: "", secret: true } ] });
s.info.tasks.push({ id: "ship", title: "Ship", description: "", group: "Publish", order: 2, command: "", problem: "", detail: "", steps: ["deploy"], fields: [] });
s.trusted = true;
s.handlers.RunMany = (p, ids, values) => (s.runError ? { err: s.runError, detail: "Password" } : { run: 1, command: "deploy.sh" });
`;
const SECRET = "Hunter2 & Co";
const end = code => `__emit('task:started', {project:'/work/demo', run:1, task:'deploy', index:1, total:1});
  __emit('task:done', {project:'/work/demo', run:1, task:'deploy', code:${code}, cancelled:false, ms:100});
  __emit('seq:done', {project:'/work/demo', total:1, ran:1, stopped:'', task:'deploy', detail:''})`;

export default async function (ctx) {
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", mock });
  await h.click("#list .item:has-text('Deploy')", 150);
  same(await h.page.evaluate("[...document.querySelectorAll('#fields input')].map(i => i.type + ' ' + i.autocomplete)"), ["text off", "password new-password"], "the secret is a password input");

  // it is sent with the start, and the input is empty at once, whatever comes of the run
  await h.page.fill("#field-deploy-user", "rainer");
  await h.page.fill("#field-deploy-pass", SECRET);
  const everything = () => h.page.evaluate(`JSON.stringify([document.body.innerText, localStorage, sessionStorage, Object.entries(__s).filter(([k]) => k !== "calls").map(([k, v]) => { try { return JSON.stringify(v); } catch { return ""; } })])`);
  await h.click("#start", 200);
  same((await h.callsFull()).filter(c => c[0] === "RunMany").map(c => c.slice(1)), [["/work/demo", ["deploy"], { deploy: { user: "rainer", pass: SECRET } }]], "Go gets the value");
  is(await h.prop("#field-deploy-pass", "value"), "", "the input is empty while it runs");
  await h.page.evaluate(`__emit('task:started', {project:'/work/demo', run:1, task:'deploy', index:1, total:1}); __emit('task:output', {project:'/work/demo', run:1, task:'deploy', text:'working\\n'})`);
  await h.settle(100);
  is((await h.text("#output")).split("\n")[0], "$ deploy.sh rainer  [TASKFRAME_SECRET_PASS=**********]", "the line shows ten stars, not the value, not the length");
  ok(!(await everything()).includes("Hunter2"), "the secret is nowhere in the page, the storage or the mock");

  // after a failure the plain value stays, the secret is gone
  await h.page.evaluate(`__emit('task:done', {project:'/work/demo', run:1, task:'deploy', code:1, cancelled:false, ms:100}); __emit('seq:done', {project:'/work/demo', total:1, ran:1, stopped:'', task:'deploy', detail:''})`);
  await h.settle(150);
  is(await h.prop("#field-deploy-user", "value"), "rainer", "a plain value stays after a failure");
  is(await h.prop("#field-deploy-pass", "value"), "", "the secret does not");

  // a start that Go refuses empties it too
  await h.page.fill("#field-deploy-pass", SECRET);
  await h.page.evaluate("__s.runError = 'badValue'");
  await h.click("#start", 200);
  is(await h.prop("#field-deploy-pass", "value"), "", "a refused start empties the secret");
  is(await h.text("#message"), "This input is not allowed (Password)", "and says which input is wrong");
  await h.page.evaluate("__s.runError = ''");

  // required: nothing typed, nothing sent
  const before = (await h.calls()).filter(c => c === "RunMany").length;
  await h.page.fill("#field-deploy-user", "rainer");
  await h.click("#start", 150);
  is(await h.page.evaluate("document.activeElement.id"), "field-deploy-pass", "the focus goes to the empty secret");
  is((await h.calls()).filter(c => c === "RunMany").length, before, "nothing was started");
  ok(!(await everything()).includes("Hunter2"), "still nowhere");

  // a flow asks for the secret of its step, once, and forgets it as well
  await h.click("#list .item:has-text('Ship')", 200);
  same(await h.page.evaluate("[...document.querySelectorAll('#flow-steps input')].map(i => i.type)"), ["text", "password"], "the step shows a password input");
  await h.page.fill("#flow-steps input[type=text]", "rainer");
  await h.page.fill("#flow-steps input[type=password]", SECRET);
  await h.click("#start", 200);
  const last = (await h.callsFull()).filter(c => c[0] === "RunMany").pop();
  same(last.slice(1), ["/work/demo", ["ship"], { deploy: { user: "rainer", pass: SECRET } }], "Go gets the value of the step");
  is(await h.prop("#flow-steps input[type=password]", "value"), "", "empty again");
  ok(!(await everything()).includes("Hunter2"), "nowhere in the page");
  noErrors(h);
  await h.close();
}
