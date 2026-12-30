// The tabs Favorites / All: the tasks that were started most often (at most 5, sorted by title), what is remembered,
// bad data, the hint when nothing was started, a run that changes the favorites, and few tasks: no tabs.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const P = "/work/demo";
const DAY = 86400000;
const usage = `s.usage = (() => { const now = Date.now(); const day = ${DAY};
  const use = (task, count, ago = day) => ({ task, count, last: now - ago });
  return [use('build', 3), use('log', 2, 2 * day), use('plain', 1), use('status', 5, 3 * day), use('init', 9, 400 * day), use('broken', 9)]; })();`;

export default async function (ctx) {
  const tabs = h => h.page.evaluate("[...document.querySelectorAll('#list .list-tab')].map(b => b.textContent + (b.getAttribute('aria-selected') === 'true' ? '*' : ''))");
  const rows = h => h.page.evaluate("[...document.querySelectorAll('#list .group-head, #list .item')].map(e => e.classList.contains('item') ? '  ' + e.querySelector('.item-title').textContent + (e.getAttribute('aria-current') === 'true' ? ' *' : '') : e.textContent)");
  const open = (options = {}) => openPage(ctx, { path: "?project=%2Fwork%2Fdemo", wait: 600, ...options });

  for (const [lang, fav, all, tasksName] of [["en-US", "Favorites", "All", "Tasks"], ["de-DE", "Favoriten", "Alle", "Aufgaben"]]) {
    const h = await open({ lang, mock: usage });
    same(await tabs(h), [fav + "*", all], lang + ": the favorites are shown first");
    same(await rows(h), ["  Build *", "  Init", "  Log", "  Plain task", "  Status"], "five tasks, by title; the one that was started most is not first; Broken (a problem) is not there");
    same(await h.page.evaluate("[...document.querySelectorAll('#list .item')].map(e => e.style.getPropertyValue('--group'))"), ["#b0485a", "#2e8b6f", "#2e8b6f", "#2f6fb3", "#2e8b6f"], "each keeps the color of its group");
    is(await h.page.innerText("#task-title"), "Build");

    await h.page.focus("#list .item >> nth=0");
    for (let i = 0; i < 3; i++) await h.page.keyboard.press("ArrowDown");
    await h.settle();
    same(await rows(h), ["  Build", "  Init", "  Log", "  Plain task *", "  Status"], "the arrow keys stay in the favorites");

    await h.click("#list .list-tab[data-view=all]", 150);
    same(await tabs(h), [fav, all + "*"]);
    same((await rows(h)).slice(0, 4), [tasksName, "  Broken", "  Plain task *", "▾Git"], "all tasks, in their groups");
    is(await h.page.evaluate("document.activeElement.dataset.view"), "all", "the focus stays on the tab");
    await h.page.reload();
    await h.settle(600);
    same(await tabs(h), [fav, all + "*"], "the choice is remembered");
    await h.click("#list .list-tab[data-view=fav]", 150);
    same(await rows(h), ["  Build", "  Init", "  Log", "  Plain task *", "  Status"]);
    is(await h.page.innerText("#task-title"), "Plain task", "the selected task stays selected");
    noErrors(h);
    await h.close();
  }

  // no usage (null), and a call that fails: all tasks, no error
  let h = await open();
  same(await tabs(h), ["Favorites", "All*"]);
  same((await rows(h)).slice(0, 3), ["Tasks", "  Broken", "  Plain task *"]);
  noErrors(h);
  await h.close();
  h = await open({ mock: "s.handlers.Usage = () => { throw new Error('no'); };" });
  same(await tabs(h), ["Favorites", "All*"]);
  noErrors(h);
  await h.close();

  // the favorites were chosen, but nothing was started yet
  h = await open({ mock: "s.usage = []; localStorage.setItem('taskframe.view./work/demo', 'fav');" });
  same(await tabs(h), ["Favorites*", "All"]);
  same(await rows(h), []);
  is(await h.page.innerText("#list .list-hint"), "No favorites yet. Here are the 5 tasks that you started most often.");
  noErrors(h);
  await h.close();

  // a run changes the favorites
  h = await open({ mock: "s.usage = [];" });
  same(await tabs(h), ["Favorites", "All*"], "nothing started: all tasks");
  await h.page.evaluate("__s.usage = [{ task: 'build', count: 2, last: Date.now() }]; __s.trusted = true");
  await h.click("#list .item:has-text('Build')");
  await h.click("#start", 150);
  await h.emit("task:started", { project: P, run: 1, task: "build", index: 1, total: 1 });
  await h.emit("task:done", { project: P, run: 1, task: "build", code: 0, cancelled: false, ms: 10 });
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 10 });
  await h.click("#list .list-tab[data-view=fav]", 150);
  same(await rows(h), ["  Build *"], "the task that was started is a favorite now");
  noErrors(h);
  await h.close();

  // five tasks or fewer: no tabs
  h = await open({ mock: usage + "s.info = { ...s.info, tasks: s.info.tasks.slice(0, 4) };" });
  same(await tabs(h), []);
  same((await rows(h)).slice(0, 3), ["Tasks", "  Broken", "▾Git"]);
  noErrors(h);
  await h.close();
}
