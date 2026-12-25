// 1 つの home の hooks を、script から agent-hook に切り替えること。中断と、人の直し。
//
// 切り替えは 3 つのものを変える。固定の link、登録、外した印である。1 度には変えられないので、
// 段に分け、段ごとに切り替えの記録を先に書く。どの段でも止まりうる。次の回は記録を読み、
// 進めるか、逆の順に戻す。人は、いつでも登録を書き換えられる。
//
// モデルは、外した印の在る home に取り付ける場合(install)を扱う。3 つが全部変わるのは、
// この場合だけである。
module hook_switch {
  // true: 段ごとに、変える前に切り替えの記録を書く。
  const JOURNAL: bool
  // true: link を登録より先に変える。
  const LINK_FIRST: bool
  // true: 登録を書く前に、いまの値が、記録にある前の値か後の値かを確かめる。
  const CHECKS_FIRST: bool

  // "none"(link が無い) "old" "new"
  var link: str
  // 切り替えの前の link
  var linkBefore: str
  // 登録が指すもの。"scripts" "guards" "person"(人が書き換えた)
  var hooks: str
  // 外した印
  var mark: bool
  // 切り替えの記録の段。"none" は、記録が無いこと。
  var stage: str
  var alive: bool       // 切り替える process が動いている
  var acted: bool       // その段の変更を済ませた
  var restoring: bool   // 戻している
  var lost: bool        // 人の直しを消した

  pure def after(s: str): str =
    if (LINK_FIRST)
      (if (s == "link") "file" else if (s == "file") "mark" else "verify")
    else
      (if (s == "file") "link" else if (s == "link") "mark" else "verify")
  pure val FIRST = if (LINK_FIRST) "link" else "file"
  pure val RESTORES = Set("restore-mark", "restore-file", "restore-link")

  // home が、切り替えの後の姿になっている。
  val allNew = link == "new" and hooks == "guards" and not(mark)
  // 前に link が無かった home では、できた link は残す。だれも名指さないので、害が無い。
  val linkRestored = if (linkBefore == "none") link else linkBefore

  action startsWith(before: str): bool = all {
    link' = before, linkBefore' = before,
    hooks' = "scripts", mark' = true,
    stage' = "none", alive' = false, acted' = false, restoring' = false, lost' = false,
  }

  action init = {
    nondet before = Set("none", "old").oneOf()
    startsWith(before)
  }

  // ---- 切り替え ----

  action begins = all {
    not(alive), stage == "none", hooks == "scripts", mark,
    alive' = true, stage' = FIRST, acted' = false, restoring' = false,
    linkBefore' = link,
    link' = link, hooks' = hooks, mark' = mark, lost' = lost,
  }

  // その段の変更をする。確かめる設計では、人が直した登録には書かず、手を引く。
  action acts = all {
    alive, not(restoring), not(acted), stage != "verify",
    not(stage == "file" and CHECKS_FIRST and hooks != "scripts"),
    acted' = true,
    link' = if (stage == "link") "new" else link,
    hooks' = if (stage == "file") "guards" else hooks,
    lost' = (lost or (stage == "file" and hooks == "person")),
    mark' = if (stage == "mark") false else mark,
    stage' = stage, alive' = alive, restoring' = restoring, linkBefore' = linkBefore,
  }

  action advances = all {
    alive, not(restoring), acted, stage != "verify",
    stage' = after(stage), acted' = false,
    link' = link, linkBefore' = linkBefore, hooks' = hooks, mark' = mark,
    alive' = alive, restoring' = restoring, lost' = lost,
  }

  // 登録がもう前の値でないので、link だけ戻して手を引く。登録には触らない。
  action abandons = all {
    alive, not(restoring), stage == "file", not(acted), CHECKS_FIRST, hooks != "scripts",
    link' = linkRestored,
    stage' = "none", alive' = false,
    linkBefore' = linkBefore, hooks' = hooks, mark' = mark,
    acted' = acted, restoring' = restoring, lost' = lost,
  }

  // 確かめて、記録を消す。次の回も、確かめる段の記録なら、同じことをする。
  action commits = all {
    stage == "verify", not(restoring), allNew,
    stage' = "none", alive' = false,
    link' = link, linkBefore' = linkBefore, hooks' = hooks, mark' = mark,
    acted' = acted, restoring' = restoring, lost' = lost,
  }

  // ---- 停止と、次の回 ----

  // process が消える。記録を書かない設計では、段も分からなくなる。
  action crashes = all {
    alive,
    alive' = false, acted' = false, restoring' = false,
    stage' = if (JOURNAL) stage else "none",
    link' = link, linkBefore' = linkBefore, hooks' = hooks, mark' = mark, lost' = lost,
  }

  // 動いている切り替えの中での失敗と、次の回が残った記録を見つけたとき。
  action startsRestore = all {
    not(restoring), stage != "none", not(stage == "verify" and allNew),
    alive' = true, restoring' = true, acted' = false,
    stage' = if (RESTORES.contains(stage)) stage else "restore-mark",
    link' = link, linkBefore' = linkBefore, hooks' = hooks, mark' = mark, lost' = lost,
  }

