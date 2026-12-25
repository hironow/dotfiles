<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 実装との対応

各用語が実装のどこに当たるか。対応が切れると `just check` が落ちる。

## runner と disk の掃除

| 用語 | ID | ファイル | そこにあるべき文字列 |
|---|---|---|---|
| runner の置き場所 | `runnerInstall` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) installs()` |
| runner の置き場所 | `runnerInstall` | `tools/disk-gc/internal/runner/places.go` | `func InstallsAt(goos, home string) []string {` |
| job | `job` | `tools/disk-gc/internal/runner/jobs.go` | `const worker = "Runner.Worker"` |
| job | `job` | `tools/disk-gc/internal/runner/jobs.go` | `func isWorker(name string) bool {` |
| job | `job` | `tools/disk-gc/internal/cleanup/cleanup.go` | `IMAGENAME eq Runner.Worker.exe` |
| ほかの job | `foreignJob` | `tools/disk-gc/internal/runner/jobs.go` | `if jobEnd {` |
| job の検査 | `jobCheck` | `tools/disk-gc/internal/cleanup/cleanup.go` | `type JobCheck int` |
| job の検査 | `jobCheck` | `tools/disk-gc/internal/runner/jobs.go` | `func Check(snapshot Snapshot, self int, jobEnd bool) cleanup.JobCheck {` |
| job の検査 | `jobCheck` | `tools/disk-gc/processes_windows.go` | `syscall.CreateToolhelp32Snapshot` |
| job の検査 | `jobCheck` | `tools/disk-gc/main.go` | `func (s *sweep) mayGoOn(before string) bool {` |
| job の検査 | `jobCheck` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) mayGoOn(stage string) bool {` |
| 分からない | `unknownAnswer` | `tools/disk-gc/internal/cleanup/cleanup.go` | `cannot tell whether a runner job is executing` |
| 分からない | `unknownAnswer` | `tools/disk-gc/internal/runner/jobs.go` | `return cleanup.Unknown` |
| 分からない | `unknownAnswer` | `tools/disk-gc/processes_windows.go` | `errors.Is(err, syscall.ERROR_NO_MORE_FILES)` |
| workspace | `workspace` | `tools/disk-gc/internal/runner/selection.go` | `"_actions", "_diag", "_PipelineMapping", "_temp", "_tool", "_update", cleanup.Trash:` |
| toolcache の version | `toolVersion` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) supersededTools(` |
| 系列 | `toolSeries` | `tools/disk-gc/internal/runner/selection.go` | `func series(version string) string {` |
| 系列 | `toolSeries` | `tools/disk-gc/internal/runner/settings.go` | `cmp.Or(env[varKeepSeries], "5")` |
| runner の古い version | `supersededRunner` | `tools/disk-gc/internal/runner/selection.go` | `changed.Before(now.Add(-24 * time.Hour))` |
| runner の古い version | `supersededRunner` | `tools/disk-gc/internal/runner/selection.go` | `strings.HasSuffix(e.Name, ".zip")` |
| 開発用の cache | `devCache` | `tools/disk-gc/internal/cleanup/cleanup.go` | `func (h Host) DevCaches() []string {` |
| 開発用の cache | `devCache` | `tools/disk-gc/internal/cleanup/cleanup.go` | `func GoCaches(out string)` |
| 診断の記録 | `diagLog` | `tools/disk-gc/internal/runner/settings.go` | `cmp.Or(env[varLogDays], "7")` |
| 一時ファイル | `scratchFile` | `tools/disk-gc/internal/runner/places.go` | `func Scratch(goos string) string {` |
| 一時ファイル | `scratchFile` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) scratch(` |
| 置き去りのプログラム | `renamedProgram` | `tools/disk-gc/internal/runner/places.go` | `func StaleBun(entries []Entry, now time.Time) []string {` |
| 置き去りのプログラム | `renamedProgram` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) bunLitter()` |
| 使用の印 | `lastUsedMark` | `tools/disk-gc/runner.go` | `const stamp = ".runner-gc-last-used"` |
| 保存期間 | `retention` | `tools/disk-gc/internal/runner/settings.go` | `cmp.Or(env[varRetention], defaultRetention)` |
| 保存期間 | `retention` | `tools/disk-gc/internal/runner/settings.go` | `func readRetention(` |
| container | `container` | `tools/disk-gc/internal/podman/podman.go` | `func (r Rules) Removable(` |
| image | `image` | `tools/disk-gc/internal/podman/podman.go` | `func (r Rules) MayRemoveImage(` |
| image | `image` | `tools/disk-gc/podman.go` | `func (s *runnerSweep) removeImage(id string, names []string) {` |
| image の name | `imageName` | `tools/disk-gc/internal/podman/podman.go` | `func AddedName(seen, carried []string) string {` |
| image の name | `imageName` | `tools/disk-gc/podman.go` | `s.Output(podmanLimit, "podman", "untag", id, name)` |
| 保護の tag | `keepTag` | `tools/disk-gc/internal/runner/settings.go` | `cmp.Or(env[varKeepTag], defaultKeepTag)` |
| 掃除 | `sweep` | `tools/disk-gc/runner.go` | `s.say("SKIP: %s", check.Reason())` |
| 掃除 | `sweep` | `tools/disk-gc/internal/cleanup/cleanup.go` | `a runner job is executing` |
| job の終わりの掃除 | `jobEndSweep` | `scripts/install_runner_gc.sh` | `ACTIONS_RUNNER_HOOK_JOB_COMPLETED` |
| job の終わりの掃除 | `jobEndSweep` | `tools/disk-gc/internal/runner/settings.go` | `slices.Contains(args, "--job-end")` |
| job の終わりの掃除 | `jobEndSweep` | `scripts/install_runner_gc_win.ps1` | `$hookKey = 'ACTIONS_RUNNER_HOOK_JOB_COMPLETED'` |
| 毎時の掃除 | `hourlySweep` | `scripts/install_runner_gc.sh` | `OnCalendar=hourly` |
| 毎時の掃除 | `hourlySweep` | `scripts/install_runner_gc_win.ps1` | `-RepetitionInterval (New-TimeSpan -Hours 1)` |
| dry run | `dryRun` | `tools/disk-gc/internal/runner/settings.go` | `env[varDryRun] == "1"` |
| dry run | `dryRun` | `tools/disk-gc/runner.go` | `DRY-RUN: %s: would remove %s` |
| 強制 | `force` | `tools/disk-gc/main.go` | あってはならない: `ALLOW_BUSY` |
| 強制 | `force` | `tools/disk-gc/internal/runner/dispatch.go` | `return s.Force || s.DryRun` |
| 強制 | `force` | `tools/disk-gc/internal/runner/settings.go` | `s.Install != "" && env[varAllowBusy] == "1"` |
| 掃除の中断 | `sweepInterruption` | `scripts/install_runner_gc_win.ps1` | `-ExecutionTimeLimit (New-TimeSpan -Minutes 30)` |
| ごみ置き場 | `trash` | `tools/disk-gc/internal/cleanup/cleanup.go` | `const Trash = "_disk_gc_trash"` |
| 掃除の鍵 | `sweepLock` | `tools/disk-gc/internal/folders/lock.go` | `func Lock(path string)` |
| 掃除の鍵 | `sweepLock` | `tools/disk-gc/internal/folders/lock_unix.go` | `func (t *Tree) Lock()` |
| 掃除の鍵 | `sweepLock` | `tools/disk-gc/internal/folders/lock_windows.go` | `func (t *Tree) Lock()` |
| ごみ置き場への移動 | `retirement` | `tools/disk-gc/steps.go` | `func (s steps) remove(` |
| ごみ置き場への移動 | `retirement` | `tools/disk-gc/internal/folders/folders.go` | `func (t *Tree) Retire(names []string)` |
| ごみ置き場への移動 | `retirement` | `tools/disk-gc/internal/folders/folders.go` | `func (r Retired) PutBack()` |

## agent home への書き込み

| 用語 | ID | ファイル | そこにあるべき文字列 |
|---|---|---|---|
| 宣言 | `declaration` | `tools/doctor/internal/skills/declaration.go` | `const Declaration = "dump/harness/skill-lock.json"` |
| store | `store` | `tools/doctor/internal/skills/store.go` | `= ".agents/skills"` |
| agent home | `agentHome` | `dump/harness/agent-homes.json` | `"folder": ".claude"` |
| consumer | `consumer` | `tools/doctor/internal/homes/homes.go` | `func WithSkills(` |
| 人の直し | `personsEdit` | `tools/doctor/internal/skills/placement.go` | `KeepPersons` |
| 印 | `mark` | `tools/doctor/port/folders.go` | `Fingerprint(path string) (string, error)` |
| 配置の記録 | `placementRecord` | `tools/doctor/internal/skills/placement.go` | `RecordFile = ".skills-lock-state.json"` |
| 自分の複製 | `ownCopy` | `tools/doctor/internal/skills/placement.go` | `ours := marked && found.Fingerprint == e.Fingerprint` |
| 強制 | `force` | `tools/doctor/internal/skills/placement.go` | `!same && !ours && !rules.Force` |
| 置き換え | `swap` | `tools/doctor/cmd/skills-lock/place.go` | `) swap(skill string, occupied bool) error` |
| 置き換えの名前 | `swapNames` | `tools/doctor/internal/skills/placement.go` | `func SwapNames(` |
| 残りもの | `leftover` | `tools/doctor/internal/skills/placement.go` | `) Unlisted(present []string)` |
| 次の印 | `nextMark` | `tools/doctor/internal/skills/placement.go` | `) Ready(next string) Entry` |
| 片付け | `recovery` | `tools/doctor/internal/skills/placement.go` | `) RepairOf(seen Leftovers) Repair` |
| 配置の鍵 | `placeLock` | `tools/doctor/internal/skills/placement.go` | `= ".skills-lock.lock"` |
| 配置の停止 | `placeInterruption` | `tools/doctor/cmd/skills-lock/place_test.go` | `func TestAPlaceStoppedAnywhereIsPutRightByTheNextRun(` |
| 移行 | `migration` | `scripts/claude_plugins.py` | `retired={mid: tuple(ids)` |
| 確認 | `confirmation` | `scripts/claude_plugins.py` | `def converged_migrations(` |
| 移行の記録 | `migrationRecord` | `scripts/claude_plugins.py` | `def read_state(` |

