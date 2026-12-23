// 掃除が Podman の image を 1 つ消す手順と、その間に変わりうるもの。
//
// 登場するもの: image 1 つ、その親の image 1 つ(tag が無く、まだ新しい)、image を使う container、
// job 1 つ、保護の tag を付ける人。
//
// 掃除は、image を見る、container を全部見る、job を調べる、image をもう一度見る、消す、の順に進む。
// 段の間には、いつでも、job が始まり、container ができ、人が tag を付け、情報が読めなくなりうる。
//
// 前提: image が作られた時刻は変わらない。人は保護の tag を外さない。強制しない rmi は、container が使う image を断る。
module podman_image {
  // true: rmi --force。container が使っていても、container ごと消す。
  const FORCE: bool
  // true: rmi --no-prune。false: tag の無い親の image も、一緒に消える。
  const NO_PRUNE: bool
  // true: 消す直前に、image をもう一度見る。
  const LOOK_TWICE: bool

  // 掃除の段: "look"、"containers"、"job"、"lookAgain"、"remove"、"done"
  var phase: str
  // image の古さ: "young"(保存期間より新しい)、"even"(ちょうど保存期間)、"old"
  var age: str
  var readable: bool    // image の情報が読める
  var protected: bool   // 保護の tag が付いている
  var used: bool        // container が使っている
  var job: str          // "none"、"runs"(動いている)、"needs"(この image を取り、これから使う)
  var image: str        // "there" か、消えたときの様子
  var parent: bool      // 親の image が在る
  var seen: { readable: bool, protected: bool }  // 最後に見たときの答え
  var atCheck: { protected: bool, job: bool }    // job を調べたときの様子

  action starts(a: str, p: bool, u: bool, j: str): bool = all {
    phase' = "look", age' = a, readable' = true, protected' = p, used' = u, job' = j,
    image' = "there", parent' = true, seen' = { readable: false, protected: false }, atCheck' = { protected: false, job: false },
  }

  action init = {
    nondet a = Set("young", "even", "old").oneOf()
    nondet p = Set(false, true).oneOf()
    nondet u = Set(false, true).oneOf()
    nondet j = Set("none", "runs", "needs").oneOf()
    starts(a, p, u, j)
  }

  // ---- 掃除の外で起きること ----

  action others = {
    nondet r = Set(false, true).oneOf()
    nondet p = Set(false, true).oneOf()
    nondet u = Set(false, true).oneOf()
    nondet j = Set("none", "runs", "needs").oneOf()
    all {
      image == "there",
      phase' = phase, age' = age, readable' = r, protected' = (protected or p), used' = u, job' = j,
      image' = image, parent' = parent, seen' = seen, atCheck' = atCheck,
    }
  }

  // ---- 掃除 ----

  action moves(following: str): bool = all {
    phase' = following, age' = age, readable' = readable, protected' = protected, used' = used, job' = job,
    image' = image, parent' = parent, seen' = seen,
    atCheck' = if (phase == "job") { protected: protected, job: job != "none" } else atCheck,
  }

  // 古く、読めて、保護の tag が無いときだけ先へ進む。ちょうど保存期間のものは残す。
  action looks(following: str): bool = all {
    phase' = if (readable and age == "old" and not(protected)) following else "done",
    seen' = { readable: readable, protected: protected },
    age' = age, readable' = readable, protected' = protected, used' = used, job' = job,
    image' = image, parent' = parent, atCheck' = atCheck,
  }

  action sweeps = any {
    all { phase == "look", looks("containers") },
    all { phase == "containers", moves(if (used) "done" else "job") },
    all { phase == "job", moves(if (job != "none") "done" else if (LOOK_TWICE) "lookAgain" else "remove") },
    all { phase == "lookAgain", looks("remove") },
    all { phase == "remove", removes },
  }

  // Podman の rmi。強制しなければ、使用中の image を断る。
  action removes = all {
    phase' = "done",
    image' = if (used and not(FORCE)) "there"
      else if (used) "took a used one"
      else if (job == "needs") "took one that a job needs"
      else if (protected) "took a protected one"
      else "gone",
    parent' = (parent and (NO_PRUNE or (used and not(FORCE)))),
    age' = age, readable' = readable, protected' = protected, used' = used, job' = job, seen' = seen,
    atCheck' = atCheck,
  }

  action rests = all { phase == "done", moves("done") }

  action step = any { others, sweeps, rests }

  // ---- 性質 ----

  val removed = image != "there"
  // container が使っている image は消えない。
  val usedStays = image != "took a used one"
  // 保存期間より新しいか、ちょうどの image は消えない。
  val youngStays = removed implies age == "old"
  // 最後に見たときに読めなかった image は消えない。
  val unreadStays = removed implies seen.readable
  // 最後に見たときに保護の tag があった image は消えない。
  val seenProtectedStays = removed implies not(seen.protected)
  // job を調べたときに保護の tag があった image は消えない。
  val earlierProtectedStays = removed implies not(atCheck.protected)
  // job を調べたときに job が動いていれば、image は消えない。
  val busyStays = removed implies not(atCheck.job)
  // 消す瞬間に保護の tag がある image は消えない。
  val protectedStays = image != "took a protected one"
  // job が取り、これから使う image は消えない。
  val neededStays = image != "took one that a job needs"
  // 新しい親の image は消えない。
  val parentStays = parent
}

// いまの手順(disk-gc runner と runner_gc_win.ps1)。
module one_image {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = true).*

  run anOldUnusedImageGoesTest = starts("old", false, false, "none")
    .then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps)
    .expect(image == "gone" and parent)

  run podmanRefusesAUsedImageTest = starts("old", false, false, "none")
    .then(sweeps).then(sweeps).then(sweeps).then(sweeps)
    .then(all { image == "there", used' = true, phase' = phase, age' = age, readable' = readable,
      protected' = protected, job' = job, image' = image, parent' = parent, seen' = seen,
      atCheck' = atCheck })
    .then(sweeps).expect(phase == "done" and image == "there" and parent)
}

// 強制して消す(前のスクリプトの昔の動き)。
module one_image_forced {
  import podman_image(FORCE = true, NO_PRUNE = true, LOOK_TWICE = true).*
}

// --no-prune を付けない。
module one_image_pruning {
  import podman_image(FORCE = false, NO_PRUNE = false, LOOK_TWICE = true).*
}

// 消す直前に、もう一度見ない。
module one_image_looked_at_once {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = false).*
}
