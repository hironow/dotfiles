// 掃除がフォルダーを消す手順と、同じフォルダーを使う job との競合。
//
// 登場するもの: フォルダーの置き場所 1 つ(workspace でも toolcache の version でも cache でもよい)、
// job 2 つ(同じ machine の別の runner が同時に受け持てる。終わると次の job が始まれる)、
// 掃除 2 つ(毎時の掃除、job の終わりの掃除、人が起こす掃除は、重なりうる。終わると次の回が始まる)。
// 中身の名前は 4 つで足りる。同時に在りうるのは、ごみ置き場に 1 つ、2 つの job が開いたまま
// 持つものに 2 つ、新しく作るものに 1 つである。
//
// 掃除は、いつ止まってもよい。job は、いつ始まってもよい。保存期間は、いちばん厳しい場合
// (いつでも期限を過ぎている)に固定する。
//
// 前提: job の worker は、フォルダーに触る前から process として見え、触り終えるまで見える。
module folder_removal {
  // false: その場で消す(いまの Windows の runner の掃除)。true: ごみ置き場へ移し、調べ直してから消す(disk-gc)。
  const RETIRE: bool
  // true: 調べられないとき、job は無いとみなす(いまの runner_gc_win.ps1)。
  const UNKNOWN_IS_IDLE: bool
  // true: 同じごみ置き場を使う掃除は、同時に 1 つだけ動く。鍵は、掃除が終わるか止まると外れる。
  const LOCK: bool
  // true: 掃除を起こした job 自身を数えない(disk-gc runner --job-end、runner_gc_win.ps1)。false: 数える(残りの disk-gc)。
  const CALLER_IGNORED: bool
  // job が掃除を起こす時期。true: すべての step が終わった後の hook。false: 途中の step。
  const AT_JOB_END: bool

  pure val JOBS = Set("job1", "job2")
  pure val SWEEPS = Set("sweep1", "sweep2")

  var sweep: str -> str    // 掃除ごとの段: "idle"、"allowed"(消してよいと見た)、"moved"(移した)、"clearing"(消している)
  var place: str           // job が見る場所に在るもの: "none"、"A" から "D"、"torn"(消しかけ)
  var trash: str           // ごみ置き場に在るもの: 同じ
  var workers: Set[str]    // worker が見える job
  var over: Set[str]       // すべての step を終え、終わりの hook だけが残る job
  var uses: str -> str     // job が開いているもの: "none"、"A" から "D"、"torn"
  var caller: str -> str   // その掃除を起こした job。timer や人が起こしたなら "none"
  var lost: bool           // job が開いている中身を消したことがある

  action init = all {
    sweep' = SWEEPS.mapBy(_ => "idle"), place' = "A", trash' = "none",
    workers' = Set(), over' = Set(), uses' = JOBS.mapBy(_ => "none"),
    caller' = SWEEPS.mapBy(_ => "none"), lost' = false,
  }

