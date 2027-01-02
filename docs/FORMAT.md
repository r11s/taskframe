# The format of `.tasks`

A project is any folder. Its tasks are in the folder `.tasks` inside it:

```
my-project/
└── .tasks/
    ├── project.json          optional: name, color and groups of the project
    ├── test/
    │   └── task.json         one folder for each task
    ├── build/
    │   ├── task.json
    │   └── build.ps1         scripts and other files of the task can lie beside task.json
    └── ...
```

TaskFrame shows one window for each project. The window lists the tasks, you choose one and press **Start**.
The output of the command is shown in the window. The files are plain text: edit them with any editor, and check
them into Git with the project.

## project.json

All fields are optional. Without the file the name is the name of the folder and the color is chosen from the name.

```json
{
  "name": "MonacoFrame",
  "color": "#2f6fb3",
  "groups": [
    { "name": "Check", "color": "#2e8b6f" },
    { "name": "Release", "color": "#b0485a" }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `name` | The name in the head of the window (bold, on the color of the project). |
| `color` | `#rrggbb`. The head of the window has this color. The text on it is white or black, whichever reads better. Anything else is replaced by a color chosen from the name. |
| `groups` | The order, the colors and the start state of the groups. A group that only a task names comes after these, with a color chosen from its name. A name like `Git/Commit` is a group inside a group: see below. |

A listed group can have `"collapsed": true`: it is closed when the project opens, and its tasks are hidden until the
person clicks the head of the group. A click on a head opens or closes the group (also with Enter or Space), and the
window remembers the choice for each project. Closing a group closes the groups inside it. The head of a closed group
shows ● when a task in it runs and ✗ when one has failed. The arrow keys skip tasks in closed groups.

### Groups inside groups

A group name with a slash, `"group": "Git/Commit"`, is the group **Commit** inside the group **Git** (two levels, the
text after the first slash is the name). The list shows **Git** as a heading and **Commit** under it, a little
indented. Only the groups that you want to put in a certain order or give a color have to be listed in `project.json`:

```json
"groups": [
  { "name": "Git", "color": "#8250a8" },
  { "name": "Git/Settings" },
  { "name": "Git/Status" },
  { "name": "Git/Commit" }
]
```

A group inside another has the color of its parent unless it has one of its own. The parent need not be listed or have
tasks of its own. Tasks that belong together go in one group (`Git/Commit` holds add, commit and push); tasks that
are meant to run one after the other are a flow (see "Flows").

## task.json

Only `command` is needed.

```json
{
  "title": "Test",
  "description": "Runs the tests of the Go side.",
  "group": "Check",
  "order": 2,
  "command": ["go", "test", "-count=1", "./..."]
}
```

| Field | Meaning |
| --- | --- |
| `title` | The name in the list. Default: the name of the folder. |
| `description` | A line or two under the title. |
| `group` | The heading in the list; the group has the color from `project.json`. Tasks without a group come first. |
| `order` | A number. Tasks are sorted by `order`, then by title. Default 0. |
| `command` | What to run: see below. A task has either a `command` or `steps`. |
| `auto` | `true`: the window starts the task by itself when it is selected (for tasks that only show something): see "Tasks that start by themselves". |
| `steps` | The ids of other tasks that run one after the other: this task is a flow, see "Flows". |
| `when` | A condition that must hold for the task to be startable: see below. |
| `okCodes` | Exit codes besides 0 that count as success, like `[1]` for `git check-ignore`, which answers "no" with 1. See "How the command runs". |
| `fields` | Inputs that the person fills in before the start: see below. |
| `env` | Extra environment variables for the program, like `{ "GIT_TERMINAL_PROMPT": "0" }`. See "How the command runs". |

A folder in `.tasks` without a `task.json` is not a task, and neither is a folder whose name starts with a dot.
A `task.json` that cannot be read, or has no command for this system, is shown struck through with the reason.
Unknown fields are ignored.

### command

A **list of words**: the program and its arguments. There is no shell: nothing is split, expanded or interpreted
(no `&&`, no `*`, no `$HOME`). If you need that, write a script and start it.

```json
"command": ["git", "log", "--oneline", "-15"]
```

One list **for each system**: `windows`, `linux`, `darwin`, and `default` for all others. The first match counts.

```json
"command": {
  "windows": ["powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "{task}/build.ps1"],
  "default": ["sh", "{task}/build.sh"]
}
```

In the words, two names are replaced by the absolute path:

| Name | Replaced by |
| --- | --- |
| `{project}` | the folder of the project |
| `{task}` | the folder of the task (`.tasks/<name>`) |