  // 逆の順に戻す。確かめる設計では、人が直した登録には書かない。
  action restores = all {
    alive, restoring,
    CHECKS_FIRST implies hooks != "person",
    mark' = if (stage == "restore-mark") true else mark,
    hooks' = if (stage == "restore-file") "scripts" else hooks,
    lost' = (lost or (stage == "restore-file" and hooks == "person")),
    link' = if (stage == "restore-link") linkRestored else link,
    stage' = if (stage == "restore-mark") "restore-file"
      else if (stage == "restore-file") "restore-link" else "none",
    alive' = (stage != "restore-link"),
    restoring' = (stage != "restore-link"),
    linkBefore' = linkBefore, acted' = acted,
  }

  // 人の直しを見つけたら、記録を残して止まり、人に知らせる。
  action halts = all {
    alive, restoring, CHECKS_FIRST, hooks == "person",
    alive' = false, restoring' = false,
    link' = link, linkBefore' = linkBefore, hooks' = hooks, mark' = mark,
    stage' = stage, acted' = acted, lost' = lost,
  }

  // ---- 人 ----

  action personEdits = all {
    hooks' = "person",
    link' = link, linkBefore' = linkBefore, mark' = mark, stage' = stage,
    alive' = alive, acted' = acted, restoring' = restoring, lost' = lost,
  }

  // 止まった切り替えの知らせを見て、前の登録に戻す。
  action personPutsBack = all {
    hooks == "person", stage != "none",
    hooks' = "scripts",
    link' = link, linkBefore' = linkBefore, mark' = mark, stage' = stage,
    alive' = alive, acted' = acted, restoring' = restoring, lost' = lost,
  }

  action step = any {
    begins, acts, advances, abandons, commits,
    crashes, startsRestore, restores, halts,
    personEdits, personPutsBack,
  }

  // ---- 性質 ----

  // agent-hook を指す登録が在るとき、固定の link は必ず release を指す。
  // 破れると、その home の hook は全部失敗し、守りの hook がすべての呼び出しを止める。
  val guardsNameARelease = hooks == "guards" implies link != "none"
  // 切り替えが残っていないとき、home は前の姿か後の姿で、間の姿ではない。
  val oldOrNew =
    (not(alive) and stage == "none" and hooks != "person") implies
      (allNew or (hooks == "scripts" and mark))
  // 人が直した登録は、消えない。
  val personsEditKept = not(lost)
}

// いまの設計。
module switch_journaled {
  import hook_switch(JOURNAL = true, LINK_FIRST = true, CHECKS_FIRST = true).*

  run theSwitchFinishesTest =
    init.then(begins)
      .then(acts).then(advances).then(acts).then(advances).then(acts).then(advances)
      .then(commits)
      .expect(allNew and stage == "none" and not(alive))

  // 登録を書いた後に止まっても、次の回が前の姿に戻す。
  run theNextRunRestoresTest =
    init.then(begins).then(acts).then(advances).then(acts).then(crashes)
      .expect(hooks == "guards" and mark)
      .then(startsRestore).then(restores).then(restores).then(restores)
      .expect(hooks == "scripts" and mark and stage == "none")

  // 確かめる段まで進んでいれば、次の回は進める。
  run theNextRunFinishesTest =
    init.then(begins)
      .then(acts).then(advances).then(acts).then(advances).then(acts).then(advances)
      .then(crashes).then(commits)
      .expect(allNew and stage == "none")

  // 切り替えの途中で人が登録を直したら、手を引く。
  run theEditBeforeTheFileStageTest =
    init.then(begins).then(acts).then(advances).then(personEdits).then(abandons)
      .expect(hooks == "person" and mark and stage == "none")

  // 戻す途中で人の直しを見つけたら、記録を残して止まる。人が戻せば、次の回が終わらせる。
  run theEditStopsTheRestoreTest =
    init.then(begins).then(acts).then(advances).then(acts).then(crashes)
      .then(personEdits).then(startsRestore).then(halts)
      .expect(hooks == "person" and stage == "restore-mark" and not(alive))
      .then(personPutsBack).then(startsRestore).then(restores).then(restores).then(restores)
      .expect(hooks == "scripts" and mark and stage == "none")
}

// 記録を書かない設計。
module switch_without_journal {
  import hook_switch(JOURNAL = false, LINK_FIRST = true, CHECKS_FIRST = true).*

  // 登録は agent-hook を指し、外した印も在る。次の回には、どちらが正しいか分からない。
  run theHomeIsLeftBetweenTest =
    init.then(begins).then(acts).then(advances).then(acts).then(crashes)
      .expect(hooks == "guards" and mark and stage == "none")
}

// 登録を、link より先に変える設計。
module switch_registers_first {
  import hook_switch(JOURNAL = true, LINK_FIRST = false, CHECKS_FIRST = true).*

  run everyHookFailsTest =
    startsWith("none").then(begins).then(acts)
      .expect(hooks == "guards" and link == "none")
}

// 登録を、確かめずに書く設計。
module switch_writes_blindly {
  import hook_switch(JOURNAL = true, LINK_FIRST = true, CHECKS_FIRST = false).*

  run thePersonsEditIsLostTest =
    init.then(begins).then(acts).then(advances).then(personEdits).then(acts)
      .expect(lost)
}
