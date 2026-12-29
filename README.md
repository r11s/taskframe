# TaskFrame

<img src="images/taskframe.png" alt="TaskFrame" width="160">

Runs the tasks of a project in a window of its own: build, test, commit, publish. No shell needed.

- **One window for each project.** The head shows the name of the project, bold, in its color. Windows of different
  projects are independent, and a project has at most one window.
- **Tasks are folders.** A project has a folder `.tasks`; in it every task has a folder with a `task.json`
  (a command, a title, a group). The format is in [FORMAT.md](FORMAT.md). Tasks can be checked into Git with the project.
- **Groups have colors**, so that "Check", "Build" and "Publish" can be told apart at a glance.
- **Output in the window**, with a status line (running, finished in 12 s, failed with code 2) and a button to cancel.
- **Asks before it runs.** The first run of the tasks of a project, and every run after `.tasks` changed, needs your "yes".
- Windows, Ubuntu and macOS. Made with [Wails](https://wails.io) (Go and a web page); no other dependencies.

Status: version 0.1.0, the first step. Tasks can ask for input (text or a choice) before they start, and flows run several tasks one after the other with one click, stopping at the first error. A log, a protocol and groups with their own page come next.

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
.\build-windows.ps1
```

On Linux `./build-unix.sh` (it checks for the C compiler and the development files of GTK and WebKitGTK and tells you what is missing).
The tests:

```
go vet ./...
go test ./...
npm test          # the logic of the page, needs only Node
```

## Layout

| File | What it does |
| --- | --- |
| `project.go` | reads `.tasks`: project, groups, tasks, commands (the model) |
| `store.go`, `trust.go` | recent projects, permissions, the fingerprint of `.tasks` |
| `runner.go`, `decode.go` | runs a task, sends its output in pieces, reads the text of the output |
| `service.go`, `windows.go` | what the page can ask, one window for each project |
| `platform_*.go` | ending a task with everything it started, no console window on Windows |
| `frontend/js/model.js`, `color.js`, `output.js` | the logic of the page, without the page (tested with Node) |
| `frontend/js/view.js`, `app.js` | builds the page, handles buttons and keys |
| `frontend/js/backend.js` | the only file that knows Wails |

The rules: the model files know no window and no process; the view only builds elements and sets text; the
controller connects them; `backend.js` is the only place with Wails calls.

## License

MIT, see [LICENSE](LICENSE).
