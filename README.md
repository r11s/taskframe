# TaskFrame

<img src="docs/images/taskframe.png" alt="TaskFrame" width="160">

Runs the tasks of a project in a window of its own: build, test, commit, publish. No shell needed.

- **One window for each project.** The head shows the name of the project, bold, in its color. Windows of different
  projects are independent, and a project has at most one window.
- **Tasks are folders.** A project has a folder `.tasks`; in it every task has a folder with a `task.json`
  (a command, a title, a group). The format is in [docs/FORMAT.md](docs/FORMAT.md). Tasks can be checked into Git with the project.
- **Toolchains.** Ready-made tasks and flows for Git and Go are added to a project with the button "Toolchain …". You see what they run before anything is written, and a task that the project has already is never changed.
- **Favorites fill themselves.** Above the list: "Favorites | All". The favorites are the (at most five) tasks that you started most
  often, listed by name; they stay when you come back to the project after months. The rest is in "All", by group. Nothing to set up.
- **Groups have colors**, so that "Check", "Build" and "Publish" can be told apart at a glance.
- **Output in the window**, with a status line (running, finished in 12 s, failed with code 2) and a button to cancel.
- **Passwords are never kept.** A field with `"secret": true` is a password input; the program reads the value from an environment variable, the window forgets it at the start.
- **Asks before it runs.** The first run of the tasks of a project, and every run after `.tasks` changed, needs your "yes".
- Windows and Ubuntu (the code is prepared for macOS, but not built or tested there yet). Made with [Wails](https://wails.io) (Go and a web page); no other dependencies.

Status: version 0.2.1 (see [CHANGELOG.md](CHANGELOG.md)). Tasks can ask for input (text, a choice or a secret) before they start, flows run several tasks one after the other with one click, and toolchains add ready-made tasks for Git and Go. A log, a protocol and groups with their own page come next.

## Use

```
taskframe                      start view with the recent projects
taskframe C:\work\my-project   a window for this project
```

Starting it again while it runs opens the project in the running program. **Open project …** in the head asks for a folder.
If a project has no tasks yet, the window offers to create an example task.

Keys: `Ctrl+Enter` starts the selected task, `Up` and `Down` in the list choose a task, `F5` reads the folder again
(it also happens when the window gets the focus).

This folder has a `.tasks` of its own: **Check**, **Build** and **Git** for TaskFrame itself.

## Build

Go 1.26 or newer. On Windows:

```
.\scripts\build-windows.ps1
```

On Linux `./scripts/build-unix.sh` (it checks for the C compiler and the development files of GTK and WebKitGTK and tells you what is missing).
The tests:

```
go vet ./...
go test ./...
npm install       # once: the Markdown reader of the syntax check (marked) and Playwright
npm test          # the logic of the page, the rule checker, the syntax check and the gofmt check, needs only Node
```

The checks of the files (they only read and change nothing; the task "Check everything" runs all of them in order):

```
node tools/check-rules.mjs     # the rules of docs/dev/rules/ for frontend/js (tools/rules-baseline.json: the numbers can only go down)
node tools/check-syntax.mjs    # the syntax of HTML, CSS, Markdown, JSON and SVG, and the links in them
node tools/check-gofmt.mjs     # the Go files are formatted like gofmt wants (needs Go)
biome lint frontend/js         # Biome 2.6.12 as a program on the PATH, with biome.json
```

The task "Go vulnerabilities" (`govulncheck`) asks the database of the Go team for known faults; it needs the network, so
run it by hand before a release.

The window itself can be tested in a real browser (Chromium) with Playwright, which is not needed for anything else.
Wails is replaced by a small stand-in, so no build is needed:

```
npm install
npx playwright install chromium
npm run test:browser
```

## Layout

| Folder | What is in it |
| --- | --- |
| `cmd/taskframe/` | the program: `main.go` puts the parts together, `service.go` is the Wails service the page calls, the version, the icon of the `.exe` (`rsrc_windows_amd64.syso`) |
| `internal/tasks/` | the model: reads `.tasks` (project, groups, tasks, commands), checks the inputs, variables, lists of choices, the fingerprint of `.tasks` |
| `internal/toolchain/` | ready-made tasks for a tool (Git, Go) that can be added to a project; the built-in ones are in `builtin/` |
| `internal/store/` | what the program remembers: recent projects and what the user allowed |
| `internal/app/` | the controller: what the page can ask, runs tasks and flows, one window for each project |
| `internal/proc/` | starting and ending programs (no console window on Windows, ending a task with everything it started) |
| `frontend/` | the page (`index.html`, `style.css`, `js/`), built into the program |
| `frontend/js/model.js`, `color.js`, `output.js` | the logic of the page, without the page (tested with Node) |
| `frontend/js/view.js`, `editor.js`, `taskform.js` | builds the page (list, forms, dialogs) and the logic of the task form |
| `frontend/js/app.js` | starts the window; the parts it wires: `ui.js` (element by id, message, question, texts of `index.html`), `state.js` (what the window knows), `data.js` and `run.js` (the talk with Go: variables, lists, runs, events), `render.js` and `lists.js` (drawing), `project.js`, `taskeditor.js`, `toolchains.js`, `keys.js` (what the person does) |
| `frontend/js/backend.js` | the only file that knows Wails |
| `.tasks/` | the tasks of TaskFrame itself |
| `docs/` | `FORMAT.md` (the format of `.tasks`), `RELEASING.md` (how a version goes onto GitHub), `dev/rules/` (the rules of the code and their checks) and the pictures of this file |
| `scripts/` | the build scripts for Windows and Linux |
| `tools/` | the test of the page logic (`npm test`), the checkers of the rules, the syntax and the Go formatting (`check-*.mjs`, with their tests), the tests of the window in a browser (`tools/browser/`, `npm run test:browser`) and the tool that makes the icon resource |
| `icon/` | the icon of the program |

The rules: the model files know no window and no process; the view only builds elements and sets text; the
controller connects them; `backend.js` is the only place with Wails calls.

## License

MIT, see [LICENSE](LICENSE).
