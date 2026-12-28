# Self-hosted runner disk GC

This runbook covers disk reclamation for machines hosting self-hosted runners (native Windows and WSL) and pitfalls to avoid when modifying it (ADR 0035).
Read it before changing `tools/disk-gc`, `scripts/runner_gc*`, `just runner-gc*`, `just status`, `just disk-gc`, or `just wsl-compact`.

One program does the work: `disk-gc runner` (`tools/disk-gc`, Go). It sweeps the runner of Linux and WSL, and the one of native Windows.
On Windows a sweep of the whole machine sweeps the WSL distro first and then its own side, so the lines of the two do not mix.
The hook at the end of a job (`--job-end`) and a sweep held to one install (`RUNNER_GC_ROOT`) stay on the Windows side: waking the distro at every job would sweep it beside its own hourly timer, and the install of another machine is not ours to sweep.
`scripts/runner_gc_win.ps1` is only a launcher now: the runner's `.env` and the hourly task of installed machines point at that path, and the runner accepts a hook only if its path ends in `.sh`, `.ps1` or `.js`.
It passes `--job-end`, hands the settings over in the environment, and exits 0 even when the program is not built yet.
It also leaves `RUNNER_GC_LAUNCHED=1` in the environment and stops when it finds that mark already set: a build from before the launcher sweeps Windows by starting the launcher, so without the mark the two would start each other without end.
A machine that only pulls therefore deletes nothing on its Windows side until `just runner-gc-install` builds the program again.

## Why reclamation is needed

Container images, stopped containers, and build caches accumulate in the runner's WSL `ext4.vhdx`. Managed runtimes are limited to Podman 5 and newer (ADR 0067); existing Docker inventory is left untouched.
Left unchecked, C: fills up; with no free space, the vhdx cannot expand and WSL itself fails to boot (`I/O error @util.cpp` followed by systemd startup failure).
You cannot recover from that state on your own because WSL will not start to free space.

`just runner-gc-install` configures GC with `RUNNER_GC_RETENTION` (default 2 hours). Containers and images are judged by creation time, and workspaces by the usage stamp described below. Build and mount caches are not automatically reclaimed; the earlier cache-growth cap guarantee is not carried forward, so disk space monitoring remains necessary:

- **job-completed hook**: after every job, within a time budget (see "The time budget of the hook")
- **hourly timer**: every hour (runs as root)
- **journald cap**: bounds log growth (`RUNNER_GC_JOURNAL_MAX`, default `200M`)
- **linger for the runner's user**: `/run/user/<uid>` is there from boot on, which rootless Podman needs (see "Podman reclamation")
- **job `TMPDIR` on disk**: `/var/tmp/actions-runner-<user>` instead of the tmpfs `/tmp` (see "Job temporary files")
- **`dotfiles-wsl-autostart`** (Windows logon task): restarts the distro's systemd (runner and GC timers) after reboot; logs to `%TEMP%\wsl-autostart.log`

In the distro, the installer puts two files into `/usr/local/bin`: the program `disk-gc`, and the hook `runner-gc.sh`.
The timer runs `disk-gc runner`. The hook runs `disk-gc runner --job-end` and exits 0 whatever happens, because a hook that fails also fails the job.
Both use this installed copy, so run `just runner-gc-install` again after a change of `tools/disk-gc`.
`just runner-gc` runs the build of the checkout.

The two Windows tasks launch through `run-hidden.exe` so no window appears on the owner's desktop (see "Scheduled tasks running in interactive sessions" in [Windows hosts](windows-host.md), ADR 0081).

Check status with `just status`, which runs `disk-gc status` and only reads.
It shows the timers, tasks, services and hooks of both sides, says whether the runner accepts the hook and whether it refused one since the hook was last set, and then asks GitHub what it sees.
On Windows it reads Task Scheduler with `schtasks` and the services with `sc`, and takes only the numbers they carry: the words beside them are written in the language of the machine.
The distro answers for its own side: `disk-gc status --side` runs inside it and prints only that side, and `disk-gc status --identities` hands over its runners, so that the server is asked once per owner.

## The time budget of the hook

