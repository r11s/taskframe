# Releasing

How a version of TaskFrame goes onto GitHub. The workflow `release` (`.github/workflows/release.yml`) builds the programs
for Windows and Linux on GitHub and puts them on the release. Building by hand is the way out if that fails.

## With GitHub

1. **Check.** All of these must pass: `go vet ./...`, `go test ./...`, `npm test`, `npm run test:browser`.
   In TaskFrame: the flow "Check everything + window" (`check-window`) runs them. The workflow `check` runs the first
   three and the tests of the window on every push as well; wait until it is green.
2. **Version.** Set the number in `cmd/taskframe/version.go` (`version`) and in `package.json`, then
   `npm install --package-lock-only` so that `package-lock.json` has it too. In `CHANGELOG.md` write the changes under a
   new heading `## <version> – …` with the date: the text under it becomes the text of the release.
3. **Commit** these four files and check that the working folder is clean (`git status`).
4. **Tag and push:** `git tag -a v0.2.1 -m "TaskFrame 0.2.1"` and `git push origin main v0.2.1`.
   The tag must be `v` and the version of `version.go`, else the workflow stops at once.
5. **Wait** for Actions → `release` (a few minutes). It builds Windows (`taskframe.exe`) and Linux (for GTK 4 and
   WebKitGTK 6.0, the Ubuntu 24.04 of GitHub), packs each with `LICENSE` and `README.md` into
   `taskframe-<version>-windows-amd64.zip` and `taskframe-<version>-linux-amd64.zip`, writes `SHA256SUMS.txt` and makes the
   release with these files and the text from `CHANGELOG.md`. A release that exists already keeps its text and gets the
   files.
6. **Try it once** the way a user would: download the zip from the release, compare its checksum
   (PowerShell `Get-FileHash -Algorithm SHA256 <file>`, Linux `sha256sum <file>`), unpack it in a new folder, start the
   program, open a project, run a task. The start view shows the version and the commit of the tag, without a `+`.

To put the files on a release that exists already (for example because its tag was set before the workflow was there):
Actions → release → Run workflow → enter the tag (for example `v0.2.1`). The tag must have `scripts/` as the workflow
uses them.

## By hand

Build on each system for itself (there is no cross-build); the Linux program needs a Linux machine with the packages
that `scripts/build-unix.sh` names.

- Windows: `.\scripts\build-windows.ps1` gives `taskframe.exe`.
- Linux: `./scripts/build-unix.sh` gives `taskframe`.
- Build from the tagged commit; a `+` behind the commit in the start view means that files were changed since.
- Pack each system into a zip with the program, `LICENSE` and `README.md`, named like above, write the checksums into
  `SHA256SUMS.txt`, and attach them on GitHub: Releases → Draft a new release (or Edit) → choose the tag → paste the
  text of the version from `CHANGELOG.md` → drop the files → Publish.

The programs are not signed. The notes say so: Windows may warn when `taskframe.exe` is started the first time.
