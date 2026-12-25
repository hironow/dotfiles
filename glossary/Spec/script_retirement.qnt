// 1 つの home から、古い script を撤去すること。撤去の関門と、走っている process。
//
// home には、守りの宣言と、script のファイルが在る。撤去は、守りの宣言を agent-hook だけにし、
// その後で script のファイルを消す。走っている process は、始まったときの宣言と信頼を持ち続ける。
// 途中で宣言を読み直すこともあるが、信頼は始まったときのままである(Codex)。だから、宣言から
// script を外すのも、ファイルを消すのも、それに頼る process が全部終わってからにする。
//
// 時計は無い。待つ相手は、process の一覧である。同じ番号の process が後で始まっても、別の
// process なので、一覧には戻らない。
//
// process は、始まったときの宣言と信頼を 1 組だけ持つ。実物では、process の中で後から thread が
// 始まることもある。その thread は、同じときに始まった process と同じ組を持ち、待つのは process の
// 終わりなので、待つ時間がこのモデルより短くなることは無い。
//
// 守りでない hook(rtk と整形)は扱わない。script のファイルは、守りの script で代表させる。
//
// 守りの宣言は番号で表す。0 は script、1 と 2 は agent-hook の守りの、古い宣言と新しい宣言。
//
// 外からの邪魔(人の操作、巻き戻し、守りの宣言の変更、停止、信頼の失敗、Codex が答えないこと)は、合わせて BUDGET 回まで。
module script_retirement {
  // true: harness は、信頼した宣言だけを動かす(Codex)。false: 宣言を全部動かす(Claude)。
  const TRUST: bool
  // 何を待つか。"list": 一覧の process が全部終わること。"nobody": 1 つも走っていないこと。
  // "next-sync": 次の sync であること。
  const WAIT: str
  // true: 一覧を作ってから、agent-hook の守りが動くかを確かめる。
  const LISTS_FIRST: bool
  // true: 撤去の次の段に進むかを、sync の始めに決める。false: 守りを足し、信頼した後に決める。
  const DECIDES_FIRST: bool
  // true: 決めるときに、agent-hook の守りが動いているかを確かめ、動いていなければ一覧を捨てる。
  const ASKS: bool
  // true: この回に agent-hook の守りを足すか、信頼するときは、先に一覧を捨てる。
  const DROPS_WHEN_ADDING: bool
  // true: 古い宣言を、関門が開くまで、新しい宣言の隣に残す。
  const KEEPS_OLD_GUARD: bool
  // true: 人が守りを切り、次の sync の前に戻すことがある。
  const UNSEEN_TOGGLE: bool
  const BUDGET: int

  type Process = { runs: bool, declared: Set[int], trusts: Set[int] }
  // 待っている一覧。stage は、開いたときにすること。"guards": 宣言から古い守りを外す。
  // "files": script のファイルを消す。"none": 一覧が無い。
  type Waiting = { stage: str, guard: int, marks: Set[int] }

  pure val PROCESSES = Set(1, 2)
  pure val SCRIPTS = 0
  pure val NOT_RUNNING = { runs: false, declared: Set(), trusts: Set() }
  pure val NO_LIST = { stage: "none", guard: 0, marks: Set() }

  // home
  var declared: Set[int]   // 登録に在る守りの宣言
  var trusted: Set[int]    // 信頼した宣言
  var guardOn: bool        // agent-hook の守りを、人が切っていない
  var files: bool          // script のファイルが在る
  var installed: bool      // 外した印が無い
  var waiting: Waiting
  // いまの release が書く、agent-hook の守りの宣言
  var wanted: int
  // sync の歩み。"idle" "decide" "register" "trust" "ask" "list" "record"
  var at: str
  var seen: Set[int]       // この回で数えた process
  var unseen: bool         // 人が守りを切ったことを、sync がまだ見ていない
  var processes: int -> Process
  var budget: int

  val running = PROCESSES.filter(p => processes.get(p).runs)

  // agent-hook の守りが、いま始まる process で動く。
  val guardRuns = declared.contains(wanted)
    and (TRUST implies (guardOn and trusted.contains(wanted)))
  val retiring = declared.exclude(Set(wanted))
  // 次にすること。
  val nextStage = if (retiring != Set()) "guards" else if (files) "files" else "none"
  val listed = waiting.stage == nextStage and waiting.guard == wanted
  val open =
    if (WAIT == "list") waiting.marks == Set()
    else if (WAIT == "nobody") running == Set()
    else true

