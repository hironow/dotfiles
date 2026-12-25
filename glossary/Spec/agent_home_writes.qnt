// agent home に書き込む 2 つの仕事。どちらも、途中で止まったときに何が残るかを見る。
//
// 1. skill の配置(`skills-lock place`): store の中身を consumer に置き、人が直した複製を残す。
// 2. plugin の移行の記録(`agent-plugins claude`): 移行の plugin を止めたことを確かめ、済んだと書く。
//
// 動いている仕事は、いつ止まってもよい(process が落ちる、machine が落ちる、人が止める)。

// ---------------------------------------------------------------------------
// 1. skill の配置
// ---------------------------------------------------------------------------
//
// 登場するもの: home 1 つ、skill 1 つ、`place` の実行 2 つ(終わると次の回が始まれる)。
// 複製で置く home だけを見る。link で置く home には、印が要らない。
//
// 前提:
// - 人は、`place` が動いている間は複製を直さない。
// - 人は、skill の名前を消さない。直すか、無いところへ置くだけである。
module skill_placement {
  // true: 置き換えごとに新しい一時名と退避名を作る。false: 決まった名前を使う(前の Python)。
  const RANDOM_NAMES: bool
  // true: 名前を記録に書き、次の回が、その名前だけを見て片付ける。false: 決まった名前のものを、
  // 次の置き換えの前に消す(前の Python)。
  const RECOVERS: bool
  // true: 宣言から外れた skill も片付ける。false: 宣言に在る skill だけを片付ける。
  const WHOLE_FOLDER: bool
  // true: 本名へ入れる前に、その中身の印を `next` として記録に書く。false: 置き終えてから書く。
  const NEXT_FIRST: bool
  // true: 置き換える前に、いま在るものの印を `fingerprint` に書く(採らなかった案)。
  const FORCE_FINGERPRINT: bool
  // true: 同じ home に対する `place` は、同時に 1 つだけ動く。鍵は、終わるか止まると外れる。
  const LOCK: bool

  pure val RUNS = Set("run1", "run2")
  pure val NONE = "none"
  // 中身の種類。版はこの道具が store から写したもの、直しは人が書いたもの。
  pure val VERSIONS = Set("v1", "v2", "v3")
  pure val EDITS = Set("edit1", "edit2", "edit3")
  pure val PARTIAL = "partial"   // 写している途中
  pure val STORE_LINK = "store"  // store そのものを、link 越しに見ている
  pure val STRAY = "stray"       // 人のファイルで、名前だけがこの道具の退避名に見えるもの

  // home の中の名前。
  pure val NAME = "name"
  pure val FIXED_TMP = "fixed-tmp"
  pure val FIXED_OLD = "fixed-old"
  pure val NAMES = Set(NAME, FIXED_TMP, FIXED_OLD, "run1-tmp", "run1-old", "run2-tmp", "run2-old")
  pure def tmpOf(r: str): str =
    if (not(RANDOM_NAMES)) FIXED_TMP else if (r == "run1") "run1-tmp" else "run2-tmp"
  pure def oldOf(r: str): str =
    if (not(RANDOM_NAMES)) FIXED_OLD else if (r == "run1") "run1-old" else "run2-old"

  // 記録の 1 件。"" は、無いこと。
  type Entry = { fingerprint: str, next: str, tmp: str, backup: str }
  type State = {
    dir: str -> str,        // 名前 -> 中身
    entry: Entry,
    readable: bool,         // 記録が読める
    store: str,             // store がいま持つ版
    declared: bool,         // 宣言に在る
    everPresent: bool,      // 本名に、何かが在ったことがある
    stage: str -> str,      // 実行ごとの段
    force: str -> bool,     // その回は `--force` を付けた
    broken: Set[str],       // 破られた約束
  }

  var s: State

