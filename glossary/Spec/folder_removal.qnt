// 掃除がフォルダーを消す手順と、同じフォルダーを使う job との競合。
//
// 登場するもの: フォルダーの置き場所 1 つ(workspace でも toolcache の版でも cache でもよい)、
// job 2 つ(同じ機体の別の runner が同時に受け持てる。終わると次の job が始まれる)、
// 掃除 1 つ(終わると次の回が始まる)。
// 中身の名前は 4 つで足りる。同時に在りうるのは、ごみ置き場に 1 つ、2 つの job が開いたまま
// 持つものに 2 つ、新しく作るものに 1 つである。
//
// 掃除は、いつ止まってもよい。job は、いつ始まってもよい。保存期間は、いちばん厳しい場合
// (いつでも期限を過ぎている)に固定する。
//
// 前提: job の worker は、フォルダーに触る前から process として見え、触り終えるまで見える。
module folder_removal {
  // false: その場で消す(いまのコード)。true: ごみ置き場へ移し、調べ直してから消す。
  const RETIRE: bool
  // true: 調べられないとき、job は無いとみなす(いまの runner_gc.sh と runner_gc_win.ps1)。
  const UNKNOWN_IS_IDLE: bool
  // true: 掃除を起こした job 自身を数えない(runner_gc)。false: 数える(disk_gc)。
  const CALLER_IGNORED: bool
  // job が掃除を起こす時期。true: すべての step が終わった後の hook。false: 途中の step。
  const AT_JOB_END: bool

  pure val JOBS = Set("job1", "job2")

  var sweep: str           // "idle"、"allowed"(消してよいと見た)、"moved"(移した)、"clearing"(消している)
  var place: str           // job が見る場所に在るもの: "none"、"A" から "D"、"torn"(消しかけ)
  var trash: str           // ごみ置き場に在るもの: 同じ
  var workers: Set[str]    // worker が見える job
  var over: Set[str]       // すべての step を終え、終わりの hook だけが残る job
  var uses: str -> str     // job が開いているもの: "none"、"A" から "D"、"torn"
  var caller: str          // この掃除を起こした job。timer や人が起こしたなら "none"
  var lost: bool           // job が開いている中身を消したことがある

  action init = all {
    sweep' = "idle", place' = "A", trash' = "none",
    workers' = Set(), over' = Set(), uses' = JOBS.mapBy(_ => "none"),
    caller' = "none", lost' = false,
  }

  pure def whole(content: str): bool = content != "none" and content != "torn"
  def opened(content: str): bool = JOBS.exists(j => uses.get(j) == content)
  def taken(content: str): bool = trash == content or opened(content)
  // 新しく作る中身の名前。いま在るものとは別にする。
  val fresh = if (not(taken("A"))) "A" else if (not(taken("B"))) "B" else if (not(taken("C"))) "C" else "D"

  // ---- job ----