  pure def whole(content: str): bool = content != "none" and content != "torn"
  // 動いている掃除は無い。
  val allRest = SWEEPS.forall(s => sweep.get(s) == "idle")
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
    caller' = SWEEPS.mapBy(s => if (caller.get(s) == j) "none" else caller.get(s)),
    sweep' = sweep, place' = place, trash' = trash, lost' = lost,
  }

  // ---- 掃除 ----

  // 1 回の検査の答え。known が false なら、process の一覧が取れなかった。
  def seesIdle(known: bool, by: str): bool =
    if (known) workers.exclude(if (CALLER_IGNORED) Set(by) else Set()) == Set() else UNKNOWN_IS_IDLE

  // by は、掃除を起こした job。"none" なら timer か人が起こした。鍵は、調べる前に取る。
  action looks(s: str, known: bool, by: str): bool = all {
    sweep.get(s) == "idle", place != "none" or trash != "none",
    LOCK implies allRest,
    by == "none" or (workers.contains(by) and
      (if (AT_JOB_END) over.contains(by) else (not(over.contains(by)) and uses.get(by) != "none"))),
    sweep' = sweep.set(s, if (seesIdle(known, by)) "allowed" else "idle"),
    caller' = caller.set(s, if (seesIdle(known, by)) by else "none"),
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  // その場で消し始める。
  action tearsInPlace(s: str): bool = all {
    not(RETIRE), sweep.get(s) == "allowed", place != "none",
    sweep' = sweep.set(s, "clearing"), place' = "torn",
    lost' = (lost or opened(place)),
    trash' = trash, workers' = workers, over' = over, uses' = uses, caller' = caller,
  }

  // 消し終わる。もう 1 つの掃除が先に消し、job が作り直していたら、それも消える。
  action finishesInPlace(s: str): bool = all {
    not(RETIRE), sweep.get(s) == "clearing",
    sweep' = sweep.set(s, "idle"), place' = "none", caller' = caller.set(s, "none"),
    lost' = (lost or (whole(place) and opened(place))),
    trash' = trash, workers' = workers, over' = over, uses' = uses,
  }

  // 前の回の残りがあれば、先にそれを消す。
  action clearsLeftover(s: str): bool = all {
    RETIRE, sweep.get(s) == "allowed", trash != "none",
    sweep' = sweep.set(s, "clearing"),
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  action movesToTrash(s: str): bool = all {
    RETIRE, sweep.get(s) == "allowed", trash == "none", place != "none",
    sweep' = sweep.set(s, "moved"), trash' = place, place' = "none",
    workers' = workers, over' = over, uses' = uses, caller' = caller, lost' = lost,
  }

  // もう一度調べる。job がいるか、分からなければ、場所が空いているときだけ戻す。
  // もう 1 つの掃除がごみ置き場を空にしていたら、戻すものは無い。
  action looksAgain(s: str, known: bool): bool = {
    val idle = seesIdle(known, caller.get(s))
    val back = not(idle) and place == "none"
    all {
      sweep.get(s) == "moved",
      sweep' = sweep.set(s, if (idle) "clearing" else "idle"),
      caller' = caller.set(s, if (idle) caller.get(s) else "none"),
      place' = if (back) trash else place,
      trash' = if (back) "none" else trash,
      workers' = workers, over' = over, uses' = uses, lost' = lost,
    }
  }

  action tearsTrash(s: str): bool = all {
    RETIRE, sweep.get(s) == "clearing", whole(trash),
    trash' = "torn",
    lost' = (lost or opened(trash)),
    sweep' = sweep, place' = place, workers' = workers, over' = over, uses' = uses, caller' = caller,
  }

  action finishesTrash(s: str): bool = all {
    RETIRE, sweep.get(s) == "clearing", not(whole(trash)),
    sweep' = sweep.set(s, "idle"), trash' = "none", caller' = caller.set(s, "none"),
    place' = place, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  // 掃除が途中で止まる: task の時間の上限、再起動、WSL の停止。
  action sweepStops(s: str): bool = all {
    sweep.get(s) != "idle",
    sweep' = sweep.set(s, "idle"), caller' = caller.set(s, "none"),
    place' = place, trash' = trash, workers' = workers, over' = over, uses' = uses, lost' = lost,
  }

  action step = any {
    nondet j = JOBS.oneOf()
    any { jobStarts(j), jobOpens(j), jobRecreates(j), jobFinishesSteps(j), jobEnds(j) },
    nondet s = SWEEPS.oneOf()
    nondet known = Set(true, false).oneOf()
    nondet by = JOBS.union(Set("none")).oneOf()
    looks(s, known, by),
    nondet s = SWEEPS.oneOf()
    nondet known = Set(true, false).oneOf()
    looksAgain(s, known),
    nondet s = SWEEPS.oneOf()
    any {
      tearsInPlace(s), finishesInPlace(s),
      clearsLeftover(s), movesToTrash(s), tearsTrash(s), finishesTrash(s),
      sweepStops(s),
    },
  }

  // ---- 性質 ----

  // job が開いている中身は、消されない。
  val contentKept = not(lost)
  // job は、消しかけのフォルダーを開かない。
  val neverOpensTorn = JOBS.forall(j => uses.get(j) != "torn")
  // 掃除が動いていないとき、job の見る場所に消しかけのフォルダーは無い。
  val restIsWhole = allRest implies place != "torn"
  // 開いているフォルダーは、いつも元の path に在る。
  val pathKept = JOBS.forall(j => uses.get(j) != "none" implies place == uses.get(j))
  // 掃除が動いていないとき、開いているフォルダーは元の path に在る。
  val pathBackAfterSweep = allRest implies pathKept
}

// いまの Windows の runner の掃除: 一度調べてから、その場で消す。消す直前に調べても、調べた後に始まる job は見えない。
module in_place {
  import folder_removal(RETIRE = false, UNKNOWN_IS_IDLE = false, LOCK = false, CALLER_IGNORED = false, AT_JOB_END = false).*

  run jobStartsAfterTheLookTest =
    init.then(looks("sweep1", true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(tearsInPlace("sweep1"))
      .expect(lost)

  run stopLeavesTornFolderTest =
    init.then(looks("sweep1", true, "none")).then(tearsInPlace("sweep1")).then(sweepStops("sweep1"))
      .then(jobStarts("job1")).then(jobOpens("job1"))
      .expect(allRest and uses.get("job1") == "torn")
}

// 直した設計で、掃除を起こした job も数える(cache の掃除、毎時の掃除、人が起こす掃除)。
module retired {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, LOCK = true, CALLER_IGNORED = false, AT_JOB_END = false).*

  // 手順が働くこと: 誰も使っていなければ、本当に消える。
  run idleFolderIsRemovedTest =
    init.then(looks("sweep1", true, "none")).then(movesToTrash("sweep1")).then(looksAgain("sweep1", true))
      .then(tearsTrash("sweep1")).then(finishesTrash("sweep1"))
      .expect(place == "none" and trash == "none" and not(lost))

  // 調べた後に始まった job のフォルダーは、元へ戻る。
  run lateJobGetsItsFolderBackTest =
    init.then(looks("sweep1", true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash("sweep1"))
      .then(looksAgain("sweep1", true))
      .expect(place == "A" and uses.get("job1") == "A" and trash == "none")

  // 分からないときも戻す。
  run unknownPutsItBackTest =
    init.then(looks("sweep1", true, "none")).then(movesToTrash("sweep1")).then(looksAgain("sweep1", false))
      .expect(place == "A" and trash == "none")

  // job が path を作り直していたら、戻さない。中身はごみ置き場に残る。
  run recreatedPathIsNotOverwrittenTest =
    init.then(looks("sweep1", true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash("sweep1"))
      .then(jobRecreates("job1")).then(looksAgain("sweep1", true))
      .expect(place == "B" and trash == "A" and uses.get("job1") == "A" and not(lost))

  // 移した直後に止まっても、job が使っている間は次の回が消さず、終わってから消す。
  run leftoverWaitsForTheJobTest =
    init.then(looks("sweep1", true, "none")).then(jobStarts("job1")).then(jobOpens("job1")).then(movesToTrash("sweep1")).then(sweepStops("sweep1"))
      .then(looks("sweep1", true, "none")).expect(allRest and trash == "A")
      .then(jobEnds("job1")).then(looks("sweep1", true, "none")).then(clearsLeftover("sweep1"))
      .then(tearsTrash("sweep1")).then(finishesTrash("sweep1"))
      .expect(trash == "none" and not(lost))

  // 掃除が動いている間、もう 1 つは始まらない。
  run onlyOneSweepRunsTest =
    init.then(looks("sweep1", true, "none")).then(looks("sweep2", true, "none").fail())

  // 止まった掃除の鍵は外れ、もう 1 つが残りを片付ける。
  run stoppedSweepReleasesTheLockTest =
    init.then(looks("sweep1", true, "none")).then(movesToTrash("sweep1")).then(sweepStops("sweep1"))
      .then(looks("sweep2", true, "none")).then(clearsLeftover("sweep2"))
      .then(tearsTrash("sweep2")).then(finishesTrash("sweep2"))
      .expect(allRest and trash == "none" and not(lost))

  // job の step が起こした掃除は、その job を数えて、何も消さない。
  run callerIsCountedTest =
    init.then(jobStarts("job1")).then(jobOpens("job1")).then(looks("sweep1", true, "job1"))
      .expect(allRest and place == "A")
}

// 直した設計で、job の終わりの hook が起こした掃除は、その job を数えない(job の終わりの掃除)。
module retired_at_job_end {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, LOCK = true, CALLER_IGNORED = true, AT_JOB_END = true).*

  // 手順が働くこと: 自分を起こした job だけなら、本当に消える。
  run ownJobDoesNotBlockTheSweepTest =
    init.then(jobStarts("job1")).then(jobOpens("job1")).then(jobFinishesSteps("job1"))
      .then(looks("sweep1", true, "job1")).then(movesToTrash("sweep1")).then(looksAgain("sweep1", true))
      .then(tearsTrash("sweep1")).then(finishesTrash("sweep1"))
      .expect(place == "none" and trash == "none" and workers == Set("job1") and not(lost))

  // ほかの job は、いつでも数える。
  run otherJobBlocksTheSweepTest =
    init.then(jobStarts("job2")).then(jobOpens("job2"))
      .then(jobStarts("job1")).then(jobFinishesSteps("job1")).then(looks("sweep1", true, "job1"))
      .expect(allRest and place == "A")

  // 掃除の間に始まったほかの job のフォルダーは、元へ戻る。
  run otherLateJobGetsItsFolderBackTest =
    init.then(jobStarts("job1")).then(jobFinishesSteps("job1")).then(looks("sweep1", true, "job1"))
      .then(jobStarts("job2")).then(jobOpens("job2")).then(movesToTrash("sweep1")).then(looksAgain("sweep1", true))
      .expect(place == "A" and uses.get("job2") == "A" and trash == "none")
}

// 直した設計から、「分からなければ消さない」を外す。
module retired_unknown_is_idle {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = true, LOCK = true, CALLER_IGNORED = false, AT_JOB_END = false).*
}

// 直した設計で、job の途中の step が起こした掃除が、その job を数えない。
module retired_caller_ignored {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, LOCK = true, CALLER_IGNORED = true, AT_JOB_END = false).*
}

// 直した設計から、「同時に 1 つだけ」を外す。
module retired_without_lock {
  import folder_removal(RETIRE = true, UNKNOWN_IS_IDLE = false, LOCK = false, CALLER_IGNORED = false, AT_JOB_END = false).*

  // もう 1 つの掃除が移したフォルダーを、前の回の残りとみなして消す。job は、それを開いている。
  run otherSweepTakesItForALeftoverTest =
    init.then(looks("sweep1", true, "none")).then(looks("sweep2", true, "none"))
      .then(jobStarts("job1")).then(jobOpens("job1"))
      .then(movesToTrash("sweep1")).then(clearsLeftover("sweep2")).then(tearsTrash("sweep2"))
      .expect(lost)

  // もう 1 つの掃除が消しかけたフォルダーを、元の場所へ戻す。job は、それを開く。
  run tornFolderIsPutBackTest =
    init.then(looks("sweep1", true, "none")).then(looks("sweep2", true, "none"))
      .then(movesToTrash("sweep1")).then(clearsLeftover("sweep2")).then(tearsTrash("sweep2"))
      .then(jobStarts("job1")).then(looksAgain("sweep1", true)).then(jobOpens("job1"))
      .expect(uses.get("job1") == "torn")
}