### when

A task can be **locked** while its condition does not hold. It stays in the list, with the reason, and its **Start**
button is off. The paths are in the project folder (no absolute paths, no `..`); one path or a list.

```json
"when": { "missing": ".git" }
```

| Field | The task can start only if ... |
| --- | --- |
| `missing` | none of these paths exists |
| `exists` | all of these paths exist |

Both fields may be used together. The condition is looked at again at the moment of the start, so a window that shows an
old state cannot start a locked task. `git init` in `.tasks/git-init` uses `"missing": ".git"`: with a repository
in the folder it is locked. (It does not look at the folders above the project: a project inside another repository
can still create a repository of its own.)

### fields

A task can ask for input before it starts: **fields** that appear above the output. What the person types goes into
the words of the command as `{name}`.

```json
{
  "title": "Commit",
  "command": ["git", "commit", "-m", "{message}"],
  "fields": [
    { "name": "message", "label": "Message", "required": true, "placeholder": "What changed?" }
  ]
}
```

| Field | Meaning |
| --- | --- |
| `name` | Required. Letters, digits and `_`, starting with a letter. Not `project` or `task`. Each name once. |
| `label` | The text in front of the input (default: the name). |
| `type` | `text` (one line, the default) or `choice` (a list; the person picks one of `options`). |
| `default` | What the input holds at first. A text may use variables (see below). For a `choice` it must be one of the options (else the first). |
| `placeholder` | A hint in an empty text input. |
| `required` | `true`: a text input must not be empty. |
| `options` | For a `choice`: the list of words to choose from. Not empty, no doubles. |
| `optionsFrom` | For a `choice`: instead of `options`, a command (a list of words, like `command`) that writes the choices, one on each line. See below. |
| `pattern` | For a text input: a regular expression (Go syntax) that must match the **whole** value. |
| `secret` | `true`: the input is a password (see "Secrets" below). Only for a text; it has no `default`. |

- A value is **one word** of the command, whatever it contains: there is no shell, so quotes, `&`, `;` or `$(...)`
  do nothing, and a value that holds `{project}` stays as typed. Leading and trailing blanks of a text are removed;
  a text with a line break or another control character is refused, and so is one over 2000 bytes.
- A program may take a value that starts with `-` for an option. Where that matters, use `pattern`
  (for example `[A-Za-z0-9][A-Za-z0-9._/-]*` for a branch name) or put `--` before the word.
- Go checks every value again at the start (required, choice, pattern), whatever the window sent.
- The window keeps what was typed for each task until the task ends with code 0; then the inputs are empty again.
  Enter in a text input starts the task.
- `{name}` is shown as it is in the line "Command" of the task, not with the value.
- Fields that are not valid make the task unusable (shown as a problem), the other tasks stay.

#### Secrets

A field with `"secret": true` is for a password or a token:

```json
{ "title": "Deploy", "command": ["./deploy.sh", "{user}"],
  "fields": [{ "name": "user" }, { "name": "pass", "label": "Password", "required": true, "secret": true }] }
```

- The window shows dots while the person types. The value is **never kept**: not in the inputs that the window
  remembers, not in `~/.taskframe`, not in the browser storage, not in a file. After every start the input is empty
  again, whatever came of the run.
- The program gets it **only through the environment**, as `TASKFRAME_SECRET_<NAME>` (the name in capitals, here
  `TASKFRAME_SECRET_PASS`), never in the command line, where other programs could read it. So a secret must not be
  used as `{name}` in `command`: such a task is shown as a problem. Two secrets must not make the same variable.
- The line above the output shows where it went and always **ten stars**, whatever the length:
  `$ ./deploy.sh rainer  [TASKFRAME_SECRET_PASS=**********]`.
- A secret has no `default` (it would be written into the file you check in). Blanks at its start and end stay.
- A task with a secret never starts by itself (`auto` is ignored), and a flow asks for the secrets of its steps once,
  before it starts.
- What TaskFrame does **not** do: look for the value in the output of the program. If your program prints the password,
  it is in the output. And a program that runs as the same user can read the environment of a running program.

#### Variables in a default

The `default` of a text field can use these variables. The window fills them in when it shows the input:

