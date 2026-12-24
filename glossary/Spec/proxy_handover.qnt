// headroom の proxy を、起動どうしで受け渡すこと。
//
// 登場するもの: 起動 2 本(ほぼ同時に始まりうる)、port 2 つ、記録 1 つ
// (`~/.cache/jev/headroom.json`)。proxy は起動より長く生き、次の起動が記録と
// `/health` で見つけて使い回す。起動は、いつ落ちてもよい。proxy が用意できる時期は、
// 起動の外で決まり、止められない。
//
// port 2 つで足りる。同時に在りうるのは、前の起動が残した proxy 1 つと、次の起動が
// 選ぶ port 1 つである。
module proxy_handover {
  // true: 「確かめる・選ぶ・起こす・記録する」を鍵で 1 つに限る。鍵は、起動が落ちたら外れる。
  const LOCK: bool
  // true: 起こす前に、使うつもりの port を記録に書く。
  // false: 用意できたのを見てから書く(移行前の Python)。
  const RECORD_FIRST: bool
  // true: 記録は proxy の素性も持ち、記録された proxy が生きている間は、別の port を選ばない。
  const RECORD_IDENTITY: bool
  // true: 記録は、起こし始めた時刻も持つ。待ちの上限より若い記録の port が答えないとき、
  // 別の port を選ばず、鍵を持ったままその port の `/health` を待つ。
  const WAIT_FOR_RECORD: bool
  // 仮定: 起こした proxy は、待ちの上限までに用意できるか、そうでなければ二度と答えない
  // (答えないものは process ごと終わる)。true はこの仮定を置く。
  const READY_WITHIN_LIMIT: bool
  // true: 記録された port を、`/health` で確かめ直さずに通す。
  const TRUSTS_RECORD: bool
  // true: 鍵を取る前に記録と `/health` を見て、答えれば、鍵を取らずに使い回す。
  // 見てから鍵を取りに行くまでは 1 つの段とした。その間に用意できた proxy は見過ごしうる。
  const LOOKS_FIRST: bool

  pure val LAUNCHES = Set("l1", "l2")
  pure val PORTS = Set("p1", "p2")

  // 起動の段: "idle" "locked"(始めた) "picked"(port を選んだ) "spawned"(起こした) "done"
  var stage: str -> str
  var picked: str -> str   // その起動が選んだ port。"none" なら未選択
  // 終わった起動が通している port。"none" なら proxy 無し。"passed" も proxy 無しだが、
  // 使える proxy が記録に在ったのに、鍵が空かないというだけで通さなかったもの。
  var using: str -> str
  var holder: str          // 鍵を持っている起動。"none" なら空き
  var record: str          // 記録された port。"none" なら記録無し
  // port の様子: "none"(空き) "starting"(起こした。まだ答えない) "up"(headroom として答える)
  // "foreign"(ほかの program が持っている)
  var port: str -> str
  // その port の待ちの上限が過ぎたか。記録が若いかどうかは、これで決まる。
  var expired: str -> bool

  action init = all {
    stage' = LAUNCHES.mapBy(_ => "idle"),
    picked' = LAUNCHES.mapBy(_ => "none"),
    using' = LAUNCHES.mapBy(_ => "none"),
    holder' = "none",
    record' = "none",
    port' = PORTS.mapBy(_ => "none"),
    expired' = PORTS.mapBy(_ => false),
  }

  val lockFree = holder == "none"
  def live(p: str): bool = port.get(p) == "starting" or port.get(p) == "up"
  // 記録された proxy は、まだ生きている。素性を書いてあるときだけ分かる。
  val recordedAlive = record != "none" and live(record)
  val recordAnswers = record != "none" and port.get(record) == "up"
  // 記録は、待ちの上限より若い。起動に見えるのは、記録の時刻だけである。
  val recordFresh = record != "none" and not(expired.get(record))
  val allDone = LAUNCHES.forall(l => stage.get(l) == "done")
  def inFlight(l: str): bool =
    stage.get(l) == "locked" or stage.get(l) == "picked" or stage.get(l) == "spawned"

  // ---- 起動 ----

  // 鍵を取って始める。
  action begins(l: str): bool = all {
    stage.get(l) == "idle",
    LOCK implies lockFree,
    stage' = stage.set(l, "locked"),
    holder' = if (LOCK) l else holder,
    picked' = picked, using' = using, record' = record, port' = port, expired' = expired,
  }

