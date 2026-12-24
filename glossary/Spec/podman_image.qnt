// 掃除が Podman の image を 1 つ消す手順と、その間に変わりうるもの。
//
// 登場するもの: image 1 つ、その親の image 1 つ(name が無く、まだ新しい)、image を使う container、
// job 1 つ、保護の name を付ける人。
//
// 掃除は、image を見る、job を調べる、container を全部見る、image をもう一度見る、
// name を 1 つずつ外す、image を消す、の順に進む。
// 段の間には、いつでも、job が始まり、container ができ、人が name を付け、情報が読めなくなりうる。
//
// name の数だけを数え、どの name かは見ない。足されたことは数で分かる。
//
// 前提: image が作られた時刻は変わらない。人は保護の name を外さない。強制しない rmi は、container が使う image を断る。
// 名前が 2 つ以上ある image も断る。
module podman_image {
  // true: rmi --force。container が使っていても、container ごと消す。
  const FORCE: bool
  // true: rmi --no-prune。false: name の無い親の image も、一緒に消える。
  const NO_PRUNE: bool
  // true: name を外す直前に、image をもう一度見る。
  const LOOK_TWICE: bool
  // true: 最初の name を外すところで、Podman が断る。
  const UNTAG_FAILS: bool
  // true: 見たときより name が増えていたら、1 つも外さない。
  const CHECKS_NAMES: bool

  // 掃除の段: "look"、"job"、"containers"、"lookAgain"、"untag"、"remove"、"done"
  var phase: str
  // image の古さ: "young"(保存期間より新しい)、"even"(ちょうど保存期間)、"old"
  var age: str
  var readable: bool    // image の情報が読める
  var protected: bool   // 保護の name が付いている
  var used: bool        // container が使っている
  var job: str          // "none"、"runs"(動いている)、"needs"(この image を取り、これから使う)
  var image: str        // "there" か、消えたときの様子
  var parent: bool      // 親の image が在る
  var names: int        // image に付いている name の数
  var gone: int         // 掃除が外した name の数
  var tookAfterANewName: bool  // 見たときより name が多いのに、外した
  var seen: { readable: bool, protected: bool, names: int }  // 最後に見たときの答え
  var atCheck: { protected: bool, job: bool }    // job を調べたときの様子

  action starts(a: str, p: bool, u: bool, j: str, n: int): bool = all {
    phase' = "look", age' = a, readable' = true, protected' = p, used' = u, job' = j,
    image' = "there", parent' = true, names' = n, gone' = 0, tookAfterANewName' = false,
    seen' = { readable: false, protected: false, names: 0 }, atCheck' = { protected: false, job: false },
  }

  action init = {
    nondet a = Set("young", "even", "old").oneOf()
    nondet p = Set(false, true).oneOf()
    nondet u = Set(false, true).oneOf()
    nondet j = Set("none", "runs", "needs").oneOf()
    nondet n = Set(0, 1, 2).oneOf()
    starts(a, p, u, j, n)
  }

  // ---- 掃除の外で起きること ----

  action others = {
    nondet r = Set(false, true).oneOf()
    nondet p = Set(false, true).oneOf()
    nondet u = Set(false, true).oneOf()
    nondet j = Set("none", "runs", "needs").oneOf()
    nondet adds = Set(false, true).oneOf()
    all {
      image == "there",
      phase' = phase, age' = age, readable' = r, protected' = (protected or p), used' = u, job' = j,
      image' = image, parent' = parent, seen' = seen, atCheck' = atCheck,
      names' = if (adds and names < 3) names + 1 else names,
      gone' = gone, tookAfterANewName' = tookAfterANewName,
    }
  }

  // ---- 掃除 ----

  action keeps(following: str): bool = all {
    phase' = following, age' = age, readable' = readable, protected' = protected, used' = used, job' = job,
    image' = image, parent' = parent, seen' = seen, names' = names, gone' = gone,
    tookAfterANewName' = tookAfterANewName,
  }

  action moves(following: str): bool = all {
    keeps(following),
    atCheck' = if (phase == "job") { protected: protected, job: job != "none" } else atCheck,
  }

  // 古く、読めて、保護の name が無いときだけ先へ進む。ちょうど保存期間のものは残す。
  action looks(following: str): bool = all {
    phase' = if (readable and age == "old" and not(protected)) following else "done",
    seen' = { readable: readable, protected: protected, names: names },
    age' = age, readable' = readable, protected' = protected, used' = used, job' = job,
    image' = image, parent' = parent, atCheck' = atCheck, names' = names, gone' = gone,
    tookAfterANewName' = tookAfterANewName,
  }

