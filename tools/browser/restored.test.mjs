// How the tasks ended the last time (kept by Go in runs.json): marks, status with the age, the note that the output is
// not kept, bad data, and that a new run replaces the note.
import { openPage, same, ok, is, noErrors } from "./lib.mjs";

const P = "/work/demo";
// times are relative to the moment the page loads
const mockRuns = String.raw`
const now = Date.now();
s.lastRuns = {
  build: { kind: "done", code: 0, ms: 4200, at: now - 3 * 60000 },
  log: { kind: "failed", code: 2, ms: 900, at: now - 5 * 3600000 },
  plain: { kind: "bogus", code: 0, ms: 1, at: now },
  gone: { kind: "done", code: 0, ms: 1, at: now },
};
`;

const texts = {
  "en-US": { build: "Finished in 4.2 s · 3 min ago", log: "Failed (code 2) after 900 ms · 5 h ago", ready: "Ready", empty: "No output yet.",
    note: "(The output of that run is not kept.)", out: "$ powershell -File \"C:/x y/build.ps1\"\n✓ Finished in 4.2 s\n(The output of that run is not kept.)\n" },
  "de-DE": { build: "Fertig in 4,2 s · vor 3 min", log: "Fehler (Code 2) nach 900 ms · vor 5 h", ready: "Bereit", empty: "Noch keine Ausgabe.",
    note: "(Die Ausgabe dieses Laufs wird nicht aufbewahrt.)", out: "$ powershell -File \"C:/x y/build.ps1\"\n✓ Fertig in 4,2 s\n(Die Ausgabe dieses Laufs wird nicht aufbewahrt.)\n" },
};

export default async function (ctx) {
  for (const lang of ["en-US", "de-DE"]) {
    const x = texts[lang];
    const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", lang, wait: 600, mock: mockRuns });
    same(await h.page.evaluate("[...document.querySelectorAll('#list .item')].map(e => e.querySelector('.item-title').textContent + ':' + e.querySelector('.mark').textContent)"),
      ["Broken:", "Plain task:", "Log:✗", "Status:", "Init:", "Build:✓"], lang + ": marks of the tasks that ran; a kind that is not known and a task that is gone give none");
    await h.click("#list .item:has-text('Build')", 200);
    is(await h.page.innerText("#status"), x.build);
    ok(/^\d{2,4}[-.]\d\d[-.]\d{2,4} \d\d:\d\d:\d\d$/.test(await h.page.innerText("#output-head")), "date and time of that run");
    is(await h.prop("#output-head", "hidden"), false);
    is(await h.page.innerText("#output"), x.out, "what is known of the run, and that the output is not kept");
    await h.click("#list .item:has-text('Log')", 200);
    is(await h.page.innerText("#status"), x.log);
    await h.click("#list .item:has-text('Plain')", 200);
    is(await h.page.innerText("#status"), x.ready);
    is(await h.page.innerText("#output"), x.empty);
    is((await h.calls()).filter(c => c === "LastRuns").length, 1, "asked once");
    noErrors(h);
    await h.close();
  }

  // nothing kept (null) and a call that fails: the window works as before
  for (const [name, mock] of [["null", "s.lastRuns = null;"], ["throw", "s.handlers.LastRuns = () => { throw new Error('no'); };"]]) {
    const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", mock });
    await h.click("#list .item:has-text('Build')", 150);
    is(await h.view(), "tasks", name);
    is(await h.page.innerText("#status"), "Ready", name);
    noErrors(h);
    await h.close();
  }

  // a new run replaces the note
  const h = await openPage(ctx, { path: "?project=%2Fwork%2Fdemo", mock: mockRuns });
  await h.page.evaluate("__s.trusted = true");
  await h.click("#list .item:has-text('Build')", 100);
  await h.click("#start", 200);
  await h.emit("task:started", { project: P, run: 1, task: "build", index: 1, total: 1 });
  await h.emit("task:output", { project: P, run: 1, task: "build", text: "compiling\n" });
  await h.emit("task:done", { project: P, run: 1, task: "build", code: 0, cancelled: false, ms: 1000 });
  await h.emit("seq:done", { project: P, total: 1, ran: 1, stopped: "", task: "", detail: "", code: 0, ms: 1000 });
  is(await h.page.innerText("#output"), '$ powershell -File "C:/x y/build.ps1"\ncompiling\n✓ Finished in 1.0 s\n');
  is(await h.page.innerText("#status"), "Finished in 1.0 s · just now");
  noErrors(h);
  await h.close();
}
