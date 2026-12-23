import Glossary.Claim

/-!
# runner と disk の掃除

self-hosted の GitHub Actions runner がある機体で、たまったフォルダー、container、image を
消す仕事の言葉。`tools/disk-gc`(もとは `scripts/disk_gc.sh` と `scripts/runner_gc.sh`)と
`scripts/runner_gc_win.ps1` を読んで書いた。直した設計は `tools/disk-gc` に入っている。Windows の
runner の掃除には、まだ無い。
-/

namespace Glossary.DiskCleanup

inductive Term where
  | runnerInstall | job | foreignJob | jobCheck | unknownAnswer
  | target | workspace | toolVersion | toolSeries | supersededRunner | devCache | diagLog
  | folderUse | lastUsedMark | retention
  | container | image | keepTag
  | sweep | jobEndSweep | hourlySweep | dryRun | force
  | sweepInterruption | tornFolder
  | trash | sweepLock | retirement
  deriving DecidableEq, Repr

inductive Ctx where
  | runner | cleanup | podman
  deriving DecidableEq, Repr

open Term

def terms : List (Entry Term Ctx) := [
  -- runner と job
  { id := runnerInstall, label := "runner の置き場所", context := .runner,
    gloss := "GitHub Actions の runner を入れたフォルダー。`_work`、`_diag`、`bin` を持つ。1 台の機体に、Windows のものと WSL のものが 1 つずつ在りうる",
    anchors := ["tools/disk-gc/runner.go#func (s *runnerSweep) installs()",
                "scripts/runner_gc_win.ps1#$runnerRoots = @("] },
  { id := job, label := "job", context := .runner,
    gloss := "runner が 1 回に受け持つ仕事。動いている間は `Runner.Worker` という process が見える。いつ始まるかは GitHub が決め、掃除からは止められない",
    defDeps := [runnerInstall],
    anchors := ["tools/disk-gc/internal/runner/jobs.go#const worker = \"Runner.Worker\"",
                "scripts/runner_gc_win.ps1#Get-Process -Name 'Runner.Worker'",
                "tools/disk-gc/internal/cleanup/cleanup.go#IMAGENAME eq Runner.Worker.exe"] },
  { id := foreignJob, label := "ほかの job", context := .runner,
    gloss := "掃除を起こした job ではない、動いている job。掃除の process の先祖に、その `Runner.Worker` がいない",
    defDeps := [job],
    anchors := ["tools/disk-gc/internal/runner/jobs.go#if jobEnd {",
                "scripts/runner_gc_win.ps1#function Test-ForeignWorker"] },
  { id := jobCheck, label := "job の検査", context := .runner,
    gloss := "いま job が動いているかを、process の一覧で 1 回調べること。答えは「いる」「いない」「分からない」の 3 つ。調べた時点の観察で、鍵ではない。`disk-gc` は、掃除を起こした job も数える。数えずに済ませるのは、job の終わりの掃除が、自分を起こした job を除くときだけである。`runner_gc_win.ps1` は、誰が起こしても、ほかの job だけを数える",
    defDeps := [job, foreignJob],
    anchors := ["tools/disk-gc/internal/cleanup/cleanup.go#type JobCheck int",
                "tools/disk-gc/internal/runner/jobs.go#func Check(list string, code, self int, jobEnd bool) cleanup.JobCheck {",
                "tools/disk-gc/main.go#func (s *sweep) mayGoOn(before string) bool {",
                "tools/disk-gc/runner.go#func (s *runnerSweep) mayGoOn(stage string) bool {"] },
  { id := unknownAnswer, label := "分からない", context := .runner,
    gloss := "process の一覧が取れず、job がいるとも、いないとも言えない答え。`disk-gc` は区別して止まる。`runner_gc_win.ps1` は、失敗を捨てて「いない」と読む",
    defDeps := [jobCheck],
    anchors := ["tools/disk-gc/internal/cleanup/cleanup.go#cannot tell whether a runner job is executing",
                "tools/disk-gc/internal/runner/jobs.go#return cleanup.Unknown",
                "scripts/runner_gc_win.ps1#Get-Process -Name 'Runner.Worker' -ErrorAction SilentlyContinue"] },

  -- 掃除の対象
  { id := target, label := "掃除の対象", role := some .resource, context := .cleanup,
    gloss := "消してよいかを判断する単位。フォルダー 1 つ、container 1 つ、image 1 つなど。job が使っている間に消してはいけない" },
  { id := workspace, label := "workspace", context := .cleanup,
    gloss := "repo 1 つの checkout と、build がその中に書いたもの。runner の `_work/<repo>`。runner 自身のフォルダー(`_actions`、`_diag`、`_PipelineMapping`、`_temp`、`_tool`、`_update`)は含まない",
    defDeps := [runnerInstall, job, target],
    anchors := ["tools/disk-gc/internal/runner/selection.go#\"_actions\", \"_diag\", \"_PipelineMapping\", \"_temp\", \"_tool\", \"_update\", cleanup.Trash:",
                "scripts/runner_gc_win.ps1#$RunnerManaged = @('_actions', '_diag', '_PipelineMapping', '_temp', '_tool', '_update')"] },
  { id := toolVersion, label := "toolcache の版", context := .cleanup,
    gloss := "`setup-*` が入れた道具の版 1 つ。`_work/_tool/<道具>/<版>/`。中に `<arch>.complete` があると、runner は「入っている」と読む。Windows の掃除は、これを消さない",
    defDeps := [runnerInstall, target],
    anchors := ["tools/disk-gc/runner.go#func (s *runnerSweep) supersededTools(",
                "!scripts/runner_gc_win.ps1#_work\\_tool"] },
  { id := toolSeries, label := "系列", context := .cleanup,
    gloss := "toolcache の版の、major と minor までが同じ集まり。`1.25.8` と `1.25.11` は、同じ `1.25` の系列である。新しい順に 5 つの系列を残し、それぞれの中でいちばん新しい版だけを残す(`RUNNER_GC_TOOLCACHE_KEEP`)",
    defDeps := [toolVersion],
    anchors := ["tools/disk-gc/internal/runner/selection.go#func series(version string) string {",
                "tools/disk-gc/internal/runner/settings.go#cmp.Or(env[varKeepSeries], \"5\")"] },
  { id := supersededRunner, label := "runner の古い版", context := .cleanup,
    gloss := "runner の自動更新が残した `bin.<版>`、`externals.<版>`、installer の書庫、`_work/_update`。24 時間より古いものだけを消す。`bin` と `externals` が link でない置き方では、`bin.<版>` と `externals.<版>` は、いま動いている runner そのものなので消さない。その置き方のとき、Linux は残りの 2 つも消さない。Windows は、installer の書庫と `_work/_update` を消す",
    defDeps := [runnerInstall, target],
    anchors := ["tools/disk-gc/internal/runner/selection.go#changed.Before(now.Add(-24 * time.Hour))",
                "scripts/runner_gc_win.ps1#$staleCutoff = (Get-Date).AddHours(-24)"] },
  { id := devCache, label := "開発用の cache", context := .cleanup,
    gloss := "uv、bun、cargo、Go などが、もう一度取りに行けるものを置く場所。人の作業と job が同じものを使う。人が `just disk-gc` を動かしたときだけ消す",
    defDeps := [target],
    anchors := ["tools/disk-gc/internal/cleanup/cleanup.go#func (h Host) DevCaches() []string {",
                "tools/disk-gc/internal/cleanup/cleanup.go#func GoCaches(out string)"] },
  { id := diagLog, label := "診断の記録", context := .cleanup,
    gloss := "runner が `_diag` に書く記録。job の失敗を後から調べる、ただ 1 つの手がかりなので、7 日は残す",
    defDeps := [runnerInstall, target],
    anchors := ["tools/disk-gc/internal/runner/settings.go#cmp.Or(env[varLogDays], \"7\")",
                "scripts/runner_gc_win.ps1#[int]$DiagRetentionDays = 7"] },
  { id := folderUse, label := "job の使用", role := some .hold, context := .cleanup,
    gloss := "job が、掃除の対象を開いてから job が終わるまでの間。どの対象を使っているかを書き残す仕組みは、コードには無い。掃除に分かるのは、job がいるかどうかだけである",
    defDeps := [job, target] },
  { id := lastUsedMark, label := "使用の印", context := .cleanup,
    gloss := "workspace の中の `.runner-gc-last-used`。job の終わりに付くので、job の最中には付かない。印が無ければ、フォルダーの更新時刻で代える",
    defDeps := [workspace, job],
    anchors := ["tools/disk-gc/runner.go#const stamp = \".runner-gc-last-used\"",
                "scripts/runner_gc_win.ps1#$Marker = '.runner-gc-last-used'"] },
  { id := retention, label := "保存期間", context := .cleanup,
    gloss := "この時間より新しい対象は消さない。`RUNNER_GC_RETENTION`、既定は 2 時間。workspace は使用の印から、container と image は作られた時刻から数える。`disk-gc` は 1 回だけ読み、読めない値なら何も消さない。`runner_gc_win.ps1` は 2 か所で読み、読み方が違う",
    defDeps := [target, lastUsedMark],
    anchors := ["tools/disk-gc/internal/runner/settings.go#cmp.Or(env[varRetention], defaultRetention)",
                "tools/disk-gc/internal/runner/settings.go#func readRetention(",
                "scripts/runner_gc_win.ps1#function Get-PodmanCutoff",
                "scripts/runner_gc_win.ps1#return 2.0"] },

  -- Podman
  { id := container, label := "container", context := .podman,
    gloss := "Podman の container。止まっていて、保存期間より前に作られたものだけを、強制せずに消す。検査の後で動き出したものは、Podman が断る",
    defDeps := [target, retention],
    anchors := ["tools/disk-gc/internal/podman/podman.go#func (r Rules) Removable(",
                "scripts/runner_gc_win.ps1#function Get-PodmanContainers"] },
  { id := image, label := "image", context := .podman,
    gloss := "Podman の image。保存期間より前に作られ、どの container も使わず、保護の tag が無いものだけを、ID を 1 つずつ指して消す。情報を 1 つでも読めなければ残す",
    defDeps := [target, retention, container],
    anchors := ["tools/disk-gc/internal/podman/podman.go#func (r Rules) MayRemoveImage(",
                "scripts/runner_gc_win.ps1#function Test-PodmanImageEligible"] },
  { id := keepTag, label := "保護の tag", context := .podman,
    gloss := "`keep/` で始まる tag。1 つでも付いていれば、image を残す(`RUNNER_GC_KEEP_TAG_PREFIX`)",
    defDeps := [image],
    anchors := ["tools/disk-gc/internal/runner/settings.go#cmp.Or(env[varKeepTag], defaultKeepTag)",
                "scripts/runner_gc_win.ps1#$env:RUNNER_GC_KEEP_TAG_PREFIX"] },

  -- 掃除
  { id := sweep, label := "掃除", context := .cleanup,
    gloss := "対象を一覧にし、残すか消すかを決め、消す 1 回の動き。job がいれば、何も消さずに終わる",
    defDeps := [target, jobCheck],
    anchors := ["tools/disk-gc/runner.go#s.say(\"SKIP: %s\", check.Reason())",
                "scripts/runner_gc_win.ps1#SKIP: another runner job is executing",
                "tools/disk-gc/internal/cleanup/cleanup.go#a runner job is executing"] },
  { id := jobEndSweep, label := "job の終わりの掃除", context := .cleanup,
    gloss := "job が終わるたびに、runner の hook が起こす掃除。`Runner.Worker` の中から呼ばれるので、その job を数えない。0 以外で終わると、job の失敗になる。だから Linux の hook は、掃除が失敗しても 0 で終わる",
    defDeps := [sweep, job, foreignJob],
    anchors := ["scripts/install_runner_gc.sh#ACTIONS_RUNNER_HOOK_JOB_COMPLETED",
                "tools/disk-gc/internal/runner/settings.go#slices.Contains(args, \"--job-end\")",
                "scripts/install_runner_gc_win.ps1#$hookKey = 'ACTIONS_RUNNER_HOOK_JOB_COMPLETED'"] },
  { id := hourlySweep, label := "毎時の掃除", context := .cleanup,
    gloss := "job が来ない間にもたまる分を、1 時間に 1 回消す掃除。Linux は systemd の timer、Windows は task が起こす",
    defDeps := [sweep],
    anchors := ["scripts/install_runner_gc.sh#OnCalendar=hourly",
                "scripts/install_runner_gc_win.ps1#-RepetitionInterval (New-TimeSpan -Hours 1)"] },
  { id := dryRun, label := "予行", context := .cleanup,
    gloss := "消すはずのものを出すだけで、何も消さない掃除",
    defDeps := [sweep],
    anchors := ["tools/disk-gc/internal/runner/settings.go#env[varDryRun] == \"1\"",
                "scripts/runner_gc_win.ps1#[switch]$DryRun"] },
  { id := force, label := "強制", context := .cleanup,
    gloss := "job がいても掃除を進める指定。Linux では、Podman の段だけに効く。Windows では、workspace の前の検査も飛ばす。直した設計には無い。`disk-gc caches` も持たない。Linux では別に、置き場所を 1 つ指した人が、その workspace の段の検査だけを飛ばせる(`RUNNER_GC_ALLOW_BUSY`)",
    defDeps := [sweep, jobCheck],
    anchors := ["!tools/disk-gc/main.go#ALLOW_BUSY",
                "tools/disk-gc/internal/runner/dispatch.go#return s.Force || s.DryRun",
                "tools/disk-gc/internal/runner/settings.go#s.Install != \"\" && env[varAllowBusy] == \"1\"",
                "scripts/runner_gc_win.ps1#if (-not $Force -and (Test-ForeignWorker)) {"] },
  { id := sweepInterruption, label := "掃除の中断", role := some .stop, context := .cleanup,
    gloss := "掃除が、フォルダーを消している途中で止まること。task の 30 分の上限、再起動、`wsl --shutdown` で起きる。job は、その後も始まる",
    defDeps := [sweep],
    anchors := ["scripts/install_runner_gc_win.ps1#-ExecutionTimeLimit (New-TimeSpan -Minutes 30)"] },
  { id := tornFolder, label := "消しかけのフォルダー", context := .cleanup,
    gloss := "中身の一部だけが消えたフォルダー。toolcache の版では、中身が欠けたまま `<arch>.complete` だけが残りうる。コードには、これを見分ける仕組みが無い",
    defDeps := [target, sweep] },

  -- 直した設計
  { id := trash, label := "ごみ置き場", context := .cleanup,
    gloss := "消すと決めたフォルダーを、消し終わるまで置く場所。元と同じ disk に置く。job は、この中を見ない。`disk-gc` が使う。Windows の runner の掃除には、まだ無い",
    defDeps := [target, sweep],
    anchors := ["tools/disk-gc/internal/cleanup/cleanup.go#const Trash = \"_disk_gc_trash\"",
                "!scripts/runner_gc_win.ps1#_disk_gc_trash"] },
  { id := sweepLock, label := "掃除の鍵", context := .cleanup,
    gloss := "同じごみ置き場を使う掃除を、同時に 1 つに限るもの。job の検査より先に取り、掃除の process が終わるか落ちると、OS が外す。取れなかった掃除は、そのごみ置き場を使うものを、何も消さずに終わる。`disk-gc` が使う。Windows の runner の掃除には、まだ無い",
    defDeps := [sweep, trash],
    anchors := ["tools/disk-gc/internal/folders/lock.go#func Lock(path string)",
                "tools/disk-gc/internal/folders/lock_unix.go#func (t *Tree) Lock()",
                "!scripts/runner_gc_win.ps1#Mutex"] },
  { id := retirement, label := "ごみ置き場への移動", context := .cleanup,
    gloss := "フォルダーを rename でごみ置き場へ移し、job の検査をもう一度してから消すこと。job がいるか、分からなければ、元の場所へ戻す。job がもう同じ場所に作り直していれば、戻さずに置いておく。`disk-gc` が使う。ただし、`mise prune` は自分で消すので、通らない。Windows の runner の掃除には、まだ無い",
    defDeps := [trash, jobCheck, unknownAnswer, folderUse],
    anchors := ["tools/disk-gc/steps.go#func (s steps) remove(",
                "tools/disk-gc/internal/folders/folders.go#func (t *Tree) Retire(names []string)",
                "tools/disk-gc/internal/folders/folders.go#func (r Retired) PutBack()"] }
]