  // name を 1 つ外す。見たときより name が増えていれば、1 つも外さずに止める。
  // Podman がいつ断ってもよい。そのときは、外した分だけ減った image が残る。
  action untags = {
    val refuses = UNTAG_FAILS and gone == 0
    val added = names > seen.names
    action rest = all {
      age' = age, readable' = readable, protected' = protected, used' = used, job' = job,
      image' = image, parent' = parent, seen' = seen, atCheck' = atCheck,
    }
    any {
      all { CHECKS_NAMES, added, moves("done") },
      all {
        not(CHECKS_NAMES and added),
        any {
          all {
            gone >= seen.names or names == 0,
            phase' = "remove", names' = names, gone' = gone,
            tookAfterANewName' = (tookAfterANewName or added), rest,
          },
          all {
            gone < seen.names, names > 0,
            phase' = if (refuses) "done" else "untag",
            names' = names - 1, gone' = gone + 1,
            tookAfterANewName' = (tookAfterANewName or added), rest,
          },
        },
      },
    }
  }

  action sweeps = any {
    all { phase == "look", looks("job") },
    all { phase == "job", moves(if (job != "none") "done" else "containers") },
    all { phase == "containers", moves(if (used) "done" else if (LOOK_TWICE) "lookAgain" else "untag") },
    all { phase == "lookAgain", looks("untag") },
    all { phase == "untag", untags },
    all { phase == "remove", removes },
  }

  // Podman の rmi。強制しなければ、使用中の image を断る。name が 2 つ以上ある image も断る。
  action removes = {
    // 強制しない rmi は、container が使う image も、name が 2 つ以上ある image も断る。
    // 最後の 1 つの name は、rmi 自身が外す。
    val refuses = (used and not(FORCE)) or names > 1
    all {
      phase' = "done",
      image' = if (refuses) "there"
        else if (used) "took a used one"
        else if (job == "needs") "took one that a job needs"
        else if (protected) "took a protected one"
        else "gone",
      names' = if (refuses) names else 0,
      parent' = (parent and (NO_PRUNE or refuses)),
      age' = age, readable' = readable, protected' = protected, used' = used, job' = job, seen' = seen,
      atCheck' = atCheck, gone' = gone, tookAfterANewName' = tookAfterANewName,
    }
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
  // 最後に見たときに保護の name があった image は消えない。
  val seenProtectedStays = removed implies not(seen.protected)
  // job を調べたときに保護の name があった image は消えない。
  val earlierProtectedStays = removed implies not(atCheck.protected)
  // job を調べたときに job が動いていれば、image は消えない。
  val busyStays = removed implies not(atCheck.job)
  // 消す瞬間に保護の name がある image は消えない。
  val protectedStays = image != "took a protected one"
  // job が取り、これから使う image は消えない。
  val neededStays = image != "took one that a job needs"
  // 新しい親の image は消えない。
  val parentStays = parent
  // name が 1 つでも残っている image は消えない。
  val namesGoFirst = removed implies names == 0
  // 見た数より多くの name は外さない。
  val onlySeenNamesGo = gone <= seen.names
  // 見たときより name が増えていたら、1 つも外さない。
  val noNameGoesAfterANewOne = not(tookAfterANewName)
}

// いまの手順(disk-gc runner)。
module one_image {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = true, CHECKS_NAMES = true, UNTAG_FAILS = false).*

  run anOldUnusedImageGoesTest = starts("old", false, false, "none", 1)
    .then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps)
    .expect(image == "gone" and parent and gone == 1)

  run podmanRefusesAUsedImageTest = starts("old", false, false, "none", 0)
    .then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps)
    .then(all { image == "there", used' = true, phase' = phase, age' = age, readable' = readable,
      protected' = protected, job' = job, image' = image, parent' = parent, seen' = seen,
      atCheck' = atCheck, names' = names, gone' = gone, tookAfterANewName' = tookAfterANewName })
    .then(sweeps).expect(phase == "done" and image == "there" and parent)
}

// 強制して消す(前のスクリプトの昔の動き)。
module one_image_forced {
  import podman_image(FORCE = true, NO_PRUNE = true, LOOK_TWICE = true, CHECKS_NAMES = true, UNTAG_FAILS = false).*
}

// --no-prune を付けない。
module one_image_pruning {
  import podman_image(FORCE = false, NO_PRUNE = false, LOOK_TWICE = true, CHECKS_NAMES = true, UNTAG_FAILS = false).*
}

// name を外す直前に、もう一度見ない。
module one_image_looked_at_once {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = false, CHECKS_NAMES = true, UNTAG_FAILS = false).*
}

// 見た数と比べずに、name を外す。
module one_image_untags_blindly {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = true, CHECKS_NAMES = false, UNTAG_FAILS = false).*
}

// 名前を外す途中で Podman が断る。image は、外した分だけ名前が減って残る。
module one_image_untag_fails {
  import podman_image(FORCE = false, NO_PRUNE = true, LOOK_TWICE = true, CHECKS_NAMES = true, UNTAG_FAILS = true).*

  run aStopLeavesTheImageWithFewerNamesTest = starts("old", false, false, "none", 2)
    .then(sweeps).then(sweeps).then(sweeps).then(sweeps).then(sweeps)
    .expect(phase == "done" and image == "there" and names == 1 and gone == 1)
}
