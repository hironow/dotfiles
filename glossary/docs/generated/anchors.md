<!-- 生成物。`just generate` が `Glossary/*.lean` から作る。手で編集しない。 -->

# 実装との対応

各用語が実装のどこに当たるか。対応が切れると `just check` が落ちる。

## runner と disk の掃除

| 用語 | ID | ファイル | そこにあるべき文字列 |
|---|---|---|---|
| runner の置き場所 | `runnerInstall` | `scripts/runner_gc.sh` | `_each_runner_dir()` |
| runner の置き場所 | `runnerInstall` | `scripts/runner_gc_win.ps1` | `$runnerRoots = @(` |
| job | `job` | `scripts/runner_gc.sh` | `pgrep -x Runner.Worker` |
| job | `job` | `scripts/runner_gc_win.ps1` | `Get-Process -Name 'Runner.Worker'` |
| job | `job` | `tools/disk-gc/internal/cleanup/cleanup.go` | `IMAGENAME eq Runner.Worker.exe` |
| ほかの job | `foreignJob` | `scripts/runner_gc.sh` | `_foreign_worker()` |
| ほかの job | `foreignJob` | `scripts/runner_gc_win.ps1` | `function Test-ForeignWorker` |
| job の検査 | `jobCheck` | `tools/disk-gc/internal/cleanup/cleanup.go` | `type JobCheck int` |
| job の検査 | `jobCheck` | `tools/disk-gc/main.go` | `func (s *sweep) mayGoOn(before string) bool {` |
| 分からない | `unknownAnswer` | `tools/disk-gc/internal/cleanup/cleanup.go` | `cannot tell whether a runner job is executing` |
| 分からない | `unknownAnswer` | `scripts/runner_gc.sh` | `pgrep -x Runner.Worker 2>/dev/null` |
| 分からない | `unknownAnswer` | `scripts/runner_gc_win.ps1` | `Get-Process -Name 'Runner.Worker' -ErrorAction SilentlyContinue` |
| workspace | `workspace` | `scripts/runner_gc.sh` | `_runner_managed=" _actions _diag _PipelineMapping _temp _tool _update "` |
| workspace | `workspace` | `scripts/runner_gc_win.ps1` | `$RunnerManaged = @('_actions', '_diag', '_PipelineMapping', '_temp', '_tool', '_update')` |
| toolcache の版 | `toolVersion` | `scripts/runner_gc.sh` | `rm -rf "${_tool}${_v}"` |
| toolcache の版 | `toolVersion` | `scripts/runner_gc_win.ps1` | あってはならない: `_work\_tool` |
| 系列 | `toolSeries` | `scripts/runner_gc.sh` | `_tool_series()` |
| 系列 | `toolSeries` | `scripts/runner_gc.sh` | `RUNNER_GC_TOOLCACHE_KEEP:-5` |
| runner の古い版 | `supersededRunner` | `scripts/runner_gc.sh` | `-mmin +1440` |
| runner の古い版 | `supersededRunner` | `scripts/runner_gc_win.ps1` | `$staleCutoff = (Get-Date).AddHours(-24)` |
| 開発用の cache | `devCache` | `tools/disk-gc/internal/cleanup/cleanup.go` | `func (h Host) DevCaches() []string {` |
| 開発用の cache | `devCache` | `tools/disk-gc/internal/cleanup/cleanup.go` | `func GoCaches(out string)` |
| 診断の記録 | `diagLog` | `scripts/runner_gc.sh` | `RUNNER_GC_DIAG_DAYS:-7` |
| 診断の記録 | `diagLog` | `scripts/runner_gc_win.ps1` | `[int]$DiagRetentionDays = 7` |
| 使用の印 | `lastUsedMark` | `scripts/runner_gc.sh` | `_marker='.runner-gc-last-used'` |
| 使用の印 | `lastUsedMark` | `scripts/runner_gc_win.ps1` | `$Marker = '.runner-gc-last-used'` |
| 保存期間 | `retention` | `scripts/runner_gc.sh` | `RETENTION="${RUNNER_GC_RETENTION:-2h}"` |
| 保存期間 | `retention` | `scripts/runner_gc.sh` | `_retention_secs()` |
| 保存期間 | `retention` | `scripts/runner_gc.sh` | `*) printf '120' ;;` |
| 保存期間 | `retention` | `scripts/runner_gc_win.ps1` | `function Get-PodmanCutoff` |
| 保存期間 | `retention` | `scripts/runner_gc_win.ps1` | `return 2.0` |
| container | `container` | `scripts/runner_gc.sh` | `_podman_containers()` |
| container | `container` | `scripts/runner_gc_win.ps1` | `function Get-PodmanContainers` |
| image | `image` | `scripts/runner_gc.sh` | `_podman_image_eligible()` |
| image | `image` | `scripts/runner_gc_win.ps1` | `function Test-PodmanImageEligible` |
| 保護の tag | `keepTag` | `scripts/runner_gc.sh` | `RUNNER_GC_KEEP_TAG_PREFIX:-keep/` |
| 保護の tag | `keepTag` | `scripts/runner_gc_win.ps1` | `$env:RUNNER_GC_KEEP_TAG_PREFIX` |
| 掃除 | `sweep` | `scripts/runner_gc.sh` | `SKIP: another runner job is executing` |
| 掃除 | `sweep` | `scripts/runner_gc_win.ps1` | `SKIP: another runner job is executing` |
| 掃除 | `sweep` | `tools/disk-gc/internal/cleanup/cleanup.go` | `a runner job is executing` |
| job の終わりの掃除 | `jobEndSweep` | `scripts/install_runner_gc.sh` | `ACTIONS_RUNNER_HOOK_JOB_COMPLETED` |
| job の終わりの掃除 | `jobEndSweep` | `scripts/install_runner_gc_win.ps1` | `$hookKey = 'ACTIONS_RUNNER_HOOK_JOB_COMPLETED'` |
| 毎時の掃除 | `hourlySweep` | `scripts/install_runner_gc.sh` | `OnCalendar=hourly` |
| 毎時の掃除 | `hourlySweep` | `scripts/install_runner_gc_win.ps1` | `-RepetitionInterval (New-TimeSpan -Hours 1)` |
| 予行 | `dryRun` | `scripts/runner_gc.sh` | `[ "$DRY_RUN" != "1" ] || PODMAN_ONLY=1` |
| 予行 | `dryRun` | `scripts/runner_gc_win.ps1` | `[switch]$DryRun` |
| 強制 | `force` | `tools/disk-gc/main.go` | あってはならない: `ALLOW_BUSY` |
| 強制 | `force` | `scripts/runner_gc.sh` | `FORCE="${RUNNER_GC_FORCE:-0}"` |
| 強制 | `force` | `scripts/runner_gc_win.ps1` | `if (-not $Force -and (Test-ForeignWorker)) {` |
| 掃除の中断 | `sweepInterruption` | `scripts/install_runner_gc_win.ps1` | `-ExecutionTimeLimit (New-TimeSpan -Minutes 30)` |
| ごみ置き場 | `trash` | `tools/disk-gc/internal/folders/folders.go` | `const Trash = "_disk_gc_trash"` |
| ごみ置き場 | `trash` | `scripts/runner_gc.sh` | あってはならない: `_disk_gc_trash` |
| ごみ置き場 | `trash` | `scripts/runner_gc_win.ps1` | あってはならない: `_disk_gc_trash` |
| 掃除の鍵 | `sweepLock` | `tools/disk-gc/internal/folders/lock.go` | `func Lock(path string)` |
| 掃除の鍵 | `sweepLock` | `scripts/runner_gc.sh` | あってはならない: `flock` |
| 掃除の鍵 | `sweepLock` | `scripts/runner_gc_win.ps1` | あってはならない: `Mutex` |
| ごみ置き場への移動 | `retirement` | `tools/disk-gc/internal/folders/folders.go` | `func Retire(parent string, names []string)` |
| ごみ置き場への移動 | `retirement` | `tools/disk-gc/internal/folders/folders.go` | `func (r Retired) PutBack()` |

