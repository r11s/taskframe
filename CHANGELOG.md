# Changelog

## Unreleased

**Safety**
- The permission to run the tasks of a project now covers every file in `.tasks` completely (only the first megabyte of each file counted before) and every link in it. Links in `.tasks` are no longer followed: a `task.json` that is a link shows a problem, and a `.tasks` that is a link is not read. Before, the command of a task could be changed by changing the file a link pointed at, without the question that a change in `.tasks` asks. Projects that were allowed before are asked once more, because the fingerprint is made in another way now.

## 0.2.1 – Release

TaskFrame runs the tasks of a project in a window of its own: build, test, commit, publish. No shell needed.

**Projects and tasks**
- One window for each project; the head shows the name of the project in its color. Recent projects are listed on the start view.
- A project keeps its tasks in a folder `.tasks`: one folder for each task with a `task.json` (a command, a title, a group). The format is in [docs/FORMAT.md](docs/FORMAT.md); the tasks can be checked into Git with the project.
- Groups with colors, also groups inside groups. The list shows "Favorites | All": the (at most five) tasks that were started most often come first.
- Output in the window, a status line (running, finished in 12 s, failed with code 2) and a button to cancel. How each task ended the last time is remembered, but never its output.
- Conditions (`when`), exit codes that count as ok, environment variables for a task.

**Inputs and flows**
- Tasks can ask for input before they start: text (with a pattern and a default that may use variables like `{date}` or `{branch}`) or a choice, also from a list that a command makes (the branches, for example).
- **Secrets:** a field with `"secret": true` is a password input. The value is never kept; the program reads it from an environment variable, never from the command line.
- Flows run several tasks one after the other with one click and stop at the first error.
- Tasks that only show something can start by themselves when they are selected (`auto`).

**Toolchains and the editor**
- Ready-made tasks and flows for Git and Go can be added to a project; you see what they run before you add them. Your own toolchains can be made from the tasks of a project.
- An editor for tasks, as a form or as JSON, with a check while you type.

**Safety**
- TaskFrame asks before the first run of the tasks of a project and again whenever `.tasks` changed.
- A command is never run by a shell: a value typed into a field is always one word of the command.
- No passwords are stored; task output is never written to the files that TaskFrame keeps in `~/.taskframe`.

**Platforms and languages**
- Windows and Linux (Ubuntu). The code is prepared for macOS, but it is not built or tested there yet.
- The window is in English and German.

**Requirements**
- Windows: the WebView2 runtime of Microsoft (part of Windows 11 and of current Windows 10).
- Linux: GTK 4 and WebKitGTK 6.0 (Ubuntu 24.04 or newer), or GTK 3 and WebKitGTK 4.1 for the GTK 3 build. A desktop
  installation usually has them.

**Known limits**
- The program is not signed. Windows may show a SmartScreen warning the first time you start `taskframe.exe`.
- TaskFrame does not look for a secret in the output of a program: a program that prints its password shows it.