  // 鍵が空かないので、待たずに proxy 無しで起動する。起動そのものは止めない。
  action goesDirect(l: str): bool = all {
    stage.get(l) == "idle", LOCK, not(lockFree),
    LOOKS_FIRST implies not(recordAnswers),
    stage' = stage.set(l, "done"),
    using' = using.set(l, if (recordAnswers) "passed" else "none"),
    holder' = holder, picked' = picked, record' = record, port' = port, expired' = expired,
  }

  // 鍵を取らずに、記録された port を使い回す。だれが鍵を持っていてもよい。
  action reusesUnlocked(l: str): bool = all {
    LOOKS_FIRST,
    stage.get(l) == "idle", recordAnswers,
    stage' = stage.set(l, "done"), using' = using.set(l, record),
    holder' = holder, picked' = picked, record' = record, port' = port, expired' = expired,
  }

  // 記録された port が headroom として答えたので、使い回す。
  action reuses(l: str): bool = all {
    stage.get(l) == "locked", recordAnswers,
    stage' = stage.set(l, "done"), using' = using.set(l, record),
    holder' = if (holder == l) "none" else holder,
    picked' = picked, record' = record, port' = port, expired' = expired,
  }

  // 空いている port を選ぶ。記録に素性を書く設計では、記録された proxy が生きている間は選ばない。
  action picks(l: str, p: str): bool = all {
    stage.get(l) == "locked", not(recordAnswers),
    RECORD_IDENTITY implies not(recordedAlive),
    // 若い記録が在る間は、別の port を選ばない。その port を待つ。
    WAIT_FOR_RECORD implies not(recordFresh),
    port.get(p) == "none",
    LAUNCHES.forall(o => picked.get(o) != p),
    stage' = stage.set(l, "picked"), picked' = picked.set(l, p),
    record' = if (RECORD_FIRST) p else record,
    expired' = if (RECORD_FIRST) expired.set(p, false) else expired,
    holder' = holder, using' = using, port' = port,
  }

  action spawns(l: str): bool = all {
    stage.get(l) == "picked", port.get(picked.get(l)) == "none",
    stage' = stage.set(l, "spawned"), port' = port.set(picked.get(l), "starting"),
    holder' = holder, picked' = picked, using' = using, record' = record, expired' = expired,
  }

  // 選んでから起こすまでの間に、ほかの program がその port を取っていた。
  action spawnFails(l: str): bool = all {
    stage.get(l) == "picked", port.get(picked.get(l)) == "foreign",
    stage' = stage.set(l, "done"), using' = using.set(l, "none"),
    record' = if (RECORD_FIRST and record == picked.get(l)) "none" else record,
    holder' = if (holder == l) "none" else holder,
    picked' = picked, port' = port, expired' = expired,
  }

  // proxy が自分で用意できる。起動の外で決まり、止められず、遅れて来る。
  action becomesReady(p: str): bool = all {
    port.get(p) == "starting",
    // 仮定を置く設計では、上限を過ぎた port は二度と答えない。
    READY_WITHIN_LIMIT implies not(expired.get(p)),
    port' = port.set(p, "up"),
    stage' = stage, holder' = holder, picked' = picked, using' = using, record' = record,
    expired' = expired,
  }

  // ほかの program が空き port を取る。
  action foreignTakes(p: str): bool = all {
    port.get(p) == "none",
    LAUNCHES.forall(o => picked.get(o) != p or stage.get(o) != "spawned"),
    port' = port.set(p, "foreign"),
    stage' = stage, holder' = holder, picked' = picked, using' = using, record' = record,
    expired' = expired,
  }

  // `/health` が答えたので、記録して通す。
  action seesReady(l: str): bool = all {
    stage.get(l) == "spawned", port.get(picked.get(l)) == "up",
    stage' = stage.set(l, "done"), using' = using.set(l, picked.get(l)),
    record' = picked.get(l), expired' = expired.set(picked.get(l), false),
    holder' = if (holder == l) "none" else holder,
    picked' = picked, port' = port,
  }

