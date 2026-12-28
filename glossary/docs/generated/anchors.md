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
| job の検査 | `jobCheck` | `tools/disk-gc/internal/cleanup/cleanup.go` | `func (h Host) JobQuestion() []string {` |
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
| 時間の予算 | `timeBudget` | `tools/disk-gc/internal/runner/dispatch.go` | `const JobEndBudget = time.Minute` |
| 時間の予算 | `timeBudget` | `tools/disk-gc/internal/runner/dispatch.go` | `func (s Settings) OutOfTime(running time.Duration) bool {` |
| 時間の予算 | `timeBudget` | `tools/disk-gc/runner.go` | `func (s *runnerSweep) inTime() bool {` |
| 時間の予算 | `timeBudget` | `tools/disk-gc/podman.go` | `func (s *runnerSweep) ask(args ...string) (out, problem string, code int) {` |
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
| 書きかけ | `scrap` | `tools/doctor/internal/skills/placement.go` | `func Scrap(` |
| 移行 | `migration` | `tools/doctor/internal/plugins/declaration.go` | `type Migration struct` |
| 確認 | `confirmation` | `tools/doctor/internal/plugins/record.go` | `stillOn := slices.ContainsFunc(migration.Plugins` |
| 移行の記録 | `migrationRecord` | `tools/doctor/internal/plugins/record.go` | `func ParseRecord(` |

## Jev の起動と deploy

| 用語 | ID | ファイル | そこにあるべき文字列 |
|---|---|---|---|
| 起動 | `launch` | `tools/jev/launch.go` | `func (w World) runLaunch(` |
| 起動 | `launch` | `.zshrc` | `j-cc() {` |
| deploy | `deployment` | `tools/jev/pi.go` | `func (w World) installPi(` |
| proxy 無しの起動 | `directLaunch` | `tools/jev/headroom.go` | `launching without it` |
| proxy | `proxy` | `tools/jev/headroom.go` | `func (w World) proxyPort(` |
| 起動の鍵 | `launchLock` | `tools/jev/proxylock_unix.go` | `func (proxyHost) Lock(` |
| 起動の鍵 | `launchLock` | `tools/jev/proxylock_windows.go` | `func (proxyHost) Lock(` |
| 起動の鍵 | `launchLock` | `tools/jev/headroom.go` | `release, taken := w.Proxy.Lock(` |
| 記録 | `proxyRecord` | `tools/jev/internal/proxy/proxy.go` | `func WriteRecord(` |
| `/health` の答え | `healthAnswer` | `tools/jev/internal/proxy/proxy.go` | `func (h Health) IsHeadroom(` |
| 待ちの上限 | `readyDeadline` | `tools/jev/headroom.go` | `const readyWait = 60 * time.Second` |
| 見つけられない proxy | `lostProxy` | `tools/jev/internal/proxy/proxy.go` | `func (r Record) Fresh(` |
| 置き場所 | `destination` | `tools/jev/pi.go` | `destination := filepath.Join(agentDir, "extensions", name)` |
| 我々が置いたファイル | `placedByUs` | `tools/jev/internal/piagent/egm.go` | `ExtensionMarker = ` |
| いまの source と同じファイル | `currentFile` | `tools/jev/internal/piagent/piagent.go` | `func Current(` |
| 古い我々のコピー | `staleFile` | `tools/jev/internal/piagent/piagent.go` | `ExtensionStale ExtensionState = ` |
| 人のファイル | `userFile` | `tools/jev/pi.go` | `refusing to replace ` |
| 引き取り | `takeOver` | `tools/jev/internal/piagent/piagent.go` | `TakeOver Action = "take-over"` |
| 退役 | `retirement` | `tools/jev/pi.go` | `func (w World) retireExtensions(` |
| 鍵ファイル | `keyFile` | `tools/jev/internal/keyfile/source.go` | `func Files(` |
| 権限の判定 | `aclVerdict` | `tools/jev/internal/keyfile/keyfile.go` | `func WindowsPrivate(` |
| 鍵の受け渡し | `keyHandoff` | `tools/jev/internal/launch/launch.go` | `JEV_KEY_HANDOFF` |
| 鍵の受け渡し | `keyHandoff` | `config/pi/extensions/jev-sonnet-fallback.ts` | `JEV_KEY_HANDOFF` |
| 鍵の受け渡し | `keyHandoff` | `tools/jev/launch.go` | `func (w World) extensionReady() bool {` |
| effort の決め方 | `effortChoice` | `tools/jev/internal/effort/effort.go` | `func FromAnswers(` |

## hooks の切り替え