  // script だけの home から始める。
  action init = all {
    declared' = Set(SCRIPTS),
    trusted' = Set(SCRIPTS), guardOn' = true, files' = true, installed' = true,
    waiting' = NO_LIST, wanted' = 1,
    at' = "idle", seen' = Set(), unseen' = false,
    processes' = PROCESSES.mapBy(p =>
      { runs: true, declared: Set(SCRIPTS), trusts: if (TRUST) Set(SCRIPTS) else Set(0, 1, 2) }),
    budget' = BUDGET,
  }

  // ---- process ----

  action starts(p: int): bool = all {
    not(processes.get(p).runs),
    processes' = processes.set(p, {
      runs: true,
      declared: declared,
      trusts:
        if (not(TRUST)) Set(0, 1, 2)
        else if (guardOn) trusted
        else trusted.intersect(Set(SCRIPTS)),
    }),
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, unseen' = unseen, budget' = budget,
  }

  action ends(p: int): bool = all {
    processes.get(p).runs,
    processes' = processes.set(p, NOT_RUNNING),
    waiting' = { ...waiting, marks: waiting.marks.exclude(Set(p)) },
    seen' = seen.exclude(Set(p)),
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted, at' = at, unseen' = unseen, budget' = budget,
  }

  // ---- sync。切り替えの鍵を持つので、同時に 1 つしか走らない ----

  action syncStarts = all {
    at == "idle", installed,
    at' = if (DECIDES_FIRST) "decide" else "register",
    seen' = if (LISTS_FIRST) running else Set(),
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    unseen' = unseen, processes' = processes, budget' = budget,
  }

  // 関門。進めるときは、前の守りを宣言から外すか、script のファイルを消す。一覧は、使ったら捨てる。
  // 確かめることと書くことの間は、無いものとみなす。
  action decides = {
    val sound = guardRuns or not(ASKS)
    val passes = listed and sound and open
    all {
      at == "decide",
      declared' = if (passes and nextStage == "guards") Set(wanted) else declared,
      files' = if (passes and nextStage == "files") false else files,
      waiting' = if (passes or not(sound) or not(listed)) NO_LIST else waiting,
      at' = if (DECIDES_FIRST) "register" else "ask",
      unseen' = false,
      trusted' = trusted, guardOn' = guardOn, installed' = installed, wanted' = wanted,
      seen' = seen, processes' = processes, budget' = budget,
    }
  }

  // いまの release の守りを、隣に足す。信頼の要らない harness では、置き換える。
  action registers = all {
    at == "register",
    waiting' = if (DROPS_WHEN_ADDING and not(declared.contains(wanted))) NO_LIST else waiting,
    declared' =
      if (not(TRUST)) Set(wanted)
      else if (KEEPS_OLD_GUARD) declared.union(Set(wanted))
      else declared.intersect(Set(SCRIPTS)).union(Set(wanted)),
    at' = if (TRUST) "trust" else if (DECIDES_FIRST) "ask" else "decide",
    trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted,
    seen' = seen, unseen' = unseen, processes' = processes, budget' = budget,
  }

  action trusts = all {
    at == "trust",
    waiting' = if (DROPS_WHEN_ADDING and not(trusted.contains(wanted))) NO_LIST else waiting,
    trusted' = trusted.union(declared),
    at' = if (DECIDES_FIRST) "ask" else "decide",
    declared' = declared, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted,
    seen' = seen, unseen' = unseen, processes' = processes, budget' = budget,
  }

  // 次の段が在り、一覧がまだ無ければ、守りが動くと確かめてから作る。
  action asks = all {
    at == "ask",
    waiting' = if (guardRuns or (listed and not(ASKS))) waiting else NO_LIST,
    at' =
      if (nextStage == "none" or listed or not(guardRuns)) "idle"
      else if (LISTS_FIRST) "record"
      else "list",
    unseen' = false,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted,
    seen' = seen, processes' = processes, budget' = budget,
  }

  action lists = all {
    at == "list",
    seen' = running,
    at' = "record",
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    unseen' = unseen, processes' = processes, budget' = budget,
  }

  action records = all {
    at == "record",
    waiting' = { stage: nextStage, guard: wanted, marks: seen },
    at' = "idle", seen' = Set(),
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted,
    unseen' = unseen, processes' = processes, budget' = budget,
  }

  action syncMoves = any { syncStarts, decides, registers, trusts, asks, lists, records }

  // sync の 1 回。すでに一覧が在れば、最後の asks で終わる。無ければ、続けて一覧を作る。
  run syncRuns = syncStarts.then(decides).then(registers).then(trusts).then(asks)
  run syncLists = lists.then(records)

  // ---- 外からの邪魔 ----

  action trustFails = all {
    at == "trust", budget > 0,
    at' = if (DECIDES_FIRST) "ask" else "decide", budget' = budget - 1,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    seen' = seen, unseen' = unseen, processes' = processes,
  }

  // Codex が答えない。始めなら、段を進めずに登録へ行く。終わりなら、一覧を作らない。どちらでも、
  // 守りが宣言に在る限り、いまの一覧を残す。
  action cannotAsk = all {
    TRUST, at == "decide" or at == "ask", budget > 0,
    at' = if (at == "ask") "idle" else if (DECIDES_FIRST) "register" else "ask",
    seen' = if (at == "ask") Set() else seen, budget' = budget - 1,
    waiting' = if (listed and declared.contains(wanted)) waiting else NO_LIST,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, wanted' = wanted,
    unseen' = unseen, processes' = processes,
  }

  action syncStops = all {
    at != "idle", budget > 0,
    at' = "idle", seen' = Set(), budget' = budget - 1,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    unseen' = unseen, processes' = processes,
  }

  // script が宣言に在る間に切る。無くなった後に切るのは、守りなしで動かすという、人の決定である。
  action personDisables = all {
    TRUST, guardOn, declared.contains(SCRIPTS), budget > 0,
    guardOn' = false, unseen' = true, budget' = budget - 1,
    declared' = declared, trusted' = trusted, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, processes' = processes,
  }

  action personEnables = all {
    not(guardOn), UNSEEN_TOGGLE or not(unseen),
    guardOn' = true, unseen' = false,
    declared' = declared, trusted' = trusted, files' = files,
    installed' = installed, waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, processes' = processes, budget' = budget,
  }

  // script が宣言に無い home では、取り外しを断る。外した守りをまた足すときは、位置が変わりうる
  // ので、信頼は無くなったものとみなす。
  action uninstalls = all {
    at == "idle", installed, declared.contains(SCRIPTS), budget > 0,
    declared' = Set(SCRIPTS), trusted' = Set(SCRIPTS), installed' = false,
    budget' = budget - 1,
    guardOn' = guardOn, files' = files, waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, unseen' = unseen, processes' = processes,
  }

  action installs = all {
    at == "idle", not(installed),
    installed' = true,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, unseen' = unseen, processes' = processes, budget' = budget,
  }

  // script が宣言に在る間に、agent-hook の守りの宣言か、その信頼が無くなる。人が消した、ほかの
  // 道具が書き直した、Codex が信頼を忘れた、のどれでも起きる。script を外した後にも起きうるが、
  // そのときは受け止めるものが無く、どの関門でも防げないので、このモデルは扱わない。
  action guardIsLost(undeclared: bool): bool = all {
    TRUST, declared.contains(SCRIPTS), declared != Set(SCRIPTS), budget > 0,
    declared' = if (undeclared) Set(SCRIPTS) else declared,
    trusted' = Set(SCRIPTS), budget' = budget - 1,
    guardOn' = guardOn, files' = files, installed' = installed,
    waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, unseen' = unseen, processes' = processes,
  }

  // 関門を知らない、前の版の sync が走る。script を、宣言とファイルの両方に戻す。
  action rollsBack = all {
    at == "idle", installed, budget > 0,
    declared' = if (TRUST) declared.union(Set(SCRIPTS)) else declared,
    files' = true, budget' = budget - 1,
    trusted' = trusted, guardOn' = guardOn, installed' = installed,
    waiting' = waiting, wanted' = wanted,
    at' = at, seen' = seen, unseen' = unseen, processes' = processes,
  }

  // 守りの宣言(matcher、timeout、command)が変わった release が来る。
  action guardChanges = all {
    at == "idle", wanted == 1, budget > 0,
    wanted' = 2, budget' = budget - 1,
    declared' = declared, trusted' = trusted, guardOn' = guardOn, files' = files,
    installed' = installed, waiting' = waiting,
    at' = at, seen' = seen, unseen' = unseen, processes' = processes,
  }

  action step = any {
    starts(1), starts(2), ends(1), ends(2),
    syncMoves,
    trustFails, syncStops, cannotAsk,
    personDisables, personEnables, uninstalls, installs, rollsBack, guardChanges,
    guardIsLost(true), guardIsLost(false),
  }

  // ---- 性質 ----

  // その process が、宣言の集まり all を使うときに、守りが 1 つは動く。
  def works(p: int, names: Set[int]): bool =
    names.intersect(processes.get(p).trusts).exists(d => d != SCRIPTS or files)

  // 走っている process は、始まったときの宣言を使っても、いまの宣言を読み直しても、守られる。
  val everyProcessIsGuarded =
    running.forall(p => works(p, processes.get(p).declared) and works(p, declared))
  // 走っている process が名指す script は、在る。
  val noScriptIsMissing =
    running.forall(p =>
      processes.get(p).declared.union(declared).contains(SCRIPTS) implies files)

  // 待たれている process が、いつかは終わる。
  action awaitedEnds(p: int): bool = all {
    WAIT == "list" implies waiting.marks.contains(p),
    ends(p),
  }
  // sync が走り続け、待たれている process が終わり、人が守りを外したままにしなければ、撤去は終わる。
  // その間に、新しい process がいくつ始まってもよい。
  temporal theRetirementFinishes = {
    val vars = (declared, trusted, guardOn, files, installed, waiting, wanted, at, seen,
      unseen, processes, budget)
    and {
      syncMoves.weakFair(vars),
      awaitedEnds(1).weakFair(vars),
      awaitedEnds(2).weakFair(vars),
      eventually(always(installed and guardOn)),
    } implies eventually(always(not(files) and declared == Set(wanted)))
  }
}