  // あきらめる: 待ちの上限を過ぎた、headroom が無い、空き port が無い。起こしてあれば止める。
  // 止める直前にもう一度 `/health` を見るので、答えている proxy は止めない。
  action givesUp(l: str): bool = all {
    stage.get(l) == "locked" or stage.get(l) == "spawned",
    stage.get(l) == "spawned" implies port.get(picked.get(l)) != "up",
    stage' = stage.set(l, "done"), using' = using.set(l, "none"),
    port' = if (stage.get(l) == "spawned") port.set(picked.get(l), "none") else port,
    record' =
      if (stage.get(l) == "spawned" and record == picked.get(l)) "none" else record,
    holder' = if (holder == l) "none" else holder,
    picked' = picked, expired' = expired,
  }

  // 起動が落ちる。起こした proxy は生き残り、鍵は OS が外す。
  action launchDies(l: str): bool = all {
    inFlight(l),
    stage' = stage.set(l, "done"), using' = using.set(l, "none"),
    holder' = if (holder == l) "none" else holder,
    picked' = picked, record' = record, port' = port, expired' = expired,
  }

  // 人がもう一度 j-cc を動かす。
  action relaunches(l: str): bool = all {
    stage.get(l) == "done",
    stage' = stage.set(l, "idle"),
    picked' = picked.set(l, "none"), using' = using.set(l, "none"),
    holder' = holder, record' = record, port' = port, expired' = expired,
  }

  // 起こした proxy が、用意できないまま自分で終わる。port は空きに戻る。
  action startFails(p: str): bool = all {
    port.get(p) == "starting",
    port' = port.set(p, "none"),
    stage' = stage, holder' = holder, picked' = picked, using' = using, record' = record,
    expired' = expired,
  }

  // その port の待ちの上限が過ぎる。仮定を置く設計では、用意の途中には過ぎない。
  // 選んだ起動がまだ生きている間も過ぎない。その起動は、用意できるのを見るか、
  // あきらめて proxy を止めるか、落ちるかのどれかで、必ず先に終わるからである。
  action limitPasses(p: str): bool = all {
    not(expired.get(p)),
    READY_WITHIN_LIMIT implies port.get(p) != "starting",
    READY_WITHIN_LIMIT implies
      not(LAUNCHES.exists(o => picked.get(o) == p and inFlight(o))),
    expired' = expired.set(p, true),
    stage' = stage, holder' = holder, picked' = picked, using' = using,
    record' = record, port' = port,
  }

  // 記録された port を、`/health` で確かめ直さずに通す。
  action reusesBlindly(l: str): bool = all {
    TRUSTS_RECORD,
    stage.get(l) == "locked", record != "none",
    stage' = stage.set(l, "done"), using' = using.set(l, record),
    holder' = if (holder == l) "none" else holder,
    picked' = picked, record' = record, port' = port, expired' = expired,
  }

  action step = any {
    nondet l = LAUNCHES.oneOf()
    any {
      begins(l), goesDirect(l), reusesUnlocked(l), reuses(l), reusesBlindly(l), spawns(l),
      spawnFails(l),
      seesReady(l), givesUp(l), launchDies(l), relaunches(l),
    },
    nondet l = LAUNCHES.oneOf()
    nondet p = PORTS.oneOf()
    picks(l, p),
    nondet p = PORTS.oneOf()
    any { becomesReady(p), foreignTakes(p), startFails(p), limitPasses(p) },
  }

  // ---- 性質 ----

  // 動いている proxy は、多くても 1 つ。
  val atMostOneProxy = PORTS.filter(p => live(p)).size() <= 1
  // 全部の起動が終わったとき、動いている proxy はどれも記録が指している
  // (= 誰も見つけられない proxy が残らない)。
  val settledNoLostProxy = allDone implies PORTS.forall(p => live(p) implies record == p)
  // 「確かめる・起こす・記録する」の途中にいる起動は、多くても 1 つ。
  val noTwoInFlight = LAUNCHES.filter(l => inFlight(l)).size() <= 1
  // 通すのは、headroom として答えた proxy だけ。記録は当たりでしかない。
  val usesOnlyReadyProxy =
    LAUNCHES.forall(l =>
      Set("none", "passed").contains(using.get(l)) or port.get(using.get(l)) == "up")
  // 使える proxy が記録に在るとき、起動は必ずそれを通す。
  val readyProxyIsUsed = LAUNCHES.forall(l => using.get(l) != "passed")
}

