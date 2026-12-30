// The editor and a secret field: the box "Secret", no default for a secret, and what goes into the JSON.
import { openPage, same, is, ok, noErrors } from "./lib.mjs";

const mock = String.raw`
s.sources = { deploy: JSON.stringify({ title: "Deploy", command: ["deploy.sh", "{user}"], fields: [{ name: "user", default: "me" }, { name: "pass", label: "Password", required: true, secret: true }] }, null, 2) + "\n" };
s.handlers.TaskSource = (p, id) => (s.sources[id] ? { err: "", text: s.sources[id] } : { err: "noTask" });
s.handlers.CheckTask = (p, id, text) => ({ err: "", check: { valid: true, problem: "", detail: "", warn: "", breaks: [], command: "deploy.sh {user}", text } });
s.info.tasks.push({ id: "deploy", title: "Deploy", description: "", group: "", order: 1, command: "deploy.sh {user}", problem: "", detail: "", fields: [] });
`;

export default async function (ctx) {
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", height: 900, mock });
  const page = h.page;
  const labels = n => page.evaluate(`[...document.querySelectorAll('.ed-field:nth-child(${n}) .ed-label')].map(l => l.textContent).filter(Boolean)`);
  await h.click("#list .item:has-text('Deploy')", 200);
  await h.click("#edit-task", 500);

  ok((await labels(1)).includes("Default"), "a plain field has a default");
  ok(!(await labels(2)).includes("Default"), "a secret has none");
  same(await page.evaluate("[...document.querySelectorAll('.ed-field')].map(f => f.querySelectorAll('input[type=checkbox]')[1].checked)"), [false, true], "the box Secret");
  ok((await page.innerText(".ed-field:nth-child(2)")).includes("TASKFRAME_SECRET_PASS"), "the hint names the variable");

  // making the first one secret takes its default away; the file has the flag and no default
  await page.locator(".ed-field:nth-child(1) input[type=checkbox]").nth(1).check();
  await h.settle(300);
  ok(!(await labels(1)).includes("Default"), "the default input is gone");
  await h.click("#tab-json", 300);
  const obj = JSON.parse(await page.inputValue("#ed-json"));
  same(obj.fields, [{ name: "user", secret: true }, { name: "pass", label: "Password", required: true, secret: true }], "secret in the JSON, no default");

  // and back: the plain field has a default input again (empty)
  await h.click("#tab-form", 300);
  await page.locator(".ed-field:nth-child(1) input[type=checkbox]").nth(1).uncheck();
  await h.settle(300);
  ok((await labels(1)).includes("Default"), "the default input is back");
  noErrors(h);
  await h.close();
}