// 決めた設計。Codex。
module retire_codex {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  // 一覧の process が全部終わるまで、何も外さない。後で始まった process は、待たない。
  run theHomeMovesOnTest =
    init.then(syncRuns).then(syncLists)
      .expect(declared == Set(0, 1) and waiting.marks == Set(1, 2))
      .then(ends(1)).then(starts(1)).then(syncRuns)
      .expect(at == "idle" and declared == Set(0, 1) and waiting.marks == Set(2))
      .then(ends(2)).then(syncRuns).then(syncLists)
      .expect(declared == Set(1) and files and waiting.stage == "files" and waiting.marks == Set(1))
      .then(ends(1)).then(syncRuns)
      .expect(at == "idle" and declared == Set(1) and not(files) and waiting == NO_LIST)

  // 守りの宣言が変わったら、新しい宣言を隣に足し、同じ関門を通してから、前の宣言を外す。
  run aNewGuardStandsBesideTheFormerTest =
    init.then(ends(1)).then(ends(2)).then(syncRuns).then(syncLists)
      .then(syncRuns).then(syncLists).then(syncRuns)
      .expect(declared == Set(1) and not(files))
      .then(guardChanges).then(syncStarts).then(decides).then(registers).then(starts(1))
      .expect(declared == Set(1, 2) and works(1, declared))
      .then(trusts).then(asks).then(syncLists)
      .expect(waiting.stage == "guards" and waiting.marks == Set(1))
      .then(ends(1)).then(syncRuns)
      .expect(at == "idle" and declared == Set(2) and waiting == NO_LIST)