// 移行前の Python: 鍵が無く、用意できてから記録する。
module now {
  import proxy_handover(LOCK = false, RECORD_FIRST = false, RECORD_IDENTITY = false, WAIT_FOR_RECORD = false, READY_WITHIN_LIMIT = false, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 2 本が同時に始まり、それぞれ自分の proxy を起こす。記録は後から来たほうだけを指す。
  run twoLaunchesStartTwoProxiesTest =
    init.then(begins("l1")).then(begins("l2"))
      .then(picks("l1", "p1")).then(picks("l2", "p2"))
      .then(spawns("l1")).then(spawns("l2"))
      .then(becomesReady("p1")).then(becomesReady("p2"))
      .then(seesReady("l1")).then(seesReady("l2"))
      .expect(record == "p2" and live("p1") and live("p2"))

  // 起こした後、記録する前に落ちる。誰も見つけられない proxy が残る。
  run deathBeforeTheRecordLosesTheProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(becomesReady("p1"))
      .expect(record == "none" and port.get("p1") == "up")
}

// 鍵で 1 つに限る。記録は、用意できてから書く。
module locked {
  import proxy_handover(LOCK = true, RECORD_FIRST = false, RECORD_IDENTITY = false, WAIT_FOR_RECORD = false, READY_WITHIN_LIMIT = false, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 手順が働くこと: 1 本目が起こし、2 本目は使い回す。
  run theNextLaunchReusesTheProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(becomesReady("p1")).then(seesReady("l1"))
      .then(begins("l2")).then(reuses("l2"))
      .expect(using.get("l2") == "p1" and atMostOneProxy)

  // 鍵が空かない間、もう 1 本は始められない。
  run theSecondLaunchCannotTakeTheLockTest =
    init.then(begins("l1")).then(begins("l2").fail())

  // 待たずに proxy 無しで起動する。起動そのものは止まらない。
  run theSecondLaunchGoesDirectTest =
    init.then(begins("l1")).then(goesDirect("l2"))
      .expect(stage.get("l2") == "done" and using.get("l2") == "none")

  // それでも、記録の前に落ちた proxy は見つけられないまま残る。
  run deathBeforeTheRecordStillLosesTheProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(becomesReady("p1"))
      .then(begins("l2")).then(picks("l2", "p2")).then(spawns("l2"))
      .expect(live("p1") and live("p2"))
}

// いまのコード(Go): 鍵で 1 つに限り、起こす前に port を記録する。
module recorded_first {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = false, WAIT_FOR_RECORD = false, READY_WITHIN_LIMIT = false, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 落ちた後でも、その proxy が答えるようになっていれば、次の起動が見つけて使い回す。
  run theLostProxyIsFoundAgainTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(becomesReady("p1"))
      .then(begins("l2")).then(reuses("l2"))
      .expect(using.get("l2") == "p1" and record == "p1" and atMostOneProxy)

  // 残る隙間: まだ用意できていないうちに次の起動が確かめると、見つけられない。
  run theStartupWindowStillLosesTheProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1"))
      .then(begins("l2")).then(picks("l2", "p2")).then(spawns("l2"))
      .then(becomesReady("p1")).then(becomesReady("p2")).then(seesReady("l2"))
      .expect(record == "p2" and live("p1") and live("p2"))
}

// 記録に proxy の素性も書き、記録された proxy が生きている間は別の port を選ばない。
module recorded_with_identity {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = true, WAIT_FOR_RECORD = false, READY_WITHIN_LIMIT = false, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 用意の途中は、次の起動が別の port を選べない。
  run theStartupWindowBlocksASecondProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1"))
      .then(begins("l2")).then(picks("l2", "p2").fail())

  // だから 2 本目は proxy 無しで起動する。それがこの設計の代価である。
  run theStartupWindowCostsOneDirectLaunchTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1"))
      .then(begins("l2")).then(givesUp("l2"))
      .expect(using.get("l2") == "none" and atMostOneProxy)

