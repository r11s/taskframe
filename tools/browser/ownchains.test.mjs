// Making an own toolchain from a project, renaming and deleting it (both languages).
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const lists = [
  { id: "git", source: "builtin", name: { de: "Git", en: "Git" }, description: { en: "Git: status, commit." }, version: 1, count: 6, problem: "" },
  { id: "mine", source: "own", name: { en: "Mine", de: "Meine" }, description: { en: "Mine desc" }, version: 1, count: 2, problem: "" },
];
const mock = `s.lists = ${JSON.stringify(lists)}; s.makeErr = '';
s.info.tasks.push({ id: 'save', title: 'Save', description: '', group: 'Git', order: 5, command: '', steps: ['log', 'status'], problem: '', detail: '' });
s.handlers.Toolchains = () => s.lists;
s.handlers.ToolchainPlan = (p, id) => ({ err: '', name: {en: id}, plan: { items: [], newGroups: [], room: 190 } });
s.handlers.MakeToolchain = (p, id, nd, ne, dd, de, ids) => (s.makeErr ? { err: s.makeErr, detail: 'boom', id: '', tasks: [], extra: [] } : (s.lists.push({ id, source: 'own', name: {en: ne, de: nd}, description: {en: de}, version: 1, count: ids.length, problem: '' }), { err: '', detail: '', id, tasks: ids, extra: s.extra || [] }));
s.handlers.ToolchainTexts = id => ({ err: '', name: s.lists.find(x => x.id === id).name, description: s.lists.find(x => x.id === id).description });
s.handlers.RenameToolchain = (id, nd, ne, dd, de) => { const x = s.lists.find(x => x.id === id); x.name = {en: ne, de: nd}; x.description = {en: de, de: dd}; return { err: '', detail: '' }; };
s.handlers.DeleteToolchain = id => { s.lists = s.lists.filter(x => x.id !== id); return { err: '', detail: '' }; };
`;

const texts = {
  "en-US": {
    make: "Make from this project …", title: "Make an own toolchain", six: "6 tasks belong to the toolchain.", three: "3 tasks belong to the toolchain.",
    taken: "A toolchain with this name exists already.", badId: "This folder name is not allowed (letters, digits, - and _).", noName: "The English name is missing.",
    error: "That did not work. (boom)", summary: "Toolchain made, 3 tasks. Note: the folders of save have more files. They are not taken along.",
    rename: "Change the name of the toolchain", renamed: ["Git", "Mine", "Renamed"], askTitle: "Delete the toolchain?",
    askText: 'The toolchain "Renamed" will be deleted. Projects that have tasks from it already keep them.',
  },
  "de-DE": {
    make: "Aus diesem Projekt erzeugen …", title: "Eigene Toolchain erzeugen", six: "6 Tasks gehören zur Toolchain.", three: "3 Tasks gehören zur Toolchain.",
    taken: "Eine Toolchain mit diesem Namen gibt es schon.", badId: "Der Ordnername ist nicht erlaubt (Buchstaben, Ziffern, - und _).", noName: "Der englische Name fehlt.",
    error: "Das hat nicht geklappt. (boom)", summary: "Toolchain erzeugt, 3 Tasks. Achtung: Die Ordner von save haben noch weitere Dateien. Die werden nicht mitgenommen.",
    rename: "Name der Toolchain ändern", renamed: ["Git", "Meine", "Meine eigene"], askTitle: "Toolchain löschen?",
    askText: 'Die Toolchain "Meine eigene" wird gelöscht. Projekte, die schon Tasks daraus haben, behalten sie.',
  },
};

