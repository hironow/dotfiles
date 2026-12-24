// Pi の home に拡張を置くこと。人のファイル、中断した deploy、鍵の受け渡し。
//
// 登場するもの: 置き場所 2 つ(`d1` は source の在る拡張、`d2` は source の無くなった
// 拡張)、deploy 1 回(どの段でも止まりうり、何度でもやり直せる)、起動(鍵を渡すかどうかを
// 決める)。人は、いつでも置き場所にファイルを置き、我々のコピーを書き換えられる。
// source 自体も、`git pull` で変わりうる。
//
// 判定は 2 つある。deploy は「我々が置いたか」で置き換えと退役を決め、起動は「いまの
// source と同じか」で鍵を渡すかを決める。この 2 つを分けないと、印を残して中身だけ
// 書き換えたコピーに鍵が渡る。
module extension_placement {
  // 起動が鍵を渡す規則。
  // "exists":  置き場所にファイルが在れば渡す(移行前の Python の extension_installed)。
  // "marked":  1 行目の印が我々のものなら渡す。
  // "current": source への link か、source と 1 byte も違わないときだけ渡す。
  const KEY_RULE: str
  // true: deploy は「我々が置いた」と分かるものしか置き換えず、退役させない。
  const OWNERSHIP_CHECK: bool
  // true: 書き込みは、同じ folder の一時ファイルに書いてから rename する。
  const ATOMIC: bool

  pure val DESTS = Set("d1", "d2")
  // source が在るのは d1 だけ。d2 は退役の対象である。
  pure def hasSource(d: str): bool = d == "d1"

  // 置き場所の中身。
  // "none"     何も無い
  // "ours"     source への link か、いまの source と同じ byte
  // "stale"    我々が置いた古いコピー。印はそのまま、source だけが先に進んだ
  // "edited"   1 行目の印は我々のまま、中身は人が書き換えた
  // "user"     人のファイル
  // "upstream" 上流の道具がそのまま書いたもの
  // "partial"  我々が書きかけたもの(印がまだ無い)
  var placed: str -> str
  var settings: str      // "ok" "torn"(切り詰めた直後)
  // deploy の段: "idle" "settings" "settingsTorn" "placing" "retiring"
  var phase: str
  var keyLeaked: bool    // いまの source と同じでない中身に鍵を渡した
  var userTouched: bool  // 人のファイルを置き換えたか消した
  var blocked: bool      // 我々が書きかけたものを、次の回が人のファイルとみなして断った

  // 我々が置いたと分かるもの。1 行目の印か、source への link で分かる。
  pure def placedByUs(s: str): bool = s == "ours" or s == "stale" or s == "edited"
  // いまの source と同じもの。鍵を渡してよいのはこれだけである。
  pure def current(s: str): bool = s == "ours"

  action init = all {
    placed' = DESTS.mapBy(_ => "none"),
    settings' = "ok", phase' = "idle",
    keyLeaked' = false, userTouched' = false, blocked' = false,
  }

  // ---- 人と、上流の道具と、source ----