  // 用意できた後は、その proxy を使い回す。
  run theRecordedProxyIsReusedTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(becomesReady("p1"))
      .then(begins("l2")).then(reuses("l2"))
      .expect(using.get("l2") == "p1" and atMostOneProxy)
}

// 鍵で 1 つに限り、起こす前に port と時刻を記録し、若い記録の port が答えないときは、
// 別の port を選ばずにその port を待つ。記録を見るのは、鍵を取った後である。
// 仮定: 起こした proxy は、待ちの上限までに用意できるか、そうでなければ process ごと終わる。
module waits_for_record {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = false,
    WAIT_FOR_RECORD = true, READY_WITHIN_LIMIT = true, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 若い記録が在る間、次の起動は別の port を選べない。
  run theFreshRecordBlocksASecondProxyTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1"))
      .then(begins("l2")).then(picks("l2", "p2").fail())

  // Ctrl-C で落ちた起動が残した proxy を、次の起動が待って使い回す。
  run theNextLaunchWaitsThenReusesTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(begins("l2"))
      .then(becomesReady("p1")).then(reuses("l2"))
      .expect(using.get("l2") == "p1" and record == "p1" and atMostOneProxy)

  // 記録を鍵の後でしか見ないと、使える proxy が在っても、鍵が空かないだけで通さない。
  run theReadyProxyIsPassedByTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(becomesReady("p1")).then(seesReady("l1"))
      .then(relaunches("l1")).then(begins("l1"))
      .then(goesDirect("l2"))
      .expect(using.get("l2") == "passed" and port.get("p1") == "up")

  // 用意できないまま終わった proxy は、上限が過ぎると記録ごと古くなり、次の起動が選び直す。
  run theDeadRecordIsReplacedTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(startFails("p1")).then(limitPasses("p1"))
      .then(begins("l2")).then(picks("l2", "p2")).then(spawns("l2"))
      .then(becomesReady("p2")).then(seesReady("l2"))
      .expect(using.get("l2") == "p2" and record == "p2" and atMostOneProxy)
}

// いまの Go: 同じ設計で、鍵を取る前にも記録を見る。鍵が要るのは、起こすときだけになる。
module shares_ready {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = false,
    WAIT_FOR_RECORD = true, READY_WITHIN_LIMIT = true, TRUSTS_RECORD = false, LOOKS_FIRST = true).*

  // ほかの起動が鍵を持っていても、使える proxy は通せる。
  run theReadyProxyIsSharedWhileTheLockIsHeldTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(becomesReady("p1")).then(seesReady("l1"))
      .then(relaunches("l1")).then(begins("l1"))
      .then(reusesUnlocked("l2"))
      .expect(holder == "l1" and using.get("l2") == "p1" and atMostOneProxy)

  // 使える proxy が在る間は、鍵が空かないことを理由に proxy 無しにはしない。
  run aReadyProxyIsNotPassedByTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(becomesReady("p1"))
      .then(goesDirect("l2").fail())

  // まだ用意できていない間は、いままでどおり待たずに proxy 無しで起動する。
  run theUnreadyProxyCostsADirectLaunchTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(goesDirect("l2"))
      .expect(using.get("l2") == "none")
}

// 同じ設計から仮定だけ外す。用意の途中で上限が過ぎうると、何が起きるかを見る。
module waits_without_the_assumption {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = false,
    WAIT_FOR_RECORD = true, READY_WITHIN_LIMIT = false, TRUSTS_RECORD = false, LOOKS_FIRST = false).*

  // 用意の途中で上限が過ぎ、2 本目が別の port を起こした後で、1 本目が答え始める。
  run theSlowProxyIsLostTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1")).then(limitPasses("p1"))
      .then(begins("l2")).then(picks("l2", "p2")).then(spawns("l2"))
      .then(becomesReady("p1")).then(becomesReady("p2")).then(seesReady("l2"))
      .expect(record == "p2" and live("p1") and live("p2"))
}

// 記録を信じて、`/health` で確かめ直さずに通す設計。
module trusts_the_record {
  import proxy_handover(LOCK = true, RECORD_FIRST = true, RECORD_IDENTITY = false,
    WAIT_FOR_RECORD = true, READY_WITHIN_LIMIT = true, TRUSTS_RECORD = true, LOOKS_FIRST = false).*

  // 記録の port を、まだ用意できていないのに通す。
  run theRecordedPortIsTrustedTooSoonTest =
    init.then(begins("l1")).then(picks("l1", "p1")).then(spawns("l1"))
      .then(launchDies("l1"))
      .then(begins("l2")).then(reusesBlindly("l2"))
      .expect(using.get("l2") == "p1" and port.get("p1") == "starting")
}