| 用語 | ID | ファイル | そこにあるべき文字列 |
|---|---|---|---|
| release | `release` | `tools/agent-hooks/internal/releasestore/switch.go` | `func isRelease(` |
| release | `release` | `scripts/agent_hook_wiring.py` | `def release_target(` |
| 固定の link | `stableLink` | `tools/agent-hooks/internal/binarypath/binarypath.go` | ``current/[a-z0-9-]+`` |
| 固定の link | `stableLink` | `scripts/agent_hook_wiring.py` | `def link(self, key: str) -> Path:` |
| 登録 | `registration` | `scripts/agent_hook_sync.py` | `registration: str = "settings.json"` |
| 登録 | `registration` | `scripts/sync_agents.py` | `registration="hooks.json"` |
| 登録 | `registration` | `tools/agent-hooks/internal/homeplan/order.go` | `func FileName(` |
| hook の組 | `hookGroup` | `scripts/sync_agents.py` | `def _is_managed_hook_block(` |
| hook の組 | `hookGroup` | `tools/agent-hooks/internal/registrationfile/registrationfile.go` | `type Group struct` |
| script の hook | `scriptHooks` | `scripts/sync_agents.py` | `marker = f"{agent.directory.as_posix()}/hooks/"` |
| script の hook | `scriptHooks` | `tools/agent-hooks/internal/hookown/hookown.go` | `func (h Home) runsScript(` |
| agent-hook の hook | `guards` | `scripts/sync_agents.py` | `def _runs_agent_hook_release(` |
| agent-hook の hook | `guards` | `scripts/agent_hook_codex_policy.py` | `GUARDS = ("files-guard", "secrets-guard", "command-guard")` |
| agent-hook の hook | `guards` | `tools/agent-hooks/internal/codexpolicy/codexpolicy.go` | `func Guards(` |
| 人の組 | `personsGroup` | `scripts/agent_hook_codex_policy.py` | `raise PlacementInvalid(f"user group {event}[{index}] moved or changed")` |
| 人の組 | `personsGroup` | `tools/agent-hooks/internal/codexpolicy/codexpolicy.go` | `func check(` |
| rtk 自身の組 | `retiredGroup` | `scripts/sync_agents.py` | `def _is_retired_hook_block(` |
| rtk 自身の組 | `retiredGroup` | `tools/agent-hooks/internal/hookown/hookown.go` | `func retired(` |
| つないだ home | `wired` | `scripts/sync_agents.py` | `def wired_from(settings: dict) -> bool:` |
| 信頼 | `trust` | `scripts/codex_hooks_trust.py` | `def problems(` |
| sync | `sync` | `scripts/agent_hook_policy.py` | `def _decision(` |
| sync | `sync` | `tools/agent-hooks/internal/homeplan/homeplan.go` | `func claudeAction(` |
| 取り付け | `install` | `scripts/agent_hook_policy.py` | `if operation == "install":` |
| 取り付け | `install` | `tools/agent-hooks/internal/homeplan/run.go` | `case "install":` |
| 取り外し | `uninstall` | `scripts/agent_hook_policy.py` | `if operation == "uninstall":` |
| 取り外し | `uninstall` | `tools/agent-hooks/internal/homeplan/run.go` | `case "uninstall":` |
| 外した印 | `uninstallMark` | `scripts/agent_hook_wiring.py` | `return self.state / "uninstalled" / _home_key(key)` |
| 外した印 | `uninstallMark` | `tools/agent-hooks/internal/switchjournal/journal.go` | `func (p Place) Mark(` |
| 据え置き | `keep` | `scripts/agent_hook_policy.py` | `return "keep", reason` |
| 据え置き | `keep` | `tools/agent-hooks/internal/homeplan/homeplan.go` | `Keep Action = "keep"` |
| 切り替え | `switch` | `scripts/agent_hook_wiring.py` | `def apply_change(` |
| 切り替え | `switch` | `tools/agent-hooks/internal/homeswitch/homeswitch.go` | `func (s Switcher) Run(` |
| 段 | `stage` | `scripts/agent_hook_wiring.py` | `"install": ("link", "file", "mark", "verify"),` |
| 段 | `stage` | `tools/agent-hooks/internal/switchjournal/journal.go` | `func forward(` |
| 切り替えの記録 | `journal` | `scripts/agent_hook_wiring.py` | `return self.state / f"switch-{_home_key(key)}.json"` |
| 切り替えの記録 | `journal` | `tools/agent-hooks/internal/switchjournal/journal.go` | `func (p Place) Journal(` |
| 復元 | `restore` | `scripts/agent_hook_wiring.py` | `def _restore_file(` |
| 復元 | `restore` | `tools/agent-hooks/internal/switchjournal/switch.go` | `func putBack(` |
| 決着 | `settlement` | `scripts/agent_hook_wiring.py` | `def recover(` |
| 決着 | `settlement` | `tools/agent-hooks/internal/homeswitch/homeswitch.go` | `func (s Switcher) Recover(` |
| 切り替えの鍵 | `switchLock` | `scripts/agent_hook_wiring.py` | `def switch_lock(` |
| 切り替えの鍵 | `switchLock` | `tools/agent-hooks/internal/releasestore/switchlock_windows.go` | `func takeSwitchLock(` |
| release の掃除 | `releaseCleanup` | `scripts/agent_hook_sync.py` | `def release_references(` |
| release の掃除 | `releaseCleanup` | `tools/agent-hooks/internal/releasecleanup/releasecleanup.go` | `func Unreferenced(` |
| 前の守り | `formerGuard` | `scripts/agent_hook_codex_policy.py` | `def with_older_guards(` |
| 前の守り | `formerGuard` | `tools/agent-hooks/internal/codexpolicy/codexpolicy.go` | `func WithOlderGuards(` |
| script の撤去 | `scriptRetirement` | `scripts/agent_hook_retirement_policy.py` | `def _next_step(` |
| 待つ process の一覧 | `awaitedProcesses` | `scripts/agent_hook_retirement_policy.py` | `class AwaitedProcesses:` |
| 待つ process の一覧 | `awaitedProcesses` | `scripts/agent_hook_wiring.py` | `return self.state / f"retirement-{_home_key(key)}.json"` |
| 撤去の関門 | `retirementGate` | `scripts/agent_hook_retirement_policy.py` | `def gate(` |