| Variable | Value |
| --- | --- |
| `{date}`, `{time}`, `{datetime}` | `2026-12-29`, `14:03`, `2026-12-29 14:03` (the time of the computer) |
| `{branch}` | The name of the branch (empty on a detached HEAD or without Git). |
| `{git.count}` | The number of changed files (new, changed, added, deleted). |
| `{git.files}` | The names of the changed files, the first four: `app.js, view.js, style.css, a.go +3`. |
| `{stardate}` | The year and the day of the year, like a stardate: `2026.363` (29 December 2026). |
| `{projectname}` | The name of the project (from `project.json`, else the name of the folder). |

```json
{ "name": "message", "label": "Message", "required": true, "default": "Sternzeit {stardate} · {time} · {projectname} @ {branch}" }
```

- Something unknown in braces stays as it is. When a variable is empty, no extra blank is left.
- An input that nobody has touched is brought up to date when the task is selected again, when the window gets the
  focus, and after a run (the files have changed then). Text that the person typed is never replaced.
- The values from Git are only made when the project is allowed (see "Permission"): Git can run programs that a
  repository names in its own settings. Without the permission, `{date}` and `{time}` work and the others are empty.
- The Git commands behind them only read (`git status`, `git symbolic-ref`).

#### A list of choices from a command

```json
{ "name": "name", "label": "Branch", "type": "choice",
  "optionsFrom": ["git", "for-each-ref", "--format=%(refname:short)", "refs/heads"] }
```

The command runs in the project folder, without a shell, with the same `TASKFRAME_` variables as the task itself (see
"How the command runs"), and ends after 5 seconds. Each line of its output is a choice
(blank lines, repeated lines, lines over 200 bytes and lines with control characters are left out; at most 200).
It is run when the task is selected and after a run, and again at the start, where the value must be one of the lines.

This is a command of the project, so it only runs when the project is allowed. Until then the field shows "allow
first"; a click on **Start** asks for the permission as usual. `optionsFrom` and `options` can not be used together.

### Tasks that start by themselves

`"auto": true` is for tasks that only show something (the status of Git, the log, a file). Selecting such a task in the
list starts it, and the output is there without a click on **Start**, which stays as "run again".

- The task runs only if nothing else runs, it is not locked (`when`), it has no input that is required and empty,
  and its last run ended at least 5 seconds ago. Otherwise the output of the last run stays, so clicking back and
  forth does not make the output flicker.
- It also runs when the project is opened and this task was the selected one.
- It **never asks for the permission**: as long as `.tasks` is not allowed (see "Permission"), nothing starts by
  itself and the person starts the task with a click, which asks.
- A flow cannot start by itself (`auto` is ignored there). Do not use `auto` for a task that changes something.

Above the output stands the date and time at which the shown run began (for a flow: its first step).

### Flows

A task with `steps` is a flow: it runs other tasks of the project, in the order of the list, with one click.

```json
{ "title": "Save", "group": "Git/Commit", "order": 0, "steps": ["git-add", "git-commit"] }
```

The ids are the names of the task folders. The flow has no `command`, `fields`, `env` or `okCodes` of its own; the steps keep
theirs. The flow panel shows the steps, each with its inputs and how it went the last time, so a commit message is
typed once, in the place where it belongs.

- A flow **stops** at the first step that ends with a code other than 0, is cancelled or can not start. The
  steps after it do not run, and the panel says where it stopped.
- Before the first step starts, everything that can be known is checked: every step exists and can run, every input
  is valid, the permission is there, and the condition `when` of the first step holds. If not, nothing starts.
- The condition `when` of each later step is looked at when its turn comes, not before. So `git init` can be
  followed by `git add`, although `git add` is locked while there is no `.git`. A step that is locked then stops the
  flow. A flow is locked when its own `when` is not met, or else when the first step is.
- The permission (`.tasks` unchanged) is checked again before each step.
- A flow has at most 20 steps, may not list itself, may not contain another flow, and may name a step only once. A flow
  that breaks these rules is shown as a problem (`steps` not valid).
- **Cancel** ends the running program and the steps that would follow. One flow or task runs at a time in a project.
- The output panel shows each step that has run like a shell would: the command, what it wrote, and how it ended.
  The list and the panel show how long ago a task ran.

### How the command runs

- The working folder is the folder of the project.
- The environment has `TASKFRAME_PROJECT`, `TASKFRAME_TASK` (the name of the folder of the task) and
  `TASKFRAME_TASK_DIR`, besides everything that TaskFrame has itself and the variables of `env` in `task.json`. A name
  in `env` has letters, digits and `_` and does not start with `TASKFRAME_`; a value has no control characters. A task
  with a wrong `env` is shown as a problem.