  action userPlaces(d: str): bool = all {
    placed.get(d) == "none",
    placed' = placed.set(d, "user"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 1 行目の印は残したまま、中身だけ書き換える。
  action userEdits(d: str): bool = all {
    placed.get(d) == "ours" or placed.get(d) == "stale",
    placed' = placed.set(d, "edited"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // `git pull` が source を進める。置いてあるコピーは、そのままで古くなる。
  action sourceChanges(d: str): bool = all {
    placed.get(d) == "ours",
    placed' = placed.set(d, "stale"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // `rtk init` が自分の拡張を書く。
  action upstreamWrites(d: str): bool = all {
    placed.get(d) == "none",
    placed' = placed.set(d, "upstream"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // ---- deploy ----

  action begins = all {
    phase == "idle",
    phase' = "settings",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action writesSettings = all {
    phase == "settings",
    settings' = if (ATOMIC) "ok" else "torn",
    phase' = if (ATOMIC) "placing" else "settingsTorn",
    placed' = placed,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  action finishesSettings = all {
    phase == "settingsTorn",
    settings' = "ok", phase' = "placing",
    placed' = placed,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 我々が置いたものか、誰も置いていないか、上流がそのまま書いたものなら、置く。
  // 判定を外した設計は、何が在っても置く。人のファイルを消したことは記録に残す。
  action placesOurs(d: str): bool = all {
    phase == "placing", hasSource(d),
    if (OWNERSHIP_CHECK)
      (placed.get(d) == "none" or placedByUs(placed.get(d)) or placed.get(d) == "upstream")
    else
      true,
    placed' = placed.set(d, if (ATOMIC) "ours" else "partial"),
    userTouched' = (userTouched or placed.get(d) == "user"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, blocked' = blocked,
  }

  action finishesPlace(d: str): bool = all {
    phase == "placing", placed.get(d) == "partial",
    placed' = placed.set(d, "ours"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 人のファイルは置き換えない。判定を持つ設計にだけ在る段である。
  action refusesUser(d: str): bool = all {
    OWNERSHIP_CHECK,
    phase == "placing", hasSource(d), placed.get(d) == "user",
    placed' = placed, settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // 前の回が書きかけたコピーは、1 行目の印が無いので、人のファイルに見える。
  action refusesOwnPartial(d: str): bool = all {
    OWNERSHIP_CHECK,
    phase == "placing", hasSource(d), placed.get(d) == "partial",
    blocked' = true,
    placed' = placed, settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, userTouched' = userTouched,
  }

  action movesToRetiring = all {
    phase == "placing",
    phase' = "retiring",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // source の無くなった置き場所から、我々が置いたものを消す。印で見分ける。
  // 判定を外した設計は、在るものを消す。
  action retires(d: str): bool = all {
    phase == "retiring", not(hasSource(d)),
    if (OWNERSHIP_CHECK) placedByUs(placed.get(d)) else placed.get(d) != "none",
    placed' = placed.set(d, "none"),
    userTouched' = (userTouched or placed.get(d) == "user"),
    settings' = settings, phase' = phase,
    keyLeaked' = keyLeaked, blocked' = blocked,
  }

  action finishes = all {
    phase == "retiring",
    phase' = "idle",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // deploy が途中で止まる。
  action stops = all {
    phase != "idle",
    phase' = "idle",
    placed' = placed, settings' = settings,
    keyLeaked' = keyLeaked, userTouched' = userTouched, blocked' = blocked,
  }

  // ---- 起動 ----

  // 置いてある拡張に鍵を渡すか。
  val handsOverKey =
    if (KEY_RULE == "current") current(placed.get("d1"))
    else if (KEY_RULE == "marked") placedByUs(placed.get("d1"))
    else placed.get("d1") != "none"

  // 起動が、その判定のとおりに鍵を渡す。
  action handsKey = all {
    keyLeaked' = (keyLeaked or (handsOverKey and not(current(placed.get("d1"))))),
    placed' = placed, settings' = settings, phase' = phase,
    userTouched' = userTouched, blocked' = blocked,
  }

  action step = any {
    nondet d = DESTS.oneOf()
    any {
      userPlaces(d), userEdits(d), sourceChanges(d), upstreamWrites(d),
      placesOurs(d), finishesPlace(d), refusesUser(d), refusesOwnPartial(d), retires(d),
    },
    begins, writesSettings, finishesSettings, movesToRetiring, finishes, stops, handsKey,
  }

  // ---- 性質 ----

  // 鍵が渡るのは、いまの source と同じ中身のときだけ。
  val keyOnlyToOwnExtension = not(keyLeaked)
  // 人のファイルは、置き換えも退役もされない。
  val userFileUntouched = not(userTouched)
  // 書きかけのものが残らない。
  val noTornWrite = settings != "torn" and DESTS.forall(d => placed.get(d) != "partial")
  // 中断した後、もう一度動かせば直る(自分の書きかけを人のファイルとみなして止まらない)。
  val rerunRecovers = not(blocked)
}

// 移行前の Python: ファイルが在れば鍵を渡し、書き込みは直接する。
module exists_only {
  import extension_placement(KEY_RULE = "exists", OWNERSHIP_CHECK = true, ATOMIC = false).*

  // 人の置いたファイルに、鍵が渡る。
  run theUserFileGetsTheKeyTest =
    init.then(userPlaces("d1")).then(handsKey)
      .expect(keyLeaked)

  // settings を切り詰めた直後に止まると、次の回の最初の読み取りが壊れたものを読む。
  run theInterruptedSettingsWriteIsTornTest =
    init.then(begins).then(writesSettings).then(stops)
      .expect(settings == "torn" and phase == "idle")

  // 書きかけのコピーを、次の回が人のファイルとみなして断る。
  run theHalfWrittenCopyBlocksTheRerunTest =
    init.then(begins).then(writesSettings).then(finishesSettings)
      .then(placesOurs("d1")).then(stops)
      .then(begins).then(writesSettings).then(finishesSettings)
      .then(refusesOwnPartial("d1"))
      .expect(blocked)
}

// 1 行目の印だけで鍵を渡す設計。置き換えと退役の判定は正しく、書き込みも直してある。
// 鍵の判定だけが「我々が置いたか」のままだと、何が起きるかを見る。
module marked_only {
  import extension_placement(KEY_RULE = "marked", OWNERSHIP_CHECK = true, ATOMIC = true).*

  // 印を残して中身を書き換えたコピーに、鍵が渡る。
  run theEditedCopyGetsTheKeyTest =
    init.then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .then(userEdits("d1")).then(handsKey)
      .expect(keyLeaked)

  // `git pull` の後、deploy を動かす前の古いコピーにも、鍵が渡る。
  run theStaleCopyGetsTheKeyTest =
    init.then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .then(sourceChanges("d1")).then(handsKey)
      .expect(keyLeaked)
}

// 鍵の判定は正しいが、deploy が「我々が置いたか」を見ない設計。
module replaces_anything {
  import extension_placement(KEY_RULE = "current", OWNERSHIP_CHECK = false, ATOMIC = true).*

  // 人の置いたファイルを、deploy が上書きする。
  run theUserFileIsOverwrittenTest =
    init.then(userPlaces("d1"))
      .then(begins).then(writesSettings).then(placesOurs("d1"))
      .expect(userTouched and placed.get("d1") == "ours")

  // source の無くなった置き場所の、人のファイルを消す。
  run theUserFileIsRetiredTest =
    init.then(userPlaces("d2"))
      .then(begins).then(writesSettings).then(movesToRetiring).then(retires("d2"))
      .expect(userTouched and placed.get("d2") == "none")
}

// 直した設計: 置き換えと退役は「我々が置いたか」で、鍵は「いまの source と同じか」で決める。
// 書き込みは一時ファイル + rename。
module owned {
  import extension_placement(KEY_RULE = "current", OWNERSHIP_CHECK = true, ATOMIC = true).*

  // 手順が働くこと: 置いて、source の無くなったものを退役させる。
  run oneRunPlacesAndRetiresTest =
    init.then(begins).then(writesSettings)
      .then(placesOurs("d1")).then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "ours" and phase == "idle")

  // 書き換えられたコピーには鍵を渡さない。
  run theEditedCopyGetsNoKeyTest =
    init.then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .then(userEdits("d1")).then(handsKey)
      .expect(not(keyLeaked))

  // `git pull` の後の古いコピーにも鍵を渡さない。deploy がそれを新しくする。
  run theStaleCopyGetsNoKeyThenIsRefreshedTest =
    init.then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .then(sourceChanges("d1")).then(handsKey)
      .expect(not(keyLeaked) and placed.get("d1") == "stale")
      .then(begins).then(writesSettings).then(placesOurs("d1")).then(handsKey)
      .expect(not(keyLeaked) and placed.get("d1") == "ours")

  // 人のファイルは置き換えない。deploy は、ほかの置き場所を続ける。
  run theUserFileIsKeptTest =
    init.then(userPlaces("d1"))
      .then(begins).then(writesSettings).then(refusesUser("d1"))
      .then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "user" and not(userTouched))

  // どこで止めても、もう一度動かせば終わる。
  run theRerunFinishesTest =
    init.then(begins).then(writesSettings).then(stops)
      .then(begins).then(writesSettings).then(placesOurs("d1"))
      .then(movesToRetiring).then(finishes)
      .expect(placed.get("d1") == "ours" and settings == "ok" and not(blocked))
}