  // 守りが外れている間に始まった process が在りうるので、一覧を作り直す。
  run aLostGuardStartsTheListAgainTest =
    init.then(syncRuns).then(syncLists).then(ends(1)).then(ends(2))
      .then(guardIsLost(false)).then(starts(1)).then(syncRuns).then(syncLists)
      .expect(declared == Set(0, 1) and waiting.marks == Set(1))
}

// 決めた設計。Claude。信頼の手順が無い。
module retire_claude {
  import script_retirement(TRUST = false, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run claudeSyncs = syncStarts.then(decides).then(registers).then(asks)

  run theHomeMovesOnTest =
    init.then(claudeSyncs).then(syncLists)
      .expect(declared == Set(1) and files and waiting.marks == Set(1, 2))
      .then(ends(1)).then(claudeSyncs)
      .expect(at == "idle" and files)
      .then(ends(2)).then(claudeSyncs)
      .expect(at == "idle" and not(files) and waiting == NO_LIST)
}

// 一覧を作らず、次の sync で進める設計。
module retire_at_the_next_sync {
  import script_retirement(TRUST = true, WAIT = "next-sync", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run anOldProcessLosesItsGuardTest =
    init.then(syncRuns).then(syncLists).then(syncStarts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}

// 同じ設計。Claude。
module retire_claude_at_the_next_sync {
  import script_retirement(TRUST = false, WAIT = "next-sync", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run anOldProcessNamesAGoneScriptTest =
    init.then(syncStarts).then(decides).then(registers).then(asks).then(syncLists)
      .then(syncStarts).then(decides)
      .expect(not(files) and running == Set(1, 2) and processes.get(1).declared == Set(0))
}

// process が 1 つも走っていないことを待つ設計。
module retire_when_nobody_runs {
  import script_retirement(TRUST = true, WAIT = "nobody", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  // 前からの process は全部終わった。それでも、新しい process が在るので、進まない。
  run aNewProcessHoldsTheHomeTest =
    init.then(syncRuns).then(syncLists)
      .then(ends(1)).then(starts(1)).then(ends(2)).then(syncRuns)
      .expect(at == "idle" and waiting.marks == Set() and declared == Set(0, 1))
}

// 守りが動くかを確かめる前に、一覧を作る設計。
module retire_lists_first {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = true, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run aProcessStartsInBetweenTest =
    init.then(ends(1)).then(syncStarts).then(starts(1))
      .then(decides).then(registers).then(trusts).then(asks).then(records)
      .expect(waiting.marks == Set(2))
      .then(ends(2)).then(syncStarts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}

// 一覧を作った後は、守りが動くかを確かめない設計。
module retire_never_asks_again {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = false, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run theGuardIsOffTest =
    init.then(syncRuns).then(syncLists).then(ends(1)).then(ends(2))
      .then(personDisables).then(starts(1)).then(syncStarts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}

// 守りを足し、信頼した後に確かめる設計。計画の、もとの文である。
module retire_decides_last {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = false,
    ASKS = true, DROPS_WHEN_ADDING = false, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  // 守りが無い間に、process が始まった。sync は守りを直してから確かめるので、気づかない。
  run theLossIsNotSeenTest =
    init.then(syncStarts).then(registers).then(trusts).then(decides).then(asks).then(syncLists)
      .then(ends(1)).then(ends(2)).then(guardIsLost(false)).then(starts(1))
      .then(syncStarts).then(registers).then(trusts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}

// 始めに確かめるが、守りを足すときに一覧を捨てない設計。
module retire_keeps_the_list_when_adding {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = false, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  // 確かめた後、足す前に、守りが無くなった。
  run aLossInsideTheRunIsNotSeenTest =
    init.then(ends(1)).then(syncRuns).then(syncLists)
      .then(syncStarts).then(decides).then(guardIsLost(true)).then(starts(1))
      .then(registers).then(trusts).then(asks)
      .expect(at == "idle" and waiting.marks == Set(2))
      .then(ends(2)).then(syncStarts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}

// 守りの宣言が変わったとき、その場で置き換える設計。
module retire_replaces_the_guard {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = false,
    UNSEEN_TOGGLE = false, BUDGET = 3).*

  run noScriptIsLeftToHelpTest =
    init.then(ends(1)).then(ends(2)).then(syncRuns).then(syncLists)
      .then(syncRuns).then(syncLists).then(syncRuns)
      .then(starts(1)).then(guardChanges).then(syncStarts).then(decides).then(registers)
      .expect(declared == Set(2) and not(works(1, declared)))
}

// 決めた設計の、知られた限界。
module retire_with_an_unseen_toggle {
  import script_retirement(TRUST = true, WAIT = "list", LISTS_FIRST = false, DECIDES_FIRST = true,
    ASKS = true, DROPS_WHEN_ADDING = true, KEEPS_OLD_GUARD = true,
    UNSEEN_TOGGLE = true, BUDGET = 3).*

  run theToggleIsNotSeenTest =
    init.then(syncRuns).then(syncLists).then(ends(1)).then(ends(2))
      .then(personDisables).then(starts(1)).then(personEnables).then(syncStarts).then(decides)
      .expect(declared == Set(1) and not(works(1, declared)))
}
