// The dialog "Toolchain …": choose a toolchain, the plan with its states, flows pull their steps along, add, errors, Escape.
// Both languages. Also the buttons in the empty project and the start view.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const item = (id, title, group, order, command, status = "new", extra = {}) => ({ id, title, description: "Tip for " + title, group, order, flow: false, steps: [], command, problem: "", detail: "", status, needs: [], ...extra });
const plan = {
  items: [
    item("git-add", "Add", "Git/Commit", 1, "git add -v -- {path}"),
    item("git-commit", "Commit", "Git/Commit", 2, "git commit -m {message}", "same"),
    item("git-push", "Push", "Git/Commit", 3, "git push", "different"),
    item("git-save", "Save", "Git/Commit", 0, "", "new", { flow: true, steps: ["git-add", "git-commit"], needs: ["git-add"] }),
    item("git-status", "Status", "Git/Status", 0, "git status -sb"),
    item("git-odd", "Odd", "Git/Status", 1, "", "new", { problem: "noCommand" }),
  ],
  newGroups: ["Git", "Git/Commit", "Git/Status"], room: 190,
};
const lists = [
  { id: "git", source: "builtin", name: { de: "Git", en: "Git" }, description: { de: "Git de", en: "Git: status, commit, branches." }, version: 1, count: 6, problem: "" },
  { id: "go", source: "builtin", name: { en: "Go" }, description: { en: "Go tasks." }, version: 1, count: 3, problem: "" },
  { id: "mine", source: "own", name: { en: "Mine" }, description: {}, version: 1, count: 0, problem: "toolchain.json: broken" },
];
export const mock = `s.lists = ${JSON.stringify(lists)}; s.plan = ${JSON.stringify(plan)}; s.addError = '';
s.handlers.Toolchains = () => s.lists;
s.handlers.ToolchainPlan = (p, id) => (id === 'nope' ? { err: 'noToolchain', detail: 'x' } : id === 'go' ? { err: '', name: {en:'Go'}, plan: { items: [], newGroups: [], room: 190 } } : { err: '', name: {en:'Git'}, plan: s.plan });
s.handlers.AddToolchain = (p, id, ids) => (s.addError ? { err: s.addError, detail: 'boom', result: { added: [], same: [], skipped: [], groups: [] } } : { err: '', detail: '', result: { added: ids, same: [], skipped: s.skipped || [], groups: [] } });
`;

const texts = {
  "en-US": {
    button: "Toolchain …", desc: "Git: status, commit, branches.", comes: "comes with the flow", there: "already there", other: "there in another form, stays", neu: "new", broken: "does not work here",
    summary: "3 tasks will be added. 2 there already, 1 of them in another form: they stay as they are.",
    afterUntick: "One task will be added. 2 there already, 1 of them in another form: they stay as they are.",
    nothing: "Nothing to do: everything chosen is there already. 2 there already, 1 of them in another form: they stay as they are.",
    flowOnly: "2 tasks will be added. 2 there already, 1 of them in another form: they stay as they are.",
    goSummary: "Nothing to do: everything chosen is there already.", error: "That did not work. (boom)", message: "3 added, 1 left unchanged.",
    choices: ["Gitbuilt in6 tasks", "Gobuilt in3 tasks", "Mineyour owntoolchain.json: broken"],
  },
  "de-DE": {
    button: "Toolchain …", desc: "Git de", comes: "kommt mit dem Ablauf", there: "schon da", other: "anders da, bleibt", neu: "neu", broken: "geht hier nicht",
    summary: "3 Tasks werden hinzugefügt. 2 schon vorhanden, 1 davon anders: sie bleiben, wie sie sind.",
    afterUntick: "Ein Task wird hinzugefügt. 2 schon vorhanden, 1 davon anders: sie bleiben, wie sie sind.",
    nothing: "Nichts zu tun: alles Gewählte ist schon da. 2 schon vorhanden, 1 davon anders: sie bleiben, wie sie sind.",
    flowOnly: "2 Tasks werden hinzugefügt. 2 schon vorhanden, 1 davon anders: sie bleiben, wie sie sind.",
    goSummary: "Nichts zu tun: alles Gewählte ist schon da.", error: "Das hat nicht geklappt. (boom)", message: "3 hinzugefügt, 1 unverändert gelassen.",
    choices: ["Gitmitgeliefert6 Tasks", "Gomitgeliefert3 Tasks", "Mineeigenetoolchain.json: broken"],
  },
};