export default async function (ctx) {
  for (const lang of ["en-US", "de-DE"]) {
    const x = texts[lang];
    const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang, height: 860, mock });
    const status = () => h.page.innerText("#tcm-status");
    const okDisabled = () => h.prop("#tcm-ok", "disabled");
    const boxes = () => h.page.evaluate("[...document.querySelectorAll('#tcm-tasks input')].map(i => i.dataset.id + (i.checked ? '+' : '-') + (i.disabled ? 'L' : ''))");
    const names = () => h.page.evaluate("[...document.querySelectorAll('.tc-name')].map(n => n.textContent)");
    await h.click("#add-toolchain", 400);
    is(await h.page.isVisible("#tc-make"), true);
    is(await h.page.innerText("#tc-make"), x.make);
    is(await h.page.isVisible("#tc-rename"), false, "a built-in toolchain can not be renamed");
    is(await h.page.isVisible("#tc-delete"), false, "nor deleted");

    await h.click("#tc-make", 300);
    is(await h.page.innerText("#tcm-title"), x.title);
    is(await h.page.inputValue("#tcm-name-en"), "Demo Project", "the name of the project is the proposal");
    is(await h.page.inputValue("#tcm-id"), "demo-project");
    is(await okDisabled(), false);
    is(await status(), x.six);
    same(await boxes(), ["log+L", "status+L", "init+", "save+", "build+", "broken-L", "plain+"], "the tasks of the project; locked: steps of a flow, and what does not work");

    await h.click("#tcm-none");
    is(await okDisabled(), true);
    is(await status(), "");
    await h.click("#tcm-tasks input[data-id=save]");
    same(await boxes(), ["log+L", "status+L", "init-", "save+", "build-", "broken-L", "plain-"], "the flow pulls its steps along");
    is(await status(), x.three);

    await h.page.fill("#tcm-name-en", "Mine");
    await h.settle();
    is(await h.page.inputValue("#tcm-id"), "mine-2", "the id is made from the name and made free");
    await h.page.fill("#tcm-id", "mine");
    await h.settle();
    is(await status(), x.taken);
    is(await okDisabled(), true);
    await h.page.fill("#tcm-id", "bad name!");
    await h.settle();
    is(await status(), x.badId);
    await h.page.fill("#tcm-name-en", "");
    await h.settle();
    is(await status(), x.noName);
    await h.page.fill("#tcm-name-en", "My own");
    await h.settle();
    is(await h.page.inputValue("#tcm-id"), "bad name!", "an id that was typed is not overwritten");
    await h.page.fill("#tcm-id", "my-own");
    await h.page.fill("#tcm-name-de", "Meine eigene");
    await h.page.fill("#tcm-desc-en", "Things");
    await h.settle();

    await h.page.evaluate("__s.makeErr = 'failed'");
    await h.click("#tcm-ok", 300);
    is(await status(), x.error);
    is(await h.prop("#tcmake", "open"), true, "an error keeps the dialog");
    is(await okDisabled(), false);
    await h.page.evaluate("__s.makeErr = ''; __s.extra = ['save']");
    await h.click("#tcm-ok", 500);
    is(await h.page.evaluate("JSON.stringify(__s.calls.filter(c => c[0]==='MakeToolchain').pop())"), '["MakeToolchain","/work/demo","my-own","Meine eigene","My own","","Things",["log","status","save"]]');
    is(await h.prop("#tcmake", "open"), false);
    is(await h.page.evaluate("document.querySelector('#tc-list input:checked').value"), "my-own", "the new toolchain is selected");
    is(await h.page.innerText("#tc-summary"), x.summary);
    is(await h.page.isVisible("#tc-rename"), true);
    is(await h.page.isVisible("#tc-delete"), true);

    await h.click("#tc-rename", 300);
    is(await h.page.innerText("#tcm-title"), x.rename);
    is((await h.page.inputValue("#tcm-name-en")) + "/" + (await h.page.inputValue("#tcm-name-de")), "My own/Meine eigene");
    is(await h.page.isVisible("#tcm-id-row"), false, "the id of a toolchain does not change");
    is(await h.page.isVisible("#tcm-tasks"), false);
    await h.page.fill("#tcm-name-en", "Renamed");
    await h.click("#tcm-ok", 400);
    same(await names(), x.renamed);

    await h.click("#tc-delete", 200);
    is(await h.page.innerText("#ask-title"), x.askTitle);
    is(await h.page.innerText("#ask-text"), x.askText);
    await h.click("#ask-cancel", 200);
    is(await h.page.evaluate("document.querySelectorAll('.tc-choice').length"), 3, "cancel keeps it");
    await h.click("#tc-delete", 200);
    await h.click("#ask-ok", 500);
    same(await names(), x.renamed.slice(0, 2), "deleted");
    is(await h.page.evaluate("document.querySelector('#tc-list input:checked').value"), "git");
    is(await h.page.isVisible("#tc-rename"), false);
    noErrors(h);
    await h.close();
  }

  // an empty project has nothing to make a toolchain from
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fempty", height: 760, mock });
  await h.click("#empty-toolchain", 400);
  is(await h.prop("#tc-make", "disabled"), true);
  noErrors(h);
  await h.close();
}
