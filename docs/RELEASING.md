# Releasing

How a version of TaskFrame goes onto GitHub. TaskFrame builds on each system for itself: there is no cross-build.

1. **Check.** Run the task "Check and build" (in TaskFrame: flow `release`), or by hand:
   `go vet ./...`, `go test ./...`, `npm test`, `npm run test:browser`.
2. **Version.** Set the number in `cmd/taskframe/version.go` (`version`) and in `package.json`. Write the changes under
   a new heading in `CHANGELOG.md` and put the date in it.
3. **Commit** the three files, then tag the commit: `git tag -a v0.1.0 -m "TaskFrame 0.1.0"` and
   `git push origin main --tags`.
4. **Build from the tagged commit** (the start view shows the commit; a `+` behind it means files were changed since):
   - Windows: `.\scripts\build-windows.ps1` gives `taskframe.exe`.
   - Linux: `./scripts/build-unix.sh` gives `taskframe`.
5. **Pack.** One zip for each system with the program, `LICENSE` and `README.md`, named
   `taskframe-<version>-<system>.zip` (for example `taskframe-0.1.0-windows-amd64.zip`). Write the checksums:
   PowerShell `Get-FileHash -Algorithm SHA256 <file>`, Linux `sha256sum <file>`.
6. **GitHub.** Releases → Draft a new release → choose the tag → paste the text of the version from `CHANGELOG.md`
   → attach the zips and the checksums → Publish.

The program is not signed. Say so in the notes: Windows may warn when `taskframe.exe` is started the first time.