- The program ends with a code. 0 is success. A code in `okCodes` (a list of whole numbers from 1 to 255, at most 10,
  for example `"okCodes": [1]`) counts as success too, and is shown and passed on as 0, so a flow goes on after it.
  Any other code is a failure. A wrong `okCodes` is shown as a problem.
- Standard output and error come together into the window, as they come. Control codes of a terminal (colors,
  cursor moves) are removed, a carriage return writes over the line (progress bars), and the window keeps the
  last 5000 lines.
- The program reads nothing from the keyboard: it gets an empty input. A program that asks questions does not fit here.
- **Cancel** ends the program and everything it started.
- How each task and flow ended the last time (when, how long, the exit code) is kept in `~/.taskframe/runs.json`, so the window shows
  "ended 5 min ago" after the program was started anew too. The output is not kept.
- How often you started each task or flow is kept in `~/.taskframe/usage.json` (a count and the last time; for good, no
  output). The window lists the five tasks that you started most often under "Favorites", sorted by title (a flow counts once,
  not with its steps; a task with `auto` does not count). A project with five tasks or fewer has no tabs.
- One task runs at a time in a project; the buttons of the others wait. Projects are independent of each other.
- Text that is not UTF-8 is read as code page 850 on Windows (the console of cmd) and as Latin-1 elsewhere.
  A PowerShell script writes UTF-8 after `[Console]::OutputEncoding = [Text.Encoding]::UTF8`.

## Toolchains

A toolchain is a set of ready-made tasks and flows for one tool (Git, Go, ...). It is a template: it is copied into
`.tasks` of a project, and after that the tasks are ordinary tasks of the project that you can change. A toolchain
is a folder in the same format as `.tasks`:

```
git/
  toolchain.json
  tasks/
    git-status/task.json
    git-save/task.json
    ...
```

`toolchain.json`:

```json
{
  "name": { "de": "Git", "en": "Git" },
  "description": { "de": "…", "en": "…" },
  "version": 1,
  "groups": [
    { "name": "Git", "color": "#8250a8" },
    { "name": "Git/Settings", "collapsed": true }
  ]
}
```

`name.en` and `version` (1 or more) are required. `groups` are the groups that the tasks use; they are written to
`project.json` of the project when a task of that group is added (a group that the project lists already is not
touched). The tasks are read with the same rules as in a project; a flow may name only tasks of the same toolchain.

Some toolchains come with the program. Your own are in the folder `toolchains` in `~/.taskframe`, each in a folder of
its own. A name that a built-in toolchain has is not used again.

You need not write an own toolchain by hand: **Make from this project** in the toolchain dialog takes tasks of the
open project (and the tasks that their flows run), checks them like a project and writes the folder. Only `task.json`
is copied, so a task that needs other files in its folder (a script) is made without them, and the dialog says so.
**Change name** changes the name and the description of an own toolchain, **Delete** removes it; projects that got
tasks from it keep them. Built-in toolchains can not be changed or deleted.

Adding a toolchain follows these rules:

- A task that the project has already is never changed. Same content: nothing to do. Other content: it stays as
  it is (it is yours now); a flow of the toolchain then uses your task.
- A flow brings the tasks it needs along, unless the project has a task with that name.
- Everything is written below `.tasks` only, each file whole and with LF line ends. When the project does not
  load cleanly afterwards, everything that was written is taken back.
- A project that was allowed before stays allowed after TaskFrame wrote the tasks; a project that was not allowed
  is asked as before; a change made by someone else is asked again.

## Permission

A task runs programs, and a project folder can come from anywhere. So TaskFrame asks before the first run of the
tasks of a project, and again whenever something in `.tasks` changed (a new or changed file, also a script). The answer
is kept in `~/.taskframe/trusted.json` as a fingerprint of the folder `.tasks`.

The permission covers the files in `.tasks`, each one completely. A script there that calls another file in the
project (for example `scripts/build-windows.ps1`) is not checked beyond that.

Links are not followed: `.tasks` itself, a folder of a task, `task.json` and `project.json` must be plain folders and
files. A link there is shown as a problem (or, for `.tasks`, as a notice) and nothing is read through it; the fingerprint
covers the name and the target of the link, so a new link asks again. Otherwise the command of a task could change
without a question by changing the file that the link points at, outside of `.tasks`.

TaskFrame never keeps passwords or other secrets. A task that needs one uses a field with `"secret": true`
(see "Secrets"): the value goes to the program through the environment and is forgotten after the start.

## Not yet

More kinds of fields (yes/no, a list made by a command, a text with several lines), sounds at the end of a
task are planned. They will be new fields in `task.json`; the files of today stay valid.