theorem terms_wellFormed : WellFormed terms := check_sound _ (by decide)

/-! ## 保存期間の読み方

コードから手で写した 2 つの読み方を比べる。写したのは、0 で始まらない 10 進の整数と、1 文字の
単位だけである。小数、0 で始まる数、読めない文字は含めていない。1970 年より前になる長さも
含めていない。Windows の workspace の段はそのまま読み、残りの段はそれを断る。 -/

inductive TimeUnit where
  | s | m | h | d
  deriving DecidableEq, Repr

/-- 設定に書かれた保存期間。 -/
structure Written where
  count : Nat
  unit : Option TimeUnit
  deriving DecidableEq, Repr

def unitSeconds : TimeUnit → Nat
  | .s => 1
  | .m => 60
  | .h => 3600
  | .d => 86400

/-- Linux の掃除と、Windows の Podman の段が読む秒数(`readRetention`、`Get-PodmanCutoff`)。
単位が無ければ秒とみなす。 -/
def commonReading : Written → Nat
  | ⟨n, some u⟩ => n * unitSeconds u
  | ⟨n, none⟩ => n

/-- Windows の workspace の段が読む秒数(`ConvertTo-Hours`)。単位が無ければ 2 時間とみなす。 -/
def windowsWorkspaceReading : Written → Nat
  | ⟨n, some u⟩ => n * unitSeconds u
  | ⟨_, none⟩ => 2 * 3600