The runner counts the time of the hook as time of the job. A hook that deletes for minutes can push a job over its `timeout-minutes`.
So a sweep with `--job-end` starts deletions for 60 seconds only (issue #879). All stages share this one budget.

- After that it starts no further deletion, asks Podman nothing more, logs `out of time:` once, and ends with 0 as always.
- A deletion that has started is finished, never cut off. The hook can therefore take longer than 60 seconds, by its last deletion or by the one call of Podman that is running then (at most 5 minutes).
- What is left goes with the next hook or with the hourly timer.
- The timer, `just runner-gc` and a dry run have no budget.

## Hook registration

The runner validates hook paths and rejects anything without a `.sh`, `.ps1`, or `.js` extension with `ArgumentException: ... is not a valid path to a script`.
The value must be a path; command lines such as `powershell.exe -File <script>` fail the same check.
Rejections appear only in the job's own Worker log—not in journal or task history—so rely on `just status` to confirm acceptance.

## Detecting running jobs

`disk-gc runner` reads one list of all processes (`ps -e -o pid=,ppid=,comm=`) and looks for the name `Runner.Worker`.
It never looks at command lines: GC would find its own, think that a job is always running, and silently skip forever.
If the list fails, or lacks PID 1 or GC itself, it cannot tell, and it deletes nothing.

The hook is invoked from inside `Runner.Worker`, so it would always find the job that launched it.
With `--job-end`, which only the hook passes, GC therefore leaves out the workers among its own ancestors: the steps of that job are over.
Every other sweep counts all workers. So `just runner-gc` from a step of a job never deletes what that job uses.

On Windows the list comes from the system itself (`CreateToolhelp32Snapshot`), with the same rules: a list that is not whole, or that lacks the sweep itself, means "cannot tell", and nothing is deleted.

Every step deleting paths shared with runner jobs checks for running jobs right before deleting.
"Can be regenerated" does not mean "safe to delete while in use".
Because cargo compiles registry crates with rustc using their extracted directory as cwd, deleting `~/.cargo/registry/src` breaks an in-flight rustc build.
If detection cannot tell, `disk-gc` treats a job as running so a broken check never silently starts deleting.

A job can also start between the check and the end of the deletion.
So `disk-gc runner` deletes folders with the steps under "Development caches": lock, check, rename into `_disk_gc_trash`, check again, delete.
The lock is on the folder of the runner. There is one trash in that folder and one in `_work`; what an interrupted sweep left there goes with the next one.
Both operating systems take these steps.

## Podman reclamation

GC checks both the Podman CLI and target runtime separately and requires both to be version 5 or newer. If unavailable or version/info is unknown, it keeps Podman inventory and logs a diagnostic. It never falls back to Docker, guesses sockets, or initializes, starts, or updates machines. `version.Version` in `podman info --format json` is the target runtime version, not the CLI version. Local execution (`host.serviceIsRemote=false`) is also valid.

Rootful and rootless inventories differ by owner. The root timer runs root reclamation and then re-runs reclamation as the runner directory owner (`runuser`, `HOME`, `XDG_RUNTIME_DIR`). It clears inherited `CONTAINER_HOST` and `CONTAINER_CONNECTION` so that user's connection config applies. The rootless pass covers only Podman and does not repeat workspace or apt cleanup.

Rootless Podman needs `/run/user/<uid>`. Only a login session or a user manager that lingers makes it. After a restart of a WSL distro nobody logs in: the runner is a system service, and the keepalive of `dotfiles-wsl-autostart` opens no session.
So the installer runs `loginctl enable-linger` for the user of each runner, but not for root (ADR 0111). The enabled user services of that user then start at every boot.
When Podman itself fails, GC keeps everything and logs the exit code and what Podman complained about, such as `lstat /run/user/1000: no such file or directory`. `just doctor` in the distro reports the missing directory as `wsl-runtime-dir`.

### Deletion criteria

Retention accepts a non-negative decimal integer with `s`, `m`, `h`, or `d` (default seconds). Leading zeros are not treated as octal, so `08h` is valid. Explicit `0` still specifies zero retention. Bounds are checked before multiplication so overflow never shortens retention.

- `disk-gc runner` reads the value once, for every stage. If it cannot read it, or if it reaches back before 1970, the sweep deletes nothing, prints `nothing deleted:` with the reason, and exits 2 (0 from the hook).

Image IDs accept only a full 64-character lowercase hex string or the same prefixed with `sha256:`. Listing results, image inspections, and container image references are normalized to that form for comparison. Short IDs and unknown formats are never used for deletion. Container IDs are matched separately.

- Containers and images are listed separately. If listing fails, that cleanup phase aborts. If container reference info is incomplete, images are kept. One container that cannot be read keeps every container and every image.
- Only stopped containers created earlier than the retention window are removed without force via `podman rm <ID>`. If a container starts after the check, the runtime refuses removal. Volumes are never deleted.
- Images are checked for creation time, all `RepoTags`, and container references. Images whose info fails to fetch or parse are kept. Image info is re-read right before deletion.
- Creation time `Created` is read as the raw string written by Podman; a value in another shape is kept as unknown age. Both operating systems read it the same way now, so no PowerShell version decides it any more.
- If any alias matches `RUNNER_GC_KEEP_TAG_PREFIX` (default `keep/`), the entire image is kept. `keep/model:latest` and `localhost/keep/model:latest` match the same protection; arbitrary prefixes and registry-qualified names work.
- An image that carries more than one name goes as well (owner's decision, 2026-12-24). Podman refuses to remove such an image by ID, and `--force` would take the containers that use it along, so GC takes every name but the last away one by one with `podman untag <ID> <name>` and then removes the image with `podman rmi --no-prune <ID>`, which takes the last name along. No forced removal, and no cascading parent-image removal.
- The second look at the containers and at the names comes after the last job check and directly before the first change. A name that appeared between the two looks — a `keep/` name above all — keeps every name of that image, and nothing is removed.
- After the second look nobody looks again, and Podman itself is the guard: without `--force` it refuses an image that a container uses, and one that carries two names. That is why the last name stays on until the end. A name or a container that appears this late keeps the image, which then still has a name; the names that went before are in the log. The one exception is an image that had no name at all at the second look: a tag that appears after it does not save it.
- The log names every name that went before the image, so you can put one back with `podman tag <ID> <name>`, and the name that went with it. If Podman refuses half way, the image stays with the names that are left, and the next sweep finishes the work.
- A name that was pulled by digest (`ghcr.io/...@sha256:...`) is not in `RepoTags`, and Podman 5.7.0 refuses to take it away (`tag not known`), so GC leaves it to the final `rmi`. If Podman refuses there, the image stays and the log carries Podman's own reason.
- An image that is rejected because a container appeared is left alone.

Add protection tags with `podman tag <image> keep/<name>`. There is no atomic guarantee against a third party re-tagging after the final check. Non-forced removal rejecting new container references is a separate guarantee from tag races. Job detection is also a point-in-time observation, not a lock across all processes.

`system`, `builder`, and `buildx` prunes, bulk image prunes, and mount-cache cleanups are never called. In tested Podman 6.1.4, `image prune --all` or `--build-cache` deletes persistent caches regardless of image age, so they do not substitute for safe age-bounded reclamation.

### Scoped runs and verification

`RUNNER_GC_PODMAN_ONLY=1` runs only the Podman stage. `RUNNER_GC_DRY_RUN=1` prints what every stage would delete, and deletes nothing. It names an image with the names it carries (`would remove image <ID>, names ["one:1" "two:2"]`). It does not name an image whose only containers would be deleted in the same run, because they are still there. Every call of Podman ends after 5 minutes.
`RUNNER_GC_FORCE=1` lets the Podman stage, and no other, go on while a job runs.

`RUNNER_GC_DOCKER_ONLY=1` still means `RUNNER_GC_PODMAN_ONLY=1`; it does not select Docker. The switches of the old Windows script (`-SkipPodman`, `-PodmanTimeoutSec`, `-DiagRetentionDays`) are gone. The launcher takes `-Retention`, `-KeepTagPrefix`, `-RunnerRoot`, `-PodmanOnly`, `-DryRun` and `-Force`, hands them over as `RUNNER_GC_*`, and ignores anything else an older installation passes.

For the model, implementation mapping, and seed replay with fake I/O, see [Podman GC verification scope](../plan/podman-gc.md). Tests never connect to real engines or inventories.

## toolcache reclamation

Workflows pin series like `go-version: 1.25.x`, `node-version: 22.x`, and `python-version: 3.13`, and `setup-*` uses the latest patch in each series.
So keeping the newest N versions overall would delete patches needed by a matrix (one runner may keep three active Python series).
GC keeps the latest patch per `major.minor` series and caps the number of series with `RUNNER_GC_TOOLCACHE_KEEP` (default 5).

- Versions are ordered as `sort -V` orders them; lexicographic sorting puts `1.25.8` after `1.25.11` and deletes the newest version.
- Delete whole `<version>/` directories. Because `<version>/<arch>.complete` sits inside, partial deletion leaves a "cached yet missing its files" state.
- Because last-used time is unavailable, judge by series rather than timestamp (under `relatime`, traversing `_tool` updates atime and mtime is only install time).
- This step never runs while a job is executing, even with `RUNNER_GC_FORCE=1` (deleting an active toolcache breaks the job immediately).

## workspace reclamation

`_work/<repo>` checkouts grow larger than toolcache on both Windows and WSL, so both reclaim them.
Age is judged by the `.runner-gc-last-used` stamp updated by GC itself.
Directory mtime is not used because it misses nested rebuilds (Linux tracks only direct children, and Windows does not update parent `LastWriteTime` on nested file writes).

- A link in `_work` stays, and so does what it points to. The same holds for `_diag`.
- Runner-owned directories are excluded by explicit name list (matching a leading `_` would permanently keep a real repo named `_foo`).
- Checkouts pointed to by `RUNNER_WORKSPACE` and `GITHUB_WORKSPACE` are always kept (so a hook running between steps never deletes the active job's checkout).
- `RUNNER_GC_ROOT` targets a single install (so destructive paths can be tested against a synthetic root since busy runners rarely sit idle).
- Running while a job executes requires both `RUNNER_GC_ROOT` and `RUNNER_GC_ALLOW_BUSY=1` (`RUNNER_GC_FORCE` does not substitute). Setting root only declares which install to target, not that it is safe to touch: manual runs lack `RUNNER_WORKSPACE` and cannot tell which checkout a running job is writing to.

On native Windows three things defeat a plain delete: junctions (whose target belongs to somebody else), read-only files such as `.git/objects`, and paths over 260 characters (`node_modules` reaches them on its own).
The sweep works through an open folder (`os.Root`), which never follows a link out of the tree and needs no `\\?\` path.
A test with real files proves all three (`tools/disk-gc/sweep_windows_test.go`).
Windows also gets two stages of its own: `_work/_temp`, which only its runner uses for the temporary files of a job, and the programs that bun renamed aside in `%USERPROFILE%\.bun\bin` (`*.stale-*`, older than 24 hours).

## Runner self-update leftovers

`_work/_update`, old `bin.*` and `externals.*` directories and the installer archive (`.tar.gz` on Unix, `.zip` on Windows) are reclaimed on a separate 24-hour window (2 hours would catch an active self-update).
Old versions are deleted only when `bin` and `externals` resolve as symlinks.
In standard installs, `bin.*` is the runner itself and deleting it breaks the runner.

## Job temporary files

Ubuntu 26.04 mounts `/tmp` as tmpfs at half the RAM: 2.9 GB in a 6 GB WSL.
On 2026-12-23 job leftovers (`pytest-of-<user>`, leaked `mktemp -d` trees) filled it, so jobs failed to write.
Its pages went to swap, swap filled, and new `wsl.exe` sessions took 21 s or timed out with `Wsl/Service/WSAETIMEDOUT`.

So the installer gives each runner user a directory on disk and names it in the runner's `.env` as `TMPDIR`:

- `/etc/tmpfiles.d/actions-runner-tmp-<user>.conf` holds `D /var/tmp/actions-runner-<user> 0700 <user> <group> -`.
  The installer runs `systemd-tmpfiles --create` on that file only, which creates the directory and keeps its contents.
- The line has no age on purpose: nothing deletes under a running job.
  The contents are removed only at boot. `systemd-tmpfiles-setup` runs `--remove` before `sysinit.target`, and the runner service starts after it, so no job exists yet.
  This keeps the lifecycle of a tmpfs `/tmp`. Leftovers pile up until the next distro boot.
- Its own entry also keeps the directory out of the 30-day ageing of `/var/tmp` (systemd logs `a separate entry exists`).
- The path stays short: Unix socket paths are limited to 108 bytes, and the runner's `_work/_temp` would add 41 characters to every pytest path.
- The runner reads `.env` only at service start. Restart it while `pgrep -x Runner.Worker` prints nothing.

Jobs that write to `/tmp` by name, not through `TMPDIR`, still use the tmpfs.

## Reclaiming vhdx space back to C

Deleting files inside WSL does not increase free space on C:.
Because the vhdx still holds freed ext4 blocks on Windows, `fstrim` is what returns them.
If the vhdx is sparse, punching holes with `fstrim /` reclaims space online without administrator privileges.
GC runs `fstrim` at the end of root reclamation.

A vhdx is not always sparse. Moving it to another volume with `wsl --manage --move` can clear the sparse attribute (observed on 2026-11-17 when moving to D:).
On a non-sparse vhdx, `fstrim` returns nothing to the volume (example in memory `project_this_host_vhdx_non_sparse`).
Reclaiming space then requires administrator privileges and `wsl --shutdown` (stopping the runner), so `just wsl-compact` only measures and prints instructions.
It omits diskpart steps for sparse vhdx files; diskpart and Optimize-VHD reject sparse vhdx files with "must not be sparse".
`wsl --manage <distro> --compact` listed in `wsl --help` on this host's WSL (3.0.5) has not been verified here.
We do not enable `wsl --manage --set-sparse` automatically (ADR 0035). On WSL 3.0.5 it does not require `--allow-unsafe` and only warns that it is experimental.
Running `fstrim` on an already-sparse vhdx is separate and safe.

Slack space is measured using actual allocation (`du -B1`).
`stat -c %s` gives logical size (the high-water mark, which never shrinks), so "logical size - used space" double-counts space already returned.
`just wsl-compact` also shows sparse status.
It checks the file attribute directly (`fsutil sparse queryflag` text varies by locale, and even English "This file is NOT set as sparse" contains "sparse").

`just wsl-compact` also checks who can open the vhdx. The vhdx holds the whole distro, including runner credentials.
Only the current user, SYSTEM, Administrators, and WSL's own SIDs (`S-1-5-83-*`, `S-1-15-*`) are allowed.
Anything else triggers a WARN. `--move` inherits the destination volume's ACL, pulling in D:\ defaults such as `Authenticated Users:(M)`.
Fix the vhdx parent folder rather than the file (`icacls <folder> /inheritance:r /grant:r ...`; fixing only the file reverts on the next vhdx created).
After `wsl --manage --move`, check sparse status and ACLs with `just wsl-compact`.

PowerShell's `Get-Acl` fails to load when called from Git Bash because it inherits pwsh 7's `PSModulePath`.
When reading ACLs from a shell script, use .NET (`[IO.File]::GetAccessControl`) and reset `PSModulePath` to `$PSHOME\Modules`.

## Development caches

Besides containers, development caches grow large (`~/.cache/uv` alone reaches tens of GB).
`just disk-gc` also cleans the WSL runner user's HOME (skip with `DISK_GC_NO_WSL=1`).
Because this area is shared with interactive work, it is not on the hourly timer.

The tool is `tools/disk-gc` (Go). On Windows the recipes also build its Linux binary, and the WSL leg runs that one from the checkout.

These caches are also used by runner jobs on the same leg.
So `clean` takes these steps for each cache folder. The glossary (`glossary/`) proves why the order matters:

1. Take the sweep lock (`~/.cache/dotfiles-disk-gc.lock`) once per leg. If another clean holds it, print a `SKIP:` line and exit 0.
2. Check for a running job: `pgrep -ax Runner.Worker` on Linux and macOS (without `-a`, macOS leaves out the job that started the clean), `tasklist` for `Runner.Worker.exe` on Windows.
3. Rename the folder into `_disk_gc_trash` next to it.
4. Check again. If a job started in between, move the folder back whole.
5. Delete the trash. What an interrupted run left there goes with the next one.

What you see:

- If a job is running, it prints `SKIP: a runner job is executing` and exits 0 without deleting the rest.
- If detection fails, it prints `SKIP: cannot tell` and exits 2.
- One leg stopping does not stop the other leg.
- `just disk-report` displays `runner job: busy|idle|unknown` for each leg, letting you verify live detection without deleting anything.
- It also lists each `_disk_gc_trash` that an interrupted clean left, with its size. The next clean deletes it and prints `cleared:`.
- There is no switch that deletes despite a running job. Wait for the job, or stop the runner.
- A cache that is a symlink or a junction stays, and the report says `link`. The one exception is `GOCACHE`: if it is a link, the folders `00` to `ff` in its target go, as with `go clean -cache`.
- On Linux and macOS the sizes are what `du` counts. On Windows they are the sizes of the files: a file with two names counts twice.
- `mise prune` deletes by itself, so it gets the check but not the trash. A job that starts while it runs can still lose a file.

`~/.cache/huggingface` is excluded by default (include with `DISK_GC_HUGGINGFACE=1`; a single model is tens of GB and much heavier to re-download than wheels).

## Passing commands from Windows to WSL

The target distro is `RUNNER_GC_WSL_DISTRO`, default `Ubuntu`. `disk-gc` starts `wsl.exe` by itself and needs nothing else.
A shell script that calls `wsl.exe` from Git Bash sets `MSYS_NO_PATHCONV=1` and `MSYS2_ARG_CONV_EXCL='*'`.
Without them, Git Bash rewrites `/usr/local/bin/...`, `/mnt/c/...`, and even bare `/` into Windows paths before passing them to `wsl.exe`.
