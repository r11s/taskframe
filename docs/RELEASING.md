# Releasing

How a version of TaskFrame goes onto GitHub. TaskFrame is built on each system for itself: there is no cross-build, so
the Linux program needs a Linux machine (Ubuntu 24.04 or newer, with the packages that `scripts/build-unix.sh` names).
If there is none, release the Windows program first and say in the notes that Linux follows.

1. **Check.** All of these must pass: `go vet ./...`, `go test ./...`, `npm test`, `npm run test:browser`.
   In TaskFrame: the flow "Check everything + window" (`check-window`) runs them; the flow "Check and build"
   (`release`) runs the first three and builds, but not the tests of the window.
2. **Version.** Set the number in `cmd/taskframe/version.go` (`version`) and in `package.json`, then
   `npm install --package-lock-only` so that `package-lock.json` has it too. In `CHANGELOG.md` write the changes under a
   new heading with the date.
3. **Commit** these four files. Check that the working folder is clean (`git status`), then tag the commit and push the
   branch and the tag: `git tag -a v0.2.1 -m "TaskFrame 0.2.1"` and `git push origin main v0.2.1`.
4. **Build from the tagged commit** on each system. The start view of the program shows the commit; a `+` behind it
   means that files were changed since, so build again from a clean folder.
   - Windows: `.\scripts\build-windows.ps1` gives `taskframe.exe`.
   - Linux: `./scripts/build-unix.sh` gives `taskframe`. It builds for GTK 4 on Ubuntu 24.04 and for GTK 3 on 22.04;
     say in the name or the notes which one it is.
5. **Pack.** One zip for each system with the program, `LICENSE` and `README.md`, named
   `taskframe-<version>-<system>.zip` (for example `taskframe-0.2.1-windows-amd64.zip`). Write the checksums of the
   zips into `SHA256SUMS.txt`: PowerShell `Get-FileHash -Algorithm SHA256 <file>`, Linux `sha256sum <file>`.
6. **GitHub.** Releases → Draft a new release → choose the tag → paste the text of the version from `CHANGELOG.md`
   → attach the zips and `SHA256SUMS.txt` → Publish.
7. **Try it once** the way a user would: download the zip from the release, unpack it in a new folder, start the
   program, open a project, run a task.

The program is not signed. The notes say so: Windows may warn when `taskframe.exe` is started the first time.