/-- 2 つの読み方が、同じ秒数になる。 -/
def SameReading (w : Written) : Prop := commonReading w = windowsWorkspaceReading w

/-- 単位の無い `90` は、Windows の workspace の段では 2 時間、残りの段では 90 秒になる。 -/
theorem readings_differ : ¬ ∀ w, SameReading w := by
  intro h
  have h90 : commonReading ⟨90, none⟩ = windowsWorkspaceReading ⟨90, none⟩ := h _
  exact absurd h90 (by decide)

theorem readings_agree (n : Nat) (u : TimeUnit) : SameReading ⟨n, some u⟩ := rfl

/-! ## 主張 -/

def removal (main invariant : String) : QuintRef :=
  { file := "Spec/folder_removal.qnt", main, invariant }

def imageRemoval (main invariant : String) : QuintRef :=
  { file := "Spec/podman_image.qnt", main, invariant }

def claims : List (Claim Term) := [
  { about := [sweep, target, job],
    statement := "用語集に、ID の重なり、無い語への参照、循環する定義は無い",
    verdict := .proved,
    evidence := .lean "Glossary.DiskCleanup.terms_wellFormed" (WellFormed terms) terms_wellFormed },

  -- 保存期間
  { about := [retention],
    statement := "いまのコードで、同じ保存期間の値は、どの段でも同じ長さに読まれる(コードから写した読み方で比べた)",
    verdict := .counterexample,
    evidence := .leanRefutes "Glossary.DiskCleanup.readings_differ" (∀ w, SameReading w) readings_differ },
  { about := [retention],
    statement := "いまのコードで、単位を付けた整数(0 で始まらないもの)なら、1970 年より前にならない長さでは、どの段でも同じ長さに読まれる(コードから写した読み方で比べた)",
    verdict := .proved,
    evidence := .lean "Glossary.DiskCleanup.readings_agree"
      (∀ n u, SameReading ⟨n, some u⟩) readings_agree },

  -- いまの Windows の runner の掃除: その場で消す
  { about := [sweep, jobCheck, folderUse],
    statement := "いまの Windows の runner の掃除(検査してから、その場で消す)では、job が使っているフォルダーの中身は消されない",
    verdict := .counterexample, evidence := .violated (removal "in_place" "contentKept") },
  { about := [sweep, tornFolder, folderUse],
    statement := "いまの Windows の runner の掃除では、job は、消しかけのフォルダーを開かない",
    verdict := .counterexample, evidence := .violated (removal "in_place" "neverOpensTorn") },
  { about := [sweepInterruption, tornFolder],
    statement := "いまの Windows の runner の掃除では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない",
    verdict := .counterexample, evidence := .violated (removal "in_place" "restIsWhole") },

  -- 直した設計: 同時に動く掃除を 1 つに限り、ごみ置き場へ移してから消す
  { about := [retirement, sweepLock, trash, jobCheck, folderUse, sweepInterruption],
    statement := "直した設計(同時に動く掃除を 1 つに限り、ごみ置き場へ移し、調べ直してから消す)では、掃除がいつ中断しても、job が使っているフォルダーの中身は消されない",
    verdict := .proved, evidence := .holds (removal "retired" "contentKept") },
  { about := [retirement, trash, tornFolder, folderUse],
    statement := "直した設計では、job は、消しかけのフォルダーを開かない",
    verdict := .proved, evidence := .holds (removal "retired" "neverOpensTorn") },
  { about := [retirement, trash, tornFolder, sweepInterruption],
    statement := "直した設計では、掃除が中断しても、元の場所に消しかけのフォルダーは残らない",
    verdict := .proved, evidence := .holds (removal "retired" "restIsWhole") },
  { about := [retirement, jobEndSweep, foreignJob, folderUse],
    statement := "直した設計では、job の終わりの掃除が、すべての step を終えたその job を数えなくても、ほかの job が使っているフォルダーの中身は消されない",
    verdict := .proved, evidence := .holds (removal "retired_at_job_end" "contentKept") },
  { about := [retirement, jobEndSweep, tornFolder, sweepInterruption],
    statement := "直した設計では、job の終わりの掃除が中断しても、job は、消しかけのフォルダーを開かない",
    verdict := .proved, evidence := .holds (removal "retired_at_job_end" "neverOpensTorn") },
  { about := [retirement, jobEndSweep, tornFolder, sweepInterruption],
    statement := "直した設計では、job の終わりの掃除が中断しても、元の場所に消しかけのフォルダーは残らない",
    verdict := .proved, evidence := .holds (removal "retired_at_job_end" "restIsWhole") },

  -- 直した設計から、条件を 1 つずつ外す
  { about := [retirement, sweepLock, folderUse],
    statement := "直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、job が使っているフォルダーの中身は消されない",
    verdict := .counterexample, evidence := .violated (removal "retired_without_lock" "contentKept") },
  { about := [retirement, sweepLock, tornFolder, folderUse],
    statement := "直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、job は、消しかけのフォルダーを開かない",
    verdict := .counterexample, evidence := .violated (removal "retired_without_lock" "neverOpensTorn") },
  { about := [retirement, sweepLock, tornFolder],
    statement := "直した設計で、同じごみ置き場を使う掃除が 2 つ同時に動いても、元の場所に消しかけのフォルダーは残らない",
    verdict := .counterexample, evidence := .violated (removal "retired_without_lock" "restIsWhole") },
  { about := [retirement, unknownAnswer],
    statement := "直した設計で、「分からない」を「いない」と読んでも、job が使っているフォルダーの中身は消されない",
    verdict := .counterexample, evidence := .violated (removal "retired_unknown_is_idle" "contentKept") },
  { about := [retirement, foreignJob, devCache],
    statement := "直した設計で、job の途中の step が起こした掃除がその job を数えなくても、job が使っているフォルダーの中身は消されない",
    verdict := .counterexample, evidence := .violated (removal "retired_caller_ignored" "contentKept") },

  -- 直した設計にも残る隙間
  { about := [retirement, folderUse],
    statement := "直した設計では、job が使っているフォルダーは、いつも元の場所に在る",
    verdict := .counterexample, evidence := .violated (removal "retired" "pathKept") },
  { about := [retirement, folderUse, sweepInterruption],
    statement := "直した設計では、掃除が終わるか中断した後には、job が使っているフォルダーは元の場所に在る",
    verdict := .counterexample, evidence := .violated (removal "retired" "pathBackAfterSweep") },

  -- Podman の image を 1 つ消す手順。Linux と Windows で同じ順に進む
  { about := [image, container],
    statement := "いまの手順(image を見る、container を全部見る、job を調べる、image をもう一度見る、強制せずに消す)では、container が使っている image は消えない",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "usedStays") },
  { about := [image, retention],
    statement := "いまの手順では、保存期間より新しい image も、ちょうど保存期間の image も消えない",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "youngStays") },
  { about := [image],
    statement := "いまの手順では、最後に見たときに情報を読めなかった image は消えない",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "unreadStays") },
  { about := [image, keepTag],
    statement := "いまの手順では、最後に見たときに保護の tag が付いていた image は消えない",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "seenProtectedStays") },
  { about := [image, jobCheck, job],
    statement := "いまの手順では、job を調べたときに job が動いていれば、image は消えない(強制を除く)",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "busyStays") },
  { about := [image],
    statement := "いまの手順では、tag の無い親の image は、一緒には消えない",
    verdict := .proved, evidence := .holds (imageRemoval "one_image" "parentStays") },

  -- その手順から、条件を 1 つずつ外す
  { about := [image, container],
    statement := "Podman に強制して消させても、container が使っている image は消えない",
    verdict := .counterexample, evidence := .violated (imageRemoval "one_image_forced" "usedStays") },
  { about := [image],
    statement := "`--no-prune` を付けずに消しても、tag の無い親の image は、一緒には消えない",
    verdict := .counterexample, evidence := .violated (imageRemoval "one_image_pruning" "parentStays") },
  { about := [image, keepTag],
    statement := "消す直前にもう一度見なくても、job を調べたときに保護の tag が付いていた image は消えない",
    verdict := .counterexample, evidence := .violated (imageRemoval "one_image_looked_at_once" "earlierProtectedStays") },

  -- その手順にも残る隙間
  { about := [image, keepTag],
    statement := "いまの手順では、消す瞬間に保護の tag が付いている image は消えない",
    verdict := .counterexample, evidence := .violated (imageRemoval "one_image" "protectedStays") },
  { about := [image, job],
    statement := "いまの手順では、job が取り、これから使う image は消えない",
    verdict := .counterexample, evidence := .violated (imageRemoval "one_image" "neededStays") },

  -- 問い
  { about := [image, job, jobCheck],
    statement := "job の検査と削除の間(ごく短い)に始まった job が、古い image を使おうとして、container を作る前に失うことがある。job は取り直すか、失敗する。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか?",
    verdict := .undecided,
    evidence := .question [imageRemoval "one_image" "neededStays"] },
  { about := [retirement, job, folderUse],
    statement := "検査と移動の間(ごく短い)に始まった job は、使い始めたフォルダーの場所を失って、失敗しうる。それを受け入れるか、job の始めの hook で掃除と待ち合わせるか?",
    verdict := .undecided,
    evidence := .question [removal "retired" "pathKept", removal "retired" "pathBackAfterSweep"] },
  { about := [toolSeries, toolVersion],
    statement := "ある道具について、workflow が使う系列が 5 つを超えたら、消えた系列は job のたびに取り直しになる。残す数は、誰が、何を見て決めるか?",
    verdict := .undecided,
    evidence := .questionOutsideModel "どの系列を使うかは各 repo の workflow に書いてあり、runner の中からは見えない" },
  { about := [unknownAnswer, jobCheck, sweep],
    statement := "job の検査が失敗し続けると、掃除は何も消さず、いつか disk が埋まる。何回続いたら、誰に知らせるか?",
    verdict := .undecided,
    evidence := .questionOutsideModel "知らせる相手と、待ってよい回数は、運用の決めごとである" }
]

def book : Book Term Ctx :=
  { title := "runner と disk の掃除", terms, claims, stopScene := .modelled }

theorem book_check : book.check = true := by decide

end Glossary.DiskCleanup