  action jobStarts(j: str): bool = all {
    not(workers.contains(j)),
    workers' = workers.union(Set(j)),
    sweep' = sweep, place' = place, trash' = trash, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  // 場所に在るものを開く。無ければ作る(checkout、setup-*、build)。
  action jobOpens(j: str): bool = all {
    workers.contains(j), not(over.contains(j)), uses.get(j) == "none",
    place' = if (place == "none") fresh else place,
    uses' = uses.set(j, if (place == "none") fresh else place),
    sweep' = sweep, trash' = trash, workers' = workers, over' = over, caller' = caller, lost' = lost,
  }

  // 開いている途中で場所が消えていたら、同じ path に作り直す。
  action jobRecreates(j: str): bool = all {
    workers.contains(j), not(over.contains(j)), uses.get(j) != "none", place == "none",
    place' = fresh,
    sweep' = sweep, trash' = trash, workers' = workers, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  // すべての step が終わる。worker は、終わりの hook のためにまだ動いている。
  action jobFinishesSteps(j: str): bool = all {
    workers.contains(j), not(over.contains(j)),
    over' = over.union(Set(j)), uses' = uses.set(j, "none"),
    sweep' = sweep, place' = place, trash' = trash, workers' = workers, caller' = caller, lost' = lost,
  }

  // worker が消える。step の途中で落ちてもよい。
  action jobEnds(j: str): bool = all {
    workers.contains(j),
    workers' = workers.exclude(Set(j)), over' = over.exclude(Set(j)), uses' = uses.set(j, "none"),
    caller' = if (caller == j) "none" else caller,
    sweep' = sweep, place' = place, trash' = trash, lost' = lost,
  }

  // ---- 掃除 ----

  // 1 回の検査の答え。known が false なら、process の一覧が取れなかった。
  def seesIdle(known: bool, by: str): bool =
    if (known) workers.exclude(if (CALLER_IGNORED) Set(by) else Set()) == Set() else UNKNOWN_IS_IDLE

  // by は、掃除を起こした job。"none" なら timer か人が起こした。
  action looks(known: bool, by: str): bool = all {
    sweep == "idle", place != "none" or trash != "none",
    by == "none" or (workers.contains(by) and
      (if (AT_JOB_END) over.contains(by) else (not(over.contains(by)) and uses.get(by) != "none"))),
    sweep' = if (seesIdle(known, by)) "allowed" else "idle",
    caller' = if (seesIdle(known, by)) by else "none",
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  // その場で消し始める。
  action tearsInPlace = all {
    not(RETIRE), sweep == "allowed", place != "none",
    sweep' = "clearing", place' = "torn",
    lost' = (lost or opened(place)),
    trash' = trash, workers' = workers, over' = over, uses' = uses, caller' = caller,
  }

  action finishesInPlace = all {
    not(RETIRE), sweep == "clearing",
    sweep' = "idle", place' = "none", caller' = "none",
    trash' = trash, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  // 前の回の残りがあれば、先にそれを消す。
  action clearsLeftover = all {
    RETIRE, sweep == "allowed", trash != "none",
    sweep' = "clearing",
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  action movesToTrash = all {
    RETIRE, sweep == "allowed", trash == "none", place != "none",
    sweep' = "moved", trash' = place, place' = "none",
    workers' = workers, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  // もう一度調べる。job がいるか、分からなければ、場所が空いているときだけ戻す。
  action looksAgain(known: bool): bool = all {
    sweep == "moved",
    sweep' = if (seesIdle(known, caller)) "clearing" else "idle",
    caller' = if (seesIdle(known, caller)) caller else "none",
    place' = if (not(seesIdle(known, caller)) and place == "none") trash else place,
    trash' = if (not(seesIdle(known, caller)) and place == "none") "none" else trash,
    workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  action tearsTrash = all {
    RETIRE, sweep == "clearing", whole(trash),
    trash' = "torn",
    lost' = (lost or opened(trash)),
    sweep' = sweep, place' = place, workers' = workers, over' = over, uses' = uses, caller' = caller,
  }

  action finishesTrash = all {
    RETIRE, sweep == "clearing", trash == "torn",
    sweep' = "idle", trash' = "none", caller' = "none",
    place' = place, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  // 掃除が途中で止まる: task の時間の上限、再起動、WSL の停止。
  action sweepStops = all {
    sweep != "idle",
    sweep' = "idle", caller' = "none",
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  action step = any {
    nondet j = JOBS.oneOf()
    any { jobStarts(j), jobOpens(j), jobRecreates(j), jobFinishesSteps(j), jobEnds(j) },
    nondet known = Set(true, false).oneOf()
    nondet by = JOBS.union(Set("none")).oneOf()
    looks(known, by),
    nondet known = Set(true, false).oneOf()
    looksAgain(known),
    tearsInPlace, finishesInPlace,
    clearsLeftover, movesToTrash, tearsTrash, finishesTrash,
    sweepStops,
  }

  // ---- 性質 ----

  // job が開いている中身は、消されない。
  val contentKept = not(lost)
  // job は、消しかけのフォルダーを開かない。
  val neverOpensTorn = JOBS.forall(j => uses.get(j) != "torn")
  // 掃除が動いていないとき、job の見る場所に消しかけのフォルダーは無い。
  val restIsWhole = sweep == "idle" implies place != "torn"
  // 開いているフォルダーは、いつも元の path に在る。
  val pathKept = JOBS.forall(j => uses.get(j) != "none" implies place == uses.get(j))
  // 掃除が動いていないとき、開いているフォルダーは元の path に在る。
  val pathBackAfterSweep = sweep == "idle" implies pathKept
}

// いまのコード: 一度調べてから、その場で消す。消す直前に調べても、調べた後に始まる job は見えない。
module in_place {
  import folder_removal(RETIRE = false, UNKNOWN_IS_IDLE = false, CALLER_IGNORED = false, AT_JOB_END = false).*

  run jobStartsAfterTheLookTest =
    init.then(looks(true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(tearsInPlace)
      .expect(lost)

  run stopLeavesTornFolderTest =
    init.then(looks(true, "none")).then(tearsInPlace).then(sweepStops)
      .then(jobStarts("job1")).then(jobOpens("job1"))
      .expect(sweep == "idle" and uses.get("job1") == "torn")
}

// 直した設計で、掃除を起こした job も数える(cache の掃除)。
module retired {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, CALLER_IGNORED = false, AT_JOB_END = false).*

  // 手順が働くこと: 誰も使っていなければ、本当に消える。
  run idleFolderIsRemovedTest =
    init.then(looks(true, "none")).then(movesToTrash).then(looksAgain(true))
      .then(tearsTrash).then(finishesTrash)
      .expect(place == "none" and trash == "none" and not(lost))

  // 調べた後に始まった job のフォルダーは、元へ戻る。
  run lateJobGetsItsFolderBackTest =
    init.then(looks(true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash)
      .then(looksAgain(true))
      .expect(place == "A" and uses.get("job1") == "A" and trash == "none")

  // 分からないときも戻す。
  run unknownPutsItBackTest =
    init.then(looks(true, "none")).then(movesToTrash).then(looksAgain(false))
      .expect(place == "A" and trash == "none")

  // job が path を作り直していたら、戻さない。中身はごみ置き場に残る。
  run recreatedPathIsNotOverwrittenTest =
    init.then(looks(true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash)
      .then(jobRecreates("job1")).then(looksAgain(true))
      .expect(place == "B" and trash == "A" and uses.get("job1") == "A" and not(lost))

  // 移した直後に止まっても、job が使っている間は次の回が消さず、終わってから消す。
  run leftoverWaitsForTheJobTest =
    init.then(looks(true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash).then(sweepStops)
      .then(looks(true, "none")).expect(sweep == "idle" and trash == "A")
      .then(jobEnds("job1")).then(looks(true, "none")).then(clearsLeftover)
      .then(tearsTrash).then(finishesTrash)
      .expect(trash == "none" and not(lost))

  // job の step が起こした掃除は、その job を数えて、何も消さない。
  run callerIsCountedTest =
    init.then(jobStarts("job1")).then(jobOpens("job1")).then(looks(true, "job1"))
      .expect(sweep == "idle" and place == "A")
}

// 直した設計で、job の終わりの hook が起こした掃除は、その job を数えない(runner の掃除)。
module retired_at_job_end {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, CALLER_IGNORED = true, AT_JOB_END = true).*

  // 手順が働くこと: 自分を起こした job だけなら、本当に消える。
  run ownJobDoesNotBlockTheSweepTest =
    init.then(jobStarts("job1")).then(jobOpens("job1")).then(jobFinishesSteps("job1"))
      .then(looks(true, "job1")).then(movesToTrash).then(looksAgain(true))
      .then(tearsTrash).then(finishesTrash)
      .expect(place == "none" and trash == "none" and workers == Set("job1") and not(lost))

  // ほかの job は、いつでも数える。
  run otherJobBlocksTheSweepTest =
    init.then(jobStarts("job2")).then(jobOpens("job2"))
      .then(jobStarts("job1")).then(jobFinishesSteps("job1")).then(looks(true, "job1"))
      .expect(sweep == "idle" and place == "A")

  // 掃除の間に始まったほかの job のフォルダーは、元へ戻る。
  run otherLateJobGetsItsFolderBackTest =
    init.then(jobStarts("job1")).then(jobFinishesSteps("job1")).then(looks(true, "job1"))
      .then(jobStarts("job2")).then(jobOpens("job2")).then(movesToTrash).then(looksAgain(true))
      .expect(place == "A" and uses.get("job2") == "A" and trash == "none")
}

// 直した設計から、「分からなければ消さない」を外す。
module retired_unknown_is_idle {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = true, CALLER_IGNORED = false, AT_JOB_END = false).*
}

// 直した設計で、job の途中の step が起こした掃除が、その job を数えない。
module retired_caller_ignored {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, CALLER_IGNORED = true, AT_JOB_END = false).*
}
