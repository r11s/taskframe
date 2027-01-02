// app.js: starts the window. The parts: ui.js (what all need), state.js (what the window knows), data.js and run.js (the
// talk with Go), render.js and lists.js (drawing), project.js, taskeditor.js, toolchains.js and keys.js (what the person
// does). Go is reached only through backend.js; the page is built by view.js and editor.js.

import { initKeys } from "./keys.js";
import { projectOfSearch } from "./model.js";
import { initProject, load, showStart } from "./project.js";
import { initRender } from "./render.js";
import { initRun } from "./run.js";
import { state } from "./state.js";
import { initEditor } from "./taskeditor.js";
import { initToolchains } from "./toolchains.js";
import { applyTexts, initUi } from "./ui.js";

// main builds the parts of the window, then shows the start page or loads the project that the address names.
async function main() {
  applyTexts();
  initUi();
  initProject();
  initRun();
  initEditor();
  initToolchains();
  initRender();
  initKeys();
  state.path = projectOfSearch(location.search);
  if (!state.path) {
    await showStart();
    return;
  }
  await load(true);
}

main();
