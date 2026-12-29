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
| `groups` | The order and the colors of the groups. A group that only a task names comes after these, with a color chosen from its name. |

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
| `command` | What to run: see below. |
| `when` | A condition that must hold for the task to be startable: see below. |
| `fields` | Inputs that the person fills in before the start: see below. |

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
| `default` | What the input holds at first. For a `choice` it must be one of the options (else the first). |
| `placeholder` | A hint in an empty text input. |
| `required` | `true`: a text input must not be empty. |
| `options` | For a `choice`: the list of words to choose from. Not empty, no doubles. |
| `pattern` | For a text input: a regular expression (Go syntax) that must match the **whole** value. |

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

### How the command runs

- The working folder is the folder of the project.
- The environment has `TASKFRAME_PROJECT`, `TASKFRAME_TASK` (the name of the folder of the task) and
  `TASKFRAME_TASK_DIR`, besides everything that TaskFrame has itself.
- Standard output and error come together into the window, as they come. Control codes of a terminal (colors,
  cursor moves) are removed, a carriage return writes over the line (progress bars), and the window keeps the
  last 5000 lines.
- The program reads nothing from the keyboard: it gets an empty input. A program that asks questions does not fit here.
- **Cancel** ends the program and everything it started.
- One task runs at a time in a project; the buttons of the others wait. Projects are independent of each other.
- Text that is not UTF-8 is read as code page 850 on Windows (the console of cmd) and as Latin-1 elsewhere.
  A PowerShell script writes UTF-8 after `[Console]::OutputEncoding = [Text.Encoding]::UTF8`.

## Permission

A task runs programs, and a project folder can come from anywhere. So TaskFrame asks before the first run of the
tasks of a project, and again whenever something in `.tasks` changed (a new or changed file, also a script). The answer
is kept in `~/.taskframe/trusted.json` as a fingerprint of the folder `.tasks`.

The permission covers the files in `.tasks`. A script there that calls another file in the project (for example
`build-windows.ps1`) is not checked beyond that.

TaskFrame never keeps passwords or other secrets. A task that needs one has to ask for it itself.

## Not yet

More kinds of fields (yes/no, a list made by a command, a text with several lines), sounds at the end of a
task and a list of steps for one task are planned. They will be new fields in `task.json`; the files of today stay valid.