export default async function (ctx) {
  for (const lang of ["en-US", "de-DE"]) {
    const x = texts[lang];
    const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang, height: 760, mock });
    const summary = () => h.page.innerText("#tc-summary");
    const addDisabled = () => h.prop("#tc-add", "disabled");
    is(await h.page.isVisible("#add-toolchain"), true, lang + ": button");
    is(await h.page.innerText("#add-toolchain"), x.button);
    await h.click("#add-toolchain", 400);
    is(await h.prop("#tc", "open"), true, lang + ": dialog open");
    same(await h.page.evaluate("[...document.querySelectorAll('.tc-choice')].map(l => l.textContent.replace(/\\s+/g,' ').trim())"), x.choices);
    is(await h.page.evaluate("document.querySelector('.tc-choice input:checked')?.value"), "git");
    is(await h.page.evaluate("document.querySelectorAll('.tc-choice input')[2].disabled"), true, "a toolchain with a problem can not be chosen");
    is(await h.page.innerText("#tc-desc"), x.desc);
    same(await h.page.evaluate("[...document.querySelectorAll('.tc-row')].map(r => [r.querySelector('.tc-title').textContent, r.querySelector('input').checked, r.querySelector('input').disabled, r.querySelector('.tc-state').textContent, r.querySelector('.tc-what').textContent])"), [
      ["Add", true, true, x.comes, "git add -v -- {path}"],
      ["Commit", false, true, x.there, "git commit -m {message}"],
      ["Push", false, true, x.other, "git push"],
      ["▶ Save", true, false, x.neu, "▶ Add → Commit"],
      ["Status", true, false, x.neu, "git status -sb"],
      ["Odd", false, true, x.broken, ""],
    ], "the rows: ticked, locked, state, what");
    is(await summary(), x.summary);
    is(await addDisabled(), false);

    await h.click("input[data-id='git-save']");
    await h.click("input[data-id='git-add']");
    is(await summary(), x.afterUntick, "flow and Add unticked");
    await h.click("#tc-none");
    is(await addDisabled(), true, "nothing chosen: nothing to add");
    is(await summary(), x.nothing);
    await h.click("input[data-id='git-save']");
    same(await h.page.evaluate("[document.querySelector(\"input[data-id='git-add']\").checked, document.querySelector(\"input[data-id='git-add']\").disabled]"), [true, true], "the flow pulls its step along and locks it");
    is(await summary(), x.flowOnly);

    await h.click(".tc-choice:has-text('Go')", 300);
    is(await h.page.evaluate("document.querySelectorAll('.tc-row').length"), 0);
    is(await summary(), x.goSummary);
    await h.click(".tc-choice:has-text('Git')", 300);

    await h.page.evaluate("__s.addError = 'failed'");
    await h.click("#tc-add", 200);
    is(await summary(), x.error);
    is(await h.prop("#tc", "open"), true, "the dialog stays open after an error");
    is(await addDisabled(), false);
    await h.page.evaluate("__s.addError = ''; __s.skipped = ['git-push']");
    const reads = await h.page.evaluate("__s.calls.filter(c => c[0]==='Project').length");
    await h.click("#tc-add", 400);
    is(await h.prop("#tc", "open"), false, "closed after adding");
    is(await h.page.innerText("#message"), x.message);
    is(await h.page.evaluate("JSON.stringify(__s.calls.filter(c => c[0]==='AddToolchain').pop())"), '["AddToolchain","/work/demo","git",["git-add","git-save","git-status"]]');
    ok(await h.page.evaluate("__s.calls.filter(c => c[0]==='Project').length") > reads, "the project is read again");
    await h.click("#add-toolchain", 300);
    await h.page.keyboard.press("Escape");
    await h.settle();
    is(await h.prop("#tc", "open"), false, "Escape closes");
    noErrors(h);
    await h.close();
  }

  // the empty project has a button in the header and one of its own, the start view none
  let h = await openPage(ctx, { path: "?project=%2Fwork%2Fempty", mock });
  is(await h.page.isVisible("#add-toolchain"), true, "the button in the header is there in an empty project too");
  is(await h.page.isVisible("#empty-toolchain"), true);
  await h.click("#empty-toolchain", 400);
  is(await h.prop("#tc", "open"), true);
  is(await h.page.evaluate("document.querySelectorAll('.tc-row').length"), 6);
  noErrors(h);
  await h.close();
  h = await openPage(ctx, { mock });
  is(await h.page.isVisible("#add-toolchain"), false, "the start view has no toolchain button");
  await h.close();
}