  // 始めの状態: まだ置いていない、この道具が置いた、置いた後に人が直した、人が自分で置いた、
  // store を link 越しに見ている、のどれか。
  action init = {
    nondet start = Set(NONE, "v1", "edit1", STORE_LINK).oneOf()
    nondet placedBefore = Set(true, false).oneOf()
    nondet stray = Set(NONE, STRAY).oneOf()
    s' = {
      dir: NAMES.mapBy(n => if (n == NAME) start else if (n == FIXED_OLD) stray else NONE),
      entry: { fingerprint: if (start == "v1" or (start == "edit1" and placedBefore)) "v1" else "",
               next: "", tmp: "", backup: "" },
      readable: true, store: "v2", declared: true, everPresent: start != NONE,
      stage: RUNS.mapBy(_ => "idle"), force: RUNS.mapBy(_ => false), broken: Set(),
    }
  }

  val allIdle = RUNS.forall(r => s.stage.get(r) == "idle")

  // 次の状態。読めない記録の home に書いたら、それも破られた約束に数える。
  pure def advance(now: State, r: str, stage: str, dir: str -> str, entry: Entry, broken: Set[str]): State = {
    val blind = if (not(now.readable) and (dir != now.dir or entry != now.entry)) Set("blind") else Set()
    { ...now, dir: dir, entry: entry, stage: now.stage.set(r, stage),
      everPresent: now.everPresent or dir.get(NAME) != NONE,
      broken: now.broken.union(broken).union(blind) }
  }

  // これらの名前を消すと破られる約束。人の直しは、本名が空のうちに消すと、どこにも残らない。
  pure def deleting(now: State, names: Set[str]): Set[str] = {
    val losesEdit = now.dir.get(NAME) == NONE and names.exists(n => EDITS.contains(now.dir.get(n)))
    val losesStray = names.exists(n => now.dir.get(n) == STRAY)
    (if (losesEdit) Set("person") else Set()).union(if (losesStray) Set("stray") else Set())
  }
  pure def without(dir: str -> str, names: Set[str]): str -> str =
    NAMES.mapBy(n => if (names.contains(n)) NONE else dir.get(n))

  // ---- 1 回の place ----

  // 鍵を取り、記録を読む。読めない home は、そこで終わる。
  action reads(r: str, forced: bool): bool = all {
    s.stage.get(r) == "idle", LOCK implies allIdle, s.readable,
    s' = { ...s, stage: s.stage.set(r, "read"), force: s.force.set(r, forced) },
  }

  // 前の回の残りを片付ける。記録に名前の在るものだけに触る。
  action repairs(r: str): bool = {
    val old = s.entry.backup
    val listed = Set(s.entry.tmp, old).intersect(NAMES)
    val restores = NAMES.contains(old) and s.dir.get(old) != NONE and s.dir.get(NAME) == NONE
    val drops = if (restores) listed.exclude(Set(old)) else listed
    val moved = if (restores) s.dir.set(NAME, s.dir.get(old)).set(old, NONE) else s.dir
    val renamesStray = if (restores and s.dir.get(old) == STRAY) Set("stray") else Set()
    all {
      s.stage.get(r) == "read",
      s' = if (RECOVERS and (WHOLE_FOLDER or s.declared))
          advance(s, r, "repaired", without(moved, drops), s.entry, deleting(s, drops).union(renamesStray))
        else advance(s, r, "repaired", s.dir, s.entry, Set()),
    }
  }

  // 片付けた結果を記録に書く。本名に在るのが `next` なら、置き終えていたので `fingerprint` にする。
  // ここまで来て本名が空なら、前に在ったものは戻らなかった。
  action settles(r: str): bool = {
    val placed = s.entry.next != "" and s.dir.get(NAME) == s.entry.next
    val settled = { fingerprint: if (placed) s.entry.next else s.entry.fingerprint, next: "", tmp: "", backup: "" }
    all {
      s.stage.get(r) == "repaired",
      s' = advance(s, r, "recovered", s.dir,
        if (RECOVERS and (WHOLE_FOLDER or s.declared)) settled else s.entry,
        if (s.everPresent and s.dir.get(NAME) == NONE) Set("gone") else Set()),
    }
  }

  // 置き換えるかを決める。store と同じ中身は、印だけを直す。人のものは `--force` のときだけ置き換える。
  action decides(r: str): bool = {
    val there = s.dir.get(NAME)
    val same = there == s.store
    val ours = there == s.entry.fingerprint or there == s.entry.next
    val goes = s.declared and there != STORE_LINK and not(same) and (there == NONE or ours or s.force.get(r))
    val misread = s.declared and ((VERSIONS.contains(there) and not(same) and not(ours)) or (EDITS.contains(there) and ours))
    all {
      s.stage.get(r) == "recovered",
      s' = advance(s, r, if (goes) "decided" else "idle", s.dir,
        if (s.declared and same) { ...s.entry, fingerprint: s.store } else s.entry,
        if (misread) Set("misread") else Set()),
    }
  }

  // この 1 回の一時名と退避名を決め、記録に書く。
  action namesTheSwap(r: str): bool = {
    val there = s.dir.get(NAME)
    val mine = Set(tmpOf(r), oldOf(r))
    val named = { ...s.entry, tmp: tmpOf(r), backup: oldOf(r),
                  fingerprint: if (FORCE_FINGERPRINT and there != NONE) there else s.entry.fingerprint }
    all {
      s.stage.get(r) == "decided",
      s' = if (RECOVERS) advance(s, r, "named", s.dir, named, Set())
        else advance(s, r, "named", without(s.dir, mine), s.entry, deleting(s, mine)),
    }
  }

  // 一時名へ写し始める。
  action copies(r: str): bool = all {
    s.stage.get(r) == "named", s.dir.get(tmpOf(r)) == NONE,
    s' = advance(s, r, "copying", s.dir.set(tmpOf(r), PARTIAL), s.entry, Set()),
  }
  action copied(r: str): bool = all {
    s.stage.get(r) == "copying", s.dir.get(tmpOf(r)) == PARTIAL,
    s' = advance(s, r, "copied", s.dir.set(tmpOf(r), s.store), s.entry, Set()),
  }

  // 写し終えたものの印を、`next` として記録に書く。store がその後に変わっても、印は合っている。
  action writesNext(r: str): bool = all {
    s.stage.get(r) == "copied",
    s' = advance(s, r, "ready", s.dir,
      if (NEXT_FIRST) { ...s.entry, next: s.dir.get(tmpOf(r)) } else s.entry, Set()),
  }

  // 本名を退避名へ rename する。
  action backsUp(r: str): bool = {
    val there = s.dir.get(NAME)
    all {
      s.stage.get(r) == "ready", there == NONE or s.dir.get(oldOf(r)) == NONE,
      s' = advance(s, r, "backed",
        if (there == NONE) s.dir else s.dir.set(oldOf(r), there).set(NAME, NONE), s.entry,
        if (EDITS.contains(there) and not(s.force.get(r))) Set("person")
        else if (there == STORE_LINK) Set("store") else Set()),
    }
  }

  // 一時名を本名へ rename する。
  action swaps(r: str): bool = all {
    s.stage.get(r) == "backed", s.dir.get(tmpOf(r)) != NONE, s.dir.get(NAME) == NONE,
    s' = advance(s, r, "swapped", s.dir.set(NAME, s.dir.get(tmpOf(r))).set(tmpOf(r), NONE), s.entry, Set()),
  }

  // 退避を消す。
  action dropsBackup(r: str): bool = all {
    s.stage.get(r) == "swapped",
    s' = advance(s, r, "dropped", without(s.dir, Set(oldOf(r))), s.entry, deleting(s, Set(oldOf(r)))),
  }

  // 終わったことを記録に書く。先に書いていなければ、いまの store の印を書く(前の Python)。
  action finishes(r: str): bool = all {
    s.stage.get(r) == "dropped",
    s' = advance(s, r, "idle", s.dir,
      { fingerprint: if (NEXT_FIRST) s.entry.next else s.store, next: "", tmp: "", backup: "" }, Set()),
  }

  // どの段でも止まりうる。rename の失敗も、ここに入る。
  action stops(r: str): bool = all {
    s.stage.get(r) != "idle",
    s' = { ...s, stage: s.stage.set(r, "idle") },
  }

  // ---- まわりの動き ----

  // skills CLI が store を新しくする。`place` の最中でもよい。
  action storeMoves(v: str): bool = all { v != s.store, s' = { ...s, store: v } }

  // 人が複製を直すか、無いところへ自分のものを置く。
  action personWrites(edit: str): bool = all {
    allIdle, s.dir.get(NAME) != STORE_LINK, NAMES.forall(n => s.dir.get(n) != edit),
    s' = { ...s, dir: s.dir.set(NAME, edit), everPresent: true },
  }

  action declarationChanges: bool = all { allIdle, s' = { ...s, declared: not(s.declared) } }
  action recordBreaks: bool = all { allIdle, s.readable, s' = { ...s, readable: false } }

  action step = any {
    nondet r = RUNS.oneOf()
    nondet forced = Set(true, false).oneOf()
    any {
      reads(r, forced), repairs(r), settles(r), decides(r), namesTheSwap(r), copies(r), copied(r),
      writesNext(r), backsUp(r), swaps(r), dropsBackup(r), finishes(r), stops(r),
    },
    nondet v = VERSIONS.oneOf()
    storeMoves(v),
    nondet edit = EDITS.oneOf()
    personWrites(edit),
    declarationChanges, recordBreaks,
  }

  // ---- 性質 ----

  // 人の直しは、`--force` 無しに置き換えられず、新しいものが入る前に消えることもない。
  val personKept = not(s.broken.contains("person"))
  // 記録に名前の無いファイルは、消されも rename もされない。
  val strayKept = not(s.broken.contains("stray"))
  // 自分の複製と人の直しを、取り違えない。
  val readsRight = not(s.broken.contains("misread"))
  // 次の回の片付けが終われば、前に在った skill の名前は空ではない。
  val comesBack = not(s.broken.contains("gone"))
  // 本名に、写している途中のものは無い。
  val neverPartial = s.dir.get(NAME) != PARTIAL
  // store を link 越しに見ている名前には、触らない。
  val storeKept = not(s.broken.contains("store"))
  // 記録が読めない home には、何も書かない。
  val noBlindWrite = not(s.broken.contains("blind"))

  // ---- 台本で使う手順 ----

  // 始めの状態を 1 つに決める。
  action startsWith(there: str, stray: str): bool = {
    s' = {
      dir: NAMES.mapBy(n => if (n == NAME) there else if (n == FIXED_OLD) stray else NONE),
      entry: { fingerprint: if (there == NONE or there == STORE_LINK) "" else "v1", next: "", tmp: "", backup: "" },
      readable: true, store: "v2", declared: true, everPresent: there != NONE,
      stage: RUNS.mapBy(_ => "idle"), force: RUNS.mapBy(_ => false), broken: Set(),
    }
  }
  run looksAt(r: str, forced: bool): bool =
    reads(r, forced).then(repairs(r)).then(settles(r)).then(decides(r))
  run getsReady(r: str): bool = namesTheSwap(r).then(copies(r)).then(copied(r)).then(writesNext(r))
}

// 直した設計: 名前を毎回変えて記録に書き、次の回がそれだけを片付け、鍵を取る。
module placement_fixed {
  import skill_placement(RANDOM_NAMES = true, RECOVERS = true, WHOLE_FOLDER = true, NEXT_FIRST = true,
                         FORCE_FINGERPRINT = false, LOCK = true).*

  // 手順が働くこと: 誰も直していなければ、store の中身が入り、残りものは無い。
  run placesTheStoreContentTest =
    startsWith("v1", "none").then(looksAt("run1", false)).then(getsReady("run1"))
      .then(backsUp("run1")).then(swaps("run1")).then(dropsBackup("run1")).then(finishes("run1"))
      .expect(s.dir.get("name") == "v2" and s.entry.fingerprint == "v2" and s.entry.next == ""
              and s.dir.get("run1-tmp") == "none" and s.dir.get("run1-old") == "none")

  // 人の直しは残る。
  run keepsThePersonsEditTest =
    startsWith("edit1", "none").then(looksAt("run1", false))
      .expect(allIdle and s.dir.get("name") == "edit1")

  // `--force` なら置き換わる。
  run forceReplacesThePersonsEditTest =
    startsWith("edit1", "none").then(looksAt("run1", true)).then(getsReady("run1"))
      .then(backsUp("run1")).then(swaps("run1")).then(dropsBackup("run1")).then(finishes("run1"))
      .expect(s.dir.get("name") == "v2" and s.broken == Set())

  // 2 つの rename の間で止まっても、人の直しが戻り、次の回はそれを人のものとして残す。
  run bringsThePersonsEditBackTest =
    startsWith("edit1", "none").then(looksAt("run1", true)).then(getsReady("run1"))
      .then(backsUp("run1")).then(stops("run1")).expect(s.dir.get("name") == "none")
      .then(looksAt("run2", false))
      .expect(allIdle and s.dir.get("name") == "edit1" and s.broken == Set())

  // 宣言から外れた skill でも戻る。
  run bringsAnUndeclaredSkillBackTest =
    startsWith("v1", "none").then(looksAt("run1", false)).then(getsReady("run1"))
      .then(backsUp("run1")).then(stops("run1")).then(declarationChanges)
      .then(looksAt("run2", false))
      .expect(allIdle and s.dir.get("name") == "v1" and s.dir.get("run1-tmp") == "none")

  // 置いた直後に止まり、store が変わっても、自分の複製だと分かる。
  run knowsItsOwnCopyAfterAStopTest =
    startsWith("v1", "none").then(looksAt("run1", false)).then(getsReady("run1"))
      .then(backsUp("run1")).then(swaps("run1")).then(stops("run1")).then(storeMoves("v3"))
      .then(looksAt("run2", false))
      .expect(s.stage.get("run2") == "decided" and s.entry.fingerprint == "v2" and s.broken == Set())

  // 動いている place があれば、もう 1 つは始まらない。
  run onlyOnePlaceRunsTest = startsWith("v1", "none").then(reads("run1", false)).then(reads("run2", false).fail())

  // 記録が読めない home では、始まらない。
  run skipsAHomeWithABrokenRecordTest =
    startsWith("v1", "none").then(recordBreaks).then(reads("run1", true).fail())
}

// 前の Python(`skills-lock` に替えた): 決まった名前を使い、残りものは次の置き換えの前に消し、記録は最後に書く。鍵は無い。
module placement_today {
  import skill_placement(RANDOM_NAMES = false, RECOVERS = false, WHOLE_FOLDER = false, NEXT_FIRST = false,
                         FORCE_FINGERPRINT = false, LOCK = false).*

  // 2 つの rename の間で止まると、次の回が、退避した人の直しを消す。
  run deletesTheBackupTest =
    startsWith("edit1", "none").then(looksAt("run1", true)).then(getsReady("run1"))
      .then(backsUp("run1")).then(stops("run1"))
      .then(looksAt("run2", false)).then(namesTheSwap("run2"))
      .expect(not(personKept) and NAMES.forall(n => s.dir.get(n) != "edit1"))

  // 退避名に見える人のファイルを消す。
  run deletesTheStrayTest =
    startsWith("v1", "stray").then(looksAt("run1", false)).then(namesTheSwap("run1"))
      .expect(s.dir.get("fixed-old") == "none" and not(strayKept))
}

// 直した設計から、「名前を毎回変える」を外す。
module placement_fixed_names {
  import skill_placement(RANDOM_NAMES = false, RECOVERS = true, WHOLE_FOLDER = true, NEXT_FIRST = true,
                         FORCE_FINGERPRINT = false, LOCK = true).*

  // 記録を書いた直後に止まると、次の回は、人のファイルを自分の退避として消す。
  run takesTheStrayForItsBackupTest =
    startsWith("v1", "stray").then(looksAt("run1", false)).then(namesTheSwap("run1")).then(stops("run1"))
      .then(looksAt("run2", false))
      .expect(s.dir.get("fixed-old") == "none" and not(strayKept))
}

// 直した設計から、「宣言から外れた skill も片付ける」を外す。
module placement_declared_only {
  import skill_placement(RANDOM_NAMES = true, RECOVERS = true, WHOLE_FOLDER = false, NEXT_FIRST = true,
                         FORCE_FINGERPRINT = false, LOCK = true).*
}

// 直した設計から、「印を先に書く」を外す。
module placement_record_last {
  import skill_placement(RANDOM_NAMES = true, RECOVERS = true, WHOLE_FOLDER = true, NEXT_FIRST = false,
                         FORCE_FINGERPRINT = false, LOCK = true).*
}

// 直した設計に、「置き換える前に、いま在るものの印を書く」を足す。
module placement_force_fingerprint {
  import skill_placement(RANDOM_NAMES = true, RECOVERS = true, WHOLE_FOLDER = true, NEXT_FIRST = true,
                         FORCE_FINGERPRINT = true, LOCK = true).*

  // `--force` の回が置き換える前に止まると、次の回は `--force` 無しに人の直しを置き換える。
  run replacesTheEditWithoutForceTest =
    startsWith("edit1", "none").then(looksAt("run1", true)).then(namesTheSwap("run1")).then(stops("run1"))
      .then(looksAt("run2", false)).then(getsReady("run2")).then(backsUp("run2"))
      .expect(not(personKept))
}

// 直した設計から、鍵を外す。
module placement_without_lock {
  import skill_placement(RANDOM_NAMES = true, RECOVERS = true, WHOLE_FOLDER = true, NEXT_FIRST = true,
                         FORCE_FINGERPRINT = false, LOCK = false).*

  // もう 1 つの place が記録を片付けると、退避の名前が記録から消える。その後に止まると、
  // 退避を戻せる回は無い。
  run forgetsTheBackupTest =
    startsWith("edit1", "none").then(looksAt("run1", true)).then(getsReady("run1"))
      .then(reads("run2", false)).then(repairs("run2")).then(settles("run2")).then(stops("run2"))
      .then(backsUp("run1")).then(stops("run1"))
      .then(looksAt("run2", false))
      .expect(not(comesBack) and s.dir.get("run1-old") == "edit1" and s.entry.backup == "")
}

// ---------------------------------------------------------------------------
// 2. plugin の移行の記録
// ---------------------------------------------------------------------------
//
// 登場するもの: home 1 つ、移行 1 つ、その移行が止める plugin 1 つ、`agent-plugins claude` の実行 1 つ。
// 人は、止めた plugin をいつ on に戻してもよい。
module migration_record {
  // true: 一時ファイルに書いてから rename する。false: 記録のファイルへ直に書く(いまの Python)。
  const ATOMIC: bool
  // true: 記録を書いてから、plugin を止める。false: 止めて確かめてから、記録を書く。
  const RECORD_FIRST: bool

  type State = {
    on: bool,             // plugin が on
    record: str,          // "none"、"done"(済み)、"torn"(書きかけ)
    choice: str,          // 人が on に戻した時期: "none"、"before"(記録の前)、"after"(記録の後)
    everOff: bool,        // 移行が、plugin を一度は止めた
    stage: str,           // "idle"、"started"、"off"(止めた)、"confirmed"(確かめた)、"writing"
    broken: Set[str],
  }

  var m: State

  action init = m' = { on: true, record: "none", choice: "none", everOff: false, stage: "idle", broken: Set() }

  // 記録を読む。済んでいるか、読めなければ、移行はしない。
  action starts = all { m.stage == "idle", m.record == "none", m' = { ...m, stage: "started" } }

  action turnsOff = all {
    m.stage == "started", RECORD_FIRST implies m.record == "done",
    m' = { ...m, on: false, everOff: true, stage: "off", choice: "none",
           broken: m.broken.union(if (m.on) Set(m.choice).exclude(Set("none")) else Set()) },
  }

  // 一覧を読み直す。人が先に on へ戻していたら、確かめられずに終わる。
  action confirms = all { m.stage == "off", m' = { ...m, stage: if (m.on) "idle" else "confirmed" } }

  action opensTheRecord = all {
    m.stage == (if (RECORD_FIRST) "started" else "confirmed"), m.record == "none",
    m' = { ...m, stage: "writing", record: if (ATOMIC) m.record else "torn" },
  }
  action closesTheRecord = all {
    m.stage == "writing",
    m' = { ...m, stage: if (RECORD_FIRST) "started" else "idle", record: "done" },
  }
  action ends = all { RECORD_FIRST, m.stage == "confirmed", m' = { ...m, stage: "idle" } }

  action stops = all { m.stage != "idle", m' = { ...m, stage: "idle" } }

  action personTurnsOn = all {
    not(m.on), m' = { ...m, on: true, choice: if (m.record == "done") "after" else "before" },
  }
  action personTurnsOff = all { m.on, m' = { ...m, on: false, choice: "none" } }

  action step = any {
    starts, turnsOff, confirms, opensTheRecord, closesTheRecord, ends, stops, personTurnsOn, personTurnsOff,
  }

  // 書きかけの記録は残らない。残ると、その home の移行は、人が記録を消すまで 1 つも動かない。
  val recordWhole = m.stage == "idle" implies m.record != "torn"
  // 記録の後に人が on に戻した plugin は、また off にならない。
  val choiceAfterRecordKept = not(m.broken.contains("after"))
  // 人が on に戻した plugin は、いつでも、また off にならない。
  val choiceKept = m.broken == Set()
  // 済んだという記録が在れば、移行は plugin を一度は止めている。
  val doneMeansTurnedOff = (m.stage == "idle" and m.record == "done") implies m.everOff
}

// 直した設計: 止めて確かめてから、記録を rename で置く。
module migration_fixed {
  import migration_record(ATOMIC = true, RECORD_FIRST = false).*

  // 手順が働くこと。
  run turnsThePluginOffOnceTest =
    init.then(starts).then(turnsOff).then(confirms).then(opensTheRecord).then(closesTheRecord)
      .expect(not(m.on) and m.record == "done" and m.stage == "idle")
      .then(personTurnsOn).then(starts.fail())

  // 確かめた後、記録の前に止まると、次の回は、人が on に戻した plugin をまた止める。
  run turnsThePersonsChoiceOffAgainTest =
    init.then(starts).then(turnsOff).then(confirms).then(stops).then(personTurnsOn).then(starts).then(turnsOff)
      .expect(not(m.on) and not(choiceKept))
}

// いまの Python: 記録のファイルへ直に書く。
module migration_today {
  import migration_record(ATOMIC = false, RECORD_FIRST = false).*

  // 書いている途中で止まると、移行は二度と始まらない。
  run aTornRecordStopsEveryMigrationTest =
    init.then(starts).then(turnsOff).then(confirms).then(opensTheRecord).then(stops)
      .expect(m.record == "torn").then(starts.fail())
}

// 直した設計で、記録を先に書く。
module migration_record_first {
  import migration_record(ATOMIC = true, RECORD_FIRST = true).*
}
